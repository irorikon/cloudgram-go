package file

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/model/request"
	"github.com/irorikon/cloudgram-go/model/response"
)

// GuestApi 访客只读接口：只能访问管理员配置的频道与目录范围
type GuestApi struct{}

// guestFileHelper 复用 FileApi 的请求解析与流输出逻辑
var guestFileHelper = new(FileApi)

// guestScope 解析管理者配置的访客访问范围，未开启或配置失效时直接响应失败
func guestScope(c *gin.Context) (*model.GuestScope, bool) {
	scope, err := settingsService.ResolveGuestScope()
	if err != nil {
		response.FailWithMessage("访客访问未开启或配置已失效", c)
		return nil, false
	}
	return scope, true
}

// guestAncestorID 访客根目录节点，nil 表示频道根目录
func guestAncestorID(scope *model.GuestScope) *uuid.UUID {
	if scope.Directory == nil {
		return nil
	}
	return &scope.Directory.ID
}

// guestStatusBody 组装公开的访客访问状态
func guestStatusBody(scope *model.GuestScope) response.GuestStatus {
	status := response.GuestStatus{
		Enabled:     true,
		ChannelID:   scope.Channel.ChannelID,
		ChannelName: scope.Channel.Name,
		Directory:   scope.Settings.Directory,
	}
	if scope.Directory != nil {
		status.DirectoryID = scope.Directory.ID.String()
	}
	return status
}

// Status 查询访客访问状态（公开接口，未开启或配置失效时只返回 enabled=false）
func (g *GuestApi) Status(c *gin.Context) {
	scope, err := settingsService.ResolveGuestScope()
	if err != nil {
		response.OKWithData(response.GuestStatus{Enabled: false}, c)
		return
	}
	response.OKWithData(guestStatusBody(scope), c)
}

// ListFiles 列出访客可访问目录下的文件
func (g *GuestApi) ListFiles(c *gin.Context) {
	var req request.FileRequest
	if !guestFileHelper.parseRequest(c, &req) {
		return
	}
	scope, ok := guestScope(c)
	if !ok {
		return
	}

	parentID := guestAncestorID(scope)
	if req.ParentID != "" {
		fileID, ok := guestFileHelper.parseUUID(c, req.ParentID, "parent_id")
		if !ok {
			return
		}
		dir, err := fileService.GetFileInfo(fileID)
		if err != nil || !dir.IsDir || !fileService.IsWithinDirectory(dir, scope.Channel.ChannelID, guestAncestorID(scope)) {
			response.FailWithMessage("目录不存在或不在访客可访问范围内", c)
			return
		}
		parentID = &dir.ID
	}

	files, err := fileService.GetFileList(scope.Channel.ChannelID, parentID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OKWithData(files, c)
}

// GetFileDetail 获取访客可访问范围内的文件详情
func (g *GuestApi) GetFileDetail(c *gin.Context) {
	fileID, ok := guestFileHelper.parseUUID(c, c.Param("file_id"), "file_id")
	if !ok {
		return
	}
	scope, ok := guestScope(c)
	if !ok {
		return
	}

	record, err := fileService.GetFileInfo(fileID)
	if err != nil || !fileService.IsWithinDirectory(record, scope.Channel.ChannelID, guestAncestorID(scope)) {
		response.FailWithMessage("文件不存在或不在访客可访问范围内", c)
		return
	}
	response.OKWithData(record, c)
}

// Stream 以流方式输出访客可访问范围内的文件内容
func (g *GuestApi) Stream(c *gin.Context) {
	scope, ok := guestScope(c)
	if !ok {
		return
	}
	fileID, ok := guestFileHelper.parseUUID(c, c.Param("file_id"), "file_id")
	if !ok {
		return
	}

	record, err := fileService.GetFileInfo(fileID)
	if err != nil || record.IsDir || !fileService.IsWithinDirectory(record, scope.Channel.ChannelID, guestAncestorID(scope)) {
		response.FailWithMessage("file not found", c)
		return
	}
	guestFileHelper.streamFile(c, record)
}
