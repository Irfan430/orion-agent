package messaging

import (
	"strings"
	"testing"
)

// Fix2 P3 parse honesty: every=0h is an error (not the 6h
// default), and extra args after list/off are rejected instead
// of silently listing / turning the watcher off.
func TestWatchParseHonestyFix2(t *testing.T) {
	s := newWatchCmdStub()
	for _, text := range []string{
		"/watch news on cricket every=0h",
		"/watch news on cricket every=0",
		"/watch price on phone every=-1h",
	} {
		if reply := dispatchWatch(t, s.env, text); !strings.Contains(reply, "❌") {
			t.Errorf("%q reply = %q, want honest parse error", text, reply)
		}
	}
	if len(s.enabled) != 0 {
		t.Errorf("enabled = %v, want none from bad parses", s.enabled)
	}

	// Enable one, then extra args must neither list nor disable.
	dispatchWatch(t, s.env, "/watch news on cricket")
	if len(s.enabled) != 1 {
		t.Fatalf("enabled = %v, want 1", s.enabled)
	}
	if reply := dispatchWatch(t, s.env, "/watch list extra"); !strings.Contains(reply, "❌") {
		t.Errorf("list extra reply = %q, want rejection", reply)
	}
	if reply := dispatchWatch(t, s.env, "/watch news off extra"); !strings.Contains(reply, "❌") {
		t.Errorf("off extra reply = %q, want rejection", reply)
	}
	if len(s.disabled) != 0 {
		t.Errorf("disabled = %v, want none (off with extra args must not act)", s.disabled)
	}
	// Plain list/off still work.
	if reply := dispatchWatch(t, s.env, "/watch list"); !strings.Contains(reply, "news") {
		t.Errorf("list reply = %q", reply)
	}
	if reply := dispatchWatch(t, s.env, "/watch news off"); !strings.Contains(reply, "off") {
		t.Errorf("off reply = %q", reply)
	}
	if len(s.disabled) != 1 {
		t.Errorf("disabled = %v, want 1", s.disabled)
	}
}
