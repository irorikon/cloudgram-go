package settings

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service/channel"
	"github.com/irorikon/cloudgram-go/service/file"
)

type SettingsService struct{}

// ErrGuestDisabled 访客访问未开启，或配置的频道/目录已失效
var ErrGuestDisabled = errors.New("访客访问未开启")

// ErrWebDAVDisabled WebDAV 未开启、未配置挂载范围，或配置的频道/目录已失效
var ErrWebDAVDisabled = errors.New("WebDAV 未开启或挂载范围已失效")

// GetGuestAccess 读取当前生效的访客访问配置，未配置时返回默认（关闭）配置。
// 访客配置属于与环境相关的设置，只保存在本地配置文件 guest 段（不写入数据库），
// 直接读取运行期配置即可，无需查询数据库或缓存
func (s *SettingsService) GetGuestAccess() (*model.GuestAccessSettings, error) {
	guest := config.GuestAccess()
	return &model.GuestAccessSettings{
		Enabled:   guest.Enabled,
		ChannelID: guest.ChannelID,
		Directory: guest.Directory,
	}, nil
}

// SaveGuestAccess 校验并保存访客访问配置：写回本地配置文件的 guest 段，不写入数据库。
// 开启时校验频道与目录存在；关闭时只保存开关状态，避免历史配置失效导致无法关闭
func (s *SettingsService) SaveGuestAccess(cfg *model.GuestAccessSettings) error {
	cfg.Directory = config.NormalizeDirectory(cfg.Directory)
	if cfg.Enabled {
		if cfg.ChannelID == 0 {
			return errors.New("请选择访客可访问的频道")
		}
		ch, err := channel.ChannelApp.GetChannelByID(cfg.ChannelID)
		if err != nil {
			return err
		}
		if ch == nil {
			return errors.New("所选频道不存在，请重新选择")
		}
		if _, err := s.ResolveChannelDirectory(cfg.ChannelID, cfg.Directory); err != nil {
			return err
		}
	}

	if err := config.SaveGuestAccess(cfg.Enabled, cfg.ChannelID, cfg.Directory); err != nil {
		return err
	}
	// 配置已变更：失效按当前配置缓存的访问范围（旧配置对应的缓存键不再被读取，由 TTL 兜底清理）
	cache.Del(cache.GuestScopeKey(cfg.ChannelID, cfg.Directory))
	return nil
}

// WebDAVEnabled 当前是否启用 WebDAV。
// 开关属于与环境相关的配置，保存在配置文件 webdav.enabled 中（不存入数据库），直接读取运行期配置
func (s *SettingsService) WebDAVEnabled() bool {
	return config.WebDAVEnabled()
}

// SaveWebDAVEnabled 保存 WebDAV 启用开关：写回配置文件 webdav.enabled 并更新运行期配置。
// 不写入数据库：多个运行环境共用同一个数据库时，各环境各自读写自己的配置文件，避免开关相互覆盖
func (s *SettingsService) SaveWebDAVEnabled(enabled bool) error {
	if err := config.SaveWebDAVEnabled(enabled); err != nil {
		return err
	}
	// 开关变化后解析出的访问范围不再有效（关闭时立即拒绝访问，开启时重新解析最新范围）
	channelID, directory := config.WebDAVScopeSettings()
	cache.Del(cache.WebDAVScopeKey(channelID, directory))
	return nil
}

// GetWebDAVScopeSettings 读取当前生效的 WebDAV 挂载范围配置（频道与目录），未配置时返回默认（未选择频道）配置。
// 挂载范围属于与环境相关的设置，只保存在本地配置文件 webdav 段（不写入数据库），直接读取运行期配置即可
func (s *SettingsService) GetWebDAVScopeSettings() (*model.WebDAVScopeSettings, error) {
	channelID, directory := config.WebDAVScopeSettings()
	return &model.WebDAVScopeSettings{ChannelID: channelID, Directory: directory}, nil
}

// ValidateWebDAVScope 校验 WebDAV 挂载范围并返回归一化后的副本：
// 必须选择存在且有效的频道，目录路径（留空表示频道根目录）必须存在
func (s *SettingsService) ValidateWebDAVScope(cfg *model.WebDAVScopeSettings) (*model.WebDAVScopeSettings, error) {
	normalized := *cfg
	normalized.Directory = config.NormalizeDirectory(cfg.Directory)
	if normalized.ChannelID == 0 {
		return nil, errors.New("请选择 WebDAV 可访问的频道")
	}
	ch, err := channel.ChannelApp.GetChannelByID(normalized.ChannelID)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, errors.New("所选频道不存在，请重新选择")
	}
	if _, err := s.ResolveChannelDirectory(normalized.ChannelID, normalized.Directory); err != nil {
		return nil, err
	}
	return &normalized, nil
}

