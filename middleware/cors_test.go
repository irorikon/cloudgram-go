package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
)

func TestCorsSameOriginOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(Cors())
	engine.GET("/api/test", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	cases := []struct {
		name   string
		origin string
		allow  bool
	}{
		{"同源请求回显允许头", "http://example.com", true},
		{"同源大小写不敏感", "http://EXAMPLE.com", true},
		{"跨站请求不下发允许头", "https://evil.example", false},
		{"伪造前缀不下发允许头", "http://example.com.evil.example", false},
		{"无 Origin 不下发允许头", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "http://example.com/api/test", nil)
			if tc.origin != "" {
				request.Header.Set("Origin", tc.origin)
			}
			engine.ServeHTTP(recorder, request)
			allowOrigin := recorder.Header().Get("Access-Control-Allow-Origin")
			if tc.allow && allowOrigin != tc.origin {
				t.Fatalf("期望允许来源 %q，实际 %q", tc.origin, allowOrigin)
			}
			if !tc.allow && allowOrigin != "" {
				t.Fatalf("期望不下发允许来源，实际 %q", allowOrigin)
			}
		})
	}
}

func TestCorsLetsWebDAVOptionsReachHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prev := config.C
	config.C = config.DefaultConfig()
	t.Cleanup(func() { config.C = prev })

	engine := gin.New()
	engine.Use(Cors())
	handlerCalled := false
	engine.Any("/webdav/*path", func(c *gin.Context) {
		handlerCalled = true
		c.Status(http.StatusOK)
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodOptions, "http://example.com/webdav/", nil)
	engine.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !handlerCalled {
		t.Fatalf("WebDAV 的 OPTIONS 请求应交给处理器处理，实际 code=%d called=%v", recorder.Code, handlerCalled)
	}
}

func TestCorsOptionsStopsChain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(Cors())
	handlerCalled := false
	engine.POST("/api/test", func(c *gin.Context) {
		handlerCalled = true
		c.String(http.StatusOK, "ok")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodOptions, "http://example.com/api/test", nil)
	request.Header.Set("Origin", "https://evil.example")
	engine.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("预检请求应返回 204，实际 %d", recorder.Code)
	}
	if handlerCalled {
		t.Fatal("预检请求不应继续执行后续 handler")
	}
}
