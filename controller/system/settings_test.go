package system

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/model/response"
	"github.com/irorikon/cloudgram-go/service/channel"
	"github.com/irorikon/cloudgram-go/service/file"
	"gorm.io/gorm"
)

// setupSettingsTestDB 准备只含系统设置相关表的内存数据库，测试结束后恢复全局状态
func setupSettingsTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "settings.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Setting{}, &model.Account{}, &model.Channel{}, &model.File{}, &model.FileChunk{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	prevDB := config.DB
	config.DB = db
	t.Cleanup(func() { config.DB = prevDB })
}

// seedChannelWithDir 创建测试频道与目录（目录名为 /资料），返回频道ID
func seedChannelWithDir(t *testing.T) int64 {
	t.Helper()
	const channelID = int64(-1001)
	if _, err := channel.ChannelApp.CreateTGChannel(channelID, "测试频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(channelID, "资料", "", nil, true, 0); err != nil {
		t.Fatalf("add dir: %v", err)
	}
	return channelID
}

// useConfigFile 创建默认配置文件并加载为运行期配置（提供可写回的配置文件路径）
func useConfigFile(t *testing.T) *config.Config {
	t.Helper()
	cfg, _ := useConfigFileWithPath(t)
	return cfg
}

// useConfigFileWithPath 创建默认配置文件并加载为运行期配置，同时返回配置文件路径
func useConfigFileWithPath(t *testing.T) (*config.Config, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := config.WriteDefault(path); err != nil {
		t.Fatalf("write default config: %v", err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	useConfig(t, cfg)
	return cfg, path
}

// countSettingsRows 返回数据库 settings 表当前记录数
func countSettingsRows(t *testing.T) int64 {
	t.Helper()
	var count int64
	if err := config.DB.Model(&model.Setting{}).Count(&count).Error; err != nil {
		t.Fatalf("count settings: %v", err)
	}
	return count
}

// useConfig 注入运行期配置，测试结束后恢复
func useConfig(t *testing.T, cfg *config.Config) {
	t.Helper()
	prev := config.C
	config.C = cfg
	t.Cleanup(func() { config.C = prev })
}

// performUpdateSettings 以 JSON 请求体调用 UpdateSettings，返回解析后的响应
func performUpdateSettings(t *testing.T, body string) response.Response {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/system/settings", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	(&SystemApi{}).UpdateSettings(c)

	if w.Code != http.StatusOK {
		t.Fatalf("unexpected http status %d: %s", w.Code, w.Body.String())
	}
	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v (%s)", err, w.Body.String())
	}
	return resp
}

// performGetSettings 调用 GetSettings，返回解析后的响应
func performGetSettings(t *testing.T) response.Response {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/system/settings", nil)
	(&SystemApi{}).GetSettings(c)

	if w.Code != http.StatusOK {
		t.Fatalf("unexpected http status %d: %s", w.Code, w.Body.String())
	}
	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v (%s)", err, w.Body.String())
	}
	return resp
}

