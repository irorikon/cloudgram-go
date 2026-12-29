package initialize

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/redis/go-redis/v9"
)

// InitRedis 按配置初始化 Redis 缓存客户端（默认不启用）。
// 启用后先 Ping 验证连通性；连接失败时保持未启用状态（config.Redis 为 nil）并返回错误，
// 由调用方决定是否降级运行：缓存只做加速，未启用时所有查询直接访问数据库
func InitRedis() error {
	config.Redis = nil
	if !config.C.Redis.Enabled {
		logger.SysLog("未启用 Redis 缓存，所有查询直接访问数据库（可在配置文件 redis.enabled 中开启）")
		return nil
	}
	cfg := config.C.Redis
	// 缓存是加速手段：连接或读写超时都尽快失败并按未命中处理，不拖慢接口
	client := redis.NewClient(&redis.Options{
		Addr:         strings.TrimSpace(cfg.Addr),
		Username:     cfg.Username,
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  time.Second,
		ReadTimeout:  time.Second,
		WriteTimeout: time.Second,
		MaxRetries:   1,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return fmt.Errorf("连接 Redis 失败（redis.addr=%s）: %w", cfg.Addr, err)
	}
	config.Redis = client
	// 清空上次运行残留的缓存，避免重启后读到与数据库不一致的旧值
	cache.PurgeNamespace()
	logger.SysLogF("Redis 缓存已启用: %s (db=%d, 缓存有效期 %s)", cfg.Addr, cfg.DB, cfg.TTL)
	return nil
}

// CloseRedis 关闭 Redis 客户端；未启用时为空操作
func CloseRedis() error {
	if config.Redis == nil {
		return nil
	}
	err := config.Redis.Close()
	config.Redis = nil
	return err
}
