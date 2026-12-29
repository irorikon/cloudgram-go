package settings

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"

	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
)

// jwtSecretBytes 自动生成 JWT 密钥的随机字节数（256 位）
const jwtSecretBytes = 32

// jwtSecretSetting settings 表中保存自动生成 JWT 密钥的 JSON 结构
type jwtSecretSetting struct {
	Secret string `json:"secret"`
}

// EnsureStoredJWTSecret 读取或创建保存在 settings 表的 JWT 随机密钥。
// 已保存且强度足够时直接复用（重启后已签发的令牌仍然有效）；否则生成新的随机密钥并落库。
// 返回值 created 表示本次是否新生成（或覆盖了损坏/过弱的记录）。
// 该方法只在启动阶段调用一次，因此不参与 Redis 缓存（避免缓存密钥这类敏感值，也无需额外失效逻辑）
func (s *SettingsService) EnsureStoredJWTSecret() (secret string, created bool, err error) {
	var settings []model.Setting
	// 使用 Find 而非 First：记录不存在属于正常情况（首次启动），避免 gorm 打印 record not found 噪音日志
	if err := config.DB.Where("key = ?", model.SettingKeyJWTSecret).Limit(1).Find(&settings).Error; err != nil {
		return "", false, err
	}
	if len(settings) > 0 {
		var stored jwtSecretSetting
		if json.Unmarshal([]byte(settings[0].Value), &stored) == nil && !config.IsWeakJWTSecret(stored.Secret) {
			return stored.Secret, false, nil
		}
	}

	generated, err := generateJWTSecret()
	if err != nil {
		return "", false, err
	}
	data, err := json.Marshal(jwtSecretSetting{Secret: generated})
	if err != nil {
		return "", false, err
	}
	// Save 按主键写入：不存在时插入，已存在（内容损坏或过弱）时覆盖
	if err := config.DB.Save(&model.Setting{Key: model.SettingKeyJWTSecret, Value: string(data)}).Error; err != nil {
		return "", false, err
	}
	return generated, true, nil
}

// generateJWTSecret 生成 256 位随机密钥（URL 安全 Base64 编码，43 个字符）
func generateJWTSecret() (string, error) {
	buf := make([]byte, jwtSecretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
