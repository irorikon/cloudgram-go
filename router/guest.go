package router

import "github.com/gin-gonic/gin"

type GuestRouter struct {
}

// InitGuestRouter 访客只读路由：无需登录即可访问，由服务层限制在管理员配置的频道与目录范围内
func (g *GuestRouter) InitGuestRouter(Router *gin.RouterGroup) {
	guestRouter := Router.Group("guest")
	{
		guestRouter.GET("status", guestApi.Status)
		guestRouter.POST("file/list", guestApi.ListFiles)
		guestRouter.GET("file/detail/:file_id", guestApi.GetFileDetail)
		guestRouter.GET("file/stream/:file_id", guestApi.Stream)
		guestRouter.HEAD("file/stream/:file_id", guestApi.Stream)
	}
}
