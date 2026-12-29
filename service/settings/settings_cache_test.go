package settings

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/cache/cachetest"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service/channel"
	"github.com/irorikon/cloudgram-go/service/file"
	"gorm.io/gorm"
)

func setupGuestCacheTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "guest.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Setting{}, &model.Channel{}, &model.File{}, &model.FileChunk{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	prevDB := config.DB
	config.DB = db
	t.Cleanup(func() { config.DB = prevDB })
}

func TestGuestScopeReadCachingAndInvalidation(t *testing.T) {
	setupGuestCacheTestDB(t)
	fake := cachetest.Enable(t)
	svc := SettingsService{}

	const channelID = int64(-1007)
	if _, err := channel.ChannelApp.CreateTGChannel(channelID, "频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(channelID, "资料", "", nil, true, 0); err != nil {
		t.Fatalf("add dir: %v", err)
	}

	// 未开启访客访问时不缓存范围
	if _, err := svc.ResolveGuestScope(); !errors.Is(err, ErrGuestDisabled) {
		t.Fatalf("expected guest disabled by default, got %v", err)
	}
	if slices.Contains(fake.Keys(), cache.GuestScopeKey()) {
		t.Fatalf("disabled guest scope should not be cached, got %v", fake.Keys())
	}

	// 开启访客访问：配置与解析后的范围分别缓存
	if err := svc.SaveGuestAccess(&model.GuestAccessSettings{Enabled: true, ChannelID: channelID, Directory: "/资料"}); err != nil {
		t.Fatalf("save guest access: %v", err)
	}
	cfg, err := svc.GetGuestAccess()
	if err != nil || !cfg.Enabled || cfg.Directory != "/资料" {
		t.Fatalf("get guest access: %+v (%v)", cfg, err)
	}
	if !slices.Contains(fake.Keys(), cache.GuestAccessKey()) {
		t.Fatalf("expected guest access cache key to be written, got %v", fake.Keys())
	}

	scope, err := svc.ResolveGuestScope()
	if err != nil {
		t.Fatalf("resolve guest scope: %v", err)
	}
	if scope.Channel == nil || scope.Channel.ChannelID != channelID || scope.Directory == nil || scope.Directory.Name != "资料" {
		t.Fatalf("unexpected guest scope: %+v", scope)
	}
	if !slices.Contains(fake.Keys(), cache.GuestScopeKey()) {
		t.Fatalf("expected guest scope cache key to be written, got %v", fake.Keys())
	}

	// 绕过服务层直接关闭访客访问：缓存命中时仍返回旧范围，证明读取没有查库
	if err := config.DB.Model(&model.Setting{}).Where("key = ?", model.SettingKeyGuestAccess).
		Update("value", `{"enabled":false,"channel_id":0,"directory":""}`).Error; err != nil {
		t.Fatalf("update setting directly: %v", err)
	}
	if cachedScope, err := svc.ResolveGuestScope(); err != nil || !cachedScope.Settings.Enabled {
		t.Fatalf("expected cached guest scope to stay enabled, got %+v (%v)", cachedScope, err)
	}
	if cachedCfg, err := svc.GetGuestAccess(); err != nil || !cachedCfg.Enabled {
		t.Fatalf("expected cached guest access to stay enabled, got %+v (%v)", cachedCfg, err)
	}

	// 频道变更（如改名）会失效访客范围缓存，重新解析拿到最新频道信息
	if _, err := channel.ChannelApp.UpdateTGChannelName(channelID, "新频道"); err != nil {
		t.Fatalf("rename channel: %v", err)
	}
	if slices.Contains(fake.Keys(), cache.GuestScopeKey()) {
		t.Fatalf("expected guest scope cache to be invalidated by channel update, got %v", fake.Keys())
	}
	scope, err = svc.ResolveGuestScope()
	if err != nil || scope.Channel == nil || scope.Channel.Name != "新频道" {
		t.Fatalf("expected refreshed scope with renamed channel, got %+v (%v)", scope, err)
	}

	// 关闭访客访问后配置与范围缓存失效，访客接口回到拒绝状态
	if err := svc.SaveGuestAccess(&model.GuestAccessSettings{Enabled: false, ChannelID: channelID, Directory: "/资料"}); err != nil {
		t.Fatalf("disable guest access: %v", err)
	}
	if slices.Contains(fake.Keys(), cache.GuestScopeKey()) {
		t.Fatalf("expected guest scope cache to be removed on save, got %v", fake.Keys())
	}
	if _, err := svc.ResolveGuestScope(); !errors.Is(err, ErrGuestDisabled) {
		t.Fatalf("expected guest disabled after save, got %v", err)
	}
	cfg, err = svc.GetGuestAccess()
	if err != nil || cfg.Enabled {
		t.Fatalf("expected guest access disabled, got %+v (%v)", cfg, err)
	}
}
