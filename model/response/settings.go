package response

// GuestAccessSetting 访客访问配置（管理端展示，来自本机配置文件 guest 段，不存数据库；附带解析后的频道与目录信息）
type GuestAccessSetting struct {
	Enabled         bool   `json:"enabled"`
	ChannelID       int64  `json:"channel_id"`
	ChannelName     string `json:"channel_name"`
	Directory       string `json:"directory"`
	DirectoryID     string `json:"directory_id"`
	DirectoryExists bool   `json:"directory_exists"`
}

// WebDAVSetting WebDAV 配置（管理端展示）：
// 启用状态、地址前缀、账户与挂载的频道/目录全部来自本机配置文件 webdav 段（不存数据库），
// 挂载的频道与目录附带解析后的频道与目录信息
type WebDAVSetting struct {
	Enabled  bool   `json:"enabled"`
	Prefix   string `json:"prefix"` // 访问路径前缀（配置文件 webdav.prefix，已归一化为以 / 开头、无结尾斜杠）
	Username string `json:"username"`
	// Password 仅配置了 WebDAV 专用账户时返回；沿用系统账户时为空字符串（密码为系统登录密码）
	Password string `json:"password"`
	// SystemAccount 为 true 表示未配置 WebDAV 专用账户，沿用系统账户登录
	SystemAccount bool `json:"system_account"`
	// ChannelID 挂载的频道，0 表示尚未选择频道
	ChannelID       int64  `json:"channel_id"`
	ChannelName     string `json:"channel_name"`
	Directory       string `json:"directory"` // 挂载的目录路径，空字符串表示频道根目录
	DirectoryID     string `json:"directory_id"`
	DirectoryExists bool   `json:"directory_exists"`
}

// SystemSettings 系统设置（管理端）
type SystemSettings struct {
	Guest  GuestAccessSetting `json:"guest"`
	WebDAV WebDAVSetting      `json:"webdav"`
}

// GuestStatus 访客访问状态（公开接口，供未登录页面判断访客访问是否可用）
type GuestStatus struct {
	Enabled     bool   `json:"enabled"`
	ChannelID   int64  `json:"channel_id,omitempty"`
	ChannelName string `json:"channel_name,omitempty"`
	Directory   string `json:"directory,omitempty"`
	DirectoryID string `json:"directory_id,omitempty"`
}
