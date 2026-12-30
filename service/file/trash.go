package file

import (
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"gorm.io/gorm"
)

// TrashFile 将文件或目录（连同其子孙）移入回收站。
// 移入回收站只是打上 TrashedAt 标记，不会删除 Telegram 中的分片消息，也不会删除分片记录，
// 因此可以随时通过 RestoreFile 恢复；只有 PurgeTrashedFiles 才会彻底删除记录。
// 同一批移入的条目共享 TrashGroupID（等于入参条目自身的ID），用于整组恢复 / 彻底删除。
// 返回本次移入回收站的记录数量（包含目录的全部子孙）。
func (f *FileService) TrashFile(fileID uuid.UUID, recursive bool) (int, error) {
	if fileID == uuid.Nil {
		return 0, errors.New("invalid file id")
	}

	var file model.File
	err := config.DB.Where("id = ? AND trashed_at IS NULL", fileID).First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, errors.New("file not found")
	}
	if err != nil {
		return 0, err
	}

	if file.IsDir && !recursive {
		return 0, errors.New("cannot delete a directory without recursive flag")
	}

	ids, err := f.collectDescendantIDs(fileID)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}

	now := time.Now()
	err = config.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Model(&model.File{}).
			Where("id IN ? AND trashed_at IS NULL", ids).
			Updates(map[string]any{"trashed_at": now, "trash_group_id": fileID}).Error
	})
	if err != nil {
		return 0, err
	}

	invalidateTrashedFileCaches(file.ChannelID, ids, file.ParentID)
	return len(ids), nil
}

// collectDescendantIDs 返回 id 自身及其全部子孙的ID（不区分记录是否已在回收站中）
func (f *FileService) collectDescendantIDs(fileID uuid.UUID) ([]uuid.UUID, error) {
	query := `WITH RECURSIVE descendants(id) AS (
		SELECT id FROM files WHERE id = ?
		UNION ALL
		SELECT f.id FROM files f
		INNER JOIN descendants d ON f.parent_id = d.id
	) SELECT id FROM descendants`
	var ids []uuid.UUID
	if err := config.DB.Raw(query, fileID).Scan(&ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// GetTrashList 列出指定频道回收站中的顶层条目（目录的子项随目录整组展示，不单独列出）
func (f *FileService) GetTrashList(channelID int64) ([]*model.File, error) {
	if channelID == 0 {
		return nil, errors.New("channel_id is required")
	}
	var files []*model.File
	err := config.DB.Model(&model.File{}).
		Where("channel_id = ? AND trashed_at IS NOT NULL AND trash_group_id = id", channelID).
		Order("trashed_at DESC").
		Find(&files).Error
	if err != nil {
		return nil, err
	}
	return files, nil
}

// GetTrashGroupIDs 返回回收站条目所在分组包含的全部记录ID（顶层条目及其子孙）
func (f *FileService) GetTrashGroupIDs(fileID uuid.UUID) ([]uuid.UUID, error) {
	file, err := f.getTrashFile(fileID)
	if err != nil {
		return nil, err
	}
	return f.trashGroupIDs(file)
}

// getTrashFile 查询回收站中的单条记录
func (f *FileService) getTrashFile(fileID uuid.UUID) (*model.File, error) {
	if fileID == uuid.Nil {
		return nil, errors.New("invalid file id")
	}
	var file model.File
	err := config.DB.Where("id = ? AND trashed_at IS NOT NULL", fileID).First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("file not found in trash")
	}
	if err != nil {
		return nil, err
	}
	return &file, nil
}

// trashGroupIDs 返回该回收站记录所在分组包含的全部记录ID
func (f *FileService) trashGroupIDs(file *model.File) ([]uuid.UUID, error) {
	groupID := trashGroupID(file)
	var ids []uuid.UUID
	if err := config.DB.Model(&model.File{}).Where("trash_group_id = ?", groupID).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		// 历史数据缺少分组ID时至少返回自身
		return []uuid.UUID{file.ID}, nil
	}
	return ids, nil
}

// trashGroupID 返回条目所属回收站分组ID，缺少分组时以自身ID作为分组
func trashGroupID(file *model.File) uuid.UUID {
	if file.TrashGroupID != nil && *file.TrashGroupID != uuid.Nil {
		return *file.TrashGroupID
	}
	return file.ID
}

