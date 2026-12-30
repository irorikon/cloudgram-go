package account

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"gorm.io/gorm"
)

func setupAccountTestDB(t *testing.T) {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "account.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Account{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	config.DB = db
	config.C.Auth.User = ""
	config.C.Auth.Password = ""
	t.Cleanup(func() {
		config.DB = nil
		config.C.Auth.User = ""
		config.C.Auth.Password = ""
	})
}

func TestEnsureAccountSeedsOnce(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp

	if err := svc.EnsureAccount("admin", "init-pass"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}
	account, err := svc.GetAccount()
	if err != nil || account == nil {
		t.Fatalf("get account: %v, %v", account, err)
	}
	if account.Username != "admin" {
		t.Fatalf("expected username admin, got %q", account.Username)
	}
	if account.PasswordHash == "init-pass" || !strings.HasPrefix(account.PasswordHash, "$2") {
		t.Fatalf("password must be bcrypt hashed, got %q", account.PasswordHash)
	}

	// 账户已存在时再次初始化不应覆盖
	if err := svc.EnsureAccount("other", "other-pass"); err != nil {
		t.Fatalf("ensure account again: %v", err)
	}
	reloaded, err := svc.GetAccount()
	if err != nil || reloaded == nil {
		t.Fatalf("reload account: %v, %v", reloaded, err)
	}
	if reloaded.Username != "admin" {
		t.Fatalf("existing account must not be overwritten, got %q", reloaded.Username)
	}

	var count int64
	if err := config.DB.Model(&model.Account{}).Count(&count).Error; err != nil {
		t.Fatalf("count accounts: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 account, got %d", count)
	}
}

func TestAuthenticateWithSeededAccount(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	if err := svc.EnsureAccount("admin", "secret1"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}

	account, err := svc.Authenticate("admin", "secret1")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if account.TokenVersion != 0 {
		t.Fatalf("expected initial token version 0, got %d", account.TokenVersion)
	}
	if _, err := svc.Authenticate("admin", "wrong-pass"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected invalid credentials for wrong password, got %v", err)
	}
	if _, err := svc.Authenticate("nobody", "secret1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected invalid credentials for wrong username, got %v", err)
	}
}

func TestAuthenticateFallsBackToStartupFlags(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	config.C.Auth.User = "envuser"
	config.C.Auth.Password = "envpass"

	if _, err := svc.Authenticate("envuser", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
	account, err := svc.Authenticate("envuser", "envpass")
	if err != nil {
		t.Fatalf("authenticate with startup flags: %v", err)
	}
	if account.Username != "envuser" {
		t.Fatalf("expected username envuser, got %q", account.Username)
	}

	// 首次校验通过后账户已落库，即使启动参数被清空也能继续登录
	config.C.Auth.User = ""
	config.C.Auth.Password = ""
	if _, err := svc.Authenticate("envuser", "envpass"); err != nil {
		t.Fatalf("authenticate after persist: %v", err)
	}
}

func TestUpdateCredentialsChangesPasswordAndInvalidatesOldTokens(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	if err := svc.EnsureAccount("admin", "secret1"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}

	if _, err := svc.UpdateCredentials("admin", "wrong", "", "newpass1"); !errors.Is(err, ErrInvalidCurrentPassword) {
		t.Fatalf("expected invalid current password, got %v", err)
	}

	account, err := svc.UpdateCredentials("admin", "secret1", "", "newpass1")
	if err != nil {
		t.Fatalf("update password: %v", err)
	}
	if account.TokenVersion != 1 {
		t.Fatalf("expected token version 1 after password change, got %d", account.TokenVersion)
	}
	if svc.IsTokenVersionValid("admin", 0) {
		t.Fatalf("old token version must be invalid after password change")
	}
	if !svc.IsTokenVersionValid("admin", 1) {
		t.Fatalf("new token version must be valid")
	}
	if _, err := svc.Authenticate("admin", "secret1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password must be rejected, got %v", err)
	}
	if _, err := svc.Authenticate("admin", "newpass1"); err != nil {
		t.Fatalf("new password must work: %v", err)
	}

	// 修改用户名同样递增凭据版本，旧用户名无法再登录
	account, err = svc.UpdateCredentials("admin", "newpass1", "root", "")
	if err != nil {
		t.Fatalf("update username: %v", err)
	}
	if account.Username != "root" || account.TokenVersion != 2 {
		t.Fatalf("expected root/version 2, got %q/%d", account.Username, account.TokenVersion)
	}
	if svc.IsTokenVersionValid("admin", 1) || svc.IsTokenVersionValid("root", 1) {
		t.Fatalf("tokens issued before username change must be invalid")
	}
	if _, err := svc.Authenticate("admin", "newpass1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old username must be rejected, got %v", err)
	}
	if _, err := svc.Authenticate("root", "newpass1"); err != nil {
		t.Fatalf("new username must work: %v", err)
	}
}

