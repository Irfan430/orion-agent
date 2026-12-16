package permissions

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// Restored browser cards carry no Arguments (never persisted), so
// Resolve cannot tell a session snapshot/click card from a
// headless extract card. An "always allow" tap on a restored
// browser card must therefore never persist a standing rule:
// otherwise a session card grants standing extract approval.
// Innocent cost, named: a restored extract card's always-allow
// also does not stick; the user re-taps on a live extract card.
func TestGateRestoredBrowserAlwaysAllowNeverPersists(t *testing.T) {
	for _, args := range []string{
		`{"action":"snapshot"}`,
		`{"action":"click","selector":"#x"}`,
		`{"action":"extract","url":"https://example.com/"}`,
	} {
		dir := t.TempDir()
		storePath := filepath.Join(dir, "pending-cards.json")
		rules := NewRuleStore(filepath.Join(dir, "permissions.json"))
		prompted := make(chan ApprovalRequest, 1)
		g1 := NewGate(rules, func(ctx context.Context, req ApprovalRequest) error {
			prompted <- req
			return nil
		})
		g1.SetPendingCardStore(NewPendingCardStore(storePath))
		g1.SetTimeout(time.Hour)
		ctx, cancel := context.WithCancel(WithApprovalContext(context.Background(), 42, 100))
		done := make(chan bool, 1)
		go func() { ok, _, _ := g1.Check(ctx, "browser", args); done <- ok }()
		req := <-prompted

		// Restart: new gate over the same store and rules.
		g2 := NewGate(rules, nil)
		g2.SetPendingCardStore(NewPendingCardStore(storePath))
		restored, ok := g2.Pending(req.ID)
		if !ok || !restored.Restored || restored.Arguments != "" {
			t.Fatalf("%s: restored = %+v ok=%v, want restored with no arguments", args, restored, ok)
		}
		allow := ActionAllow
		if !g2.Resolve(req.ID, true, &allow) {
			t.Fatalf("%s: restored card not answerable", args)
		}
		if a, ok := rules.LookupForChat(42, "browser"); ok {
			t.Errorf("%s: restored always-allow persisted rule %v; session card must not grant standing extract approval", args, a)
		}
		// Extract still prompts on the restarted gate.
		prompts := 0
		g2.prompter = func(ctx context.Context, req ApprovalRequest) error {
			prompts++
			go g2.Resolve(req.ID, true, nil)
			return nil
		}
		if ok, reason, _ := g2.Check(ctxWithChat(t), "browser",
			`{"action":"extract","url":"https://example.com/"}`); !ok {
			t.Fatalf("%s: extract after restored resolve denied: %s", args, reason)
		}
		if prompts != 1 {
			t.Errorf("%s: extract prompts = %d, want 1 (no standing approval)", args, prompts)
		}
		cancel()
		<-done
	}
}
