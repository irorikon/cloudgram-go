package model

// Account 单用户账户：系统中只存在一条记录，密码以 bcrypt 哈希保存
type Account struct {
	BaseModel
	ID           uint   `json:"-" gorm:"primaryKey;comment:账户ID"`
	Username     string `json:"username" gorm:"size:64;not null;comment:用户名"`
	PasswordHash string `json:"-" gorm:"size:255;not null;comment:密码哈希"`
	TokenVersion int    `json:"-" gorm:"not null;default:0;comment:凭据版本，修改用户名或密码后递增使旧令牌失效"`
}

func (Account) TableName() string {
	return "accounts"
}
