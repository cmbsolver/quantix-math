package db

import (
	"fmt"
	"quantix-math/pkg/config"
	"quantix-math/pkg/db/tables"

	iris "github.com/caretdev/gorm-iris"
	"gorm.io/gorm"
)

func InitDatabase() (*gorm.DB, error) {
	conn, err := InitConnection()
	if err != nil {
		return nil, err
	}

	if err := conn.AutoMigrate(&tables.DictionaryWord{}); err != nil {
		_ = CloseConnection(conn)
		return nil, fmt.Errorf("migrate IRIS schema: %w", err)
	}

	return conn, nil
}

func InitConnection() (*gorm.DB, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, fmt.Errorf("error loading config: %w", err)
	}

	dsn, err := cfg.IRISDSN()
	if err != nil {
		return nil, err
	}

	db, err := gorm.Open(iris.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open IRIS connection: %w", err)
	}

	return db, nil
}

// CloseConnection closes the database connection
func CloseConnection(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("error getting database instance: %v", err)
	}
	return sqlDB.Close()
}
