package settings

import (
	"errors"
	"slices"
	"testing"

	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/cache/cachetest"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service/channel"
	"github.com/irorikon/cloudgram-go/service/file"
)

func TestWebDAVScopeRequiresEnabledSettingAndCaches(t *testing.T) {
	setupGuestCacheTestDB(t)
	fake := cachetest.Enable(t)
	cfg := useSettingsConfigFile(t)
	svc := SettingsService{}

	const channelID = int64(-1008)
	if _, err := channel.ChannelApp.CreateTGChannel(channelID, "WebDAV 频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	shared, err := file.FileApp.AddFileInfo(channelID, "共享", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add dir: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(channelID, "共享子目录", "", &shared.ID, true, 0); err != nil {
		t.Fatalf("add nested dir: %v", err)
	}

	// 开关默认关闭：保存挂载范围写回本地配置（不写数据库），但开关关闭时不解析、不缓存范围
	if err := svc.SaveWebDAVScope(&model.WebDAVScopeSettings{ChannelID: channelID, Directory: "/共享"}); err != nil {
		t.Fatalf("save webdav scope: %v", err)
	}
	firstKey := cache.WebDAVScopeKey(channelID, "/共享")
	if _, err := svc.ResolveWebDAVScope(); !errors.Is(err, ErrWebDAVDisabled) {
		t.Fatalf("expected webdav disabled by default, got %v", err)
	}
	if slices.Contains(fake.Keys(), firstKey) {
		t.Fatalf("disabled webdav scope should not be cached, got %v", fake.Keys())
	}
	if count := countSettingRows(t); count != 0 {
		t.Fatalf("webdav settings must not be written to database, got %d settings rows", count)
	}
	if cfg.WebDAV.ChannelID != channelID || cfg.WebDAV.Directory != "/共享" || cfg.WebDAV.Enabled {
		t.Fatalf("unexpected local config webdav section: %+v", cfg.WebDAV)
	}

	// 打开本地开关后解析成功，并缓存解析结果
	cfg.WebDAV.Enabled = true
	scope, err := svc.ResolveWebDAVScope()
	if err != nil {
		t.Fatalf("resolve webdav scope: %v", err)
	}
	if scope.Channel == nil || scope.Channel.ChannelID != channelID ||
		scope.Directory == nil || scope.Directory.Name != "共享" {
		t.Fatalf("unexpected webdav scope: %+v", scope)
	}
	if !slices.Contains(fake.Keys(), firstKey) {
		t.Fatalf("expected webdav scope cache key %q to be written, got %v", firstKey, fake.Keys())
	}
	settings, err := svc.GetWebDAVScopeSettings()
	if err != nil || settings.ChannelID != channelID || settings.Directory != "/共享" {
		t.Fatalf("get webdav scope settings: %+v (%v)", settings, err)
	}

	// 运行期开关关闭后：即使范围仍被缓存也立即拒绝
	cfg.WebDAV.Enabled = false
	if _, err := svc.ResolveWebDAVScope(); !errors.Is(err, ErrWebDAVDisabled) {
		t.Fatalf("expected webdav disabled after switch off, got %v", err)
	}
	cfg.WebDAV.Enabled = true

	// 保存新的挂载范围：缓存键按本地配置的频道与目录区分，新范围用新键解析并缓存
	if err := svc.SaveWebDAVScope(&model.WebDAVScopeSettings{ChannelID: channelID, Directory: "/共享/共享子目录"}); err != nil {
		t.Fatalf("save nested scope: %v", err)
	}
	secondKey := cache.WebDAVScopeKey(channelID, "/共享/共享子目录")
	if secondKey == firstKey {
		t.Fatalf("webdav scope cache keys should differ per scope, both are %q", firstKey)
	}
	if slices.Contains(fake.Keys(), secondKey) {
		t.Fatalf("new scope should not be cached before resolve, got %v", fake.Keys())
	}
	scope, err = svc.ResolveWebDAVScope()
	if err != nil || scope.Directory == nil || scope.Directory.Name != "共享子目录" {
		t.Fatalf("expected refreshed nested scope, got %+v (%v)", scope, err)
	}
	if !slices.Contains(fake.Keys(), secondKey) {
		t.Fatalf("expected new webdav scope cache key %q to be written, got %v", secondKey, fake.Keys())
	}

	// 校验：未选择频道、频道不存在、目录不存在都返回错误
	if _, err := svc.ValidateWebDAVScope(&model.WebDAVScopeSettings{}); err == nil {
		t.Fatal("expected error without channel")
	}
	if _, err := svc.ValidateWebDAVScope(&model.WebDAVScopeSettings{ChannelID: -9999}); err == nil {
		t.Fatal("expected error for missing channel")
	}
	if _, err := svc.ValidateWebDAVScope(&model.WebDAVScopeSettings{ChannelID: channelID, Directory: "/不存在"}); err == nil {
		t.Fatal("expected error for missing directory")
	}
}

func TestSaveWebDAVEnabledInvalidatesResolvedScopeCache(t *testing.T) {
	setupGuestCacheTestDB(t)
	fake := cachetest.Enable(t)
	// 开关保存在本地配置文件（可写回路径由配置文件提供），不写入数据库
	cfg := useSettingsConfigFile(t)
	svc := SettingsService{}

	const channelID = int64(-1009)
	if _, err := channel.ChannelApp.CreateTGChannel(channelID, "WebDAV 频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(channelID, "共享", "", nil, true, 0); err != nil {
		t.Fatalf("add dir: %v", err)
	}
	if err := svc.SaveWebDAVScope(&model.WebDAVScopeSettings{ChannelID: channelID, Directory: "/共享"}); err != nil {
		t.Fatalf("save webdav scope: %v", err)
	}
	key := cache.WebDAVScopeKey(channelID, "/共享")

	// 保存开关（写回配置文件）后立即可解析，并写入运行期配置
	if err := svc.SaveWebDAVEnabled(true); err != nil {
		t.Fatalf("enable webdav: %v", err)
	}
	if !cfg.WebDAV.Enabled || !svc.WebDAVEnabled() {
		t.Fatal("expected runtime config webdav enabled")
	}
	if _, err := svc.ResolveWebDAVScope(); err != nil {
		t.Fatalf("resolve webdav scope after enable: %v", err)
	}
	if !slices.Contains(fake.Keys(), key) {
		t.Fatalf("expected webdav scope cached after resolve, got %v", fake.Keys())
	}
	if count := countSettingRows(t); count != 0 {
		t.Fatalf("webdav switch must not be written to database, got %d settings rows", count)
	}

	// 关闭开关会失效已缓存的范围，随后的请求被拒绝
	if err := svc.SaveWebDAVEnabled(false); err != nil {
		t.Fatalf("disable webdav: %v", err)
	}
	if slices.Contains(fake.Keys(), key) {
		t.Fatalf("expected webdav scope cache to be invalidated on switch save, got %v", fake.Keys())
	}
	if _, err := svc.ResolveWebDAVScope(); !errors.Is(err, ErrWebDAVDisabled) {
		t.Fatalf("expected webdav disabled after switch off, got %v", err)
	}
}
