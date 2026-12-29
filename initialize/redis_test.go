package initialize

import (
	"context"
	"testing"
	"time"

	"github.com/irorikon/cloudgram-go/cache/cachetest"
	"github.com/irorikon/cloudgram-go/config"
)

// restoreRedisState 保存并在测试结束后恢复全局配置与缓存客户端
func restoreRedisState(t *testing.T) {
	t.Helper()
	prevConfig, prevClient := config.C, config.Redis
	t.Cleanup(func() {
		if config.Redis != nil && config.Redis != prevClient {
			_ = config.Redis.Close()
		}
		config.C = prevConfig
		config.Redis = prevClient
	})
}

func TestInitRedisDisabledByDefault(t *testing.T) {
	restoreRedisState(t)
	config.C = config.DefaultConfig()
	config.Redis = nil

	if err := InitRedis(); err != nil {
		t.Fatalf("disabled redis should not return error, got %v", err)
	}
	if config.Redis != nil {
		t.Fatal("expected redis client to stay nil when disabled")
	}
	if err := CloseRedis(); err != nil {
		t.Fatalf("close nil redis client should be no-op, got %v", err)
	}
}

func TestInitRedisUnreachableFallsBack(t *testing.T) {
	restoreRedisState(t)
	fake, addr, err := cachetest.Start()
	if err != nil {
		t.Fatalf("start fake redis: %v", err)
	}
	fake.Close() // 模拟 Redis 不可用

	config.C = config.DefaultConfig()
	config.C.Redis.Enabled = true
	config.C.Redis.Addr = addr
	config.Redis = nil

	start := time.Now()
	err = InitRedis()
	if err == nil {
		t.Fatal("expected error when redis is unreachable")
	}
	if config.Redis != nil {
		t.Fatal("expected redis client to stay nil after failed connection")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("connection failure should not block startup for %s", elapsed)
	}
}

func TestInitRedisPurgesStaleKeys(t *testing.T) {
	restoreRedisState(t)
	fake, addr, err := cachetest.Start()
	if err != nil {
		t.Fatalf("start fake redis: %v", err)
	}

	// 模拟上次运行残留的缓存键（与本次配置使用相同前缀），以及一个其他应用的键
	seed := cachetest.Client(addr)
	t.Cleanup(func() { _ = seed.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := seed.Set(ctx, "it:file:list:stale", "{}", time.Minute).Err(); err != nil {
		t.Fatalf("seed stale key: %v", err)
	}
	if err := seed.Set(ctx, "other:keep", "1", time.Minute).Err(); err != nil {
		t.Fatalf("seed foreign key: %v", err)
	}

	config.C = config.DefaultConfig()
	config.C.Redis.Enabled = true
	config.C.Redis.Addr = addr
	config.C.Redis.KeyPrefix = "it:"
	config.Redis = nil

	if err := InitRedis(); err != nil {
		t.Fatalf("init redis: %v", err)
	}
	if config.Redis == nil {
		t.Fatal("expected redis client to be ready")
	}
	if keys := fake.Keys(); len(keys) != 1 || keys[0] != "other:keep" {
		t.Fatalf("expected stale namespaced key to be purged, got %v", keys)
	}
	if err := CloseRedis(); err != nil {
		t.Fatalf("close redis: %v", err)
	}
	if config.Redis != nil {
		t.Fatal("expected redis client to be reset after close")
	}
}
