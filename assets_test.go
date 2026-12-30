package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestAssetsServed(t *testing.T) {
	app := fiber.New()
	registerAssets(app)

	assets := []struct {
		path        string
		contentType string
	}{
		{"favicon.ico", "icon"},
		{"bootstrap-5.3.8-dist/css/bootstrap.css", "text/css"},
		{"bootstrap-icons-1.13.1/bootstrap-icons.css", "text/css"},
		{"bootstrap-5.3.8-dist/js/bootstrap.min.js", "javascript"},
		{"js/runecalc-export.js", "javascript"},
		{"js/sequences.js", "javascript"},
		{"bootstrap-icons-1.13.1/fonts/bootstrap-icons.woff2", "font"},
	}

	for _, asset := range assets {
		t.Run(asset.path, func(t *testing.T) {
			response, err := app.Test(newAssetRequest(http.MethodGet, "/assets/"+asset.path))
			if err != nil {
				t.Fatalf("request asset: %v", err)
			}
			defer response.Body.Close()

			if response.StatusCode != http.StatusOK {
				t.Fatalf("GET status = %d, want %d", response.StatusCode, http.StatusOK)
			}
			if contentType := response.Header.Get("Content-Type"); !strings.Contains(contentType, asset.contentType) {
				t.Fatalf("Content-Type = %q, want it to contain %q", contentType, asset.contentType)
			}

			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatalf("read response body: %v", err)
			}
			want, err := os.ReadFile("assets/" + asset.path)
			if err != nil {
				t.Fatalf("read source asset: %v", err)
			}
			if !bytes.Equal(body, want) {
				t.Fatalf("response body does not match %s", asset.path)
			}
		})
	}

	t.Run("root favicon", func(t *testing.T) {
		response, err := app.Test(newAssetRequest(http.MethodGet, "/favicon.ico"))
		if err != nil {
			t.Fatalf("request favicon: %v", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("GET status = %d, want %d", response.StatusCode, http.StatusOK)
		}
		if contentType := response.Header.Get("Content-Type"); !strings.Contains(contentType, "icon") {
			t.Fatalf("Content-Type = %q, want an icon type", contentType)
		}
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("read favicon response: %v", err)
		}
		want, err := os.ReadFile("assets/favicon.ico")
		if err != nil {
			t.Fatalf("read source favicon: %v", err)
		}
		if !bytes.Equal(body, want) {
			t.Fatal("favicon response does not match assets/favicon.ico")
		}
	})

	t.Run("root favicon HEAD", func(t *testing.T) {
		response, err := app.Test(newAssetRequest(http.MethodHead, "/favicon.ico"))
		if err != nil {
			t.Fatalf("HEAD request: %v", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("HEAD status = %d, want %d", response.StatusCode, http.StatusOK)
		}
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("read HEAD response body: %v", err)
		}
		if len(body) != 0 {
			t.Fatalf("HEAD returned %d body bytes, want none", len(body))
		}
	})

	t.Run("layout references root favicon", func(t *testing.T) {
		layout, err := os.ReadFile("views/layouts/main.templ")
		if err != nil {
			t.Fatalf("read main layout: %v", err)
		}
		if !strings.Contains(string(layout), `href="/favicon.ico"`) {
			t.Fatal("main layout does not reference /favicon.ico")
		}
	})

	t.Run("HEAD", func(t *testing.T) {
		response, err := app.Test(newAssetRequest(http.MethodHead, "/assets/bootstrap-5.3.8-dist/css/bootstrap.css"))
		if err != nil {
			t.Fatalf("HEAD request: %v", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("HEAD status = %d, want %d", response.StatusCode, http.StatusOK)
		}
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("read HEAD response body: %v", err)
		}
		if len(body) != 0 {
			t.Fatalf("HEAD returned %d body bytes, want none", len(body))
		}
	})

	t.Run("missing asset", func(t *testing.T) {
		response, err := app.Test(newAssetRequest(http.MethodGet, "/assets/not-a-real-file.css"))
		if err != nil {
			t.Fatalf("request missing asset: %v", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("missing asset status = %d, want %d", response.StatusCode, http.StatusNotFound)
		}
	})
}

func newAssetRequest(method, target string) *http.Request {
	request, err := http.NewRequest(method, "http://localhost"+target, nil)
	if err != nil {
		panic(err)
	}
	return request
}
