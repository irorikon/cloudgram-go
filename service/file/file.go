package file

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"gorm.io/gorm"
)

type FileService struct{}

var FileApp = new(FileService)

// nameOrderCache 缓存当前数据库可用的中文排序表达式，避免每次列目录都探测一遍
var nameOrderCache struct {
	sync.RWMutex
	dialector string
	order     string
}

// currentDialector 返回当前数据库驱动名称，未初始化时返回空字符串
func currentDialector() string {
	if config.DB == nil || config.DB.Dialector == nil {
		return ""
	}
	return config.DB.Dialector.Name()
}

// nameOrderCandidates 返回当前数据库可用的排序表达式候选。
// PostgreSQL 支持 convert_to，可按 GBK/UTF8 编码排序得到拼音顺序；
// SQLite/MySQL 等不支持 convert_to，直接按普通字符串排序，避免每次查询都先报错再回退。
func nameOrderCandidates() []string {
	if currentDialector() == "postgres" {
		return []string{"convert_to(name, 'GBK') ASC", "convert_to(name, 'UTF8') ASC", "name ASC"}
	}
	return []string{"name ASC"}
}

// cachedNameOrder 读取缓存的排序表达式，驱动变化（如测试中切换数据库）时视为未命中
func cachedNameOrder(dialector string) string {
	nameOrderCache.RLock()
	defer nameOrderCache.RUnlock()
	if nameOrderCache.dialector != dialector {
		return ""
	}
	return nameOrderCache.order
}

// cacheNameOrder 记录排序表达式，order 为空表示缓存失效
func cacheNameOrder(dialector, order string) {
	nameOrderCache.Lock()
	nameOrderCache.dialector = dialector
	nameOrderCache.order = order
	nameOrderCache.Unlock()
}

// isConvertToError 判断错误是否来自数据库不支持 convert_to 排序表达式
func isConvertToError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "GBK") || strings.Contains(msg, "UTF8") || strings.Contains(msg, "convert_to")
}

// listFiles 查询指定频道、指定目录下的文件列表
// onlyDirs 为 true 时只返回文件夹；排序时文件夹优先，名称按拼音(GBK)顺序
func (f *FileService) listFiles(channelID int64, parentID *uuid.UUID, onlyDirs bool) ([]*model.File, error) {
	if channelID == 0 {
		return nil, errors.New("channel_id is required")
	}

	// 非根目录时校验父目录归属，避免跨频道读取
	if parentID != nil {
		parent, err := f.GetFileInfo(*parentID)
		if err != nil {
			return nil, errors.New("parent directory not found")
		}
		if !parent.IsDir {
			return nil, errors.New("parent is not a directory")
		}
		if parent.ChannelID != channelID {
			return nil, errors.New("parent directory does not belong to this channel")
		}
	}

	build := func(order string) *gorm.DB {
		query := config.DB.Model(&model.File{}).Where("channel_id = ?", channelID)
		if onlyDirs {
			query = query.Where("is_dir = ?", true)
		}
		if parentID == nil {
			query = query.Where("parent_id IS NULL")
		} else {
			query = query.Where("parent_id = ?", parentID)
		}
		if !onlyDirs {
			query = query.Order("is_dir DESC")
		}
		return query.Order(order)
	}

	var files []*model.File
	var err error
	dialector := currentDialector()

	// 优先使用缓存的排序表达式，命中时只执行一次查询
	if order := cachedNameOrder(dialector); order != "" {
		files = nil
		err = build(order).Find(&files).Error
		if err == nil {
			return files, nil
		}
		if !isConvertToError(err) {
			return files, err
		}
		// 缓存的表达式失效（例如数据库更换），清空缓存后重新探测
		cacheNameOrder(dialector, "")
	}

	// 依次尝试 GBK 拼音排序、UTF8 排序，数据库不支持 convert_to 时退回普通排序，
	// 探测成功后缓存结果，后续查询不再产生失败的 SQL
	for _, order := range nameOrderCandidates() {
		files = nil
		err = build(order).Find(&files).Error
		if err == nil {
			cacheNameOrder(dialector, order)
			break
		}
		if !isConvertToError(err) {
			break
		}
	}
	return files, err
}

// GetFileList 获取指定频道目录下的文件列表（文件夹优先）
func (f *FileService) GetFileList(channelID int64, parentID *uuid.UUID) ([]*model.File, error) {
	return f.listFiles(channelID, parentID, false)
}

