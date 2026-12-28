package initialize

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service"
	accountsvc "github.com/irorikon/cloudgram-go/service/account"
	"gorm.io/gorm"
)

// extractPrintedPassword 从首次启动的日志中解析随机生成的初始密码
func extractPrintedPassword(t *testing.T, log string) string {
	t.Helper()
	const marker = "密  码:"
	password := ""
	for _, line := range strings.Split(log, "\n") {
		if idx := strings.Index(line, marker); idx >= 0 {
			password = strings.TrimSpace(line[idx+len(marker):])
		}
	}
	if password == "" {
		t.Fatalf("expected generated password in log, got %q", log)
	}
	return password
}

func TestSeedAccountDefaultsToAdminAndPrintsGeneratedPassword(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "seed.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Account{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	config.DB = db

	origUser, origPassword := config.C.Auth.User, config.C.Auth.Password
	origWriter := gin.DefaultWriter
	var out bytes.Buffer
	gin.DefaultWriter = &out
	t.Cleanup(func() {
		config.DB = nil
		config.C.Auth.User, config.C.Auth.Password = origUser, origPassword
		gin.DefaultWriter = origWriter
	})
	// 未通过启动参数指定账号密码：使用默认用户名 + 随机密码
	config.C.Auth.User = ""
	config.C.Auth.Password = ""

	seedAccount()

	account, err := service.ServiceGroupApp.AccountServiceGroup.GetAccount()
	if err != nil || account == nil {
		t.Fatalf("expected seeded account, got %v, %v", account, err)
	}
	if account.Username != accountsvc.DefaultUsername {
		t.Fatalf("expected default username %q, got %q", accountsvc.DefaultUsername, account.Username)
	}
	printed := out.String()
	if !strings.Contains(printed, accountsvc.DefaultUsername) {
		t.Fatalf("expected printed banner to contain username, got %q", printed)
	}
	// 日志中打印的随机密码必须可以直接登录
	password := extractPrintedPassword(t, printed)
	if _, err := service.ServiceGroupApp.AccountServiceGroup.Authenticate(account.Username, password); err != nil {
		t.Fatalf("authenticate with printed password: %v", err)
	}

	// 再次启动（账户已存在）不应重新生成密码，也不再打印
	out.Reset()
	seedAccount()
	if out.Len() != 0 {
		t.Fatalf("expected no banner when account already exists, got %q", out.String())
	}
	reloaded, err := service.ServiceGroupApp.AccountServiceGroup.GetAccount()
	if err != nil || reloaded == nil {
		t.Fatalf("reload account: %v, %v", reloaded, err)
	}
	if reloaded.Username != account.Username || reloaded.PasswordHash != account.PasswordHash {
		t.Fatalf("existing account must not be changed on restart")
	}
	if _, err := service.ServiceGroupApp.AccountServiceGroup.Authenticate(account.Username, password); err != nil {
		t.Fatalf("printed password must keep working after restart: %v", err)
	}
}

func TestSeedAccountRespectsStartupFlags(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "seed_flags.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Account{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	config.DB = db

	origUser, origPassword := config.C.Auth.User, config.C.Auth.Password
	origWriter := gin.DefaultWriter
	var out bytes.Buffer
	gin.DefaultWriter = &out
	t.Cleanup(func() {
		config.DB = nil
		config.C.Auth.User, config.C.Auth.Password = origUser, origPassword
		gin.DefaultWriter = origWriter
	})
	config.C.Auth.User = "root"
	config.C.Auth.Password = "init-pass"

	seedAccount()

	account, err := service.ServiceGroupApp.AccountServiceGroup.GetAccount()
	if err != nil || account == nil {
		t.Fatalf("expected seeded account, got %v, %v", account, err)
	}
	if account.Username != "root" {
		t.Fatalf("expected username root, got %q", account.Username)
	}
	if _, err := service.ServiceGroupApp.AccountServiceGroup.Authenticate("root", "init-pass"); err != nil {
		t.Fatalf("authenticate with startup flags password: %v", err)
	}
	// 显式指定密码时不需要打印随机密码
	if strings.Contains(out.String(), "密  码:") {
		t.Fatalf("should not print generated password when password is provided, got %q", out.String())
	}
}
