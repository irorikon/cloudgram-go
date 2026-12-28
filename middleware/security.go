package middleware

import "github.com/gin-gonic/gin"

// SecurityHeaders 为所有响应添加通用安全响应头。
// 前端入口的 CSP 由路由层单独设置；文件流等接口会按需覆盖自己的 Content-Security-Policy
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "SAMEORIGIN")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		c.Next()
	}
}
