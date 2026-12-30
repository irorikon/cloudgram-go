package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
)

// TestInitWebDAVRouterRegistersMountRoutes 校验 WebDAV 路由按配置前缀注册：
// 默认前缀与自定义前缀下，挂载路径本身与其子路径都交给 WebDAV 处理器（未开启时处理器返回 404）
func TestInitWebDAVRouterRegistersMountRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prev := config.C
	t.Cleanup(func() { config.C = prev })
	prevDB := config.DB
	config.DB = nil
	t.Cleanup(func() { config.DB = prevDB })

	for _, prefix := range []string{"/webdav", "/dav"} {
		cfg := config.DefaultConfig()
		cfg.WebDAV.Prefix = prefix
		config.C = cfg

		engine := gin.New()
		(&WebDAVRouter{}).InitWebDAVRouter(engine)

		for _, target := range []string{prefix, prefix + "/", prefix + "/a/b"} {
			for _, method := range []string{"PROPFIND", http.MethodOptions, http.MethodGet, "PUT", "MKCOL", "LOCK"} {
				recorder := httptest.NewRecorder()
				engine.ServeHTTP(recorder, httptest.NewRequest(method, target, nil))
				if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), "WebDAV") {
					t.Fatalf("prefix %q %s %q: expected webdav handler 404, got %d %q",
						prefix, method, target, recorder.Code, recorder.Body.String())
				}
			}
		}

		// 其它路径不归 WebDAV 处理
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/other", nil))
		if recorder.Code != http.StatusNotFound || strings.Contains(recorder.Body.String(), "WebDAV") {
			t.Fatalf("prefix %q: unexpected response for /other: %d %q", prefix, recorder.Code, recorder.Body.String())
		}
	}
}
