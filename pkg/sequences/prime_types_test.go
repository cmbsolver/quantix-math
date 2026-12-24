package sequences

import (
	"math/big"
	"reflect"
	"testing"
)

func TestPrimeTypes(t *testing.T) {
	tests := []struct {
		name string
		n    string
		want []string
	}{
		{
			name: "prime with multiple classifications",
			n:    "5",
			want: []string{
				"Prime",
				"Circular Prime",
				"Palindromic Prime",
				"Twin Prime",
				"Sexy Prime",
				"Sophie Germain Prime",
				"Safe Prime",
				"Fermat Prime",
			},
		},
		{
			name: "emirp and neighboring prime families",
			n:    "13",
			want: []string{"Prime", "Emirp", "Circular Prime", "Twin Prime", "Cousin Prime", "Sexy Prime"},
		},
		{
			name: "mersenne and safe prime",
			n:    "7",
			want: []string{"Prime", "Circular Prime", "Palindromic Prime", "Twin Prime", "Cousin Prime", "Sexy Prime", "Safe Prime", "Mersenne Prime"},
		},
		{
			name: "palindromic prime is not an emirp",
			n:    "11",
			want: []string{"Prime", "Circular Prime", "Palindromic Prime", "Twin Prime", "Cousin Prime", "Sexy Prime", "Sophie Germain Prime", "Safe Prime"},
		},
		{
			name: "two",
			n:    "2",
			want: []string{"Prime", "Circular Prime", "Palindromic Prime", "Sophie Germain Prime"},
		},
		{name: "composite", n: "4", want: []string{}},
		{name: "negative", n: "-13", want: []string{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			n, ok := new(big.Int).SetString(test.n, 10)
			if !ok {
				t.Fatalf("parse test number %q", test.n)
			}
			original := new(big.Int).Set(n)

			if got := PrimeTypes(n); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("PrimeTypes(%s) = %v, want %v", n, got, test.want)
			}
			if n.Cmp(original) != 0 {
				t.Fatalf("PrimeTypes mutated its input: got %s, want %s", n, original)
			}
		})
	}
}

func TestPrimeTypesNilInput(t *testing.T) {
	if got := PrimeTypes(nil); len(got) != 0 {
		t.Fatalf("PrimeTypes(nil) = %v, want no classifications", got)
	}
}
