package tables

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	duckdb "github.com/greysquirr3l/gorm-duckdb-driver"
	"gorm.io/gorm"
)

func TestBuildDictionaryWordsInsert(t *testing.T) {
	if dictionaryWordInsertChunkSize != 32 {
		t.Fatalf("dictionary insert chunk size = %d, want 32", dictionaryWordInsertChunkSize)
	}

	words := []DictionaryWord{
		{
			DictionaryWordText:          "O'NEIL",
			RuneglishWordText:           "RUNEGlish",
			RuneWordText:                "rune",
			RuneWordTextNoDoublet:       "rune-no-doublet",
			GemSum:                      123,
			GemSumPrime:                 true,
			GemProduct:                  "456",
			GemProductPrime:             false,
			DictionaryWordLength:        5,
			RuneglishWordLength:         9,
			RuneWordLength:              4,
			DictRuneNoDoubletLength:     3,
			RunePattern:                 "1,2,3",
			RunePatternNoDoubletPattern: "3,2,1",
			RuneDistancePattern:         "0, 1, 2",
			Language:                    "English",
		},
		{DictionaryWordText: "SECOND", Language: "English"},
	}

	query, args := buildDictionaryWordsInsert(words)
	if strings.Count(query, "SELECT ") != len(words) {
		t.Fatalf("query has %d SELECT clauses, want %d: %s", strings.Count(query, "SELECT "), len(words), query)
	}
	if strings.Count(query, "?") != len(words)*16 {
		t.Fatalf("query has %d placeholders, want %d", strings.Count(query, "?"), len(words)*16)
	}
	if len(args) != len(words)*16 {
		t.Fatalf("got %d arguments, want %d", len(args), len(words)*16)
	}
	if !strings.HasPrefix(query, "INSERT INTO dictionary_words (") || !strings.Contains(query, " UNION ALL SELECT ") {
		t.Fatalf("query is not a multi-row INSERT SELECT: %s", query)
	}
	if !strings.Contains(query, `, "language") SELECT `) {
		t.Fatalf("reserved language column is not delimited in insert: %s", query)
	}
	if got := args[0]; got != "O'NEIL" {
		t.Fatalf("first value was not preserved as a bind argument: %v", got)
	}
	wantArgs := []any{
		"O'NEIL", "RUNEGlish", "rune", "rune-no-doublet", int64(123), true, "456", false,
		5, 9, 4, 3, "1,2,3", "3,2,1", "0, 1, 2", "English",
		"SECOND", "", "", "", int64(0), false, "", false, 0, 0, 0, 0, "", "", "", "English",
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("bind arguments = %#v, want %#v", args, wantArgs)
	}

	if query, args := buildDictionaryWordsInsert(nil); query != "" || len(args) != 0 {
		t.Fatalf("empty insert builder returned query %q and %d args", query, len(args))
	}
	if err := AddDictionaryWords(nil, nil); err != nil {
		t.Fatalf("empty insert returned error: %v", err)
	}

	query, args = buildDictionaryWordsInsert(makeDictionaryWordBatch("BULKTEST", dictionaryWordInsertChunkSize))
	if strings.Count(query, "SELECT ") != dictionaryWordInsertChunkSize || len(args) != dictionaryWordInsertChunkSize*16 {
		t.Fatalf("%d-row statement has %d SELECT clauses and %d args", dictionaryWordInsertChunkSize, strings.Count(query, "SELECT "), len(args))
	}
}

func TestAddDictionaryWordsDuckDB(t *testing.T) {
	db := openDisposableDuckDB(t)
	createDictionaryWordsCheckTable(t, db)
	prefix := "BULKTEST"
	words := makeDictionaryWordBatch(prefix, dictionaryWordInsertChunkSize+1)

	if err := AddDictionaryWords(db, words); err != nil {
		t.Fatalf("insert rows across SQL chunks: %v", err)
	}
	var inserted []DictionaryWord
	if err := db.Raw("SELECT * FROM dictionary_words WHERE dict_word LIKE ? ORDER BY dict_word ASC", prefix+"%").Scan(&inserted).Error; err != nil {
		t.Fatalf("query inserted rows: %v", err)
	}
	if len(inserted) != len(words) {
		t.Fatalf("inserted %d rows, want %d", len(inserted), len(words))
	}
	if inserted[0].RuneglishWordText != words[0].RuneglishWordText || inserted[0].GemSum != words[0].GemSum {
		t.Fatalf("inserted row values do not match bound values: got %+v, want %+v", inserted[0], words[0])
	}

	rollbackPrefix := prefix + "ROLLBACK"
	rollbackWords := makeDictionaryWordBatch(rollbackPrefix, dictionaryWordInsertChunkSize+1)
	rollbackWords[len(rollbackWords)-1].DictionaryWordText += "FAIL"
	if err := AddDictionaryWords(db, rollbackWords); err == nil {
		t.Fatal("expected the constraint violation to fail the second SQL statement")
	}
	var rolledBack int64
	if err := db.Raw("SELECT COUNT(*) FROM dictionary_words WHERE dict_word LIKE ?", rollbackPrefix+"%").Scan(&rolledBack).Error; err != nil {
		t.Fatalf("count rolled-back rows: %v", err)
	}
	if rolledBack != 0 {
		t.Fatalf("found %d rows after outer rollback, want 0", rolledBack)
	}
}

