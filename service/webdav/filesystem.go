// Package webdav 提供只读 WebDAV 文件系统：把系统设置中选择的频道与目录挂载为 WebDAV 目录，
// 目录结构来自数据库中的文件记录，文件内容按分片从 Telegram 流式读取。
package webdav

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service/file"
	"github.com/irorikon/cloudgram-go/service/telegram"
	"github.com/irorikon/cloudgram-go/utils"
	xwebdav "golang.org/x/net/webdav"
)

// FileSystem 基于 CloudGram 文件库的只读 WebDAV 文件系统。
// 根目录对应挂载范围中的目录（未选择目录时为频道根目录），路径按名称逐级解析且始终限制在挂载范围内。
// 只读挂载：WebDAV 处理器不会调用写操作，接口要求的 Mkdir、RemoveAll、Rename 与 Write 也都返回 os.ErrPermission。
type FileSystem struct {
	scope *model.WebDAVScope
}

// NewFileSystem 根据已解析的访问范围创建只读 WebDAV 文件系统
func NewFileSystem(scope *model.WebDAVScope) *FileSystem {
	return &FileSystem{scope: scope}
}

func (fs *FileSystem) channelID() int64 {
	return fs.scope.Channel.ChannelID
}

// ancestorID 挂载根目录对应的目录ID，nil 表示挂载整个频道根目录
func (fs *FileSystem) ancestorID() *uuid.UUID {
	if fs.scope.Directory == nil {
		return nil
	}
	id := fs.scope.Directory.ID
	return &id
}

// root 挂载根目录节点：选择了目录时为该目录记录；挂载频道根目录时合成一个以频道名命名的根目录
func (fs *FileSystem) root() *model.File {
	if fs.scope.Directory != nil {
		return fs.scope.Directory
	}
	name := strings.TrimSpace(fs.scope.Channel.Name)
	if name == "" {
		name = "root"
	}
	record := &model.File{
		Name:      name,
		ChannelID: fs.channelID(),
		IsDir:     true,
	}
	if ch := fs.scope.Channel; ch != nil {
		record.CreatedAt = ch.CreatedAt
		record.UpdatedAt = ch.UpdatedAt
	}
	return record
}

// resolve 把 WebDAV 路径（以 / 分隔）解析为数据库中的节点；根路径返回挂载根目录。
// 路径中不存在的节点返回 os.ErrNotExist
func (fs *FileSystem) resolve(name string) (*model.File, error) {
	cleaned := path.Clean("/" + strings.ReplaceAll(name, "\\", "/"))
	if cleaned == "/" {
		return fs.root(), nil
	}

	parentID := fs.ancestorID()
	var current *model.File
	for _, segment := range strings.Split(strings.TrimPrefix(cleaned, "/"), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return nil, os.ErrNotExist
		}
		node, err := file.FileApp.GetFileInfoByName(fs.channelID(), segment, parentID)
		if err != nil {
			return nil, err
		}
		if node == nil {
			return nil, os.ErrNotExist
		}
		current = node
		id := node.ID
		parentID = &id
	}

	// 兜底校验：解析结果必须仍位于挂载范围内，避免数据异常时越界访问
	if !file.FileApp.IsWithinDirectory(current, fs.channelID(), fs.ancestorID()) {
		return nil, os.ErrNotExist
	}
	return current, nil
}

// Stat 返回路径对应的文件信息
func (fs *FileSystem) Stat(_ context.Context, name string) (os.FileInfo, error) {
	node, err := fs.resolve(name)
	if err != nil {
		return nil, &os.PathError{Op: "stat", Path: name, Err: err}
	}
	return newFileInfo(node), nil
}

// OpenFile 打开文件或目录（只读）：目录返回可枚举子项的句柄，文件返回按分片读取内容的句柄
func (fs *FileSystem) OpenFile(ctx context.Context, name string, _ int, _ os.FileMode) (xwebdav.File, error) {
	node, err := fs.resolve(name)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: name, Err: err}
	}
	if node.IsDir {
		return newDirFile(ctx, node), nil
	}
	return &readFile{ctx: ctx, record: node}, nil
}

