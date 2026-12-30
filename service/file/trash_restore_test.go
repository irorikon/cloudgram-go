package file

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
)

func TestRestoreParentStates(t *testing.T) {
	setupChannelScopeTestDB(t)
	const channelID = int64(-1008)
	if err := config.DB.Create(&model.Channel{ChannelID: channelID, Name: "channel"}).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}
	svc := new(FileService)

	// 父目录仍在回收站中（独立分组的历史数据）时应拒绝恢复并提示先恢复目录
	dir, err := svc.AddFileInfo(channelID, "dir", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add dir: %v", err)
	}
	child, err := svc.AddFileInfo(channelID, "child.txt", "text/plain", &dir.ID, false, 4)
	if err != nil {
		t.Fatalf("add child: %v", err)
	}
	if _, err := svc.TrashFile(dir.ID, true); err != nil {
		t.Fatalf("trash dir: %v", err)
	}
	if err := config.DB.Model(&model.File{}).Where("id = ?", child.ID).Update("trash_group_id", child.ID).Error; err != nil {
		t.Fatalf("split trash group: %v", err)
	}
	if _, err := svc.RestoreFile(child.ID); err == nil || !strings.Contains(err.Error(), "回收站") {
		t.Fatalf("expected restore to require restoring parent first, got %v", err)
	}

	// 父目录记录已不存在（彻底删除）时恢复到频道根目录
	orphan, err := svc.AddFileInfo(channelID, "orphan.txt", "text/plain", nil, false, 4)
	if err != nil {
		t.Fatalf("add orphan: %v", err)
	}
	if err := config.DB.Model(&model.File{}).Where("id = ?", orphan.ID).
		Updates(map[string]any{"trashed_at": time.Now(), "trash_group_id": orphan.ID}).Error; err != nil {
		t.Fatalf("mark orphan trashed: %v", err)
	}
	missingParent := uuid.New()
	if err := config.DB.Model(&model.File{}).Where("id = ?", orphan.ID).Update("parent_id", missingParent).Error; err != nil {
		t.Fatalf("break orphan parent: %v", err)
	}
	restored, err := svc.RestoreFile(orphan.ID)
	if err != nil || restored.ParentID != nil || restored.Name != "orphan.txt" {
		t.Fatalf("expected orphan restored at channel root, got %+v (%v)", restored, err)
	}
	root, err := svc.GetFileList(channelID, nil)
	if err != nil {
		t.Fatalf("list root: %v", err)
	}
	if !slices.ContainsFunc(root, func(item *model.File) bool { return item.ID == orphan.ID }) {
		t.Fatalf("expected orphan visible at root, got %+v", root)
	}
}

// 回收站按频道隔离：只列出指定频道的条目
func TestTrashListIsolatesChannels(t *testing.T) {
	setupChannelScopeTestDB(t)
	const channelA, channelB = int64(-1009), int64(-1010)
	for _, id := range []int64{channelA, channelB} {
		if err := config.DB.Create(&model.Channel{ChannelID: id, Name: "channel"}).Error; err != nil {
			t.Fatalf("create channel: %v", err)
		}
	}
	svc := new(FileService)
	fileA, err := svc.AddFileInfo(channelA, "a.txt", "text/plain", nil, false, 1)
	if err != nil {
		t.Fatalf("add file in channel A: %v", err)
	}
	fileB, err := svc.AddFileInfo(channelB, "b.txt", "text/plain", nil, false, 1)
	if err != nil {
		t.Fatalf("add file in channel B: %v", err)
	}
	if _, err := svc.TrashFile(fileA.ID, false); err != nil {
		t.Fatalf("trash file A: %v", err)
	}
	if _, err := svc.TrashFile(fileB.ID, false); err != nil {
		t.Fatalf("trash file B: %v", err)
	}
	itemsA, err := svc.GetTrashList(channelA)
	if err != nil || len(itemsA) != 1 || itemsA[0].ID != fileA.ID {
		t.Fatalf("expected only channel A trash item, got %+v (%v)", itemsA, err)
	}
	if _, err := svc.GetTrashList(0); err == nil {
		t.Fatalf("expected channel_id requirement error")
	}
}
