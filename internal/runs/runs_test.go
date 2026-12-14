package runs

import (
	"strings"
	"testing"
	"time"
)

func TestBeginUpdateEnd(t *testing.T) {
	r := New()
	run := r.Begin(42, KindMain, "")
	if run.ID == "" || run.Status != StatusRunning || run.Step != 0 {
		t.Fatalf("Begin = %+v", run)
	}
	r.Update(run.ID, 2, "shell_exec")
	r.SetTokens(run.ID, 12000)
	act := r.Active(42)
	if len(act) != 1 {
		t.Fatalf("Active(42) = %d runs, want 1", len(act))
	}
	got := act[0]
	if got.Step != 2 || got.Tool != "shell_exec" || got.Tokens != 12000 {
		t.Fatalf("after updates = %+v", got)
	}
	blk := r.Format(42)
	for _, want := range []string{"running 1", run.ID, "step 2", "shell_exec", "12.0k tok", "since "} {
		if !strings.Contains(blk, want) {
			t.Errorf("Format(42) = %q, missing %q", blk, want)
		}
	}
	r.End(run.ID, StatusDone)
	if len(r.Active(42)) != 0 {
		t.Error("Active after End is not empty")
	}
	// Ending twice / unknown id is a no-op (deferred cancel pattern).
	r.End(run.ID, StatusCancelled)
	r.End("r-nope", StatusDone)
	if blk := r.Format(42); blk != "" {
		t.Errorf("Format after End = %q, want empty", blk)
	}
}

func TestActiveFiltersByChatAndOrder(t *testing.T) {
	r := New()
	a := r.Begin(1, KindMain, "")
	b := r.Begin(2, KindMain, "research")
	c := r.Begin(1, KindChild, "research")
	if got := len(r.Active(1)); got != 2 {
		t.Fatalf("Active(1) = %d, want 2", got)
	}
	if got := len(r.Active(2)); got != 1 {
		t.Fatalf("Active(2) = %d, want 1", got)
	}
	if got := len(r.ActiveAll()); got != 3 {
		t.Fatalf("ActiveAll() = %d, want 3", got)
	}
	all := r.FormatAll()
	if !strings.Contains(all, a.ID) || !strings.Contains(all, b.ID) || !strings.Contains(all, c.ID) {
		t.Errorf("FormatAll missing a run: %q", all)
	}
	if !strings.Contains(r.Format(2), "research") {
		t.Errorf("Format(2) missing the role: %q", r.Format(2))
	}
	if strings.Contains(r.Format(2), a.ID) {
		t.Errorf("Format(2) leaked another chat's run")
	}
}

func TestFormatElapsedAndTokens(t *testing.T) {
	r := New()
	base := time.Now()
	r.nowFn = func() time.Time { return base }
	run := r.Begin(5, KindMain, "")
	r.SetTokens(run.ID, 950)
	r.nowFn = func() time.Time { return base.Add(65 * time.Second) }
	blk := r.Format(5)
	for _, want := range []string{"1m05s", "950 tok"} {
		if !strings.Contains(blk, want) {
			t.Errorf("Format = %q, missing %q", blk, want)
		}
	}
	if r := (*Registry)(nil); r.Format(1) != "" || len(r.Active(1)) != 0 {
		t.Error("nil registry must be a safe empty")
	}
}

// Muse #1 S1 review P2: a negative Telegram group chat id is a real
// chat, never a "show everything" wildcard.
func TestNegativeGroupChatIDIsNotWildcard(t *testing.T) {
	r := New()
	group := r.Begin(-1001234567890, KindMain, "")
	dm := r.Begin(111, KindMain, "")
	if got := r.Active(-1001234567890); len(got) != 1 || got[0].ID != group.ID {
		t.Fatalf("Active(group) = %+v, want only the group run %s", got, group.ID)
	}
	fg := r.Format(-1001234567890)
	if !strings.Contains(fg, group.ID) || strings.Contains(fg, dm.ID) {
		t.Errorf("Format(group) = %q, must show only the group's run", fg)
	}
	if got := r.ActiveAll(); len(got) != 2 {
		t.Fatalf("ActiveAll() = %d, want 2", len(got))
	}
	fa := r.FormatAll()
	if !strings.Contains(fa, group.ID) || !strings.Contains(fa, dm.ID) {
		t.Errorf("FormatAll = %q, want both runs", fa)
	}
}

// P3-1: the tool line clears between tools (empty tool = clear).
func TestToolClearsOnEmptyUpdate(t *testing.T) {
	r := New()
	run := r.Begin(7, KindMain, "")
	r.Update(run.ID, 2, "shell_exec")
	if act := r.Active(7); len(act) != 1 || act[0].Tool != "shell_exec" {
		t.Fatalf("after tool update: %+v", act)
	}
	r.Update(run.ID, 2, "")
	if act := r.Active(7); len(act) != 1 || act[0].Tool != "" {
		t.Fatalf("tool did not clear: %+v", act)
	}
	if strings.Contains(r.Format(7), "shell_exec") {
		t.Errorf("Format still shows the cleared tool: %q", r.Format(7))
	}
}

// P3-2: tokens are visible while the run is still live.
func TestTokensVisibleWhileRunning(t *testing.T) {
	r := New()
	run := r.Begin(9, KindMain, "")
	r.SetTokens(run.ID, 4321)
	blk := r.Format(9)
	if !strings.Contains(blk, "4.3k tok") {
		t.Errorf("Format = %q, want the live token count", blk)
	}
}

// P3-4: a colliding id generator must never overwrite an entry.
func TestIDCollisionNeverOverwrites(t *testing.T) {
	r := New()
	r.idFn = func() string { return "r-same" }
	a := r.Begin(1, KindMain, "")
	b := r.Begin(1, KindMain, "")
	if a.ID == b.ID {
		t.Fatalf("second Begin reused id %q (overwrite)", a.ID)
	}
	if got := r.ActiveAll(); len(got) != 2 {
		t.Fatalf("ActiveAll() = %d, want 2 after a colliding id generator", len(got))
	}
	if len(r.order) != 2 {
		t.Fatalf("order rows = %d, want 2", len(r.order))
	}
}

// Residual P3 from the S1 review: Touch must not clear the tool the
// run is using.
func TestTouchPreservesToolAndStep(t *testing.T) {
	r := New()
	base := time.Now()
	r.nowFn = func() time.Time { return base }
	run := r.Begin(3, KindMain, "")
	r.Update(run.ID, 5, "browser")
	before := r.Active(3)[0]
	r.nowFn = func() time.Time { return base.Add(30 * time.Second) }
	r.Touch(run.ID)
	after := r.Active(3)[0]
	if after.Tool != "browser" || after.Step != 5 {
		t.Fatalf("Touch changed step/tool: %+v", after)
	}
	if !after.LastActivityAt.After(before.LastActivityAt) {
		t.Fatalf("Touch did not bump LastActivityAt (%v -> %v)", before.LastActivityAt, after.LastActivityAt)
	}
}
