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

func TestGematriaPrimusPageAndRuneCalculatorPopup(t *testing.T) {
	app := fiber.New(fiber.Config{
		Views:       html.New("./views", ".templ"),
		ViewsLayout: "layouts/main",
	})
	registerAssets(app)
	routes.SetupUIRoutes(app)

	tests := []struct {
		path     string
		expected []string
	}{
		{
			path: "/gematria-primus",
			expected: []string{
				"Gematria Primus",
				`href="/gematria-primus"`,
				`src="/assets/files/images/GematrriaPrimus.jpg"`,
				"Gematria Primus rune and value chart",
			},
		},
		{
			path: "/runecalc",
			expected: []string{
				`data-bs-target="#gematriaPrimusModal"`,
				`id="gematriaPrimusModal"`,
				`class="modal-dialog modal-xl modal-dialog-scrollable"`,
				`src="/assets/files/images/GematrriaPrimus.jpg"`,
			},
		},
	}

	for _, pageTest := range tests {
		t.Run(pageTest.path, func(t *testing.T) {
			response, err := app.Test(httptest.NewRequest(http.MethodGet, pageTest.path, nil))
			if err != nil {
				t.Fatalf("request %s: %v", pageTest.path, err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK {
				body, _ := io.ReadAll(response.Body)
				t.Fatalf("status = %d, want %d; body: %s", response.StatusCode, http.StatusOK, body)
			}

			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatalf("read page: %v", err)
			}
			page := string(body)
			for _, expected := range pageTest.expected {
				if !strings.Contains(page, expected) {
					t.Errorf("page does not contain %q", expected)
				}
			}
		})
	}

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/assets/files/images/GematrriaPrimus.jpg", nil))
	if err != nil {
		t.Fatalf("request Gematria Primus image: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("image status = %d, want %d", response.StatusCode, http.StatusOK)
	}
	if contentType := response.Header.Get("Content-Type"); !strings.Contains(contentType, "image/jpeg") {
		t.Fatalf("image Content-Type = %q, want image/jpeg", contentType)
	}
	imageHeader := make([]byte, 2)
	if _, err := io.ReadFull(response.Body, imageHeader); err != nil {
		t.Fatalf("read JPEG header: %v", err)
	}
	if imageHeader[0] != 0xff || imageHeader[1] != 0xd8 {
		t.Fatalf("image does not start with JPEG signature: % x", imageHeader)
	}
}