// Mkdir 只读挂载不支持创建目录
func (fs *FileSystem) Mkdir(_ context.Context, name string, _ os.FileMode) error {
	return &os.PathError{Op: "mkdir", Path: name, Err: os.ErrPermission}
}

// RemoveAll 只读挂载不支持删除
func (fs *FileSystem) RemoveAll(_ context.Context, name string) error {
	return &os.PathError{Op: "remove", Path: name, Err: os.ErrPermission}
}

// Rename 只读挂载不支持重命名/移动
func (fs *FileSystem) Rename(_ context.Context, oldName, _ string) error {
	return &os.PathError{Op: "rename", Path: oldName, Err: os.ErrPermission}
}

// fileInfo 把数据库中的文件记录适配为 os.FileInfo（只读权限位，大小为上传时记录的文件大小）
type fileInfo struct {
	record *model.File
}

func newFileInfo(record *model.File) fileInfo {
	return fileInfo{record: record}
}

func (fi fileInfo) Name() string {
	return fi.record.Name
}

func (fi fileInfo) Size() int64 {
	if fi.record.IsDir {
		return 0
	}
	return fi.record.Size
}

func (fi fileInfo) Mode() os.FileMode {
	if fi.record.IsDir {
		return os.ModeDir | 0o555
	}
	return 0o444
}

func (fi fileInfo) ModTime() time.Time {
	if !fi.record.UpdatedAt.IsZero() {
		return fi.record.UpdatedAt
	}
	return fi.record.CreatedAt
}

func (fi fileInfo) IsDir() bool {
	return fi.record.IsDir
}

func (fi fileInfo) Sys() any {
	return nil
}

// ContentType 实现 x/net/webdav.ContentTyper：直接返回记录的 MIME 类型（按扩展名兜底），
// 避免 WebDAV 处理器为了推断类型而打开文件并触发 Telegram 内容拉取
func (fi fileInfo) ContentType(_ context.Context) (string, error) {
	return utils.ResolveContentType(fi.record.MimeType, fi.record.Name), nil
}

// readFile 只读文件句柄：按分片顺序从 Telegram 读取内容，支持 Seek（Range 请求与 http.ServeContent 需要）
type readFile struct {
	ctx    context.Context
	record *model.File

	chunks       []*model.FileChunk
	chunksLoaded bool
	total        int64
	offset       int64

	// 当前打开的分片流，覆盖文件偏移 [streamStart, streamEnd)
	stream      io.ReadCloser
	streamStart int64
	streamEnd   int64
}

func (f *readFile) loadChunks() error {
	if f.chunksLoaded {
		return nil
	}
	chunks, err := file.FileChunkApp.GetFileChunksByFileIDs([]uuid.UUID{f.record.ID})
	if err != nil {
		return err
	}
	var total int64
	for _, chunk := range chunks {
		total += int64(chunk.ChunkSize)
	}
	f.chunks = chunks
	f.total = total
	f.chunksLoaded = true
	return nil
}

func (f *readFile) closeStream() {
	if f.stream != nil {
		_ = f.stream.Close()
		f.stream = nil
	}
}

// openStream 打开 f.offset 所在分片的读取流，覆盖该分片从当前位置到分片末尾的字节
func (f *readFile) openStream() error {
	var chunkStart int64
	for _, chunk := range f.chunks {
		size := int64(chunk.ChunkSize)
		if f.offset < chunkStart+size {
			within := f.offset - chunkStart
			reader, err := telegram.UserTelegramBotApp.DownloadTelegramFileStream(
				f.ctx, config.TeleBot, chunk.TelegramFileID, within, size-within)
			if err != nil {
				return err
			}
			f.stream = reader
			f.streamStart = chunkStart
			f.streamEnd = chunkStart + size
			return nil
		}
		chunkStart += size
	}
	return io.EOF
}

