package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	duckdb "github.com/greysquirr3l/gorm-duckdb-driver"
	"gorm.io/gorm"

	"quantix-math/pkg/db/tables"
)

func TestProcessFileIncludesFinalLineWithoutNewline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "words.txt")
	if err := os.WriteFile(path, []byte("first\nsecond"), 0600); err != nil {
		t.Fatalf("write input file: %v", err)
	}

	words := make(map[string]bool)
	if err := processFile(path, words); err != nil {
		t.Fatalf("process input file: %v", err)
	}
	if len(words) != 2 || !words["first"] || !words["second"] {
		t.Fatalf("got words %#v, want first and second", words)
	}
}

func TestProcessFileReturnsOpenError(t *testing.T) {
	words := make(map[string]bool)
	err := processFile(filepath.Join(t.TempDir(), "missing.txt"), words)
	if err == nil {
		t.Fatal("expected an error for a missing input file")
	}
}

func TestFlushDictionaryWordsCommitsFullAndPartialBatches(t *testing.T) {
	db := openDisposableLoaderDB(t)

	fullBatch := makeLoaderTestWords("FULL", dictionaryImportBatchSize)
	committed, err := flushDictionaryWords(db, fullBatch)
	if err != nil {
		t.Fatalf("flush full batch: %v", err)
	}
	if committed != len(fullBatch) {
		t.Fatalf("full batch reported %d committed rows, want %d", committed, len(fullBatch))
	}

	partialBatch := makeLoaderTestWords("PARTIAL", 17)
	committed, err = flushDictionaryWords(db, partialBatch)
	if err != nil {
		t.Fatalf("flush final partial batch: %v", err)
	}
	if committed != len(partialBatch) {
		t.Fatalf("partial batch reported %d committed rows, want %d", committed, len(partialBatch))
	}

	if got, want := countLoaderTestWords(t, db, "%"), int64(len(fullBatch)+len(partialBatch)); got != want {
		t.Fatalf("found %d committed rows, want %d", got, want)
	}
}

func TestFlushDictionaryWordsFailurePreservesEarlierCommit(t *testing.T) {
	db := openDisposableLoaderDB(t)

	earlierBatch := makeLoaderTestWords("EARLIER", dictionaryImportBatchSize)
	committed, err := flushDictionaryWords(db, earlierBatch)
	if err != nil {
		t.Fatalf("flush earlier batch: %v", err)
	}
	if committed != len(earlierBatch) {
		t.Fatalf("earlier batch reported %d committed rows, want %d", committed, len(earlierBatch))
	}

	failedBatch := makeLoaderTestWords("LATER", 33)
	failedBatch[len(failedBatch)-1].DictionaryWordText += "FAIL"
	committed, err = flushDictionaryWords(db, failedBatch)
	if err == nil {
		t.Fatal("expected the batch constraint violation to fail")
	}
	if committed != 0 {
		t.Fatalf("failed batch reported %d committed rows, want 0", committed)
	}

	if got, want := countLoaderTestWords(t, db, "EARLIER%"), int64(len(earlierBatch)); got != want {
		t.Fatalf("found %d rows from earlier committed batch, want %d", got, want)
	}
	if got := countLoaderTestWords(t, db, "LATER%"); got != 0 {
		t.Fatalf("found %d rows from failed batch, want 0", got)
	}
}

func openDisposableLoaderDB(t *testing.T) *gorm.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "loader-test.duckdb")
	db, err := gorm.Open(duckdb.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open disposable DuckDB database: %v", err)
	}
	const schema = `CREATE TABLE dictionary_words (
		dict_word VARCHAR,
		dict_runeglish VARCHAR,
		dict_rune VARCHAR,
		dict_rune_no_doublet VARCHAR,
		gem_sum BIGINT,
		gem_sum_prime BOOLEAN,
		gem_product VARCHAR,
		gem_product_prime BOOLEAN,
		dict_word_length INTEGER,
		dict_runeglish_length INTEGER,
		dict_rune_length INTEGER,
		dict_rune_no_doublet_length INTEGER,
		rune_pattern VARCHAR,
		rune_pattern_no_doublet VARCHAR,
		rune_distance_pattern VARCHAR,
		"language" VARCHAR,
		CHECK (dict_word NOT LIKE '%FAIL%')
	)`
	if _, err := db.Statement.ConnPool.ExecContext(db.Statement.Context, schema); err != nil {
		t.Fatalf("create disposable dictionary table: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get disposable DuckDB connection: %v", err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("close disposable DuckDB connection: %v", err)
		}
	})
	return db
}

func makeLoaderTestWords(prefix string, count int) []tables.DictionaryWord {
	words := make([]tables.DictionaryWord, count)
	for i := range words {
		words[i] = tables.DictionaryWord{
			DictionaryWordText: fmt.Sprintf("%s%04d", prefix, i),
			Language:           "English",
		}
	}
	return words
}

func countLoaderTestWords(t *testing.T, db *gorm.DB, pattern string) int64 {
	t.Helper()
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM dictionary_words WHERE dict_word LIKE ?", pattern).Scan(&count).Error; err != nil {
		t.Fatalf("count dictionary rows: %v", err)
	}
	return count
}
