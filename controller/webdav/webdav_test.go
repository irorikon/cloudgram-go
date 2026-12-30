package webdav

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
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const testChannelID = int64(-1002)

// setupWebDAVControllerTest 准备测试数据库、频道目录与已开启的 WebDAV 配置，挂载范围为 /docs 目录
func setupWebDAVControllerTest(t *testing.T, dedicatedUser, dedicatedPass string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "webdav.db")), &gorm.Config{})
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
	cfg.WebDAV.Username = dedicatedUser
	cfg.WebDAV.Password = dedicatedPass
	prevC := config.C
	config.C = cfg
	t.Cleanup(func() {
		config.C = prevC
		config.SetConfigFilePath(prevPath)
	})

	if _, err := channel.ChannelApp.CreateTGChannel(testChannelID, "频道A"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	docsDir, err := file.FileApp.AddFileInfo(testChannelID, "docs", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add docs dir: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(testChannelID, "private", "", nil, true, 0); err != nil {
		t.Fatalf("add private dir: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(testChannelID, "readme.txt", "text/plain", &docsDir.ID, false, 10); err != nil {
		t.Fatalf("add readme: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(testChannelID, "evil.html", "text/html", &docsDir.ID, false, 0); err != nil {
		t.Fatalf("add evil html: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(testChannelID, "sub", "", &docsDir.ID, true, 0); err != nil {
		t.Fatalf("add sub dir: %v", err)
	}
	if err := settingsService.SaveWebDAVScope(&model.WebDAVScopeSettings{
		ChannelID: testChannelID,
		Directory: "/docs",
	}); err != nil {
		t.Fatalf("save webdav scope: %v", err)
	}
}

// performWebDAVRequest 以指定请求方法、路径与 Basic 认证调用 WebDAV 处理器
func performWebDAVRequest(t *testing.T, method, path, user, pass, body, depth string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, strings.NewReader(body))
	if depth != "" {
		c.Request.Header.Set("Depth", depth)
	}
	if user != "" || pass != "" {
		c.Request.SetBasicAuth(user, pass)
	}
	(&WebDAVApi{}).Serve(c)
	return w
}

const propfindBody = `<?xml version="1.0" encoding="utf-8"?>` +
	`<D:propfind xmlns:D="DAV:"><D:prop><D:resourcetype/><D:getcontentlength/></D:prop></D:propfind>`

func TestWebDAVDisabledReturnsNotFound(t *testing.T) {
	cfg := config.DefaultConfig()
	prev := config.C
	config.C = cfg
	t.Cleanup(func() { config.C = prev })
	prevDB := config.DB
	config.DB = nil
	t.Cleanup(func() { config.DB = prevDB })

	w := performWebDAVRequest(t, http.MethodOptions, "/webdav/", "dav", "pass", "", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when webdav disabled, got %d: %s", w.Code, w.Body.String())
	}
}

func TestWebDAVRequiresBasicAuth(t *testing.T) {
	setupWebDAVControllerTest(t, "dav", "davpass")

	w := performWebDAVRequest(t, "PROPFIND", "/webdav/", "", "", propfindBody, "1")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without credentials, got %d", w.Code)
	}
	if !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Basic ") {
		t.Fatalf("expected Basic challenge, got %q", w.Header().Get("WWW-Authenticate"))
	}

	w = performWebDAVRequest(t, "PROPFIND", "/webdav/", "dav", "wrong", propfindBody, "1")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d", w.Code)
	}
	w = performWebDAVRequest(t, "PROPFIND", "/webdav/", "other", "davpass", propfindBody, "1")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong username, got %d", w.Code)
	}
}

func TestWebDAVDedicatedAccountOptions(t *testing.T) {
	setupWebDAVControllerTest(t, "dav", "davpass")

	w := performWebDAVRequest(t, http.MethodOptions, "/webdav/", "dav", "davpass", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for OPTIONS, got %d: %s", w.Code, w.Body.String())
	}
	// 只宣告 class 1（不含锁）与只读方法列表，客户端据此识别为只读挂载
	if got := w.Header().Get("DAV"); got != "1" {
		t.Fatalf("expected DAV: 1, got %q", got)
	}
	if got := w.Header().Get("Allow"); got != "OPTIONS, PROPFIND, GET, HEAD" {
		t.Fatalf("expected read-only Allow header, got %q", got)
	}
}

