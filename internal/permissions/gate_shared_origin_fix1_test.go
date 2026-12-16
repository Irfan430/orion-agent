package permissions

// Consent fix round 1 (P2-2): a call spending the owner's shared
// location prompts every time, like a browser-session action — an
// "always allow" earned on a place-name search must never cover
// origin:"shared" / from:"shared", and tapping always-allow on a
// shared call approves that call only, persisting nothing.

import (
	"context"
	"testing"
)

func TestGateSharedOriginPromptsEveryTime(t *testing.T) {
	for _, tc := range []struct{ tool, args string }{
		{"place_nearby", `{"category":"mosque","origin":"shared"}`},
		{"place_nearby", `{"category":"mosque","origin":" Shared "}`},
		{"place_search", `{"query":"mosque","origin":"shared"}`},
		{"route", `{"from":"shared","to":"CDC Ubi"}`},
		{"route", `{"from":"CDC Ubi","to":"SHARED"}`},
	} {
		rules := NewRuleStore("")
		if err := rules.SetForChat(42, tc.tool, ActionAllow); err != nil {
			t.Fatal(err)
		}
		prompted := 0
		g := NewGate(rules, nil)
		allow := ActionAllow
		g.prompter = func(ctx context.Context, req ApprovalRequest) error {
			prompted++
			go g.Resolve(req.ID, true, &allow)
			return nil
		}
		ok, reason, _ := g.Check(ctxWithChat(t), tc.tool, tc.args)
		if !ok {
			t.Fatalf("%s %s denied: %s", tc.tool, tc.args, reason)
		}
		if prompted != 1 {
			t.Errorf("%s %s prompted %d times, want 1 (shared origin never rides an always-allow)", tc.tool, tc.args, prompted)
		}
	}
}

func TestGateSharedOriginAlwaysAllowNotPersisted(t *testing.T) {
	rules := NewRuleStore("")
	prompted := 0
	g := NewGate(rules, nil)
	allow := ActionAllow
	g.prompter = func(ctx context.Context, req ApprovalRequest) error {
		prompted++
		go g.Resolve(req.ID, true, &allow)
		return nil
	}
	for i := 0; i < 2; i++ {
		ok, reason, _ := g.Check(ctxWithChat(t), "place_nearby", `{"category":"mosque","origin":"shared"}`)
		if !ok {
			t.Fatalf("shared nearby %d denied: %s", i, reason)
		}
	}
	if prompted != 2 {
		t.Errorf("prompted %d times, want 2 (always-allow on a shared call persists nothing)", prompted)
	}
	if _, ok := rules.LookupForChat(42, "place_nearby"); ok {
		t.Error("always-allow rule persisted from a shared-origin call")
	}
	// A place-name search still honours/persists always-allow.
	ok, reason, _ := g.Check(ctxWithChat(t), "place_nearby", `{"category":"mosque","near":"Kaki Bukit"}`)
	if !ok {
		t.Fatalf("near search denied: %s", reason)
	}
	if _, ok := rules.LookupForChat(42, "place_nearby"); !ok {
		t.Error("always-allow from a place-name search was not persisted")
	}
	before := prompted
	if ok, reason, _ := g.Check(ctxWithChat(t), "place_nearby", `{"category":"atm","near":"Tampines"}`); !ok {
		t.Fatalf("near search with rule denied: %s", reason)
	}
	if prompted != before {
		t.Error("place-name search prompted despite its always-allow rule")
	}
}
