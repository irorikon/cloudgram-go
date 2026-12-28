package model

// SettingKeyGuestAccess 访客访问配置在 settings 表中的键名
const SettingKeyGuestAccess = "guest_access"

// SettingKeyJWTSecret 自动生成的 JWT 签名密钥在 settings 表中的键名（未配置或配置为弱密钥时使用）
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

// GuestAccessSettings 访客访问配置：未登录访客只能浏览固定频道下的固定目录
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
