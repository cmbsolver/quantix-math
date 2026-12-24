package sequences

import "math/big"

// PrimeTypes returns the supported prime classifications that apply to n.
// Large-number primality uses IsPrime's probable-prime test.
func PrimeTypes(n *big.Int) []string {
	types := make([]string, 0, 11)
	if n == nil || n.Sign() <= 0 || !IsPrime(n) {
		return types
	}

	types = append(types, "Prime")
	if IsEmirp(n) {
		types = append(types, "Emirp")
	}
	if IsCircularPrime(n) {
		types = append(types, "Circular Prime")
	}
	if isPalindromic(n) {
		types = append(types, "Palindromic Prime")
	}
	if hasPrimeNeighbor(n, 2) {
		types = append(types, "Twin Prime")
	}
	if hasPrimeNeighbor(n, 4) {
		types = append(types, "Cousin Prime")
	}
	if hasPrimeNeighbor(n, 6) {
		types = append(types, "Sexy Prime")
	}
	if IsPrime(new(big.Int).Add(new(big.Int).Lsh(new(big.Int).Set(n), 1), big.NewInt(1))) {
		types = append(types, "Sophie Germain Prime")
	}
	if isSafePrime(n) {
		types = append(types, "Safe Prime")
	}
	if isMersennePrime(n) {
		types = append(types, "Mersenne Prime")
	}
	if isFermatPrime(n) {
		types = append(types, "Fermat Prime")
	}

	return types
}

func isPalindromic(n *big.Int) bool {
	text := n.String()
	return text == reverseString(text)
}

func hasPrimeNeighbor(n *big.Int, distance int64) bool {
	step := big.NewInt(distance)
	for _, direction := range []int64{-1, 1} {
		neighbor := new(big.Int).Add(n, new(big.Int).Mul(step, big.NewInt(direction)))
		if neighbor.Sign() > 0 && IsPrime(neighbor) {
			return true
		}
	}
	return false
}

func isSafePrime(n *big.Int) bool {
	if n.Cmp(big.NewInt(3)) < 0 {
		return false
	}

	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(new(big.Int).Sub(new(big.Int).Set(n), big.NewInt(1)), big.NewInt(2), remainder)
	return remainder.Sign() == 0 && IsPrime(quotient)
}

func isMersennePrime(n *big.Int) bool {
	power := new(big.Int).Add(new(big.Int).Set(n), big.NewInt(1))
	if !isPowerOfTwo(power) {
		return false
	}
	exponent := big.NewInt(int64(power.BitLen() - 1))
	return IsPrime(exponent)
}

func isFermatPrime(n *big.Int) bool {
	power := new(big.Int).Sub(new(big.Int).Set(n), big.NewInt(1))
	if !isPowerOfTwo(power) {
		return false
	}
	exponent := big.NewInt(int64(power.BitLen() - 1))
	return isPowerOfTwo(exponent)
}

func isPowerOfTwo(n *big.Int) bool {
	if n.Sign() <= 0 {
		return false
	}
	previous := new(big.Int).Sub(new(big.Int).Set(n), big.NewInt(1))
	return new(big.Int).And(n, previous).Sign() == 0
}
