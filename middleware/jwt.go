package middleware

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/model/response"
	"github.com/irorikon/cloudgram-go/service/account"
	"github.com/irorikon/cloudgram-go/utils"
)

// rejectAuth 记录 401 原因（文件流等媒体请求失败时，浏览器只会给出笼统的媒体错误，需要服务端日志辅助排查）
func rejectAuth(c *gin.Context, message string) {
	logger.SysLogF("auth rejected method=%s path=%s reason=%s ua=%q",
		c.Request.Method, c.Request.URL.Path, message, c.GetHeader("User-Agent"))
	response.NoAuth(message, c)
	c.Abort()
}

func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从 Authorization 头获取 Bearer token
		token := utils.GetToken(c)
		// 浏览器无法为 <img>/<video>/<iframe> 等标签附加请求头，
		// 因此 GET/HEAD 请求允许通过 query 参数传递 token（用于文件预览与下载）
		if token == "" && (c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) {
			token = c.Query("token")
		}
		if token == "" {
			rejectAuth(c, "未登录或非法访问，请登录")
			return
		}
		if isBlacklist(token) {
			rejectAuth(c, "您的帐户异地登陆或令牌失效")
			return
		}
		j := utils.NewJWT()
		// parseToken 解析token包含的信息
		claims, err := j.ParseToken(token)
		if err != nil {
			if errors.Is(err, utils.ErrTokenExpired) {
				rejectAuth(c, "登录已过期，请重新登录")
				return
			}
			rejectAuth(c, err.Error())
			return
		}

		// 修改过用户名或密码后，旧令牌的凭据版本/用户名会与账户不一致，需要重新登录
		if !account.AccountApp.IsTokenVersionValid(claims.Username, claims.TokenVersion) {
			rejectAuth(c, "账户信息已变更，请重新登录")
			return
		}

		// 设置claims到上下文
		c.Set("claims", claims)
		c.Next()
	}
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: IsBlacklist
//@description: 判断JWT是否在黑名单内部
//@param: jwt string
//@return: bool

func isBlacklist(jwt string) bool {
	_, ok := config.BlackCache.Get(jwt)
	return ok
}