// GetFoldersByParentId 根据父目录ID获取指定频道下的文件夹列表
func (f *FileService) GetFoldersByParentId(channelID int64, parentID *uuid.UUID) ([]*model.File, error) {
	return f.listFiles(channelID, parentID, true)
}

// IsWithinDirectory 判断文件是否位于指定频道、指定目录的子树内。
// ancestorID 为 nil 表示频道根目录，此时只要求文件属于该频道。
func (f *FileService) IsWithinDirectory(file *model.File, channelID int64, ancestorID *uuid.UUID) bool {
	if file == nil || channelID == 0 || file.ChannelID != channelID {
		return false
	}
	if ancestorID == nil {
		return true
	}
	if file.ID == *ancestorID {
		return true
	}
	if file.ParentID == nil {
		return false
	}

	// 沿父目录向上回溯，数据异常（父目录缺失或出现环）时按不在范围内处理
	currentID := *file.ParentID
	for depth := 0; depth < 64; depth++ {
		if currentID == *ancestorID {
			return true
		}
		parent, err := f.GetFileInfo(currentID)
		if err != nil || parent.ParentID == nil {
			return false
		}
		currentID = *parent.ParentID
	}
	return false
}

// GetFileInfo 根据ID获取文件信息
func (f *FileService) GetFileInfo(fileID uuid.UUID) (*model.File, error) {
	var file model.File
	err := config.DB.First(&file, "id = ?", fileID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("file not found")
	}
	return &file, err
}

// GetFilesInfo 根据ID获取文件信息
func (f *FileService) GetFilesInfo(fileIDs uuid.UUIDs) ([]model.File, error) {
	if len(fileIDs) == 0 {
		return []model.File{}, nil
	}

	var files []model.File
	if err := config.DB.
		Where("id IN (?)", fileIDs).
		Find(&files).Error; err != nil {
		return nil, fmt.Errorf("failed to query files: %w", err)
	}

	return files, nil
}

// GetFileIDRecursively 递归获取文件ID
// 如果传入的是文件，返回包含该文件ID的切片
// 如果传入的是目录，返回该目录下所有文件的ID
func (f *FileService) GetFileIDRecursively(id uuid.UUID) ([]uuid.UUID, error) {
	query := `
		WITH RECURSIVE descendants(id, is_dir) AS (
			SELECT id, is_dir FROM files WHERE id = ?
			UNION ALL
			SELECT f.id, f.is_dir FROM files f
			INNER JOIN descendants d ON f.parent_id = d.id
		)
		SELECT id FROM descendants WHERE is_dir = false
	`

	var fileIDs []uuid.UUID
	err := config.DB.Raw(query, id).Scan(&fileIDs).Error
	return fileIDs, err
}

// GetFileDetailedRecursively 递归获取文件详细信息
func (f *FileService) GetFileDetailedRecursively(id uuid.UUID) ([]*model.File, error) {
	query := `
		WITH RECURSIVE descendants(id, is_dir) AS (
			SELECT id, is_dir FROM files WHERE id = ?
			UNION ALL
			SELECT f.id, f.is_dir FROM files f
			INNER JOIN descendants d ON f.parent_id = d.id
		)
		SELECT f.* FROM files f
		INNER JOIN descendants d ON f.id = d.id
		WHERE d.is_dir = false
	`

	var files []*model.File
	err := config.DB.Raw(query, id).Scan(&files).Error
	return files, err
}

// GetFileInfoByName 根据文件名、所属频道和父目录查询文件
func (f *FileService) GetFileInfoByName(channelID int64, name string, parentID *uuid.UUID) (*model.File, error) {
	var file model.File
	query := config.DB.Where("name = ? AND channel_id = ?", name, channelID)

	// 处理父ID为nil的情况
	if parentID == nil {
		query = query.Where("parent_id IS NULL")
	} else {
		query = query.Where("parent_id = ?", parentID)
	}

	err := query.First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &file, err
}

