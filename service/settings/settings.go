package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service/channel"
	"github.com/irorikon/cloudgram-go/service/file"
	"gorm.io/gorm"
)

type SettingsService struct{}

// ErrGuestDisabled 访客访问未开启，或配置的频道/目录已失效
var ErrGuestDisabled = errors.New("访客访问未开启")

// splitDirectory 把目录路径拆成路径片段，兼容多余斜杠与首尾空白
func splitDirectory(directory string) []string {
	raw := strings.Split(strings.ReplaceAll(strings.TrimSpace(directory), "\\", "/"), "/")
	segments := make([]string, 0, len(raw))
	for _, segment := range raw {
		if name := strings.TrimSpace(segment); name != "" {
			segments = append(segments, name)
		}
	}
	return segments
}

// normalizeDirectory 统一目录路径格式：以 / 开头、无结尾斜杠，空路径表示频道根目录
func normalizeDirectory(directory string) string {
	segments := splitDirectory(directory)
	if len(segments) == 0 {
		return ""
	}
	return "/" + strings.Join(segments, "/")
}

// GetGuestAccess 读取访客访问配置，未配置时返回默认（关闭）配置。
// 访客接口每次请求都会读取该配置，启用 Redis 时缓存结果，保存配置时失效
func (s *SettingsService) GetGuestAccess() (*model.GuestAccessSettings, error) {
	key := cache.GuestAccessKey()
	if cached, ok := cache.Get[*model.GuestAccessSettings](key); ok && cached != nil {
		return cached, nil
	}
	var setting model.Setting
	err := config.DB.First(&setting, "key = ?", model.SettingKeyGuestAccess).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &model.GuestAccessSettings{}, nil
	}
	if err != nil {
		return nil, err
	}
	cfg := &model.GuestAccessSettings{}
	if err := json.Unmarshal([]byte(setting.Value), cfg); err != nil {
		return nil, err
	}
	cfg.Directory = normalizeDirectory(cfg.Directory)
	cache.Set(key, cfg)
	return cfg, nil
}

// SaveGuestAccess 校验并保存访客访问配置。
// 开启时校验频道与目录存在；关闭时只保存开关状态，避免历史配置失效导致无法关闭。
func (s *SettingsService) SaveGuestAccess(cfg *model.GuestAccessSettings) error {
	cfg.Directory = normalizeDirectory(cfg.Directory)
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
		if _, err := s.ResolveGuestDirectory(cfg.ChannelID, cfg.Directory); err != nil {
			return err
		}
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}

	var setting model.Setting
	err = config.DB.First(&setting, "key = ?", model.SettingKeyGuestAccess).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = config.DB.Create(&model.Setting{Key: model.SettingKeyGuestAccess, Value: string(data)}).Error
	} else if err == nil {
		err = config.DB.Model(&model.Setting{}).
			Where("key = ?", model.SettingKeyGuestAccess).
			Update("value", string(data)).Error
	}
	if err != nil {
		return err
	}
	// 配置已变更，失效访客配置与访问范围缓存
	cache.Del(cache.GuestAccessKey(), cache.GuestScopeKey())
	return nil
}

// ResolveGuestDirectory 解析目录路径对应的目录记录。
// 路径为空表示频道根目录，返回 nil；目录不存在时返回错误。
func (s *SettingsService) ResolveGuestDirectory(channelID int64, directory string) (*model.File, error) {
	segments := splitDirectory(directory)
	if len(segments) == 0 {
		return nil, nil
	}
	if channelID == 0 {
		return nil, errors.New("请先选择访客可访问的频道")
	}

	var parentID *uuid.UUID
	var current *model.File
	for _, segment := range segments {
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
// 访客接口每个请求都要解析范围，结果会写入 Redis 缓存（启用时）；
// 访客配置、频道、目录任一变化都会使该缓存失效
func (s *SettingsService) ResolveGuestScope() (*model.GuestScope, error) {
	key := cache.GuestScopeKey()
	if cached, ok := cache.Get[*model.GuestScope](key); ok && cached != nil {
		return cached, nil
	}
	cfg, err := s.GetGuestAccess()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled || cfg.ChannelID == 0 {
		return nil, ErrGuestDisabled
	}

	ch, err := channel.ChannelApp.GetChannelByID(cfg.ChannelID)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, ErrGuestDisabled
	}

	directory, err := s.ResolveGuestDirectory(cfg.ChannelID, cfg.Directory)
	if err != nil {
		return nil, ErrGuestDisabled
	}

	scope := &model.GuestScope{Settings: *cfg, Channel: ch, Directory: directory}
	cache.Set(key, scope)
	return scope, nil
}
