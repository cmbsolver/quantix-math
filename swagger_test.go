package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestSwaggerUIIsServed(t *testing.T) {
	app := fiber.New()
	registerSwagger(app)

	request := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("request Swagger UI: %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("Swagger UI status = %d, want %d; body: %s", response.StatusCode, http.StatusOK, body)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read Swagger UI response: %v", err)
	}
	if !strings.Contains(string(body), "Swagger UI") {
		t.Fatalf("Swagger UI response does not contain its title")
	}
}
