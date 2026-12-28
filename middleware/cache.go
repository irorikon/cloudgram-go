package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// 入口文件（index.html）每次都向服务端重新验证，避免部署新版本后浏览器仍使用
// 缓存的旧入口，从而继续加载旧的带哈希资源；/assets 下的文件名带内容哈希，
// 内容变化必然换名，可以长期缓存。
func StaticCache() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		} else if path == "/favicon.svg" || path == "/theme-init.js" {
			c.Header("Cache-Control", "no-cache")
		}
		c.Next()
	}
}
