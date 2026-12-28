package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"quantix-math/pkg/db"
	"quantix-math/pkg/db/tables"

	"github.com/gofiber/fiber/v3"
	"github.com/xuri/excelize/v2"
)

func TestDictionaryHandlersReturnInternalServerErrorOnQueryFailure(t *testing.T) {
	t.Chdir("..")
	t.Setenv("QUANTIX_DB_PATH", filepath.Join(t.TempDir(), "missing-table.duckdb"))
	app := newDictionaryTestApp()

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{
			name:   "filtered words",
			method: http.MethodPost,
			path:   "/dictionary/words",
			body:   `{"filters":[{"field":"dict_word_length","param":4}]}`,
		},
		{
			name:   "anagrams",
			method: http.MethodPost,
			path:   "/dictionary/anagrams",
			body:   `{"word":"TEST","type":"latin"}`,
		},
		{
			name:   "Excel download",
			method: http.MethodGet,
			path:   "/dictionary/words/download?field=dict_word_length&param=4",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, _, body := requestDictionaryEndpoint(t, app, test.method, test.path, test.body)
			if status != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d; body: %s", status, http.StatusInternalServerError, body)
			}
		})
	}
}

func TestDictionaryHandlersReturnEmptyResults(t *testing.T) {
	prepareDictionaryTestDatabase(t, nil)
	app := newDictionaryTestApp()

	status, _, body := requestDictionaryEndpoint(t, app, http.MethodPost, "/dictionary/words", `{"filters":[{"field":"dict_word_length","param":4}]}`)
	if status != http.StatusOK {
		t.Fatalf("dictionary words status = %d, want %d; body: %s", status, http.StatusOK, body)
	}
	var wordsResponse DictionaryWordsByParamResponse
	if err := json.Unmarshal(body, &wordsResponse); err != nil {
		t.Fatalf("decode dictionary words response: %v", err)
	}
	if wordsResponse.Count != 0 {
		t.Fatalf("dictionary word count = %d, want 0", wordsResponse.Count)
	}

	status, _, body = requestDictionaryEndpoint(t, app, http.MethodPost, "/dictionary/anagrams", `{"word":"TEST","type":"latin"}`)
	if status != http.StatusOK {
		t.Fatalf("anagram status = %d, want %d; body: %s", status, http.StatusOK, body)
	}
	var anagramsResponse AnagramResponse
	if err := json.Unmarshal(body, &anagramsResponse); err != nil {
		t.Fatalf("decode anagram response: %v", err)
	}
	if anagramsResponse.Count != 0 {
		t.Fatalf("anagram count = %d, want 0", anagramsResponse.Count)
	}
	if anagramsResponse.Words == nil || len(anagramsResponse.Words) != 0 {
		t.Fatalf("anagram words = %+v, want an empty array", anagramsResponse.Words)
	}

	status, headers, body := requestDictionaryEndpoint(t, app, http.MethodGet, "/dictionary/words/download?field=dict_word_length&param=4", "")
	if status != http.StatusOK {
		t.Fatalf("empty Excel export status = %d, want %d; body: %s", status, http.StatusOK, body)
	}
	if got := headers.Get("Content-Type"); got != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("Excel content type = %q", got)
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("open empty Excel export: %v", err)
	}
	defer func() {
		if err := workbook.Close(); err != nil {
			t.Errorf("close empty Excel export: %v", err)
		}
	}()
	if got, err := workbook.GetCellValue("Words", "A1"); err != nil || got != "Word" {
		t.Fatalf("Excel header A1 = %q, err = %v; want Word", got, err)
	}
}