func TestUpdateCredentialsValidation(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	if err := svc.EnsureAccount("admin", "secret1"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}

	if _, err := svc.UpdateCredentials("admin", "secret1", "", ""); !errors.Is(err, ErrNoAccountChange) {
		t.Fatalf("expected no-change error, got %v", err)
	}
	if _, err := svc.UpdateCredentials("admin", "secret1", "", "12345"); !errors.Is(err, ErrInvalidNewPassword) {
		t.Fatalf("expected invalid new password error, got %v", err)
	}
	if _, err := svc.UpdateCredentials("admin", "secret1", "", strings.Repeat("a", MaxPasswordLength+1)); !errors.Is(err, ErrInvalidNewPassword) {
		t.Fatalf("expected invalid new password error for too long password, got %v", err)
	}
	if _, err := svc.UpdateCredentials("admin", "secret1", "bad name", ""); !errors.Is(err, ErrInvalidUsername) {
		t.Fatalf("expected invalid username error for whitespace, got %v", err)
	}
	if _, err := svc.UpdateCredentials("admin", "secret1", strings.Repeat("u", MaxUsernameLength+1), ""); !errors.Is(err, ErrInvalidUsername) {
		t.Fatalf("expected invalid username error for too long username, got %v", err)
	}

	// 校验失败不应改变账户状态
	account, err := svc.GetAccount()
	if err != nil || account == nil {
		t.Fatalf("get account: %v, %v", account, err)
	}
	if account.Username != "admin" || account.TokenVersion != 0 {
		t.Fatalf("failed updates must not change account, got %q/%d", account.Username, account.TokenVersion)
	}
}

func TestUpdateCredentialsFromStartupFlagsMode(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	config.C.Auth.User = "envuser"
	config.C.Auth.Password = "envpass"

	if _, err := svc.UpdateCredentials("envuser", "wrong", "", "newpass1"); !errors.Is(err, ErrInvalidCurrentPassword) {
		t.Fatalf("expected invalid current password, got %v", err)
	}
	account, err := svc.UpdateCredentials("envuser", "envpass", "", "newpass1")
	if err != nil {
		t.Fatalf("update from startup flags mode: %v", err)
	}
	if account.Username != "envuser" || account.TokenVersion != 1 {
		t.Fatalf("expected envuser/version 1, got %q/%d", account.Username, account.TokenVersion)
	}
	if _, err := svc.Authenticate("envuser", "newpass1"); err != nil {
		t.Fatalf("new password must work: %v", err)
	}
}

func TestSyncConfiguredPasswordOverridesStoredPassword(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	if err := svc.EnsureAccount("admin", "old-pass"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}

	// 未配置密码（空字符串）时不修改数据库中的密码
	changed, err := svc.SyncConfiguredPassword("")
	if err != nil || changed {
		t.Fatalf("empty configured password must be a no-op, got changed=%v err=%v", changed, err)
	}

	// 配置的密码与数据库一致时不做修改，也不递增凭据版本
	changed, err = svc.SyncConfiguredPassword("old-pass")
	if err != nil || changed {
		t.Fatalf("same password must be a no-op, got changed=%v err=%v", changed, err)
	}
	unchanged, err := svc.GetAccount()
	if err != nil || unchanged == nil {
		t.Fatalf("get account: %v, %v", unchanged, err)
	}
	if unchanged.TokenVersion != 0 {
		t.Fatalf("no-op sync must not bump token version, got %d", unchanged.TokenVersion)
	}

	// 配置了不同的密码：以配置为准覆盖，并递增凭据版本使旧令牌失效
	changed, err = svc.SyncConfiguredPassword("new-pass")
	if err != nil || !changed {
		t.Fatalf("expected password to be synced, got changed=%v err=%v", changed, err)
	}
	account, err := svc.GetAccount()
	if err != nil || account == nil {
		t.Fatalf("get account: %v, %v", account, err)
	}
	if account.TokenVersion != 1 {
		t.Fatalf("expected token version 1 after sync, got %d", account.TokenVersion)
	}
	if svc.IsTokenVersionValid("admin", 0) {
		t.Fatalf("old token version must be invalid after configured password sync")
	}
	if _, err := svc.Authenticate("admin", "old-pass"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password must be rejected, got %v", err)
	}
	if _, err := svc.Authenticate("admin", "new-pass"); err != nil {
		t.Fatalf("configured password must work: %v", err)
	}
}

func TestSyncConfiguredPasswordWithoutAccountIsNoop(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp

	changed, err := svc.SyncConfiguredPassword("whatever")
	if err != nil || changed {
		t.Fatalf("sync without account must be a no-op, got changed=%v err=%v", changed, err)
	}
	account, err := svc.GetAccount()
	if err != nil || account != nil {
		t.Fatalf("no account should be created by sync, got %v, %v", account, err)
	}
}

