package initialize

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"gorm.io/gorm"
)

func TestBackfillFileChannels(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "backfill.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Channel{}, &model.File{}, &model.FileChunk{}, &model.TempChunk{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	config.DB = db

	const channelID = int64(-1001)

	dir := &model.File{ID: uuid.New(), Name: "docs", IsDir: true, ChannelID: 0}
	if err := db.Create(dir).Error; err != nil {
		t.Fatalf("create dir: %v", err)
	}
	file := &model.File{ID: uuid.New(), Name: "a.txt", ParentID: &dir.ID, ChannelID: 0}
	if err := db.Create(file).Error; err != nil {
		t.Fatalf("create file: %v", err)
	}
	if err := db.Create(&model.FileChunk{
		FileID:     file.ID,
		ChunkIndex: 0,
		ChunkSize:  10,
		ChannelID:  channelID,
	}).Error; err != nil {
		t.Fatalf("create chunk: %v", err)
	}
	// 无分片、无子节点的历史空目录无法推断频道，应保持 0
	orphan := &model.File{ID: uuid.New(), Name: "empty", IsDir: true, ChannelID: 0}
	if err := db.Create(orphan).Error; err != nil {
		t.Fatalf("create orphan dir: %v", err)
	}

	backfillFileChannels()

	check := func(id uuid.UUID, want int64) {
		t.Helper()
		var got model.File
		if err := db.First(&got, "id = ?", id).Error; err != nil {
			t.Fatalf("load file %s: %v", id, err)
		}
		if got.ChannelID != want {
			t.Fatalf("file %s channel_id = %d, want %d", got.Name, got.ChannelID, want)
		}
	}
	check(file.ID, channelID)
	check(dir.ID, channelID)
	check(orphan.ID, 0)
}
