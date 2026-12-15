package plot

import (
	"math"
	"testing"
)

// Formulas are read the way people write them on paper.
func TestParse(t *testing.T) {
	for _, c := range []struct {
		src  string
		x    float64
		want float64
	}{
		{"y = sin(x)", 1, math.Sin(1)},
		{"f(x) = x^2 - 3", 2, 1},
		{"x²-3", 2, 1},
		{"2x + 1", 3, 7},
		{"3sin(2x)", 0.5, 3 * math.Sin(1)},
		{"sin 2x", 0.5, math.Sin(1)}, // as on paper: sin(2x)
		{"sin x cos x", 1, math.Sin(1) * math.Cos(1)},
		{"(x+1)(x-1)", 3, 8},
		{"-x^2", 3, -9}, // the square first
		{"2^-x", 1, 0.5},
		{"2^3^2", 0, 512}, // right to left
		{"|x - 2|", 0, 2},
		{"2|x|", -3, 6},
		{"|x|·|x|", -3, 9},
		{"√x", 9, 3},
		{"sqrt(x)+1", 4, 3},
		{"πx", 1, math.Pi},
		{"2pix", 1, 2 * math.Pi},
		{"e^x", 1, math.E},
		{"exp(x)", 0, 1},
		{"ln(e)", 0, 1},
		{"log(100)", 0, 2},
		{"log2(8)", 0, 3},
		{"1/x", 4, 0.25},
		{"x/2/2", 8, 2},
		{"x^(1/3)", -8, -2},    // odd roots of negatives are real
		{"10 − 3×2 ÷ 3", 0, 8}, // keyboard look-alikes
		{"x**2", 3, 9},
		{"tanh(x) + floor(x)", 1.5, math.Tanh(1.5) + 1},
		{"Sin(X)", 1, math.Sin(1)}, // capitals
		{"0.5x", 4, 2},
		{"xsin(x)", 2, 2 * math.Sin(2)},
	} {
		f, err := Parse(c.src)
		if err != nil {
			t.Errorf("%q: %v", c.src, err)
			continue
		}
		if got := f(c.x); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%q at x = %v: %v, want %v", c.src, c.x, got, c.want)
		}
	}
}

// Mistakes come back as a message saying what's wrong, never a crash.
func TestParseMistakes(t *testing.T) {
	for _, src := range []string{"", "y =", "sin(x", "x +", "(x+1", "foo(x)", "2 $ x", "x)", "|x", "1..2", "sin"} {
		if _, err := Parse(src); err == nil {
			t.Errorf("%q read without a problem", src)
		} else if err.Error() == "" {
			t.Errorf("%q: an empty message", src)
		}
	}
}
