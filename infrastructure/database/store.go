package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type mysqlDriverLogger struct{}

// 驱动原文可能含有服务端返回的数据，只记录可安全定位问题的类型或错误号。
func (mysqlDriverLogger) Print(values ...any) {
	log := slog.With("component", "database", "stage", "driver")
	for _, value := range values {
		switch err := value.(type) {
		case *driver.MySQLError:
			if err != nil {
				log = log.With("mysql_code", err.Number)
			}
		case error:
			log = log.With("error_type", fmt.Sprintf("%T", err))
		}
	}
	log.Error("MySQL driver reported a connection error")
}

// openMySQL 连接已存在的数据库；连接成功后由 Open 按项目统一模型清单执行迁移。
func openMySQL(ctx context.Context, dsn string, businessNow func() time.Time) (*gorm.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("MySQL DSN is required")
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		return nil, errors.New("invalid MySQL DSN")
	}
	if cfg.DBName == "" {
		return nil, errors.New("MySQL DSN must include a database name")
	}
	cfg.ParseTime = true
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 3*time.Second, 3*time.Second, 3*time.Second
	cfg.Logger = mysqlDriverLogger{}
	connector, err := driver.NewConnector(cfg)
	if err != nil {
		return nil, errors.New("invalid MySQL DSN")
	}
	pool := sql.OpenDB(connector)
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSNConfig:                 cfg,
		Conn:                      pool,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		Logger:                 logger.Default.LogMode(logger.Silent),
		DisableAutomaticPing:   true,
		NowFunc:                businessNow,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		pool.Close()
		return nil, errors.New("open MySQL failed")
	}
	pool.SetMaxOpenConns(8)
	pool.SetMaxIdleConns(4)
	pool.SetConnMaxLifetime(15 * time.Minute)
	if err = pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, errors.New("connect MySQL failed")
	}
	return db, nil
}
