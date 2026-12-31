package db

import (
	"fmt"
	"os"
	"path/filepath"
	"quantix-math/pkg/config"
	"quantix-math/pkg/db/tables"

	duckdb "github.com/greysquirr3l/gorm-duckdb-driver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func InitDatabase() (*gorm.DB, error) {
	conn, err := InitConnection()
	if err != nil {
		return nil, err
	}

	if err := conn.AutoMigrate(&tables.DictionaryWord{}); err != nil {
		_ = CloseConnection(conn)
		return nil, fmt.Errorf("migrate DuckDB schema: %w", err)
	}

	return conn, nil
}

func InitConnection() (*gorm.DB, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, fmt.Errorf("error loading config: %w", err)
	}
	return OpenConnection(cfg.DBPath)
}

func OpenConnection(dbPath string) (*gorm.DB, error) {
	if dbPath == "" {
		return nil, fmt.Errorf("database path is empty; set QUANTIX_DB_PATH or db_path in settings/appsettings.json")
	}
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	db, err := gorm.Open(duckdb.Open(dbPath), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open DuckDB database: %w", err)
	}
	if err := configureDuckDBCallbacks(db); err != nil {
		_ = CloseConnection(db)
		return nil, fmt.Errorf("configure DuckDB query callbacks: %w", err)
	}

	return db, nil
}

func configureDuckDBCallbacks(db *gorm.DB) error {
	if err := db.Callback().Query().Before("gorm:query").Register("quantix:duckdb_from_clause", ensureDuckDBFromClause); err != nil {
		return err
	}
	return db.Callback().Row().Before("gorm:row").Register("quantix:duckdb_row_from_clause", ensureDuckDBFromClause)
}

func ensureDuckDBFromClause(tx *gorm.DB) {
	if tx.Statement.Schema == nil {
		return
	}
	if tx.Statement.Table == "" {
		tx.Statement.Table = tx.Statement.Schema.Table
	}
	tx.Statement.AddClauseIfNotExists(clause.From{Tables: []clause.Table{{Name: tx.Statement.Table}}})
}

// CloseConnection closes the database connection
func CloseConnection(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("error getting database instance: %v", err)
	}
	return sqlDB.Close()
}
