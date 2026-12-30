package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// DefaultBodyLimit 普通 JSON 接口的请求体上限（1MB），防止超大请求体占用内存/CPU。
// 分片上传接口由处理器单独使用更大的上限并通过 http.MaxBytesReader 限制
const DefaultBodyLimit int64 = 1 << 20

// BodyLimit 用 http.MaxBytesReader 包装请求体；exemptPaths 指定的路径跳过限制
func BodyLimit(maxBytes int64, exemptPaths ...string) gin.HandlerFunc {
	exempt := make(map[string]bool, len(exemptPaths))
	for _, p := range exemptPaths {
		exempt[p] = true
	}
	return func(c *gin.Context) {
		if c.Request.Body == nil || exempt[c.Request.URL.Path] {
			c.Next()
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}
