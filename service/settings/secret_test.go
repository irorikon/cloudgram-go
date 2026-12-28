package settings

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"gorm.io/gorm"
)

func setupSettingsTestDB(t *testing.T) {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "settings.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Setting{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	config.DB = db
	t.Cleanup(func() {
		config.DB = nil
	})
}

func TestEnsureStoredJWTSecretGeneratesAndPersists(t *testing.T) {
	setupSettingsTestDB(t)
	svc := SettingsService{}

	secret, created, err := svc.EnsureStoredJWTSecret()
	if err != nil {
		t.Fatalf("ensure stored secret: %v", err)
	}
	if !created {
		t.Fatal("首次调用应生成新密钥")
	}
	if len(secret) < config.MinJWTSecretLength {
		t.Fatalf("生成的密钥长度不足: %d", len(secret))
	}
	if config.IsWeakJWTSecret(secret) {
		t.Fatalf("生成的密钥不应判为弱密钥: %q", secret)
	}

	// 再次调用（模拟重启）应复用同一个密钥，保证已签发令牌仍然有效
	again, createdAgain, err := svc.EnsureStoredJWTSecret()
	if err != nil {
		t.Fatalf("ensure stored secret again: %v", err)
	}
	if createdAgain {
		t.Fatal("已存在强密钥时不应重新生成")
	}
	if again != secret {
		t.Fatalf("重启后密钥应保持不变: got %q want %q", again, secret)
	}
}

func TestEnsureStoredJWTSecretReplacesWeakRecord(t *testing.T) {
	setupSettingsTestDB(t)
	svc := SettingsService{}
	data, err := json.Marshal(jwtSecretSetting{Secret: "cloudgram-secret-key"})
	if err != nil {
		t.Fatalf("marshal weak secret: %v", err)
	}
	if err := config.DB.Create(&model.Setting{Key: model.SettingKeyJWTSecret, Value: string(data)}).Error; err != nil {
		t.Fatalf("seed weak secret: %v", err)
	}

	secret, created, err := svc.EnsureStoredJWTSecret()
	if err != nil {
		t.Fatalf("ensure stored secret: %v", err)
	}
	if !created {
		t.Fatal("已保存的弱密钥应被替换")
	}
	if config.IsWeakJWTSecret(secret) {
		t.Fatalf("替换后的密钥不应为弱密钥: %q", secret)
	}

	var count int64
	if err := config.DB.Model(&model.Setting{}).Where("key = ?", model.SettingKeyJWTSecret).Count(&count).Error; err != nil {
		t.Fatalf("count settings: %v", err)
	}
	if count != 1 {
		t.Fatalf("应只有一条 jwt_secret 记录，实际 %d", count)
	}
}

func TestEnsureStoredJWTSecretSecretLength(t *testing.T) {
	setupSettingsTestDB(t)
	svc := SettingsService{}
	start := time.Now()
	secret, _, err := svc.EnsureStoredJWTSecret()
	if err != nil {
		t.Fatalf("ensure stored secret: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("生成密钥不应耗时过长")
	}
	if len(secret) != 43 {
		t.Fatalf("256 位 Base64URL 密钥应为 43 个字符，实际 %d", len(secret))
	}
}
