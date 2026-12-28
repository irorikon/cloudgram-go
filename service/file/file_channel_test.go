package file

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service/channel"
	"gorm.io/gorm"
)

func setupChannelScopeTestDB(t *testing.T) {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "scope.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Channel{}, &model.File{}, &model.FileChunk{}, &model.TempChunk{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	config.DB = db
}

func TestFileServiceChannelIsolation(t *testing.T) {
	setupChannelScopeTestDB(t)

	const channelA, channelB = int64(-1001), int64(-1002)
	for _, id := range []int64{channelA, channelB} {
		if err := config.DB.Create(&model.Channel{ChannelID: id, Name: "channel"}).Error; err != nil {
			t.Fatalf("create channel: %v", err)
		}
	}

	service := new(FileService)

	// 不同频道根目录下允许同名目录
	dirA, err := service.AddFileInfo(channelA, "docs", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add dir in channel A: %v", err)
	}
	if dirA.ChannelID != channelA {
		t.Fatalf("expected channel_id %d, got %d", channelA, dirA.ChannelID)
	}
	dirB, err := service.AddFileInfo(channelB, "docs", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add same-name dir in channel B: %v", err)
	}

	// 同一频道根目录下重复名称应被拒绝
	if _, err := service.AddFileInfo(channelA, "docs", "", nil, true, 0); err == nil {
		t.Fatalf("expected duplicate name in channel A to fail")
	}

	// 子目录与文件创建在各自频道下
	fileA, err := service.AddFileInfo(channelA, "a.txt", "text/plain", &dirA.ID, false, 10)
	if err != nil {
		t.Fatalf("add file under dir A: %v", err)
	}
	if _, err := service.AddFileInfo(channelB, "a.txt", "text/plain", &dirA.ID, false, 10); err == nil {
		t.Fatalf("expected cross-channel parent to be rejected")
	}

	// 列表只返回指定频道的数据
	listA, err := service.GetFileList(channelA, nil)
	if err != nil {
		t.Fatalf("list channel A: %v", err)
	}
	if len(listA) != 1 || listA[0].ID != dirA.ID {
		t.Fatalf("channel A root list should only contain dirA, got %+v", listA)
	}
	listB, err := service.GetFileList(channelB, nil)
	if err != nil {
		t.Fatalf("list channel B: %v", err)
	}
	if len(listB) != 1 || listB[0].ID != dirB.ID {
		t.Fatalf("channel B root list should only contain dirB, got %+v", listB)
	}

	// 用其它频道目录作为父目录读取列表应被拒绝
	if _, err := service.GetFileList(channelB, &dirA.ID); err == nil {
		t.Fatalf("expected listing channel B with channel A parent to fail")
	}

	// 仅目录列表同样按频道隔离
	dirsB, err := service.GetFoldersByParentId(channelB, nil)
	if err != nil {
		t.Fatalf("list dirs channel B: %v", err)
	}
	if len(dirsB) != 1 || dirsB[0].ID != dirB.ID {
		t.Fatalf("channel B dirs should only contain dirB, got %+v", dirsB)
	}

	// 不能移动到其它频道的目录
	dirOther, err := service.AddFileInfo(channelB, "archive", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add dir in channel B: %v", err)
	}
	if _, err := service.UpdateFileInfo(uuid.Nil, uuid.UUIDs{fileA.ID}, "move", "", &dirOther.ID); err == nil {
		t.Fatalf("expected cross-channel move to fail")
	}

	// 频道内移动到根目录正常
	if _, err := service.UpdateFileInfo(uuid.Nil, uuid.UUIDs{fileA.ID}, "move", "", nil); err != nil {
		t.Fatalf("move to own channel root: %v", err)
	}
	moved, err := service.GetFileInfo(fileA.ID)
	if err != nil {
		t.Fatalf("get moved file: %v", err)
	}
	if moved.ParentID != nil || moved.ChannelID != channelA {
		t.Fatalf("moved file should stay in channel A root, got parent=%v channel=%d", moved.ParentID, moved.ChannelID)
	}

	// 不同频道根目录下允许同名文件
	if _, err := service.AddFileInfo(channelB, "report.txt", "", nil, false, 1); err != nil {
		t.Fatalf("add report in channel B: %v", err)
	}
	filesA, err := service.AddFileInfo(channelA, "report.txt", "", nil, false, 1)
	if err != nil {
		t.Fatalf("add report in channel A with same name as channel B: %v", err)
	}

	// 重命名查重只在同频道内生效
	if _, err := service.UpdateFileInfo(filesA.ID, nil, "rename", "summary.txt", nil); err != nil {
		t.Fatalf("rename inside channel A: %v", err)
	}
	if _, err := service.UpdateFileInfo(filesA.ID, nil, "rename", "docs", nil); err == nil {
		t.Fatalf("expected rename to conflicting name in same channel to fail")
	}
	if _, err := service.UpdateFileInfo(filesA.ID, nil, "rename", "report.txt", nil); err != nil {
		t.Fatalf("rename back inside channel A: %v", err)
	}

	// 频道下仍有文件时禁止删除频道
	channelService := channel.ChannelApp
	if err := channelService.DeleteTGChannel(channelA); err == nil {
		t.Fatalf("expected delete channel with files to fail")
	}

	// 清空文件后可以删除频道
	if err := service.DeleteFile(dirA.ID, true); err != nil {
		t.Fatalf("delete dir A: %v", err)
	}
	for _, id := range []uuid.UUID{fileA.ID, filesA.ID} {
		_ = service.DeleteFile(id, false)
	}
	remaining, err := service.GetFileList(channelA, nil)
	if err != nil {
		t.Fatalf("list channel A after cleanup: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected channel A to be empty, got %d", len(remaining))
	}
	if err := channelService.DeleteTGChannel(channelA); err != nil {
		t.Fatalf("delete empty channel: %v", err)
	}
}
