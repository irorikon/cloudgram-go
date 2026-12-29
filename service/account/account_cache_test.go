package account

import (
	"slices"
	"testing"

	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/cache/cachetest"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
)

func TestAccountReadCachingKeepsAuthFields(t *testing.T) {
	setupAccountTestDB(t)
	fake := cachetest.Enable(t)
	svc := AccountApp

	if err := svc.EnsureAccount("admin", "secret1"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}
	account, err := svc.GetAccount()
	if err != nil || account == nil {
		t.Fatalf("get account: %v, %v", account, err)
	}
	if !slices.Contains(fake.Keys(), cache.AccountKey()) {
		t.Fatalf("expected account cache key to be written, got %v", fake.Keys())
	}

	// 缓存中的账户需要保留密码哈希与凭据版本：直接清空账户表后仍能读取并完成鉴权
	if err := config.DB.Where("1 = 1").Delete(&model.Account{}).Error; err != nil {
		t.Fatalf("clear accounts: %v", err)
	}
	var count int64
	if err := config.DB.Model(&model.Account{}).Count(&count).Error; err != nil {
		t.Fatalf("count accounts: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected accounts table to be empty, got %d", count)
	}
	cached, err := svc.GetAccount()
	if err != nil || cached == nil {
		t.Fatalf("get cached account: %v, %v", cached, err)
	}
	if cached.ID != account.ID || cached.Username != "admin" || cached.PasswordHash != account.PasswordHash ||
		cached.TokenVersion != account.TokenVersion {
		t.Fatalf("cached account lost fields: got %+v, want %+v", cached, account)
	}
	if _, err := svc.Authenticate("admin", "secret1"); err != nil {
		t.Fatalf("authenticate with cached password hash: %v", err)
	}
}

func TestAccountCacheInvalidatedOnCredentialUpdate(t *testing.T) {
	setupAccountTestDB(t)
	fake := cachetest.Enable(t)
	svc := AccountApp

	if err := svc.EnsureAccount("admin", "secret1"); err != nil {
		t.Fatalf("ensure account: %v", err)
	}
	if _, err := svc.GetAccount(); err != nil {
		t.Fatalf("warm account cache: %v", err)
	}

	// 绕过服务层直接改名：GetAccount 仍应命中缓存返回旧值，证明读取走的是缓存
	if err := config.DB.Model(&model.Account{}).Where("username = ?", "admin").Update("username", "db-only").Error; err != nil {
		t.Fatalf("update username directly: %v", err)
	}
	if cached, err := svc.GetAccount(); err != nil || cached == nil || cached.Username != "admin" {
		t.Fatalf("expected cached username admin, got %+v (%v)", cached, err)
	}

	// 修改凭据后缓存失效，且新的凭据版本被后续读取看到
	updated, err := svc.UpdateCredentials("admin", "secret1", "root", "")
	if err != nil {
		t.Fatalf("update credentials: %v", err)
	}
	if updated.TokenVersion != 1 {
		t.Fatalf("expected token version 1, got %d", updated.TokenVersion)
	}
	reloaded, err := svc.GetAccount()
	if err != nil || reloaded == nil {
		t.Fatalf("reload account: %v, %v", reloaded, err)
	}
	if reloaded.Username != "root" || reloaded.TokenVersion != 1 {
		t.Fatalf("expected refreshed account root/v1, got %+v", reloaded)
	}
	if !slices.Contains(fake.Keys(), cache.AccountKey()) {
		t.Fatalf("expected account cache to be rewritten after update, got %v", fake.Keys())
	}
}
