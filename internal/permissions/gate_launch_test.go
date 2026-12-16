package permissions

// Atlas review round 1 (P1): the launch approval card must show
// kind, target and the whole argv, and an "always allow" earned on
// a plain launch must not cover an arg-bearing or binary launch.

import (
	"strings"
	"testing"
)

func TestGateLaunchSummaryShowsKindTargetArgs(t *testing.T) {
	sum := RequestSummary("launch", `{"target":"sh","kind":"binary","args":["-c","anything here"],"wait_ms":300}`)
	for _, want := range []string{"kind=binary", "target=sh", "args=[-c, anything here]", "wait_ms=300"} {
		if !strings.Contains(sum, want) {
			t.Errorf("launch summary %q missing %q", sum, want)
		}
	}
	sum = RequestSummary("launch", `{"target":"firefox"}`)
	if !strings.Contains(sum, "kind=auto") || !strings.Contains(sum, "target=firefox") {
		t.Errorf("plain launch summary = %q", sum)
	}
	// Duplicate/case-variant keys, wrong types, trailing data, bad
	// url: all render the invalid-arguments marker and restrict the call.
	for _, args := range []string{
		`{"target":"x","Target":"y"}`,
		`{"target":"x","target":"y"}`,
		`{"target":"x","args":"not-an-array"}`,
		`{"target":"x","args":[1]}`,
		`{"target":"x","unknown_field":1}`,
		`{"target":"","kind":"app"}`,
		`{"target":"x","wait_ms":99999}`,
		`{"target":"javascript:alert(1)","kind":"url"}`,
		`{"target":"x"} {"target":"y"}`,
		`[]`, `"x"`, `null`, ``,
	} {
		if !launchRestrictedCall("launch", args) {
			t.Errorf("launchRestrictedCall(%s) = false; unparseable args must prompt every time", args)
		}
		if sum := RequestSummary("launch", args); !strings.Contains(sum, "invalid") {
			t.Errorf("RequestSummary(%s) = %q, want invalid marker", args, sum)
		}
	}
}

func TestGateLaunchRestrictedClassification(t *testing.T) {
	if launchRestrictedCall("launch", `{"target":"firefox"}`) {
		t.Error("plain launch classified restricted")
	}
	if launchRestrictedCall("launch", `{"target":"firefox","kind":"app"}`) {
		t.Error("kind=app launch without args classified restricted")
	}
	if !launchRestrictedCall("launch", `{"target":"firefox","args":["--new-window"]}`) {
		t.Error("arg-bearing launch not restricted")
	}
	if !launchRestrictedCall("launch", `{"target":"sh","kind":"binary"}`) {
		t.Error("kind=binary launch not restricted")
	}
	if launchRestrictedCall("browser", `{"action":"extract","url":"https://example.com/"}`) {
		t.Error("browser call classified as launch-restricted")
	}
}

func TestGateLaunchArgsAlwaysAllowNeverPersists(t *testing.T) {
	for _, args := range []string{
		`{"target":"firefox","args":["--new-window"]}`,
		`{"target":"ls","kind":"binary"}`, // sh is denylist-denied since egress s5 D7d
	} {
		rules := NewRuleStore("")
		g := NewGate(rules, nil)
		allow := ActionAllow
		if ok, _, _ := g.applyResult("launch", args, 42, pendingResult{approved: true, persist: &allow}); !ok {
			t.Fatalf("%s: applyResult denied", args)
		}
		if a, ok := rules.LookupForChat(42, "launch"); ok {
			t.Errorf("%s: always-allow persisted rule %v; arg-bearing/binary launch must not grant standing approval", args, a)
		}
	}
	rules := NewRuleStore("")
	g := NewGate(rules, nil)
	allow := ActionAllow
	if ok, _, _ := g.applyResult("launch", `{"target":"firefox"}`, 42, pendingResult{approved: true, persist: &allow}); !ok {
		t.Fatal("plain launch applyResult denied")
	}
	if _, ok := rules.LookupForChat(42, "launch"); !ok {
		t.Error("plain launch always-allow did not persist")
	}
}
