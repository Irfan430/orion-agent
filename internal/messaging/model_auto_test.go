// M-F1 (P3-1): /model auto explains the route choice (beyond a
// bare switch): what auto resolves to and that the turn log names
// the model that actually served each turn.
package messaging

import (
	"strings"
	"testing"
)

func TestModelAutoExplainsRoute(t *testing.T) {
	s := newStubModelEnv()
	reply := dispatchModel(t, s, "/model auto")
	if len(s.switchCalls) != 1 || s.switchCalls[0] != "auto" {
		t.Fatalf("SwitchProvider calls = %v, want [auto]", s.switchCalls)
	}
	for _, want := range []string{"auto", "server-side", "turn log"} {
		if !strings.Contains(reply, want) {
			t.Errorf("reply missing %q:\n%s", want, reply)
		}
	}
}

func TestModelShowMentionsAuto(t *testing.T) {
	s := newStubModelEnv()
	reply := dispatchModel(t, s, "/model")
	if !strings.Contains(reply, "/model auto") {
		t.Errorf("/model display does not mention /model auto:\n%s", reply)
	}
}

// P3: the auto note fires only for the real auto forms, not for an
// unrelated route that merely ends in /auto.
func TestAutoRouteNoteOnlyRealAutoForms(t *testing.T) {
	for _, route := range []string{"auto", "openrouter/auto", "or-free/auto", " AUTO "} {
		if autoRouteNote(route) == "" {
			t.Errorf("autoRouteNote(%q) = \"\", want the explanation", route)
		}
	}
	for _, route := range []string{"x/auto", "deepseek/auto", "deepseek/deepseek-flash", ""} {
		if note := autoRouteNote(route); note != "" {
			t.Errorf("autoRouteNote(%q) = %q, want empty", route, note)
		}
	}
}