func TestAnagramHandlerReturnsDictionaryWordsForEachSearchType(t *testing.T) {
	wantWord := tables.DictionaryWord{
		DictionaryWordText:   "silent",
		RuneglishWordText:    "TSETRUN",
		RuneWordText:         "ᛏᛖᛊᛏ",
		GemSum:               42,
		DictionaryWordLength: 6,
		RuneglishWordLength:  7,
		RuneWordLength:       4,
		Language:             "English",
	}
	prepareDictionaryTestDatabase(t, []tables.DictionaryWord{wantWord})
	app := newDictionaryTestApp()

	tests := []struct {
		name         string
		searchType   string
		searchWord   string
		matchedValue string
	}{
		{name: "Latin", searchType: "latin", searchWord: "listen", matchedValue: wantWord.DictionaryWordText},
		{name: "Runeglish", searchType: "runeglish", searchWord: "TESTRUN", matchedValue: wantWord.RuneglishWordText},
		{name: "Rune", searchType: "rune", searchWord: "ᛏᛊᛖᛏ", matchedValue: wantWord.RuneWordText},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := `{"word":"` + test.searchWord + `","type":"` + test.searchType + `"}`
			status, _, responseBody := requestDictionaryEndpoint(t, app, http.MethodPost, "/dictionary/anagrams", body)
			if status != http.StatusOK {
				t.Fatalf("anagram status = %d, want %d; body: %s", status, http.StatusOK, responseBody)
			}

			var response AnagramResponse
			if err := json.Unmarshal(responseBody, &response); err != nil {
				t.Fatalf("decode anagram response: %v", err)
			}
			if response.Count != 1 {
				t.Fatalf("anagram count = %d, want 1", response.Count)
			}
			if len(response.Anagrams) != 1 || response.Anagrams[0] != test.matchedValue {
				t.Fatalf("anagrams = %v, want [%q]", response.Anagrams, test.matchedValue)
			}
			if len(response.Words) != 1 {
				t.Fatalf("dictionary words = %d, want 1", len(response.Words))
			}
			if response.Words[0] != wantWord {
				t.Errorf("dictionary word = %+v, want %+v", response.Words[0], wantWord)
			}
		})
	}
}

func TestDownloadDictionaryWordsExcelIncludesHeadersAndRows(t *testing.T) {
	prepareDictionaryTestDatabase(t, []tables.DictionaryWord{{
		DictionaryWordText:   "TEST",
		RuneglishWordText:    "TESTRUN",
		RuneWordText:         "ᛏᛖᛊᛏ",
		GemSum:               42,
		DictionaryWordLength: 4,
		RuneglishWordLength:  7,
		RuneWordLength:       4,
		Language:             "English",
	}})
	app := newDictionaryTestApp()

	status, _, body := requestDictionaryEndpoint(t, app, http.MethodGet, "/dictionary/words/download?field=dict_word_length&param=4", "")
	if status != http.StatusOK {
		t.Fatalf("Excel export status = %d, want %d; body: %s", status, http.StatusOK, body)
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("open Excel export: %v", err)
	}
	defer func() {
		if err := workbook.Close(); err != nil {
			t.Errorf("close Excel export: %v", err)
		}
	}()

	for cell, want := range map[string]string{
		"A1": "Word",
		"B1": "Runeglish",
		"H1": "Language",
		"A2": "TEST",
		"B2": "TESTRUN",
		"D2": "42",
		"H2": "English",
	} {
		got, err := workbook.GetCellValue("Words", cell)
		if err != nil || got != want {
			t.Errorf("Excel cell %s = %q, err = %v; want %q", cell, got, err, want)
		}
	}
}

func newDictionaryTestApp() *fiber.App {
	app := fiber.New()
	app.Post("/dictionary/words", GetDictionaryWordsByParamHandler)
	app.Post("/dictionary/anagrams", GetAnagramsHandler)
	app.Get("/dictionary/words/download", DownloadDictionaryWordsExcelHandler)
	return app
}

func requestDictionaryEndpoint(t *testing.T, app *fiber.App, method, path, body string) (int, http.Header, []byte) {
	t.Helper()
	var requestBody io.Reader
	if body != "" {
		requestBody = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, requestBody)
	if body != "" {
		request.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	}
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("send %s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s %s response: %v", method, path, err)
	}
	return response.StatusCode, response.Header, responseBody
}

func prepareDictionaryTestDatabase(t *testing.T, words []tables.DictionaryWord) {
	t.Helper()
	t.Chdir("..")
	t.Setenv("QUANTIX_DB_PATH", filepath.Join(t.TempDir(), "dictionary.duckdb"))
	connection, err := db.InitDatabase()
	if err != nil {
		t.Fatalf("initialize temporary dictionary database: %v", err)
	}
	if len(words) > 0 {
		if err := tables.AddDictionaryWords(connection, words); err != nil {
			_ = db.CloseConnection(connection)
			t.Fatalf("seed temporary dictionary database: %v", err)
		}
	}
	if err := db.CloseConnection(connection); err != nil {
		t.Fatalf("close temporary dictionary database: %v", err)
	}
}
