package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/goccy/go-yaml"
	"github.com/mymmrac/telego"
	"github.com/redis/go-redis/v9"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

const (
	// DefaultConfigFile 未通过 -f 指定配置文件时使用的默认配置文件路径
	DefaultConfigFile = "config.yaml"
	// DefaultAuthUser 初始账户默认用户名（仅在账户表为空、需要创建账户时生效）
	DefaultAuthUser = "admin"
)

// Config 应用配置，对应 YAML 配置文件结构。
// 配置来源优先级：显式命令行参数 > YAML 配置文件 > 内置默认值（DefaultConfig）。
type Config struct {
	Server   ServerConfig   `yaml:"server" json:"server"`
	Auth     AuthConfig     `yaml:"auth" json:"auth"`
	Telegram TelegramConfig `yaml:"telegram" json:"telegram"`
	Database DatabaseConfig `yaml:"database" json:"database"`
	Redis    RedisConfig    `yaml:"redis" json:"redis"`
	Log      LogConfig      `yaml:"log" json:"log"`
	JWT      JWTConfig      `yaml:"jwt" json:"jwt"`
}

// ServerConfig WEB 服务相关配置
type ServerConfig struct {
	Listen string `yaml:"listen" json:"listen"` // 监听地址，例如 :5244
	Debug  bool   `yaml:"debug" json:"debug"`   // 调试模式
	// TrustedProxies 可信反向代理的 IP/CIDR 列表：只有来自这些地址的请求才采用
	// X-Forwarded-For / X-Real-IP 作为客户端 IP（用于限流与日志）；留空表示不信任任何代理头
	TrustedProxies []string `yaml:"trusted_proxies" json:"trusted_proxies"`
}

// AuthConfig 初始账户相关配置：
//   - 账户表为空（首次启动）时用于创建初始账户；
//   - 账户已存在时，显式配置的密码会在每次启动时与数据库比对，不一致则以配置为准同步过去（可用于重置密码）；
//     未配置密码（留空）时完全以数据库中的账户为准。
type AuthConfig struct {
	User     string `yaml:"user" json:"user"`         // 初始账户用户名（仅创建账户时生效）
	Password string `yaml:"password" json:"password"` // 初始账户密码；留空时首次启动随机生成并打印一次，显式配置时每次启动都会同步到数据库
}

// TelegramConfig Telegram Bot 相关配置
type TelegramConfig struct {
	BotToken string `yaml:"bot_token" json:"bot_token"` // Telegram Bot Token，留空时 Telegram 相关功能不可用
}

// DatabaseConfig 数据库相关配置
type DatabaseConfig struct {
	Type string `yaml:"type" json:"type"` // 数据库类型：sqlite、mysql、postgres
	DSN  string `yaml:"dsn" json:"dsn"`   // 数据库连接串
}

// RedisConfig Redis 缓存相关配置。默认不启用；启用后缓存频道、文件目录、文件分片、访客范围、账户等高频查询结果，
// 减少前端等待时间。缓存只做加速：Redis 连接或读写异常时自动回退为直接查询数据库，接口不受影响
type RedisConfig struct {
	Enabled   bool   `yaml:"enabled" json:"enabled"`       // 是否启用 Redis 缓存
	Addr      string `yaml:"addr" json:"addr"`             // Redis 地址，例如 127.0.0.1:6379
	Username  string `yaml:"username" json:"username"`     // Redis ACL 用户名，留空表示使用默认用户
	Password  string `yaml:"password" json:"password"`     // Redis 密码，留空表示无密码
	DB        int    `yaml:"db" json:"db"`                 // Redis 数据库编号
	KeyPrefix string `yaml:"key_prefix" json:"key_prefix"` // 缓存键前缀，避免与其他应用共用 Redis 时键名冲突
	TTL       string `yaml:"ttl" json:"ttl"`               // 缓存有效期，例如 5m、1h
}

