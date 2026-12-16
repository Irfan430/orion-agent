package permissions

// F-25 (security seams r204): deny-wins combine of legacy global
// (chatID 0) and per-chat rules, and no NEW global rules persisted
// from a chatID-0 approval. Before this slice LookupForChat
// returned the per-chat rule whenever one existed, so a per-chat
// allow silently overrode a deliberate global deny; and an
// "always" tap in a chatless turn persisted a fresh global rule.

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"
	"time"
)

// TestF25DenyWinsMatrix: any-scope deny beats allow; innocent
// combinations keep today's behaviour (legacy allow fallback,
// per-chat allow alone, no rule).
func TestF25DenyWinsMatrix(t *testing.T) {
	cases := []struct {
		name       string
		global     Action // "" = none
		perChat    Action // "" = none
		wantAction Action
		wantOK     bool
	}{
		{"global deny + per-chat allow", ActionDeny, ActionAllow, ActionDeny, true},
		{"global allow + per-chat deny", ActionAllow, ActionDeny, ActionDeny, true},
		{"global deny alone", ActionDeny, "", ActionDeny, true},
		{"global allow alone (legacy fallback)", ActionAllow, "", ActionAllow, true},
		{"per-chat allow alone", "", ActionAllow, ActionAllow, true},
		{"per-chat deny alone", "", ActionDeny, ActionDeny, true},
		{"both allow", ActionAllow, ActionAllow, ActionAllow, true},
		{"both deny", ActionDeny, ActionDeny, ActionDeny, true},
		{"no rule", "", "", "", false},
	}
	for _, tc := range cases {
		s := NewRuleStore("")
		if tc.global != "" {
			if err := s.Set("shell_exec", tc.global); err != nil {
				t.Fatal(err)
			}
		}
		if tc.perChat != "" {
			if err := s.SetForChat(111, "shell_exec", tc.perChat); err != nil {
				t.Fatal(err)
			}
		}
		got, ok := s.LookupForChat(111, "shell_exec")
		if got != tc.wantAction || ok != tc.wantOK {
			t.Errorf("%s: LookupForChat = %q/%v, want %q/%v", tc.name, got, ok, tc.wantAction, tc.wantOK)
		}
		// Another chat sees only the global scope.
		got, ok = s.LookupForChat(222, "shell_exec")
		if tc.global == "" {
			if ok {
				t.Errorf("%s: other chat = %q/%v, want no rule", tc.name, got, ok)
			}
		} else if got != tc.global || !ok {
			t.Errorf("%s: other chat = %q/%v, want global %q/true", tc.name, got, ok, tc.global)
		}
		// Direct global lookup is the global scope alone.
		got, ok = s.Lookup("shell_exec")
		if tc.global == "" {
			if ok {
				t.Errorf("%s: Lookup = %q/%v, want no rule", tc.name, got, ok)
			}
		} else if got != tc.global || !ok {
			t.Errorf("%s: Lookup = %q/%v, want %q/true", tc.name, got, ok, tc.global)
		}
	}
}

// TestF25GlobalDenyOverrideWarnsOnce: when a global deny overrides
// a per-chat allow, the owner learns once per tool (the /rules
// delete/scope escape hatch is named); repeat lookups stay quiet.
func TestF25GlobalDenyOverrideWarnsOnce(t *testing.T) {
	s := NewRuleStore("")
	if err := s.Set("shell_exec", ActionDeny); err != nil {
		t.Fatal(err)
	}
	if err := s.SetForChat(111, "shell_exec", ActionAllow); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })

	if a, ok := s.LookupForChat(111, "shell_exec"); !ok || a != ActionDeny {
		t.Fatalf("LookupForChat = %q/%v, want deny/true", a, ok)
	}
	if got := buf.String(); !strings.Contains(got, "legacy global rule") || !strings.Contains(got, "shell_exec") || !strings.Contains(got, "/rules") {
		t.Errorf("override warning = %q, want legacy-global warning naming tool and /rules", got)
	}
	buf.Reset()
	if _, ok := s.LookupForChat(111, "shell_exec"); !ok {
		t.Fatal("second lookup lost the rule")
	}
	if got := buf.String(); got != "" {
		t.Errorf("second lookup log = %q, want no repeat warning", got)
	}
}

// TestF25ChatlessApprovalPersistsNoGlobalRule: an "always allow"
// (or "never") answer in a turn with no chat (chatID 0) approves
// that call only — it must not mint a new legacy global rule that
// then applies to every chat. Innocent: a per-chat always tap
// still persists, scoped to its chat.
func TestF25ChatlessApprovalPersistsNoGlobalRule(t *testing.T) {
	for _, persist := range []Action{ActionAllow, ActionDeny} {
		rules := NewRuleStore("")
		g := NewGate(rules, nil)
		p := persist
		g.prompter = approvingPrompter(g, &p)
		ok, reason, _ := g.Check(context.Background(), "web_fetch", `{"url":"https://example.com"}`)
		if !ok {
			t.Fatalf("persist=%s: chatless approved call denied: %s", persist, reason)
		}
		if listed := rules.List(); len(listed) != 0 {
			t.Errorf("persist=%s: rules after chatless always tap = %+v, want none (approve-once)", persist, listed)
		}
	}
	// Innocent: per-chat always still persists for that chat only.
	rules := NewRuleStore("")
	g := NewGate(rules, nil)
	allow := ActionAllow
	g.prompter = approvingPrompter(g, &allow)
	if ok, reason, _ := g.Check(ctxForChat(111, 111), "web_fetch", `{"url":"https://example.com"}`); !ok {
		t.Fatalf("per-chat always call denied: %s", reason)
	}
	if a, ok := rules.LookupForChat(111, "web_fetch"); !ok || a != ActionAllow {
		t.Errorf("per-chat rule = %q/%v, want allow/true", a, ok)
	}
	if _, ok := rules.Lookup("web_fetch"); ok {
		t.Error("per-chat always leaked into the global scope")
	}
}

// TestF25RestoredChatlessCardPersistsNoGlobalRule: the restored-
// card Resolve path (no Check waiting) has the same rule — a
// chatID-0 restored card's Always tap persists nothing.
func TestF25RestoredChatlessCardPersistsNoGlobalRule(t *testing.T) {
	rules := NewRuleStore("")
	g := NewGate(rules, nil)
	pr := &pendingRequest{
		req:       ApprovalRequest{ID: "f25-restored", ChatID: 0, Tool: "web_fetch", Restored: true},
		ch:        make(chan pendingResult, 1),
		expiresAt: time.Now().Add(time.Hour),
	}
	g.mu.Lock()
	g.pending["f25-restored"] = pr
	g.mu.Unlock()
	allow := ActionAllow
	if !g.Resolve("f25-restored", true, &allow) {
		t.Fatal("restored chatless card did not resolve")
	}
	if listed := rules.List(); len(listed) != 0 {
		t.Errorf("rules after restored chatless always tap = %+v, want none", listed)
	}
}
