package system

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/model/request"
	"github.com/irorikon/cloudgram-go/model/response"
	"github.com/irorikon/cloudgram-go/service/account"
	"github.com/irorikon/cloudgram-go/utils"
)

type SystemAuthApi struct{}

// Login 登录
func (a *SystemAuthApi) Login(c *gin.Context) {
	var req request.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithBindError(err, "Request body must be valid JSON", c)
		return
	}
	// 验证用户名密码
	err := utils.Verify(req, utils.LoginVerify)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	password, err := decodePassword(req.Password)
	if err != nil {
		response.FailWithMessage("Invalid username or password", c)
		return
	}
	accountInfo, err := account.AccountApp.Authenticate(strings.TrimSpace(req.Username), password)
	if err != nil {
		if errors.Is(err, account.ErrInvalidCredentials) {
			response.FailWithMessage("Invalid username or password", c)
			return
		}
		if errors.Is(err, account.ErrTooManyLoginAttempts) {
			c.JSON(http.StatusTooManyRequests, response.Response{
				Code:    response.Error,
				Message: err.Error(),
			})
			return
		}
		response.FailWithMessage("Login failed", c)
		return
	}
	// 生成token
	token, claims, err := utils.LoginToken(accountInfo.Username, accountInfo.TokenVersion)
	if err != nil {
		response.FailWithMessage("Invalid username or password", c)
		return
	}
	response.OKWithDetailed(response.LoginResponse{
		ExpiresAt: claims.RegisteredClaims.ExpiresAt.Unix() * 1000,
		Token:     token,
		User: response.User{
			Username: claims.Username,
		},
	}, "登录成功", c)
}

// refresh 刷新 Token
func (a *SystemAuthApi) Refresh(c *gin.Context) {
	// 获取当前的claims
	claims, err := utils.GetClaims(c)
	if err != nil {
		response.FailWithMessage("Token refresh failed", c)
		return
	}

	// 刷新时轮换凭据版本：旧 Token 立即失效（持久化到数据库，重启后仍不可用），
	// 同一时间只保留最新签发的 Token
	if err := account.AccountApp.RevokeTokens(claims.Username); err != nil {
		response.FailWithMessage("Token refresh failed", c)
		return
	}
	nextVersion := claims.TokenVersion + 1
	if accountInfo, err := account.AccountApp.GetAccount(); err == nil && accountInfo != nil {
		nextVersion = accountInfo.TokenVersion
	}
	token, newClaims, err := utils.LoginToken(claims.Username, nextVersion)
	if err != nil {
		response.FailWithMessage("Token refresh failed", c)
		return
	}

	response.OKWithDetailed(response.LoginResponse{
		ExpiresAt: newClaims.RegisteredClaims.ExpiresAt.Unix() * 1000,
		Token:     token,
		User: response.User{
			Username: claims.Username,
		},
	}, "Token refresh successful", c)
}

// Profile 获取当前账户信息（单用户系统，账号信息始终只有一条）
func (a *SystemAuthApi) Profile(c *gin.Context) {
	claims, err := utils.GetClaims(c)
	if err != nil {
		response.FailWithMessage("Token refresh failed", c)
		return
	}
	profile := response.AccountProfile{
		Username:   claims.Username,
		SingleUser: true,
	}
	if claims.RegisteredClaims.ExpiresAt != nil {
		profile.ExpiresAt = claims.RegisteredClaims.ExpiresAt.Unix() * 1000
	}
	accountInfo, err := account.AccountApp.GetAccount()
	if err != nil {
		response.FailWithMessage("Failed to load account", c)
		return
	}
	if accountInfo != nil {
		profile.Username = accountInfo.Username
		if !accountInfo.UpdatedAt.IsZero() {
			profile.UpdatedAt = accountInfo.UpdatedAt.Unix() * 1000
		}
	}
	response.OKWithData(profile, c)
}

// UpdateAccount 修改单用户账户的用户名和/或密码。
// 成功后旧令牌全部失效（当前令牌加入黑名单 + 凭据版本递增），并返回新令牌保持当前登录
func (a *SystemAuthApi) UpdateAccount(c *gin.Context) {
	claims, err := utils.GetClaims(c)
	if err != nil {
		response.FailWithMessage("Token refresh failed", c)
		return
	}
	var req request.UpdateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithBindError(err, "Request body must be valid JSON", c)
		return
	}

	currentPassword, err := decodePassword(req.CurrentPassword)
	if err != nil || currentPassword == "" {
		response.FailWithMessage("请输入当前密码", c)
		return
	}
	newPassword := ""
	if req.NewPassword != "" {
		newPassword, err = decodePassword(req.NewPassword)
		if err != nil {
			response.FailWithMessage("新密码格式不正确", c)
			return
		}
		if newPassword == "" {
			response.FailWithMessage("请填写新密码或留空表示不修改", c)
			return
		}
	}

	accountInfo, err := account.AccountApp.UpdateCredentials(claims.Username, currentPassword, req.NewUsername, newPassword)
	if err != nil {
		switch {
		case errors.Is(err, account.ErrInvalidCurrentPassword),
			errors.Is(err, account.ErrNoAccountChange),
			errors.Is(err, account.ErrInvalidUsername),
			errors.Is(err, account.ErrInvalidNewPassword):
			response.FailWithMessage(err.Error(), c)
		default:
			response.FailWithMessage("修改账户失败", c)
		}
		return
	}

	// 黑名单当前令牌，其他设备上的旧令牌则因凭据版本变化在中间件中被拒绝
	blacklistCurrentToken(c)
	token, newClaims, err := utils.LoginToken(accountInfo.Username, accountInfo.TokenVersion)
	if err != nil {
		response.FailWithMessage("账户信息已更新，请重新登录", c)
		return
	}
	response.OKWithDetailed(response.LoginResponse{
		ExpiresAt: newClaims.RegisteredClaims.ExpiresAt.Unix() * 1000,
		Token:     token,
		User: response.User{
			Username: accountInfo.Username,
		},
	}, "账户信息已更新", c)
}

// Logout 退出登录：递增凭据版本使所有旧令牌失效（持久化到数据库，重启后依然无效），
// 同时把当前令牌加入内存黑名单
func (a *SystemAuthApi) Logout(c *gin.Context) {
	if claims, err := utils.GetClaims(c); err == nil {
		if err := account.AccountApp.RevokeTokens(claims.Username); err != nil {
			logger.SysErrorF("注销时失效令牌失败: %v", err)
			response.FailWithMessage("退出登录失败，请稍后重试", c)
			return
		}
	}
	blacklistCurrentToken(c)
	response.OKWithMessage("已退出登录", c)
}

// decodePassword 前端统一把密码按 UTF-8 编码后再 Base64 传输，兼容中文密码
func decodePassword(encoded string) (string, error) {
	raw, err := utils.Base64Decode(encoded)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// blacklistCurrentToken 将当前请求携带的令牌加入黑名单，黑名单有效期跟随 JWT 默认有效期
func blacklistCurrentToken(c *gin.Context) {
	token := utils.GetToken(c)
	if token == "" {
		return
	}
	config.BlackCache.SetDefault(token, struct{}{})
}
