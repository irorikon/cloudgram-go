package file

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/cache"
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

// invalidateFileListCache 失效目录列表缓存：每个受影响目录分别删除“全部文件”和“仅文件夹”两种视图的缓存。
// 目录结构变化也会影响访客与 WebDAV 的访问范围（其中包含目录解析结果），这里一并失效；
// 访问范围的缓存键包含本地配置的频道与目录，按当前配置删除对应缓存
func invalidateFileListCache(channelID int64, parentIDs ...*uuid.UUID) {
	keys := make([]string, 0, len(parentIDs)*2+2)
	guest := config.GuestAccess()
	keys = append(keys, cache.GuestScopeKey(guest.ChannelID, guest.Directory))
	webdavChannelID, webdavDirectory := config.WebDAVScopeSettings()
	keys = append(keys, cache.WebDAVScopeKey(webdavChannelID, webdavDirectory))
	for _, parentID := range parentIDs {
		keys = append(keys,
			cache.FileListKey(channelID, parentID, false),
			cache.FileListKey(channelID, parentID, true),
		)
	}
	cache.Del(keys...)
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

	// 列表查询的缓存命中率高（文件增删改时由各写操作失效对应目录），命中时直接返回
	listKey := cache.FileListKey(channelID, parentID, onlyDirs)
	if cached, ok := cache.Get[[]*model.File](listKey); ok {
		return cached, nil
	}

	build := func(order string) *gorm.DB {
		query := config.DB.Model(&model.File{}).Where("channel_id = ? AND trashed_at IS NULL", channelID)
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
			cache.Set(listKey, files)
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
	if err == nil {
		cache.Set(listKey, files)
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

// GetFileInfo 根据ID获取文件信息。
// 文件详情是列目录、上传、下载、访客访问等链路的公共前置查询，结果会写入 Redis 缓存（启用时），
// 重命名、移动、删除等写操作会失效对应缓存
func (f *FileService) GetFileInfo(fileID uuid.UUID) (*model.File, error) {
	key := cache.FileInfoKey(fileID)
	if cached, ok := cache.Get[*model.File](key); ok && cached != nil {
		return cached, nil
	}
	var file model.File
	// 回收站中的文件视为不存在，使其对详情、下载、预览等常规读取路径不可见
	err := config.DB.Where("id = ? AND trashed_at IS NULL", fileID).First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("file not found")
	}
	if err != nil {
		return nil, err
	}
	cache.Set(key, &file)
	return &file, nil
}

// GetFilesInfo 根据ID获取文件信息
func (f *FileService) GetFilesInfo(fileIDs uuid.UUIDs) ([]model.File, error) {
	if len(fileIDs) == 0 {
		return []model.File{}, nil
	}

	var files []model.File
	if err := config.DB.
		Where("id IN (?) AND trashed_at IS NULL", fileIDs).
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
			SELECT id, is_dir FROM files WHERE id = ? AND trashed_at IS NULL
			UNION ALL
			SELECT f.id, f.is_dir FROM files f
			INNER JOIN descendants d ON f.parent_id = d.id
			WHERE f.trashed_at IS NULL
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
			SELECT id, is_dir FROM files WHERE id = ? AND trashed_at IS NULL
			UNION ALL
			SELECT f.id, f.is_dir FROM files f
			INNER JOIN descendants d ON f.parent_id = d.id
			WHERE f.trashed_at IS NULL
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
	query := config.DB.Where("name = ? AND channel_id = ? AND trashed_at IS NULL", name, channelID)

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
	query := config.DB.Where("name IN ? AND channel_id = ? AND trashed_at IS NULL", names, channelID)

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

// ValidateFileName 校验文件/目录名称：不能为空、"."、".."，不能包含路径分隔符或控制字符，
// 必须是合法 UTF-8 且不超过 255 个字符。用于创建目录、重命名与分片合并
func ValidateFileName(name string) error {
	if name == "" || name == "." || name == ".." || !utf8.ValidString(name) {
		return errors.New("invalid file name")
	}
	if utf8.RuneCountInString(name) > 255 {
		return errors.New("file name too long")
	}
	if strings.ContainsAny(name, "/\\") {
		return errors.New("invalid file name")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return errors.New("invalid file name")
		}
	}
	return nil
}

// AddFileInfo 在指定频道下添加文件或目录
// 会校验频道存在、父目录存在且属于同一频道，并检查同级重名
func (f *FileService) AddFileInfo(channelID int64, name, mimeType string, parentID *uuid.UUID, isDir bool, size int64) (*model.File, error) {
	name = strings.TrimSpace(name)
	if err := ValidateFileName(name); err != nil {
		return nil, err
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
	if err := config.DB.Create(file).Error; err != nil {
		return file, err
	}
	// 新增文件/目录后父目录列表发生变化，失效其缓存
	invalidateFileListCache(channelID, parentID)
	return file, nil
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
	if fileID == uuid.Nil {
		return nil, errors.New("invalid params")
	}
	if err := ValidateFileName(newName); err != nil {
		return nil, err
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

	if err := config.DB.Model(&model.File{}).Where("id = ?", fileID).
		Update("name", newName).Error; err != nil {
		return nil, err
	}
	// 失效文件详情与其所在目录的列表缓存，下面的 GetFileInfo 会写入更新后的详情
	cache.Del(cache.FileInfoKey(fileID))
	invalidateFileListCache(file.ChannelID, file.ParentID)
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

	// 失效被移动文件的详情缓存，以及原目录与目标目录的列表缓存
	infoKeys := make([]string, 0, len(moveIds))
	affectedParents := make([]*uuid.UUID, 0, len(files)+1)
	affectedParents = append(affectedParents, newParentID)
	for _, file := range files {
		infoKeys = append(infoKeys, cache.FileInfoKey(file.ID))
		affectedParents = append(affectedParents, file.ParentID)
	}
	cache.Del(infoKeys...)
	invalidateFileListCache(channelID, affectedParents...)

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

// DeleteFile 彻底删除文件及其分片信息（不经过回收站，供回收站彻底删除等底层路径使用）
// 常规的“删除”操作请使用 TrashFile 移入回收站。
func (f *FileService) DeleteFile(fileID uuid.UUID, recursive bool) error {
	if fileID == uuid.Nil {
		return errors.New("invalid file id")
	}

	var file model.File
	if err := config.DB.Select("is_dir", "channel_id", "parent_id").Where("id = ?", fileID).First(&file).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("file not found")
		}
		return err
	}

	if file.IsDir && !recursive {
		return errors.New("cannot delete a directory without recursive flag")
	}

	// 记录事务内真正删除的文件ID，事务成功后据此失效缓存
	var deletedIDs []uuid.UUID
	err := config.DB.Transaction(func(tx *gorm.DB) error {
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
		if err := tx.Delete(&model.File{}, "id IN ?", ids).Error; err != nil {
			return err
		}
		deletedIDs = ids
		return nil
	})
	if err != nil {
		return err
	}

	// 事务成功后失效被删除文件的详情、分片缓存，以及父目录的列表缓存
	if len(deletedIDs) > 0 {
		keys := make([]string, 0, len(deletedIDs)*2)
		for _, id := range deletedIDs {
			keys = append(keys, cache.FileInfoKey(id), cache.FileChunksKey(id))
		}
		cache.Del(keys...)
	}
	invalidateFileListCache(file.ChannelID, file.ParentID)
	return nil
}
