package file

import (
	"testing"

	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
)

// TestListFilesSortOrderCache 验证列目录的排序表达式只在首次探测一次并缓存：
// 非 PostgreSQL 数据库直接使用 name ASC，不会每次查询都先执行一次失败的 convert_to。
func TestListFilesSortOrderCache(t *testing.T) {
	setupChannelScopeTestDB(t)
	cacheNameOrder(currentDialector(), "")

	// 非 PostgreSQL 数据库不应尝试 convert_to
	candidates := nameOrderCandidates()
	if len(candidates) != 1 || candidates[0] != "name ASC" {
		t.Fatalf("expected sqlite to use plain name order, got %v", candidates)
	}

	const channelID = int64(-1003)
	if err := config.DB.Create(&model.Channel{ChannelID: channelID, Name: "channel"}).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}

	service := new(FileService)
	if _, err := service.AddFileInfo(channelID, "资料", "", nil, true, 0); err != nil {
		t.Fatalf("add dir: %v", err)
	}
	if _, err := service.AddFileInfo(channelID, "a.txt", "text/plain", nil, false, 1); err != nil {
		t.Fatalf("add file: %v", err)
	}

	list, err := service.GetFileList(channelID, nil)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}
	if len(list) != 2 || !list[0].IsDir || list[0].Name != "资料" {
		t.Fatalf("expected directory first, got %+v", list)
	}
	if cached := cachedNameOrder(currentDialector()); cached != "name ASC" {
		t.Fatalf("expected cached order to be name ASC, got %q", cached)
	}

	// 缓存了失效的排序表达式（如切换数据库遗留）时应能自动回退并重新缓存
	cacheNameOrder(currentDialector(), "convert_to(name, 'GBK') ASC")
	list, err = service.GetFileList(channelID, nil)
	if err != nil {
		t.Fatalf("list files with stale cache: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 items after stale cache fallback, got %d", len(list))
	}
	if cached := cachedNameOrder(currentDialector()); cached != "name ASC" {
		t.Fatalf("expected stale cache to be replaced by name ASC, got %q", cached)
	}
}
