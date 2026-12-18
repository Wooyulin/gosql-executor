package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"sql-executor/config"
	"strings"
)

type Database interface {
	Connect() error
	Close() error
	Type() string
	GetConfig() *config.DatabaseConfig
	SanitizedDSN() string
	Execute(query string) (*sql.Rows, error)
	ExecuteContext(ctx context.Context, query string) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string) (sql.Result, error)
}

type BaseDatabase struct {
	DB     *sql.DB
	Config *config.DatabaseConfig
}

func (b *BaseDatabase) Type() string {
	return strings.ToLower(b.Config.Type)
}

func (b *BaseDatabase) GetConfig() *config.DatabaseConfig {
	return b.Config
}

// SanitizedDSN returns the DSN with placeholders substituted and passwords masked.
func (b *BaseDatabase) SanitizedDSN() string {
	dsn := b.Config.DSN
	dsn = strings.ReplaceAll(dsn, "{username}", b.Config.Username)
	dsn = strings.ReplaceAll(dsn, "{password}", "****")
	if b.Config.Password != "" {
		dsn = strings.ReplaceAll(dsn, url.QueryEscape(b.Config.Password), "****")
		dsn = strings.ReplaceAll(dsn, b.Config.Password, "****")
	}
	return dsn
}

func (b *BaseDatabase) ExecuteContext(ctx context.Context, query string) (*sql.Rows, error) {
	return b.DB.QueryContext(ctx, query)
}

func (b *BaseDatabase) ExecContext(ctx context.Context, query string) (sql.Result, error) {
	return b.DB.ExecContext(ctx, query)
}

// 处理 DSN 字符串，替换用户名和密码
func (b *BaseDatabase) GetDSN() string {
	var username, password string

	switch b.Config.Type {
	case "oracle":
		username = url.QueryEscape(b.Config.Username)
		password = url.QueryEscape(b.Config.Password)
	default:
		username = b.Config.Username
		password = b.Config.Password
	}

	dsn := b.Config.DSN
	dsn = strings.ReplaceAll(dsn, "{username}", username)
	dsn = strings.ReplaceAll(dsn, "{password}", password)

	return dsn
}

func NewDatabase(cfg *config.DatabaseConfig) (Database, error) {
	switch strings.ToLower(cfg.Type) {
	case "mysql":
		return NewMySQLDatabase(cfg), nil
	case "oracle":
		return NewOracleDatabase(cfg), nil
	case "pgsql":
		return NewPostgresDatabase(cfg), nil
	default:
		return nil, fmt.Errorf("unsupported database type: %s", cfg.Type)
	}
}