// decodeSettings 从 UpdateSettings/GetSettings 响应中解析系统设置视图
func decodeSettings(t *testing.T, resp response.Response) response.SystemSettings {
	t.Helper()
	payload, err := json.Marshal(resp.Data)
	if err != nil {
		t.Fatalf("marshal response data: %v", err)
	}
	var settings response.SystemSettings
	if err := json.Unmarshal(payload, &settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	return settings
}

func TestBuildWebDAVSettingDedicatedAccount(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.WebDAV = config.WebDAVConfig{Enabled: true, Prefix: "/dav", Username: "  bob  ", Password: "s3cret"}
	useConfig(t, cfg)

	view := buildWebDAVSetting(nil)
	if !view.Enabled || view.Prefix != "/dav" || view.Username != "bob" || view.Password != "s3cret" || view.SystemAccount {
		t.Fatalf("unexpected webdav view: %+v", view)
	}
}

func TestBuildWebDAVSettingFallsBackToSystemAccount(t *testing.T) {
	// 没有 webdav 配置段（旧配置）且数据库为空：展示启动参数中的系统账户用户名
	cfg := config.DefaultConfig()
	cfg.WebDAV = config.WebDAVConfig{}
	cfg.Auth.User = "envuser"
	useConfig(t, cfg)
	prevDB := config.DB
	config.DB = nil
	t.Cleanup(func() { config.DB = prevDB })

	view := buildWebDAVSetting(nil)
	if view.Enabled {
		t.Fatal("expected webdav disabled by default")
	}
	if view.Prefix != config.DefaultWebDAVPrefix {
		t.Fatalf("expected default prefix, got %q", view.Prefix)
	}
	if !view.SystemAccount || view.Username != "envuser" || view.Password != "" {
		t.Fatalf("expected system account fallback, got %+v", view)
	}
}

func TestBuildWebDAVSettingUsesAccountTable(t *testing.T) {
	setupSettingsTestDB(t)
	cfg := config.DefaultConfig()
	cfg.Auth.User = "envuser"
	useConfig(t, cfg)
	if err := config.DB.Create(&model.Account{Username: "admin", PasswordHash: "$2a$10$x"}).Error; err != nil {
		t.Fatalf("create account: %v", err)
	}

	view := buildWebDAVSetting(nil)
	if !view.SystemAccount || view.Username != "admin" {
		t.Fatalf("expected account username admin, got %+v", view)
	}
}

func TestBuildWebDAVSettingIncludesScope(t *testing.T) {
	setupSettingsTestDB(t)
	useConfig(t, config.DefaultConfig())
	channelID := seedChannelWithDir(t)

	view := buildWebDAVSetting(&model.WebDAVScopeSettings{ChannelID: channelID, Directory: "/资料"})
	if view.ChannelID != channelID || view.ChannelName != "测试频道" || view.Directory != "/资料" {
		t.Fatalf("unexpected webdav scope view: %+v", view)
	}
	if !view.DirectoryExists || view.DirectoryID == "" {
		t.Fatalf("expected existing directory info, got %+v", view)
	}

	// 频道存在但目录已不存在：频道名照常展示，目录标记为不存在
	stale := buildWebDAVSetting(&model.WebDAVScopeSettings{ChannelID: channelID, Directory: "/不存在"})
	if stale.ChannelName != "测试频道" || stale.DirectoryExists || stale.DirectoryID != "" {
		t.Fatalf("unexpected stale directory view: %+v", stale)
	}

	// 频道已被删除：频道与目录信息都不可用
	missing := buildWebDAVSetting(&model.WebDAVScopeSettings{ChannelID: -9999, Directory: "/资料"})
	if missing.ChannelName != "" || missing.DirectoryExists {
		t.Fatalf("unexpected missing channel view: %+v", missing)
	}
}

func TestUpdateSettingsRejectsEmptyBody(t *testing.T) {
	setupSettingsTestDB(t)
	useConfig(t, config.DefaultConfig())

	if resp := performUpdateSettings(t, `{}`); resp.Code != response.Error {
		t.Fatalf("expected error for empty settings request, got %+v", resp)
	}
	if resp := performUpdateSettings(t, `not-json`); resp.Code != response.Error {
		t.Fatalf("expected error for invalid json, got %+v", resp)
	}
}

func TestUpdateSettingsWebDAVEnableRequiresChannel(t *testing.T) {
	setupSettingsTestDB(t)
	useConfigFile(t)

	// 尚未选择频道/目录时开启：返回错误，开关保持关闭，也不写入挂载范围
	resp := performUpdateSettings(t, `{"webdav":{"enabled":true}}`)
	if resp.Code != response.Error || !strings.Contains(resp.Message, "频道") {
		t.Fatalf("expected channel validation error, got %+v", resp)
	}
	if config.WebDAVEnabled() {
		t.Fatal("webdav switch must stay disabled after failed save")
	}
	if savedChannelID, directory := config.WebDAVScopeSettings(); savedChannelID != 0 || directory != "" {
		t.Fatalf("webdav scope should not be saved when validation fails, got channel %d dir %q", savedChannelID, directory)
	}
	if count := countSettingsRows(t); count != 0 {
		t.Fatalf("webdav settings must not be written to database, got %d settings rows", count)
	}
}

func TestUpdateSettingsWebDAVRejectsMissingDirectory(t *testing.T) {
	setupSettingsTestDB(t)
	useConfigFile(t)
	channelID := seedChannelWithDir(t)

	resp := performUpdateSettings(t,
		`{"webdav":{"enabled":true,"channel_id":`+strconv.FormatInt(channelID, 10)+`,"directory":"/不存在"}}`)
	if resp.Code != response.Error || !strings.Contains(resp.Message, "目录不存在") {
		t.Fatalf("expected directory validation error, got %+v", resp)
	}
	if config.WebDAVEnabled() {
		t.Fatal("webdav switch must stay disabled after failed save")
	}
}

func TestUpdateSettingsWebDAVUpdatesScopeWhenDisabled(t *testing.T) {
	setupSettingsTestDB(t)
	useConfigFile(t)
	channelID := seedChannelWithDir(t)

	// 关闭状态下仍可调整挂载范围：范围写入本地配置文件 webdav 段（目录路径会被归一化），开关保持 enabled: false
	resp := performUpdateSettings(t,
		`{"webdav":{"enabled":false,"channel_id":`+strconv.FormatInt(channelID, 10)+`,"directory":" /资料/ "}}`)
	if resp.Code != response.Success {
		t.Fatalf("update settings: %+v", resp)
	}
	if config.WebDAVEnabled() {
		t.Fatal("webdav should stay disabled")
	}
	settings := decodeSettings(t, resp)
	if settings.WebDAV.ChannelID != channelID || settings.WebDAV.Directory != "/资料" || !settings.WebDAV.DirectoryExists {
		t.Fatalf("expected normalized scope in response, got %+v", settings.WebDAV)
	}
	if savedChannelID, directory := config.WebDAVScopeSettings(); savedChannelID != channelID || directory != "/资料" {
		t.Fatalf("expected scope saved to local config, got channel %d dir %q", savedChannelID, directory)
	}
	if count := countSettingsRows(t); count != 0 {
		t.Fatalf("webdav settings must not be written to database, got %d settings rows", count)
	}
}

func TestUpdateSettingsWebDAVCannotSaveConfigFile(t *testing.T) {
	setupSettingsTestDB(t)
	// 测试环境不是通过配置文件加载的配置：挂载范围校验通过后写回配置文件失败，接口返回错误且开关保持关闭
	useConfig(t, config.DefaultConfig())
	channelID := seedChannelWithDir(t)

	resp := performUpdateSettings(t,
		`{"webdav":{"enabled":true,"channel_id":`+strconv.FormatInt(channelID, 10)+`,"directory":"/资料"}}`)
	if resp.Code != response.Error {
		t.Fatalf("expected error when config file cannot be written, got %+v", resp)
	}
	if config.WebDAVEnabled() {
		t.Fatal("webdav switch must stay disabled after failed save")
	}
}

func TestUpdateSettingsWebDAVWritesBackConfigFile(t *testing.T) {
	setupSettingsTestDB(t)
	channelID := seedChannelWithDir(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := config.WriteDefault(path); err != nil {
		t.Fatalf("write default config: %v", err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	useConfig(t, cfg)

	// 只提交 webdav 段（兼容只提交部分设置项的客户端）：访客配置保持原值
	resp := performUpdateSettings(t,
		`{"webdav":{"enabled":true,"channel_id":`+strconv.FormatInt(channelID, 10)+`,"directory":"/资料"}}`)
	if resp.Code != response.Success {
		t.Fatalf("update settings: %+v", resp)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "  enabled: true") {
		t.Fatalf("expected webdav enabled written to config file:\n%s", data)
	}
	reloaded, err := config.Parse(data)
	if err != nil || !reloaded.WebDAV.Enabled {
		t.Fatalf("expected reloaded config webdav enabled: %+v (%v)", reloaded, err)
	}
	settings := decodeSettings(t, resp)
	if !settings.WebDAV.Enabled {
		t.Fatalf("expected response webdav enabled, got %+v", settings)
	}
	if settings.WebDAV.ChannelID != channelID || settings.WebDAV.ChannelName != "测试频道" ||
		settings.WebDAV.Directory != "/资料" || !settings.WebDAV.DirectoryExists {
		t.Fatalf("expected webdav scope in response, got %+v", settings.WebDAV)
	}
	if settings.Guest.Enabled {
		t.Fatalf("guest settings should not be changed, got %+v", settings.Guest)
	}
	// 再次读取系统设置：挂载范围已持久化
	if got := decodeSettings(t, performGetSettings(t)); got.WebDAV.ChannelID != channelID || got.WebDAV.Directory != "/资料" {
		t.Fatalf("expected persisted webdav scope, got %+v", got.WebDAV)
	}
}

func TestUpdateSettingsWebDAVKeepsSavedScopeWhenOnlySwitchSubmitted(t *testing.T) {
	setupSettingsTestDB(t)
	channelID := seedChannelWithDir(t)
	useConfigFile(t)
	scopeBody := `{"webdav":{"enabled":true,"channel_id":` + strconv.FormatInt(channelID, 10) + `,"directory":"/资料"}}`
	if resp := performUpdateSettings(t, scopeBody); resp.Code != response.Success {
		t.Fatalf("save webdav scope: %+v", resp)
	}

	// 只提交开关（兼容旧客户端）：沿用已保存的挂载范围
	resp := performUpdateSettings(t, `{"webdav":{"enabled":false}}`)
	if resp.Code != response.Success {
		t.Fatalf("disable webdav: %+v", resp)
	}
	settings := decodeSettings(t, resp)
	if settings.WebDAV.Enabled || settings.WebDAV.ChannelID != channelID || settings.WebDAV.Directory != "/资料" {
		t.Fatalf("expected scope kept when disabling, got %+v", settings.WebDAV)
	}

	resp = performUpdateSettings(t, `{"webdav":{"enabled":true}}`)
	if resp.Code != response.Success {
		t.Fatalf("re-enable webdav with saved scope: %+v", resp)
	}
	if settings := decodeSettings(t, resp); !settings.WebDAV.Enabled || settings.WebDAV.ChannelID != channelID {
		t.Fatalf("expected saved scope reused when enabling, got %+v", settings.WebDAV)
	}

	// 已保存的目录被删除后：只提交开关开启会被拒绝
	scopeDir, err := file.FileApp.GetFileInfoByName(channelID, "资料", nil)
	if err != nil || scopeDir == nil {
		t.Fatalf("load scope dir: %+v (%v)", scopeDir, err)
	}
	if err := config.DB.Where("id = ?", scopeDir.ID).Delete(&model.File{}).Error; err != nil {
		t.Fatalf("delete scope dir: %v", err)
	}
	if resp := performUpdateSettings(t, `{"webdav":{"enabled":false}}`); resp.Code != response.Success {
		t.Fatalf("disable webdav after dir removed: %+v", resp)
	}
	if resp := performUpdateSettings(t, `{"webdav":{"enabled":true}}`); resp.Code != response.Error {
		t.Fatalf("expected error when saved directory is gone, got %+v", resp)
	}
}

func TestUpdateSettingsGuestWritesBackConfigFile(t *testing.T) {
	setupSettingsTestDB(t)
	channelID := seedChannelWithDir(t)
	cfg, path := useConfigFileWithPath(t)

	// 访客配置写回本地配置文件 guest 段（目录路径会被归一化），不写入数据库
	body := `{"guest":{"enabled":true,"channel_id":` + strconv.FormatInt(channelID, 10) + `,"directory":" /资料/ "}}`
	resp := performUpdateSettings(t, body)
	if resp.Code != response.Success {
		t.Fatalf("update settings: %+v", resp)
	}
	settings := decodeSettings(t, resp)
	if !settings.Guest.Enabled || settings.Guest.ChannelID != channelID || settings.Guest.Directory != "/资料" {
		t.Fatalf("expected normalized guest config in response, got %+v", settings.Guest)
	}
	if guest := config.GuestAccess(); !guest.Enabled || guest.ChannelID != channelID || guest.Directory != "/资料" {
		t.Fatalf("expected runtime guest config updated, got %+v", guest)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	reloaded, err := config.Parse(data)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	if !reloaded.Guest.Enabled || reloaded.Guest.ChannelID != channelID || reloaded.Guest.Directory != "/资料" {
		t.Fatalf("expected guest section persisted in config file: %+v\n%s", reloaded.Guest, data)
	}
	if count := countSettingsRows(t); count != 0 {
		t.Fatalf("guest settings must not be written to database, got %d settings rows", count)
	}
	if !cfg.Guest.Enabled {
		t.Fatalf("expected loaded config instance updated, got %+v", cfg.Guest)
	}

	// 目录已被删除后仍然可以关闭访客访问（关闭时不校验历史配置）
	scopeDir, err := file.FileApp.GetFileInfoByName(channelID, "资料", nil)
	if err != nil || scopeDir == nil {
		t.Fatalf("load scope dir: %+v (%v)", scopeDir, err)
	}
	if err := config.DB.Where("id = ?", scopeDir.ID).Delete(&model.File{}).Error; err != nil {
		t.Fatalf("delete scope dir: %v", err)
	}
	if resp := performUpdateSettings(t, body); resp.Code != response.Error {
		t.Fatalf("expected error when enabling with deleted directory, got %+v", resp)
	}
	disableBody := `{"guest":{"enabled":false,"channel_id":` + strconv.FormatInt(channelID, 10) + `,"directory":"/资料"}}`
	if resp := performUpdateSettings(t, disableBody); resp.Code != response.Success {
		t.Fatalf("disable guest after dir removed: %+v", resp)
	}
	if config.GuestAccess().Enabled {
		t.Fatal("expected guest access disabled in runtime config")
	}
}
