package router

import "github.com/irorikon/cloudgram-go/controller"

var RouterGroup struct {
	AuthRouter
	BaseRouter
	ChunkRouter
	ChannelRouter
	DownloadRouter
	FileRouter
	GuestRouter
	SystemRouter
	UploadRouter
	WebDAVRouter
}

var (
	channelApi     = controller.ApiGroupApp.ChannelApiGroup.ChannelApi
	fileApi        = controller.ApiGroupApp.FileApiGroup.FileApi
	fileChunkApi   = controller.ApiGroupApp.FileApiGroup.FileChunkApi
	guestApi       = controller.ApiGroupApp.FileApiGroup.GuestApi
	systemApi      = controller.ApiGroupApp.SystemApiGroup.SystemApi
	systemAuthApi  = controller.ApiGroupApp.SystemApiGroup.SystemAuthApi
	downloadApi    = controller.ApiGroupApp.FileApiGroup.DownloadApi
	uploadChunkApi = controller.ApiGroupApp.FileApiGroup.UploadChunkApi
	webdavApi      = controller.ApiGroupApp.WebDAVApiGroup.WebDAVApi
)
