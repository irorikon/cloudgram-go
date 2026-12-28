package initialize

import (
	"os"
	"strings"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/service"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// CountTable 用于统计指定表中的记录数量
// tableName: 要统计的表名
// 返回值: int64 类型，表示表中记录的总数
func CountTable(tableName string) (num int64) {
	// 使用数据库连接 config.DB 对指定表进行计数查询
	// 将查询结果赋值给 num 变量
	config.DB.Table(tableName).Count(&num)
	// 返回查询得到的记录数量
	return
}

// InitDB 函数用于初始化数据库连接
// 根据配置文件中指定的数据库类型，创建对应类型的数据库连接
// 支持多种数据库类型：SQLite、MSSQL、MySQL、PostgreSQL
// 如果未指定数据库类型，默认使用SQLite
// @return error 初始化数据库连接时可能返回的错误信息
func InitDB() (err error) {
	// 根据配置的数据库类型选择对应的数据库驱动
	dbType := strings.ToLower(config.C.Database.Type)
	dsn := config.C.Database.DSN
	switch dbType {
	case "sqlite":
		config.DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{
			PrepareStmt: true, // precompile SQL
		})
	case "mysql":
		// use MySQL
		config.DB, err = gorm.Open(mysql.Open(dsn), &gorm.Config{
			PrepareStmt: true, // precompile SQL
		})
	case "postgres":
		// use PostgreSQL
		config.DB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
			PrepareStmt: true, // precompile SQL
		})
	default:
		// use SQLite as default
		config.DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{
			PrepareStmt: true, // precompile SQL
		})
	}
	return err
}

func CloseDB() error {
	sqlDB, err := config.DB.DB()
	if err != nil {
		return err
	}
	err = sqlDB.Close()
	return err
}

func RegisterTables() {
	db := config.DB
	err := db.AutoMigrate(
		model.Account{},
		model.Channel{},
		model.File{},
		model.FileChunk{},
		model.TempChunk{},
		model.Setting{},
	)
	if err != nil {
		logger.SysErrorF("register table failed: %v", err)
		os.Exit(0)
	}
	seedAccount()
	backfillFileChannels()
	logger.SysLog("register table success")
}

// seedAccount 首次启动时创建初始账户：用户名默认 admin，未在配置文件（auth.password）或 -P/AUTH_PASSWORD 中指定密码时
// 随机生成并在控制台/日志中打印一次。
//
// 账户已存在时同样会检查配置：显式配置的密码与数据库不一致时，以配置为准同步过去（并让旧令牌失效），
// 这样从旧版本升级、忘记密码或数据库中残留了一个未知密码的账户时，仍可用启动配置中的密码登录；
// 未配置密码（留空）时完全以数据库为准，在「账户管理」中修改过的密码不会被覆盖。
func seedAccount() {
	username, generatedPassword, created, err := service.ServiceGroupApp.AccountServiceGroup.
		EnsureInitialAccount(config.C.Auth.User, config.C.Auth.Password)
	if err != nil {
		logger.SysErrorF("seed account failed: %v", err)
		return
	}
	if !created {
		syncConfiguredPassword()
		return
	}
	if generatedPassword == "" {
		logger.SysLogF("initial account %q created from startup flags", username)
		return
	}
	// 首次运行随机生成的密码只打印这一次，登录后请在「账户管理」中修改
	logger.SysLog("========================================================")
	logger.SysLog("首次启动已自动创建初始账户，请登录后尽快修改密码")
	logger.SysLogF("用户名: %s", username)
	logger.SysLogF("密  码: %s", generatedPassword)
	logger.SysLog("========================================================")
}

// syncConfiguredPassword 账户已存在时，把启动配置中显式指定的密码同步到数据库，
// 避免配置里的密码被数据库中的旧密码「顶掉」而无法登录
func syncConfiguredPassword() {
	changed, err := service.ServiceGroupApp.AccountServiceGroup.SyncConfiguredPassword(config.C.Auth.Password)
	if err != nil {
		logger.SysErrorF("sync configured password failed: %v", err)
		return
	}
	if !changed {
		return
	}
	logger.SysLog("启动配置中的密码与数据库不一致，已按配置同步密码，此前签发的登录令牌全部失效")
}

// backfillFileChannels 为历史文件记录补齐所属频道：
//  1. 有分片的文件采用其分片记录的 channel_id；
//  2. 其余目录/文件沿父目录向下、子节点向上逐轮继承，直到不再变化；
//  3. 最后按频道分组批量写回 files.channel_id。
func backfillFileChannels() {
	var legacy []model.File
	if err := config.DB.Select("id", "parent_id", "channel_id").
		Where("channel_id = 0").
		Find(&legacy).Error; err != nil {
		logger.SysErrorF("query legacy files failed: %v", err)
		return
	}
	if len(legacy) == 0 {
		return
	}

	var all []model.File
	if err := config.DB.Select("id", "parent_id", "channel_id").Find(&all).Error; err != nil {
		logger.SysErrorF("query all files failed: %v", err)
		return
	}

	channelOf := make(map[uuid.UUID]int64, len(all))
	children := make(map[uuid.UUID][]uuid.UUID, len(all))
	for _, file := range all {
		if file.ChannelID != 0 {
			channelOf[file.ID] = file.ChannelID
		}
		if file.ParentID != nil {
			children[*file.ParentID] = append(children[*file.ParentID], file.ID)
		}
	}

	legacyIDs := make(map[uuid.UUID]bool, len(legacy))
	for _, file := range legacy {
		legacyIDs[file.ID] = true
	}

	type chunkOwner struct {
		FileID    uuid.UUID
		ChannelID int64
	}
	var owners []chunkOwner
	if err := config.DB.Model(&model.FileChunk{}).
		Select("file_id, MIN(channel_id) AS channel_id").
		Where("channel_id <> 0").
		Group("file_id").
		Scan(&owners).Error; err != nil {
		logger.SysErrorF("query chunk channel owners failed: %v", err)
	} else {
		for _, owner := range owners {
			if legacyIDs[owner.FileID] && owner.ChannelID != 0 {
				channelOf[owner.FileID] = owner.ChannelID
			}
		}
	}

	for pass := 0; pass < 64; pass++ {
		changed := false
		for _, file := range legacy {
			if channelOf[file.ID] != 0 {
				continue
			}
			if file.ParentID != nil {
				if ch := channelOf[*file.ParentID]; ch != 0 {
					channelOf[file.ID] = ch
					changed = true
					continue
				}
			}
			for _, childID := range children[file.ID] {
				if ch := channelOf[childID]; ch != 0 {
					channelOf[file.ID] = ch
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}

	grouped := make(map[int64][]uuid.UUID)
	for _, file := range legacy {
		if ch := channelOf[file.ID]; ch != 0 {
			grouped[ch] = append(grouped[ch], file.ID)
		}
	}

	for channelID, ids := range grouped {
		if err := config.DB.Model(&model.File{}).
			Where("id IN ?", ids).
			Update("channel_id", channelID).Error; err != nil {
			logger.SysErrorF("backfill channel_id failed (channel=%d): %v", channelID, err)
			continue
		}
		logger.SysLogF("backfill channel_id: %d file(s) -> channel %d", len(ids), channelID)
	}
}
