package cache

import (
	"strconv"

	"github.com/google/uuid"
)

// 缓存键统一在此构造，保证写入与失效使用同一份键名规则。
// 键中包含业务主键（文件ID、频道ID等），数据变更时由对应服务删除；所有键都带 TTL，兜底覆盖漏删或外部直接改库的情况。

// FileInfoKey 文件详情缓存键（按文件ID缓存 GetFileInfo 的结果）
func FileInfoKey(fileID uuid.UUID) string {
	return Key("file", "info", fileID.String())
}

// FileListKey 目录列表缓存键。
// channelID 必须指定；parentID 为 nil 表示频道根目录；onlyDirs 区分“全部”与“仅文件夹”两种视图
func FileListKey(channelID int64, parentID *uuid.UUID, onlyDirs bool) string {
	parent := "root"
	if parentID != nil {
		parent = parentID.String()
	}
	kind := "all"
	if onlyDirs {
		kind = "dirs"
	}
	return Key("file", "list", strconv.FormatInt(channelID, 10), parent, kind)
}

// FileChunksKey 文件分片列表缓存键（按文件ID缓存 GetFileChunksByFileIDs 的结果）
func FileChunksKey(fileID uuid.UUID) string {
	return Key("file", "chunks", fileID.String())
}

// ChannelKey 频道详情缓存键（按频道ID缓存 GetChannelByID 的结果）
func ChannelKey(channelID int64) string {
	return Key("channel", "info", strconv.FormatInt(channelID, 10))
}

// ChannelListKey 频道列表缓存键。
// one 为 true 时表示只取单个可用频道（按 limited 区分从未限制/已限制频道中取第一个），否则表示全部频道
func ChannelListKey(one, limited bool) string {
	if !one {
		return Key("channel", "list", "all")
	}
	flag := "free"
	if limited {
		flag = "limited"
	}
	return Key("channel", "list", "one", flag)
}

// GuestScopeKey 访客访问范围缓存键（本地访客配置的频道与目录 + 解析结果）。
// 访客配置保存在本地配置文件，多个运行环境共用同一 Redis 时按各自的频道与目录区分，互不干扰
func GuestScopeKey(channelID int64, directory string) string {
	return Key("guest", "scope", strconv.FormatInt(channelID, 10), directory)
}

// WebDAVScopeKey WebDAV 访问范围缓存键（本地 WebDAV 挂载范围 + 解析结果）。
// 挂载范围保存在本地配置文件，多个运行环境共用同一 Redis 时按各自的频道与目录区分，互不干扰
func WebDAVScopeKey(channelID int64, directory string) string {
	return Key("webdav", "scope", strconv.FormatInt(channelID, 10), directory)
}

// AccountKey 账户缓存键（系统只有一个账户）
func AccountKey() string {
	return Key("account", "single")
}
