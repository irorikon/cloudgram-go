package initialize

import (
	"io/fs"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/middleware"
	"github.com/irorikon/cloudgram-go/router"
)

var staticFS fs.FS

// contentSecurityPolicy 前端入口页面的 CSP：
// 脚本只允许同源脚本（首屏主题逻辑放在 public/theme-init.js），样式允许内联（首屏背景色与组件样式），
// 图片/媒体/字体允许 blob:（本地预览与下载），禁止 object 插件与外部嵌套
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self' data: blob:; connect-src 'self'; " +
	"frame-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'"

func SetStaticFS(fs fs.FS) {
	staticFS = fs
}

// 初始化总路由
func Routers() *gin.Engine {
	Router := gin.New()
	Router.Use(gin.Recovery())
	if gin.Mode() == gin.DebugMode {
		Router.Use(gin.Logger())
	}
	// 可信代理：默认不信任任何代理头，避免客户端伪造 X-Forwarded-For 绕过限流与污染日志
	if err := Router.SetTrustedProxies(config.C.Server.TrustedProxies); err != nil {
		logger.SysErrorF("设置可信代理失败，已禁用代理头信任: %v", err)
		_ = Router.SetTrustedProxies(nil)
	}
	authRouter := router.RouterGroup.AuthRouter
	baseRouter := router.RouterGroup.BaseRouter
	chunkRouter := router.RouterGroup.ChunkRouter
	channelRouter := router.RouterGroup.ChannelRouter
	downloadRouter := router.RouterGroup.DownloadRouter
	fileRouter := router.RouterGroup.FileRouter
	guestRouter := router.RouterGroup.GuestRouter
	systemRouter := router.RouterGroup.SystemRouter
	uploadRouter := router.RouterGroup.UploadRouter
	webdavRouter := router.RouterGroup.WebDAVRouter

	// 跨域中间件，注意顺序：在静态文件之前；仅对同源请求回显 CORS 头
	Router.Use(middleware.Cors())
	// Router.Use(middleware.CorsWithConfig()) // 按照配置的来源白名单放行跨域请求

	// 通用安全响应头（X-Content-Type-Options、X-Frame-Options、Referrer-Policy 等）
	Router.Use(middleware.SecurityHeaders())
	// 限制普通接口请求体大小（分片上传接口在处理器内单独限制为分片上限）
	Router.Use(middleware.BodyLimit(middleware.DefaultBodyLimit, "/api/upload/chunk"))

	// 静态资源缓存策略：/assets 下带哈希的文件长期缓存，其余入口文件重新验证
	Router.Use(middleware.StaticCache())

	// 1. 静态文件服务（必须在API路由之前）
	// 然后执行打包命令 npm run build。在打开下面3行注释
	Router.StaticFile("/favicon.svg", "./dist/favicon.svg")
	Router.StaticFile("/theme-init.js", "./dist/theme-init.js") // 首屏主题脚本（入口 CSP 只允许同源脚本）
	Router.Static("/assets", "./dist/assets")                   // dist里面的静态资源

	// 方便统一添加路由组前缀 多服务器上线使用
	PublicGroup := Router.Group("api")
	PrivateGroup := Router.Group("api")

	{
		systemRouter.InitSystemRouter(PublicGroup)
		baseRouter.InitBaseRouter(PublicGroup)
		guestRouter.InitGuestRouter(PublicGroup)
	}
	{
		authRouter.InitAuthRouter(PrivateGroup)
		channelRouter.InitChannelRouter(PrivateGroup)
		chunkRouter.InitChunkRouter(PrivateGroup)
		downloadRouter.InitDownloadRouter(PrivateGroup)
		fileRouter.InitFileRouter(PrivateGroup)
		uploadRouter.InitUploadRouter(PrivateGroup)
	}

	// WebDAV 挂载路由：路径前缀来自配置文件 webdav.prefix（默认 /webdav），不在 /api 前缀下
	webdavRouter.InitWebDAVRouter(Router)

	// 前端路由处理
	// 注意：这必须在所有其他路由之后注册
	// 方法：使用通配符路由处理所有未匹配的前端路由
	Router.NoRoute(func(c *gin.Context) {
		// 如果是 API 请求，返回 404
		if strings.HasPrefix(c.Request.URL.Path, "/api") {
			c.JSON(404, gin.H{"error": "API endpoint not found"})
			return
		}

		// 如果是静态资源请求，也返回 404
		if strings.HasPrefix(c.Request.URL.Path, "/assets") ||
			strings.HasSuffix(c.Request.URL.Path, ".js") ||
			strings.HasSuffix(c.Request.URL.Path, ".css") ||
			strings.HasSuffix(c.Request.URL.Path, ".png") ||
			strings.HasSuffix(c.Request.URL.Path, ".jpg") ||
			strings.HasSuffix(c.Request.URL.Path, ".ico") {
			c.JSON(404, gin.H{"error": "Static resource not found"})
			return
		}

		// 否则返回前端入口文件，入口文件不缓存，保证部署后能拿到新的资源引用
		c.Header("Cache-Control", "no-cache")
		c.Header("Content-Security-Policy", contentSecurityPolicy)
		c.File("./dist/index.html")
	})

	config.Routers = Router.Routes()
	logger.SysLog("register router success")
	return Router
}
