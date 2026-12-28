package account

import (
	"errors"
	"sync"
	"time"
)

// 同一用户名登录失败的限流参数：抑制针对单一账户的口令暴力破解（按 IP 的限流在路由中间件完成）
const (
	loginFailureLimit  = 10
	loginFailureWindow = 5 * time.Minute
	// maxTrackedLoginUsernames 最多同时跟踪的用户名数量，超出后不再记录新用户名，避免内存被随机用户名撑大
	maxTrackedLoginUsernames = 1024
)

// ErrTooManyLoginAttempts 登录失败次数过多，暂时拒绝登录
var ErrTooManyLoginAttempts = errors.New("登录失败次数过多，请稍后再试")

// defaultLoginFailureGuard 全局登录失败计数器（按用户名统计）
var defaultLoginFailureGuard = newLoginFailureGuard(loginFailureLimit, loginFailureWindow)

// loginFailureGuard 按用户名统计连续登录失败次数：窗口期内失败达到上限后拒绝登录，登录成功即清零
type loginFailureGuard struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]*loginFailureEntry
	now     func() time.Time
}

type loginFailureEntry struct {
	windowStart time.Time
	count       int
}

func newLoginFailureGuard(limit int, window time.Duration) *loginFailureGuard {
	return &loginFailureGuard{
		limit:   limit,
		window:  window,
		entries: make(map[string]*loginFailureEntry),
		now:     time.Now,
	}
}

// Allow 判断用户名当前是否仍允许尝试登录（窗口过期时重置计数）
func (g *loginFailureGuard) Allow(username string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.entries[username]
	if !ok || g.now().Sub(entry.windowStart) >= g.window {
		delete(g.entries, username)
		return true
	}
	return entry.count < g.limit
}

// RecordFailure 记录一次登录失败；窗口已过期或用户名过多时重置/跳过计数
func (g *loginFailureGuard) RecordFailure(username string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if entry, ok := g.entries[username]; ok {
		if now.Sub(entry.windowStart) >= g.window {
			entry.windowStart = now
			entry.count = 1
			return
		}
		entry.count++
		return
	}
	if len(g.entries) >= maxTrackedLoginUsernames {
		// 先清理过期条目，仍然超限则放弃跟踪新的用户名（攻击者随机用户名只会全部失败，不影响真实账户计数）
		for name, entry := range g.entries {
			if now.Sub(entry.windowStart) >= g.window {
				delete(g.entries, name)
			}
		}
		if len(g.entries) >= maxTrackedLoginUsernames {
			return
		}
	}
	g.entries[username] = &loginFailureEntry{windowStart: now, count: 1}
}

// Reset 登录成功后清除该用户名的失败计数
func (g *loginFailureGuard) Reset(username string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.entries, username)
}
