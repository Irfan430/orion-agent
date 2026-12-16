package accessmode

import "testing"

// Access-mode slice 1: zero value is the secure default, only an
// explicit "full" is full, anything else fails closed at Parse.
func TestParseAndFull(t *testing.T) {
	if Mode("").Full() || Default.Full() {
		t.Fatal("zero/default mode must not be full")
	}
	if !Full.Full() {
		t.Fatal("Full must report full")
	}
	for in, want := range map[string]Mode{"": Default, "default": Default, " full ": Full, "FULL": Full} {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := Parse("everything"); err == nil {
		t.Error("Parse(everything) must fail closed")
	}
	if got := Mode("bogus").Normalize(); got != Default {
		t.Errorf("bogus Normalize = %q, want default (fail closed)", got)
	}
}
