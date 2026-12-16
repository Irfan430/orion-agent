package permissions

// Egress slice 5 (r202) S2/S9 gate seeds: launch D7/D7a/D7c/D7d +
// child-contained marker minting (contract r61). No live command
// runs; the gate only decides.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
	"time"
)

func egressS5Gate(t *testing.T, rules *RuleStore, prompted *int) *Gate {
	t.Helper()
	var mu sync.Mutex
	var g *Gate
	g = NewGate(rules, func(ctx context.Context, req ApprovalRequest) error {
		mu.Lock()
		*prompted++
		mu.Unlock()
		go func() {
			time.Sleep(5 * time.Millisecond)
			g.Resolve(req.ID, true, nil)
		}()
		return nil
	})
	return g
}

// D7d/D7c/D7 absolute at the gate: denylist segment, D2 argv and
// D2 url target refuse pre-prompt, no rule rescue.
func TestEgressS5LaunchAbsoluteAndDenylist(t *testing.T) {
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "launch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	prompted := 0
	g := egressS5Gate(t, rules, &prompted)
	for _, args := range []string{
		`{"target":"bash","kind":"binary","args":["script.sh"]}`,
		`{"target":"ssh","kind":"binary","args":["example.com"]}`,
		`{"target":"rm","kind":"binary","args":["-rf","/"]}`,
		`{"target":"chmod","kind":"binary","args":["777","file"]}`,
		`{"target":"bash","kind":"app","args":["script.sh"]}`,
		`{"target":"bash"}`,
		`{"target":"curl","kind":"binary","args":["http://169.254.169.254/"]}`,
		`{"target":"firefox","kind":"app","args":["http://127.0.0.1:8080/"]}`,
		`{"target":"http://127.0.0.1:8080/","kind":"url"}`,
		`{"target":"http://169.254.169.254/latest/","kind":"url"}`,
		`{"target":"http://127.0.0.1:8080/"}`,
	} {
		if ok, reason, _ := g.Check(ctxWithChat(t), "launch", args); ok {
			t.Errorf("launch %s allowed, want absolute/denylist refusal", args)
		} else if !strings.Contains(reason, "denied") {
			t.Errorf("launch %s reason = %q, want denied", args, reason)
		}
	}
	if prompted != 0 {
		t.Errorf("prompts = %d, want 0 (absolute pre-prompt)", prompted)
	}
}

// D7a innocent: plain public URL launch keeps rule behaviour;
// detected segment forms fresh-prompt with identity bound.
func TestEgressS5LaunchFreshAndPublicURL(t *testing.T) {
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "launch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	prompted := 0
	g := egressS5Gate(t, rules, &prompted)
	// Plain public URL: rule honoured, no prompt, no identity.
	ok, reason, actx := g.Check(ctxWithChat(t), "launch", `{"target":"https://example.com/","kind":"url"}`)
	if !ok {
		t.Fatalf("public URL launch denied under allow rule: %s", reason)
	}
	if prompted != 0 {
		t.Errorf("public URL prompts = %d, want 0 (D7a rule behaviour)", prompted)
	}
	if _, has := EgressIdentityFrom(actx); has {
		t.Error("public URL launch carried an identity")
	}
	// Detected forms prompt despite the rule and bind identity.
	for _, args := range []string{
		`{"target":"curl","kind":"binary","args":["https://example.com/"]}`,
		`{"target":"curl"}`,
		`{"target":"python3","kind":"binary","args":["script.py"]}`,
		`{"target":"firefox","kind":"app","args":["https://example.com/"]}`,
	} {
		before := prompted
		ok, reason, actx := g.Check(ctxWithChat(t), "launch", args)
		if !ok {
			t.Fatalf("approved launch %s denied: %s", args, reason)
		}
		if prompted != before+1 {
			t.Errorf("launch %s prompts delta = %d, want 1 fresh", args, prompted-before)
		}
		id, has := EgressIdentityFrom(actx)
		if !has || id.State != EgressIdentityBound || id.Tool != "launch" {
			t.Errorf("launch %s identity = %+v has=%v, want bound launch identity", args, id, has)
		}
		if !strings.HasPrefix(id.Line, "launch ") {
			t.Errorf("launch %s identity line = %q, want launch-prefixed", args, id.Line)
		}
	}
	// Innocent binary ls: restricted fresh (existing), denylist-allowed.
	if ok, reason, _ := g.Check(ctxWithChat(t), "launch", `{"target":"ls","kind":"binary"}`); !ok {
		t.Errorf("binary ls denied: %s", reason)
	}
	// kind=url with ';' in target is D7-judged, never denylist.
	if ok, reason, _ := g.Check(ctxWithChat(t), "launch", `{"target":"https://example.com/a;rm","kind":"url"}`); !ok {
		t.Errorf("url with semicolon denied: %s", reason)
	}
}

// S9 marker minting: only childDecide shell allow mints, bound to
// tool + exact command hash; parent ctx unchanged; parallel calls
// mint independent markers; D2 still denies child metadata.
func TestEgressS5ChildMarkerMinting(t *testing.T) {
	g := NewChildGate()
	g.SetChildPolicy(&ChildPolicy{
		AllowTools: map[string]bool{"shell_exec": true, "file_read": true},
		ShellCheck: func() (bool, string) { return true, "" },
	})
	parent := context.Background()
	ok, reason, actx := g.Check(parent, "shell_exec", `{"command":"python3 script.py"}`)
	if !ok {
		t.Fatalf("child shell denied: %s", reason)
	}
	id, has := EgressIdentityFrom(actx)
	if !has || id.State != EgressIdentityChildContained || id.Tool != "shell_exec" {
		t.Fatalf("child identity = %+v has=%v, want child-contained shell_exec marker", id, has)
	}
	sum := sha256.Sum256([]byte("python3 script.py"))
	if id.CommandHash != hex.EncodeToString(sum[:]) {
		t.Errorf("marker hash = %q, want sha256 of exact command", id.CommandHash)
	}
	if _, has := EgressIdentityFrom(parent); has {
		t.Error("marker leaked into parent ctx (spawned child would inherit it)")
	}
	// Independent marker per call.
	_, _, actx2 := g.Check(parent, "shell_exec", `{"command":"curl https://example.com/"}`)
	id2, _ := EgressIdentityFrom(actx2)
	if id2.CommandHash == id.CommandHash {
		t.Error("parallel child calls share a marker hash")
	}
	// Safe tool carries no marker.
	_, _, actx3 := g.Check(parent, "file_read", `{"path":"x"}`)
	if _, has := EgressIdentityFrom(actx3); has {
		t.Error("child safe tool carried a marker")
	}
	// D2 absolute denies despite marker path (gate order).
	if ok, reason, _ := g.Check(parent, "shell_exec", `{"command":"curl http://169.254.169.254/"}`); ok || !strings.Contains(reason, "absolute") {
		t.Errorf("child metadata curl = (%v,%q), want absolute denial", ok, reason)
	}
	// ShellCheck failure mints nothing.
	g2 := NewChildGate()
	g2.SetChildPolicy(&ChildPolicy{
		AllowTools: map[string]bool{"shell_exec": true},
		ShellCheck: func() (bool, string) { return false, "denied: allow_network=true" },
	})
	ok, reason, actx4 := g2.Check(parent, "shell_exec", `{"command":"ls"}`)
	if ok || !strings.Contains(reason, "allow_network") {
		t.Errorf("child shell with failing ShellCheck = (%v,%q)", ok, reason)
	}
	if _, has := EgressIdentityFrom(actx4); has {
		t.Error("denied child shell carried a marker")
	}
}