// SaveWebDAVScope 校验并保存 WebDAV 挂载范围配置：写回本地配置文件的 webdav 段（channel_id / directory），不写入数据库
func (s *SettingsService) SaveWebDAVScope(cfg *model.WebDAVScopeSettings) error {
	normalized, err := s.ValidateWebDAVScope(cfg)
	if err != nil {
		return err
	}
	if err := config.SaveWebDAVScope(normalized.ChannelID, normalized.Directory); err != nil {
		return err
	}
	cache.Del(cache.WebDAVScopeKey(normalized.ChannelID, normalized.Directory))
	return nil
}

// ResolveWebDAVScope 解析当前生效的 WebDAV 访问范围。
// 未开启（配置文件 webdav.enabled 为 false）、未选择频道、频道已删除或目录已不存在时返回 ErrWebDAVDisabled。
// WebDAV 请求每次都会解析范围，结果会写入 Redis 缓存（启用时），缓存键包含本地配置的频道与目录；
// 挂载范围、开关、频道、目录任一变化都会使该缓存失效
func (s *SettingsService) ResolveWebDAVScope() (*model.WebDAVScope, error) {
	if !config.WebDAVEnabled() {
		return nil, ErrWebDAVDisabled
	}
	cfg, err := s.GetWebDAVScopeSettings()
	if err != nil {
		return nil, err
	}
	if cfg.ChannelID == 0 {
		return nil, ErrWebDAVDisabled
	}
	key := cache.WebDAVScopeKey(cfg.ChannelID, cfg.Directory)
	if cached, ok := cache.Get[*model.WebDAVScope](key); ok && cached != nil {
		return cached, nil
	}

	ch, err := channel.ChannelApp.GetChannelByID(cfg.ChannelID)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, ErrWebDAVDisabled
	}

	directory, err := s.ResolveChannelDirectory(cfg.ChannelID, cfg.Directory)
	if err != nil {
		return nil, ErrWebDAVDisabled
	}

	scope := &model.WebDAVScope{Settings: *cfg, Channel: ch, Directory: directory}
	cache.Set(key, scope)
	return scope, nil
}

// ResolveChannelDirectory 解析目录路径对应的目录记录。
// 路径为空表示频道根目录，返回 nil；目录不存在时返回错误
func (s *SettingsService) ResolveChannelDirectory(channelID int64, directory string) (*model.File, error) {
	normalized := config.NormalizeDirectory(directory)
	if normalized == "" {
		return nil, nil
	}
	if channelID == 0 {
		return nil, errors.New("请先选择频道")
	}

	var parentID *uuid.UUID
	var current *model.File
	for _, segment := range strings.Split(strings.TrimPrefix(normalized, "/"), "/") {
		node, err := file.FileApp.GetFileInfoByName(channelID, segment, parentID)
		if err != nil {
			return nil, err
		}
		if node == nil || !node.IsDir {
			return nil, fmt.Errorf("目录不存在：%s", segment)
		}
		current = node
		parentID = &node.ID
	}
	return current, nil
}

// ResolveGuestScope 解析当前生效的访客访问范围。
// 未开启、频道已删除或目录已不存在时返回 ErrGuestDisabled，访客接口据此拒绝访问。
// 访客接口每个请求都要解析范围，结果会写入 Redis 缓存（启用时），缓存键包含本地配置的频道与目录；
// 访客配置、频道、目录任一变化都会使该缓存失效
func (s *SettingsService) ResolveGuestScope() (*model.GuestScope, error) {
	cfg, err := s.GetGuestAccess()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled || cfg.ChannelID == 0 {
		return nil, ErrGuestDisabled
	}
	key := cache.GuestScopeKey(cfg.ChannelID, cfg.Directory)
	if cached, ok := cache.Get[*model.GuestScope](key); ok && cached != nil {
		return cached, nil
	}

	ch, err := channel.ChannelApp.GetChannelByID(cfg.ChannelID)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, ErrGuestDisabled
	}

	directory, err := s.ResolveChannelDirectory(cfg.ChannelID, cfg.Directory)
	if err != nil {
		return nil, ErrGuestDisabled
	}

	scope := &model.GuestScope{Settings: *cfg, Channel: ch, Directory: directory}
	cache.Set(key, scope)
	return scope, nil
}
