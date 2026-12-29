// Package cache 提供基于 Redis 的查询结果缓存，用于加速频道、文件目录、文件分片、访客范围、账户等高频数据库查询。
//
// 设计约定：
//   - 默认不启用：config.Redis 为 nil 时所有方法都是空操作，调用方会直接查询数据库；
//   - 缓存只做加速：Redis 连接或读写异常时按未命中处理，不向上返回错误，接口不受影响；
//   - 数据变更时由业务代码主动失效对应键（见 keys.go 中的键构造与各服务的失效逻辑），TTL 作为兜底上限。
package cache

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/irorikon/cloudgram-go/config"
)

const (
	// DefaultKeyPrefix 未配置 redis.key_prefix 时使用的缓存键前缀
	DefaultKeyPrefix = "cloudgram:"
	// DefaultTTL 未配置或配置了无效 redis.ttl 时使用的缓存有效期
	DefaultTTL = 5 * time.Minute
	// opTimeout 单次缓存操作超时：Redis 响应缓慢时尽快回退到数据库，避免拖慢接口
	opTimeout = 500 * time.Millisecond
	// purgeTimeout 启动时清空缓存命名空间的超时
	purgeTimeout = 5 * time.Second
)

// Enabled 报告当前是否启用了 Redis 缓存
func Enabled() bool {
	return config.Redis != nil
}

// TTL 返回当前配置的缓存有效期，配置缺失或无效时返回 DefaultTTL
func TTL() time.Duration {
	if config.C == nil {
		return DefaultTTL
	}
	ttl, err := time.ParseDuration(strings.TrimSpace(config.C.Redis.TTL))
	if err != nil || ttl <= 0 {
		return DefaultTTL
	}
	return ttl
}

// keyPrefix 返回当前配置的缓存键前缀，未配置时使用 DefaultKeyPrefix
func keyPrefix() string {
	if config.C != nil && strings.TrimSpace(config.C.Redis.KeyPrefix) != "" {
		return config.C.Redis.KeyPrefix
	}
	return DefaultKeyPrefix
}

// Key 拼接带前缀的缓存键
func Key(parts ...string) string {
	return keyPrefix() + strings.Join(parts, ":")
}

// PurgeNamespace 删除当前键前缀下的全部缓存键，供启动时调用：
// 进程重启后残留的缓存可能与数据库不一致（例如启动时的历史数据修复会改写文件记录），
// 先清空命名空间再按需重新缓存，避免旧值被读取
func PurgeNamespace() {
	client := config.Redis
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), purgeTimeout)
	defer cancel()
	pattern := keyPrefix() + "*"
	var cursor uint64
	for {
		keys, next, err := client.Scan(ctx, cursor, pattern, 200).Result()
		if err != nil {
			return
		}
		if len(keys) > 0 {
			_ = client.Del(ctx, keys...).Err()
		}
		if next == 0 {
			return
		}
		cursor = next
	}
}

// Get 读取 key 的缓存并反序列化为 T。
// 未启用缓存、未命中、Redis 出错或内容无法解析时返回 false，调用方视为未命中直接查询数据库
func Get[T any](key string) (T, bool) {
	var zero T
	client := config.Redis
	if client == nil {
		return zero, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	raw, err := client.Get(ctx, key).Result()
	if err != nil {
		return zero, false
	}
	var value T
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return zero, false
	}
	return value, true
}

// Set 将 value 序列化为 JSON 并按配置的 TTL 写入缓存
func Set(key string, value any) {
	SetWithTTL(key, value, 0)
}

// SetWithTTL 以指定有效期写入缓存；ttl <= 0 时使用配置的默认有效期。
// 序列化或写入失败时直接忽略，不影响调用方继续返回数据库查询结果
func SetWithTTL(key string, value any, ttl time.Duration) {
	client := config.Redis
	if client == nil {
		return
	}
	if ttl <= 0 {
		ttl = TTL()
	}
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	_ = client.Set(ctx, key, data, ttl).Err()
}

// Del 删除一个或多个缓存键（数据变更后调用）；未启用缓存或键为空时为空操作
func Del(keys ...string) {
	client := config.Redis
	if client == nil || len(keys) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	_ = client.Del(ctx, keys...).Err()
}
