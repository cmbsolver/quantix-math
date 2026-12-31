package routes

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/template/html/v2"
)

func TestDocumentImporterPageRendersInMainLayout(t *testing.T) {
	app := fiber.New(fiber.Config{
		Views:       html.New("../views", ".templ"),
		ViewsLayout: "layouts/main",
	})
	SetupUIRoutes(app)

	response, err := app.Test(httptest.NewRequest("GET", "/documents", nil))
	if err != nil {
		t.Fatalf("request document importer page: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read document importer page: %v", err)
	}
	if response.StatusCode != fiber.StatusOK {
		t.Fatalf("page status = %d, want %d", response.StatusCode, fiber.StatusOK)
	}
	for _, expected := range []string{"Document Importer", "documentUploadForm", "/api/documents/imports", "resetDocumentTablesButton", "Reset all document imports", "checkpoints DuckDB to reclaim unused database space", "Document Importer</a>"} {
		if !strings.Contains(string(body), expected) {
			t.Errorf("rendered page does not contain %q", expected)
		}
	}
}

func TestDocumentReportsPageRendersFiltersAndNavigation(t *testing.T) {
	app := fiber.New(fiber.Config{
		Views:       html.New("../views", ".templ"),
		ViewsLayout: "layouts/main",
	})
	SetupUIRoutes(app)

	response, err := app.Test(httptest.NewRequest("GET", "/document-reports", nil))
	if err != nil {
		t.Fatalf("request document reports page: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read document reports page: %v", err)
	}
	if response.StatusCode != fiber.StatusOK {
		t.Fatalf("page status = %d, want %d", response.StatusCode, fiber.StatusOK)
	}
	for _, expected := range []string{
		"Document Reports",
		"reportRepresentation",
		"reportDocument",
		"reportMinLength",
		"reportMaxLength",
		"/api/documents/report",
		"Document Reports</a>",
	} {
		if !strings.Contains(string(body), expected) {
			t.Errorf("rendered page does not contain %q", expected)
		}
	}
}
