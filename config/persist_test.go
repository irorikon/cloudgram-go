package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useRuntimeConfig 注入运行期配置并保存快照，测试结束后恢复全局状态
func useRuntimeConfig(t *testing.T, cfg *Config) {
	t.Helper()
	prevPath := ConfigFilePath()
	prevC := C
	C = cfg
	t.Cleanup(func() {
		C = prevC
		SetConfigFilePath(prevPath)
	})
}

// newRuntimeConfigFile 创建默认配置文件并加载为运行期配置，提供可写回的配置文件路径
func newRuntimeConfigFile(t *testing.T) (path string, cfg *Config) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "config.yaml")
	if err := WriteDefault(path); err != nil {
		t.Fatalf("write default config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	useRuntimeConfig(t, cfg)
	return path, cfg
}

func TestSetSectionFieldInYAMLPreservesRestOfFile(t *testing.T) {
	content := "# 顶部注释\nserver:\n  listen: \":5244\"\n\nwebdav:\n  # 是否启用 WebDAV\n  enabled: false # 行尾注释\n  prefix: /dav\n\nlog:\n  path: \"\"\n"
	want := "# 顶部注释\nserver:\n  listen: \":5244\"\n\nwebdav:\n  # 是否启用 WebDAV\n  enabled: true # 行尾注释\n  prefix: /dav\n\nlog:\n  path: \"\"\n"
	updated, err := setSectionFieldInYAML([]byte(content), "webdav", "enabled", "true")
	if err != nil {
		t.Fatalf("set enabled: %v", err)
	}
	if string(updated) != want {
		t.Fatalf("unexpected yaml:\ngot:\n%s\nwant:\n%s", updated, want)
	}
	cfg, err := Parse(updated)
	if err != nil || !cfg.WebDAV.Enabled || cfg.WebDAV.Prefix != "/dav" {
		t.Fatalf("parse updated yaml: %+v (%v)", cfg, err)
	}
}

func TestSetSectionFieldInYAMLAppendsSection(t *testing.T) {
	content := "server:\n  listen: \":5244\"\n# 用户自己的注释\n"
	updated, err := setSectionFieldInYAML([]byte(content), "guest", "enabled", "true")
	if err != nil {
		t.Fatalf("set enabled: %v", err)
	}
	if !strings.HasPrefix(string(updated), content) {
		t.Fatalf("original content should be kept, got:\n%s", updated)
	}
	if !strings.HasSuffix(string(updated), "guest:\n  enabled: true\n") {
		t.Fatalf("expected appended guest section, got:\n%s", updated)
	}
	cfg, err := Parse(updated)
	if err != nil || !cfg.Guest.Enabled {
		t.Fatalf("parse updated yaml: %+v (%v)", cfg, err)
	}
}

func TestSetSectionFieldInYAMLInsertsMissingKey(t *testing.T) {
	// webdav 段存在但没有 enabled 键：插入到段内最后一个字段之后
	content := "webdav:\n  # 账户\n  prefix: /dav\n  username: bob\n  password: s3cret\n"
	want := "webdav:\n  # 账户\n  prefix: /dav\n  username: bob\n  password: s3cret\n  enabled: true\n"
	updated, err := setSectionFieldInYAML([]byte(content), "webdav", "enabled", "true")
	if err != nil {
		t.Fatalf("set enabled: %v", err)
	}
	if string(updated) != want {
		t.Fatalf("unexpected yaml:\ngot:\n%s\nwant:\n%s", updated, want)
	}
	if cfg, err := Parse(updated); err != nil || !cfg.WebDAV.Enabled {
		t.Fatalf("parse updated yaml: %+v (%v)", cfg, err)
	}

	// 段在文件中间（后面还有其它段）时同样插入到段末，后续段不受影响
	content = "webdav:\n  prefix: /dav\nlog:\n  path: \"\"\n"
	want = "webdav:\n  prefix: /dav\n  enabled: true\nlog:\n  path: \"\"\n"
	updated, err = setSectionFieldInYAML([]byte(content), "webdav", "enabled", "true")
	if err != nil {
		t.Fatalf("set enabled: %v", err)
	}
	if string(updated) != want {
		t.Fatalf("unexpected yaml:\ngot:\n%s\nwant:\n%s", updated, want)
	}

	// 段内只有注释、没有字段时：字段紧跟段首行插入
	content = "guest:\n  # 访客设置\nserver:\n  listen: \":5244\"\n"
	want = "guest:\n  enabled: true\n  # 访客设置\nserver:\n  listen: \":5244\"\n"
	updated, err = setSectionFieldInYAML([]byte(content), "guest", "enabled", "true")
	if err != nil {
		t.Fatalf("set enabled: %v", err)
	}
	if string(updated) != want {
		t.Fatalf("unexpected yaml:\ngot:\n%s\nwant:\n%s", updated, want)
	}
}
func TestSetSectionFieldInYAMLKeepsQuotedValueAndTrailingComment(t *testing.T) {
	// 旧值是含 " #" 的引号字符串：不能把字符串内部的 # 当注释
	content := "webdav:\n  directory: \"/旧 # 目录\" # 挂载目录\n  prefix: /dav\n"
	want := "webdav:\n  directory: \"/新/资料\" # 挂载目录\n  prefix: /dav\n"
	updated, err := setSectionFieldInYAML([]byte(content), "webdav", "directory", `"/新/资料"`)
	if err != nil {
		t.Fatalf("set directory: %v", err)
	}
	if string(updated) != want {
		t.Fatalf("unexpected yaml:\ngot:\n%s\nwant:\n%s", updated, want)
	}
	cfg, err := Parse(updated)
	if err != nil || cfg.WebDAV.Directory != "/新/资料" || cfg.WebDAV.Prefix != "/dav" {
		t.Fatalf("parse updated yaml: %+v (%v)", cfg, err)
	}
}

func TestSetSectionFieldInYAMLKeepsCRLF(t *testing.T) {
	content := "server:\r\n  listen: \":5244\"\r\nwebdav:\r\n  prefix: /dav\r\n"
	want := "server:\r\n  listen: \":5244\"\r\nwebdav:\r\n  prefix: /dav\r\n  enabled: true\r\n"
	updated, err := setSectionFieldInYAML([]byte(content), "webdav", "enabled", "true")
	if err != nil {
		t.Fatalf("set enabled: %v", err)
	}
	if string(updated) != want {
		t.Fatalf("unexpected yaml:\ngot:\n%q\nwant:\n%q", updated, want)
	}
}

func TestSetSectionFieldInYAMLRejectsFlowStyle(t *testing.T) {
	if _, err := setSectionFieldInYAML([]byte("webdav: {enabled: false, prefix: /dav}\n"), "webdav", "enabled", "true"); err == nil {
		t.Fatal("expected error for flow style webdav section")
	}
	if _, err := setSectionFieldInYAML([]byte("guest: {enabled: false}\n"), "guest", "enabled", "true"); err == nil {
		t.Fatal("expected error for flow style guest section")
	}
}

func TestSaveWebDAVEnabledWritesBackConfigFile(t *testing.T) {
	path, cfg := newRuntimeConfigFile(t)

	if WebDAVEnabled() || cfg.WebDAV.Enabled {
		t.Fatalf("expected webdav disabled by default, got %+v", cfg.WebDAV)
	}
	if err := SaveWebDAVEnabled(true); err != nil {
		t.Fatalf("save webdav enabled: %v", err)
	}
	if !WebDAVEnabled() || !cfg.WebDAV.Enabled {
		t.Fatal("expected runtime webdav enabled after save")
	}

	// 文件已写回，原有注释与其它字段保持不变
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "enabled: true") ||
		!strings.Contains(string(data), "是否启用 WebDAV") ||
		!strings.Contains(string(data), "listen: :5244") ||
		!strings.Contains(string(data), "guest:") {
		t.Fatalf("unexpected written config:\n%s", data)
	}
	reloaded, err := Parse(data)
	if err != nil {
		t.Fatalf("parse written config: %v", err)
	}
	if !reloaded.WebDAV.Enabled || reloaded.WebDAV.Prefix != DefaultWebDAVPrefix {
		t.Fatalf("unexpected written webdav config: %+v", reloaded.WebDAV)
	}
	if reloaded.Database.Type != "sqlite" {
		t.Fatalf("other config fields should be kept, got %+v", reloaded.Database)
	}

	// 再关闭：同样写回 false
	if err := SaveWebDAVEnabled(false); err != nil {
		t.Fatalf("save webdav disabled: %v", err)
	}
	if WebDAVEnabled() || cfg.WebDAV.Enabled {
		t.Fatal("expected runtime webdav disabled after second save")
	}
	reloaded, err = Load(path)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if reloaded.WebDAV.Enabled {
		t.Fatal("expected webdav disabled written to config file")
	}
}

