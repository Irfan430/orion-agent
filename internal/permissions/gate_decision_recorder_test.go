package permissions

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// M-G5: every approval decision is recorded exactly once with its
// source; a safe-tool pass is not an approval decision and records
// nothing. Records carry no arguments by construction
// (DecisionRecord has no args field).
func TestGateDecisionRecorder(t *testing.T) {
	ctx := WithApprovalContext(context.Background(), 99, 7)

	record := func(g *Gate) *[]DecisionRecord {
		var got []DecisionRecord
		g.SetDecisionRecorder(func(rec DecisionRecord) { got = append(got, rec) })
		return &got
	}
	wantOne := func(t *testing.T, got []DecisionRecord, tool string, approved bool, source string) {
		t.Helper()
		if len(got) != 1 {
			t.Fatalf("records = %+v, want exactly 1", got)
		}
		rec := got[0]
		if rec.Tool != tool || rec.Approved != approved || rec.Source != source || rec.ChatID != 99 {
			t.Fatalf("record = %+v, want tool=%s approved=%v source=%s chat=99", rec, tool, approved, source)
		}
	}

	t.Run("safe tool records nothing", func(t *testing.T) {
		g := NewGate(nil, nil)
		got := record(g)
		if ok, _, _ := g.Check(ctx, "calculator", `{"expression":"1+1"}`); !ok {
			t.Fatal("calculator should pass")
		}
		if len(*got) != 0 {
			t.Fatalf("safe pass recorded %+v", *got)
		}
	})

	t.Run("denylist denial", func(t *testing.T) {
		g := NewGate(nil, nil)
		got := record(g)
		if ok, _, _ := g.Check(ctx, "shell_exec", `{"command":"rm -rf /"}`); ok {
			t.Fatal("denylisted command allowed")
		}
		wantOne(t, *got, "shell_exec", false, "denylist")
	})

	t.Run("rule allow and deny", func(t *testing.T) {
		rules := NewRuleStore("")
		if err := rules.SetForChat(99, "web_fetch", ActionAllow); err != nil {
			t.Fatal(err)
		}
		if err := rules.SetForChat(99, "shell_exec", ActionDeny); err != nil {
			t.Fatal(err)
		}
		g := NewGate(rules, nil)
		got := record(g)
		if ok, _, _ := g.Check(ctx, "web_fetch", `{"url":"https://example.com"}`); !ok {
			t.Fatal("rule-allowed web_fetch denied")
		}
		if ok, _, _ := g.Check(ctx, "shell_exec", `{"command":"ls"}`); ok {
			t.Fatal("rule-denied shell_exec allowed")
		}
		if len(*got) != 2 || (*got)[0].Source != "rule" || !(*got)[0].Approved ||
			(*got)[1].Source != "rule" || (*got)[1].Approved {
			t.Fatalf("rule records = %+v", *got)
		}
	})

	t.Run("prompt approve always records once", func(t *testing.T) {
		var g *Gate
		allow := ActionAllow
		g = NewGate(NewRuleStore(""), func(_ context.Context, req ApprovalRequest) error {
			g.Resolve(req.ID, true, &allow)
			return nil
		})
		got := record(g)
		if ok, _, _ := g.Check(ctx, "shell_exec", `{"command":"ls"}`); !ok {
			t.Fatal("approved shell_exec denied")
		}
		// Resolve must not double-record a live card.
		wantOne(t, *got, "shell_exec", true, "prompt-always")
	})

	t.Run("prompt deny", func(t *testing.T) {
		var g *Gate
		g = NewGate(nil, func(_ context.Context, req ApprovalRequest) error {
			g.Resolve(req.ID, false, nil)
			return nil
		})
		got := record(g)
		if ok, _, _ := g.Check(ctx, "shell_exec", `{"command":"ls"}`); ok {
			t.Fatal("declined shell_exec allowed")
		}
		wantOne(t, *got, "shell_exec", false, "prompt")
	})

	t.Run("timeout", func(t *testing.T) {
		g := NewGate(nil, func(_ context.Context, req ApprovalRequest) error { return nil })
		g.SetTimeout(20 * time.Millisecond)
		got := record(g)
		if ok, _, _ := g.Check(ctx, "shell_exec", `{"command":"ls"}`); ok {
			t.Fatal("timed-out shell_exec allowed")
		}
		wantOne(t, *got, "shell_exec", false, "timeout")
	})

	t.Run("no approver", func(t *testing.T) {
		g := NewGate(nil, nil)
		got := record(g)
		if ok, _, _ := g.Check(ctx, "shell_exec", `{"command":"ls"}`); ok {
			t.Fatal("gated tool allowed with no approver")
		}
		wantOne(t, *got, "shell_exec", false, "no-approver")
	})

	// M-G5 fix round 1 (P2-2): a restored card that expires
	// unanswered records a denied restored-expired decision.
	t.Run("restored card expiry timer", func(t *testing.T) {
		storePath := filepath.Join(t.TempDir(), "pending-cards.json")
		s := NewPendingCardStore(storePath)
		created := time.Now()
		if err := s.Put(PendingCard{Kind: "approval", ID: "exp1", ChatID: 99, SenderID: 7,
			Tool: "shell_exec", CreatedAt: created, ExpiresAt: created.Add(30 * time.Millisecond)}); err != nil {
			t.Fatal(err)
		}
		g := NewGate(nil, nil)
		recs := make(chan DecisionRecord, 2)
		g.SetDecisionRecorder(func(rec DecisionRecord) { recs <- rec })
		// Freeze the restore store's clock at creation: load/List
		// drop expired cards, so under load the fsync-bound Put
		// plus reload could cross the 30ms expiry before restore,
		// leaving no timer armed and no record ever (the flake).
		// The gate's expiry timer still runs on real time, firing
		// at expiry — or immediately if setup already passed it.
		g.SetPendingCardStore(newPendingCardStore(storePath, func() time.Time { return created }))
		select {
		case rec := <-recs:
			if rec.Tool != "shell_exec" || rec.Approved || rec.Source != "restored-expired" || rec.ChatID != 99 {
				t.Fatalf("record = %+v, want denied restored-expired shell_exec chat 99", rec)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("restored expiry recorded nothing")
		}
		// Exactly once: a late tap after expiry records nothing more.
		if g.Resolve("exp1", true, nil) {
			t.Fatal("expired restored card resolved")
		}
		select {
		case rec := <-recs:
			t.Fatalf("second record after expiry: %+v", rec)
		case <-time.After(50 * time.Millisecond):
		}
	})

	// M-G5 fix round 1 (P2-2): a tap arriving after the restored
	// card's expiry (Resolve's expired branch) records the denial.
	t.Run("expired restored resolve", func(t *testing.T) {
		g := NewGate(nil, nil)
		got := record(g)
		pr := &pendingRequest{
			req:       ApprovalRequest{ID: "exp2", ChatID: 99, SenderID: 7, Tool: "web_fetch", Restored: true},
			ch:        make(chan pendingResult, 1),
			expiresAt: time.Now().Add(-time.Second),
		}
		g.mu.Lock()
		g.pending["exp2"] = pr
		g.mu.Unlock()
		if g.Resolve("exp2", true, nil) {
			t.Fatal("expired restored card resolved")
		}
		wantOne(t, *got, "web_fetch", false, "restored-expired")
	})

	// M-G5 fix round 1 (P2-2): child-gate decisions record with a
	// child- source prefix.
	t.Run("child gate", func(t *testing.T) {
		g := NewChildGate()
		got := record(g)
		if ok, _, _ := g.Check(ctx, "shell_exec", `{"command":"ls"}`); ok {
			t.Fatal("child gate allowed gated tool")
		}
		wantOne(t, *got, "shell_exec", false, "child-no-approver")
	})
}
