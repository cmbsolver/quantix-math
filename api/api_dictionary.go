package api

import (
	"fmt"
	"log"

	"quantix-math/pkg/db"
	"quantix-math/pkg/db/tables"

	"github.com/gofiber/fiber/v3"
	"github.com/xuri/excelize/v2"
)

type DictionarySearchRequest struct {
	Filters []struct {
		Field string `json:"field"`
		Param int    `json:"param"`
	} `json:"filters"`
}

type DictionaryWordsByParamRequest struct {
	Filters []struct {
		Field string `json:"field"`
		Param int    `json:"param"`
	} `json:"filters"`
}

type DictionaryWordsByParamResponse struct {
	Words []tables.DictionaryWord `json:"words"`
	Count int                     `json:"count"`
}

// GetDictionaryWordsByParamHandler handles the dictionary words search request
// @Summary Search for dictionary words
// @Description Returns a list of dictionary words based on the provided filters
// @Tags Dictionary
// @Accept  json
// @Produce  json
// @Param   request  body      DictionaryWordsByParamRequest  true  "Search Request"
// @Success 200      {object}  DictionaryWordsByParamResponse
// @Failure 400      {string}  string "Invalid request body or filters"
// @Failure 500      {string}  string "Internal server error"
// @Router /api/dictionary/words [post]
func GetDictionaryWordsByParamHandler(c fiber.Ctx) error {
	var req DictionaryWordsByParamRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("Invalid request body")
	}

	if len(req.Filters) == 0 {
		return c.Status(fiber.StatusBadRequest).SendString("at least one filter is required")
	}

	// IMPORTANT: whitelist DB columns to avoid SQL injection via `field`
	allowedFields := map[string]bool{
		"dict_rune_length":      true,
		"dict_runeglish_length": true,
		"dict_word_length":      true,
		"gem_sum":               true,
	}

	filterMap := make(map[string]int)
	for _, f := range req.Filters {
		if !allowedFields[f.Field] {
			return c.Status(fiber.StatusBadRequest).SendString(fmt.Sprintf("invalid field: %s", f.Field))
		}
		if f.Param <= 0 {
			return c.Status(fiber.StatusBadRequest).SendString("params must be positive integers")
		}
		filterMap[f.Field] = f.Param
	}

	conn, err := db.InitConnection()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("failed to connect to database")
	}
	defer func() {
		if err := db.CloseConnection(conn); err != nil {
			log.Printf("close dictionary database connection: %v", err)
		}
	}()

	words, err := tables.GetDictionaryWordsByFilters(conn, filterMap)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("failed to query dictionary")
	}

	return c.JSON(DictionaryWordsByParamResponse{
		Words: words,
		Count: len(words),
	})
}

