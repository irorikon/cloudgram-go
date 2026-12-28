package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/model/response"
)

// rateLimiterCleanupThreshold 记录的 key 数量达到该值时清理过期条目，避免 map 无限增长
const rateLimiterCleanupThreshold = 4096

// RateLimiter 按 key（通常是客户端 IP）做固定时间窗口限流，用于登录与访客接口防暴力破解/滥用。
// 计数只保存在当前进程内存中，多实例部署时每个实例单独计数
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]*rateEntry
	now     func() time.Time
}

type rateEntry struct {
	windowStart time.Time
	count       int
}

// NewRateLimiter 创建限流器：同一 key 在 window 时间窗口内最多允许 limit 次请求
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit:   limit,
		window:  window,
		entries: make(map[string]*rateEntry),
		now:     time.Now,
	}
}

// Allow 判断 key 是否还有剩余额度，并记录本次请求（窗口过期后自动重置计数）
func (l *RateLimiter) Allow(key string) bool {
	if l == nil {
		return true
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.entries) >= rateLimiterCleanupThreshold {
		for k, entry := range l.entries {
			if now.Sub(entry.windowStart) >= l.window {
				delete(l.entries, k)
			}
		}
	}

	entry, ok := l.entries[key]
	if !ok || now.Sub(entry.windowStart) >= l.window {
		l.entries[key] = &rateEntry{windowStart: now, count: 1}
		return true
	}
	if entry.count >= l.limit {
		return false
	}
	entry.count++
	return true
}

// RateLimit 按客户端 IP 限流，超限时返回 429
func RateLimit(limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !limiter.Allow(c.ClientIP()) {
			c.Header("Retry-After", strconv.Itoa(int(limiter.window.Seconds())))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, response.Response{
				Code:    response.Error,
				Message: "请求过于频繁，请稍后再试",
			})
			return
		}
		c.Next()
	}
}
