package system

import (
	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/model/request"
	"github.com/irorikon/cloudgram-go/model/response"
)

// GetSettings 获取系统设置
func (s *SystemApi) GetSettings(c *gin.Context) {
	cfg, err := settingsService.GetGuestAccess()
	if err != nil {
		response.FailWithMessage("获取系统设置失败", c)
		return
	}
	response.OKWithData(buildSystemSettings(cfg), c)
}

// UpdateSettings 更新系统设置
func (s *SystemApi) UpdateSettings(c *gin.Context) {
	var req request.SettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("invalid request body", c)
		return
	}

	cfg := &model.GuestAccessSettings{
		Enabled:   req.Guest.Enabled,
		ChannelID: req.Guest.ChannelID,
		Directory: req.Guest.Directory,
	}
	if err := settingsService.SaveGuestAccess(cfg); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	saved, err := settingsService.GetGuestAccess()
	if err != nil {
		response.FailWithMessage("获取系统设置失败", c)
		return
	}
	response.OKWithData(buildSystemSettings(saved), c)
}

// buildSystemSettings 把访客访问配置转换为管理端视图，附带频道名称与目录解析结果
func buildSystemSettings(cfg *model.GuestAccessSettings) response.SystemSettings {
	view := response.GuestAccessSetting{
		Enabled:   cfg.Enabled,
		ChannelID: cfg.ChannelID,
		Directory: cfg.Directory,
	}
	if cfg.ChannelID != 0 {
		if ch, err := channelService.GetChannelByID(cfg.ChannelID); err == nil && ch != nil {
			view.ChannelName = ch.Name
			if dir, err := settingsService.ResolveGuestDirectory(cfg.ChannelID, cfg.Directory); err == nil {
				view.DirectoryExists = true
				if dir != nil {
					view.DirectoryID = dir.ID.String()
				}
			}
		}
	}
	return response.SystemSettings{Guest: view}
}
