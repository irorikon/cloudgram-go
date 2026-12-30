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

// useSettingsConfigFile 创建默认配置文件并加载为运行期配置（保存设置会写回该文件），测试结束后恢复全局状态
func useSettingsConfigFile(t *testing.T) *config.Config {
	t.Helper()
	prevPath := config.ConfigFilePath()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := config.WriteDefault(path); err != nil {
		t.Fatalf("write default config: %v", err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	prevC := config.C
	config.C = cfg
	t.Cleanup(func() {
		config.C = prevC
		config.SetConfigFilePath(prevPath)
	})
	return cfg
}

// countSettingRows 返回数据库 settings 表当前记录数
func countSettingRows(t *testing.T) int64 {
	t.Helper()
	var count int64
	if err := config.DB.Model(&model.Setting{}).Count(&count).Error; err != nil {
		t.Fatalf("count settings: %v", err)
	}
	return count
}

func TestGuestScopeReadCachingAndInvalidation(t *testing.T) {
	setupGuestCacheTestDB(t)
	fake := cachetest.Enable(t)
	useSettingsConfigFile(t)
	svc := SettingsService{}

	const channelID = int64(-1007)
	if _, err := channel.ChannelApp.CreateTGChannel(channelID, "频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(channelID, "资料", "", nil, true, 0); err != nil {
		t.Fatalf("add dir: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(channelID, "其他", "", nil, true, 0); err != nil {
		t.Fatalf("add other dir: %v", err)
	}

	// 未开启访客访问时不缓存范围
	if _, err := svc.ResolveGuestScope(); !errors.Is(err, ErrGuestDisabled) {
		t.Fatalf("expected guest disabled by default, got %v", err)
	}
	firstKey := cache.GuestScopeKey(channelID, "/资料")
	if slices.Contains(fake.Keys(), firstKey) {
		t.Fatalf("disabled guest scope should not be cached, got %v", fake.Keys())
	}

	// 开启访客访问：写回本地配置文件，不写入数据库
	if err := svc.SaveGuestAccess(&model.GuestAccessSettings{Enabled: true, ChannelID: channelID, Directory: "/资料"}); err != nil {
		t.Fatalf("save guest access: %v", err)
	}
	cfg, err := svc.GetGuestAccess()
	if err != nil || !cfg.Enabled || cfg.Directory != "/资料" {
		t.Fatalf("get guest access: %+v (%v)", cfg, err)
	}
	if count := countSettingRows(t); count != 0 {
		t.Fatalf("guest settings must not be written to database, got %d settings rows", count)
	}

	scope, err := svc.ResolveGuestScope()
	if err != nil {
		t.Fatalf("resolve guest scope: %v", err)
	}
	if scope.Channel == nil || scope.Channel.ChannelID != channelID || scope.Directory == nil || scope.Directory.Name != "资料" {
		t.Fatalf("unexpected guest scope: %+v", scope)
	}
	if !slices.Contains(fake.Keys(), firstKey) {
		t.Fatalf("expected guest scope cache key %q to be written, got %v", firstKey, fake.Keys())
	}

	// 缓存命中时直接返回缓存内容，不再重新解析频道与目录
	sentinel := &model.GuestScope{
		Settings: model.GuestAccessSettings{Enabled: true, ChannelID: channelID},
		Channel:  &model.Channel{ChannelID: channelID, Name: "缓存频道"},
	}
	cache.Set(firstKey, sentinel)
	if cached, err := svc.ResolveGuestScope(); err != nil || cached == nil || cached.Channel == nil || cached.Channel.Name != "缓存频道" {
		t.Fatalf("expected cached guest scope to be returned, got %+v (%v)", cached, err)
	}

	// 访客范围变更：缓存键按本地配置的频道与目录区分，新范围使用新键解析并缓存
	if err := svc.SaveGuestAccess(&model.GuestAccessSettings{Enabled: true, ChannelID: channelID, Directory: "/其他"}); err != nil {
		t.Fatalf("save guest access with other dir: %v", err)
	}
	secondKey := cache.GuestScopeKey(channelID, "/其他")
	if secondKey == firstKey {
		t.Fatalf("guest scope cache keys should differ per scope, both are %q", firstKey)
	}
	scope, err = svc.ResolveGuestScope()
	if err != nil || scope.Directory == nil || scope.Directory.Name != "其他" {
		t.Fatalf("expected scope resolved from new local config, got %+v (%v)", scope, err)
	}
	if !slices.Contains(fake.Keys(), secondKey) {
		t.Fatalf("expected guest scope cache key %q to be written, got %v", secondKey, fake.Keys())
	}

	// 频道变更（如改名）会失效当前本地配置对应的访客范围缓存，重新解析拿到最新频道信息
	if _, err := channel.ChannelApp.UpdateTGChannelName(channelID, "新频道"); err != nil {
		t.Fatalf("rename channel: %v", err)
	}
	if slices.Contains(fake.Keys(), secondKey) {
		t.Fatalf("expected guest scope cache to be invalidated by channel update, got %v", fake.Keys())
	}
	scope, err = svc.ResolveGuestScope()
	if err != nil || scope.Channel == nil || scope.Channel.Name != "新频道" {
		t.Fatalf("expected refreshed scope with renamed channel, got %+v (%v)", scope, err)
	}

	// 关闭访客访问后当前范围缓存失效，访客接口回到拒绝状态
	if err := svc.SaveGuestAccess(&model.GuestAccessSettings{Enabled: false, ChannelID: channelID, Directory: "/其他"}); err != nil {
		t.Fatalf("disable guest access: %v", err)
	}
	if slices.Contains(fake.Keys(), secondKey) {
		t.Fatalf("expected guest scope cache to be removed on save, got %v", fake.Keys())
	}
	if _, err := svc.ResolveGuestScope(); !errors.Is(err, ErrGuestDisabled) {
		t.Fatalf("expected guest disabled after save, got %v", err)
	}
	cfg, err = svc.GetGuestAccess()
	if err != nil || cfg.Enabled {
		t.Fatalf("expected guest access disabled, got %+v (%v)", cfg, err)
	}
	if count := countSettingRows(t); count != 0 {
		t.Fatalf("guest settings must not be written to database, got %d settings rows", count)
	}
}

func TestGuestAccessNormalizesDirectoryAndWritesLocalConfig(t *testing.T) {
	setupGuestCacheTestDB(t)
	cachetest.Enable(t)
	cfg := useSettingsConfigFile(t)
	svc := SettingsService{}

	const channelID = int64(-1013)
	if _, err := channel.ChannelApp.CreateTGChannel(channelID, "频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(channelID, "资料", "", nil, true, 0); err != nil {
		t.Fatalf("add dir: %v", err)
	}

	// 目录路径会被归一化后保存到本地配置 guest 段
	if err := svc.SaveGuestAccess(&model.GuestAccessSettings{Enabled: true, ChannelID: channelID, Directory: " /资料/ "}); err != nil {
		t.Fatalf("save guest access: %v", err)
	}
	if cfg.Guest.Directory != "/资料" || cfg.Guest.ChannelID != channelID || !cfg.Guest.Enabled {
		t.Fatalf("unexpected local config guest section: %+v", cfg.Guest)
	}
	if count := countSettingRows(t); count != 0 {
		t.Fatalf("guest settings must not be written to database, got %d settings rows", count)
	}

	// 开启时校验失败：本地配置保持不变，返回错误
	if err := svc.SaveGuestAccess(&model.GuestAccessSettings{Enabled: true, ChannelID: -9999, Directory: "/资料"}); err == nil {
		t.Fatal("expected error for missing channel")
	}
	if !cfg.Guest.Enabled || cfg.Guest.ChannelID != channelID {
		t.Fatalf("local config should stay unchanged after failed save, got %+v", cfg.Guest)
	}
}
