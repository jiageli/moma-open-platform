package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Config struct {
	Addr         string
	Env          string
	DBDriver     string
	DBDSN        string
	SQLitePath   string
	SeedDir      string
	AIBaseURL    string
	AITimeout    time.Duration
	WebRoot      string
	DemoMode     bool
	LLMModel     string
	SecretEncKey string
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadConfig() Config {
	cfg := Config{
		Addr:         envOr("MOMA_ADDR", ":18150"),
		Env:          envOr("MOMA_ENV", "development"),
		DBDriver:     strings.ToLower(strings.TrimSpace(os.Getenv("MOMA_DB_DRIVER"))),
		DBDSN:        strings.TrimSpace(os.Getenv("MOMA_DB_DSN")),
		SQLitePath:   envOr("MOMA_SQLITE_PATH", "data/moma.db"),
		SeedDir:      strings.TrimSpace(os.Getenv("MOMA_SEED_DIR")),
		AIBaseURL:    strings.TrimRight(envOr("MOMA_AI_BASE_URL", "http://127.0.0.1:18151"), "/"),
		WebRoot:      strings.TrimSpace(os.Getenv("MOMA_WEB_ROOT")),
		LLMModel:     envOr("MOMA_LLM_MODEL", "deepseek-v4.1-flash"),
		SecretEncKey: os.Getenv("MOMA_SECRET_ENC_KEY"),
	}
	timeout := 30000
	if raw := strings.TrimSpace(os.Getenv("MOMA_AI_TIMEOUT_MS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			timeout = n
		}
	}
	cfg.AITimeout = time.Duration(timeout) * time.Millisecond
	demo := true
	if raw := strings.TrimSpace(os.Getenv("MOMA_DEMO_MODE")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			demo = b
		}
	}
	cfg.DemoMode = demo
	if cfg.DBDriver == "" {
		cfg.DBDriver = detectDBDriver(cfg.DBDSN)
	}
	return cfg
}

func detectDBDriver(dsn string) string {
	if dsn == "" {
		return "sqlite"
	}
	lower := strings.ToLower(dsn)
	if strings.HasPrefix(lower, "file:") || strings.HasSuffix(lower, ".db") || strings.HasPrefix(lower, "sqlite") {
		return "sqlite"
	}
	if strings.Contains(lower, "mysql") || strings.Contains(lower, "@tcp(") || strings.Contains(lower, "@unix(") {
		return "mysql"
	}
	return "sqlite"
}

func openDB(cfg Config) (*gorm.DB, error) {
	driver := cfg.DBDriver
	if driver == "" {
		driver = detectDBDriver(cfg.DBDSN)
	}
	var dialector gorm.Dialector
	switch driver {
	case "mysql", "mariadb":
		if cfg.DBDSN == "" {
			return nil, fmt.Errorf("MOMA_DB_DSN 未配置，无法连接 MySQL")
		}
		dialector = mysql.Open(cfg.DBDSN)
	case "sqlite", "sqlite3":
		dsn := cfg.DBDSN
		if dsn == "" {
			path := cfg.SQLitePath
			if path == "" {
				path = "data/moma.db"
			}
			if !strings.HasPrefix(path, "file:") {
				if dir := filepath.Dir(path); dir != "." && dir != "" {
					_ = os.MkdirAll(dir, 0o755)
				}
				dsn = "file:" + path + "?cache=shared"
			} else {
				dsn = path
			}
		}
		dialector = sqlite.Open(dsn)
	default:
		return nil, fmt.Errorf("不支持的数据库驱动: %s", driver)
	}
	db, err := gorm.Open(dialector, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, fmt.Errorf("数据库连接失败: %w", err)
	}
	sqlDB, err := db.DB()
	if err == nil {
		sqlDB.SetMaxOpenConns(20)
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetConnMaxLifetime(30 * time.Minute)
		if err := sqlDB.Ping(); err != nil {
			return nil, fmt.Errorf("数据库不可用: %w", err)
		}
	}
	return db, nil
}

func migrate(db *gorm.DB) error {
	return db.AutoMigrate(allModels()...)
}
