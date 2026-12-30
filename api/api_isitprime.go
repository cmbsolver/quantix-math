package api

import (
	"fmt"
	"math/big"
	"quantix-math/pkg/sequences"

	"github.com/gofiber/fiber/v3"
)

type IsItPrimeRequest struct {
	Number string `json:"number"`
}

type IsItPrimeResponse struct {
	Number                     string   `json:"number"`
	IsPrime                    bool     `json:"isPrime"`
	IsEmirp                    bool     `json:"isEmirp"`
	IsCircularPrime            bool     `json:"isCircularPrime"`
	IsSemiprime                bool     `json:"isSemiprime"`
	PrimeTypes                 []string `json:"primeTypes"`
	TwinPrimePartners          []string `json:"twinPrimePartners"`
	CousinPrimePartners        []string `json:"cousinPrimePartners"`
	SexyPrimePartners          []string `json:"sexyPrimePartners"`
	EmirpPrimePartners         []string `json:"emirpPrimePartners"`
	CircularPrimePartners      []string `json:"circularPrimePartners"`
	SophieGermainPrimePartners []string `json:"sophieGermainPrimePartners"`
	SafePrimePartners          []string `json:"safePrimePartners"`
}

// GetIsItPrimeHandler handles the prime check request
// @Summary Check a number's prime classifications
// @Description Returns matching supported prime types and partners for twin, cousin, sexy, emirp, circular, Sophie Germain, and safe primes, and whether the number is semiprime
// @Tags Math
// @Accept  json
// @Produce  json
// @Param   request  body      IsItPrimeRequest  true  "Prime Check Request"
// @Success 200      {object}  IsItPrimeResponse
// @Failure 400      {string}  string "Invalid request body or number"
// @Router /api/prime [post]
func GetIsItPrimeHandler(c fiber.Ctx) error {
	var req IsItPrimeRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("Invalid request body")
	}

	if req.Number == "" {
		return c.Status(fiber.StatusBadRequest).SendString("Number is required")
	}

	number := new(big.Int)
	number, ok := number.SetString(req.Number, 10)
	if !ok {
		fmt.Printf("Invalid max number: %s\n", req.Number)
		return c.Status(fiber.StatusBadRequest).SendString("Invalid number")
	}

	isPrime := sequences.IsPrime(number)
	isEmirp := sequences.IsEmirp(number)
	isCircularPrime := sequences.IsCircularPrime(number)
	isSemiPrime := !isPrime && sequences.IsSemiPrime(number)
	primeTypes := sequences.PrimeTypes(number)
	twinPartners := primeNeighborValues(number, 2, isPrime)
	cousinPartners := primeNeighborValues(number, 4, isPrime)
	sexyPartners := primeNeighborValues(number, 6, isPrime)
	emirpPartners := emirpPrimePartnerValues(number, isEmirp)
	circularPartners := circularPrimePartnerValues(number, isCircularPrime)
	sophieGermainPartners := sophieGermainPrimePartnerValues(number, isPrime)
	safePartners := safePrimePartnerValues(number, isPrime)

	response := &IsItPrimeResponse{
		Number:                     req.Number,
		IsPrime:                    isPrime,
		IsEmirp:                    isEmirp,
		IsCircularPrime:            isCircularPrime,
		IsSemiprime:                isSemiPrime,
		PrimeTypes:                 primeTypes,
		TwinPrimePartners:          twinPartners,
		CousinPrimePartners:        cousinPartners,
		SexyPrimePartners:          sexyPartners,
		EmirpPrimePartners:         emirpPartners,
		CircularPrimePartners:      circularPartners,
		SophieGermainPrimePartners: sophieGermainPartners,
		SafePrimePartners:          safePartners,
	}

	return c.JSON(response)
}

func primeNeighborValues(number *big.Int, distance int64, isPrime bool) []string {
	partners := make([]string, 0, 2)
	if !isPrime {
		return partners
	}

	for _, offset := range []int64{-distance, distance} {
		neighbor := new(big.Int).Add(new(big.Int).Set(number), big.NewInt(offset))
		if neighbor.Sign() > 0 && sequences.IsPrime(neighbor) {
			partners = append(partners, neighbor.String())
		}
	}
	return partners
}

func emirpPrimePartnerValues(number *big.Int, isEmirp bool) []string {
	partners := make([]string, 0, 1)
	if !isEmirp {
		return partners
	}

	reversed := []byte(number.String())
	for left, right := 0, len(reversed)-1; left < right; left, right = left+1, right-1 {
		reversed[left], reversed[right] = reversed[right], reversed[left]
	}
	partner, ok := new(big.Int).SetString(string(reversed), 10)
	if ok && partner.Cmp(number) != 0 && sequences.IsPrime(partner) {
		partners = append(partners, partner.String())
	}
	return partners
}

func circularPrimePartnerValues(number *big.Int, isCircularPrime bool) []string {
	partners := make([]string, 0)
	if !isCircularPrime {
		return partners
	}

	text := number.String()
	seen := make(map[string]struct{}, len(text))
	for i := 1; i < len(text); i++ {
		rotation := text[i:] + text[:i]
		if rotation == text {
			continue
		}
		if _, ok := seen[rotation]; ok {
			continue
		}
		seen[rotation] = struct{}{}

		partner, ok := new(big.Int).SetString(rotation, 10)
		if ok && partner.Sign() > 0 && sequences.IsPrime(partner) {
			partners = append(partners, partner.String())
		}
	}
	return partners
}

func sophieGermainPrimePartnerValues(number *big.Int, isPrime bool) []string {
	partners := make([]string, 0, 1)
	if !isPrime {
		return partners
	}

	partner := new(big.Int).Add(new(big.Int).Lsh(new(big.Int).Set(number), 1), big.NewInt(1))
	if sequences.IsPrime(partner) {
		partners = append(partners, partner.String())
	}
	return partners
}

func safePrimePartnerValues(number *big.Int, isPrime bool) []string {
	partners := make([]string, 0, 1)
	if !isPrime || number.Cmp(big.NewInt(3)) < 0 {
		return partners
	}

	partner := new(big.Int).Sub(new(big.Int).Set(number), big.NewInt(1))
	partner.Quo(partner, big.NewInt(2))
	if sequences.IsPrime(partner) {
		partners = append(partners, partner.String())
	}
	return partners
}
