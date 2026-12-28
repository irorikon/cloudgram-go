package response

// GuestAccessSetting 访客访问配置（管理端展示，附带解析后的频道与目录信息）
type GuestAccessSetting struct {
	Enabled         bool   `json:"enabled"`
	ChannelID       int64  `json:"channel_id"`
	ChannelName     string `json:"channel_name"`
	Directory       string `json:"directory"`
	DirectoryID     string `json:"directory_id"`
	DirectoryExists bool   `json:"directory_exists"`
}

// SystemSettings 系统设置（管理端）
type SystemSettings struct {
	Guest GuestAccessSetting `json:"guest"`
}

// GuestStatus 访客访问状态（公开接口，供未登录页面判断访客访问是否可用）
type GuestStatus struct {
	Enabled     bool   `json:"enabled"`
	ChannelID   int64  `json:"channel_id,omitempty"`
	ChannelName string `json:"channel_name,omitempty"`
	Directory   string `json:"directory,omitempty"`
	DirectoryID string `json:"directory_id,omitempty"`
}
