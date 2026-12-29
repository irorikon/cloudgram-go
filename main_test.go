package main

import (
	"flag"
	"testing"

	"github.com/irorikon/cloudgram-go/config"
)

// parseFlagsForTest 用独立的 FlagSet 解析参数并临时接管全局 flag.CommandLine，
// 使 applyFlagOverrides 能读取到解析结果；测试结束后恢复全局变量
func parseFlagsForTest(t *testing.T, args []string) {
	t.Helper()
	origCommandLine := flag.CommandLine
	origConfigPath, origListen, origAuthUser, origAuthPassword := configPath, listen, authUser, authPassword
	origTelegramToken, origDBType, origDSN, origRedisURL := telegramToken, dbType, dsn, redisURL
	origLogPath, origJWTSecret, origJWTExpiresTime, origDebug := logPath, jwtSecret, jwtExpiresTime, debug
	t.Cleanup(func() {
		flag.CommandLine = origCommandLine
		configPath, listen, authUser, authPassword = origConfigPath, origListen, origAuthUser, origAuthPassword
		telegramToken, dbType, dsn, redisURL = origTelegramToken, origDBType, origDSN, origRedisURL
		logPath, jwtSecret, jwtExpiresTime, debug = origLogPath, origJWTSecret, origJWTExpiresTime, origDebug
	})
	fs := flag.NewFlagSet("cloudgram-go", flag.ContinueOnError)
	registerFlags(fs)
	if err := fs.Parse(args); err != nil {
		t.Fatalf("parse flags %v: %v", args, err)
	}
	flag.CommandLine = fs
}

func TestApplyFlagOverridesRedisURL(t *testing.T) {
	parseFlagsForTest(t, []string{"--redis-url", "redis://alice:s3cr3t@10.0.0.2:6380/3", "--listen", ":8080"})
	cfg := config.DefaultConfig()
	cfg.Redis.KeyPrefix = "cg:"
	cfg.Redis.TTL = "30s"

	if err := applyFlagOverrides(cfg); err != nil {
		t.Fatalf("apply flag overrides: %v", err)
	}
	want := config.RedisConfig{
		Enabled:   true,
		Addr:      "10.0.0.2:6380",
		Username:  "alice",
		Password:  "s3cr3t",
		DB:        3,
		KeyPrefix: "cg:",
		TTL:       "30s",
	}
	if cfg.Redis != want {
		t.Fatalf("redis override mismatch:\n got: %+v\nwant: %+v", cfg.Redis, want)
	}
	if cfg.Server.Listen != ":8080" {
		t.Fatalf("expected listen override :8080, got %q", cfg.Server.Listen)
	}
}

func TestApplyFlagOverridesRedisAliases(t *testing.T) {
	for _, flagName := range []string{"--redis", "-r"} {
		t.Run(flagName, func(t *testing.T) {
			parseFlagsForTest(t, []string{flagName, "redis://cache.internal/2"})
			cfg := config.DefaultConfig()
			if err := applyFlagOverrides(cfg); err != nil {
				t.Fatalf("apply flag overrides: %v", err)
			}
			if !cfg.Redis.Enabled || cfg.Redis.Addr != "cache.internal:6379" || cfg.Redis.DB != 2 {
				t.Fatalf("unexpected redis config after %s: %+v", flagName, cfg.Redis)
			}
			if cfg.Redis.KeyPrefix != config.DefaultConfig().Redis.KeyPrefix || cfg.Redis.TTL != config.DefaultConfig().Redis.TTL {
				t.Fatalf("expected default key_prefix/ttl to be kept, got %+v", cfg.Redis)
			}
		})
	}
}

func TestApplyFlagOverridesRedisURLInvalid(t *testing.T) {
	parseFlagsForTest(t, []string{"--redis-url", "http://127.0.0.1:6379"})
	cfg := config.DefaultConfig()
	if err := applyFlagOverrides(cfg); err == nil {
		t.Fatal("expected error for non-redis URL")
	}
	if cfg.Redis.Enabled {
		t.Fatalf("redis should not be enabled when URL is invalid: %+v", cfg.Redis)
	}
}

func TestApplyFlagOverridesWithoutRedisKeepsConfig(t *testing.T) {
	parseFlagsForTest(t, []string{"--type", "postgres"})
	cfg := config.DefaultConfig()
	cfg.Redis.Enabled = true
	cfg.Redis.Addr = "10.0.0.9:6379"
	cfg.Redis.DB = 5

	if err := applyFlagOverrides(cfg); err != nil {
		t.Fatalf("apply flag overrides: %v", err)
	}
	if !cfg.Redis.Enabled || cfg.Redis.Addr != "10.0.0.9:6379" || cfg.Redis.DB != 5 {
		t.Fatalf("redis config from file should be kept when no redis flag is given: %+v", cfg.Redis)
	}
	if cfg.Database.Type != "postgres" {
		t.Fatalf("expected database type postgres, got %q", cfg.Database.Type)
	}
}