func TestSaveGuestAccessWritesBackConfigFile(t *testing.T) {
	path, cfg := newRuntimeConfigFile(t)

	const channelID = int64(-1005)
	if err := SaveGuestAccess(true, channelID, "/资料/公共"); err != nil {
		t.Fatalf("save guest access: %v", err)
	}
	guest := GuestAccess()
	if !guest.Enabled || guest.ChannelID != channelID || guest.Directory != "/资料/公共" {
		t.Fatalf("unexpected runtime guest access: %+v", guest)
	}
	if cfg.Guest != guest {
		t.Fatalf("runtime config should be updated, got %+v", cfg.Guest)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "是否启用访客访问") || !strings.Contains(string(data), "listen: :5244") {
		t.Fatalf("unexpected written config:\n%s", data)
	}
	reloaded, err := Parse(data)
	if err != nil {
		t.Fatalf("parse written config: %v", err)
	}
	if !reloaded.Guest.Enabled || reloaded.Guest.ChannelID != channelID || reloaded.Guest.Directory != "/资料/公共" {
		t.Fatalf("unexpected written guest config: %+v", reloaded.Guest)
	}
	// webdav 段不受访客配置保存影响
	if reloaded.WebDAV.Enabled || reloaded.WebDAV.ChannelID != 0 || reloaded.WebDAV.Directory != "" {
		t.Fatalf("webdav config should be untouched, got %+v", reloaded.WebDAV)
	}

	// 关闭访客访问：开关写回 false，挂载的频道与目录保留
	if err := SaveGuestAccess(false, channelID, "/资料/公共"); err != nil {
		t.Fatalf("disable guest access: %v", err)
	}
	reloaded, err = Load(path)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if reloaded.Guest.Enabled || reloaded.Guest.ChannelID != channelID || reloaded.Guest.Directory != "/资料/公共" {
		t.Fatalf("unexpected disabled guest config: %+v", reloaded.Guest)
	}
}