// GetFilesInfoByName 根据文件名、所属频道和父目录查询文件
func (f *FileService) GetFilesInfoByName(channelID int64, names []string, parentID *uuid.UUID) ([]model.File, error) {
	if len(names) == 0 {
		return []model.File{}, nil
	}

	var files []model.File
	query := config.DB.Where("name IN ? AND channel_id = ?", names, channelID)

	if parentID == nil {
		query = query.Where("parent_id IS NULL")
	} else {
		query = query.Where("parent_id = ?", parentID)
	}

	if err := query.Find(&files).Error; err != nil {
		return nil, fmt.Errorf("failed to query files by name: %w", err)
	}

	return files, nil
}

// AddFileInfo 在指定频道下添加文件或目录
// 会校验频道存在、父目录存在且属于同一频道，并检查同级重名
func (f *FileService) AddFileInfo(channelID int64, name, mimeType string, parentID *uuid.UUID, isDir bool, size int64) (*model.File, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("invalid file name")
	}
	if channelID == 0 {
		return nil, errors.New("channel_id is required")
	}

	var channelCount int64
	if err := config.DB.Model(&model.Channel{}).Where("channel_id = ?", channelID).Count(&channelCount).Error; err != nil {
		return nil, fmt.Errorf("failed to check channel: %w", err)
	}
	if channelCount == 0 {
		return nil, errors.New("channel not found")
	}

	if parentID != nil {
		parent, err := f.GetFileInfo(*parentID)
		if err != nil {
			return nil, errors.New("parent directory not found")
		}
		if !parent.IsDir {
			return nil, errors.New("parent is not a directory")
		}
		if parent.ChannelID != channelID {
			return nil, errors.New("parent directory does not belong to this channel")
		}
	}

	// 检查文件是否已存在
	existing, err := f.GetFileInfoByName(channelID, name, parentID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, errors.New("file already exists")
	}

	// 创建新文件
	file := &model.File{
		ID:        uuid.New(),
		Name:      name,
		ParentID:  parentID,
		ChannelID: channelID,
		IsDir:     isDir,
		Size:      size,
		MimeType:  mimeType,
	}
	err = config.DB.Create(file).Error
	return file, err
}

// UpdateFileInfo 更新文件
func (f *FileService) UpdateFileInfo(fileID uuid.UUID, fileIDs uuid.UUIDs, action, newName string, newParentID *uuid.UUID) (any, error) {
	switch action {
	case "rename":
		return f.renameFile(fileID, newName)
	case "move":
		return f.moveFile(fileID, fileIDs, newParentID)
	}
	return nil, errors.New("invalid action")
}

func (f *FileService) renameFile(fileID uuid.UUID, newName string) (*model.File, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" || fileID == uuid.Nil {
		return nil, errors.New("invalid params")
	}

	file, err := f.GetFileInfo(fileID)
	if err != nil || file == nil {
		return nil, fmt.Errorf("file not found: %s", fileID.String())
	}

	// 名称未变化时直接返回，避免误报重名
	if newName == file.Name {
		return file, nil
	}

	// 检查目标位置是否已存在同名文件
	if exists, _ := f.GetFileInfoByName(file.ChannelID, newName, file.ParentID); exists != nil && exists.ID != file.ID {
		return nil, errors.New("file name already exists")
	}

	err = config.DB.Model(&model.File{}).Where("id = ?", fileID).
		Update("name", newName).Error
	return f.GetFileInfo(fileID)
}

