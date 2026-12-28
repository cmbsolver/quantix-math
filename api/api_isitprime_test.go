package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestGetIsItPrimeHandlerReturnsPrimeTypes(t *testing.T) {
	response := requestPrimeCheck(t, `{"number":"13"}`)
	if !response.IsPrime || !response.IsEmirp || !response.IsCircularPrime {
		t.Fatalf("prime flags = prime:%t emirp:%t circular:%t, want all true", response.IsPrime, response.IsEmirp, response.IsCircularPrime)
	}
	want := []string{"Prime", "Emirp", "Circular Prime", "Twin Prime", "Cousin Prime", "Sexy Prime"}
	if !reflect.DeepEqual(response.PrimeTypes, want) {
		t.Fatalf("prime types = %v, want %v", response.PrimeTypes, want)
	}
}

func TestGetIsItPrimeHandlerKeepsSemiprimeSeparate(t *testing.T) {
	response := requestPrimeCheck(t, `{"number":"15"}`)
	if response.IsPrime {
		t.Fatal("15 should not be prime")
	}
	if !response.IsSemiprime {
		t.Fatal("15 should be reported as semiprime")
	}
	if len(response.PrimeTypes) != 0 {
		t.Fatalf("composite prime types = %v, want none", response.PrimeTypes)
	}
}

func TestGetIsItPrimeHandlerRejectsMalformedBody(t *testing.T) {
	app := fiber.New()
	app.Post("/api/prime", GetIsItPrimeHandler)

	request := httptest.NewRequest(http.MethodPost, "/api/prime", strings.NewReader(`{"number":`))
	request.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("send malformed prime check request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("malformed request status = %d, want %d; body: %s", response.StatusCode, http.StatusBadRequest, body)
	}
}

func requestPrimeCheck(t *testing.T, body string) IsItPrimeResponse {
	t.Helper()
	app := fiber.New()
	app.Post("/api/prime", GetIsItPrimeHandler)

	request := httptest.NewRequest(http.MethodPost, "/api/prime", strings.NewReader(body))
	request.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("send prime check request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("prime check status = %d, want %d; body: %s", response.StatusCode, http.StatusOK, body)
	}

	var result IsItPrimeResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode prime check response: %v", err)
	}
	return result
}