func TestSaveWebDAVScopeWritesBackConfigFile(t *testing.T) {
	path, cfg := newRuntimeConfigFile(t)

	const channelID = int64(-1006)
	if err := SaveWebDAVScope(channelID, "/共享/子目录"); err != nil {
		t.Fatalf("save webdav scope: %v", err)
	}
	if gotChannelID, gotDirectory := WebDAVScopeSettings(); gotChannelID != channelID || gotDirectory != "/共享/子目录" {
		t.Fatalf("unexpected runtime webdav scope: %d %q", gotChannelID, gotDirectory)
	}
	if cfg.WebDAV.ChannelID != channelID || cfg.WebDAV.Directory != "/共享/子目录" {
		t.Fatalf("runtime config should be updated, got %+v", cfg.WebDAV)
	}
	// 保存挂载范围不改动开关与访问前缀
	if cfg.WebDAV.Enabled || cfg.WebDAV.Prefix != DefaultWebDAVPrefix {
		t.Fatalf("webdav enabled/prefix should be untouched, got %+v", cfg.WebDAV)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	reloaded, err := Parse(data)
	if err != nil {
		t.Fatalf("parse written config: %v", err)
	}
	if reloaded.WebDAV.ChannelID != channelID || reloaded.WebDAV.Directory != "/共享/子目录" ||
		reloaded.WebDAV.Enabled || reloaded.WebDAV.Prefix != DefaultWebDAVPrefix {
		t.Fatalf("unexpected written webdav config: %+v", reloaded.WebDAV)
	}
	if reloaded.Guest.Enabled || reloaded.Guest.ChannelID != 0 {
		t.Fatalf("guest config should be untouched, got %+v", reloaded.Guest)
	}
}

func TestSaveWebDAVEnabledLegacyConfigWithoutSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	legacy := "server:\n  listen: \":5244\"\n# 用户自己的注释\n"
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	useRuntimeConfig(t, cfg)
	if WebDAVEnabled() || GuestAccess().Enabled {
		t.Fatal("expected webdav/guest disabled for legacy config")
	}

	if err := SaveWebDAVEnabled(true); err != nil {
		t.Fatalf("save webdav enabled: %v", err)
	}
	if err := SaveGuestAccess(true, -1007, ""); err != nil {
		t.Fatalf("save guest access: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(data), "# 用户自己的注释") {
		t.Fatalf("expected legacy comment to be kept, got:\n%s", data)
	}
	reloaded, err := Parse(data)
	if err != nil {
		t.Fatalf("parse written config: %v", err)
	}
	if !reloaded.WebDAV.Enabled || reloaded.WebDAV.Prefix != DefaultWebDAVPrefix {
		t.Fatalf("unexpected written webdav config: %+v", reloaded.WebDAV)
	}
	if !reloaded.Guest.Enabled || reloaded.Guest.ChannelID != -1007 {
		t.Fatalf("unexpected written guest config: %+v", reloaded.Guest)
	}
}

func TestSaveSettingsFailuresKeepRuntimeValue(t *testing.T) {
	// 未通过配置文件加载配置：没有可写回的路径
	cfg := DefaultConfig()
	useRuntimeConfig(t, cfg)
	SetConfigFilePath("")
	if err := SaveWebDAVEnabled(true); err == nil {
		t.Fatal("expected error when config file path is unknown")
	}
	if err := SaveGuestAccess(true, -1008, "/资料"); err == nil {
		t.Fatal("expected error when config file path is unknown")
	}
	if err := SaveWebDAVScope(-1008, "/资料"); err == nil {
		t.Fatal("expected error when config file path is unknown")
	}
	if cfg.WebDAV.Enabled || GuestAccess().Enabled || cfg.Guest.ChannelID != 0 ||
		cfg.WebDAV.ChannelID != 0 || cfg.WebDAV.Directory != "" {
		t.Fatalf("runtime values should stay unchanged after failures, got %+v / %+v", cfg.WebDAV, cfg.Guest)
	}

	// 配置文件已被删除：写回失败且不修改内存值
	path, loaded := newRuntimeConfigFile(t)
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove config: %v", err)
	}
	if err := SaveWebDAVEnabled(true); err == nil {
		t.Fatal("expected error when config file is missing")
	}
	if err := SaveGuestAccess(true, -1008, "/资料"); err == nil {
		t.Fatal("expected error when config file is missing")
	}
	if err := SaveWebDAVScope(-1008, "/资料"); err == nil {
		t.Fatal("expected error when config file is missing")
	}
	if loaded.WebDAV.Enabled || GuestAccess().Enabled || loaded.Guest.ChannelID != 0 ||
		loaded.WebDAV.ChannelID != 0 || loaded.WebDAV.Directory != "" {
		t.Fatalf("runtime values should stay unchanged after failed writes, got %+v / %+v", loaded.WebDAV, loaded.Guest)
	}
}

