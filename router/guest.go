package router

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/middleware"
)

// 访客接口限流：匿名访问无需登录且流接口每次都会触发 Telegram 拉取，
// 按 IP 限制频率，避免被当作免费的匿名下载代理滥用
var (
	guestRateLimiter       = middleware.NewRateLimiter(120, time.Minute)
	guestStreamRateLimiter = middleware.NewRateLimiter(30, time.Minute)
)

type GuestRouter struct {
}

// InitGuestRouter 访客只读路由：无需登录即可访问，由服务层限制在管理员配置的频道与目录范围内
func (g *GuestRouter) InitGuestRouter(Router *gin.RouterGroup) {
	guestRouter := Router.Group("guest")
	guestRouter.Use(middleware.RateLimit(guestRateLimiter))
	{
		guestRouter.GET("status", guestApi.Status)
		guestRouter.POST("file/list", guestApi.ListFiles)
		guestRouter.GET("file/detail/:file_id", guestApi.GetFileDetail)
		guestRouter.GET("file/stream/:file_id", middleware.RateLimit(guestStreamRateLimiter), guestApi.Stream)
		guestRouter.HEAD("file/stream/:file_id", middleware.RateLimit(guestStreamRateLimiter), guestApi.Stream)
	}
}