func TestGeneratePassword(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 20; i++ {
		password, err := GeneratePassword()
		if err != nil {
			t.Fatalf("generate password: %v", err)
		}
		if len(password) != GeneratedPasswordLength {
			t.Fatalf("expected length %d, got %d", GeneratedPasswordLength, len(password))
		}
		for _, c := range password {
			if !strings.ContainsRune(generatedPasswordCharset, c) {
				t.Fatalf("unexpected character %q in generated password %q", c, password)
			}
		}
		if err := ValidatePassword(password); err != nil {
			t.Fatalf("generated password must satisfy password rules: %v", err)
		}
		if seen[password] {
			t.Fatalf("generated password repeated: %q", password)
		}
		seen[password] = true
	}
}

func TestEnsureInitialAccountDefaultsToAdminWithRandomPassword(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp

	username, generatedPassword, created, err := svc.EnsureInitialAccount("", "")
	if err != nil {
		t.Fatalf("ensure initial account: %v", err)
	}
	if !created || username != DefaultUsername {
		t.Fatalf("expected created default account, got created=%v username=%q", created, username)
	}
	if len(generatedPassword) != GeneratedPasswordLength {
		t.Fatalf("expected generated password of length %d, got %q", GeneratedPasswordLength, generatedPassword)
	}
	account, err := svc.GetAccount()
	if err != nil || account == nil {
		t.Fatalf("get account: %v, %v", account, err)
	}
	if account.Username != DefaultUsername {
		t.Fatalf("expected username %q, got %q", DefaultUsername, account.Username)
	}
	if account.PasswordHash == generatedPassword || !strings.HasPrefix(account.PasswordHash, "$2") {
		t.Fatalf("generated password must be stored as bcrypt hash, got %q", account.PasswordHash)
	}
	// 打印出来的随机密码可以直接登录
	if _, err := svc.Authenticate(DefaultUsername, generatedPassword); err != nil {
		t.Fatalf("authenticate with generated password: %v", err)
	}

	// 账户已存在时再次初始化：不生成密码、不覆盖账户，调用方也不会再打印
	username, again, created, err := svc.EnsureInitialAccount("root", "whatever")
	if err != nil {
		t.Fatalf("ensure initial account again: %v", err)
	}
	if created || username != "" || again != "" {
		t.Fatalf("existing account must not be overwritten, got created=%v username=%q password=%q", created, username, again)
	}
	reloaded, err := svc.GetAccount()
	if err != nil || reloaded == nil {
		t.Fatalf("reload account: %v, %v", reloaded, err)
	}
	if reloaded.Username != DefaultUsername || reloaded.PasswordHash != account.PasswordHash {
		t.Fatalf("existing account must stay unchanged, got %q", reloaded.Username)
	}
	if _, err := svc.Authenticate(DefaultUsername, generatedPassword); err != nil {
		t.Fatalf("original generated password must keep working: %v", err)
	}
}

func TestEnsureInitialAccountUsesProvidedCredentials(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp

	username, generatedPassword, created, err := svc.EnsureInitialAccount("root", "init-pass")
	if err != nil {
		t.Fatalf("ensure initial account: %v", err)
	}
	if !created || username != "root" || generatedPassword != "" {
		t.Fatalf("provided credentials must be used as-is, got created=%v username=%q generated=%q", created, username, generatedPassword)
	}
	if _, err := svc.Authenticate("root", "init-pass"); err != nil {
		t.Fatalf("authenticate with provided password: %v", err)
	}
}

func TestRevokeTokensBumpsVersionPersistently(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	if err := svc.EnsureAccount("admin", "secret1"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}
	if err := svc.RevokeTokens("admin"); err != nil {
		t.Fatalf("revoke tokens: %v", err)
	}
	if svc.IsTokenVersionValid("admin", 0) {
		t.Fatalf("old token version must be invalid after revoke")
	}
	if !svc.IsTokenVersionValid("admin", 1) {
		t.Fatalf("new token version must be valid after revoke")
	}
	// 版本变化已写入数据库（绕过缓存直接查询）
	var stored model.Account
	if err := config.DB.First(&stored).Error; err != nil {
		t.Fatalf("load account: %v", err)
	}
	if stored.TokenVersion != 1 {
		t.Fatalf("expected persisted token_version 1, got %d", stored.TokenVersion)
	}
	// 非当前用户名不应触发递增
	if err := svc.RevokeTokens("other"); err != nil {
		t.Fatalf("revoke other: %v", err)
	}
	if !svc.IsTokenVersionValid("admin", 1) {
		t.Fatalf("revoke for another username must not invalidate tokens")
	}
}

func TestIsTokenVersionValidWithoutAccount(t *testing.T) {
	setupAccountTestDB(t)
	svc := AccountApp
	// 账户尚未创建（仅启动参数模式）：不因版本校验拒绝已有令牌
	if !svc.IsTokenVersionValid("admin", 0) {
		t.Fatalf("token must be valid while no account row exists")
	}
	if err := svc.EnsureAccount("admin", "secret1"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}
	if !svc.IsTokenVersionValid("admin", 0) {
		t.Fatalf("legacy token (version 0) must stay valid after account is seeded")
	}
	if svc.IsTokenVersionValid("admin", 1) || svc.IsTokenVersionValid("other", 0) {
		t.Fatalf("mismatched version or username must be invalid")
	}
}
