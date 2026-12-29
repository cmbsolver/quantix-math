package api

import (
	"strconv"

	"quantix-math/pkg/sequences"

	"github.com/gofiber/fiber/v3"
)

type SequenceTerm struct {
	Index int    `json:"index"`
	Value string `json:"value"`
}

type SequenceResponse struct {
	Type      string         `json:"type"`
	IndexBase int            `json:"indexBase"`
	Terms     []SequenceTerm `json:"terms"`
}

// GetSequenceHandler returns generated sequence terms or a single term at an index.
func GetSequenceHandler(c fiber.Ctx) error {
	queries := c.Queries()
	sequence := queries["type"]
	if sequence == "" {
		return c.Status(fiber.StatusBadRequest).SendString("Sequence type is required")
	}

	indexBase, err := strconv.Atoi(queries["indexBase"])
	if err != nil || (indexBase != 0 && indexBase != 1) {
		return c.Status(fiber.StatusBadRequest).SendString("Index base must be 0 or 1")
	}

	countText, hasCount := queries["count"]
	indexText, hasIndex := queries["index"]
	if hasCount == hasIndex {
		return c.Status(fiber.StatusBadRequest).SendString("Provide exactly one of count or index")
	}

	response := SequenceResponse{
		Type:      sequence,
		IndexBase: indexBase,
		Terms:     make([]SequenceTerm, 0),
	}
	if hasCount {
		count, err := strconv.Atoi(countText)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).SendString("Count must be a whole number")
		}
		values, err := sequences.GenerateSequence(sequence, count)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).SendString(err.Error())
		}
		response.Terms = make([]SequenceTerm, len(values))
		for i, value := range values {
			response.Terms[i] = SequenceTerm{Index: indexBase + i, Value: value}
		}
	} else {
		index, err := strconv.Atoi(indexText)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).SendString("Index must be a whole number")
		}
		value, err := sequences.SequenceValue(sequence, index, indexBase)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).SendString(err.Error())
		}
		response.Terms = append(response.Terms, SequenceTerm{Index: index, Value: value})
	}

	return c.JSON(response)
}