// moveFile 移动文件
func (f *FileService) moveFile(fileID uuid.UUID, fileIDs uuid.UUIDs, newParentID *uuid.UUID) ([]model.File, error) {
	var moveIds []uuid.UUID

	// 参数验证
	if fileID == uuid.Nil && len(fileIDs) == 0 {
		return nil, errors.New("invalid file id")
	} else if fileID != uuid.Nil && len(fileIDs) > 0 {
		return nil, errors.New("cannot specify both fileID and fileIDs")
	} else if fileID != uuid.Nil {
		moveIds = append(moveIds, fileID)
	} else {
		moveIds = fileIDs
	}

	// 获取要移动的文件信息
	files, err := f.GetFilesInfo(moveIds)
	if err != nil {
		return nil, fmt.Errorf("failed to get files: %w", err)
	}
	if len(files) == 0 {
		return nil, errors.New("files not found")
	}

	// 只允许在同一频道内移动
	channelID := files[0].ChannelID
	for _, file := range files {
		if file.ChannelID != channelID {
			return nil, errors.New("cannot move files across channels")
		}
	}

	// 检查目标目录是否存在（如果不为nil）
	if newParentID != nil {
		parentFiles, err := f.GetFilesInfo([]uuid.UUID{*newParentID})
		if err != nil || len(parentFiles) == 0 {
			return nil, errors.New("target directory not found")
		}
		if !parentFiles[0].IsDir {
			return nil, errors.New("target is not a directory")
		}
		if parentFiles[0].ChannelID != channelID {
			return nil, errors.New("target directory does not belong to the same channel")
		}
	}

	// 检查不能移动到自身
	for _, file := range files {
		if newParentID != nil && file.ID == *newParentID {
			return nil, errors.New("cannot move to self")
		}
	}

	// 如果是目录，检查循环依赖（目标目录不是根目录时才检查）
	for _, file := range files {
		if file.IsDir && newParentID != nil {
			// 检查 newParentID 是否是 fileID 的子孙
			isDescendant, err := f.isDescendant(file.ID, *newParentID)
			if err != nil {
				return nil, fmt.Errorf("failed to check directory hierarchy: %v", err)
			}
			if isDescendant {
				return nil, errors.New("cannot move a directory into its own subdirectory")
			}
		}
	}

	// 检查目标目录是否存在同名文件
	var fileNames []string
	for _, file := range files {
		fileNames = append(fileNames, file.Name)
	}

	existingFiles, err := f.GetFilesInfoByName(channelID, fileNames, newParentID)
	if err != nil {
		return nil, fmt.Errorf("failed to check duplicate names: %w", err)
	}

	// 构建现有文件映射
	existingFileMap := make(map[string]uuid.UUID)
	for _, existingFile := range existingFiles {
		existingFileMap[existingFile.Name] = existingFile.ID
	}

	// 检查重名冲突
	for _, file := range files {
		if existingID, exists := existingFileMap[file.Name]; exists && existingID != file.ID {
			return nil, fmt.Errorf("file '%s' already exists in the target directory", file.Name)
		}
	}

	// 批量更新父目录
	err = config.DB.Model(&model.File{}).
		Where("id IN ?", moveIds).
		Update("parent_id", newParentID).Error
	if err != nil {
		return nil, fmt.Errorf("failed to update parent directory: %w", err)
	}

	// 重新获取更新后的文件信息
	return f.GetFilesInfo(moveIds)
}

// isDescendant 检查 descendant 是否是 ancestor 的子孙
func (f *FileService) isDescendant(ancestor, descendant uuid.UUID) (bool, error) {
	if ancestor == uuid.Nil || descendant == uuid.Nil {
		return false, nil
	}

	query := `
		WITH RECURSIVE children(id) AS (
			SELECT id FROM files WHERE id = ?
			UNION ALL
			SELECT f.id FROM files f
			INNER JOIN children c ON f.parent_id = c.id
		)
		SELECT 1 FROM children WHERE id = ?
		LIMIT 1
	`

	var exists bool
	err := config.DB.Raw(query, ancestor, descendant).Scan(&exists).Error
	return exists, err
}

// DeleteFile 删除文件及其分片信息
func (f *FileService) DeleteFile(fileID uuid.UUID, recursive bool) error {
	if fileID == uuid.Nil {
		return errors.New("invalid file id")
	}

	var file model.File
	if err := config.DB.Select("is_dir").Where("id = ?", fileID).First(&file).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("file not found")
		}
		return err
	}

	if file.IsDir && !recursive {
		return errors.New("cannot delete a directory without recursive flag")
	}

	return config.DB.Transaction(func(tx *gorm.DB) error {
		// 获取要删除的文件ID
		var ids []uuid.UUID
		if file.IsDir {
			query := `WITH RECURSIVE descendants(id) AS (
				SELECT id FROM files WHERE id = ?
				UNION ALL
				SELECT f.id FROM files f
				INNER JOIN descendants d ON f.parent_id = d.id
			) SELECT id FROM descendants`
			if err := tx.Raw(query, fileID).Scan(&ids).Error; err != nil {
				return err
			}
		} else {
			ids = []uuid.UUID{fileID}
		}

		// 如果没有文件要删除，直接返回
		if len(ids) == 0 {
			return nil
		}

		// 删除分片
		if err := tx.Delete(&model.FileChunk{}, "file_id IN ?", ids).Error; err != nil {
			return err
		}

		// 删除文件
		return tx.Delete(&model.File{}, "id IN ?", ids).Error
	})
}
