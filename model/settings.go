package model

// SettingKeyJWTSecret 自动生成的 JWT 签名密钥在 settings 表中的键名（未配置或配置为弱密钥时使用）。
// settings 表只保存需要跨环境共享的必要数据（如 JWT 密钥）：访客访问、WebDAV 挂载范围等
// 与环境相关的设置保存在各自的本地配置文件（guest / webdav 段），不写入数据库
const SettingKeyJWTSecret = "jwt_secret"

// Setting 系统设置键值表：Value 为 JSON 文本，便于后续扩展新的配置项
type Setting struct {
	BaseModel
	Key   string `json:"key" gorm:"primaryKey;size:64;comment:设置项"`
	Value string `json:"value" gorm:"type:text;comment:设置值(JSON)"`
}

func (Setting) TableName() string {
	return "settings"
}

// GuestAccessSettings 访客访问配置：未登录访客只能浏览固定频道下的固定目录。
// 该配置保存在本地配置文件 guest 段（与环境相关，不写入数据库）
type GuestAccessSettings struct {
	Enabled   bool   `json:"enabled"`
	ChannelID int64  `json:"channel_id"`
	Directory string `json:"directory"`
}

// GuestScope 已解析生效的访客访问范围。
// Directory 为 nil 表示访客可浏览整个频道根目录。
type GuestScope struct {
	Settings  GuestAccessSettings
	Channel   *Channel
	Directory *File
}

// WebDAVScopeSettings WebDAV 挂载范围配置：WebDAV 客户端只能访问固定频道下的固定目录（只读）。
// 该配置保存在本地配置文件 webdav 段（与环境相关，不写入数据库）
type WebDAVScopeSettings struct {
	ChannelID int64  `json:"channel_id"`
	Directory string `json:"directory"`
}

// WebDAVScope 已解析生效的 WebDAV 访问范围。
// Directory 为 nil 表示挂载整个频道根目录。
type WebDAVScope struct {
	Settings  WebDAVScopeSettings
	Channel   *Channel
	Directory *File
}
