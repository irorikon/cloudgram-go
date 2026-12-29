package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Server.Listen != ":5244" || cfg.Server.Debug {
		t.Fatalf("unexpected server defaults: %+v", cfg.Server)
	}
	if cfg.Auth.User != DefaultAuthUser || cfg.Auth.Password != "" {
		t.Fatalf("unexpected auth defaults: %+v", cfg.Auth)
	}
	if cfg.Telegram.BotToken != "" {
		t.Fatalf("unexpected telegram defaults: %+v", cfg.Telegram)
	}
	if cfg.Database.Type != "sqlite" || cfg.Database.DSN != "file:./cloudgram.db?cache=shared&mode=rwc" {
		t.Fatalf("unexpected database defaults: %+v", cfg.Database)
	}
	if cfg.Log.Path != "" {
		t.Fatalf("unexpected log defaults: %+v", cfg.Log)
	}
	if cfg.Redis.Enabled || cfg.Redis.Addr != "127.0.0.1:6379" || cfg.Redis.Username != "" ||
		cfg.Redis.Password != "" || cfg.Redis.DB != 0 || cfg.Redis.KeyPrefix != "cloudgram:" ||
		cfg.Redis.TTL != "5m" {
		t.Fatalf("unexpected redis defaults: %+v", cfg.Redis)
	}
	if cfg.JWT.Secret != "" || cfg.JWT.ExpiresTime != "24h" ||
		cfg.JWT.BufferTime != "1h" || cfg.JWT.Issuer != "CloudGram-Go" {
		t.Fatalf("unexpected jwt defaults: %+v", cfg.JWT)
	}
	if len(cfg.Server.TrustedProxies) != 0 {
		t.Fatalf("unexpected trusted proxies default: %v", cfg.Server.TrustedProxies)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config should be valid, got %v", err)
	}
}

func TestParseMergesDefaults(t *testing.T) {
	cfg, err := Parse([]byte("server:\n  listen: \":8080\"\ntelegram:\n  bot_token: \"123:abc\"\n"))
	if err != nil {
		t.Fatalf("parse yaml: %v", err)
	}
	if cfg.Server.Listen != ":8080" {
		t.Fatalf("expected listen :8080, got %q", cfg.Server.Listen)
	}
	if cfg.Telegram.BotToken != "123:abc" {
		t.Fatalf("expected bot token 123:abc, got %q", cfg.Telegram.BotToken)
	}
	// 未在 YAML 中出现的字段保留内置默认值
	if cfg.Auth.User != DefaultAuthUser {
		t.Fatalf("expected default auth user %q, got %q", DefaultAuthUser, cfg.Auth.User)
	}
	if cfg.Database.Type != "sqlite" || cfg.JWT.Secret != "" {
		t.Fatalf("expected default database/jwt values, got %+v / %+v", cfg.Database, cfg.JWT)
	}
}

func TestParseRejectsUnknownField(t *testing.T) {
	if _, err := Parse([]byte("server:\n  listne: \":8080\"\n")); err == nil {
		t.Fatal("expected error for unknown field, got nil")
	}
}

func TestParseRejectsInvalidConfig(t *testing.T) {
	cases := map[string]string{
		"empty listen":          "server:\n  listen: \"\"\n",
		"unsupported type":      "database:\n  type: oracle\n",
		"invalid trusted proxy": "server:\n  trusted_proxies:\n    - not-an-ip\n",
		"empty trusted proxy":   "server:\n  trusted_proxies:\n    - \"\"\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(content)); err == nil {
				t.Fatalf("expected validation error for %s, got nil", name)
			}
		})
	}
}

func TestParseAcceptsWeakJWTSecret(t *testing.T) {
	// 弱密钥不阻止启动：由启动流程改用自动生成的随机密钥
	cfg, err := Parse([]byte("jwt:\n  secret: cloudgram-secret-key\nserver:\n  trusted_proxies:\n    - 127.0.0.1\n    - 10.0.0.0/8\n"))
	if err != nil {
		t.Fatalf("parse yaml: %v", err)
	}
	if !IsWeakJWTSecret(cfg.JWT.Secret) {
		t.Fatalf("expected weak secret to be detected, got %q", cfg.JWT.Secret)
	}
	if len(cfg.Server.TrustedProxies) != 2 {
		t.Fatalf("expected 2 trusted proxies, got %v", cfg.Server.TrustedProxies)
	}
}