func TestAddDictionaryWordsOuterTransactionDuckDB(t *testing.T) {
	db := openDisposableDuckDB(t)
	createDictionaryWordsCheckTable(t, db)
	prefix := "BULKOUTER"

	committedWords := makeDictionaryWordBatch(prefix+"COMMIT", 2)
	if err := db.Session(&gorm.Session{DisableNestedTransaction: true}).Transaction(func(tx *gorm.DB) error {
		if err := AddDictionaryWords(tx, committedWords[:1]); err != nil {
			return err
		}
		return AddDictionaryWords(tx, committedWords[1:])
	}); err != nil {
		t.Fatalf("commit rows from multiple inserts: %v", err)
	}
	defer deleteDictionaryWordBatch(t, db, committedWords)
	var committedCount int64
	if err := db.Raw("SELECT COUNT(*) FROM dictionary_words WHERE dict_word LIKE ?", prefix+"COMMIT%").Scan(&committedCount).Error; err != nil {
		t.Fatalf("count committed rows: %v", err)
	}
	if committedCount != int64(len(committedWords)) {
		t.Fatalf("found %d committed rows, want %d", committedCount, len(committedWords))
	}

	rollbackWords := makeDictionaryWordBatch(prefix+"ROLLBACK", dictionaryWordInsertChunkSize+1)
	rollbackWords[len(rollbackWords)-1].DictionaryWordText += "FAIL"
	err := db.Session(&gorm.Session{DisableNestedTransaction: true}).Transaction(func(tx *gorm.DB) error {
		if err := AddDictionaryWords(tx, rollbackWords[:1]); err != nil {
			return err
		}
		return AddDictionaryWords(tx, rollbackWords[1:])
	})
	if err == nil {
		t.Fatal("expected the constraint violation in the second insert call")
	}
	var rolledBack int64
	if err := db.Raw("SELECT COUNT(*) FROM dictionary_words WHERE dict_word LIKE ?", prefix+"ROLLBACK%").Scan(&rolledBack).Error; err != nil {
		t.Fatalf("count rolled-back rows: %v", err)
	}
	if rolledBack != 0 {
		t.Fatalf("found %d rows after outer rollback, want 0", rolledBack)
	}
}

func openDisposableDuckDB(t *testing.T) *gorm.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "quantix-test.duckdb")
	db, err := gorm.Open(duckdb.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open disposable DuckDB database: %v", err)
	}
	if err := db.AutoMigrate(&DictionaryWord{}); err != nil {
		t.Fatalf("ensure dictionary test schema: %v", err)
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

func createDictionaryWordsCheckTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	if _, err := db.Statement.ConnPool.ExecContext(db.Statement.Context, "DROP TABLE dictionary_words"); err != nil {
		t.Fatalf("drop migrated dictionary table: %v", err)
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
		t.Fatalf("create dictionary table with rollback constraint: %v", err)
	}
}

func makeDictionaryWordBatch(prefix string, count int) []DictionaryWord {
	words := make([]DictionaryWord, count)
	for i := range words {
		words[i] = DictionaryWord{
			DictionaryWordText:          fmt.Sprintf("%s%04d", prefix, i),
			RuneglishWordText:           "TEST-RUNGLISH",
			RuneWordText:                "TEST-RUNE",
			RuneWordTextNoDoublet:       "TEST-RUNE-NO-DOUBLET",
			GemSum:                      int64(i + 1),
			GemSumPrime:                 i%2 == 0,
			GemProduct:                  fmt.Sprint(i + 2),
			GemProductPrime:             i%2 != 0,
			DictionaryWordLength:        8,
			RuneglishWordLength:         13,
			RuneWordLength:              9,
			DictRuneNoDoubletLength:     19,
			RunePattern:                 "1,2,3",
			RunePatternNoDoubletPattern: "3,2,1",
			RuneDistancePattern:         "0, 1, 2",
			Language:                    "English",
		}
	}
	return words
}

func deleteDictionaryWordBatch(t testing.TB, db *gorm.DB, words []DictionaryWord) {
	t.Helper()
	wordTexts := make([]string, len(words))
	for i, word := range words {
		wordTexts[i] = word.DictionaryWordText
	}
	if err := db.Where("dict_word IN ?", wordTexts).Delete(&DictionaryWord{}).Error; err != nil {
		t.Errorf("delete disposable dictionary rows: %v", err)
	}
}
