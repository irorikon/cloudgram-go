// Package webdav 提供 WebDAV 挂载端点：按系统设置中配置的频道与目录只读访问文件库。
package webdav

import (
	"bytes"
	"context"
	"crypto/subtle"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/service"
	"github.com/irorikon/cloudgram-go/service/account"
	webdavfs "github.com/irorikon/cloudgram-go/service/webdav"
	"github.com/irorikon/cloudgram-go/utils"
	xwebdav "golang.org/x/net/webdav"
)

type WebDAVApi struct{}

// webdavLockSystem 进程内锁管理器：只读挂载不使用锁（LOCK / UNLOCK 统一返回 405），
// 但 x/net/webdav.Handler 要求 LockSystem 非空，因此提供一个包级单例
var webdavLockSystem = xwebdav.NewMemLS()

// allowedMethods 只读挂载对外提供的方法：OPTIONS 响应与所有响应的 Allow 头都使用它，
// 客户端据此把挂载识别为只读（不含 PUT / DELETE / MKCOL / MOVE / LOCK 等写方法）
const allowedMethods = "OPTIONS, PROPFIND, GET, HEAD"

// readMethods 只读挂载允许的方法；其余方法（写入、复制/移动、加锁/解锁、修改属性等）一律返回 405
var readMethods = map[string]bool{
	http.MethodOptions: true,
	"PROPFIND":         true,
	http.MethodGet:     true,
	http.MethodHead:    true,
}

var settingsService = service.ServiceGroupApp.SettingsServiceGroup.SettingsService

// Serve 处理 WebDAV 挂载路径下的全部请求：
//   - WebDAV 未开启、未选择频道或挂载范围失效：返回 404（不暴露挂载内容）
//   - 未通过 Basic 认证：返回 401 并提示客户端弹出登录框
//   - 写入与加锁类方法：返回 405 Method Not Allowed 并带 Allow 头，明确告知该挂载为只读
//   - 只读方法（OPTIONS / PROPFIND / GET / HEAD）：交给 WebDAV 处理器，在挂载范围内浏览目录、下载文件
func (a *WebDAVApi) Serve(c *gin.Context) {
	scope, err := settingsService.ResolveWebDAVScope()
	if err != nil {
		c.String(http.StatusNotFound, "WebDAV 未开启")
		return
	}
	if !authorizeWebDAV(c) {
		c.Header("WWW-Authenticate", `Basic realm="CloudGram WebDAV", charset="UTF-8"`)
		c.String(http.StatusUnauthorized, "Unauthorized")
		return
	}
	// 只读挂载：所有响应都带上 Allow 头，客户端可随时确认支持的方法
	c.Header("Allow", allowedMethods)
	if !readMethods[c.Request.Method] {
		c.String(http.StatusMethodNotAllowed, "只读挂载不支持该方法")
		return
	}
	// OPTIONS 直接由本处理器响应（全局 CORS 中间件已跳过 WebDAV 路径的 OPTIONS 拦截）：
	// 只宣告 class 1（不含锁），配合 Allow 头说明这是只读挂载
	if c.Request.Method == http.MethodOptions {
		c.Header("DAV", "1")
		c.Header("MS-Author-Via", "DAV")
		c.Status(http.StatusOK)
		return
	}

	fs := webdavfs.NewFileSystem(scope)
	handler := &xwebdav.Handler{
		Prefix:     config.WebDAVPrefix(),
		FileSystem: fs,
		LockSystem: webdavLockSystem,
		Logger: func(r *http.Request, err error) {
			if err != nil {
				logger.SysErrorF("webdav %s %s failed: %v", r.Method, r.URL.Path, err)
			}
		},
	}
	if c.Request.Method == "PROPFIND" {
		serveReadOnlyPropfind(c, handler)
		return
	}
	// 与 /api 文件流保持一致：可被浏览器内联执行的类型强制作为附件下载并附加 sandbox CSP，
	// 避免通过 WebDAV 地址直接打开 HTML/SVG 等文件时在本站源下执行脚本
	hardenWebDAVDownload(c, fs)
	handler.ServeHTTP(c.Writer, c.Request)
}

// hardenWebDAVDownload 为 GET/HEAD 下载的 HTML/SVG/XML/脚本类文件设置强制附件与 sandbox CSP
func hardenWebDAVDownload(c *gin.Context, fs *webdavfs.FileSystem) {
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		return
	}
	name := strings.TrimPrefix(c.Request.URL.Path, config.WebDAVPrefix())
	info, err := fs.Stat(c.Request.Context(), name)
	if err != nil || info.IsDir() {
		return
	}
	typer, ok := info.(interface {
		ContentType(context.Context) (string, error)
	})
	if !ok {
		return
	}
	contentType, err := typer.ContentType(c.Request.Context())
	if err != nil || !utils.MustForceDownload(contentType) {
		return
	}
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", utils.ContentDisposition(info.Name(), true))
}

// supportedLockPattern 匹配 x/net/webdav 输出的 <D:supportedlock> 属性（其内容默认宣告支持写锁）
var supportedLockPattern = regexp.MustCompile(`(?s)<D:supportedlock>.*?</D:supportedlock>`)

// propfindResponse 缓存 PROPFIND 响应：只读挂载需要改写响应体后再输出
type propfindResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *propfindResponse) Header() http.Header { return w.header }

func (w *propfindResponse) WriteHeader(status int) { w.status = status }

func (w *propfindResponse) Write(p []byte) (int, error) { return w.body.Write(p) }

// serveReadOnlyPropfind 执行 PROPFIND 并把响应里的 supportedlock 置空：
// x/net/webdav 默认宣告「支持写锁」，与只读挂载矛盾；按 RFC 4918 空 supportedlock 表示资源不支持任何锁，
// 配合 Allow 头与写方法返回 405，共同向客户端表明这是只读挂载。
// 其余属性原样输出，响应体仅包含元数据，缓存在内存中改写。
func serveReadOnlyPropfind(c *gin.Context, handler http.Handler) {
	resp := &propfindResponse{header: c.Writer.Header(), status: http.StatusOK}
	handler.ServeHTTP(resp, c.Request)
	body := resp.body.Bytes()
	if resp.status == http.StatusMultiStatus && len(body) > 0 {
		body = supportedLockPattern.ReplaceAllLiteral(body, []byte("<D:supportedlock></D:supportedlock>"))
	}
	c.Status(resp.status)
	if len(body) > 0 {
		_, _ = c.Writer.Write(body)
	}
}

// authorizeWebDAV 校验 Basic 认证凭据：
// 配置了 webdav.username / webdav.password 时使用 WebDAV 专用账户，
// 否则沿用系统账户（与网页登录相同的用户名和密码）
func authorizeWebDAV(c *gin.Context) bool {
	username, password, ok := c.Request.BasicAuth()
	if !ok {
		return false
	}
	webdavCfg := config.WebDAVConfig{}
	if config.C != nil {
		webdavCfg = config.C.WebDAV
	}
	if dedicated := strings.TrimSpace(webdavCfg.Username); dedicated != "" {
		if webdavCfg.Password == "" {
			return false
		}
		userOK := subtle.ConstantTimeCompare([]byte(username), []byte(dedicated)) == 1
		passOK := subtle.ConstantTimeCompare([]byte(password), []byte(webdavCfg.Password)) == 1
		return userOK && passOK
	}
	if _, err := account.AccountApp.Authenticate(username, password); err != nil {
		return false
	}
	return true
}
