package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestRateLimiterWindow(t *testing.T) {
	current := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(2, time.Minute)
	limiter.now = func() time.Time { return current }

	if !limiter.Allow("1.2.3.4") || !limiter.Allow("1.2.3.4") {
		t.Fatal("前两次请求应当放行")
	}
	if limiter.Allow("1.2.3.4") {
		t.Fatal("窗口内超过上限的请求应当被拒绝")
	}
	if !limiter.Allow("5.6.7.8") {
		t.Fatal("不同 key 之间互不影响")
	}
	// 窗口过期后重新计数
	current = current.Add(time.Minute)
	if !limiter.Allow("1.2.3.4") {
		t.Fatal("窗口过期后应当重新放行")
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	limiter := NewRateLimiter(1, time.Minute)
	engine := gin.New()
	engine.GET("/ping", RateLimit(limiter), func(c *gin.Context) {
		c.String(http.StatusOK, "pong")
	})

	call := func() *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/ping", nil)
		request.RemoteAddr = "203.0.113.7:1234"
		engine.ServeHTTP(recorder, request)
		return recorder
	}

	if got := call(); got.Code != http.StatusOK {
		t.Fatalf("首次请求应返回 200，实际 %d", got.Code)
	}
	second := call()
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("超限请求应返回 429，实际 %d", second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("429 响应应包含 Retry-After 头")
	}
	var body struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if body.Code == 0 || body.Message == "" {
		t.Fatalf("429 响应应包含业务错误信息，实际 %+v", body)
	}
}
