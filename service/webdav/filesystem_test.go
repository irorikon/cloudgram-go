package webdav

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service/channel"
	"github.com/irorikon/cloudgram-go/service/file"
	"gorm.io/gorm"
)

const testChannelID = int64(-1001)

// setupWebDAVTestScope 准备测试数据库与挂载范围：
// 频道根目录包含 公共资料/、私密/ 与 根目录文件.bin；公共资料下包含 项目文档/ 与 说明.txt。
// 挂载范围为 公共资料 目录，返回对应的访问范围
func setupWebDAVTestScope(t *testing.T) *model.WebDAVScope {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "webdav.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Channel{}, &model.File{}, &model.FileChunk{}, &model.Setting{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	prevDB := config.DB
	prevC := config.C
	config.DB = db
	config.C = config.DefaultConfig()
	t.Cleanup(func() {
		config.DB = prevDB
		config.C = prevC
	})

	if _, err := channel.ChannelApp.CreateTGChannel(testChannelID, "测试频道"); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	sharedDir, err := file.FileApp.AddFileInfo(testChannelID, "公共资料", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add shared dir: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(testChannelID, "私密", "", nil, true, 0); err != nil {
		t.Fatalf("add private dir: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(testChannelID, "根目录文件.bin", "application/octet-stream", nil, false, 5); err != nil {
		t.Fatalf("add root file: %v", err)
	}
	projectDir, err := file.FileApp.AddFileInfo(testChannelID, "项目文档", "", &sharedDir.ID, true, 0)
	if err != nil {
		t.Fatalf("add project dir: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(testChannelID, "说明.txt", "text/plain", &sharedDir.ID, false, 12); err != nil {
		t.Fatalf("add note file: %v", err)
	}
	if _, err := file.FileApp.AddFileInfo(testChannelID, "设计.md", "text/markdown", &projectDir.ID, false, 34); err != nil {
		t.Fatalf("add design file: %v", err)
	}

	ch, err := channel.ChannelApp.GetChannelByID(testChannelID)
	if err != nil || ch == nil {
		t.Fatalf("load channel: %+v (%v)", ch, err)
	}
	directory, err := file.FileApp.GetFileInfo(sharedDir.ID)
	if err != nil || directory == nil {
		t.Fatalf("load shared dir: %+v (%v)", directory, err)
	}
	return &model.WebDAVScope{
		Settings:  model.WebDAVScopeSettings{ChannelID: testChannelID, Directory: "/公共资料"},
		Channel:   ch,
		Directory: directory,
	}
}

func TestFileSystemStatWithinScope(t *testing.T) {
	fs := NewFileSystem(setupWebDAVTestScope(t))
	ctx := context.Background()

	root, err := fs.Stat(ctx, "/")
	if err != nil || !root.IsDir() || root.Name() != "公共资料" {
		t.Fatalf("unexpected root stat: %+v (%v)", root, err)
	}
	if root.Mode()&os.ModeDir == 0 || root.Mode().Perm()&0o222 != 0 {
		t.Fatalf("expected read-only directory mode, got %v", root.Mode())
	}

	dir, err := fs.Stat(ctx, "/项目文档")
	if err != nil || !dir.IsDir() || dir.Name() != "项目文档" {
		t.Fatalf("unexpected dir stat: %+v (%v)", dir, err)
	}

	note, err := fs.Stat(ctx, "/说明.txt")
	if err != nil || note.IsDir() || note.Size() != 12 || note.Name() != "说明.txt" {
		t.Fatalf("unexpected file stat: %+v (%v)", note, err)
	}
	if note.Mode().Perm()&0o222 != 0 {
		t.Fatalf("expected read-only file mode, got %v", note.Mode())
	}

	nested, err := fs.Stat(ctx, "/项目文档/设计.md")
	if err != nil || nested.IsDir() || nested.Size() != 34 {
		t.Fatalf("unexpected nested stat: %+v (%v)", nested, err)
	}

	// 挂载范围之外的目录与文件都不可见
	for _, outside := range []string{"/私密", "/根目录文件.bin", "/不存在", "/../私密"} {
		if _, err := fs.Stat(ctx, outside); !os.IsNotExist(err) {
			t.Fatalf("expected not exist for %q, got %v", outside, err)
		}
	}
}

func TestFileSystemMountChannelRoot(t *testing.T) {
	scope := setupWebDAVTestScope(t)
	scope.Directory = nil
	scope.Settings.Directory = ""
	fs := NewFileSystem(scope)
	ctx := context.Background()

	root, err := fs.Stat(ctx, "/")
	if err != nil || !root.IsDir() || root.Name() != "测试频道" {
		t.Fatalf("unexpected channel root stat: %+v (%v)", root, err)
	}
	// 挂载整个频道时根目录下的所有内容都可见
	if _, err := fs.Stat(ctx, "/私密"); err != nil {
		t.Fatalf("expected private dir visible, got %v", err)
	}

	handle, err := fs.OpenFile(ctx, "/", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open channel root: %v", err)
	}
	defer handle.Close()
	infos, err := handle.Readdir(-1)
	if err != nil {
		t.Fatalf("readdir channel root: %v", err)
	}
	if len(infos) != 3 {
		t.Fatalf("expected 3 root entries, got %d: %+v", len(infos), infos)
	}
	if !infos[0].IsDir() || !infos[1].IsDir() {
		t.Fatalf("expected directories listed before files, got %+v", infos)
	}
}

func TestFileSystemReaddirPagination(t *testing.T) {
	fs := NewFileSystem(setupWebDAVTestScope(t))
	ctx := context.Background()

	handle, err := fs.OpenFile(ctx, "/", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open root: %v", err)
	}
	defer handle.Close()

	// 挂载目录下只有 项目文档/ 与 说明.txt 两个子项（文件夹优先）
	first, err := handle.Readdir(1)
	if err != nil || len(first) != 1 || first[0].Name() != "项目文档" || !first[0].IsDir() {
		t.Fatalf("unexpected first page: %+v (%v)", first, err)
	}
	second, err := handle.Readdir(1)
	if err != nil || len(second) != 1 || second[0].Name() != "说明.txt" || second[0].IsDir() {
		t.Fatalf("unexpected second page: %+v (%v)", second, err)
	}
	if _, err := handle.Readdir(1); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after last page, got %v", err)
	}
}

func TestFileSystemReadOnly(t *testing.T) {
	fs := NewFileSystem(setupWebDAVTestScope(t))
	ctx := context.Background()

	if err := fs.Mkdir(ctx, "/新目录", 0o755); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission error for Mkdir, got %v", err)
	}
	if err := fs.RemoveAll(ctx, "/说明.txt"); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission error for RemoveAll, got %v", err)
	}
	if err := fs.Rename(ctx, "/说明.txt", "/新名字.txt"); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission error for Rename, got %v", err)
	}

	// 只读句柄拒绝写入
	dirHandle, err := fs.OpenFile(ctx, "/项目文档", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open dir: %v", err)
	}
	defer dirHandle.Close()
	if _, err := dirHandle.Write([]byte("x")); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission error writing directory, got %v", err)
	}
	if _, err := dirHandle.Read(make([]byte, 4)); err == nil {
		t.Fatal("expected error reading directory")
	}

	fileHandle, err := fs.OpenFile(ctx, "/说明.txt", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open file: %v", err)
	}
	defer fileHandle.Close()
	if _, err := fileHandle.Write([]byte("x")); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission error writing file, got %v", err)
	}
	if _, err := fileHandle.Readdir(-1); err == nil {
		t.Fatal("expected error readdir on file")
	}
	if _, err := fs.OpenFile(ctx, "/不存在", os.O_RDONLY, 0); !os.IsNotExist(err) {
		t.Fatalf("expected not exist opening missing file, got %v", err)
	}
}

