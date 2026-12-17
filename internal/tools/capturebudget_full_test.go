// Tests for P0-8 (round 216): full access lifts the shared
// desktop budget and the grounding TTL; default, zero and bogus
// modes keep the historical limits byte-for-byte. The pool stays
// shared — parent and children together, children never reset it.
package tools

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/accessmode"
)

// TestCaptureLimitsByMode pins the numbers: default 15/120, full
// 150/1200 (10x, finite fail-closed bound), zero and bogus modes
// fail closed to default.
func TestCaptureLimitsByMode(t *testing.T) {
	for _, tc := range []struct {
		mode             accessmode.Mode
		wantTurn, wantHr int
	}{
		{accessmode.Default, 15, 120},
		{accessmode.Mode(""), 15, 120},
		{accessmode.Mode("bogus"), 15, 120},
		{accessmode.Full, 150, 1200},
	} {
		turn, hour := captureLimits(tc.mode)
		if turn != tc.wantTurn || hour != tc.wantHr {
			t.Errorf("captureLimits(%q) = %d/%d, want %d/%d", tc.mode, turn, hour, tc.wantTurn, tc.wantHr)
		}
	}
}

// TestCaptureBudgetFullSharedPoolAcrossTools: in full mode ground,
// screenshot and input draw on ONE 150/turn pool — past the old 15
// without refusal, refused at 151 with the actual full limit named
// in each tool's own words.
func TestCaptureBudgetFullSharedPoolAcrossTools(t *testing.T) {
	budget := NewCaptureBudget()
	clock := time.Now()
	tick := func() time.Time { clock = clock.Add(2 * time.Second); return clock }

	ground := newGroundToolWithBudgetMode(budget, true, accessmode.Full)
	ground.now = func() time.Time { return clock }
	shot := newScreenshotToolWithBudgetMode(budget, true, accessmode.Full)
	shot.now = func() time.Time { return clock }
	input := newInputToolWithBudgetMode(budget, true, accessmode.Full)
	input.now = func() time.Time { return clock }

	// 100 groundings + 25 screenshots + 25 inputs = the full pool.
	// The 16th call overall (past the default cap) must succeed.
	for i := 0; i < 100; i++ {
		tick()
		if err := ground.checkRateLimit(); err != nil {
			t.Fatalf("full ground checkRateLimit #%d = %v, want nil", i+1, err)
		}
	}
	for i := 0; i < 25; i++ {
		tick()
		if err := shot.checkRateLimit(true); err != nil {
			t.Fatalf("full screenshot checkRateLimit #%d = %v, want nil", i+1, err)
		}
	}
	for i := 0; i < 25; i++ {
		tick()
		if err := input.checkRateLimit(); err != nil {
			t.Fatalf("full input checkRateLimit #%d = %v, want nil", i+1, err)
		}
	}
	if got := budget.TurnCalls(); got != 150 {
		t.Fatalf("TurnCalls = %d, want 150", got)
	}
	// The pool is spent: every tool refuses, naming 150 — the
	// actual limit for the mode, not the default 15.
	tick()
	if err := ground.checkRateLimit(); err == nil || !strings.Contains(err.Error(), "at most 150 groundings per turn") {
		t.Errorf("151st full grounding = %v, want the 150 per-turn limit", err)
	}
	tick()
	if err := shot.checkRateLimit(true); err == nil || !strings.Contains(err.Error(), "at most 150 captures per turn") {
		t.Errorf("151st full capture = %v, want the 150 per-turn limit", err)
	}
	tick()
	if err := input.checkRateLimit(); err == nil || !strings.Contains(err.Error(), "at most 150 input calls per turn") {
		t.Errorf("151st full input = %v, want the 150 per-turn limit", err)
	}
	if got := budget.TurnCalls(); got != 150 {
		t.Errorf("TurnCalls after refusals = %d, want 150 (a refusal records nothing)", got)
	}
}

// TestCaptureBudgetFullHourCap: the full hour bound is 1200 —
// finite, so a runaway loop still stops — and the refusal is the
// hour error, not the turn error.
func TestCaptureBudgetFullHourCap(t *testing.T) {
	turn, hour := captureLimits(accessmode.Full)
	b := NewCaptureBudget()
	now := time.Now()
	for i := 0; i < hour; i++ {
		if i > 0 && i%turn == 0 {
			b.BeginTurn()
		}
		if err := b.Charge(now.Add(time.Duration(i)*time.Second), turn, hour); err != nil {
			t.Fatalf("full Charge #%d = %v, want nil", i+1, err)
		}
	}
	b.BeginTurn() // the hour cap, not the turn cap, is under test
	if err := b.Charge(now.Add(30*time.Minute), turn, hour); !errors.Is(err, errCaptureBudgetHour) {
		t.Errorf("1201st full Charge in an hour = %v, want errCaptureBudgetHour", err)
	}
}

