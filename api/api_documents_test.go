package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"quantix-math/pkg/db"
	"quantix-math/pkg/documents"

	"github.com/gofiber/fiber/v3"
)

func TestDocumentImportRoutesUploadStatusHistoryAndRead(t *testing.T) {
	connection, err := db.OpenConnection(filepath.Join(t.TempDir(), "api-documents.duckdb"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.CloseConnection(connection); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	service, err := documents.NewService(connection)
	if err != nil {
		t.Fatalf("create document service: %v", err)
	}

	app := fiber.New(fiber.Config{StreamRequestBody: true, DisablePreParseMultipartForm: true})
	RegisterDocumentRoutes(app.Group("/api"), service)
	emptyHistoryResponse := performDocumentRequest(t, app, http.MethodGet, "/api/documents/imports", nil)
	var emptyHistory []documents.ImportJob
	if err := json.NewDecoder(emptyHistoryResponse.Body).Decode(&emptyHistory); err != nil {
		emptyHistoryResponse.Body.Close()
		t.Fatalf("decode empty import history: %v", err)
	}
	emptyHistoryResponse.Body.Close()
	if emptyHistory == nil || len(emptyHistory) != 0 {
		t.Fatalf("empty import history = %#v, want an empty array", emptyHistory)
	}
	archive := append(make([]byte, 5<<20), makeDocumentTestZIP(t, "nested/test.txt", "Aa!? 42")...)
	request := uploadDocumentRequest(t, "library.zip", archive)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("upload archive request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != fiber.StatusAccepted {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("upload status = %d, body %s; want %d", response.StatusCode, body, fiber.StatusAccepted)
	}
	var created documents.ImportJob
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}

	job := waitForHTTPJob(t, app, created.ID)
	if job.Status != documents.JobStatusCompleted || job.TotalDocuments != 1 || job.ProcessedDocuments != 1 {
		t.Fatalf("job status response = %+v, want completed 1/1", job)
	}
	if job.TotalOriginalAlpha != 2 || job.TotalRuneglishAlpha != 2 {
		t.Fatalf("job alphabet totals = original %d, Runeglish %d; want 2 each", job.TotalOriginalAlpha, job.TotalRuneglishAlpha)
	}

	historyResponse := performDocumentRequest(t, app, http.MethodGet, "/api/documents/imports", nil)
	var history []documents.ImportJob
	if err := json.NewDecoder(historyResponse.Body).Decode(&history); err != nil {
		historyResponse.Body.Close()
		t.Fatalf("decode import history: %v", err)
	}
	historyResponse.Body.Close()
	if len(history) != 1 || history[0].ID != created.ID {
		t.Fatalf("history = %+v, want the uploaded job", history)
	}

	listResponse := performDocumentRequest(t, app, http.MethodGet, "/api/documents/imports/"+idString(created.ID)+"/documents", nil)
	var summaries []documents.DocumentSummary
	if err := json.NewDecoder(listResponse.Body).Decode(&summaries); err != nil {
		listResponse.Body.Close()
		t.Fatalf("decode document summaries: %v", err)
	}
	listResponse.Body.Close()
	if len(summaries) != 1 || summaries[0].RelativePath != "nested/test.txt" {
		t.Fatalf("document summaries = %+v, want nested test path", summaries)
	}

	detailResponse := performDocumentRequest(t, app, http.MethodGet, "/api/documents/"+idString(summaries[0].ID), nil)
	var detail documents.DocumentDetail
	if err := json.NewDecoder(detailResponse.Body).Decode(&detail); err != nil {
		detailResponse.Body.Close()
		t.Fatalf("decode document detail: %v", err)
	}
	detailResponse.Body.Close()
	if detail.Original.Text != "Aa!? 42" || detail.OriginalCounts["A"] != 2 || detail.Runeglish.AlphaCount != 2 || detail.Rune.SymbolCount != 2 {
		t.Fatalf("document detail = %+v, want stored text and counts", detail)
	}

	reportResponse := performDocumentRequest(t, app, http.MethodGet, "/api/documents/report?representation=english", nil)
	if reportResponse.StatusCode != fiber.StatusOK {
		body, _ := io.ReadAll(reportResponse.Body)
		reportResponse.Body.Close()
		t.Fatalf("report status = %d, body %s; want 200", reportResponse.StatusCode, body)
	}
	var report documents.ReportResult
	if err := json.NewDecoder(reportResponse.Body).Decode(&report); err != nil {
		reportResponse.Body.Close()
		t.Fatalf("decode report: %v", err)
	}
	reportResponse.Body.Close()
	if report.Representation != documents.RepresentationEnglish || report.DocumentCount != 1 || report.TotalLength != 2 || report.CharacterCounts["A"] != 2 {
		t.Fatalf("report = %+v, want one English document with two As", report)
	}

	filteredReport := performDocumentRequest(t, app, http.MethodGet, "/api/documents/report?documentId="+idString(summaries[0].ID)+"&minLength=2&maxLength=2", nil)
	var filteredResult documents.ReportResult
	if err := json.NewDecoder(filteredReport.Body).Decode(&filteredResult); err != nil {
		filteredReport.Body.Close()
		t.Fatalf("decode filtered report: %v", err)
	}
	filteredReport.Body.Close()
	if filteredReport.StatusCode != fiber.StatusOK || filteredResult.DocumentCount != 1 || filteredResult.Documents[0].ID != summaries[0].ID {
		t.Fatalf("filtered report status = %d, report = %+v; want selected document", filteredReport.StatusCode, filteredResult)
	}

	for _, target := range []string{
		"/api/documents/report?representation=invalid",
		"/api/documents/report?documentId=nope",
		"/api/documents/report?minLength=-1",
		"/api/documents/report?maxLength=not-a-number",
		"/api/documents/report?minLength=3&maxLength=2",
	} {
		invalidReport, err := app.Test(httptest.NewRequest(http.MethodGet, target, nil))
		if err != nil {
			t.Fatalf("invalid report request %s: %v", target, err)
		}
		invalidReport.Body.Close()
		if invalidReport.StatusCode != fiber.StatusBadRequest {
			t.Errorf("invalid report request %s status = %d, want 400", target, invalidReport.StatusCode)
		}
	}

	missingRequest := httptest.NewRequest(http.MethodGet, "/api/documents/imports/999999", nil)
	missingResponse, err := app.Test(missingRequest)
	if err != nil {
		t.Fatalf("missing import request: %v", err)
	}
	missingResponse.Body.Close()
	if missingResponse.StatusCode != fiber.StatusNotFound {
		t.Fatalf("missing import status = %d, want 404", missingResponse.StatusCode)
	}

	badUpload, err := app.Test(uploadDocumentRequest(t, "notes.txt", []byte("not an archive")))
	if err != nil {
		t.Fatalf("unsupported upload request: %v", err)
	}
	badUpload.Body.Close()
	if badUpload.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("unsupported upload status = %d, want 400", badUpload.StatusCode)
	}

	resetResponse, err := app.Test(httptest.NewRequest(http.MethodDelete, "/api/documents", nil))
	if err != nil {
		t.Fatalf("reset document tables request: %v", err)
	}
	resetResponse.Body.Close()
	if resetResponse.StatusCode != fiber.StatusNoContent {
		t.Fatalf("reset status = %d, want %d", resetResponse.StatusCode, fiber.StatusNoContent)
	}
	repeatedReset, err := app.Test(httptest.NewRequest(http.MethodDelete, "/api/documents", nil))
	if err != nil {
		t.Fatalf("repeat reset document tables request: %v", err)
	}
	repeatedReset.Body.Close()
	if repeatedReset.StatusCode != fiber.StatusNoContent {
		t.Fatalf("repeated reset status = %d, want %d", repeatedReset.StatusCode, fiber.StatusNoContent)
	}
	resetHistory := performDocumentRequest(t, app, http.MethodGet, "/api/documents/imports", nil)
	var jobsAfterReset []documents.ImportJob
	if err := json.NewDecoder(resetHistory.Body).Decode(&jobsAfterReset); err != nil {
		resetHistory.Body.Close()
		t.Fatalf("decode history after reset: %v", err)
	}
	resetHistory.Body.Close()
	if len(jobsAfterReset) != 0 {
		t.Fatalf("history after reset = %+v, want empty history", jobsAfterReset)
	}
}

