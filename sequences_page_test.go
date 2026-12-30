package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quantix-math/routes"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/template/html/v2"
)

func TestSequencesPageRendersWithNavigationAndScript(t *testing.T) {
	app := fiber.New(fiber.Config{
		Views:       html.New("./views", ".templ"),
		ViewsLayout: "layouts/main",
	})
	registerAssets(app)
	routes.SetupUIRoutes(app)

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/sequences", nil))
	if err != nil {
		t.Fatalf("request sequences page: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("sequences page status = %d, want %d; body: %s", response.StatusCode, http.StatusOK, body)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read sequences page: %v", err)
	}
	page := string(body)
	for _, expected := range []string{
		"Sequence Explorer",
		`href="/sequences"`,
		`/assets/js/sequences.js`,
		"Fibonacci",
		"Lucas",
		"Pell",
		`id="sequenceMode"`,
		`id="sequenceIndex"`,
		"Zero-based (first position 0)",
		"One-based (first position 1)",
		"the first sequence member is position 0",
	} {
		if !strings.Contains(page, expected) {
			t.Errorf("sequences page does not contain %q", expected)
		}
	}

	assetResponse, err := app.Test(httptest.NewRequest(http.MethodGet, "/assets/js/sequences.js", nil))
	if err != nil {
		t.Fatalf("request sequence script: %v", err)
	}
	defer assetResponse.Body.Close()
	if assetResponse.StatusCode != http.StatusOK {
		t.Fatalf("sequence script status = %d, want %d", assetResponse.StatusCode, http.StatusOK)
	}
}