// TestCaptureBudgetFullParentAndChildShare: a full parent's child
// registry (mode inherited, P0-6) charges the same lifted pool and
// cannot reset it — no fresh budget minted for children.
func TestCaptureBudgetFullParentAndChildShare(t *testing.T) {
	budget := NewCaptureBudget()
	clock := time.Now()

	parentReg, err := DefaultRegistryWithDeps(ToolDeps{AccessMode: accessmode.Full, CaptureBudget: budget, CaptureBudgetOwner: true})
	if err != nil {
		t.Fatalf("parent DefaultRegistryWithDeps: %v", err)
	}
	childReg, err := DefaultRegistryWithDeps(ToolDeps{AccessMode: accessmode.Full, CaptureBudget: budget, CaptureBudgetOwner: false})
	if err != nil {
		t.Fatalf("child DefaultRegistryWithDeps: %v", err)
	}
	parentGroundRaw, ok := parentReg.Get("ground")
	if !ok {
		t.Fatalf("parent registry has no ground tool")
	}
	parentGround, ok := parentGroundRaw.(*groundTool)
	if !ok {
		t.Fatalf("parent registry ground tool is %T, want *groundTool", parentGroundRaw)
	}
	childShotRaw, ok := childReg.Get("screenshot")
	if !ok {
		t.Fatalf("child registry has no screenshot tool")
	}
	childShot, ok := childShotRaw.(*screenshotTool)
	if !ok {
		t.Fatalf("child registry screenshot tool is %T, want *screenshotTool", childShotRaw)
	}
	parentGround.now = func() time.Time { return clock }
	childShot.now = func() time.Time { return clock }

	// The parent spends the whole lifted pool.
	for i := 0; i < 150; i++ {
		clock = clock.Add(2 * time.Second)
		if err := parentGround.checkRateLimit(); err != nil {
			t.Fatalf("parent full ground checkRateLimit #%d = %v, want nil", i+1, err)
		}
	}
	// The child gets nothing: no fresh 150 (or 15) of its own, and
	// the refusal names the full limit.
	clock = clock.Add(2 * time.Second)
	if err := childShot.checkRateLimit(true); err == nil || !strings.Contains(err.Error(), "at most 150 captures per turn") {
		t.Errorf("child screenshot on a spent full pool = %v, want the 150 per-turn limit", err)
	}
	// The child's BeginTurn must NOT reset the shared budget.
	childReg.BeginTurn()
	clock = clock.Add(2 * time.Second)
	if err := childShot.checkRateLimit(true); err == nil {
		t.Errorf("child screenshot after child BeginTurn = nil, want the per-turn limit (child must not reset the shared budget)")
	}
	if got := budget.TurnCalls(); got != 150 {
		t.Errorf("TurnCalls after child BeginTurn = %d, want 150", got)
	}
	// The parent's BeginTurn resets the pool for parent and child.
	parentReg.BeginTurn()
	clock = clock.Add(2 * time.Second)
	if err := childShot.checkRateLimit(true); err != nil {
		t.Errorf("child screenshot after parent BeginTurn = %v, want nil", err)
	}
}

// TestGroundSnapshotTTLFullVsDefault: a 5-minute-old grounding is
// stale in default (60 s TTL, refusal names it) and fresh in full
// (10 min TTL); past 10 minutes full refuses too, naming 10m0s.
func TestGroundSnapshotTTLFullVsDefault(t *testing.T) {
	if got := groundSnapshotTTLFor(accessmode.Default); got != 60*time.Second {
		t.Errorf("groundSnapshotTTLFor(default) = %v, want 1m0s", got)
	}
	if got := groundSnapshotTTLFor(accessmode.Mode("bogus")); got != 60*time.Second {
		t.Errorf("groundSnapshotTTLFor(bogus) = %v, want 1m0s (fail closed)", got)
	}
	if got := groundSnapshotTTLFor(accessmode.Full); got != 10*time.Minute {
		t.Errorf("groundSnapshotTTLFor(full) = %v, want 10m0s", got)
	}

	resetGroundSnapshots()
	now := time.Now()
	els := []groundElement{{ID: 1, Centre: groundPoint{X: 100, Y: 100}}}
	groundSnapshots.register("g-5min", 0, now.Add(-5*time.Minute), els, nil)
	ctx := context.Background()
	if err := ValidateGroundSnapshot(ctx, "g-5min", 1); err == nil || !strings.Contains(err.Error(), "max 1m0s") {
		t.Errorf("default validate of 5m-old snapshot = %v, want stale refusal naming max 1m0s", err)
	}
	if err := ValidateGroundSnapshotMode(ctx, "g-5min", 1, accessmode.Full); err != nil {
		t.Errorf("full validate of 5m-old snapshot = %v, want nil (10m TTL)", err)
	}
	if _, err := GroundSnapshotElementCentreMode(ctx, "g-5min", 1, accessmode.Full); err != nil {
		t.Errorf("full centre of 5m-old snapshot = %v, want nil", err)
	}

	resetGroundSnapshots()
	groundSnapshots.register("g-11min", 0, now.Add(-11*time.Minute), els, nil)
	if err := ValidateGroundSnapshotMode(ctx, "g-11min", 1, accessmode.Full); err == nil || !strings.Contains(err.Error(), "max 10m0s") {
		t.Errorf("full validate of 11m-old snapshot = %v, want stale refusal naming max 10m0s", err)
	}
}

// TestRequireFreshGroundingFullVsDefault: the coordinate-op gate
// reads the input tool's mode — a 5-minute-old grounding passes in
// full and refuses in default, naming the actual TTL either way.
func TestRequireFreshGroundingFullVsDefault(t *testing.T) {
	resetGroundSnapshots()
	groundSnapshots.register("g-5min", 0, time.Now().Add(-5*time.Minute),
		[]groundElement{{ID: 1, Centre: groundPoint{X: 100, Y: 100}}}, nil)

	full := newInputToolWithBudgetMode(NewCaptureBudget(), true, accessmode.Full)
	if err := full.requireFreshGrounding(); err != nil {
		t.Errorf("full requireFreshGrounding with 5m-old grounding = %v, want nil", err)
	}
	def := newInputToolWithBudgetMode(NewCaptureBudget(), true, accessmode.Default)
	if err := def.requireFreshGrounding(); err == nil || !strings.Contains(err.Error(), "last 1m0s") {
		t.Errorf("default requireFreshGrounding with 5m-old grounding = %v, want refusal naming last 1m0s", err)
	}
}