func TestFileSystemReadFileWithoutChunks(t *testing.T) {
	fs := NewFileSystem(setupWebDAVTestScope(t))
	ctx := context.Background()

	// 没有分片记录的文件（例如空文件或数据异常）：读取直接返回 EOF，不触发 Telegram 请求
	handle, err := fs.OpenFile(ctx, "/说明.txt", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open file: %v", err)
	}
	defer handle.Close()

	end, err := handle.Seek(0, io.SeekEnd)
	if err != nil || end != 0 {
		t.Fatalf("expected zero size without chunks, got %d (%v)", end, err)
	}
	buf := make([]byte, 4)
	if n, err := handle.Read(buf); !errors.Is(err, io.EOF) || n != 0 {
		t.Fatalf("expected EOF without chunks, got n=%d err=%v", n, err)
	}
	if _, err := handle.Seek(1, io.SeekStart); err != nil {
		t.Fatalf("seek start: %v", err)
	}
	if _, err := handle.Seek(0, io.SeekCurrent); err != nil {
		t.Fatalf("seek current: %v", err)
	}
	if _, err := handle.Seek(-1, io.SeekStart); err == nil {
		t.Fatal("expected error seeking to negative position")
	}
	if _, err := handle.Seek(0, 99); err == nil {
		t.Fatal("expected error for invalid whence")
	}
}
