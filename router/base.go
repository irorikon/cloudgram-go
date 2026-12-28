package router

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/middleware"
)

// loginRateLimiter 限制单个 IP 的登录尝试频率，与账户服务的用户名失败计数配合抑制口令暴力破解
var loginRateLimiter = middleware.NewRateLimiter(20, time.Minute)

type BaseRouter struct {
}

func (b *BaseRouter) InitBaseRouter(Router *gin.RouterGroup) {
	baseRouter := Router.Group("base")
	{
		baseRouter.POST("login", middleware.RateLimit(loginRateLimiter), systemAuthApi.Login)
		baseRouter.GET("health", systemApi.Health)
	}
}