// LogConfig 日志相关配置
type LogConfig struct {
	Path string `yaml:"path" json:"path"` // 日志目录，留空时仅输出到控制台
}

// JWTConfig JWT 相关配置
type JWTConfig struct {
	// Secret JWT 签名密钥：留空时启动阶段自动生成随机密钥并保存到数据库（推荐）；
	// 手动设置时请使用不少于 32 位的随机字符串，弱密钥会被自动生成的密钥替换
	Secret      string `yaml:"secret" json:"secret"`             // JWT 签名密钥
	ExpiresTime string `yaml:"expires_time" json:"expires_time"` // JWT 过期时间，例如 24h、30m、7d
	BufferTime  string `yaml:"buffer_time" json:"buffer_time"`   // JWT 缓冲时间，例如 1h
	Issuer      string `yaml:"issuer" json:"issuer"`             // JWT 签发者
}

// MinJWTSecretLength JWT 签名密钥最小长度：HS256 建议使用 256 位（32 字节）随机值
const MinJWTSecretLength = 32

// weakJWTSecrets 历史版本与示例文档中出现过的占位密钥，视为弱密钥
var weakJWTSecrets = map[string]bool{
	"cloudgram-secret-key": true,
	"your_jwt_secret_key":  true,
	"changeme":             true,
	"secret":               true,
	"jwt-secret":           true,
}

// IsWeakJWTSecret 判断 JWT 密钥是否过弱：留空、长度不足或仍是默认占位值。
// 弱密钥不阻止启动，由启动流程改用自动生成的随机密钥（保存在数据库），避免令牌被伪造
func IsWeakJWTSecret(secret string) bool {
	trimmed := strings.TrimSpace(secret)
	if len(trimmed) < MinJWTSecretLength {
		return true
	}
	return weakJWTSecrets[strings.ToLower(trimmed)]
}

var (
	// C 当前生效的配置。由 main 加载配置文件并应用命令行参数覆盖后替换；
	// 初始指向内置默认配置，保证单元测试等场景可直接使用
	C = DefaultConfig()

	Version = "1.2.5"
)

// 全局参数配置
var (
	DB *gorm.DB
	// Redis 可选的查询结果缓存客户端：未启用（redis.enabled=false）或初始化失败时为 nil，
	// 缓存读写会直接跳过，调用方回退为查询数据库
	Redis              *redis.Client
	TeleBot            *telego.Bot
	Routers            gin.RoutesInfo
	BlackCache         local_cache.Cache
	ConcurrencyControl = &singleflight.Group{}
)

// GlobalCorsConfig 跨域来源白名单（配合 middleware.CorsWithConfig 使用）。
// 默认不允许任何跨域来源：前端由本服务同源托管，不需要跨域；
// 如需前后端分离部署，请在此列出允许的来源（含协议与端口，例如 http://localhost:5174）
var GlobalCorsConfig []WhiteListConfig

type WhiteListConfig struct {
	AllowOrigin      string `mapstructure:"allow_origin,omitempty" yaml:"allow_origin,omitempty" json:"allow_origin,omitempty"`
	AllowCredentials bool   `mapstructure:"allow_credentials,omitempty" yaml:"allow_credentials,omitempty" json:"allow_credentials,omitempty"`
	AllowHeaders     string `mapstructure:"allow_headers,omitempty" yaml:"allow_headers,omitempty" json:"allow_headers,omitempty"`
	AllowMethods     string `mapstructure:"allow_methods,omitempty" yaml:"allow_methods,omitempty" json:"allow_methods,omitempty"`
	ExposeHeaders    string `mapstructure:"expose_headers,omitempty" yaml:"expose_headers,omitempty" json:"expose_headers"`
}

