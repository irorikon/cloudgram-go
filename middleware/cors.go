package middleware

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
)

// Cors 跨域中间件：只对与请求 Host 同源的 Origin 回显 CORS 响应头，
// 不再把任意 Origin 反射为允许来源（原实现配合 Allow-Credentials 会放行任意站点的跨域读取）。
// 前端由本服务同源托管，正常使用不需要跨域；确需前后端分离部署时，请配置
// config.GlobalCorsConfig 白名单并改用 CorsWithConfig。
func Cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		// WebDAV 客户端用 OPTIONS 探测服务端 DAV 能力，不能被当成交互式预检请求直接返回 204
		if config.IsWebDAVPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		origin := c.Request.Header.Get("Origin")
		if origin != "" && isSameOrigin(origin, c.Request.Host) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Content-Type,AccessToken,X-CSRF-Token, Authorization, Token")
			c.Header("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Expose-Headers", "Content-Length, Content-Type, Content-Disposition, Content-Range, Accept-Ranges, Authorization, Token")
		}

		// 放行 OPTIONS 预检请求（未通过同源/白名单校验时不下发允许头，由浏览器拦截跨域读取）
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// isSameOrigin 判断 Origin 请求头是否与当前请求的 Host 一致
func isSameOrigin(origin, host string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, host)
}

// 按照配置参数放行
func CorsWithConfig() gin.HandlerFunc {
	// 放行全部
	if config.C.Server.Debug {
		return Cors()
	}

	return func(c *gin.Context) {
		whitelist := checkCORS(c.Request.Header.Get("Origin"))
		if whitelist != nil {
			c.Header("Access-Control-Allow-Origin", whitelist.AllowOrigin)
			c.Header("Access-Control-Allow-Methods", whitelist.AllowMethods)
			c.Header("Access-Control-Allow-Headers", whitelist.AllowHeaders)
			c.Header("Access-Control-Expose-Headers", whitelist.ExposeHeaders)
			if whitelist.AllowCredentials {
				c.Header("Access-Control-Allow-Credentials", "true")
			}
		}

		// 非严格白名单模式，无论是否通过检查均放行所有 OPTIONS 方法
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
		}

		c.Next()
	}
}

func checkCORS(currentOrigin string) *config.WhiteListConfig {
	for _, whitelist := range config.GlobalCorsConfig {
		if whitelist.AllowOrigin == currentOrigin {
			return &whitelist
		}
	}
	return nil
}
