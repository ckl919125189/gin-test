package main

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"

	mysql "github.com/go-sql-driver/mysql"
)

const (
	defaultMySQLHost     = "home.civil3.xyz"
	defaultMySQLPort     = "3306"
	defaultMySQLUser     = "root"
	defaultMySQLPassword = "Ken@5201314"
	defaultMySQLDatabase = "gin_test"
)

var validDatabaseName = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// MySQLConfig 包含连接 MySQL 和配置连接池所需的参数。
type MySQLConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Database        string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

var (
	dbMu        sync.Mutex
	dbSingleton *sql.DB
)

// GetDB 返回进程内唯一的连接池。首次调用时自动创建数据库和数据表。
func GetDB(ctx context.Context) (*sql.DB, error) {
	dbMu.Lock()
	defer dbMu.Unlock()

	if dbSingleton != nil {
		return dbSingleton, nil
	}

	cfg, err := mysqlConfigFromEnv()
	if err != nil {
		return nil, err
	}

	db, err := openMySQL(ctx, cfg)
	if err != nil {
		return nil, err
	}
	dbSingleton = db
	return dbSingleton, nil
}

// CloseDB 关闭并释放进程级连接池。
func CloseDB() error {
	dbMu.Lock()
	defer dbMu.Unlock()

	if dbSingleton == nil {
		return nil
	}
	err := dbSingleton.Close()
	dbSingleton = nil
	return err
}

func mysqlConfigFromEnv() (MySQLConfig, error) {
	cfg := MySQLConfig{
		Host:            envOrDefault("MYSQL_HOST", defaultMySQLHost),
		Port:            envOrDefault("MYSQL_PORT", defaultMySQLPort),
		User:            envOrDefault("MYSQL_USER", defaultMySQLUser),
		Password:        envOrDefault("MYSQL_PASSWORD", defaultMySQLPassword),
		Database:        envOrDefault("MYSQL_DATABASE", defaultMySQLDatabase),
		MaxOpenConns:    20,
		MaxIdleConns:    10,
		ConnMaxLifetime: 30 * time.Minute,
		ConnMaxIdleTime: 5 * time.Minute,
	}

	var err error
	if cfg.MaxOpenConns, err = positiveIntFromEnv("MYSQL_MAX_OPEN_CONNS", cfg.MaxOpenConns); err != nil {
		return MySQLConfig{}, err
	}
	if cfg.MaxIdleConns, err = positiveIntFromEnv("MYSQL_MAX_IDLE_CONNS", cfg.MaxIdleConns); err != nil {
		return MySQLConfig{}, err
	}
	if cfg.ConnMaxLifetime, err = durationFromEnv("MYSQL_CONN_MAX_LIFETIME", cfg.ConnMaxLifetime); err != nil {
		return MySQLConfig{}, err
	}
	if cfg.ConnMaxIdleTime, err = durationFromEnv("MYSQL_CONN_MAX_IDLE_TIME", cfg.ConnMaxIdleTime); err != nil {
		return MySQLConfig{}, err
	}

	if !validDatabaseName.MatchString(cfg.Database) {
		return MySQLConfig{}, fmt.Errorf("invalid MYSQL_DATABASE %q", cfg.Database)
	}
	if cfg.MaxOpenConns < 1 || cfg.MaxIdleConns < 1 {
		return MySQLConfig{}, fmt.Errorf("MySQL pool sizes must be positive")
	}
	if cfg.MaxIdleConns > cfg.MaxOpenConns {
		cfg.MaxIdleConns = cfg.MaxOpenConns
	}
	if cfg.ConnMaxLifetime <= 0 || cfg.ConnMaxIdleTime <= 0 {
		return MySQLConfig{}, fmt.Errorf("MySQL connection durations must be positive")
	}
	return cfg, nil
}

func openMySQL(ctx context.Context, cfg MySQLConfig) (*sql.DB, error) {
	driverCfg := mysql.NewConfig()
	driverCfg.User = cfg.User
	driverCfg.Passwd = cfg.Password
	driverCfg.Net = "tcp"
	driverCfg.Addr = net.JoinHostPort(cfg.Host, cfg.Port)
	driverCfg.Timeout = 5 * time.Second
	driverCfg.ReadTimeout = 5 * time.Second
	driverCfg.WriteTimeout = 5 * time.Second
	driverCfg.ParseTime = true
	// 更新相同值时也返回匹配行数，避免把成功的 UPDATE 误判为 404。
	driverCfg.ClientFoundRows = true
	driverCfg.Params = map[string]string{"charset": "utf8mb4"}

	adminDB, err := sql.Open("mysql", driverCfg.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("open MySQL admin connection: %w", err)
	}
	adminDB.SetMaxOpenConns(1)
	defer adminDB.Close()

	if err := adminDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ping MySQL server: %w", err)
	}

	createDatabase := fmt.Sprintf(
		"CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci",
		cfg.Database,
	)
	if _, err := adminDB.ExecContext(ctx, createDatabase); err != nil {
		return nil, fmt.Errorf("create database %s: %w", cfg.Database, err)
	}

	driverCfg.DBName = cfg.Database
	db, err := sql.Open("mysql", driverCfg.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("open MySQL connection pool: %w", err)
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping MySQL database %s: %w", cfg.Database, err)
	}
	if err := createUsersTable(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func createUsersTable(ctx context.Context, db *sql.DB) error {
	const query = `
		CREATE TABLE IF NOT EXISTS users (
			id BIGINT NOT NULL AUTO_INCREMENT,
			name VARCHAR(100) NOT NULL,
			email VARCHAR(254) NOT NULL,
			age TINYINT UNSIGNED NOT NULL DEFAULT 0,
			created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
			updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
			PRIMARY KEY (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`
	if _, err := db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create users table: %w", err)
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func positiveIntFromEnv(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return n, nil
}

func durationFromEnv(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return duration, nil
}