// RestoreFile 将回收站中的条目整组恢复到原位置。
// 原父目录已被彻底删除时恢复到频道根目录；原父目录仍在回收站中时要求先恢复该目录；
// 目标目录下已有同名条目时自动追加“(已恢复)”后缀，避免恢复后重名冲突。
func (f *FileService) RestoreFile(fileID uuid.UUID) (*model.File, error) {
	file, err := f.getTrashFile(fileID)
	if err != nil {
		return nil, err
	}
	groupID := trashGroupID(file)

	var group []*model.File
	if err := config.DB.Where("trash_group_id = ?", groupID).Find(&group).Error; err != nil {
		return nil, err
	}
	var top *model.File
	for _, item := range group {
		if item.ID == groupID {
			top = item
			break
		}
	}
	if top == nil {
		return nil, errors.New("trash record is inconsistent")
	}

	// 确定恢复后的父目录
	parentID := top.ParentID
	if parentID != nil {
		var parent model.File
		err := config.DB.Where("id = ?", *parentID).First(&parent).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			// 原目录已被彻底删除，恢复到频道根目录
			parentID = nil
		case err != nil:
			return nil, err
		case parent.TrashedAt != nil:
			return nil, errors.New("原目录仍在回收站中，请先恢复该目录")
		case parent.ChannelID != top.ChannelID || !parent.IsDir:
			parentID = nil
		}
	}

	newName, err := f.uniqueRestoreName(top.ChannelID, top.Name, parentID)
	if err != nil {
		return nil, err
	}

	ids := make([]uuid.UUID, 0, len(group))
	for _, item := range group {
		ids = append(ids, item.ID)
	}
	oldParentID := top.ParentID

	err = config.DB.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{"name": newName}
		if parentID == nil {
			updates["parent_id"] = nil
		} else {
			updates["parent_id"] = *parentID
		}
		if err := tx.Model(&model.File{}).Where("id = ?", top.ID).Updates(updates).Error; err != nil {
			return err
		}
		return tx.Model(&model.File{}).
			Where("trash_group_id = ?", groupID).
			Updates(map[string]any{"trashed_at": nil, "trash_group_id": nil}).Error
	})
	if err != nil {
		return nil, err
	}

	invalidateTrashedFileCaches(top.ChannelID, ids, oldParentID, parentID)

	var restored model.File
	if err := config.DB.First(&restored, "id = ?", top.ID).Error; err != nil {
		return nil, err
	}
	return &restored, nil
}

// uniqueRestoreName 返回目标目录下不冲突的名称，冲突时追加“(已恢复)”后缀
func (f *FileService) uniqueRestoreName(channelID int64, name string, parentID *uuid.UUID) (string, error) {
	existing, err := f.GetFileInfoByName(channelID, name, parentID)
	if err != nil {
		return "", err
	}
	if existing == nil {
		return name, nil
	}
	for i := 1; i <= 999; i++ {
		suffix := " (已恢复)"
		if i > 1 {
			suffix = fmt.Sprintf(" (已恢复 %d)", i)
		}
		candidate := nameWithSuffix(name, suffix)
		existing, err := f.GetFileInfoByName(channelID, candidate, parentID)
		if err != nil {
			return "", err
		}
		if existing == nil {
			return candidate, nil
		}
	}
	return "", errors.New("too many files with the same name")
}

// nameWithSuffix 在名称后追加后缀，超过 255 字符时截断原名保留后缀
func nameWithSuffix(name, suffix string) string {
	limit := 255 - utf8.RuneCountInString(suffix)
	runes := []rune(name)
	if len(runes) <= limit {
		return name + suffix
	}
	return string(runes[:limit]) + suffix
}

// PurgeTrashedFiles 彻底删除回收站中的条目整组（含子孙记录与分片记录），不可恢复。
// 调用方需要删除 Telegram 消息时，应先通过 GetTrashGroupIDs 查询记录ID并取得分片信息。
func (f *FileService) PurgeTrashedFiles(fileID uuid.UUID) error {
	file, err := f.getTrashFile(fileID)
	if err != nil {
		return err
	}
	ids, err := f.trashGroupIDs(file)
	if err != nil {
		return err
	}

	err = config.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&model.FileChunk{}, "file_id IN ?", ids).Error; err != nil {
			return err
		}
		return tx.Delete(&model.File{}, "id IN ?", ids).Error
	})
	if err != nil {
		return err
	}

	invalidateTrashedFileCaches(file.ChannelID, ids, file.ParentID)
	return nil
}

// invalidateTrashedFileCaches 失效回收站变更涉及的文件详情、分片、目录列表缓存
func invalidateTrashedFileCaches(channelID int64, ids []uuid.UUID, parentIDs ...*uuid.UUID) {
	if len(ids) > 0 {
		keys := make([]string, 0, len(ids)*2)
		for _, id := range ids {
			keys = append(keys, cache.FileInfoKey(id), cache.FileChunksKey(id))
		}
		cache.Del(keys...)
	}
	invalidateFileListCache(channelID, parentIDs...)
}