func TestSaveSettingsIndependentPerConfigFile(t *testing.T) {
	// 两个运行环境各自使用自己的配置文件（可能共用同一个数据库）：保存设置只影响各自的配置文件
	pathA, _ := newRuntimeConfigFile(t)
	if err := SaveGuestAccess(true, -1011, "/环境A"); err != nil {
		t.Fatalf("save env A guest access: %v", err)
	}
	if err := SaveWebDAVEnabled(true); err != nil {
		t.Fatalf("save env A webdav enabled: %v", err)
	}

	pathB := filepath.Join(t.TempDir(), "config-b.yaml")
	if err := WriteDefault(pathB); err != nil {
		t.Fatalf("write env B config: %v", err)
	}
	cfgB, err := Load(pathB)
	if err != nil {
		t.Fatalf("load env B config: %v", err)
	}
	C = cfgB
	// 环境 B 默认关闭、未选择访客范围
	if GuestAccess().Enabled || WebDAVEnabled() {
		t.Fatal("env B should start with default disabled settings")
	}
	if err := SaveGuestAccess(true, -1012, "/环境B"); err != nil {
		t.Fatalf("save env B guest access: %v", err)
	}

	// 环境 A 的配置文件保持自己的设置，未被环境 B 覆盖
	reloadedA, err := Parse(mustReadFile(t, pathA))
	if err != nil {
		t.Fatalf("parse env A config: %v", err)
	}
	if !reloadedA.Guest.Enabled || reloadedA.Guest.ChannelID != -1011 || reloadedA.Guest.Directory != "/环境A" {
		t.Fatalf("env A guest config should be kept, got %+v", reloadedA.Guest)
	}
	if !reloadedA.WebDAV.Enabled {
		t.Fatal("env A webdav enabled should be kept")
	}
	reloadedB, err := Parse(mustReadFile(t, pathB))
	if err != nil {
		t.Fatalf("parse env B config: %v", err)
	}
	if !reloadedB.Guest.Enabled || reloadedB.Guest.ChannelID != -1012 || reloadedB.Guest.Directory != "/环境B" {
		t.Fatalf("unexpected env B guest config: %+v", reloadedB.Guest)
	}
	if reloadedB.WebDAV.Enabled {
		t.Fatal("env B webdav should stay disabled")
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}
