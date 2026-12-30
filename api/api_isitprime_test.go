package api

import (
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"quantix-math/pkg/sequences"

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

func TestGetIsItPrimeHandlerReturnsPrimePartners(t *testing.T) {
	tests := []struct {
		name                  string
		number                string
		isPrime               bool
		twinPartners          []string
		cousinPartners        []string
		sexyPartners          []string
		emirpPartners         []string
		circularPartners      []string
		sophieGermainPartners []string
		safePartners          []string
	}{
		{name: "partners on both sides", number: "13", isPrime: true, twinPartners: []string{"11"}, cousinPartners: []string{"17"}, sexyPartners: []string{"7", "19"}, emirpPartners: []string{"31"}, circularPartners: []string{"31"}, sophieGermainPartners: []string{}, safePartners: []string{}},
		{name: "safe and Sophie Germain prime", number: "5", isPrime: true, twinPartners: []string{"3", "7"}, cousinPartners: []string{}, sexyPartners: []string{"11"}, emirpPartners: []string{}, circularPartners: []string{}, sophieGermainPartners: []string{"11"}, safePartners: []string{"2"}},
		{name: "circular rotations are distinct", number: "197", isPrime: true, twinPartners: []string{"199"}, cousinPartners: []string{"193"}, sexyPartners: []string{"191"}, emirpPartners: []string{}, circularPartners: []string{"971", "719"}, sophieGermainPartners: []string{}, safePartners: []string{}},
		{name: "repeated circular rotation is not its own partner", number: "11", isPrime: true, twinPartners: []string{"13"}, cousinPartners: []string{"7"}, sexyPartners: []string{"5", "17"}, emirpPartners: []string{}, circularPartners: []string{}, sophieGermainPartners: []string{"23"}, safePartners: []string{"5"}},
		{name: "single-digit Sophie Germain prime", number: "2", isPrime: true, twinPartners: []string{}, cousinPartners: []string{}, sexyPartners: []string{}, emirpPartners: []string{}, circularPartners: []string{}, sophieGermainPartners: []string{"5"}, safePartners: []string{}},
		{name: "composite", number: "15", isPrime: false, twinPartners: []string{}, cousinPartners: []string{}, sexyPartners: []string{}, emirpPartners: []string{}, circularPartners: []string{}, sophieGermainPartners: []string{}, safePartners: []string{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var response struct {
				IsPrime                    bool     `json:"isPrime"`
				TwinPrimePartners          []string `json:"twinPrimePartners"`
				CousinPrimePartners        []string `json:"cousinPrimePartners"`
				SexyPrimePartners          []string `json:"sexyPrimePartners"`
				EmirpPrimePartners         []string `json:"emirpPrimePartners"`
				CircularPrimePartners      []string `json:"circularPrimePartners"`
				SophieGermainPrimePartners []string `json:"sophieGermainPrimePartners"`
				SafePrimePartners          []string `json:"safePrimePartners"`
			}
			if err := json.Unmarshal(requestPrimeCheckBody(t, `{"number":"`+test.number+`"}`), &response); err != nil {
				t.Fatalf("decode prime partner response: %v", err)
			}
			if response.IsPrime != test.isPrime {
				t.Fatalf("isPrime = %t, want %t for %s", response.IsPrime, test.isPrime, test.number)
			}
			if !reflect.DeepEqual(response.TwinPrimePartners, test.twinPartners) {
				t.Errorf("twin partners = %v, want %v", response.TwinPrimePartners, test.twinPartners)
			}
			if !reflect.DeepEqual(response.CousinPrimePartners, test.cousinPartners) {
				t.Errorf("cousin partners = %v, want %v", response.CousinPrimePartners, test.cousinPartners)
			}
			if !reflect.DeepEqual(response.SexyPrimePartners, test.sexyPartners) {
				t.Errorf("sexy partners = %v, want %v", response.SexyPrimePartners, test.sexyPartners)
			}
			if !reflect.DeepEqual(response.EmirpPrimePartners, test.emirpPartners) {
				t.Errorf("emirp partners = %v, want %v", response.EmirpPrimePartners, test.emirpPartners)
			}
			if !reflect.DeepEqual(response.CircularPrimePartners, test.circularPartners) {
				t.Errorf("circular partners = %v, want %v", response.CircularPrimePartners, test.circularPartners)
			}
			if !reflect.DeepEqual(response.SophieGermainPrimePartners, test.sophieGermainPartners) {
				t.Errorf("Sophie Germain partners = %v, want %v", response.SophieGermainPrimePartners, test.sophieGermainPartners)
			}
			if !reflect.DeepEqual(response.SafePrimePartners, test.safePartners) {
				t.Errorf("safe partners = %v, want %v", response.SafePrimePartners, test.safePartners)
			}
		})
	}
}

func TestGetIsItPrimeHandlerKeepsLargePartnerValuesExact(t *testing.T) {
	prime, ok := new(big.Int).SetString("170141183460469231731687303715884105727", 10)
	if !ok {
		t.Fatal("parse Mersenne prime")
	}
	response := requestPrimeCheck(t, `{"number":"`+prime.String()+`"}`)
	if !response.IsPrime {
		t.Fatal("test input should be prime")
	}
	if response.IsSemiprime {
		t.Fatal("prime input should not be semiprime")
	}
	if want := primePartners(prime, 2); !reflect.DeepEqual(response.TwinPrimePartners, want) {
		t.Errorf("large twin partners = %v, want %v", response.TwinPrimePartners, want)
	}
	if want := primePartners(prime, 6); !reflect.DeepEqual(response.SexyPrimePartners, want) {
		t.Errorf("large sexy partners = %v, want %v", response.SexyPrimePartners, want)
	}
	if response.CousinPrimePartners == nil || response.EmirpPrimePartners == nil || response.CircularPrimePartners == nil || response.SophieGermainPrimePartners == nil || response.SafePrimePartners == nil {
		t.Fatal("large prime partner arrays should be empty arrays, not null")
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
	var result IsItPrimeResponse
	if err := json.Unmarshal(requestPrimeCheckBody(t, body), &result); err != nil {
		t.Fatalf("decode prime check response: %v", err)
	}
	return result
}

func requestPrimeCheckBody(t *testing.T, body string) []byte {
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

	result, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read prime check response: %v", err)
	}
	return result
}

func primePartners(prime *big.Int, distance int64) []string {
	partners := make([]string, 0, 2)
	for _, offset := range []int64{-distance, distance} {
		neighbor := new(big.Int).Add(new(big.Int).Set(prime), big.NewInt(offset))
		if neighbor.Sign() > 0 && sequences.IsPrime(neighbor) {
			partners = append(partners, neighbor.String())
		}
	}
	return partners
}
