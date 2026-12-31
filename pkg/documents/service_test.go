package documents

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"quantix-math/pkg/db"
	"quantix-math/pkg/utility/runer"
)

const formerArchiveLimit = 64 << 20

type failingArchiveReader struct{}

func (failingArchiveReader) Read([]byte) (int, error) {
	return 0, errors.New("injected archive read failure")
}

func TestImportZIPStoresDocumentsConversionsAndCounts(t *testing.T) {
	service, connection := newTestService(t)
	archive := makeZIP(t, map[string]string{
		"chapter/first.txt": "abBA! é\n",
		"chapter/empty.txt": "",
		"appendix/last.txt": "Quaint 123",
	})

	job, err := service.Submit("library.zip", archive)
	if err != nil {
		t.Fatalf("submit archive: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusCompleted {
		t.Fatalf("job status = %q, error = %q; want completed", job.Status, job.Error)
	}
	if job.TotalDocuments != 3 || job.ProcessedDocuments != 3 {
		t.Fatalf("job document progress = %d/%d, want 3/3", job.ProcessedDocuments, job.TotalDocuments)
	}
	if job.TotalOriginalAlpha != 10 {
		t.Fatalf("original alpha total = %d, want 10", job.TotalOriginalAlpha)
	}
	if job.TotalRuneglishAlpha != 10 {
		t.Fatalf("runeglish alpha total = %d, want 10", job.TotalRuneglishAlpha)
	}
	if job.TotalRuneSymbols == 0 {
		t.Fatal("rune symbol total should be non-zero")
	}

	documents, err := service.ListDocuments(job.ID)
	if err != nil {
		t.Fatalf("list imported documents: %v", err)
	}
	if len(documents) != 3 {
		t.Fatalf("document count = %d, want 3", len(documents))
	}
	var first DocumentDetail
	for _, document := range documents {
		if document.Original.RelativePath == "chapter/first.txt" {
			first = document
		}
	}
	if first.Original.ID == 0 {
		t.Fatal("nested first document was not returned")
	}
	if first.Original.Text != "abBA! é\n" {
		t.Fatalf("original text = %q, want full source text", first.Original.Text)
	}
	if first.Runeglish.Text != "ABBA! é\n" {
		t.Fatalf("runeglish text = %q, want ASCII conversion with other content preserved", first.Runeglish.Text)
	}
	if first.Rune.Text != runer.TransposeLatinToRune("ABBA", false)+"! é\n" {
		t.Fatalf("rune text = %q, want converted letters with other content preserved", first.Rune.Text)
	}
	if first.Original.AlphaCount != 4 || first.OriginalCounts["A"] != 2 || first.OriginalCounts["B"] != 2 {
		t.Fatalf("original counts = total %d, values %v; want 4, A=2, B=2", first.Original.AlphaCount, first.OriginalCounts)
	}
	if first.Runeglish.AlphaCount != 4 || first.RuneglishCounts["A"] != 2 || first.RuneglishCounts["B"] != 2 {
		t.Fatalf("runeglish counts = total %d, values %v; want 4, A=2, B=2", first.Runeglish.AlphaCount, first.RuneglishCounts)
	}
	if first.Rune.SymbolCount != 4 || len(first.RuneCounts) == 0 {
		t.Fatalf("rune counts = total %d, values %v; want four symbols", first.Rune.SymbolCount, first.RuneCounts)
	}
	if _, err := connection.Statement.ConnPool.ExecContext(connection.Statement.Context, "INSERT INTO runeglish_documents (id, document_id, text, alpha_count) VALUES (?, ?, ?, ?)", 999999, 999999, "ORPHAN", 6); err == nil {
		t.Fatal("orphan runeglish row unexpectedly passed its foreign key")
	}
}

func TestImportTarGzSupportsNestedDocumentsAndPersistsProgress(t *testing.T) {
	service, _ := newTestService(t)
	archive := makeTarGz(t, map[string]string{"folder/nested/book.txt": "Rune 42"})
	job, err := service.Submit("book.tar.gz", archive)
	if err != nil {
		t.Fatalf("submit archive: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusCompleted || job.TotalDocuments != 1 || job.ProcessedDocuments != 1 {
		t.Fatalf("job progress = %+v, want completed 1/1", job)
	}

	persisted, err := service.GetJob(job.ID)
	if err != nil {
		t.Fatalf("read persisted job: %v", err)
	}
	if persisted.TotalOriginalAlpha != 4 || persisted.TotalRuneglishAlpha != 4 {
		t.Fatalf("persisted alphabet totals = original %d, runeglish %d; want 4 each", persisted.TotalOriginalAlpha, persisted.TotalRuneglishAlpha)
	}
	list, err := service.ListJobs()
	if err != nil || len(list) != 1 || list[0].ID != job.ID {
		t.Fatalf("job history = %+v, error %v; want the imported job", list, err)
	}
}

func TestImportRejectsUnsafeAndMalformedArchives(t *testing.T) {
	service, connection := newTestService(t)
	tests := []struct {
		name    string
		archive []byte
	}{
		{name: "unsafe path", archive: makeZIP(t, map[string]string{"../outside.txt": "NOPE"})},
		{name: "malformed archive", archive: []byte("not a zip")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			job, err := service.Submit("invalid.zip", test.archive)
			if err != nil {
				t.Fatalf("submit archive: %v", err)
			}
			job = waitForJob(t, service, job.ID)
			if job.Status != JobStatusFailed || job.Error == "" {
				t.Fatalf("job = %+v, want an explicit failed status", job)
			}
		})
	}
	var count int64
	if err := connection.Statement.ConnPool.QueryRowContext(connection.Statement.Context, "SELECT COUNT(*) FROM documents").Scan(&count); err != nil {
		t.Fatalf("count documents: %v", err)
	}
	if count != 0 {
		t.Fatalf("documents inserted from rejected archives = %d, want 0", count)
	}
}

func TestImportSkipsNonTextFilesByContent(t *testing.T) {
	files := map[string][]byte{
		"nested/no-extension":  []byte("Alpha"),
		"misleading.bin":       []byte("Rune"),
		"unicode.data":         []byte("café 世界\n"),
		"empty.dat":            {},
		"allowed-controls.bin": []byte("A\tB\nC\rD\fE"),
		"binary.txt":           {0x00, 0x01, 'B', 'I', 'N', '\n'},
		"control.pdf":          []byte("bad\x07content"),
		"invalid-utf8.html":    {0xff, 0xfe, 'x'},
	}
	formats := []struct {
		name     string
		filename string
		archive  func(*testing.T, map[string][]byte) []byte
	}{
		{name: "zip", filename: "mixed.zip", archive: makeZIPBytes},
		{name: "tar.gz", filename: "mixed.tar.gz", archive: makeTarGzBytes},
	}

	for _, format := range formats {
		t.Run(format.name, func(t *testing.T) {
			service, _ := newTestService(t)
			job, err := service.Submit(format.filename, format.archive(t, files))
			if err != nil {
				t.Fatalf("submit archive: %v", err)
			}
			job = waitForJob(t, service, job.ID)
			if job.Status != JobStatusCompleted || job.TotalDocuments != 5 || job.ProcessedDocuments != 5 {
				t.Fatalf("mixed archive progress = %+v, want completed 5/5 text documents", job)
			}
			if job.TotalOriginalAlpha != 17 || job.TotalRuneglishAlpha != 17 {
				t.Fatalf("mixed archive alphabet totals = original %d, Runeglish %d; want 17 each", job.TotalOriginalAlpha, job.TotalRuneglishAlpha)
			}

			documents, err := service.ListDocuments(job.ID)
			if err != nil {
				t.Fatalf("list imported documents: %v", err)
			}
			if len(documents) != 5 {
				t.Fatalf("stored document count = %d, want 5", len(documents))
			}
			stored := make(map[string]string, len(documents))
			for _, document := range documents {
				stored[document.Original.RelativePath] = document.Original.Text
			}
			for _, name := range []string{"nested/no-extension", "misleading.bin", "unicode.data", "empty.dat", "allowed-controls.bin"} {
				if text, exists := stored[name]; !exists || text != string(files[name]) {
					t.Errorf("stored document %q = %q, exists %t; want original text %q", name, text, exists, files[name])
				}
			}
			for _, name := range []string{"binary.txt", "control.pdf", "invalid-utf8.html"} {
				if _, exists := stored[name]; exists {
					t.Errorf("non-text archive entry %q was stored", name)
				}
			}
		})
	}
}

func TestImportCompletesWhenArchiveContainsOnlyNonTextFiles(t *testing.T) {
	files := map[string][]byte{
		"binary.txt":        {0x00, 0x01},
		"invalid-utf8.html": {0xff, 0xfe},
		"control.data":      []byte("text\x07data"),
	}
	formats := []struct {
		name     string
		filename string
		archive  func(*testing.T, map[string][]byte) []byte
	}{
		{name: "zip", filename: "binary.zip", archive: makeZIPBytes},
		{name: "tar.gz", filename: "binary.tar.gz", archive: makeTarGzBytes},
	}

	for _, format := range formats {
		t.Run(format.name, func(t *testing.T) {
			service, _ := newTestService(t)
			job, err := service.Submit(format.filename, format.archive(t, files))
			if err != nil {
				t.Fatalf("submit archive: %v", err)
			}
			job = waitForJob(t, service, job.ID)
			if job.Status != JobStatusCompleted || job.TotalDocuments != 0 || job.ProcessedDocuments != 0 {
				t.Fatalf("binary-only archive progress = %+v, want completed 0/0", job)
			}
			documents, err := service.ListDocuments(job.ID)
			if err != nil {
				t.Fatalf("list imported documents: %v", err)
			}
			if len(documents) != 0 {
				t.Fatalf("stored document count = %d, want 0", len(documents))
			}
		})
	}
}

func TestImportRetainsCommittedDocumentsWhenLaterEntryFails(t *testing.T) {
	service, _ := newTestService(t)
	archive := makeZIPWithCorruptSecondEntry(t)
	job, err := service.Submit("partial.zip", archive)
	if err != nil {
		t.Fatalf("submit archive: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusFailed {
		t.Fatalf("job status = %q, want failed", job.Status)
	}
	if job.TotalDocuments != 2 || job.ProcessedDocuments != 1 || job.TotalOriginalAlpha != 4 {
		t.Fatalf("partial job progress = %+v, want 1 of 2 documents and four letters", job)
	}
	documents, err := service.ListDocuments(job.ID)
	if err != nil {
		t.Fatalf("list committed documents: %v", err)
	}
	if len(documents) != 1 || documents[0].Original.RelativePath != "first.txt" || documents[0].Original.Text != "KEEP" {
		t.Fatalf("committed documents = %+v, want the first document retained", documents)
	}
}

func TestSubmitRejectsUnsupportedArchive(t *testing.T) {
	service, _ := newTestService(t)
	if _, err := service.Submit("notes.txt", []byte("text")); err == nil {
		t.Fatal("unsupported archive extension was accepted")
	}
}

func TestImportSupportsDocumentsLargerThanFormerLimit(t *testing.T) {
	for _, format := range []struct {
		name     string
		filename string
		archive  func(*testing.T, string) []byte
	}{
		{name: "zip", filename: "large.zip", archive: func(t *testing.T, text string) []byte {
			return makeZIP(t, map[string]string{"large.txt": text})
		}},
		{name: "tar.gz", filename: "large.tar.gz", archive: func(t *testing.T, text string) []byte {
			return makeTarGz(t, map[string]string{"large.txt": text})
		}},
	} {
		t.Run(format.name, func(t *testing.T) {
			service, _ := newTestService(t)
			text := strings.Repeat("!", (8<<20)+1)
			job, err := service.Submit(format.filename, format.archive(t, text))
			if err != nil {
				t.Fatalf("submit large archive: %v", err)
			}
			job = waitForJob(t, service, job.ID)
			if job.Status != JobStatusCompleted || job.TotalDocuments != 1 || job.ProcessedDocuments != 1 {
				t.Fatalf("large document import = %+v, want completed 1/1", job)
			}
			documents, err := service.ListDocuments(job.ID)
			if err != nil {
				t.Fatalf("list large imported document: %v", err)
			}
			if len(documents) != 1 {
				t.Fatalf("stored large document count = %d, want 1", len(documents))
			}
			if documents[0].Original.Text != text {
				t.Fatalf("stored large document length = %d, want %d", len(documents[0].Original.Text), len(text))
			}
		})
	}
}

func TestSubmitReaderAcceptsArchiveLargerThanFormerUploadLimit(t *testing.T) {
	service, _ := newTestService(t)
	archivePath := makePrefixedZIP(t, formerArchiveLimit+1, "small.txt", "OK")
	archive, err := os.Open(archivePath)
	if err != nil {
		t.Fatalf("open large archive: %v", err)
	}
	defer archive.Close()

	job, err := service.SubmitReader("large.zip", archive)
	if err != nil {
		t.Fatalf("submit archive larger than old upload limit: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusCompleted || job.ProcessedDocuments != 1 {
		t.Fatalf("large archive import = %+v, want completed 1/1", job)
	}
}

func TestSubmitReaderCleansTemporaryArchiveAfterReadFailureAndCompletion(t *testing.T) {
	service, _ := newTestService(t)
	temporaryDirectory := t.TempDir()
	t.Setenv("TMPDIR", temporaryDirectory)

	reader := io.MultiReader(strings.NewReader("partial archive"), failingArchiveReader{})
	if _, err := service.SubmitReader("broken.zip", reader); err == nil {
		t.Fatal("reader failure was not returned")
	}
	assertNoTemporaryArchives(t, temporaryDirectory)

	job, err := service.SubmitReader("small.zip", bytes.NewReader(makeZIP(t, map[string]string{"small.txt": "OK"})))
	if err != nil {
		t.Fatalf("submit valid archive after reader failure: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusCompleted {
		t.Fatalf("job after reader failure = %+v, want completed", job)
	}
	assertNoTemporaryArchives(t, temporaryDirectory)
}

func TestNewServiceMarksUnfinishedJobsInterrupted(t *testing.T) {
	_, connection := newTestService(t)
	for _, status := range []string{JobStatusQueued, JobStatusProcessing} {
		id, err := nextID(connection, "document_import_jobs")
		if err != nil {
			t.Fatalf("allocate import job id: %v", err)
		}
		if err := execSQL(connection, "INSERT INTO document_import_jobs (id, filename, status) VALUES (?, ?, ?)", id, status+".zip", status); err != nil {
			t.Fatalf("insert unfinished job: %v", err)
		}
	}

	restartedService, err := NewService(connection)
	if err != nil {
		t.Fatalf("restart document service: %v", err)
	}
	jobs, err := restartedService.ListJobs()
	if err != nil {
		t.Fatalf("list restarted jobs: %v", err)
	}
	if len(jobs) != 2 {
		t.Fatalf("restarted job count = %d, want 2", len(jobs))
	}
	for _, job := range jobs {
		if job.Status != JobStatusInterrupted || job.Error == "" {
			t.Fatalf("restarted job = %+v, want interrupted with explanation", job)
		}
	}
}

func TestResetClearsOnlyDocumentTablesAndAllowsFurtherImports(t *testing.T) {
	service, connection := newTestService(t)
	job, err := service.Submit("before-reset.zip", makeZIP(t, map[string]string{"before.txt": "BEFORE"}))
	if err != nil {
		t.Fatalf("submit initial archive: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusCompleted {
		t.Fatalf("initial import status = %q, want completed", job.Status)
	}
	if err := execSQL(connection, "CREATE TABLE unrelated_reset_test (value VARCHAR)"); err != nil {
		t.Fatalf("create unrelated table: %v", err)
	}
	if err := execSQL(connection, "INSERT INTO unrelated_reset_test (value) VALUES (?)", "preserved"); err != nil {
		t.Fatalf("insert unrelated row: %v", err)
	}

	if err := service.Reset(); err != nil {
		t.Fatalf("reset document tables: %v", err)
	}
	for _, table := range []string{
		"document_import_jobs",
		"documents",
		"runeglish_documents",
		"rune_documents",
		"document_character_counts",
		"runeglish_character_counts",
		"rune_character_counts",
	} {
		var count int64
		if err := connection.Statement.ConnPool.QueryRowContext(connection.Statement.Context, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
			t.Fatalf("count reset table %s: %v", table, err)
		}
		if count != 0 {
			t.Errorf("rows in %s after reset = %d, want 0", table, count)
		}
	}
	var preserved string
	if err := connection.Statement.ConnPool.QueryRowContext(connection.Statement.Context, "SELECT value FROM unrelated_reset_test").Scan(&preserved); err != nil {
		t.Fatalf("read unrelated table after reset: %v", err)
	}
	if preserved != "preserved" {
		t.Fatalf("unrelated table value = %q, want preserved", preserved)
	}
	if err := service.Reset(); err != nil {
		t.Fatalf("repeat document table reset: %v", err)
	}

	afterReset, err := service.Submit("after-reset.zip", makeZIP(t, map[string]string{"after.txt": "AFTER"}))
	if err != nil {
		t.Fatalf("submit archive after reset: %v", err)
	}
	afterReset = waitForJob(t, service, afterReset.ID)
	if afterReset.Status != JobStatusCompleted {
		t.Fatalf("post-reset import status = %q, error = %q; want completed", afterReset.Status, afterReset.Error)
	}
	jobs, err := service.ListJobs()
	if err != nil {
		t.Fatalf("list jobs after reset: %v", err)
	}
	if len(jobs) != 1 || jobs[0].ID != afterReset.ID {
		t.Fatalf("jobs after reset = %+v, want only the post-reset import", jobs)
	}
}

func TestResetRejectsActiveImportsWithoutDeletingData(t *testing.T) {
	service, _ := newTestService(t)
	job, err := service.Submit("existing.zip", makeZIP(t, map[string]string{"existing.txt": "KEEP"}))
	if err != nil {
		t.Fatalf("submit initial archive: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusCompleted {
		t.Fatalf("initial import status = %q, want completed", job.Status)
	}

	service.slots <- struct{}{}
	err = service.Reset()
	<-service.slots
	if !errors.Is(err, ErrImportsActive) {
		t.Fatalf("reset error = %v, want %v", err, ErrImportsActive)
	}
	jobs, err := service.ListJobs()
	if err != nil || len(jobs) != 1 || jobs[0].ID != job.ID {
		t.Fatalf("jobs after rejected reset = %+v, error %v; want existing job", jobs, err)
	}
	documents, err := service.ListDocuments(job.ID)
	if err != nil || len(documents) != 1 || documents[0].Original.Text != "KEEP" {
		t.Fatalf("documents after rejected reset = %+v, error %v; want existing document", documents, err)
	}
}

func TestResetCheckpointsAndReclaimsDocumentStorage(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "documents.duckdb")
	connection, err := db.OpenConnection(databasePath)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.CloseConnection(connection); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	service, err := NewService(connection)
	if err != nil {
		t.Fatalf("create document service: %v", err)
	}

	text := make([]byte, 7*1024*1024)
	state := uint32(0x12345678)
	for index := range text {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		text[index] = 'A' + byte(state%26)
	}
	job, err := service.Submit("large.zip", makeZIPBytes(t, map[string][]byte{"large.txt": text}))
	if err != nil {
		t.Fatalf("submit large archive: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusCompleted {
		t.Fatalf("large import status = %q, error = %q; want completed", job.Status, job.Error)
	}
	if err := execSQL(connection, "CHECKPOINT"); err != nil {
		t.Fatalf("checkpoint imported document: %v", err)
	}
	beforeReset, err := os.Stat(databasePath)
	if err != nil {
		t.Fatalf("stat database before reset: %v", err)
	}
	if beforeReset.Size() < 4*1024*1024 {
		t.Fatalf("database size before reset = %d bytes, want at least 4 MiB with persisted document data", beforeReset.Size())
	}

	if err := service.Reset(); err != nil {
		t.Fatalf("reset document tables: %v", err)
	}
	afterReset, err := os.Stat(databasePath)
	if err != nil {
		t.Fatalf("stat database after reset: %v", err)
	}
	if afterReset.Size() >= beforeReset.Size()-1024*1024 {
		t.Fatalf("database size after reset = %d bytes, before = %d; expected at least 1 MiB reclaimed", afterReset.Size(), beforeReset.Size())
	}
}

func newTestService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	connection, err := db.OpenConnection(filepath.Join(t.TempDir(), "documents.duckdb"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.CloseConnection(connection); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	service, err := NewService(connection)
	if err != nil {
		t.Fatalf("create document service: %v", err)
	}
	return service, connection
}

func waitForJob(t *testing.T, service *Service, id uint) ImportJob {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		job, err := service.GetJob(id)
		if err != nil {
			t.Fatalf("get job: %v", err)
		}
		if job.Status == JobStatusCompleted || job.Status == JobStatusFailed || job.Status == JobStatusInterrupted {
			return job
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %d did not finish in time", id)
	return ImportJob{}
}

func assertNoTemporaryArchives(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read temporary directory: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary archive files remain: %v", entries)
	}
}

func makeZIP(t *testing.T, files map[string]string) []byte {
	t.Helper()
	textFiles := make(map[string][]byte, len(files))
	for name, text := range files {
		textFiles[name] = []byte(text)
	}
	return makeZIPBytes(t, textFiles)
}

func makeZIPBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err := entry.Write(content); err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	return buffer.Bytes()
}

func makePrefixedZIP(t *testing.T, prefixSize int64, name, text string) string {
	t.Helper()
	archivePath := filepath.Join(t.TempDir(), "prefixed.zip")
	archive, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create prefixed zip: %v", err)
	}
	if err := archive.Truncate(prefixSize); err != nil {
		archive.Close()
		t.Fatalf("create zip prefix: %v", err)
	}
	if _, err := archive.Seek(prefixSize, io.SeekStart); err != nil {
		archive.Close()
		t.Fatalf("seek to zip data: %v", err)
	}
	writer := zip.NewWriter(archive)
	entry, err := writer.Create(name)
	if err != nil {
		archive.Close()
		t.Fatalf("create prefixed zip entry: %v", err)
	}
	if _, err := io.WriteString(entry, text); err != nil {
		archive.Close()
		t.Fatalf("write prefixed zip entry: %v", err)
	}
	if err := writer.Close(); err != nil {
		archive.Close()
		t.Fatalf("close prefixed zip writer: %v", err)
	}
	if err := archive.Close(); err != nil {
		t.Fatalf("close prefixed zip: %v", err)
	}
	return archivePath
}

func makeZIPWithCorruptSecondEntry(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range []struct {
		name string
		text string
	}{
		{name: "first.txt", text: "KEEP"},
		{name: "second.txt", text: "FAIL"},
	} {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Store}
		writerEntry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err := writerEntry.Write([]byte(entry.text)); err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	archive := bytes.Clone(buffer.Bytes())
	name := []byte("second.txt")
	nameOffset := bytes.Index(archive, name)
	if nameOffset < 30 {
		t.Fatal("could not find second entry local header")
	}
	headerOffset := nameOffset - 30
	extraLength := int(binary.LittleEndian.Uint16(archive[headerOffset+28 : headerOffset+30]))
	contentOffset := nameOffset + len(name) + extraLength
	archive[contentOffset] ^= 1
	return archive
}

func makeTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	contents := make(map[string][]byte, len(files))
	for name, text := range files {
		contents[name] = []byte(text)
	}
	return makeTarGzBytes(t, contents)
}

func makeTarGzBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for name, content := range files {
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatalf("write tar header: %v", err)
		}
		if _, err := tarWriter.Write(content); err != nil {
			t.Fatalf("write tar entry: %v", err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatalf("close tar writer: %v", err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatalf("close gzip writer: %v", err)
	}
	return buffer.Bytes()
}

func TestReadArchiveHelpersProduceUsefulFailures(t *testing.T) {
	service, _ := newTestService(t)
	job, err := service.Submit("broken.tar.gz", []byte("broken"))
	if err != nil {
		t.Fatalf("submit malformed archive: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusFailed || job.Error == "" {
		t.Fatalf("malformed tar.gz job = %+v, want failed with a reason", job)
	}
}
