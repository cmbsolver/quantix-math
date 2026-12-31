package documents

import (
	"math"
	"testing"
)

func TestReportSummarizesRepresentationsAndFilters(t *testing.T) {
	service, _ := newTestService(t)
	job, err := service.Submit("report.zip", makeZIP(t, map[string]string{
		"empty.txt":        "",
		"nested/short.txt": "aA!",
		"nested/long.txt":  "BCd!",
	}))
	if err != nil {
		t.Fatalf("submit report archive: %v", err)
	}
	job = waitForJob(t, service, job.ID)
	if job.Status != JobStatusCompleted {
		t.Fatalf("import status = %q, error = %q; want completed", job.Status, job.Error)
	}
	details, err := service.ListDocuments(job.ID)
	if err != nil {
		t.Fatalf("list imported documents: %v", err)
	}
	var shortID uint
	for _, detail := range details {
		if detail.Original.RelativePath == "nested/short.txt" {
			shortID = detail.Original.ID
		}
	}
	if shortID == 0 {
		t.Fatal("short document was not imported")
	}

	tests := []struct {
		name           string
		representation string
		total          int64
		counts         map[string]int64
	}{
		{name: "english", representation: RepresentationEnglish, total: 5, counts: map[string]int64{"A": 2, "B": 1, "C": 1, "D": 1}},
		{name: "runeglish", representation: RepresentationRuneglish, total: 5, counts: map[string]int64{"A": 2, "B": 1, "C": 1, "D": 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			report, err := service.Report(ReportFilter{Representation: test.representation})
			if err != nil {
				t.Fatalf("get report: %v", err)
			}
			if report.DocumentCount != 3 || report.TotalLength != test.total || report.MinLength != 0 || report.MaxLength != 3 {
				t.Fatalf("report summary = %+v, want 3 documents, total 5, range 0–3", report)
			}
			if math.Abs(report.AverageLength-5.0/3.0) > 0.000001 {
				t.Fatalf("average length = %v, want 5/3", report.AverageLength)
			}
			for character, count := range test.counts {
				if report.CharacterCounts[character] != count {
					t.Errorf("frequency for %s = %d, want %d", character, report.CharacterCounts[character], count)
				}
			}
			if len(report.Documents) != 3 {
				t.Fatalf("report documents = %d, want 3", len(report.Documents))
			}
		})
	}

	runeReport, err := service.Report(ReportFilter{Representation: RepresentationRunes})
	if err != nil {
		t.Fatalf("get rune report: %v", err)
	}
	var expectedRuneTotal int64
	expectedRuneCounts := make(map[string]int64)
	for _, detail := range details {
		expectedRuneTotal += detail.Rune.SymbolCount
		for character, count := range detail.RuneCounts {
			expectedRuneCounts[character] += count
		}
	}
	if runeReport.TotalLength != expectedRuneTotal || len(runeReport.CharacterCounts) != len(expectedRuneCounts) {
		t.Fatalf("rune report = %+v, want total %d and %d character frequencies", runeReport, expectedRuneTotal, len(expectedRuneCounts))
	}
	for character, count := range expectedRuneCounts {
		if runeReport.CharacterCounts[character] != count {
			t.Errorf("rune frequency for %q = %d, want %d", character, runeReport.CharacterCounts[character], count)
		}
	}

	minLength, maxLength := int64(2), int64(3)
	ranged, err := service.Report(ReportFilter{Representation: RepresentationEnglish, MinLength: &minLength, MaxLength: &maxLength})
	if err != nil {
		t.Fatalf("get inclusive range report: %v", err)
	}
	if ranged.DocumentCount != 2 || ranged.TotalLength != 5 || ranged.MinLength != 2 || ranged.MaxLength != 3 {
		t.Fatalf("inclusive range report = %+v, want lengths 2 and 3", ranged)
	}

	openLower, err := service.Report(ReportFilter{Representation: RepresentationEnglish, MinLength: &minLength})
	if err != nil || openLower.DocumentCount != 2 {
		t.Fatalf("open lower-bound report = %+v, error %v; want two documents", openLower, err)
	}
	maxTwo := int64(2)
	openUpper, err := service.Report(ReportFilter{Representation: RepresentationEnglish, MaxLength: &maxTwo})
	if err != nil || openUpper.DocumentCount != 2 || openUpper.TotalLength != 2 {
		t.Fatalf("open upper-bound report = %+v, error %v; want zero and two length documents", openUpper, err)
	}

	single, err := service.Report(ReportFilter{Representation: RepresentationEnglish, DocumentID: &shortID})
	if err != nil {
		t.Fatalf("get single-document report: %v", err)
	}
	if single.DocumentCount != 1 || single.TotalLength != 2 || single.CharacterCounts["A"] != 2 || single.Documents[0].ID != shortID {
		t.Fatalf("single-document report = %+v, want the short document and its counts", single)
	}
}

func TestReportEmptyResultsAndInvalidFilters(t *testing.T) {
	service, _ := newTestService(t)
	zero := int64(0)
	empty, err := service.Report(ReportFilter{Representation: RepresentationEnglish, MinLength: &zero, MaxLength: &zero})
	if err != nil {
		t.Fatalf("get empty report: %v", err)
	}
	if empty.DocumentCount != 0 || empty.TotalLength != 0 || empty.MinLength != 0 || empty.MaxLength != 0 || empty.AverageLength != 0 || len(empty.Documents) != 0 || len(empty.CharacterCounts) != 0 {
		t.Fatalf("empty report = %+v, want zero-valued summary and empty collections", empty)
	}

	negative := int64(-1)
	positive := int64(1)
	zeroID := uint(0)
	for _, filter := range []ReportFilter{
		{Representation: "unknown"},
		{Representation: RepresentationEnglish, MinLength: &negative},
		{Representation: RepresentationEnglish, MaxLength: &negative},
		{Representation: RepresentationEnglish, MinLength: &positive, MaxLength: &zero},
		{Representation: RepresentationEnglish, DocumentID: &zeroID},
	} {
		if _, err := service.Report(filter); err == nil {
			t.Errorf("Report(%+v) succeeded, want invalid-filter error", filter)
		}
	}
}
