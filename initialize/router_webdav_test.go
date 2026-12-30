package initialize

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service/channel"
	"github.com/irorikon/cloudgram-go/service/file"
	"github.com/irorikon/cloudgram-go/service/settings"
	"gorm.io/gorm"
)

// TestWebDAVMountThroughFullRouter 通过完整路由栈验证 WebDAV 挂载：
// OPTIONS 不被全局 CORS 预检拦截、WebDAV 扩展方法 PROPFIND 已注册、Basic 认证与挂载范围生效
func TestWebDAVMountThroughFullRouter(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "webdav-router.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Setting{}, &model.Account{}, &model.Channel{}, &model.File{}, &model.FileChunk{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	prevDB := config.DB
	config.DB = db
	t.Cleanup(func() { config.DB = prevDB })

	// WebDAV 开关与挂载范围保存在本地配置文件，需要可写回的配置文件路径
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := config.WriteDefault(path); err != nil {
		t.Fatalf("write default config: %v", err)
	}
	prevPath := config.ConfigFilePath()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.WebDAV.Enabled = true
	cfg.WebDAV.Username = "dav"
	cfg.WebDAV.Password = "davpass"
	prevC := config.C
	prevRouters := config.Routers
	config.C = cfg
	t.Cleanup(func() {
		config.C = prevC
		config.Routers = prevRouters
		config.SetConfigFilePath(prevPath)
	})

	const channelID = int64(-1003)
	if _, err := channel.ChannelApp.CreateTGChannel(channelID, "路由频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	docsDir, err := file.FileApp.AddFileInfo(channelID, "docs", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add docs dir: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(channelID, "a.txt", "text/plain", &docsDir.ID, false, 3); err != nil {
		t.Fatalf("add file: %v", err)
	}
	svc := settings.SettingsService{}
	if err := svc.SaveWebDAVScope(&model.WebDAVScopeSettings{ChannelID: channelID, Directory: "/docs"}); err != nil {
		t.Fatalf("save webdav scope: %v", err)
	}

	gin.SetMode(gin.TestMode)
	engine := Routers()

	// OPTIONS：全局 CORS 中间件跳过 WebDAV 路径的预检拦截，由 WebDAV 处理器返回 DAV 能力
	req := httptest.NewRequest(http.MethodOptions, "/webdav/", nil)
	req.SetBasicAuth("dav", "davpass")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK || recorder.Header().Get("DAV") == "" {
		t.Fatalf("expected 200 with DAV header for OPTIONS, got %d headers=%v", recorder.Code, recorder.Header())
	}

	// PROPFIND：WebDAV 扩展方法已注册，返回 207 并列出挂载目录下的文件
	const propfindBody = `<?xml version="1.0" encoding="utf-8"?>` +
		`<D:propfind xmlns:D="DAV:"><D:prop><D:resourcetype/></D:prop></D:propfind>`
	req = httptest.NewRequest("PROPFIND", "/webdav/", strings.NewReader(propfindBody))
	req.Header.Set("Depth", "1")
	req.SetBasicAuth("dav", "davpass")
	recorder = httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusMultiStatus || !strings.Contains(recorder.Body.String(), "/webdav/a.txt") {
		t.Fatalf("expected 207 listing mounted files, got %d: %s", recorder.Code, recorder.Body.String())
	}

	// 未通过认证：401（带 WWW-Authenticate）
	recorder = httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest("PROPFIND", "/webdav/", nil))
	if recorder.Code != http.StatusUnauthorized || recorder.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("expected 401 challenge, got %d headers=%v", recorder.Code, recorder.Header())
	}

	// 写入请求：路由已注册并交由处理器拒绝，返回 405 + 只读的 Allow 头
	req = httptest.NewRequest("PUT", "/webdav/a.txt", strings.NewReader("x"))
	req.SetBasicAuth("dav", "davpass")
	recorder = httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != "OPTIONS, PROPFIND, GET, HEAD" {
		t.Fatalf("expected 405 with read-only Allow header for PUT, got %d headers=%v", recorder.Code, recorder.Header())
	}
}