// DefaultConfig 返回内置默认配置，同时用于生成默认 YAML 配置文件
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Listen:         ":5244",
			Debug:          false,
			TrustedProxies: []string{},
		},
		Auth: AuthConfig{
			User:     DefaultAuthUser,
			Password: "",
		},
		Telegram: TelegramConfig{
			BotToken: "",
		},
		Database: DatabaseConfig{
			Type: "sqlite",
			DSN:  "file:./cloudgram.db?cache=shared&mode=rwc",
		},
		Redis: RedisConfig{
			Enabled:   false,
			Addr:      "127.0.0.1:6379",
			Username:  "",
			Password:  "",
			DB:        0,
			KeyPrefix: "cloudgram:",
			TTL:       "5m",
		},
		Log: LogConfig{
			Path: "",
		},
		JWT: JWTConfig{
			// 默认留空：启动阶段自动生成随机密钥并保存到数据库，避免内置默认密钥被用来伪造令牌
			Secret:      "",
			ExpiresTime: "24h",
			BufferTime:  "1h",
			Issuer:      "CloudGram-Go",
		},
	}
}

// Validate 校验配置合法性
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Server.Listen) == "" {
		return errors.New("server.listen 不能为空")
	}
	for _, proxy := range c.Server.TrustedProxies {
		if strings.TrimSpace(proxy) == "" {
			return errors.New("server.trusted_proxies 不能包含空值")
		}
		if _, _, err := net.ParseCIDR(proxy); err != nil && net.ParseIP(proxy) == nil {
			return fmt.Errorf("server.trusted_proxies 含非法地址 %q（需为 IP 或 CIDR）", proxy)
		}
	}
	switch strings.ToLower(strings.TrimSpace(c.Database.Type)) {
	case "sqlite", "mysql", "postgres":
	default:
		return fmt.Errorf("database.type 不支持: %q（可选 sqlite、mysql、postgres）", c.Database.Type)
	}
	// redis 仅在启用时校验：默认不启用时保留的默认值不应阻止启动
	if c.Redis.Enabled {
		if strings.TrimSpace(c.Redis.Addr) == "" {
			return errors.New("redis.addr 不能为空（redis.enabled 为 true 时必填）")
		}
		if c.Redis.DB < 0 {
			return errors.New("redis.db 不能为负数")
		}
		ttl, err := time.ParseDuration(strings.TrimSpace(c.Redis.TTL))
		if err != nil || ttl <= 0 {
			return fmt.Errorf("redis.ttl 格式错误: %q（需为大于 0 的时长，例如 5m、1h）", c.Redis.TTL)
		}
	}
	// jwt.secret 允许留空或为弱密钥：启动时会自动生成随机密钥并保存到数据库
	return nil
}

// Parse 解析 YAML 配置内容。
// 文件中未出现的字段保留内置默认值；未知字段视为错误，便于发现拼写错误
func Parse(data []byte) (*Config, error) {
	cfg := DefaultConfig()
	if err := yaml.UnmarshalWithOptions(data, cfg, yaml.Strict()); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Load 从指定 YAML 文件加载配置（文件不存在时返回错误）
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("配置文件 %s 解析失败: %w", path, err)
	}
	return cfg, nil
}

