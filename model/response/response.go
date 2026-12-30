package response

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

const (
	Success = 0
	Error   = -1
)

func Result(code int, message string, data any, c *gin.Context) {
	c.JSON(http.StatusOK, Response{
		Code:    code,
		Message: message,
		Data:    data,
	})
}

func OK(c *gin.Context) {
	Result(Success, "操作成功", map[string]any{}, c)
}

func OKWithMessage(message string, c *gin.Context) {
	Result(Success, message, map[string]any{}, c)
}

func OKWithData(data any, c *gin.Context) {
	Result(Success, "操作成功", data, c)
}

func OKWithDetailed(data any, message string, c *gin.Context) {
	Result(Success, message, data, c)
}

func Fail(c *gin.Context) {
	Result(Error, "操作失败", map[string]any{}, c)
}

func FailWithMessage(message string, c *gin.Context) {
	Result(Error, message, map[string]any{}, c)
}

func FailWithDetailed(data any, message string, c *gin.Context) {
	Result(Error, message, data, c)
}

// RequestTooLarge 请求体超过限制时返回 413，避免大请求被当作普通参数错误处理
func RequestTooLarge(c *gin.Context) {
	c.JSON(http.StatusRequestEntityTooLarge, Response{
		Code:    Error,
		Message: "请求体过大",
	})
}

// FailWithBindError 统一处理请求体解析失败：超过大小限制返回 413，其余返回普通失败消息
func FailWithBindError(err error, message string, c *gin.Context) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		RequestTooLarge(c)
		return
	}
	FailWithMessage(message, c)
}

func NoAuth(message string, c *gin.Context) {
	c.JSON(http.StatusUnauthorized, Response{
		Code:    Error,
		Message: message,
		Data:    nil,
	})
}

type LoginResponse struct {
	User      User   `json:"user"`
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expiresAt"`
}

type User struct {
	Username string `json:"username"`
}

// AccountProfile 单用户账户信息
type AccountProfile struct {
	Username   string `json:"username"`
	SingleUser bool   `json:"singleUser"`
	// ExpiresAt 当前令牌过期时间（毫秒时间戳）
	ExpiresAt int64 `json:"expiresAt"`
	// UpdatedAt 账户信息最后修改时间（毫秒时间戳），仅启动参数模式未落库时为 0
	UpdatedAt int64 `json:"updatedAt"`
}