func TestWebDAVReadOnlyMount(t *testing.T) {
	setupWebDAVControllerTest(t, "dav", "davpass")

	// 写入、复制/移动、加锁、修改属性类方法统一返回 405，并带上只读的 Allow 头
	for _, method := range []string{"PUT", "DELETE", "MKCOL", "COPY", "MOVE", "LOCK", "UNLOCK", "PROPPATCH", "POST", "PATCH"} {
		w := performWebDAVRequest(t, method, "/webdav/readme.txt", "dav", "davpass", "", "")
		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405 for %s on read-only mount, got %d: %s", method, w.Code, w.Body.String())
		}
		if got := w.Header().Get("Allow"); got != "OPTIONS, PROPFIND, GET, HEAD" {
			t.Fatalf("expected read-only Allow header for %s, got %q", method, got)
		}
	}

	// PROPFIND allprop 不向客户端宣告任何锁能力（supportedlock / lockdiscovery 为空）
	const allpropBody = `<?xml version="1.0" encoding="utf-8"?>` +
		`<D:propfind xmlns:D="DAV:"><D:allprop/></D:propfind>`
	w := performWebDAVRequest(t, "PROPFIND", "/webdav/", "dav", "davpass", allpropBody, "1")
	if w.Code != http.StatusMultiStatus {
		t.Fatalf("expected 207 for PROPFIND allprop, got %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if strings.Contains(body, "lockentry") || strings.Contains(body, "lockscope") {
		t.Fatalf("read-only mount should not advertise write locks: %s", body)
	}
	if !strings.Contains(body, "<D:supportedlock></D:supportedlock>") {
		t.Fatalf("expected empty supportedlock in PROPFIND allprop: %s", body)
	}
}

func TestWebDAVDedicatedAccountPropfind(t *testing.T) {
	setupWebDAVControllerTest(t, "dav", "davpass")

	w := performWebDAVRequest(t, "PROPFIND", "/webdav/", "dav", "davpass", propfindBody, "1")
	if w.Code != http.StatusMultiStatus {
		t.Fatalf("expected 207 for PROPFIND, got %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, "/webdav/") || !strings.Contains(body, "/webdav/readme.txt") ||
		!strings.Contains(body, "/webdav/sub/") {
		t.Fatalf("unexpected PROPFIND body: %s", body)
	}
	// 挂载范围之外的根目录内容（频道下的 private 目录）不会出现在列表中
	if strings.Contains(body, "private") {
		t.Fatalf("out-of-scope entries should not be listed: %s", body)
	}

	// 挂载范围之外的目录不可见
	if w := performWebDAVRequest(t, "PROPFIND", "/webdav/private/", "dav", "davpass", propfindBody, "1"); w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for out-of-scope directory, got %d: %s", w.Code, w.Body.String())
	}

	// 只读挂载拒绝写入类方法
	if w := performWebDAVRequest(t, "MKCOL", "/webdav/newdir", "dav", "davpass", "", ""); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for MKCOL on read-only mount, got %d: %s", w.Code, w.Body.String())
	}
}

func TestWebDAVSystemAccountFallback(t *testing.T) {
	// 未配置 webdav.username/password 时沿用系统账户登录
	setupWebDAVControllerTest(t, "", "")
	hash, err := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := config.DB.Create(&model.Account{Username: "admin", PasswordHash: string(hash)}).Error; err != nil {
		t.Fatalf("create account: %v", err)
	}

	w := performWebDAVRequest(t, "PROPFIND", "/webdav/", "admin", "secret123", propfindBody, "1")
	if w.Code != http.StatusMultiStatus {
		t.Fatalf("expected 207 with system account, got %d: %s", w.Code, w.Body.String())
	}
	w = performWebDAVRequest(t, "PROPFIND", "/webdav/", "admin", "wrong", propfindBody, "1")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong system account password, got %d", w.Code)
	}
}

func TestWebDAVForcesAttachmentForUnsafeTypes(t *testing.T) {
	setupWebDAVControllerTest(t, "dav", "davpass")

	// HTML 等可执行类型：强制作为附件下载并附加 sandbox CSP
	w := performWebDAVRequest(t, http.MethodGet, "/webdav/evil.html", "dav", "davpass", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for html download, got %d: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("expected text/html content type, got %q", got)
	}
	if got := w.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
		t.Fatalf("expected attachment disposition, got %q", got)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
		t.Fatalf("expected sandbox CSP, got %q", got)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff, got %q", got)
	}

	// 普通文本保持内联可读，不附加强制下载
	w = performWebDAVRequest(t, http.MethodGet, "/webdav/readme.txt", "dav", "davpass", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for text download, got %d: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Content-Disposition"); got != "" {
		t.Fatalf("expected no forced disposition for text, got %q", got)
	}
}

func TestWebDAVScopeMissingReturnsNotFound(t *testing.T) {
	// 已开启开关但本地配置文件中的挂载范围已被清空：返回 404，不暴露文件
	setupWebDAVControllerTest(t, "", "")
	if err := config.SaveWebDAVScope(0, ""); err != nil {
		t.Fatalf("clear webdav scope: %v", err)
	}
	w := performWebDAVRequest(t, "PROPFIND", "/webdav/", "", "", propfindBody, "1")
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 without mount scope, got %d: %s", w.Code, w.Body.String())
	}
}