// WriteDefault 使用内置默认配置生成带字段说明注释的 YAML 配置文件
func WriteDefault(path string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := yaml.MarshalWithOptions(DefaultConfig(), yaml.Indent(2), yaml.WithComment(defaultConfigComments()))
	if err != nil {
		return fmt.Errorf("生成默认配置失败: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("写入配置文件 %s 失败: %w", path, err)
	}
	return nil
}

// LoadOrCreate 加载 YAML 配置文件；文件不存在时使用内置默认配置生成配置文件并返回默认配置。
// 仅用于未显式指定配置文件路径（-f）的场景，显式指定的路径请使用 Load
func LoadOrCreate(path string) (cfg *Config, created bool, err error) {
	if _, statErr := os.Stat(path); statErr != nil {
		if !errors.Is(statErr, os.ErrNotExist) {
			return nil, false, statErr
		}
		if err := WriteDefault(path); err != nil {
			return nil, false, err
		}
		return DefaultConfig(), true, nil
	}
	cfg, err = Load(path)
	if err != nil {
		return nil, false, err
	}
	return cfg, false, nil
}

// defaultConfigComments 生成默认配置文件中各字段的说明注释
func defaultConfigComments() yaml.CommentMap {
	// goccy/go-yaml 输出注释时不带 "# " 后的空格，这里统一补上，保证生成的文件符合常见 YAML 风格
	head := func(texts ...string) *yaml.Comment {
		padded := make([]string, len(texts))
		for i, text := range texts {
			padded[i] = " " + text
		}
		return yaml.HeadComment(padded...)
	}
	return yaml.CommentMap{
		"$":               {head("CloudGram-GO 配置文件", "命令行参数优先于本文件；文件中未配置的字段使用内置默认值")},
		"$.server":        {head("WEB 服务配置")},
		"$.server.listen": {head("监听地址，例如 :5244")},
		"$.server.debug":  {head("调试模式，true 时输出 gin 访问日志")},
		"$.server.trusted_proxies": {head(
			"可信反向代理的 IP/CIDR 列表，例如 [\"127.0.0.1\"]；只有来自这些地址的请求才会采用 X-Forwarded-For / X-Real-IP",
			"留空表示不信任任何代理头（客户端 IP 取 TCP 对端地址），避免伪造 X-Forwarded-For 绕过限流",
		)},
		"$.auth":               {head("初始账户配置：首次启动创建账户，显式配置的密码每次启动都会同步到数据库")},
		"$.auth.user":          {head("初始账户用户名（仅创建账户时生效，默认 admin）")},
		"$.auth.password":      {head("初始账户密码；留空时首次启动随机生成并打印一次，显式配置时每次启动都会以配置为准同步到数据库（可用于重置密码）")},
		"$.telegram":           {head("Telegram Bot 配置")},
		"$.telegram.bot_token": {head("Telegram Bot Token，留空时 Telegram 相关功能不可用")},
		"$.database":           {head("数据库配置")},
		"$.database.type":      {head("数据库类型：sqlite、mysql、postgres")},
		"$.database.dsn":       {head("数据库连接串")},
		"$.redis": {head(
			"Redis 缓存配置（默认不启用）：启用后缓存频道、文件目录、文件分片、访客范围、账户等高频查询结果，减少前端等待",
			"缓存只做加速：Redis 不可用或响应超时时自动回退为直接查询数据库，接口不受影响",
			"也可用命令行 -r/--redis-url（或 Docker 环境变量 REDIS_URL）直接以 redis://[user:password@]host:port/dbnum 启用并覆盖本段",
		)},
		"$.redis.enabled":    {head("是否启用 Redis 缓存，默认 false")},
		"$.redis.addr":       {head("Redis 地址，例如 127.0.0.1:6379")},
		"$.redis.username":   {head("Redis ACL 用户名，留空表示使用默认用户")},
		"$.redis.password":   {head("Redis 密码，留空表示无密码")},
		"$.redis.db":         {head("Redis 数据库编号（0-15）")},
		"$.redis.key_prefix": {head("缓存键前缀，避免与其他应用共用 Redis 时键名冲突")},
		"$.redis.ttl":        {head("缓存有效期，例如 5m、1h；数据变更时会主动失效对应缓存，TTL 为兜底上限")},
		"$.log":              {head("日志配置")},
		"$.log.path":         {head("日志目录，留空时仅输出到控制台")},
		"$.jwt":              {head("JWT 配置")},
		"$.jwt.secret": {head(
			"JWT 签名密钥：留空时自动生成随机密钥并保存到数据库（推荐），重启后沿用；",
			"手动设置时请使用不少于 32 位的随机字符串（例如 openssl rand -base64 48），弱密钥会被自动生成的密钥替换",
		)},
		"$.jwt.expires_time": {head("JWT 过期时间，例如 24h、30m、7d")},
		"$.jwt.buffer_time":  {head("JWT 缓冲时间，例如 1h")},
		"$.jwt.issuer":       {head("JWT 签发者")},
	}
}
