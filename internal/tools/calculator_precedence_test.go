package tools

import (
	"math"
	"testing"
)

// P0 #3: exponentiation binds tighter than a leading unary minus, so
// -2^2 is -(2^2) = -4, not (-2)^2 = 4. The exponent itself may still
// carry a sign (2^-2), parentheses still force a negative base
// ((-2)^2), and chained powers stay right-associative (2^3^2 = 512,
// the pre-existing documented semantics).
func TestCalculatorUnaryMinusVsPowerPrecedence(t *testing.T) {
	cases := []struct {
		expr string
		want float64
	}{
		{"-2^2", -4},       // -(2^2), not (-2)^2
		{"(-2)^2", 4},      // parenthesised negative base
		{"-(2)^2", -4},     // sign applies after the power
		{"-2^3", -8},       // -(2^3)
		{"(-2)^3", -8},     //
		{"2^-2", 0.25},     // signed exponent still allowed
		{"2^+2", 4},        //
		{"2^--2", 4},       // double-signed exponent
		{"-2^-2", -0.25},   // -(2^-2)
		{"--2", 2},         // repeated unary minus
		{"--2^2", 4},       // -(-(2^2))
		{"+-2^2", -4},      //
		{"-+2^2", -4},      //
		{"2^3^2", 512},     // right-associative: 2^(3^2)
		{"2^-2^2", 0.0625}, // 2^(-(2^2)) = 2^-4
		{"3*-2^2", -12},    // unary minus after '*'
		{"2*-2^2", -8},     //
		{"3--2^2", 7},      // 3 - (-(2^2))
		{"10-2^2", 6},      // binary minus unaffected
		{"-2^2*3", -12},    // power before '*', sign over the power
		{"-sqrt(4)^2", -(2 * 2)},
		{"sqrt(4)^2", 4},
		{"-pi^2", -math.Pi * math.Pi},
		{"-e^2", -math.E * math.E},
		{"-abs(-2)^2", -4},
	}
	for _, tc := range cases {
		got, err := evalExpression(tc.expr)
		if err != nil {
			t.Errorf("evalExpression(%q): unexpected error %v", tc.expr, err)
			continue
		}
		if math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("evalExpression(%q) = %v, want %v", tc.expr, got, tc.want)
		}
	}
}
