package documents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	RepresentationEnglish   = "english"
	RepresentationRuneglish = "runeglish"
	RepresentationRunes     = "runes"
)

var ErrInvalidReportFilter = errors.New("invalid report filter")

type ReportFilter struct {
	Representation string
	DocumentID     *uint
	MinLength      *int64
	MaxLength      *int64
}

type ReportDocument struct {
	ID           uint   `json:"id"`
	RelativePath string `json:"relativePath"`
	Length       int64  `json:"length"`
}

type ReportResult struct {
	Representation  string           `json:"representation"`
	DocumentCount   int              `json:"documentCount"`
	TotalLength     int64            `json:"totalLength"`
	MinLength       int64            `json:"minLength"`
	MaxLength       int64            `json:"maxLength"`
	AverageLength   float64          `json:"averageLength"`
	CharacterCounts map[string]int64 `json:"characterCounts"`
	Documents       []ReportDocument `json:"documents"`
}

func (s *Service) Report(filter ReportFilter) (ReportResult, error) {
	if filter.Representation == "" {
		filter.Representation = RepresentationEnglish
	}
	if filter.DocumentID != nil && *filter.DocumentID == 0 {
		return ReportResult{}, fmt.Errorf("%w: document id must be a positive integer", ErrInvalidReportFilter)
	}
	if filter.MinLength != nil && *filter.MinLength < 0 {
		return ReportResult{}, fmt.Errorf("%w: minimum length must be nonnegative", ErrInvalidReportFilter)
	}
	if filter.MaxLength != nil && *filter.MaxLength < 0 {
		return ReportResult{}, fmt.Errorf("%w: maximum length must be nonnegative", ErrInvalidReportFilter)
	}
	if filter.MinLength != nil && filter.MaxLength != nil && *filter.MinLength > *filter.MaxLength {
		return ReportResult{}, fmt.Errorf("%w: minimum length cannot exceed maximum length", ErrInvalidReportFilter)
	}

	lengthColumn := "d.alpha_count"
	joins := ""
	countTable := "document_character_counts"
	countDocumentID := "d.id"
	countForeignKey := "cc.document_id"
	switch filter.Representation {
	case RepresentationEnglish:
	case RepresentationRuneglish:
		lengthColumn = "g.alpha_count"
		joins = "JOIN runeglish_documents g ON g.document_id = d.id"
		countTable = "runeglish_character_counts"
		countDocumentID = "g.id"
		countForeignKey = "cc.runeglish_document_id"
	case RepresentationRunes:
		lengthColumn = "rd.symbol_count"
		joins = `JOIN runeglish_documents g ON g.document_id = d.id
			JOIN rune_documents rd ON rd.runeglish_document_id = g.id`
		countTable = "rune_character_counts"
		countDocumentID = "rd.id"
		countForeignKey = "cc.rune_document_id"
	default:
		return ReportResult{}, fmt.Errorf("%w: unsupported representation %q", ErrInvalidReportFilter, filter.Representation)
	}

	conditions := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if filter.DocumentID != nil {
		conditions = append(conditions, "d.id = ?")
		args = append(args, *filter.DocumentID)
	}
	if filter.MinLength != nil {
		conditions = append(conditions, lengthColumn+" >= ?")
		args = append(args, *filter.MinLength)
	}
	if filter.MaxLength != nil {
		conditions = append(conditions, lengthColumn+" <= ?")
		args = append(args, *filter.MaxLength)
	}
	query := `SELECT d.id, d.relative_path, ` + lengthColumn + `, cc.character, cc.count
		FROM documents d ` + joins + `
		LEFT JOIN ` + countTable + ` cc ON ` + countForeignKey + ` = ` + countDocumentID
	if len(conditions) > 0 {
		query += " WHERE " + conditions[0]
		for _, condition := range conditions[1:] {
			query += " AND " + condition
		}
	}
	query += " ORDER BY d.id ASC, cc.character ASC"

	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Statement.ConnPool.QueryContext(context.Background(), query, args...)
	if err != nil {
		return ReportResult{}, fmt.Errorf("query document report: %w", err)
	}
	defer rows.Close()

	report := ReportResult{
		Representation:  filter.Representation,
		CharacterCounts: make(map[string]int64),
		Documents:       make([]ReportDocument, 0),
	}
	var lastID uint
	for rows.Next() {
		var id uint
		var relativePath string
		var length int64
		var character sql.NullString
		var count sql.NullInt64
		if err := rows.Scan(&id, &relativePath, &length, &character, &count); err != nil {
			return ReportResult{}, fmt.Errorf("read document report: %w", err)
		}
		if report.DocumentCount == 0 || lastID != id {
			report.Documents = append(report.Documents, ReportDocument{ID: id, RelativePath: relativePath, Length: length})
			report.DocumentCount++
			report.TotalLength += length
			if report.DocumentCount == 1 || length < report.MinLength {
				report.MinLength = length
			}
			if report.DocumentCount == 1 || length > report.MaxLength {
				report.MaxLength = length
			}
			lastID = id
		}
		if character.Valid && count.Valid {
			report.CharacterCounts[character.String] += count.Int64
		}
	}
	if err := rows.Err(); err != nil {
		return ReportResult{}, fmt.Errorf("iterate document report: %w", err)
	}
	if report.DocumentCount > 0 {
		report.AverageLength = float64(report.TotalLength) / float64(report.DocumentCount)
	}
	return report, nil
}
