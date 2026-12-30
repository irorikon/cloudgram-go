package file

import (
	"slices"
	"testing"

	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/cache/cachetest"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
)

func TestTrashRestoreAndPurgeLifecycle(t *testing.T) {
	setupChannelScopeTestDB(t)
	fake := cachetest.Enable(t)

	const channelID = int64(-1006)
	if err := config.DB.Create(&model.Channel{ChannelID: channelID, Name: "channel"}).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}

	svc := new(FileService)
	docs, err := svc.AddFileInfo(channelID, "docs", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add dir: %v", err)
	}
	sub, err := svc.AddFileInfo(channelID, "sub", "", &docs.ID, true, 0)
	if err != nil {
		t.Fatalf("add sub dir: %v", err)
	}
	file, err := svc.AddFileInfo(channelID, "a.txt", "text/plain", &sub.ID, false, 12)
	if err != nil {
		t.Fatalf("add file: %v", err)
	}
	chunk := &model.FileChunk{
		FileID:         file.ID,
		ChunkIndex:     0,
		ChunkSize:      12,
		ChannelID:      channelID,
		TelegramFileID: "tg-file",
		TelegramMsgID:  501,
	}
	if err := config.DB.Create(chunk).Error; err != nil {
		t.Fatalf("create chunk: %v", err)
	}

	// 预热详情与列表缓存，验证移入回收站后缓存失效
	if _, err := svc.GetFileInfo(file.ID); err != nil {
		t.Fatalf("warm file detail cache: %v", err)
	}
	if _, err := svc.GetFileList(channelID, nil); err != nil {
		t.Fatalf("warm root list cache: %v", err)
	}
	infoKey := cache.FileInfoKey(file.ID)

	// 非空目录必须显式声明递归才能移入回收站
	if _, err := svc.TrashFile(docs.ID, false); err == nil {
		t.Fatalf("expected trashing non-empty dir without recursive flag to fail")
	}

	count, err := svc.TrashFile(docs.ID, true)
	if err != nil || count != 3 {
		t.Fatalf("expected 3 records trashed, got %d (%v)", count, err)
	}

	// 回收站中的记录对常规读取路径不可见，且缓存已失效
	if slices.Contains(fake.Keys(), infoKey) {
		t.Fatalf("expected detail cache %q to be removed after trashing, got %v", infoKey, fake.Keys())
	}
	if _, err := svc.GetFileInfo(file.ID); err == nil {
		t.Fatalf("expected trashed file to be invisible to GetFileInfo")
	}
	if list, err := svc.GetFileList(channelID, nil); err != nil || len(list) != 0 {
		t.Fatalf("expected empty root list after trashing, got %+v (%v)", list, err)
	}
	if existing, err := svc.GetFileInfoByName(channelID, "docs", nil); err != nil || existing != nil {
		t.Fatalf("expected trashed name to be reusable, got %+v (%v)", existing, err)
	}
	if _, err := svc.TrashFile(docs.ID, true); err == nil {
		t.Fatalf("expected trashing an already trashed record to fail")
	}

	// 回收站只列出顶层条目，子项按分组整组处理
	items, err := svc.GetTrashList(channelID)
	if err != nil || len(items) != 1 || items[0].ID != docs.ID {
		t.Fatalf("expected only top-level trashed dir, got %+v (%v)", items, err)
	}
	groupIDs, err := svc.GetTrashGroupIDs(file.ID)
	if err != nil || len(groupIDs) != 3 {
		t.Fatalf("expected 3 records in trash group, got %v (%v)", groupIDs, err)
	}

	// 通过子项ID恢复时整组恢复，父目录与文件重新可用
	restored, err := svc.RestoreFile(file.ID)
	if err != nil || restored == nil || restored.ID != docs.ID || restored.ParentID != nil {
		t.Fatalf("expected docs dir restored at root, got %+v (%v)", restored, err)
	}
	if _, err := svc.GetFileInfo(file.ID); err != nil {
		t.Fatalf("expected file visible after restore: %v", err)
	}
	if items, err := svc.GetTrashList(channelID); err != nil || len(items) != 0 {
		t.Fatalf("expected empty trash after restore, got %+v (%v)", items, err)
	}
	if child, err := svc.GetFileInfoByName(channelID, "sub", &docs.ID); err != nil || child == nil {
		t.Fatalf("expected sub dir restored under docs, got %+v (%v)", child, err)
	}

	// 再次移入并彻底删除：文件记录与分片记录一起删除，且不可再恢复或彻底删除
	if _, err := svc.TrashFile(docs.ID, true); err != nil {
		t.Fatalf("trash again: %v", err)
	}
	if err := svc.PurgeTrashedFiles(docs.ID); err != nil {
		t.Fatalf("purge trashed dir: %v", err)
	}
	var fileCount, chunkCount int64
	if err := config.DB.Model(&model.File{}).Where("id IN ?", groupIDs).Count(&fileCount).Error; err != nil {
		t.Fatalf("count files: %v", err)
	}
	if fileCount != 0 {
		t.Fatalf("expected purged file records removed, %d left", fileCount)
	}
	if err := config.DB.Model(&model.FileChunk{}).Where("file_id = ?", file.ID).Count(&chunkCount).Error; err != nil {
		t.Fatalf("count chunks: %v", err)
	}
	if chunkCount != 0 {
		t.Fatalf("expected purged chunk records removed, %d left", chunkCount)
	}
	if _, err := svc.RestoreFile(docs.ID); err == nil {
		t.Fatalf("expected restoring purged record to fail")
	}
	if err := svc.PurgeTrashedFiles(docs.ID); err == nil {
		t.Fatalf("expected purging purged record to fail")
	}
}
