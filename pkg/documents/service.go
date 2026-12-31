package documents

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"quantix-math/pkg/utility/runelib"
	"quantix-math/pkg/utility/runer"

	"gorm.io/gorm"
)

const (
	maxActiveImports = 4
)

const (
	JobStatusQueued      = "queued"
	JobStatusProcessing  = "processing"
	JobStatusCompleted   = "completed"
	JobStatusFailed      = "failed"
	JobStatusInterrupted = "interrupted"
)

var (
	ErrImportCapacity  = errors.New("too many imports are currently active")
	ErrImportsActive   = errors.New("document imports are active; wait for them to finish before resetting the document tables")
	ErrResetCompaction = errors.New("document tables were reset, but database compaction failed")
)

type ImportJob struct {
	ID                  uint      `json:"id" gorm:"primaryKey"`
	Filename            string    `json:"filename"`
	Status              string    `json:"status" gorm:"index"`
	Error               string    `json:"error,omitempty"`
	TotalDocuments      int       `json:"totalDocuments"`
	ProcessedDocuments  int       `json:"processedDocuments"`
	TotalOriginalAlpha  int64     `json:"totalOriginalAlpha"`
	TotalRuneglishAlpha int64     `json:"totalRuneglishAlpha"`
	TotalRuneSymbols    int64     `json:"totalRuneSymbols"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

func (ImportJob) TableName() string { return "document_import_jobs" }

type Document struct {
	ID           uint      `json:"id" gorm:"primaryKey"`
	JobID        uint      `json:"jobId" gorm:"not null;index"`
	RelativePath string    `json:"relativePath" gorm:"not null"`
	Text         string    `json:"text" gorm:"type:text;not null"`
	AlphaCount   int64     `json:"alphaCount"`
	CreatedAt    time.Time `json:"createdAt"`
}

func (Document) TableName() string { return "documents" }

type RuneglishDocument struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	DocumentID uint      `json:"documentId" gorm:"not null;uniqueIndex"`
	Text       string    `json:"text" gorm:"type:text;not null"`
	AlphaCount int64     `json:"alphaCount"`
	CreatedAt  time.Time `json:"createdAt"`
}

func (RuneglishDocument) TableName() string { return "runeglish_documents" }

type RuneDocument struct {
	ID                  uint      `json:"id" gorm:"primaryKey"`
	RuneglishDocumentID uint      `json:"runeglishDocumentId" gorm:"not null;uniqueIndex"`
	Text                string    `json:"text" gorm:"type:text;not null"`
	SymbolCount         int64     `json:"symbolCount"`
	CreatedAt           time.Time `json:"createdAt"`
}

func (RuneDocument) TableName() string { return "rune_documents" }

type DocumentCharacterCount struct {
	ID         uint   `json:"-" gorm:"primaryKey"`
	DocumentID uint   `json:"-" gorm:"not null;uniqueIndex:idx_document_character,priority:1;index"`
	Character  string `json:"character" gorm:"not null;uniqueIndex:idx_document_character,priority:2"`
	Count      int64  `json:"count"`
}

func (DocumentCharacterCount) TableName() string { return "document_character_counts" }

type RuneglishCharacterCount struct {
	ID                  uint   `json:"-" gorm:"primaryKey"`
	RuneglishDocumentID uint   `json:"-" gorm:"not null;uniqueIndex:idx_runeglish_character,priority:1;index"`
	Character           string `json:"character" gorm:"not null;uniqueIndex:idx_runeglish_character,priority:2"`
	Count               int64  `json:"count"`
}

func (RuneglishCharacterCount) TableName() string { return "runeglish_character_counts" }

type RuneCharacterCount struct {
	ID             uint   `json:"-" gorm:"primaryKey"`
	RuneDocumentID uint   `json:"-" gorm:"not null;uniqueIndex:idx_rune_character,priority:1;index"`
	Character      string `json:"character" gorm:"not null;uniqueIndex:idx_rune_character,priority:2"`
	Count          int64  `json:"count"`
}

func (RuneCharacterCount) TableName() string { return "rune_character_counts" }

type DocumentDetail struct {
	Original        Document          `json:"original"`
	Runeglish       RuneglishDocument `json:"runeglish"`
	Rune            RuneDocument      `json:"rune"`
	OriginalCounts  map[string]int64  `json:"originalCounts"`
	RuneglishCounts map[string]int64  `json:"runeglishCounts"`
	RuneCounts      map[string]int64  `json:"runeCounts"`
}

type DocumentSummary struct {
	ID           uint   `json:"id"`
	JobID        uint   `json:"jobId"`
	RelativePath string `json:"relativePath"`
	AlphaCount   int64  `json:"alphaCount"`
}

type Service struct {
	db    *gorm.DB
	mu    sync.Mutex
	slots chan struct{}
}

func NewService(connection *gorm.DB) (*Service, error) {
	if connection == nil {
		return nil, errors.New("database connection is required")
	}
	sqlConnection, err := connection.DB()
	if err != nil {
		return nil, fmt.Errorf("get DuckDB connection pool: %w", err)
	}
	sqlConnection.SetMaxOpenConns(1)
	sqlConnection.SetMaxIdleConns(1)
	if err := createDocumentSchema(connection); err != nil {
		return nil, fmt.Errorf("migrate document import schema: %w", err)
	}
	if err := execSQL(connection, `UPDATE document_import_jobs
		SET status = ?, error = ?, updated_at = ?
		WHERE status IN (?, ?)`, JobStatusInterrupted, "application restarted before this import finished", time.Now().UTC(), JobStatusQueued, JobStatusProcessing); err != nil {
		return nil, fmt.Errorf("mark unfinished document imports interrupted: %w", err)
	}
	return &Service{db: connection, slots: make(chan struct{}, maxActiveImports)}, nil
}

func createDocumentSchema(connection *gorm.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS document_import_jobs (
			id BIGINT PRIMARY KEY,
			filename VARCHAR NOT NULL,
			status VARCHAR NOT NULL,
			error VARCHAR NOT NULL DEFAULT '',
			total_documents INTEGER NOT NULL DEFAULT 0,
			processed_documents INTEGER NOT NULL DEFAULT 0,
			total_original_alpha BIGINT NOT NULL DEFAULT 0,
			total_runeglish_alpha BIGINT NOT NULL DEFAULT 0,
			total_rune_symbols BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT current_timestamp,
			updated_at TIMESTAMP NOT NULL DEFAULT current_timestamp
		)`,
		`CREATE TABLE IF NOT EXISTS documents (
			id BIGINT PRIMARY KEY,
			job_id BIGINT NOT NULL,
			relative_path VARCHAR NOT NULL,
			text TEXT NOT NULL,
			alpha_count BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT current_timestamp,
			UNIQUE (job_id, relative_path)
		)`,
		`CREATE TABLE IF NOT EXISTS runeglish_documents (
			id BIGINT PRIMARY KEY,
			document_id BIGINT NOT NULL UNIQUE,
			text TEXT NOT NULL,
			alpha_count BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT current_timestamp,
			FOREIGN KEY (document_id) REFERENCES documents(id)
		)`,
		`CREATE TABLE IF NOT EXISTS rune_documents (
			id BIGINT PRIMARY KEY,
			runeglish_document_id BIGINT NOT NULL UNIQUE,
			text TEXT NOT NULL,
			symbol_count BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT current_timestamp,
			FOREIGN KEY (runeglish_document_id) REFERENCES runeglish_documents(id)
		)`,
		`CREATE TABLE IF NOT EXISTS document_character_counts (
			id BIGINT PRIMARY KEY,
			document_id BIGINT NOT NULL,
			character VARCHAR NOT NULL,
			count BIGINT NOT NULL,
			UNIQUE (document_id, character),
			FOREIGN KEY (document_id) REFERENCES documents(id)
		)`,
		`CREATE TABLE IF NOT EXISTS runeglish_character_counts (
			id BIGINT PRIMARY KEY,
			runeglish_document_id BIGINT NOT NULL,
			character VARCHAR NOT NULL,
			count BIGINT NOT NULL,
			UNIQUE (runeglish_document_id, character),
			FOREIGN KEY (runeglish_document_id) REFERENCES runeglish_documents(id)
		)`,
		`CREATE TABLE IF NOT EXISTS rune_character_counts (
			id BIGINT PRIMARY KEY,
			rune_document_id BIGINT NOT NULL,
			character VARCHAR NOT NULL,
			count BIGINT NOT NULL,
			UNIQUE (rune_document_id, character),
			FOREIGN KEY (rune_document_id) REFERENCES rune_documents(id)
		)`,
		"CREATE INDEX IF NOT EXISTS idx_document_import_jobs_status ON document_import_jobs(status)",
		"CREATE INDEX IF NOT EXISTS idx_documents_job_id ON documents(job_id)",
		"CREATE INDEX IF NOT EXISTS idx_document_character_counts_document_id ON document_character_counts(document_id)",
		"CREATE INDEX IF NOT EXISTS idx_runeglish_character_counts_document_id ON runeglish_character_counts(runeglish_document_id)",
		"CREATE INDEX IF NOT EXISTS idx_rune_character_counts_document_id ON rune_character_counts(rune_document_id)",
	}
	for _, statement := range statements {
		if err := execSQL(connection, statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.slots) > 0 {
		return ErrImportsActive
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, table := range []string{
			"rune_character_counts",
			"rune_documents",
			"runeglish_character_counts",
			"runeglish_documents",
			"document_character_counts",
			"documents",
			"document_import_jobs",
		} {
			if err := execSQL(tx, "DROP TABLE IF EXISTS "+table); err != nil {
				return fmt.Errorf("drop document table %s: %w", table, err)
			}
		}
		if err := createDocumentSchema(tx); err != nil {
			return fmt.Errorf("recreate document tables: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := execSQL(s.db, "CHECKPOINT"); err != nil {
		return fmt.Errorf("%w: %w", ErrResetCompaction, err)
	}
	return nil
}

func (s *Service) Submit(filename string, archive []byte) (ImportJob, error) {
	return s.SubmitReader(filename, bytes.NewReader(archive))
}

func (s *Service) SubmitReader(filename string, archive io.Reader) (ImportJob, error) {
	if !isSupportedArchive(filename) {
		return ImportJob{}, errors.New("upload must be a .zip, .tar.gz, or .tgz archive")
	}
	if archive == nil {
		return ImportJob{}, errors.New("archive reader is required")
	}
	s.mu.Lock()
	select {
	case s.slots <- struct{}{}:
	default:
		s.mu.Unlock()
		return ImportJob{}, ErrImportCapacity
	}
	s.mu.Unlock()

	temporaryArchive, err := os.CreateTemp("", "quantix-document-import-*.archive")
	if err != nil {
		<-s.slots
		return ImportJob{}, fmt.Errorf("create temporary archive: %w", err)
	}
	archivePath := temporaryArchive.Name()
	removeArchive := func() {
		_ = temporaryArchive.Close()
		_ = os.Remove(archivePath)
	}
	archiveSize, copyErr := io.Copy(temporaryArchive, archive)
	closeErr := temporaryArchive.Close()
	if copyErr != nil {
		removeArchive()
		<-s.slots
		return ImportJob{}, fmt.Errorf("spool uploaded archive: %w", copyErr)
	}
	if closeErr != nil {
		removeArchive()
		<-s.slots
		return ImportJob{}, fmt.Errorf("close temporary archive: %w", closeErr)
	}
	if archiveSize == 0 {
		removeArchive()
		<-s.slots
		return ImportJob{}, errors.New("archive must not be empty")
	}

	job := ImportJob{Filename: filename, Status: JobStatusQueued}
	var createErr error
	s.mu.Lock()
	job.ID, createErr = nextID(s.db, "document_import_jobs")
	if createErr == nil {
		job.CreatedAt = time.Now().UTC()
		job.UpdatedAt = job.CreatedAt
		createErr = execSQL(s.db, "INSERT INTO document_import_jobs (id, filename, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?)", job.ID, job.Filename, job.Status, job.CreatedAt, job.UpdatedAt)
	}
	s.mu.Unlock()
	if createErr != nil {
		removeArchive()
		<-s.slots
		return ImportJob{}, fmt.Errorf("create import job: %w", createErr)
	}
	go func() {
		defer func() {
			_ = os.Remove(archivePath)
			<-s.slots
		}()
		s.process(job.ID, filename, archivePath)
	}()
	return job, nil
}

func nextID(connection *gorm.DB, table string) (uint, error) {
	var id uint64
	query := "SELECT COALESCE(MAX(id), 0) + 1 FROM " + table
	if err := connection.Statement.ConnPool.QueryRowContext(context.Background(), query).Scan(&id); err != nil {
		return 0, err
	}
	return uint(id), nil
}

func execSQL(connection *gorm.DB, query string, args ...any) error {
	_, err := connection.Statement.ConnPool.ExecContext(context.Background(), query, args...)
	return err
}

func (s *Service) ListJobs() ([]ImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	jobs := make([]ImportJob, 0)
	if err := s.db.Order("created_at DESC").Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func (s *Service) GetJob(id uint) (ImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var job ImportJob
	err := s.db.Raw(`SELECT id, filename, status, error, total_documents, processed_documents,
		total_original_alpha, total_runeglish_alpha, total_rune_symbols, created_at, updated_at
		FROM document_import_jobs WHERE id = ?`, id).Scan(&job).Error
	if err == nil && job.ID == 0 {
		err = gorm.ErrRecordNotFound
	}
	return job, err
}

func (s *Service) ListDocuments(jobID uint) ([]DocumentDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var originals []Document
	if err := s.db.Where("job_id = ?", jobID).Order("relative_path ASC").Find(&originals).Error; err != nil {
		return nil, err
	}
	details := make([]DocumentDetail, 0, len(originals))
	for _, original := range originals {
		detail, err := s.documentDetailLocked(original)
		if err != nil {
			return nil, err
		}
		details = append(details, detail)
	}
	return details, nil
}

func (s *Service) ListDocumentSummaries(jobID uint) ([]DocumentSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	summaries := make([]DocumentSummary, 0)
	rows, err := s.db.Statement.ConnPool.QueryContext(context.Background(), `
		SELECT id, job_id, relative_path, alpha_count
		FROM documents WHERE job_id = ? ORDER BY relative_path ASC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var summary DocumentSummary
		if err := rows.Scan(&summary.ID, &summary.JobID, &summary.RelativePath, &summary.AlphaCount); err != nil {
			return nil, err
		}
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return summaries, nil
}

func (s *Service) GetDocument(id uint) (DocumentDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var original Document
	if err := s.db.First(&original, id).Error; err != nil {
		return DocumentDetail{}, err
	}
	return s.documentDetailLocked(original)
}

func (s *Service) documentDetailLocked(original Document) (DocumentDetail, error) {
	var runeglish RuneglishDocument
	if err := s.db.Where("document_id = ?", original.ID).First(&runeglish).Error; err != nil {
		return DocumentDetail{}, err
	}
	var runeDocument RuneDocument
	if err := s.db.Where("runeglish_document_id = ?", runeglish.ID).First(&runeDocument).Error; err != nil {
		return DocumentDetail{}, err
	}
	originalCounts, err := s.readCounts("document_character_counts", "document_id", original.ID)
	if err != nil {
		return DocumentDetail{}, err
	}
	runeglishCounts, err := s.readCounts("runeglish_character_counts", "runeglish_document_id", runeglish.ID)
	if err != nil {
		return DocumentDetail{}, err
	}
	runeCounts, err := s.readCounts("rune_character_counts", "rune_document_id", runeDocument.ID)
	if err != nil {
		return DocumentDetail{}, err
	}
	return DocumentDetail{
		Original: original, Runeglish: runeglish, Rune: runeDocument,
		OriginalCounts: originalCounts, RuneglishCounts: runeglishCounts, RuneCounts: runeCounts,
	}, nil
}

func (s *Service) readCounts(table, foreignKey string, id uint) (map[string]int64, error) {
	query := "SELECT character, count FROM " + table + " WHERE " + foreignKey + " = ? ORDER BY character ASC"
	rows, err := s.db.Statement.ConnPool.QueryContext(context.Background(), query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make(map[string]int64)
	for rows.Next() {
		var character string
		var count int64
		if err := rows.Scan(&character, &count); err != nil {
			return nil, err
		}
		counts[character] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}

func (s *Service) process(jobID uint, filename, archivePath string) {
	if err := s.setJobStatus(jobID, JobStatusProcessing, ""); err != nil {
		s.markJobFailed(jobID, err)
		return
	}
	paths, err := inspectArchive(filename, archivePath)
	if err != nil {
		s.markJobFailed(jobID, err)
		return
	}
	if err := s.updateJobTotals(jobID, len(paths)); err != nil {
		s.markJobFailed(jobID, err)
		return
	}
	err = forEachArchiveDocument(filename, archivePath, func(relativePath, text string) error {
		if err := s.storeDocument(jobID, relativePath, text); err != nil {
			return err
		}
		return nil
	}, func(string) error {
		return s.decrementJobTotal(jobID)
	})
	if err != nil {
		s.markJobFailed(jobID, err)
		return
	}
	if err := s.setJobStatus(jobID, JobStatusCompleted, ""); err != nil {
		s.markJobFailed(jobID, err)
	}
}

func (s *Service) storeDocument(jobID uint, relativePath, text string) error {
	runeglishText, runeText := convertDocument(text)
	originalCounts, originalTotal := countLatinLetters(text)
	runeglishCounts, runeglishTotal := countLatinLetters(runeglishText)
	runeCounts, runeTotal := countRuneSymbols(runeText)

	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		originalID, err := nextID(tx, "documents")
		if err != nil {
			return fmt.Errorf("allocate original document id: %w", err)
		}
		if err := execSQL(tx, "INSERT INTO documents (id, job_id, relative_path, text, alpha_count) VALUES (?, ?, ?, ?, ?)", originalID, jobID, relativePath, text, originalTotal); err != nil {
			return fmt.Errorf("store original document %q: %w", relativePath, err)
		}
		runeglishID, err := nextID(tx, "runeglish_documents")
		if err != nil {
			return fmt.Errorf("allocate Runeglish document id: %w", err)
		}
		if err := execSQL(tx, "INSERT INTO runeglish_documents (id, document_id, text, alpha_count) VALUES (?, ?, ?, ?)", runeglishID, originalID, runeglishText, runeglishTotal); err != nil {
			return fmt.Errorf("store Runeglish document %q: %w", relativePath, err)
		}
		runeID, err := nextID(tx, "rune_documents")
		if err != nil {
			return fmt.Errorf("allocate rune document id: %w", err)
		}
		if err := execSQL(tx, "INSERT INTO rune_documents (id, runeglish_document_id, text, symbol_count) VALUES (?, ?, ?, ?)", runeID, runeglishID, runeText, runeTotal); err != nil {
			return fmt.Errorf("store rune document %q: %w", relativePath, err)
		}
		if err := createCounts(tx, "document_character_counts", "document_id", originalID, originalCounts); err != nil {
			return fmt.Errorf("store original counts %q: %w", relativePath, err)
		}
		if err := createCounts(tx, "runeglish_character_counts", "runeglish_document_id", runeglishID, runeglishCounts); err != nil {
			return fmt.Errorf("store Runeglish counts %q: %w", relativePath, err)
		}
		if err := createCounts(tx, "rune_character_counts", "rune_document_id", runeID, runeCounts); err != nil {
			return fmt.Errorf("store rune counts %q: %w", relativePath, err)
		}
		err = execSQL(tx, `UPDATE document_import_jobs
			SET processed_documents = processed_documents + 1,
				total_original_alpha = total_original_alpha + ?,
				total_runeglish_alpha = total_runeglish_alpha + ?,
				total_rune_symbols = total_rune_symbols + ?
			WHERE id = ?`, originalTotal, runeglishTotal, runeTotal, jobID)
		return err
	})
	return err
}

func createCounts(tx *gorm.DB, table, foreignKey string, foreignID uint, counts map[string]int64) error {
	characters := make([]string, 0, len(counts))
	for character := range counts {
		characters = append(characters, character)
	}
	sort.Strings(characters)
	for _, character := range characters {
		id, err := nextID(tx, table)
		if err != nil {
			return err
		}
		query := "INSERT INTO " + table + " (id, " + foreignKey + ", character, count) VALUES (?, ?, ?, ?)"
		if err := execSQL(tx, query, id, foreignID, character, counts[character]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) setJobStatus(jobID uint, status, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return execSQL(s.db, "UPDATE document_import_jobs SET status = ?, error = ?, updated_at = ? WHERE id = ?", status, message, time.Now().UTC(), jobID)
}

func (s *Service) updateJobTotals(jobID uint, totalDocuments int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return execSQL(s.db, "UPDATE document_import_jobs SET total_documents = ?, updated_at = ? WHERE id = ?", totalDocuments, time.Now().UTC(), jobID)
}

func (s *Service) decrementJobTotal(jobID uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return execSQL(s.db, "UPDATE document_import_jobs SET total_documents = total_documents - 1, updated_at = ? WHERE id = ?", time.Now().UTC(), jobID)
}

func (s *Service) markJobFailed(jobID uint, err error) {
	message := err.Error()
	if len(message) > 1000 {
		message = message[:1000]
	}
	if updateErr := s.setJobStatus(jobID, JobStatusFailed, message); updateErr != nil {
		fmt.Printf("mark document import %d failed: %v (original error: %v)\n", jobID, updateErr, err)
	}
}

func isSupportedArchive(filename string) bool {
	name := strings.ToLower(filename)
	return strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz")
}

func inspectArchive(filename, archivePath string) ([]string, error) {
	if strings.HasSuffix(strings.ToLower(filename), ".zip") {
		reader, err := zip.OpenReader(archivePath)
		if err != nil {
			return nil, fmt.Errorf("read zip archive: %w", err)
		}
		defer reader.Close()
		paths := make([]string, 0)
		seen := make(map[string]struct{})
		for _, entry := range reader.File {
			cleanPath, err := validateArchivePath(entry.Name)
			if err != nil {
				return nil, err
			}
			if entry.FileInfo().IsDir() {
				continue
			}
			if !entry.Mode().IsRegular() {
				return nil, fmt.Errorf("archive entry %q is not a regular file", entry.Name)
			}
			if _, exists := seen[cleanPath]; exists {
				return nil, fmt.Errorf("archive contains duplicate path %q", cleanPath)
			}
			seen[cleanPath] = struct{}{}
			paths = append(paths, cleanPath)
		}
		if len(paths) == 0 {
			return nil, errors.New("archive contains no regular files")
		}
		return paths, nil
	}
	return inspectTarGz(archivePath)
}

func inspectTarGz(archivePath string) ([]string, error) {
	archive, err := os.Open(archivePath)
	if err != nil {
		return nil, fmt.Errorf("open tar.gz archive: %w", err)
	}
	defer archive.Close()
	gzipReader, err := gzip.NewReader(archive)
	if err != nil {
		return nil, fmt.Errorf("read tar.gz archive: %w", err)
	}
	defer gzipReader.Close()
	tarReader := tar.NewReader(gzipReader)
	paths := make([]string, 0)
	seen := make(map[string]struct{})
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read tar.gz entries: %w", err)
		}
		cleanPath, err := validateArchivePath(header.Name)
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeDir {
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return nil, fmt.Errorf("archive entry %q is not a regular file", header.Name)
		}
		if header.Size < 0 {
			return nil, fmt.Errorf("archive entry %q has an invalid size", cleanPath)
		}
		if _, exists := seen[cleanPath]; exists {
			return nil, fmt.Errorf("archive contains duplicate path %q", cleanPath)
		}
		seen[cleanPath] = struct{}{}
		paths = append(paths, cleanPath)
		if _, err := io.Copy(io.Discard, tarReader); err != nil {
			return nil, fmt.Errorf("read archive entry %q: %w", cleanPath, err)
		}
	}
	if len(paths) == 0 {
		return nil, errors.New("archive contains no regular files")
	}
	return paths, nil
}

func forEachArchiveDocument(filename, archivePath string, visit func(string, string) error, skip func(string) error) error {
	if strings.HasSuffix(strings.ToLower(filename), ".zip") {
		reader, err := zip.OpenReader(archivePath)
		if err != nil {
			return fmt.Errorf("read zip archive: %w", err)
		}
		defer reader.Close()
		for _, entry := range reader.File {
			if entry.FileInfo().IsDir() {
				continue
			}
			cleanPath, err := validateArchivePath(entry.Name)
			if err != nil {
				return err
			}
			text, err := readArchiveEntry(entry.Open)
			if err != nil {
				return fmt.Errorf("read archive entry %q: %w", cleanPath, err)
			}
			if !isTextDocument(text) {
				if err := skip(cleanPath); err != nil {
					return err
				}
				continue
			}
			if err := visit(cleanPath, text); err != nil {
				return err
			}
		}
		return nil
	}
	archive, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open tar.gz archive: %w", err)
	}
	defer archive.Close()
	gzipReader, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("read tar.gz archive: %w", err)
	}
	defer gzipReader.Close()
	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar.gz entries: %w", err)
		}
		if header.Typeflag == tar.TypeDir {
			continue
		}
		cleanPath, err := validateArchivePath(header.Name)
		if err != nil {
			return err
		}
		text, err := readArchiveEntry(func() (io.ReadCloser, error) {
			return io.NopCloser(tarReader), nil
		})
		if err != nil {
			return fmt.Errorf("read archive entry %q: %w", cleanPath, err)
		}
		if !isTextDocument(text) {
			if err := skip(cleanPath); err != nil {
				return err
			}
			continue
		}
		if err := visit(cleanPath, text); err != nil {
			return err
		}
	}
	return nil
}

func readArchiveEntry(open func() (io.ReadCloser, error)) (string, error) {
	reader, err := open()
	if err != nil {
		return "", err
	}
	content, readErr := io.ReadAll(reader)
	closeErr := reader.Close()
	if readErr != nil {
		return "", readErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return string(content), nil
}

func validateArchivePath(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || len(name) > 4096 || !utf8.ValidString(name) || strings.ContainsRune(name, '\x00') || strings.HasPrefix(name, "/") || path.IsAbs(name) {
		return "", fmt.Errorf("archive entry has an unsafe path %q", name)
	}
	if len(name) >= 2 && ((name[0] >= 'A' && name[0] <= 'Z') || (name[0] >= 'a' && name[0] <= 'z')) && name[1] == ':' {
		return "", fmt.Errorf("archive entry has an unsafe path %q", name)
	}
	for _, component := range strings.Split(name, "/") {
		if component == ".." {
			return "", fmt.Errorf("archive entry has an unsafe path %q", name)
		}
	}
	cleanPath := path.Clean(name)
	if cleanPath == "." || cleanPath == ".." || strings.HasPrefix(cleanPath, "../") {
		return "", fmt.Errorf("archive entry has an unsafe path %q", name)
	}
	return cleanPath, nil
}

func isTextDocument(text string) bool {
	if !utf8.ValidString(text) {
		return false
	}
	for _, character := range text {
		if unicode.IsControl(character) && character != '\t' && character != '\n' && character != '\r' && character != '\f' {
			return false
		}
	}
	return true
}

func convertDocument(text string) (string, string) {
	var runeglish strings.Builder
	var runeText strings.Builder
	for index := 0; index < len(text); {
		if !isASCIIAlpha(text[index]) {
			runeglish.WriteByte(text[index])
			runeText.WriteByte(text[index])
			index++
			continue
		}
		start := index
		for index < len(text) && isASCIIAlpha(text[index]) {
			index++
		}
		latinRun := text[start:index]
		converted := runer.PrepLatinToRune(latinRun)
		runeglish.WriteString(converted)
		runeText.WriteString(runer.TransposeLatinToRune(converted, false))
	}
	return runeglish.String(), runeText.String()
}

func isASCIIAlpha(value byte) bool {
	return (value >= 'A' && value <= 'Z') || (value >= 'a' && value <= 'z')
}

func countLatinLetters(text string) (map[string]int64, int64) {
	counts := make(map[string]int64)
	var total int64
	for index := 0; index < len(text); index++ {
		value := text[index]
		if value >= 'a' && value <= 'z' {
			value -= 'a' - 'A'
		}
		if value >= 'A' && value <= 'Z' {
			counts[string(value)]++
			total++
		}
	}
	return counts, total
}

func countRuneSymbols(text string) (map[string]int64, int64) {
	repository := runelib.NewCharacterRepo()
	counts := make(map[string]int64)
	var total int64
	for _, character := range text {
		value := string(character)
		if repository.IsRune(value, false) {
			counts[value]++
			total++
		}
	}
	return counts, total
}
