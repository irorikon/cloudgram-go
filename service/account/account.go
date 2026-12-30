package account

import (
	"crypto/rand"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/irorikon/cloudgram-go/cache"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model"
)

const (
	MinPasswordLength = 6
	MaxPasswordLength = 64
	MaxUsernameLength = 32
	// DefaultUsername 首次启动时默认创建的账户名
	DefaultUsername = config.DefaultAuthUser
	// GeneratedPasswordLength 首次启动随机生成的初始密码长度
	GeneratedPasswordLength = 16
)

// generatedPasswordCharset 随机初始密码的字符集（大小写字母 + 数字）
const generatedPasswordCharset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

var (
	// ErrInvalidCredentials 用户名或密码错误（登录场景统一提示，不区分具体原因）
	ErrInvalidCredentials = errors.New("Invalid username or password")
	// ErrInvalidCurrentPassword 修改账户时当前密码不正确
	ErrInvalidCurrentPassword = errors.New("当前密码不正确")
	// ErrNoAccountChange 没有提交任何需要修改的字段
	ErrNoAccountChange = errors.New("请填写新用户名或新密码")
	// ErrInvalidUsername 用户名不合法
	ErrInvalidUsername = errors.New("用户名长度需为 1-32 个字符，且不能包含空白字符")
	// ErrInvalidNewPassword 新密码不合法
	ErrInvalidNewPassword = errors.New("新密码长度需为 6-64 个字符")
)

// AccountService 单用户账户服务
type AccountService struct{}

// AccountApp 账户服务单例（无状态，可直接复用）
var AccountApp = new(AccountService)

