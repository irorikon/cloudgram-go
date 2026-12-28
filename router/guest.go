package router

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/middleware"
)

// 访客接口限流：匿名访问无需登录且流接口每次都会触发 Telegram 拉取，
// 按 IP 限制频率，避免被当作免费的匿名下载代理滥用。
//
// 阈值需要给正常浏览留足余量，否则会误伤（只有访客接口受限，登录后的管理端接口不限流）：
//   - 图片全屏查看器每切换一张会加载当前图 + 预加载左右相邻图，约 3 次流请求；
//   - 打包下载（ZIP）对每个文件各发一次流请求，几十个文件的目录会集中产生几十次请求；
//   - 音视频拖动进度条每次 seek 都会重新发起带 Range 的流请求。
//
// 因此流接口给到 120 次/分钟（约 2 次/秒，连续快速浏览图片也够用），
// 普通访客接口（状态/列目录/详情）给到 300 次/分钟。
var (
	guestRateLimiter       = middleware.NewRateLimiter(300, time.Minute)
	guestStreamRateLimiter = middleware.NewRateLimiter(120, time.Minute)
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
