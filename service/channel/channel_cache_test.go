package channel

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/cache/cachetest"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"gorm.io/gorm"
)

func setupChannelTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "channel.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Channel{}, &model.File{}, &model.FileChunk{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	prevDB := config.DB
	config.DB = db
	t.Cleanup(func() { config.DB = prevDB })
}

func TestChannelReadCachingAndInvalidation(t *testing.T) {
	setupChannelTestDB(t)
	fake := cachetest.Enable(t)
	svc := ChannelApp

	const channelID = int64(-1006)
	if _, err := svc.CreateTGChannel(channelID, "旧频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}

	// 详情读取回源数据库并写入缓存
	channel, err := svc.GetChannelByID(channelID)
	if err != nil || channel == nil || channel.Name != "旧频道" {
		t.Fatalf("get channel: %+v (%v)", channel, err)
	}
	if !slices.Contains(fake.Keys(), cache.ChannelKey(channelID)) {
		t.Fatalf("expected channel detail cache key to be written, got %v", fake.Keys())
	}

	// 两种频道列表视图分别缓存
	list, err := svc.FindTGChannels(false, false)
	if err != nil {
		t.Fatalf("find all channels: %v", err)
	}
	channels, ok := list.([]model.Channel)
	if !ok || len(channels) != 1 || channels[0].Name != "旧频道" {
		t.Fatalf("expected one channel 旧频道, got %+v", list)
	}
	if !slices.Contains(fake.Keys(), cache.ChannelListKey(false, false)) {
		t.Fatalf("expected channel list cache key to be written, got %v", fake.Keys())
	}
	one, err := svc.FindTGChannels(true, false)
	if err != nil {
		t.Fatalf("find one channel: %v", err)
	}
	first, ok := one.(*model.Channel)
	if !ok || first.Name != "旧频道" {
		t.Fatalf("expected first channel 旧频道, got %+v", one)
	}
	if !slices.Contains(fake.Keys(), cache.ChannelListKey(true, false)) {
		t.Fatalf("expected single channel cache key to be written, got %v", fake.Keys())
	}

	// 绕过服务层直接改库：命中缓存时详情与列表都仍返回旧名称，证明没有重复查库
	if err := config.DB.Model(&model.Channel{}).Where("channel_id = ?", channelID).
		Update("name", "db-only").Error; err != nil {
		t.Fatalf("update channel directly: %v", err)
	}
	if cached, err := svc.GetChannelByID(channelID); err != nil || cached == nil || cached.Name != "旧频道" {
		t.Fatalf("expected cached channel 旧频道, got %+v (%v)", cached, err)
	}
	cachedList, err := svc.FindTGChannels(false, false)
	if err != nil {
		t.Fatalf("find all channels from cache: %v", err)
	}
	if cachedChannels, ok := cachedList.([]model.Channel); !ok || len(cachedChannels) != 1 || cachedChannels[0].Name != "旧频道" {
		t.Fatalf("expected cached channel list 旧频道, got %+v", cachedList)
	}
	cachedOne, err := svc.FindTGChannels(true, false)
	if err != nil {
		t.Fatalf("find one channel from cache: %v", err)
	}
	if cachedChannel, ok := cachedOne.(*model.Channel); !ok || cachedChannel.Name != "旧频道" {
		t.Fatalf("expected cached single channel 旧频道, got %+v", cachedOne)
	}

	// 改名后详情与列表缓存全部失效，后续读取拿到新名称
	if _, err := svc.UpdateTGChannelName(channelID, "新频道"); err != nil {
		t.Fatalf("rename channel: %v", err)
	}
	if reloaded, err := svc.GetChannelByID(channelID); err != nil || reloaded == nil || reloaded.Name != "新频道" {
		t.Fatalf("expected renamed channel 新频道, got %+v (%v)", reloaded, err)
	}
	list, err = svc.FindTGChannels(false, false)
	if err != nil {
		t.Fatalf("find all channels after rename: %v", err)
	}
	channels, ok = list.([]model.Channel)
	if !ok || len(channels) != 1 || channels[0].Name != "新频道" {
		t.Fatalf("expected refreshed channel list, got %+v", list)
	}
	one, err = svc.FindTGChannels(true, false)
	if err != nil {
		t.Fatalf("find one channel after rename: %v", err)
	}
	first, ok = one.(*model.Channel)
	if !ok || first.Name != "新频道" {
		t.Fatalf("expected refreshed single channel, got %+v", one)
	}

	// 删除频道后缓存失效，查询回到“无频道”状态
	if err := svc.DeleteTGChannel(channelID); err != nil {
		t.Fatalf("delete channel: %v", err)
	}
	if deleted, err := svc.GetChannelByID(channelID); err != nil || deleted != nil {
		t.Fatalf("expected channel to be gone, got %+v (%v)", deleted, err)
	}
	list, err = svc.FindTGChannels(false, false)
	if err != nil {
		t.Fatalf("find all channels after delete: %v", err)
	}
	if channels, ok = list.([]model.Channel); !ok || len(channels) != 0 {
		t.Fatalf("expected empty channel list after delete, got %+v", list)
	}
	if gone, err := svc.FindTGChannels(true, false); err != nil || gone != nil {
		t.Fatalf("expected no available channel after delete, got %+v (%v)", gone, err)
	}
}