func (f *readFile) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if err := f.loadChunks(); err != nil {
		return 0, err
	}
	// 空文件或没有分片记录的文件直接视为读取结束
	for attempts := 0; attempts < 4; attempts++ {
		if f.offset >= f.total {
			return 0, io.EOF
		}
		if f.stream == nil {
			if err := f.openStream(); err != nil {
				if errors.Is(err, io.EOF) {
					return 0, io.EOF
				}
				return 0, err
			}
		}
		n, err := f.stream.Read(p)
		f.offset += int64(n)
		if n > 0 {
			if errors.Is(err, io.EOF) {
				// 当前分片读尽：关闭流，后续读取会打开下一个分片
				f.closeStream()
				if f.offset >= f.total {
					return n, io.EOF
				}
				return n, nil
			}
			return n, err
		}
		if errors.Is(err, io.EOF) {
			// 分片流提前结束：关闭后把位置推进到该分片末尾再继续读下一个分片
			f.closeStream()
			if f.offset < f.streamEnd {
				f.offset = f.streamEnd
			}
			continue
		}
		if err != nil {
			return 0, err
		}
	}
	return 0, io.ErrNoProgress
}

func (f *readFile) Seek(offset int64, whence int) (int64, error) {
	if err := f.loadChunks(); err != nil {
		return 0, err
	}
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = f.offset + offset
	case io.SeekEnd:
		target = f.total + offset
	default:
		return 0, errors.New("invalid whence")
	}
	if target < 0 {
		return 0, errors.New("negative position")
	}
	f.closeStream()
	f.offset = target
	return target, nil
}

func (f *readFile) Close() error {
	f.closeStream()
	return nil
}

func (f *readFile) Write(_ []byte) (int, error) {
	return 0, &os.PathError{Op: "write", Path: f.record.Name, Err: os.ErrPermission}
}

func (f *readFile) Stat() (os.FileInfo, error) {
	return newFileInfo(f.record), nil
}

func (f *readFile) Readdir(_ int) ([]os.FileInfo, error) {
	return nil, &os.PathError{Op: "readdir", Path: f.record.Name, Err: errors.New("not a directory")}
}

type dirFile struct {
	record *model.File
	infos  []os.FileInfo
	loaded bool
	offset int
}

func newDirFile(_ context.Context, record *model.File) *dirFile {
	return &dirFile{record: record}
}

// parentID 在数据库中执行列表查询时使用的父目录ID：频道根目录（合成节点）对应 parent_id IS NULL
func (d *dirFile) parentID() *uuid.UUID {
	if d.record.ID == uuid.Nil {
		return nil
	}
	id := d.record.ID
	return &id
}

func (d *dirFile) Close() error {
	return nil
}

func (d *dirFile) Read(_ []byte) (int, error) {
	return 0, &os.PathError{Op: "read", Path: d.record.Name, Err: errors.New("is a directory")}
}

func (d *dirFile) Seek(_ int64, _ int) (int64, error) {
	return 0, &os.PathError{Op: "seek", Path: d.record.Name, Err: errors.New("is a directory")}
}

func (d *dirFile) Write(_ []byte) (int, error) {
	return 0, &os.PathError{Op: "write", Path: d.record.Name, Err: os.ErrPermission}
}

func (d *dirFile) Stat() (os.FileInfo, error) {
	return newFileInfo(d.record), nil
}

func (d *dirFile) Readdir(count int) ([]os.FileInfo, error) {
	if !d.loaded {
		children, err := file.FileApp.GetFileList(d.record.ChannelID, d.parentID())
		if err != nil {
			return nil, err
		}
		infos := make([]os.FileInfo, 0, len(children))
		for _, child := range children {
			infos = append(infos, newFileInfo(child))
		}
		d.infos = infos
		d.loaded = true
	}
	if count <= 0 {
		rest := d.infos[d.offset:]
		d.offset = len(d.infos)
		return rest, nil
	}
	if d.offset >= len(d.infos) {
		return nil, io.EOF
	}
	end := min(d.offset+count, len(d.infos))
	rest := d.infos[d.offset:end]
	d.offset = end
	return rest, nil
}
