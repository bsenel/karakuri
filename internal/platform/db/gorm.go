package db

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open(driver, dsn string) (*gorm.DB, error) {
	var dialector gorm.Dialector
	switch driver {
	case "sqlite":
		dialector = sqliteDialector(dsn)
	case "postgres":
		dialector = postgresDialector(dsn)
	case "mysql":
		return nil, fmt.Errorf("mysql: %w", errNotImpl)
	default:
		return nil, fmt.Errorf("unknown driver: %s", driver)
	}
	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		// SQLite allows one writer and its busy handler polls without
		// fairness, so with several connections a queued writer can starve
		// past the timeout. One connection queues writers in the pool, in
		// order (EB-010).
		sqlDB, err := db.DB()
		if err != nil {
			return nil, err
		}
		sqlDB.SetMaxOpenConns(1)
	}
	return db, nil
}

var errNotImpl = fmt.Errorf("not implemented")
