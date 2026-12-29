package sequences

import (
	"fmt"
	"math"
	"math/big"
)

const (
	MaxSequenceCount  = 500
	MaxSequenceOffset = 10000
)

// GenerateSequence returns the first count values of a supported sequence.
func GenerateSequence(sequence string, count int) ([]string, error) {
	if !isSupportedSequence(sequence) {
		return nil, fmt.Errorf("unsupported sequence %q", sequence)
	}
	if count < 1 || count > MaxSequenceCount {
		return nil, fmt.Errorf("count must be between 1 and %d", MaxSequenceCount)
	}

	if sequence == "primes" {
		return generatePrimes(count), nil
	}

	values := make([]string, count)
	switch sequence {
	case "fibonacci", "lucas", "pell":
		current, next := sequenceInitialTerms(sequence)
		for i := 0; i < count; i++ {
			values[i] = current.String()
			if sequence == "pell" {
				current, next = next, new(big.Int).Add(new(big.Int).Lsh(new(big.Int).Set(next), 1), current)
			} else {
				current, next = next, new(big.Int).Add(current, next)
			}
		}
	case "triangular", "squares", "cubes":
		for i := 0; i < count; i++ {
			n := big.NewInt(int64(i + 1))
			switch sequence {
			case "triangular":
				value := new(big.Int).Mul(n, new(big.Int).Add(new(big.Int).Set(n), big.NewInt(1)))
				values[i] = value.Div(value, big.NewInt(2)).String()
			case "squares":
				values[i] = new(big.Int).Mul(n, n).String()
			case "cubes":
				values[i] = new(big.Int).Mul(new(big.Int).Mul(n, n), n).String()
			}
		}
	case "powers-of-two":
		for i := 0; i < count; i++ {
			values[i] = new(big.Int).Lsh(big.NewInt(1), uint(i)).String()
		}
	case "factorials":
		value := big.NewInt(1)
		for i := 0; i < count; i++ {
			if i > 1 {
				value.Mul(value, big.NewInt(int64(i)))
			}
			values[i] = value.String()
		}
	}

	return values, nil
}

// SequenceValue returns the value at index using the selected zero- or one-based index base.
func SequenceValue(sequence string, index, indexBase int) (string, error) {
	if !isSupportedSequence(sequence) {
		return "", fmt.Errorf("unsupported sequence %q", sequence)
	}
	if indexBase != 0 && indexBase != 1 {
		return "", fmt.Errorf("index base must be 0 or 1")
	}
	if index < indexBase {
		return "", fmt.Errorf("index must be at least %d for the selected base", indexBase)
	}
	offset := index - indexBase
	if offset > MaxSequenceOffset {
		return "", fmt.Errorf("sequence offset must not exceed %d", MaxSequenceOffset)
	}

	if sequence == "primes" {
		return generatePrimes(offset + 1)[offset], nil
	}
	if sequence == "triangular" || sequence == "squares" || sequence == "cubes" {
		n := big.NewInt(int64(offset + 1))
		switch sequence {
		case "triangular":
			value := new(big.Int).Mul(n, new(big.Int).Add(new(big.Int).Set(n), big.NewInt(1)))
			return value.Div(value, big.NewInt(2)).String(), nil
		case "squares":
			return new(big.Int).Mul(n, n).String(), nil
		default:
			return new(big.Int).Mul(new(big.Int).Mul(n, n), n).String(), nil
		}
	}
	if sequence == "powers-of-two" {
		return new(big.Int).Lsh(big.NewInt(1), uint(offset)).String(), nil
	}
	if sequence == "factorials" {
		value := big.NewInt(1)
		for i := 2; i <= offset; i++ {
			value.Mul(value, big.NewInt(int64(i)))
		}
		return value.String(), nil
	}

	current, next := sequenceInitialTerms(sequence)
	for i := 0; i < offset; i++ {
		if sequence == "pell" {
			current, next = next, new(big.Int).Add(new(big.Int).Lsh(new(big.Int).Set(next), 1), current)
		} else {
			current, next = next, new(big.Int).Add(current, next)
		}
	}
	return current.String(), nil
}

func isSupportedSequence(sequence string) bool {
	switch sequence {
	case "primes", "fibonacci", "lucas", "triangular", "squares", "cubes", "powers-of-two", "factorials", "pell":
		return true
	default:
		return false
	}
}

func sequenceInitialTerms(sequence string) (*big.Int, *big.Int) {
	if sequence == "lucas" {
		return big.NewInt(2), big.NewInt(1)
	}
	return big.NewInt(0), big.NewInt(1)
}

func generatePrimes(count int) []string {
	limit := 15
	if count >= 6 {
		n := float64(count)
		limit = int(n*(math.Log(n)+math.Log(math.Log(n))) + 3)
	}
	for {
		composite := make([]bool, limit+1)
		primes := make([]string, 0, count)
		for candidate := 2; candidate <= limit; candidate++ {
			if composite[candidate] {
				continue
			}
			primes = append(primes, big.NewInt(int64(candidate)).String())
			if len(primes) == count {
				return primes
			}
			if candidate <= limit/candidate {
				for multiple := candidate * candidate; multiple <= limit; multiple += candidate {
					composite[multiple] = true
				}
			}
		}
		limit *= 2
	}
}