// cachedAccount 缓存中保存的账户记录。
// model.Account 的主键、密码哈希、凭据版本都标记了 json:"-"，直接按 JSON 缓存会丢失鉴权所需字段，
// 因此缓存使用独立的字段集合，读取时再还原为 model.Account
type cachedAccount struct {
	ID           uint      `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"password_hash"`
	TokenVersion int       `json:"token_version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func toCachedAccount(account *model.Account) cachedAccount {
	return cachedAccount{
		ID:           account.ID,
		Username:     account.Username,
		PasswordHash: account.PasswordHash,
		TokenVersion: account.TokenVersion,
		CreatedAt:    account.CreatedAt,
		UpdatedAt:    account.UpdatedAt,
	}
}

func (ca cachedAccount) toModel() *model.Account {
	return &model.Account{
		BaseModel:    model.BaseModel{CreatedAt: ca.CreatedAt, UpdatedAt: ca.UpdatedAt},
		ID:           ca.ID,
		Username:     ca.Username,
		PasswordHash: ca.PasswordHash,
		TokenVersion: ca.TokenVersion,
	}
}

// GetAccount 获取唯一的账户记录，尚未创建时返回 nil, nil。
// 每个需要鉴权的请求都会校验凭据版本，启用 Redis 时缓存账户记录，账户创建/修改时失效
func (as *AccountService) GetAccount() (*model.Account, error) {
	if config.DB == nil {
		return nil, errors.New("database is not initialized")
	}
	key := cache.AccountKey()
	if cached, ok := cache.Get[cachedAccount](key); ok && cached.ID != 0 {
		return cached.toModel(), nil
	}
	var account model.Account
	err := config.DB.Order("id ASC").First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cache.Set(key, toCachedAccount(&account))
	return &account, nil
}

// GeneratePassword 使用加密随机数生成初始密码（大小写字母 + 数字）
func GeneratePassword() (string, error) {
	out := make([]byte, 0, GeneratedPasswordLength)
	buf := make([]byte, GeneratedPasswordLength*2)
	// 拒绝采样：丢弃会引入取模偏差的随机字节，保证字符分布均匀
	maxByte := 256 - 256%len(generatedPasswordCharset)
	for len(out) < GeneratedPasswordLength {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) >= maxByte {
				continue
			}
			out = append(out, generatedPasswordCharset[int(b)%len(generatedPasswordCharset)])
			if len(out) == GeneratedPasswordLength {
				break
			}
		}
	}
	return string(out), nil
}

// EnsureInitialAccount 首次启动时创建初始账户，之后所有登录与修改都以数据库中的账户为准：
//   - 用户名留空时使用默认账户名 admin；
//   - 密码留空时随机生成，并通过 generatedPassword 返回明文，供调用方在首次运行时打印一次；
//   - 账户已存在时不做任何修改，也不会生成新密码。
func (as *AccountService) EnsureInitialAccount(username, password string) (createdUsername, generatedPassword string, created bool, err error) {
	username = strings.TrimSpace(username)
	if username == "" {
		username = DefaultUsername
	}
	existing, err := as.GetAccount()
	if err != nil {
		return "", "", false, err
	}
	if existing != nil {
		return "", "", false, nil
	}
	if password == "" {
		password, err = GeneratePassword()
		if err != nil {
			return "", "", false, err
		}
		generatedPassword = password
	}
	if _, err = as.createAccount(username, password); err != nil {
		return "", "", false, err
	}
	return username, generatedPassword, true, nil
}

// EnsureAccount 首次启动时用启动参数中的账号密码创建账户；账户已存在时不覆盖，
// 之后所有修改都以数据库为准
func (as *AccountService) EnsureAccount(username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil
	}
	existing, err := as.GetAccount()
	if err != nil {
		return err
	}
	if existing != nil {
		return nil
	}
	_, err = as.createAccount(username, password)
	return err
}

// SyncConfiguredPassword 把配置文件（auth.password）或启动参数（-P/AUTH_PASSWORD）中显式指定的密码同步到数据库账户，
// 用于从旧版本升级后恢复原密码登录，或在忘记密码时通过配置重置密码。返回值 changed 表示是否真的修改了密码。
//   - 未配置密码（空字符串）时不做任何修改，仍以数据库中的密码为准；
//   - 配置的密码与数据库中的密码一致时不做任何修改；
//   - 账户尚未创建时不做任何修改（由 EnsureInitialAccount 负责创建）。
//
// 密码被修改后凭据版本会递增，此前签发的登录令牌全部失效。
func (as *AccountService) SyncConfiguredPassword(password string) (changed bool, err error) {
	if password == "" {
		return false, nil
	}
	account, err := as.GetAccount()
	if err != nil {
		return false, err
	}
	if account == nil {
		return false, nil
	}
	if bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) == nil {
		return false, nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, err
	}
	nextVersion := account.TokenVersion + 1
	updates := map[string]any{
		"password_hash": string(hash),
		"token_version": nextVersion,
	}
	if err := config.DB.Model(account).Updates(updates).Error; err != nil {
		return false, err
	}
	cache.Del(cache.AccountKey())
	return true, nil
}

// createAccount 创建账户记录（密码使用 bcrypt 哈希，凭据版本从 0 开始）
func (as *AccountService) createAccount(username, password string) (*model.Account, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	account := &model.Account{
		Username:     username,
		PasswordHash: string(hash),
		TokenVersion: 0,
	}
	if err := config.DB.Create(account).Error; err != nil {
		return nil, err
	}
	// 账户已创建（此前查询可能得到“无账户”），失效账户缓存
	cache.Del(cache.AccountKey())
	return account, nil
}

// Authenticate 校验用户名密码。数据库已有账户时以数据库为准；
// 尚无账户时回退到启动参数中的初始账户，并在校验通过后落库。
// 同一用户名在窗口期内失败次数过多时返回 ErrTooManyLoginAttempts，抑制口令暴力破解
func (as *AccountService) Authenticate(username, password string) (*model.Account, error) {
	if !defaultLoginFailureGuard.Allow(username) {
		return nil, ErrTooManyLoginAttempts
	}
	account, err := as.authenticate(username, password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			defaultLoginFailureGuard.RecordFailure(username)
		}
		return nil, err
	}
	defaultLoginFailureGuard.Reset(username)
	return account, nil
}

// authenticate 执行实际的用户名密码校验
func (as *AccountService) authenticate(username, password string) (*model.Account, error) {
	account, err := as.GetAccount()
	if err != nil {
		return nil, err
	}
	if account == nil {
		if config.C.Auth.User == "" || config.C.Auth.Password == "" {
			return nil, ErrInvalidCredentials
		}
		if username != config.C.Auth.User || password != config.C.Auth.Password {
			return nil, ErrInvalidCredentials
		}
		return as.createAccount(username, password)
	}
	if username != account.Username {
		return nil, ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) != nil {
		return nil, ErrInvalidCredentials
	}
	return account, nil
}

// UpdateCredentials 修改用户名和/或密码，成功后递增凭据版本，使所有旧令牌失效。
// 新用户名为空表示不修改，新密码为空表示不修改
func (as *AccountService) UpdateCredentials(username, currentPassword, newUsername, newPassword string) (*model.Account, error) {
	account, err := as.GetAccount()
	if err != nil {
		return nil, err
	}
	if account == nil {
		// 尚未落库（仅启动参数模式）：先确认当前登录者与启动参数一致，再把初始账户落库
		if config.C.Auth.User == "" || config.C.Auth.Password == "" ||
			username != config.C.Auth.User || currentPassword != config.C.Auth.Password {
			return nil, ErrInvalidCurrentPassword
		}
		account, err = as.createAccount(config.C.Auth.User, config.C.Auth.Password)
		if err != nil {
			return nil, err
		}
	} else if bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(currentPassword)) != nil {
		return nil, ErrInvalidCurrentPassword
	}

	newUsername = strings.TrimSpace(newUsername)
	usernameChanged := newUsername != "" && newUsername != account.Username
	passwordChanged := newPassword != ""
	if !usernameChanged && !passwordChanged {
		return nil, ErrNoAccountChange
	}

	updates := map[string]any{}
	if usernameChanged {
		if err := ValidateUsername(newUsername); err != nil {
			return nil, err
		}
		updates["username"] = newUsername
	}
	if passwordChanged {
		if err := ValidatePassword(newPassword); err != nil {
			return nil, err
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		updates["password_hash"] = string(hash)
	}
	// 用户名或密码任一变化都递增凭据版本：其他设备上的旧令牌随之失效
	nextVersion := account.TokenVersion + 1
	updates["token_version"] = nextVersion

	if err := config.DB.Model(account).Updates(updates).Error; err != nil {
		return nil, err
	}
	// 用户名/密码/凭据版本已变更，失效账户缓存，保证后续鉴权立即读到新版本
	cache.Del(cache.AccountKey())
	// gorm 会把 map 中的值回写到 model，这里显式同步一次，避免依赖该行为
	if usernameChanged {
		account.Username = newUsername
	}
	account.TokenVersion = nextVersion
	return account, nil
}

// RevokeTokens 递增账户凭据版本，使该账户此前签发的所有登录令牌立即失效（退出登录使用）。
// 版本写入数据库，服务重启后旧令牌依然无效；尚未落库的启动参数模式无版本可递增，返回 nil
func (as *AccountService) RevokeTokens(username string) error {
	account, err := as.GetAccount()
	if err != nil {
		return err
	}
	if account == nil || account.Username != username {
		return nil
	}
	// 使用数据库原子自增，避免并发刷新/登出时读改写丢失递增导致旧令牌仍然有效
	result := config.DB.Model(&model.Account{}).
		Where("id = ? AND username = ?", account.ID, username).
		UpdateColumn("token_version", gorm.Expr("token_version + 1"))
	if result.Error != nil {
		return result.Error
	}
	cache.Del(cache.AccountKey())
	return nil
}

// IsTokenVersionValid 判断令牌是否仍然有效：账户尚未创建（仅启动参数模式）时全部有效；
// 修改过用户名或密码后，旧令牌的版本与用户名都会对不上
func (as *AccountService) IsTokenVersionValid(username string, tokenVersion int) bool {
	account, err := as.GetAccount()
	if err != nil {
		// 数据库异常时放行，由后续业务处理报错，避免所有请求统一变成 401
		return true
	}
	if account == nil {
		return true
	}
	if account.Username != username {
		return false
	}
	return account.TokenVersion == tokenVersion
}

// ValidateUsername 校验用户名：1-32 个字符且不含空白字符
func ValidateUsername(username string) error {
	if username == "" || utf8.RuneCountInString(username) > MaxUsernameLength || strings.ContainsAny(username, " \t\r\n") {
		return ErrInvalidUsername
	}
	return nil
}

// ValidatePassword 校验新密码长度：6-64 个字符
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < MinPasswordLength || length > MaxPasswordLength {
		return ErrInvalidNewPassword
	}
	return nil
}
