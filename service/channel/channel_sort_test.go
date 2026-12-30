package channel

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"gorm.io/gorm"
)

// TestFindTGChannelsOldestFirst 频道 ID 为负数时仍按创建时间取第一个频道，
// 避免主键排序让最后创建的频道成为默认频道
func TestFindTGChannelsOldestFirst(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "channel-sort.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Channel{}, &model.File{}, &model.FileChunk{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	prevDB := config.DB
	config.DB = db
	t.Cleanup(func() { config.DB = prevDB })

	svc := ChannelApp
	const firstID = int64(-1001111111111)
	const secondID = int64(-1002222222222)
	// secondID 数值更小，旧实现按主键升序会把它当成第一个频道
	if _, err := svc.CreateTGChannel(firstID, "最早创建的频道"); err != nil {
		t.Fatalf("create first channel: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := svc.CreateTGChannel(secondID, "后创建的频道"); err != nil {
		t.Fatalf("create second channel: %v", err)
	}

	list, err := svc.FindTGChannels(false, false)
	if err != nil {
		t.Fatalf("find all channels: %v", err)
	}
	channels, ok := list.([]model.Channel)
	if !ok || len(channels) != 2 {
		t.Fatalf("expected two channels, got %+v", list)
	}
	if channels[0].ChannelID != firstID || channels[1].ChannelID != secondID {
		t.Fatalf("expected channels ordered by created time, got %+v", channels)
	}

	one, err := svc.FindTGChannels(true, false)
	if err != nil {
		t.Fatalf("find default channel: %v", err)
	}
	first, ok := one.(*model.Channel)
	if !ok || first.ChannelID != firstID {
		t.Fatalf("expected oldest channel as default, got %+v", one)
	}
}
