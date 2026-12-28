package initialize

import (
	"fmt"
	"strings"

	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/utils"
	"github.com/mymmrac/telego"
	"github.com/songzhibin97/gkit/cache/local_cache"
)

// OtherInit 初始化运行期依赖（JWT 缓存、Telegram Bot）。
// 配置文件中未填写 telegram.bot_token 时不阻断启动，Telegram 相关接口会返回未初始化错误
func OtherInit() error {
	// 校验并初始化 JWT 配置
	expires, err := utils.ParseDuration(config.C.JWT.ExpiresTime)
	if err != nil {
		return fmt.Errorf("jwt.expires_time 格式错误: %w", err)
	}
	if _, err := utils.ParseDuration(config.C.JWT.BufferTime); err != nil {
		return fmt.Errorf("jwt.buffer_time 格式错误: %w", err)
	}
	config.BlackCache = local_cache.NewCache(
		local_cache.SetDefaultExpire(expires),
	)

	// 初始化 Telegram Bot
	if strings.TrimSpace(config.C.Telegram.BotToken) == "" {
		config.TeleBot = nil
		logger.SysLog("未配置 telegram.bot_token，Telegram 相关功能不可用")
		return nil
	}
	bot, err := telego.NewBot(config.C.Telegram.BotToken, telego.WithDefaultDebugLogger())
	if err != nil {
		return fmt.Errorf("初始化 Telegram Bot 失败（请检查 telegram.bot_token）: %w", err)
	}
	config.TeleBot = bot
	return nil
}
