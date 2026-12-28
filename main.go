package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/initialize"
	"github.com/irorikon/cloudgram-go/logger"
)

// 命令行参数目标变量：默认值为内置默认配置，显式传入时覆盖配置文件中的对应字段
var (
	configPath     string
	listen         string
	authUser       string
	authPassword   string
	telegramToken  string
	dbType         string
	dsn            string
	logPath        string
	jwtSecret      string
	jwtExpiresTime string
	debug          bool
	printVersion   bool
)

func init() {
	defaults := config.DefaultConfig()
	flag.StringVar(&configPath, "f", "", "YAML config file path (default "+config.DefaultConfigFile+", created with built-in defaults when missing)")
	flag.StringVar(&configPath, "config", "", "YAML config file path (default "+config.DefaultConfigFile+", created with built-in defaults when missing)")
	flag.StringVar(&listen, "listen", defaults.Server.Listen, "Listen address")
	flag.StringVar(&listen, "L", defaults.Server.Listen, "Listen address")
	flag.StringVar(&authUser, "user", defaults.Auth.User, "Initial account username (only used on first run)")
	flag.StringVar(&authUser, "U", defaults.Auth.User, "Initial account username (only used on first run)")
	flag.StringVar(&authPassword, "password", defaults.Auth.Password, "Initial account password (random and printed on first run when empty; when set, it is synced to the database on every start)")
	flag.StringVar(&authPassword, "P", defaults.Auth.Password, "Initial account password (random and printed on first run when empty; when set, it is synced to the database on every start)")
	flag.StringVar(&telegramToken, "token", defaults.Telegram.BotToken, "Telegram bot token")
	flag.StringVar(&telegramToken, "T", defaults.Telegram.BotToken, "Telegram bot token")
	flag.StringVar(&dbType, "type", defaults.Database.Type, "Database type (sqlite, mysql, postgres)")
	flag.StringVar(&dsn, "dsn", defaults.Database.DSN, "Database connection string")
	flag.StringVar(&logPath, "log", defaults.Log.Path, "Log file path")
	flag.StringVar(&jwtSecret, "jwt-secret", defaults.JWT.Secret, "JWT secret key (leave empty to auto-generate a random secret stored in the database; set >= 32 random chars to pin it)")
	flag.StringVar(&jwtExpiresTime, "jwt-expires-time", defaults.JWT.ExpiresTime, "JWT expires time (e.g., 24h, 30m)")
	flag.BoolVar(&debug, "debug", defaults.Server.Debug, "Enable debug mode")
	flag.BoolVar(&debug, "d", defaults.Server.Debug, "Enable debug mode")
	flag.BoolVar(&printVersion, "version", false, "Print version and exit")
	flag.BoolVar(&printVersion, "v", false, "Print version and exit")
	flag.Usage = usage
}

var usageStr = `
Usage: cloudgram-go [option]
Optional parameters:
    -f,   --config                   YAML config file path (default ./config.yaml, created with built-in defaults when missing)
    -L,   --listen                   Listen address (default :5244)
    -U,   --user                     Initial account username (default admin, only used on first run)
    -P,   --password                 Initial account password (random and printed on first run when empty; when set, it is synced to the database on every start)
    -T,   --token                    Telegram bot token
          --type                     Database type (sqlite, mysql, postgres, default sqlite)
          --dsn                      Database connection string (default file:./cloudgram.db?cache=shared&mode=rwc)
          --log                      Log file path
          --jwt-secret               JWT secret key (default: auto-generated random secret stored in the database; set >= 32 random chars to pin it)
          --jwt-expires-time         JWT expires time (default 24h)
    -d,   --debug                    Enable debug mode
    -v,   --version                  Show software version
    -h,   --help                     Show help message

Priority: explicit command-line options > YAML config file > built-in defaults.
Run once without -f to generate a documented config.yaml with built-in defaults.
`

func usage() {
	fmt.Println(usageStr)
	os.Exit(0)
}

// loadConfig 加载配置：
//   - 通过 -f/--config 指定了路径：加载该 YAML 文件，文件不存在或解析失败则报错；
//   - 未指定路径：使用默认 config.yaml，不存在时使用内置默认配置生成后再加载。
func loadConfig(path string) (cfg *config.Config, created bool, err error) {
	if path != "" {
		cfg, err := config.Load(path)
		return cfg, false, err
	}
	return config.LoadOrCreate(config.DefaultConfigFile)
}

// applyFlagOverrides 用显式传入的命令行参数覆盖配置文件中的对应字段。
// 通过 flag.Visit 判断某个参数是否显式出现，未出现则保留配置文件（或默认值）中的值
func applyFlagOverrides(cfg *config.Config) {
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "L", "listen":
			cfg.Server.Listen = listen
		case "U", "user":
			cfg.Auth.User = authUser
		case "P", "password":
			cfg.Auth.Password = authPassword
		case "T", "token":
			cfg.Telegram.BotToken = telegramToken
		case "type":
			cfg.Database.Type = dbType
		case "dsn":
			cfg.Database.DSN = dsn
		case "log":
			cfg.Log.Path = logPath
		case "jwt-secret":
			cfg.JWT.Secret = jwtSecret
		case "jwt-expires-time":
			cfg.JWT.ExpiresTime = jwtExpiresTime
		case "d", "debug":
			cfg.Server.Debug = debug
		}
	})
}

func main() {
	// 解析命令行参数
	flag.Parse()

	// 打印版本信息并退出
	if printVersion {
		fmt.Printf("cloudgram-go version %s\n", config.Version)
		os.Exit(0)
	}

	// 加载配置文件（未指定 -f 且默认配置不存在时，使用内置默认配置生成 YAML 配置文件）
	cfg, created, err := loadConfig(configPath)
	if err != nil {
		logger.FatalLogF("Failed to load config: %v", err)
	}
	// 显式传入的命令行参数覆盖配置文件中的同名字段
	applyFlagOverrides(cfg)
	if err := cfg.Validate(); err != nil {
		logger.FatalLogF("Invalid config: %v", err)
	}
	config.C = cfg

	// 初始化日志
	logger.SetupGinLog()
	if config.C.Server.Debug {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}
	if created {
		logger.SysLogF("未找到配置文件，已使用内置默认配置生成: %s（可按需修改后重启，或通过 -f 指定其他配置文件）", config.DefaultConfigFile)
	}
	logger.SysLogF("CloudGram-GO %v started", config.Version)

	// 初始化运行期依赖（JWT 缓存、Telegram Bot）
	if err := initialize.OtherInit(); err != nil {
		logger.FatalLogF("Failed to initialize: %v", err)
	}

	// 初始化数据库
	if err := initialize.InitDB(); err != nil {
		logger.FatalLogF("Failed to initialize database: %v", err)
	}
	defer func() {
		err := initialize.CloseDB()
		if err != nil {
			logger.FatalLog(err)
		}
	}()

	if config.DB != nil {
		// 初始化表数据
		initialize.RegisterTables()
		// 保证 JWT 使用强密钥：未配置/弱密钥时改用保存在数据库中的随机密钥
		if err := initialize.EnsureJWTSecret(); err != nil {
			logger.FatalLogF("Failed to initialize JWT secret: %v", err)
		}
	}

	// 启动服务器
	initialize.RunServer()
}
