package file

import (
	"testing"

	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
)

func TestRestoreRenamesOnConflict(t *testing.T) {
	setupChannelScopeTestDB(t)
	const channelID = int64(-1007)
	if err := config.DB.Create(&model.Channel{ChannelID: channelID, Name: "channel"}).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}
	svc := new(FileService)
	archive, err := svc.AddFileInfo(channelID, "archive", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add dir: %v", err)
	}
	file, err := svc.AddFileInfo(channelID, "a.txt", "text/plain", &archive.ID, false, 3)
	if err != nil {
		t.Fatalf("add file: %v", err)
	}
	if _, err := svc.TrashFile(file.ID, false); err != nil {
		t.Fatalf("trash file: %v", err)
	}

	// 回收站保留期间上传同名文件，恢复时应自动改名而不是冲突或覆盖
	conflict, err := svc.AddFileInfo(channelID, "a.txt", "text/plain", &archive.ID, false, 5)
	if err != nil {
		t.Fatalf("add conflicting file: %v", err)
	}
	restored, err := svc.RestoreFile(file.ID)
	if err != nil || restored.Name != "a.txt (已恢复)" || restored.ParentID == nil || *restored.ParentID != archive.ID {
		t.Fatalf("expected restored file renamed with suffix, got %+v (%v)", restored, err)
	}

	// 再次冲突时递增序号：把同名文件移入回收站并重新上传，此时 “a.txt” 与 “a.txt (已恢复)” 均被占用
	if _, err := svc.TrashFile(conflict.ID, false); err != nil {
		t.Fatalf("trash conflicting file: %v", err)
	}
	if _, err := svc.AddFileInfo(channelID, "a.txt", "text/plain", &archive.ID, false, 6); err != nil {
		t.Fatalf("add second conflicting file: %v", err)
	}
	again, err := svc.RestoreFile(conflict.ID)
	if err != nil || again.Name != "a.txt (已恢复 2)" {
		t.Fatalf("expected incremented restore name, got %+v (%v)", again, err)
	}
}
