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
	Number            string   `json:"number"`
	IsPrime           bool     `json:"isPrime"`
	IsEmirp           bool     `json:"isEmirp"`
	IsCircularPrime   bool     `json:"isCircularPrime"`
	IsSemiprime       bool     `json:"isSemiprime"`
	PrimeTypes        []string `json:"primeTypes"`
	TwinPrimePartners []string `json:"twinPrimePartners"`
	SexyPrimePartners []string `json:"sexyPrimePartners"`
}

// GetIsItPrimeHandler handles the prime check request
// @Summary Check a number's prime classifications
// @Description Returns matching supported prime types, twin and sexy prime partners, and whether the number is semiprime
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
	sexyPartners := primeNeighborValues(number, 6, isPrime)

	response := &IsItPrimeResponse{
		Number:            req.Number,
		IsPrime:           isPrime,
		IsEmirp:           isEmirp,
		IsCircularPrime:   isCircularPrime,
		IsSemiprime:       isSemiPrime,
		PrimeTypes:        primeTypes,
		TwinPrimePartners: twinPartners,
		SexyPrimePartners: sexyPartners,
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
