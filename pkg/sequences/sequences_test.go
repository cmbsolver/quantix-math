package sequences

import (
	"reflect"
	"testing"
)

func TestGenerateSequenceDocumentedPrefixes(t *testing.T) {
	tests := []struct {
		sequence string
		count    int
		want     []string
	}{
		{"primes", 10, []string{"2", "3", "5", "7", "11", "13", "17", "19", "23", "29"}},
		{"fibonacci", 10, []string{"0", "1", "1", "2", "3", "5", "8", "13", "21", "34"}},
		{"lucas", 10, []string{"2", "1", "3", "4", "7", "11", "18", "29", "47", "76"}},
		{"triangular", 6, []string{"1", "3", "6", "10", "15", "21"}},
		{"squares", 6, []string{"1", "4", "9", "16", "25", "36"}},
		{"cubes", 6, []string{"1", "8", "27", "64", "125", "216"}},
		{"powers-of-two", 8, []string{"1", "2", "4", "8", "16", "32", "64", "128"}},
		{"factorials", 7, []string{"1", "1", "2", "6", "24", "120", "720"}},
		{"pell", 8, []string{"0", "1", "2", "5", "12", "29", "70", "169"}},
	}

	for _, test := range tests {
		t.Run(test.sequence, func(t *testing.T) {
			got, err := GenerateSequence(test.sequence, test.count)
			if err != nil {
				t.Fatalf("GenerateSequence() error = %v", err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("GenerateSequence() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestGenerateSequencePreservesExactLargeValues(t *testing.T) {
	fibonacci, err := GenerateSequence("fibonacci", 101)
	if err != nil {
		t.Fatalf("GenerateSequence(fibonacci) error = %v", err)
	}
	if got, want := fibonacci[100], "354224848179261915075"; got != want {
		t.Errorf("Fibonacci[100] = %s, want %s", got, want)
	}

	factorials, err := GenerateSequence("factorials", 22)
	if err != nil {
		t.Fatalf("GenerateSequence(factorials) error = %v", err)
	}
	if got, want := factorials[21], "51090942171709440000"; got != want {
		t.Errorf("21! = %s, want %s", got, want)
	}
}

func TestSequenceValueMatchesGeneratedValuesForBothBases(t *testing.T) {
	for _, sequence := range []string{"primes", "fibonacci", "lucas", "triangular", "squares", "cubes", "powers-of-two", "factorials", "pell"} {
		values, err := GenerateSequence(sequence, 10)
		if err != nil {
			t.Fatalf("GenerateSequence(%s) error = %v", sequence, err)
		}
		for offset, want := range values {
			for _, base := range []int{0, 1} {
				got, err := SequenceValue(sequence, offset+base, base)
				if err != nil {
					t.Fatalf("SequenceValue(%s, %d, %d) error = %v", sequence, offset+base, base, err)
				}
				if got != want {
					t.Errorf("SequenceValue(%s, %d, %d) = %s, want %s", sequence, offset+base, base, got, want)
				}
			}
		}
	}
}

func TestSequenceValueAtUpperOffset(t *testing.T) {
	got, err := SequenceValue("fibonacci", MaxSequenceOffset, 0)
	if err != nil {
		t.Fatalf("SequenceValue() at maximum offset error = %v", err)
	}
	if len(got) < 2000 {
		t.Errorf("Fibonacci value at offset %d has %d digits, want a value beyond 64 bits", MaxSequenceOffset, len(got))
	}
}

func TestSequenceRejectsUnsupportedAndOutOfRangeInputs(t *testing.T) {
	for _, count := range []int{0, -1, MaxSequenceCount + 1} {
		if _, err := GenerateSequence("fibonacci", count); err == nil {
			t.Errorf("GenerateSequence(fibonacci, %d) should fail", count)
		}
	}
	if _, err := GenerateSequence("not-a-sequence", 1); err == nil {
		t.Error("GenerateSequence() with unsupported sequence should fail")
	}
	for _, test := range []struct {
		index int
		base  int
	}{{0, 1}, {-1, 0}, {2, 2}, {MaxSequenceOffset + 1, 0}, {MaxSequenceOffset + 2, 1}} {
		if _, err := SequenceValue("fibonacci", test.index, test.base); err == nil {
			t.Errorf("SequenceValue(fibonacci, %d, %d) should fail", test.index, test.base)
		}
	}
	if _, err := SequenceValue("not-a-sequence", 0, 0); err == nil {
		t.Error("SequenceValue() with unsupported sequence should fail")
	}
}

func TestGenerateSequenceAtUpperCountBoundary(t *testing.T) {
	primes, err := GenerateSequence("primes", MaxSequenceCount)
	if err != nil {
		t.Fatalf("GenerateSequence(primes) error = %v", err)
	}
	if len(primes) != MaxSequenceCount {
		t.Fatalf("prime count = %d, want %d", len(primes), MaxSequenceCount)
	}
	if primes[MaxSequenceCount-1] != "3571" {
		t.Errorf("500th prime = %s, want 3571", primes[MaxSequenceCount-1])
	}

	factorials, err := GenerateSequence("factorials", MaxSequenceCount)
	if err != nil {
		t.Fatalf("GenerateSequence(factorials) error = %v", err)
	}
	if len(factorials) != MaxSequenceCount {
		t.Fatalf("factorial count = %d, want %d", len(factorials), MaxSequenceCount)
	}
	if len(factorials[MaxSequenceCount-1]) < 1000 {
		t.Errorf("499! term has %d digits, want more than 1000", len(factorials[MaxSequenceCount-1]))
	}
}
