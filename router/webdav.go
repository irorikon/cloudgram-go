package router

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
)

type WebDAVRouter struct {
}

// webdavMethods 挂载端点注册的请求方法：
//   - 只读方法（OPTIONS / PROPFIND / GET / HEAD）由 WebDAV 处理器正常响应；
//   - 写入与加锁类方法（PUT / DELETE / MKCOL / COPY / MOVE / LOCK / UNLOCK / PROPPATCH 等）
//     同样注册到处理器，由其统一返回 405 并带上只读的 Allow 头，明确告诉客户端该挂载不支持写入。
//
// gin 的 Any 不包含 WebDAV 扩展方法，需要逐个显式注册。
var webdavMethods = []string{
	http.MethodOptions, "PROPFIND", http.MethodGet, http.MethodHead,
	http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
	"MKCOL", "COPY", "MOVE", "LOCK", "UNLOCK", "PROPPATCH",
}

// InitWebDAVRouter 注册 WebDAV 挂载路由：访问路径前缀来自配置文件 webdav.prefix（默认 /webdav），
// 直接挂在根路由上（不在 /api 下）；是否开启与认证由处理器按请求校验
func (w *WebDAVRouter) InitWebDAVRouter(Router *gin.Engine) {
	prefix := config.WebDAVPrefix()
	for _, routePath := range []string{prefix, prefix + "/*path"} {
		for _, method := range webdavMethods {
			Router.Handle(method, routePath, webdavApi.Serve)
		}
	}
}
