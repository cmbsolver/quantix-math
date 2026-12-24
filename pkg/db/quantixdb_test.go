package db

import (
	"path/filepath"
	"testing"

	duckdb "github.com/greysquirr3l/gorm-duckdb-driver"
	"gorm.io/gorm"
	"quantix-math/pkg/db/tables"
)

func TestDuckDBCallbacksBuildModelQueries(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "queries.duckdb")
	db, err := gorm.Open(duckdb.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open DuckDB: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	if err := configureDuckDBCallbacks(db); err != nil {
		t.Fatalf("configure DuckDB callbacks: %v", err)
	}
	if err := db.AutoMigrate(&tables.DictionaryWord{}); err != nil {
		t.Fatalf("migrate DuckDB schema: %v", err)
	}
	if _, err := db.Statement.ConnPool.ExecContext(db.Statement.Context, "INSERT INTO dictionary_words (dict_word) VALUES (?)", "CALLBACKTEST"); err != nil {
		t.Fatalf("insert test row: %v", err)
	}

	var count int64
	if err := db.Model(&tables.DictionaryWord{}).Where("dict_word = ?", "CALLBACKTEST").Count(&count).Error; err != nil {
		t.Fatalf("count matching rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}

	var words []tables.DictionaryWord
	if err := db.Model(&tables.DictionaryWord{}).Where("dict_word = ?", "CALLBACKTEST").Find(&words).Error; err != nil {
		t.Fatalf("find matching rows: %v", err)
	}
	if len(words) != 1 || words[0].DictionaryWordText != "CALLBACKTEST" {
		t.Fatalf("query result = %+v, want the inserted row", words)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get SQL database: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close DuckDB: %v", err)
	}

	reopened, err := gorm.Open(duckdb.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("reopen DuckDB: %v", err)
	}
	reopenedSQLDB, err := reopened.DB()
	if err != nil {
		t.Fatalf("get reopened SQL database: %v", err)
	}
	t.Cleanup(func() {
		if err := reopenedSQLDB.Close(); err != nil {
			t.Errorf("close reopened DuckDB: %v", err)
		}
	})
	if err := configureDuckDBCallbacks(reopened); err != nil {
		t.Fatalf("configure reopened DuckDB callbacks: %v", err)
	}
	var persistedCount int64
	if err := reopened.Model(&tables.DictionaryWord{}).Where("dict_word = ?", "CALLBACKTEST").Count(&persistedCount).Error; err != nil {
		t.Fatalf("count persisted row after reopening: %v", err)
	}
	if persistedCount != 1 {
		t.Fatalf("persisted count = %d, want 1", persistedCount)
	}
}