func TestDocumentResetErrorResponseDistinguishesCompactionFailure(t *testing.T) {
	status, message := documentResetErrorResponse(fmt.Errorf("checkpoint failure: %w", documents.ErrResetCompaction))
	if status != fiber.StatusInternalServerError {
		t.Fatalf("compaction failure status = %d, want %d", status, fiber.StatusInternalServerError)
	}
	if message != "Document tables were reset, but database compaction failed. Retry reset to reclaim the space." {
		t.Fatalf("compaction failure message = %q, want explicit committed-reset status", message)
	}

	status, message = documentResetErrorResponse(documents.ErrImportsActive)
	if status != fiber.StatusConflict || message != documents.ErrImportsActive.Error() {
		t.Fatalf("active-import reset response = %d, %q; want conflict and active-import error", status, message)
	}
}

func waitForHTTPJob(t *testing.T, app *fiber.App, id uint) documents.ImportJob {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		response := performDocumentRequest(t, app, http.MethodGet, "/api/documents/imports/"+idString(id), nil)
		var job documents.ImportJob
		err := json.NewDecoder(response.Body).Decode(&job)
		response.Body.Close()
		if err != nil {
			t.Fatalf("decode job response: %v", err)
		}
		if job.Status == documents.JobStatusCompleted || job.Status == documents.JobStatusFailed || job.Status == documents.JobStatusInterrupted {
			return job
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %d did not finish in time", id)
	return documents.ImportJob{}
}

func performDocumentRequest(t *testing.T, app *fiber.App, method, target string, body io.Reader) *http.Response {
	t.Helper()
	request := httptest.NewRequest(method, target, body)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		responseBody, _ := io.ReadAll(response.Body)
		response.Body.Close()
		t.Fatalf("%s %s returned %d: %s", method, target, response.StatusCode, responseBody)
	}
	return response
}

func uploadDocumentRequest(t *testing.T, filename string, archive []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("archive", filename)
	if err != nil {
		t.Fatalf("create multipart archive field: %v", err)
	}
	if _, err := part.Write(archive); err != nil {
		t.Fatalf("write multipart archive field: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/documents/imports", &body)
	request.Header.Set(fiber.HeaderContentType, writer.FormDataContentType())
	return request
}

func makeDocumentTestZIP(t *testing.T, path, text string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	entry, err := writer.Create(path)
	if err != nil {
		t.Fatalf("create zip entry: %v", err)
	}
	if _, err := entry.Write([]byte(text)); err != nil {
		t.Fatalf("write zip entry: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	return buffer.Bytes()
}

func idString(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}