// DownloadDictionaryWordsExcelHandler handles the request to download dictionary words as Excel
// @Summary Download dictionary words as Excel
// @Description Generates and returns an Excel file containing dictionary words based on filters
// @Tags Dictionary
// @Produce  application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param   field  query     []string  true  "Filter fields (e.g., dict_word_length, gem_sum)"
// @Param   param  query     []int     true  "Filter values"
// @Success 200    {file}    binary
// @Failure 400    {string}  string "Invalid or mismatched parameters"
// @Failure 500    {string}  string "Internal server error"
// @Router /api/dictionary/words/download [get]
func DownloadDictionaryWordsExcelHandler(c fiber.Ctx) error {
	queryArgs := c.RequestCtx().QueryArgs()
	fieldArgs := queryArgs.PeekMulti("field")
	paramArgs := queryArgs.PeekMulti("param")

	if len(fieldArgs) == 0 || len(fieldArgs) != len(paramArgs) {
		return c.Status(fiber.StatusBadRequest).SendString("Invalid or mismatched parameters")
	}

	allowedFields := map[string]bool{
		"dict_rune_length":      true,
		"dict_runeglish_length": true,
		"dict_word_length":      true,
		"gem_sum":               true,
	}

	filterMap := make(map[string]int)
	for i := range fieldArgs {
		field := string(fieldArgs[i])
		if !allowedFields[field] {
			return c.Status(fiber.StatusBadRequest).SendString("Invalid field: " + field)
		}
		var p int
		if _, err := fmt.Sscanf(string(paramArgs[i]), "%d", &p); err != nil || p <= 0 {
			return c.Status(fiber.StatusBadRequest).SendString("Invalid param value")
		}
		filterMap[field] = p
	}

	conn, err := db.InitConnection()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("Database connection failed")
	}
	defer func() {
		if err := db.CloseConnection(conn); err != nil {
			log.Printf("close dictionary database connection: %v", err)
		}
	}()

	words, err := tables.GetDictionaryWordsByFilters(conn, filterMap)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("Failed to query dictionary")
	}

	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			log.Printf("close dictionary workbook: %v", err)
		}
	}()

	sheet := "Words"
	index, err := f.NewSheet(sheet)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("Failed to create Excel worksheet")
	}
	if err := f.DeleteSheet("Sheet1"); err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("Failed to prepare Excel workbook")
	}

	// Set Headers
	headers := []string{"Word", "Runeglish", "Rune", "Gem Sum", "Word Len", "Runeglish Len", "Rune Len", "Language"}
	for i, h := range headers {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).SendString("Failed to prepare Excel worksheet")
		}
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			return c.Status(fiber.StatusInternalServerError).SendString("Failed to write Excel worksheet")
		}
	}

	// Set Data
	for i, w := range words {
		row := i + 2
		values := []any{
			w.DictionaryWordText,
			w.RuneglishWordText,
			w.RuneWordText,
			w.GemSum,
			w.DictionaryWordLength,
			w.RuneglishWordLength,
			w.RuneWordLength,
			w.Language,
		}
		for column, value := range values {
			cell, err := excelize.CoordinatesToCellName(column+1, row)
			if err != nil {
				return c.Status(fiber.StatusInternalServerError).SendString("Failed to prepare Excel worksheet")
			}
			if err := f.SetCellValue(sheet, cell, value); err != nil {
				return c.Status(fiber.StatusInternalServerError).SendString("Failed to write Excel worksheet")
			}
		}
	}

	f.SetActiveSheet(index)
	workbook, err := f.WriteToBuffer()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("Failed to generate Excel file")
	}

	c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set("Content-Disposition", "attachment; filename=dictionary_words_search.xlsx")
	return c.Send(workbook.Bytes())
}

type AnagramRequest struct {
	Word string `json:"word"`
	Type string `json:"type"` // latin, runeglish, rune
}

type AnagramResponse struct {
	Anagrams []string                `json:"anagrams"`
	Words    []tables.DictionaryWord `json:"words"`
	Count    int                     `json:"count"`
}

// GetAnagramsHandler handles the anagram search request
// @Summary Find anagrams for a word
// @Description Returns a list of anagrams for the given word and type
// @Tags Dictionary
// @Accept  json
// @Produce  json
// @Param   request  body      AnagramRequest  true  "Anagram Request"
// @Success 200      {object}  AnagramResponse
// @Failure 400      {string}  string "Invalid request body or word"
// @Failure 500      {string}  string "Internal server error"
// @Router /api/dictionary/anagrams [post]
func GetAnagramsHandler(c fiber.Ctx) error {
	var req AnagramRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("Invalid request body")
	}

	if req.Word == "" {
		return c.Status(fiber.StatusBadRequest).SendString("word is required")
	}

	conn, err := db.InitConnection()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("failed to connect to database")
	}
	defer func() {
		if err := db.CloseConnection(conn); err != nil {
			log.Printf("close dictionary database connection: %v", err)
		}
	}()

	anagramWords, err := tables.GetAnagrams(conn, req.Word, req.Type)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("failed to query anagrams")
	}
	var anagrams []string
	words := make([]tables.DictionaryWord, 0, len(anagramWords))
	for _, w := range anagramWords {
		words = append(words, w)
		switch req.Type {
		case "runeglish":
			anagrams = append(anagrams, w.RuneglishWordText)
		case "rune":
			anagrams = append(anagrams, w.RuneWordText)
		default:
			anagrams = append(anagrams, w.DictionaryWordText)
		}
	}

	return c.JSON(AnagramResponse{
		Anagrams: anagrams,
		Words:    words,
		Count:    len(anagrams),
	})
}
