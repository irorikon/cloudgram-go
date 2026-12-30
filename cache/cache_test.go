package cache

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/cache/cachetest"
	"github.com/irorikon/cloudgram-go/config"
)

// resetCacheState 保存并在测试结束后恢复全局缓存配置，避免测试之间互相影响
func resetCacheState(t *testing.T) {
	t.Helper()
	prevConfig, prevClient := config.C, config.Redis
	t.Cleanup(func() {
		config.C = prevConfig
		config.Redis = prevClient
	})
}

type cachedSample struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestDisabledByDefault(t *testing.T) {
	resetCacheState(t)
	config.C = config.DefaultConfig()
	config.Redis = nil

	if Enabled() {
		t.Fatal("cache should be disabled by default")
	}
	if _, ok := Get[cachedSample](Key("file", "info", "missing")); ok {
		t.Fatal("expected cache miss when disabled")
	}
	// 未启用时所有写入/删除都应为空操作，不 panic
	Set(Key("file", "info", "x"), cachedSample{Name: "x"})
	SetWithTTL(Key("file", "info", "x"), cachedSample{Name: "x"}, time.Second)
	Del(Key("file", "info", "x"))
	PurgeNamespace()
}

func TestSetGetDel(t *testing.T) {
	resetCacheState(t)
	fake := cachetest.Enable(t)

	key := Key("file", "info", "k")
	want := cachedSample{Name: "demo", Count: 2}
	if _, ok := Get[cachedSample](key); ok {
		t.Fatal("expected miss before set")
	}

	Set(key, want)
	got, ok := Get[cachedSample](key)
	if !ok || got != want {
		t.Fatalf("expected cache hit with %+v, got %+v (ok=%v)", want, got, ok)
	}
	// 默认使用配置的缓存有效期（Enable 中设置为 1m）
	if ttl := fake.TTL(key); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("expected ttl within (0, 1m], got %s", ttl)
	}

	// 自定义有效期优先于配置值
	SetWithTTL(key, want, 2*time.Hour)
	if ttl := fake.TTL(key); ttl <= time.Minute {
		t.Fatalf("expected custom ttl near 2h, got %s", ttl)
	}

	Del(key)
	if _, ok := Get[cachedSample](key); ok {
		t.Fatal("expected miss after delete")
	}
}

func TestGetIgnoresCorruptedValue(t *testing.T) {
	resetCacheState(t)
	cachetest.Enable(t)

	key := Key("file", "info", "broken")
	if err := config.Redis.Set(context.Background(), key, "not-json", time.Minute).Err(); err != nil {
		t.Fatalf("seed corrupted value: %v", err)
	}
	if _, ok := Get[cachedSample](key); ok {
		t.Fatal("expected corrupted value to be treated as cache miss")
	}
}

func TestFallbackWhenRedisUnavailable(t *testing.T) {
	resetCacheState(t)
	fake, addr, err := cachetest.Start()
	if err != nil {
		t.Fatalf("start fake redis: %v", err)
	}
	fake.Close() // 关闭服务端，模拟 Redis 不可用

	cfg := config.DefaultConfig()
	cfg.Redis.KeyPrefix = "down:"
	config.C = cfg
	config.Redis = cachetest.Client(addr)

	key := Key("file", "info", "k")
	start := time.Now()
	if _, ok := Get[cachedSample](key); ok {
		t.Fatal("expected cache miss when redis is unavailable")
	}
	Set(key, cachedSample{Name: "x"})
	Del(key)
	PurgeNamespace()
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("cache operations against unavailable redis should fail fast, took %s", elapsed)
	}
}

func TestPurgeNamespaceOnlyRemovesPrefixedKeys(t *testing.T) {
	resetCacheState(t)
	fake := cachetest.Enable(t)

	Set(Key("file", "info", "a"), cachedSample{Name: "a"})
	Set(Key("channel", "info", "1"), cachedSample{Name: "b"})
	if err := config.Redis.Set(context.Background(), "other:app:key", "keep", time.Minute).Err(); err != nil {
		t.Fatalf("seed foreign key: %v", err)
	}

	PurgeNamespace()

	keys := fake.Keys()
	if len(keys) != 1 || keys[0] != "other:app:key" {
		t.Fatalf("expected only foreign key to remain, got %v", keys)
	}
}

func TestTTLFallback(t *testing.T) {
	resetCacheState(t)
	config.C = config.DefaultConfig()

	cases := map[string]time.Duration{
		"":     DefaultTTL,
		"bad":  DefaultTTL,
		"0s":   DefaultTTL,
		"-1m":  DefaultTTL,
		"30s":  30 * time.Second,
		"2h":   2 * time.Hour,
		" 1m ": time.Minute,
	}
	for value, want := range cases {
		config.C.Redis.TTL = value
		if got := TTL(); got != want {
			t.Fatalf("TTL() with redis.ttl=%q = %s, want %s", value, got, want)
		}
	}
}

func TestKeyPrefix(t *testing.T) {
	resetCacheState(t)
	config.C = config.DefaultConfig()
	if got := Key("a", "b"); got != DefaultKeyPrefix+"a:b" {
		t.Fatalf("expected default prefix key, got %q", got)
	}
	config.C.Redis.KeyPrefix = "custom:"
	if got := Key("a", "b"); got != "custom:a:b" {
		t.Fatalf("expected custom prefix key, got %q", got)
	}
	config.C.Redis.KeyPrefix = "  "
	if got := Key("a"); got != DefaultKeyPrefix+"a" {
		t.Fatalf("expected blank prefix to fall back to default, got %q", got)
	}
}

func TestKeyBuilders(t *testing.T) {
	resetCacheState(t)
	config.C = config.DefaultConfig()

	fileID := uuid.New()
	parentID := uuid.New()
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"文件详情", FileInfoKey(fileID), "cloudgram:file:info:" + fileID.String()},
		{"根目录列表", FileListKey(-1001, nil, false), "cloudgram:file:list:-1001:root:all"},
		{"子目录仅文件夹", FileListKey(-1001, &parentID, true), "cloudgram:file:list:-1001:" + parentID.String() + ":dirs"},
		{"文件分片", FileChunksKey(fileID), "cloudgram:file:chunks:" + fileID.String()},
		{"频道详情", ChannelKey(-1001), "cloudgram:channel:info:-1001"},
		{"频道列表", ChannelListKey(false, false), "cloudgram:channel:list:all"},
		{"单个频道-未限制", ChannelListKey(true, false), "cloudgram:channel:list:one:free"},
		{"单个频道-已限制", ChannelListKey(true, true), "cloudgram:channel:list:one:limited"},
		{"访客范围", GuestScopeKey(-1001, "/资料"), "cloudgram:guest:scope:-1001:/资料"},
		{"访客范围-频道根目录", GuestScopeKey(-1001, ""), "cloudgram:guest:scope:-1001:"},
		{"WebDAV 范围", WebDAVScopeKey(-1002, "/共享/子目录"), "cloudgram:webdav:scope:-1002:/共享/子目录"},
		{"账户", AccountKey(), "cloudgram:account:single"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("got key %q, want %q", tc.got, tc.want)
			}
		})
	}
}
