package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestGetSequenceHandlerReturnsSequenceTermsAsStrings(t *testing.T) {
	response := requestSequence(t, "/api/sequences?type=fibonacci&count=4&indexBase=1")
	if response.Type != "fibonacci" || response.IndexBase != 1 {
		t.Fatalf("response metadata = (%q, %d), want (fibonacci, 1)", response.Type, response.IndexBase)
	}
	want := []SequenceTerm{{Index: 1, Value: "0"}, {Index: 2, Value: "1"}, {Index: 3, Value: "1"}, {Index: 4, Value: "2"}}
	if len(response.Terms) != len(want) {
		t.Fatalf("term count = %d, want %d", len(response.Terms), len(want))
	}
	for i := range want {
		if response.Terms[i] != want[i] {
			t.Errorf("term %d = %+v, want %+v", i, response.Terms[i], want[i])
		}
	}
}

func TestGetSequenceHandlerLooksUpExactLargeValue(t *testing.T) {
	response := requestSequence(t, "/api/sequences?type=fibonacci&index=100&indexBase=0")
	want := SequenceTerm{Index: 100, Value: "354224848179261915075"}
	if len(response.Terms) != 1 || response.Terms[0] != want {
		t.Fatalf("lookup terms = %+v, want [%+v]", response.Terms, want)
	}
}

func TestGetSequenceHandlerRejectsInvalidRequests(t *testing.T) {
	requests := []string{
		"/api/sequences?count=3&indexBase=0",
		"/api/sequences?type=fibonacci&indexBase=0",
		"/api/sequences?type=fibonacci&count=3&index=1&indexBase=0",
		"/api/sequences?type=fibonacci&count=invalid&indexBase=0",
		"/api/sequences?type=fibonacci&count=0&indexBase=0",
		"/api/sequences?type=fibonacci&count=501&indexBase=0",
		"/api/sequences?type=unknown&count=3&indexBase=0",
		"/api/sequences?type=fibonacci&count=3&indexBase=2",
		"/api/sequences?type=fibonacci&count=3",
		"/api/sequences?type=fibonacci&index=0&indexBase=1",
		"/api/sequences?type=fibonacci&index=10001&indexBase=0",
		"/api/sequences?type=fibonacci&index=10002&indexBase=1",
	}
	for _, target := range requests {
		t.Run(target, func(t *testing.T) {
			response, err := sequenceApp().Test(httptest.NewRequest(http.MethodGet, target, nil))
			if err != nil {
				t.Fatalf("send request: %v", err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusBadRequest {
				body, _ := io.ReadAll(response.Body)
				t.Fatalf("status = %d, want %d; body: %s", response.StatusCode, http.StatusBadRequest, body)
			}
		})
	}
}

func requestSequence(t *testing.T, target string) SequenceResponse {
	t.Helper()
	response, err := sequenceApp().Test(httptest.NewRequest(http.MethodGet, target, nil))
	if err != nil {
		t.Fatalf("send sequence request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, want %d; body: %s", response.StatusCode, http.StatusOK, body)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read sequence response: %v", err)
	}
	var result SequenceResponse
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("decode sequence response: %v", err)
	}
	return result
}

func sequenceApp() *fiber.App {
	app := fiber.New()
	app.Get("/api/sequences", GetSequenceHandler)
	return app
}

func TestGetSequenceHandlerValuesAreJSONStrings(t *testing.T) {
	app := sequenceApp()
	request := httptest.NewRequest(http.MethodGet, "/api/sequences?type=factorials&index=21&indexBase=0", nil)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("send sequence request: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if !strings.Contains(string(body), `"value":"51090942171709440000"`) {
		t.Errorf("response should encode the value as an exact JSON string: %s", body)
	}
}
