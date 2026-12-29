package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// redisURLFormat 命令行/环境变量中 Redis 连接串的格式说明
const redisURLFormat = "redis://[user:password@]host[:port][/dbnum]"

// ParseRedisURL 解析命令行传入的 Redis 连接串。只支持 URL 形式：
//
//	redis://[user:password@]host[:port][/dbnum]
//
// 省略端口时使用 Redis 默认端口 6379，省略 /dbnum 时使用 0；
// 用户名、密码中的 @ : / 等特殊字符需要按 URL 规则转义（例如 p@ss 写作 p%40ss）。
// 返回的配置处于启用状态，addr/username/password/db 来自 URL；
// key_prefix、ttl 等 URL 无法表达的字段沿用 base（配置文件中的值或内置默认值）。
func ParseRedisURL(raw string, base RedisConfig) (RedisConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return RedisConfig{}, fmt.Errorf("Redis URL 不能为空（格式: %s）", redisURLFormat)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return RedisConfig{}, fmt.Errorf("Redis URL 解析失败: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "redis") {
		return RedisConfig{}, fmt.Errorf("不支持的 Redis URL 协议 %q（仅支持 %s）", parsed.Scheme, redisURLFormat)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return RedisConfig{}, fmt.Errorf("Redis URL 不支持查询参数或片段（格式: %s）", redisURLFormat)
	}
	host := parsed.Hostname()
	if host == "" {
		return RedisConfig{}, fmt.Errorf("Redis URL 缺少主机名（格式: %s）", redisURLFormat)
	}
	port := parsed.Port()
	if port == "" {
		port = "6379"
	}
	db := 0
	if dbPart := strings.Trim(parsed.Path, "/"); dbPart != "" {
		db, err = strconv.Atoi(dbPart)
		if err != nil || db < 0 {
			return RedisConfig{}, fmt.Errorf("Redis URL 的数据库编号无效: %q（应为非负整数，例如 /0）", dbPart)
		}
	}
	username, password := "", ""
	if parsed.User != nil {
		username = parsed.User.Username()
		password, _ = parsed.User.Password()
	}
	base.Enabled = true
	base.Addr = net.JoinHostPort(host, port)
	base.Username = username
	base.Password = password
	base.DB = db
	return base, nil
}
