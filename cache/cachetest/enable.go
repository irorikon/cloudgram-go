package cachetest

import (
	"testing"

	"github.com/irorikon/cloudgram-go/config"
	"github.com/redis/go-redis/v9"
)

// Client 针对给定地址创建 go-redis 客户端。
// 测试服务端只支持 RESP2，这里显式指定 Protocol 2 避免协商 RESP3
func Client(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     addr,
		Protocol: 2,
	})
}

// Enable 启动内存 Redis 并让全局缓存客户端指向它，模拟配置文件中 redis.enabled=true 的运行状态。
// 测试结束时自动关闭服务端并恢复启用前的全局配置（含缓存有效期、键前缀）
func Enable(t *testing.T) *FakeRedis {
	t.Helper()
	fake, addr, err := Start()
	if err != nil {
		t.Fatalf("start fake redis: %v", err)
	}
	prevConfig, prevClient := config.C, config.Redis
	cfg := config.DefaultConfig()
	cfg.Redis.Enabled = true
	cfg.Redis.Addr = addr
	cfg.Redis.TTL = "1m"
	client := Client(addr)
	config.C = cfg
	config.Redis = client
	t.Cleanup(func() {
		config.Redis = prevClient
		config.C = prevConfig
		_ = client.Close()
		fake.Close()
	})
	return fake
}
