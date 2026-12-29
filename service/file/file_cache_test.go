package file

import (
	"slices"
	"testing"
	"time"

	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/cache/cachetest"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
)

func TestFileReadCachingAndInvalidation(t *testing.T) {
	setupChannelScopeTestDB(t)
	fake := cachetest.Enable(t)

	const channelID = int64(-1004)
	if err := config.DB.Create(&model.Channel{ChannelID: channelID, Name: "channel"}).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}

	svc := new(FileService)
	dir, err := svc.AddFileInfo(channelID, "资料", "", nil, true, 0)
	if err != nil {
		t.Fatalf("add dir: %v", err)
	}
	file, err := svc.AddFileInfo(channelID, "a.txt", "text/plain", &dir.ID, false, 10)
	if err != nil {
		t.Fatalf("add file: %v", err)
	}

	listKey := cache.FileListKey(channelID, &dir.ID, false)
	infoKey := cache.FileInfoKey(file.ID)

	// 首次列目录回源数据库，并把结果写入缓存
	list, err := svc.GetFileList(channelID, &dir.ID)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}
	if len(list) != 1 || list[0].Name != "a.txt" {
		t.Fatalf("expected [a.txt], got %+v", list)
	}
	if !slices.Contains(fake.Keys(), listKey) {
		t.Fatalf("expected list cache key %q to be written, got %v", listKey, fake.Keys())
	}

	// 绕过服务层直接改库：列表仍应命中缓存返回旧名称，证明读取没有查库
	if err := config.DB.Model(&model.File{}).Where("id = ?", file.ID).Update("name", "db-only.txt").Error; err != nil {
		t.Fatalf("update file directly: %v", err)
	}
	cached, err := svc.GetFileList(channelID, &dir.ID)
	if err != nil {
		t.Fatalf("list files from cache: %v", err)
	}
	if len(cached) != 1 || cached[0].Name != "a.txt" {
		t.Fatalf("expected cached name a.txt, got %+v", cached)
	}

	// 通过服务重命名会失效详情与目录列表缓存，再读取时拿到最新数据
	if _, err := svc.renameFile(file.ID, "b.txt"); err != nil {
		t.Fatalf("rename file: %v", err)
	}
	list, err = svc.GetFileList(channelID, &dir.ID)
	if err != nil {
		t.Fatalf("list files after rename: %v", err)
	}
	if len(list) != 1 || list[0].Name != "b.txt" {
		t.Fatalf("expected renamed file in list, got %+v", list)
	}
	info, err := svc.GetFileInfo(file.ID)
	if err != nil || info.Name != "b.txt" {
		t.Fatalf("expected detail cache refreshed to b.txt, got %+v (%v)", info, err)
	}
	if !slices.Contains(fake.Keys(), infoKey) {
		t.Fatalf("expected detail cache key %q to be rewritten, got %v", infoKey, fake.Keys())
	}

	// 新增文件后父目录列表缓存失效
	if _, err := svc.AddFileInfo(channelID, "c.txt", "text/plain", &dir.ID, false, 5); err != nil {
		t.Fatalf("add second file: %v", err)
	}
	list, err = svc.GetFileList(channelID, &dir.ID)
	if err != nil {
		t.Fatalf("list files after add: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 files after add, got %+v", list)
	}

	// 删除文件后详情缓存与列表缓存都应失效
	if err := svc.DeleteFile(file.ID, false); err != nil {
		t.Fatalf("delete file: %v", err)
	}
	if slices.Contains(fake.Keys(), infoKey) {
		t.Fatalf("expected detail cache key %q to be removed after delete, got %v", infoKey, fake.Keys())
	}
	list, err = svc.GetFileList(channelID, &dir.ID)
	if err != nil {
		t.Fatalf("list files after delete: %v", err)
	}
	if len(list) != 1 || list[0].Name != "c.txt" {
		t.Fatalf("expected only c.txt after delete, got %+v", list)
	}
}

func TestFileQueriesFallbackWhenCacheUnavailable(t *testing.T) {
	setupChannelScopeTestDB(t)

	prevConfig, prevClient := config.C, config.Redis
	t.Cleanup(func() {
		config.C = prevConfig
		config.Redis = prevClient
	})

	const channelID = int64(-1005)
	if err := config.DB.Create(&model.Channel{ChannelID: channelID, Name: "channel"}).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}
	svc := new(FileService)
	file, err := svc.AddFileInfo(channelID, "a.txt", "text/plain", nil, false, 1)
	if err != nil {
		t.Fatalf("add file: %v", err)
	}

	cases := []struct {
		name  string
		setup func(t *testing.T)
	}{
		{"未启用缓存", func(t *testing.T) {
			config.C = config.DefaultConfig()
			config.Redis = nil
		}},
		{"Redis 不可用", func(t *testing.T) {
			fake, addr, err := cachetest.Start()
			if err != nil {
				t.Fatalf("start fake redis: %v", err)
			}
			fake.Close()
			cfg := config.DefaultConfig()
			cfg.Redis.Enabled = true
			cfg.Redis.KeyPrefix = "down:"
			config.C = cfg
			config.Redis = cachetest.Client(addr)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)
			start := time.Now()
			list, err := svc.GetFileList(channelID, nil)
			if err != nil || len(list) != 1 {
				t.Fatalf("expected list from database, got %+v (%v)", list, err)
			}
			info, err := svc.GetFileInfo(file.ID)
			if err != nil || info.Name != "a.txt" {
				t.Fatalf("expected file detail from database, got %+v (%v)", info, err)
			}
			if elapsed := time.Since(start); elapsed > 3*time.Second {
				t.Fatalf("queries should not be blocked by cache, took %s", elapsed)
			}
		})
	}
}
