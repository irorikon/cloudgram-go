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
	if cfg.JWT.Secret != "cloudgram-secret-key" || cfg.JWT.ExpiresTime != "24h" ||
		cfg.JWT.BufferTime != "1h" || cfg.JWT.Issuer != "CloudGram-Go" {
		t.Fatalf("unexpected jwt defaults: %+v", cfg.JWT)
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
	if cfg.Database.Type != "sqlite" || cfg.JWT.Secret != "cloudgram-secret-key" {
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
		"empty listen":     "server:\n  listen: \"\"\n",
		"unsupported type": "database:\n  type: oracle\n",
		"empty jwt secret": "jwt:\n  secret: \"\"\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(content)); err == nil {
				t.Fatalf("expected validation error for %s, got nil", name)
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
