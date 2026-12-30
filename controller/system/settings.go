package system

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/model/request"
	"github.com/irorikon/cloudgram-go/model/response"
	"github.com/irorikon/cloudgram-go/service/account"
)

// GetSettings 获取系统设置
func (s *SystemApi) GetSettings(c *gin.Context) {
	view, err := loadSystemSettings()
	if err != nil {
		response.FailWithMessage("获取系统设置失败", c)
		return
	}
	response.OKWithData(view, c)
}

// UpdateSettings 更新系统设置。
// 请求体中 guest / webdav 两段均可选：只更新提交的段，未提交的段保持原值（兼容旧版只提交 guest 的客户端）。
// 访客访问与 WebDAV 设置（开关、挂载的频道与目录）都属于与环境相关的设置，写回服务端本地配置文件
// 的 guest / webdav 段，不写入数据库：多个运行环境共用同一数据库时各自以本机配置文件为准
func (s *SystemApi) UpdateSettings(c *gin.Context) {
	var req request.SettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithBindError(err, "invalid request body", c)
		return
	}
	if req.Guest == nil && req.WebDAV == nil {
		response.FailWithMessage("没有需要更新的设置项", c)
		return
	}

	if req.Guest != nil {
		cfg := &model.GuestAccessSettings{
			Enabled:   req.Guest.Enabled,
			ChannelID: req.Guest.ChannelID,
			Directory: req.Guest.Directory,
		}
		if err := settingsService.SaveGuestAccess(cfg); err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
	}
	if req.WebDAV != nil {
		if err := updateWebDAVSetting(req.WebDAV); err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
	}

	view, err := loadSystemSettings()
	if err != nil {
		response.FailWithMessage("获取系统设置失败", c)
		return
	}
	response.OKWithData(view, c)
}

// updateWebDAVSetting 保存 WebDAV 设置：
//   - 提交了频道或目录时先校验（开启时要求频道与目录有效）并保存挂载范围（写回本地配置文件）；
//   - 未提交频道与目录时沿用已保存的挂载范围（兼容只提交开关的旧客户端），开启时校验已有范围是否有效；
//   - 开关本身写回本地配置文件 webdav.enabled（不写入数据库）
func updateWebDAVSetting(req *request.WebDAVRequest) error {
	current, err := settingsService.GetWebDAVScopeSettings()
	if err != nil {
		return errors.New("读取 WebDAV 挂载配置失败")
	}
	scope := model.WebDAVScopeSettings{ChannelID: current.ChannelID, Directory: current.Directory}
	scopeProvided := req.ChannelID != 0 || strings.TrimSpace(req.Directory) != ""
	if scopeProvided {
		scope = model.WebDAVScopeSettings{ChannelID: req.ChannelID, Directory: req.Directory}
	}
	if req.Enabled {
		// 开启前校验挂载范围：未提交范围时校验已保存的配置，提交时校验新的配置
		if _, err := settingsService.ValidateWebDAVScope(&scope); err != nil {
			return err
		}
	}
	if scopeProvided {
		if err := settingsService.SaveWebDAVScope(&scope); err != nil {
			return err
		}
	}
	return settingsService.SaveWebDAVEnabled(req.Enabled)
}

// loadSystemSettings 组装管理端系统设置视图
func loadSystemSettings() (response.SystemSettings, error) {
	guestCfg, err := settingsService.GetGuestAccess()
	if err != nil {
		return response.SystemSettings{}, err
	}
	webdavScope, err := settingsService.GetWebDAVScopeSettings()
	if err != nil {
		return response.SystemSettings{}, err
	}
	return buildSystemSettings(guestCfg, webdavScope), nil
}

// buildSystemSettings 把访客访问配置与 WebDAV 配置转换为管理端视图
func buildSystemSettings(guestCfg *model.GuestAccessSettings, webdavScope *model.WebDAVScopeSettings) response.SystemSettings {
	guestView := response.GuestAccessSetting{
		Enabled:   guestCfg.Enabled,
		ChannelID: guestCfg.ChannelID,
		Directory: guestCfg.Directory,
	}
	guestView.ChannelName, guestView.DirectoryID, guestView.DirectoryExists =
		resolveScopeView(guestCfg.ChannelID, guestCfg.Directory)
	return response.SystemSettings{Guest: guestView, WebDAV: buildWebDAVSetting(webdavScope)}
}

// resolveScopeView 解析挂载范围对应的频道名与目录信息：
// 频道不存在时返回零值，目录不存在时 DirectoryExists 为 false；目录为空字符串表示频道根目录
func resolveScopeView(channelID int64, directory string) (channelName, directoryID string, directoryExists bool) {
	if channelID == 0 {
		return "", "", false
	}
	ch, err := channelService.GetChannelByID(channelID)
	if err != nil || ch == nil {
		return "", "", false
	}
	dir, err := settingsService.ResolveChannelDirectory(channelID, directory)
	if err != nil {
		return ch.Name, "", false
	}
	if dir != nil {
		directoryID = dir.ID.String()
	}
	return ch.Name, directoryID, true
}

// buildWebDAVSetting 把 WebDAV 启用状态、挂载范围与配置文件中的地址、账户信息转换为管理端视图。
// 未配置 WebDAV 专用账户时展示当前系统账户用户名并标记 system_account（客户端使用系统登录密码），
// 兼容只有系统账户、没有 webdav 配置段的历史配置
func buildWebDAVSetting(scope *model.WebDAVScopeSettings) response.WebDAVSetting {
	view := response.WebDAVSetting{
		Enabled: settingsService.WebDAVEnabled(),
		Prefix:  config.DefaultWebDAVPrefix,
	}
	webdav := config.WebDAVConfig{}
	if config.C != nil {
		webdav = config.C.WebDAV
	}
	if prefix := strings.TrimSpace(webdav.Prefix); prefix != "" {
		view.Prefix = prefix
	}
	if username := strings.TrimSpace(webdav.Username); username == "" {
		view.SystemAccount = true
		view.Username = systemAccountUsername()
	} else {
		view.Username = username
		view.Password = webdav.Password
	}
	if scope != nil {
		view.ChannelID = scope.ChannelID
		view.Directory = scope.Directory
		view.ChannelName, view.DirectoryID, view.DirectoryExists =
			resolveScopeView(scope.ChannelID, scope.Directory)
	}
	return view
}

// systemAccountUsername 当前系统账户用户名；账户尚未创建或读取失败时回退到配置文件中的初始用户名
func systemAccountUsername() string {
	if acc, err := account.AccountApp.GetAccount(); err == nil && acc != nil && strings.TrimSpace(acc.Username) != "" {
		return acc.Username
	}
	if config.C != nil {
		return config.C.Auth.User
	}
	return ""
}
