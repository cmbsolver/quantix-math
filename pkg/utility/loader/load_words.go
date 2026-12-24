package loader

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"quantix-math/pkg/db"
	"quantix-math/pkg/db/tables"
	"quantix-math/pkg/sequences"
	"quantix-math/pkg/utility/runer"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

const dictionaryImportBatchSize = 750

// LoadWords loads all words from a directory into the database.
func LoadWords() (returnErr error) {
	dbConn, err := db.InitConnection()
	if err != nil {
		return fmt.Errorf("connect to database for dictionary load: %w", err)
	}
	defer func() {
		if closeErr := db.CloseConnection(dbConn); closeErr != nil && returnErr == nil {
			returnErr = fmt.Errorf("close database after dictionary load: %w", closeErr)
		}
	}()

	existingCount, err := tables.GetRecordCount(dbConn)
	if err != nil {
		return fmt.Errorf("check existing dictionary rows: %w", err)
	}
	if existingCount > 0 {
		fmt.Printf("Dictionary already contains %d rows; skipping initial load.\n", existingCount)
		return nil
	}

	dir := "./assets/files/words"

	wordList := make(map[string]bool)
	dictList := make([]tables.DictionaryWord, 0, 16384)
	var processingDuration, writeDuration time.Duration
	var insertedCount int

	// Scan the directory for text files
	processingStart := time.Now()
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".txt") {
			if err := processFile(path, wordList); err != nil {
				return err
			}
			fmt.Printf("Loaded %d words from %s\n", len(wordList), path)
		}
		return nil
	})
	processingDuration += time.Since(processingStart)
	if err != nil {
		return fmt.Errorf("read dictionary directory: %w", err)
	}

	flushWords := func() error {
		if len(dictList) == 0 {
			return nil
		}
		writeStart := time.Now()
		committedCount, err := flushDictionaryWords(dbConn, dictList)
		writeDuration += time.Since(writeStart)
		if err != nil {
			return fmt.Errorf("dictionary import failed; previous batches may already be committed, so clear dictionary_words before retrying: %w", err)
		}
		insertedCount += committedCount
		dictList = dictList[:0]
		return nil
	}

	// Process every word, committing each full batch independently.
	for word := range wordList {
		processingStart = time.Now()
		word = strings.ToUpper(word)
		word = filterNumbersOut(word)

		if len(word) <= 0 {
			processingDuration += time.Since(processingStart)
			continue
		}

		runeglish := runer.PrepLatinToRune(word)
		runeText := runer.TransposeLatinToRune(runeglish, false)
		runeTextNoDoublet := tables.RemoveDoublets(strings.Split(runeText, ""))
		gemSum := runer.CalculateGemSum(runeText, runer.Runes, false)
		gemProd := runer.CalculateGemProduct(runeText, runer.Runes, false)

		dictWord := tables.DictionaryWord{
			DictionaryWordText:          word,
			RuneglishWordText:           runeglish,
			RuneWordText:                runeText,
			RuneWordTextNoDoublet:       runeTextNoDoublet,
			GemSum:                      gemSum,
			GemSumPrime:                 sequences.IsPrime(big.NewInt(gemSum)),
			GemProduct:                  gemProd.String(),
			GemProductPrime:             sequences.IsPrime(&gemProd),
			DictionaryWordLength:        len(word),
			RuneglishWordLength:         len(runeglish),
			DictRuneNoDoubletLength:     utf8.RuneCountInString(runeTextNoDoublet),
			RuneWordLength:              utf8.RuneCountInString(runeText),
			RunePattern:                 tables.GetRunePattern(word),
			RunePatternNoDoubletPattern: tables.GetRunePattern(runeTextNoDoublet),
			RuneDistancePattern:         tables.GetRuneDistancePattern(strings.Split(runeText, "")),
			Language:                    "English",
		}

		dictList = append(dictList, dictWord)
		delete(wordList, word) // Remove the word from wordList
		processingDuration += time.Since(processingStart)

		if len(dictList) >= dictionaryImportBatchSize {
			if err := flushWords(); err != nil {
				return fmt.Errorf("write dictionary batch: %w", err)
			}
		}
	}

	if len(dictList) > 0 {
		if err := flushWords(); err != nil {
			return fmt.Errorf("write final dictionary batch: %w", err)
		}
	}

	fmt.Printf("Dictionary import complete: %d rows inserted; processing %s; database writes %s.\n",
		insertedCount, processingDuration.Round(time.Millisecond), writeDuration.Round(time.Millisecond))
	return nil
}

func flushDictionaryWords(dbConn *gorm.DB, dictList []tables.DictionaryWord) (int, error) {
	if len(dictList) == 0 {
		return 0, nil
	}
	if err := tables.AddDictionaryWords(dbConn, dictList); err != nil {
		return 0, fmt.Errorf("insert %d dictionary words: %w", len(dictList), err)
	}
	return len(dictList), nil
}

// processFile reads a file and adds all words to the word list
func processFile(filePath string, wordList map[string]bool) (returnErr error) {
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open %s: %w", filePath, err)
	}
	defer func(file *os.File) {
		if closeError := file.Close(); closeError != nil && returnErr == nil {
			returnErr = fmt.Errorf("close %s: %w", filePath, closeError)
		}
	}(file)

	reader := bufio.NewReader(file)
	re := regexp.MustCompile(`[^\w]+`)
	for {
		line, readError := reader.ReadString('\n')
		if len(line) > 0 {
			words := re.Split(line, -1)
			for _, word := range words {
				if word != "" {
					wordList[word] = true
				}
			}
		}
		if errors.Is(readError, io.EOF) {
			break
		}
		if readError != nil {
			return fmt.Errorf("read %s: %w", filePath, readError)
		}
	}
	return nil
}

// filterNumbersOut removes all numeric characters from the input string, retaining only alphabetic characters and valid symbols.
func filterNumbersOut(text string) string {
	wordArray := strings.Split(text, "")
	var newWordArray []string
	for _, character := range wordArray {
		if strings.ContainsAny(character, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz'-") {
			newWordArray = append(newWordArray, character)
		}
	}
	return strings.Join(newWordArray, "")
}
