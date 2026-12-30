package channel

import (
	"errors"
	"strings"

	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"gorm.io/gorm"
)

type ChannelService struct{}

var ChannelApp = new(ChannelService)

// invalidateChannelCache 失效与频道相关的缓存：
// 频道详情、频道列表（全部/单个可取频道）、以及包含频道与目录信息的访客/WebDAV 访问范围。
// 访客与 WebDAV 访问范围的缓存键包含本地配置的频道与目录，按当前配置删除对应缓存
func invalidateChannelCache(channelId int64) {
	keys := []string{cache.ChannelKey(channelId),
		cache.ChannelListKey(true, true),
		cache.ChannelListKey(true, false),
		cache.ChannelListKey(false, false),
	}
	guest := config.GuestAccess()
	keys = append(keys, cache.GuestScopeKey(guest.ChannelID, guest.Directory))
	webdavChannelID, webdavDirectory := config.WebDAVScopeSettings()
	keys = append(keys, cache.WebDAVScopeKey(webdavChannelID, webdavDirectory))
	cache.Del(keys...)
}

// CreateTGChannel 创建Telegram频道
func (cs *ChannelService) CreateTGChannel(channelId int64, channelName string) (*model.Channel, error) {
	channelName = strings.TrimSpace(channelName)

	// 检查是否已存在
	var existing model.Channel
	if err := config.DB.Where("channel_id = ?", channelId).First(&existing).Error; err == nil {
		return nil, errors.New("channel already exists")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	channel := &model.Channel{
		ChannelID: channelId,
		Name:      channelName,
		Limited:   false,
		MessageID: 0,
	}

	err := config.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Create(channel).Error
	})
	if err != nil {
		return channel, err
	}
	// 新增频道会影响频道列表与访客可访问频道，失效相关缓存
	invalidateChannelCache(channelId)
	return channel, nil
}

// GetChannelByID 根据频道ID查询频道，不存在时返回 nil, nil。
// 上传、下载、访客访问都会校验频道，结果会写入 Redis 缓存（启用时），频道变更时失效
func (cs *ChannelService) GetChannelByID(channelId int64) (*model.Channel, error) {
	key := cache.ChannelKey(channelId)
	if cached, ok := cache.Get[*model.Channel](key); ok {
		return cached, nil
	}
	var channel model.Channel
	err := config.DB.Where("channel_id = ?", channelId).First(&channel).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cache.Set(key, &channel)
	return &channel, nil
}

// DeleteTGChannel 删除Telegram频道
// 频道下仍有文件（含回收站中的文件）时拒绝删除，避免文件记录变成无主数据
func (cs *ChannelService) DeleteTGChannel(channelId int64) error {
	var activeCount, trashedCount int64
	if err := config.DB.Model(&model.File{}).Where("channel_id = ? AND trashed_at IS NULL", channelId).Count(&activeCount).Error; err != nil {
		return err
	}
	if err := config.DB.Model(&model.File{}).Where("channel_id = ? AND trashed_at IS NOT NULL", channelId).Count(&trashedCount).Error; err != nil {
		return err
	}
	if activeCount > 0 {
		return errors.New("该频道下仍有文件，请先清空文件后再删除频道")
	}
	if trashedCount > 0 {
		return errors.New("该频道回收站中仍有文件，请先清空回收站后再删除频道")
	}

	result := config.DB.Where("channel_id = ?", channelId).Delete(&model.Channel{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("channel not found")
	}
	invalidateChannelCache(channelId)
	return nil
}

// UpdateTGChannelMessageId 更新频道消息ID
func (cs *ChannelService) UpdateTGChannelMessageId(channelId int64, messageId int, updateLimit bool) (*model.Channel, error) {
	limited := messageId > 980000 && updateLimit

	err := config.DB.Model(&model.Channel{}).
		Where("channel_id = ?", channelId).
		Updates(map[string]any{
			"message_id": messageId,
			"limited":    limited,
		}).Error

	if err != nil {
		return nil, err
	}
	// message_id 与 limited 变更会影响频道详情和“取可用频道”的缓存
	invalidateChannelCache(channelId)

	var channel model.Channel
	if err := config.DB.Where("channel_id = ?", channelId).First(&channel).Error; err != nil {
		return nil, errors.New("channel not found")
	}

	return &channel, nil
}

// UpdateTGChannelName 更新频道名称
func (cs *ChannelService) UpdateTGChannelName(channelId int64, channelName string) (*model.Channel, error) {
	channelName = strings.TrimSpace(channelName)

	if err := config.DB.Model(&model.Channel{}).
		Where("channel_id = ?", channelId).
		Update("name", channelName).Error; err != nil {
		return nil, err
	}
	invalidateChannelCache(channelId)

	var channel model.Channel
	if err := config.DB.Where("channel_id = ?", channelId).First(&channel).Error; err != nil {
		return nil, errors.New("channel not found")
	}

	return &channel, nil
}

// FindTGChannels 查询频道。
// 上传/下载需要挑选可用频道，结果会按“全部列表”与“单个可用频道”两种视图写入 Redis 缓存（启用时），
// 频道增删改时失效
func (cs *ChannelService) FindTGChannels(one, limited bool) (any, error) {
	key := cache.ChannelListKey(one, limited)
	// 默认频道取最早创建的频道：频道 ID 可能为负数（Telegram 超级群/频道），
	// 不能依赖主键顺序，否则新建频道反而会成为默认频道
	if one {
		if cached, ok := cache.Get[*model.Channel](key); ok {
			if cached == nil {
				return nil, nil
			}
			return cached, nil
		}
		var channel model.Channel
		db := config.DB.Where("limited = ?", limited).Order("created_at ASC, channel_id ASC")
		err := db.First(&channel).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		cache.Set(key, &channel)
		return &channel, nil
	}

	if cached, ok := cache.Get[[]model.Channel](key); ok {
		return cached, nil
	}
	var channels []model.Channel
	if err := config.DB.Order("created_at ASC, channel_id ASC").Find(&channels).Error; err != nil {
		return channels, err
	}
	cache.Set(key, channels)
	return channels, nil
}
