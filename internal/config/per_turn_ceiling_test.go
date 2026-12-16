package config

import "testing"

// Per-turn token ceiling config: 0 = D1 default 65,536 (applied
// in core), negative = off, positive 1000-10M explicit; a small
// positive typo is rejected, never clamped.
func TestPerTurnTokenCeilingValidation(t *testing.T) {
	if DefaultPerTurnTokenCeiling != 65536 {
		t.Fatalf("DefaultPerTurnTokenCeiling = %d, want 65536 (contract D1)", DefaultPerTurnTokenCeiling)
	}
	for _, tc := range []struct {
		value   int
		wantErr bool
	}{
		{0, false},       // default
		{-1, false},      // off
		{1000, false},    // explicit minimum
		{200000, false},  // explicit higher ceiling
		{999, true},      // typo-small positive
		{10000001, true}, // absurd positive
	} {
		cfg := Default()
		cfg.PerTurnTokenCeiling = tc.value
		err := cfg.Validate()
		if tc.wantErr && err == nil {
			t.Errorf("per_turn_token_ceiling %d: Validate = nil, want error", tc.value)
		}
		if !tc.wantErr && err != nil {
			t.Errorf("per_turn_token_ceiling %d: Validate = %v, want nil", tc.value, err)
		}
	}
}