func TestParseRedisConfig(t *testing.T) {
	cfg, err := Parse([]byte("redis:\n  enabled: true\n  addr: \"10.0.0.2:6380\"\n  username: app\n  password: \"s3cret\"\n  db: 3\n  key_prefix: \"cg:\"\n  ttl: 30s\n"))
	if err != nil {
		t.Fatalf("parse redis config: %v", err)
	}
	if !cfg.Redis.Enabled || cfg.Redis.Addr != "10.0.0.2:6380" || cfg.Redis.Username != "app" ||
		cfg.Redis.Password != "s3cret" || cfg.Redis.DB != 3 || cfg.Redis.KeyPrefix != "cg:" ||
		cfg.Redis.TTL != "30s" {
		t.Fatalf("unexpected redis config: %+v", cfg.Redis)
	}
}

func TestParseRedisInvalidWhenEnabled(t *testing.T) {
	cases := map[string]string{
		"空地址":   "redis:\n  enabled: true\n  addr: \"\"\n",
		"地址仅空白": "redis:\n  enabled: true\n  addr: \"  \"\n",
		"负数db":  "redis:\n  enabled: true\n  db: -1\n",
		"无效ttl": "redis:\n  enabled: true\n  ttl: not-a-duration\n",
		"零ttl":  "redis:\n  enabled: true\n  ttl: 0s\n",
		"负数ttl": "redis:\n  enabled: true\n  ttl: -5m\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(content)); err == nil {
				t.Fatalf("expected validation error for %s, got nil", name)
			}
		})
	}
}

func TestParseRedisIgnoredWhenDisabled(t *testing.T) {
	// 默认不启用：即使保留了无效的 addr/ttl 也不应阻止启动
	cfg, err := Parse([]byte("redis:\n  enabled: false\n  addr: \"\"\n  db: -1\n  ttl: bad\n"))
	if err != nil {
		t.Fatalf("disabled redis should not block startup: %v", err)
	}
	if cfg.Redis.Enabled {
		t.Fatal("expected redis to stay disabled")
	}
}

func TestParseRedisURL(t *testing.T) {
	base := RedisConfig{
		Enabled:   false,
		Addr:      "127.0.0.1:6379",
		KeyPrefix: "app:",
		TTL:       "10m",
	}
	cases := []struct {
		name     string
		url      string
		addr     string
		username string
		password string
		db       int
	}{
		{"仅主机端口", "redis://127.0.0.1:6379", "127.0.0.1:6379", "", "", 0},
		{"含用户名密码与库号", "redis://alice:s3cr3t@redis.internal:6380/3", "redis.internal:6380", "alice", "s3cr3t", 3},
		{"仅密码", "redis://:onlypass@10.0.0.5:6379/1", "10.0.0.5:6379", "", "onlypass", 1},
		{"省略端口使用默认值", "redis://cache.example.com/2", "cache.example.com:6379", "", "", 2},
		{"省略库号", "redis://cache.example.com", "cache.example.com:6379", "", "", 0},
		{"密码中的特殊字符转义", "redis://user:p%40ss%3Aword@localhost:6379/0", "localhost:6379", "user", "p@ss:word", 0},
		{"IPv6 地址", "redis://[::1]:6380/1", "[::1]:6380", "", "", 1},
		{"首尾空白", "  redis://localhost:6379/4  ", "localhost:6379", "", "", 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseRedisURL(tc.url, base)
			if err != nil {
				t.Fatalf("ParseRedisURL(%q) error: %v", tc.url, err)
			}
			if !got.Enabled {
				t.Fatalf("ParseRedisURL(%q) should enable redis", tc.url)
			}
			if got.Addr != tc.addr || got.Username != tc.username || got.Password != tc.password || got.DB != tc.db {
				t.Fatalf("ParseRedisURL(%q) = %+v, want addr=%s user=%s pass=%s db=%d",
					tc.url, got, tc.addr, tc.username, tc.password, tc.db)
			}
			// URL 无法表达的字段沿用原有配置
			if got.KeyPrefix != base.KeyPrefix || got.TTL != base.TTL {
				t.Fatalf("ParseRedisURL(%q) should keep key_prefix/ttl, got %+v", tc.url, got)
			}
		})
	}

	invalid := []string{
		"",
		"   ",
		"http://127.0.0.1:6379",
		"rediss://127.0.0.1:6379",
		"127.0.0.1:6379",
		"redis://",
		"redis:///2",
		"redis://127.0.0.1:6379/abc",
		"redis://127.0.0.1:6379/-1",
		"redis://127.0.0.1:6379/1/2",
		"redis://127.0.0.1:6379/0?db=2",
		"redis://127.0.0.1:6379/0#frag",
	}
	for _, raw := range invalid {
		t.Run("invalid_"+raw, func(t *testing.T) {
			if _, err := ParseRedisURL(raw, base); err == nil {
				t.Fatalf("expected error for invalid redis url %q, got nil", raw)
			}
		})
	}
}

