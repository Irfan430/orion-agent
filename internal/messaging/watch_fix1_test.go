package messaging

import (
	"strings"
	"testing"
)

// P3 parse honesty + P2-5 budget wording + group warning.
func TestWatchParseHonestyFix1(t *testing.T) {
	s := newWatchCmdStub()
	for _, text := range []string{
		"/watch morning on every=6h",
		"/watch morning on 25:00",
		"/watch news on cricket below=200",
		"/watch news on cricket every=6h every=3h",
		"/watch news on cricket budget=0",
		"/watch price on phone below=",
		"/watch morning on location=Dhaka location=Khulna",
	} {
		if reply := dispatchWatch(t, s.env, text); !strings.Contains(reply, "❌") {
			t.Errorf("%q reply = %q, want honest parse error", text, reply)
		}
	}
	if len(s.enabled) != 0 {
		t.Errorf("enabled = %v, want none from bad parses", s.enabled)
	}
	reply := dispatchWatch(t, s.env, "/watch news on cricket")
	if !strings.Contains(reply, "measured after") || strings.Contains(reply, "(checked before each run)") {
		t.Errorf("budget wording dishonest:\n%s", reply)
	}
	if !strings.Contains(reply, "best-effort") {
		t.Errorf("change-only claim not softened:\n%s", reply)
	}
}

func TestWatchGroupWarning(t *testing.T) {
	s := newWatchCmdStub()
	s.env.ChatID = -100123
	s.env.OwnerID = 77
	// Owner sends from group: sender 77 in ctx.
	reply, handled, err := DefaultRegistry(s.env).Dispatch(
		WithSenderID(t.Context(), 77), s.env, "/watch news on cricket")
	if err != nil || !handled {
		t.Fatalf("dispatch handled=%v err=%v", handled, err)
	}
	if !strings.Contains(reply, "group") || !strings.Contains(reply, "everyone") {
		t.Errorf("group enable reply lacks warning:\n%s", reply)
	}
}
