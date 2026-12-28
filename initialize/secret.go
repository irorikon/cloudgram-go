package initialize

import (
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/service"
)

// EnsureJWTSecret 保证运行期使用足够强的 JWT 签名密钥：
// 配置中的密钥留空、过短或仍是默认占位值时，改用保存在 settings 表的随机密钥
// （首次启动自动生成），避免公开的默认密钥被用来伪造登录令牌。
// 必须在数据库与表结构初始化完成后调用。
func EnsureJWTSecret() error {
	if !config.IsWeakJWTSecret(config.C.JWT.Secret) {
		return nil
	}
	secret, created, err := service.ServiceGroupApp.SettingsServiceGroup.EnsureStoredJWTSecret()
	if err != nil {
		return err
	}
	config.C.JWT.Secret = secret
	if created {
		logger.SysLog("JWT 签名密钥未配置或强度不足，已自动生成随机密钥并保存到数据库（settings.jwt_secret）；使用旧密钥签发的令牌全部失效")
	} else {
		logger.SysLog("JWT 签名密钥未配置或强度不足，已使用数据库中保存的随机密钥；如需轮换可删除 settings 表中的 jwt_secret 记录后重启")
	}
	return nil
}