func TestIsWeakJWTSecret(t *testing.T) {
	strong := strings.Repeat("a", MinJWTSecretLength)
	cases := []struct {
		name   string
		secret string
		weak   bool
	}{
		{"空密钥", "", true},
		{"仅空白", "   ", true},
		{"历史默认占位密钥", "cloudgram-secret-key", true},
		{"占位密钥大小写不敏感", "CloudGram-Secret-Key", true},
		{"示例占位密钥", "your_jwt_secret_key", true},
		{"长度不足", strings.Repeat("a", MinJWTSecretLength-1), true},
		{"刚好达到最小长度", strong, false},
		{"长随机值", "sk-9f2c4e8b1a7d3f6c0b5e2a9d8c7f4e1b", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsWeakJWTSecret(tc.secret); got != tc.weak {
				t.Fatalf("IsWeakJWTSecret(%q) = %v, want %v", tc.secret, got, tc.weak)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestWriteDefaultCreatesDocumentedYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := WriteDefault(path); err != nil {
		t.Fatalf("write default config: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read generated config: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "# CloudGram-GO 配置文件") {
		t.Fatalf("expected header comment in generated yaml, got:\n%s", content)
	}
	if !strings.Contains(content, "# 监听地址") {
		t.Fatalf("expected field comment in generated yaml, got:\n%s", content)
	}
	// Redis 缓存默认不启用，但配置项与说明注释应出现在生成的文件中
	if !strings.Contains(content, "redis:") || !strings.Contains(content, "enabled: false") {
		t.Fatalf("expected redis section to be disabled by default in generated yaml, got:\n%s", content)
	}
	// 生成的文件应能被重新加载且与默认配置一致
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("reload generated config: %v", err)
	}
	if !reflect.DeepEqual(cfg, DefaultConfig()) {
		t.Fatalf("reloaded config mismatch:\n got: %+v\nwant: %+v", cfg, DefaultConfig())
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat generated config: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected config file permission 0600, got %o", perm)
	}
}

func TestLoadOrCreate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.yaml")

	cfg, created, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("load or create: %v", err)
	}
	if !created {
		t.Fatal("expected created=true when config file is missing")
	}
	if !reflect.DeepEqual(cfg, DefaultConfig()) {
		t.Fatalf("expected default config on creation, got %+v", cfg)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected generated config file to exist: %v", err)
	}

	// 已存在时直接加载已有内容，不覆盖用户配置
	custom := "server:\n  listen: \":9000\"\n"
	if err := os.WriteFile(path, []byte(custom), 0o600); err != nil {
		t.Fatalf("write custom config: %v", err)
	}
	cfg, created, err = LoadOrCreate(path)
	if err != nil {
		t.Fatalf("load existing config: %v", err)
	}
	if created {
		t.Fatal("expected created=false when config file exists")
	}
	if cfg.Server.Listen != ":9000" {
		t.Fatalf("expected listen :9000 from existing config, got %q", cfg.Server.Listen)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config after load: %v", err)
	}
	if string(after) != custom {
		t.Fatalf("existing config should not be overwritten, got:\n%s", after)
	}
}
