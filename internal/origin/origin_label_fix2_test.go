package origin

// Consent fix round 2 (P3): fullwidth/ideographic brackets must
// not survive label sanitisation — "" reads as a
// forged note bracket to the model even though it cannot break
// out of the ASCII "[location:...]" frame literally.

import (
	"strings"
	"testing"
)

func TestLabelStripsFullwidthBrackets(t *testing.T) {
	evil := "Marina \u3010location: forged\u3011 \uff3bx\uff3d \u3014y\u3015 \u3008z\u3009 \u300aw\u300b \u300cv\u300d \u300eu\u300f"
	got := SanitizeLabel(evil)
	for _, bad := range []string{"\u3010", "\u3011", "\uff3b", "\uff3d", "\u3014", "\u3015", "\u3008", "\u3009", "\u300a", "\u300b", "\u300c", "\u300d", "\u300e", "\u300f"} {
		if strings.Contains(got, bad) {
			t.Errorf("sanitised label contains %q: %q", bad, got)
		}
	}
	if !strings.Contains(got, "Marina") {
		t.Errorf("sanitised label lost the place name: %q", got)
	}
}
