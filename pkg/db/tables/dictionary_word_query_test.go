package tables

import "testing"

func TestDictionaryWordLookupsReturnQueryErrors(t *testing.T) {
	db := openDisposableDuckDB(t)
	if _, err := db.Statement.ConnPool.ExecContext(db.Statement.Context, "DROP TABLE dictionary_words"); err != nil {
		t.Fatalf("drop dictionary test table: %v", err)
	}

	words, err := GetDictionaryWordsByFilters(db, map[string]int{"dict_word_length": 4})
	if err == nil {
		t.Fatal("dictionary filter lookup returned no error for a missing table")
	}
	if words != nil {
		t.Fatalf("dictionary filter lookup returned partial results after error: %+v", words)
	}

	anagrams, err := GetAnagrams(db, "TEST", "latin")
	if err == nil {
		t.Fatal("anagram lookup returned no error for a missing table")
	}
	if anagrams != nil {
		t.Fatalf("anagram lookup returned partial results after error: %+v", anagrams)
	}
}

func TestDictionaryWordLookupsReturnEmptyResults(t *testing.T) {
	db := openDisposableDuckDB(t)

	words, err := GetDictionaryWordsByFilters(db, map[string]int{"dict_word_length": 4})
	if err != nil {
		t.Fatalf("dictionary filter lookup for empty table: %v", err)
	}
	if len(words) != 0 {
		t.Fatalf("dictionary filter lookup returned %d rows, want 0", len(words))
	}

	anagrams, err := GetAnagrams(db, "TEST", "latin")
	if err != nil {
		t.Fatalf("anagram lookup for empty table: %v", err)
	}
	if len(anagrams) != 0 {
		t.Fatalf("anagram lookup returned %d rows, want 0", len(anagrams))
	}
}
