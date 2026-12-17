package budget

// Per-chat isolation S3 (F-08): the budget day follows the
// injected location, not hardcoded UTC.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sgtLoc(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestBudgetDayRollsAtLocationMidnight(t *testing.T) {
	sgt := sgtLoc(t)
	now := time.Date(2026, 12, 17, 23, 59, 0, 0, sgt)
	b := NewWithClock(1000, func() time.Time { return now })
	b.SetLocation(sgt)
	if err := b.Record(111, 900); err != nil {
		t.Fatal(err)
	}
	if got := b.Usage(111); got != 900 {
		t.Fatalf("Usage before SGT midnight = %d, want 900", got)
	}
	now = time.Date(2026, 12, 18, 0, 1, 0, 0, sgt)
	if got := b.Usage(111); got != 0 {
		t.Errorf("Usage after SGT midnight = %d, want 0 (day rolled)", got)
	}
	// The old UTC boundary (08:00 SGT) is inert inside one SGT day.
	now = time.Date(2026, 12, 18, 7, 59, 0, 0, sgt)
	if err := b.Record(111, 500); err != nil {
		t.Fatal(err)
	}
	now = time.Date(2026, 12, 18, 8, 1, 0, 0, sgt)
	if got := b.Usage(111); got != 500 {
		t.Errorf("Usage after 08:01 SGT = %d, want 500 (UTC boundary inert)", got)
	}
}

func TestBudgetResetAtLocationMidnight(t *testing.T) {
	sgt := sgtLoc(t)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, sgt)
	b := NewWithClock(1000, func() time.Time { return now })
	b.SetLocation(sgt)
	want := time.Date(2026, 12, 18, 0, 0, 0, 0, sgt)
	if got := b.ResetAt(); !got.Equal(want) {
		t.Errorf("ResetAt = %s, want %s", got, want)
	}
}

func TestBudgetExceededErrorNamesZone(t *testing.T) {
	sgt := sgtLoc(t)
	b := New(1000)
	b.SetLocation(sgt)
	_ = b.Record(111, 900)
	err := b.Check(111, 200)
	if err == nil || !strings.Contains(err.Error(), "(resets at midnight Asia/Singapore)") {
		t.Errorf("SGT exceeded error = %v, want resets at midnight Asia/Singapore", err)
	}
	legacy := New(1000)
	_ = legacy.Record(111, 900)
	err = legacy.Check(111, 200)
	if err == nil || !strings.Contains(err.Error(), "(resets at UTC midnight)") {
		t.Errorf("UTC exceeded error = %v, want legacy resets at UTC midnight", err)
	}
}

func TestBudgetLocationNilSafe(t *testing.T) {
	var nilBudget *Budget
	if got := nilBudget.Location(); got != time.UTC {
		t.Errorf("nil Budget Location = %v, want UTC", got)
	}
	b := New(0)
	if got := b.Location(); got != time.UTC {
		t.Errorf("unset Location = %v, want UTC", got)
	}
	b.SetLocation(sgtLoc(t))
	if got := b.Location().String(); got != "Asia/Singapore" {
		t.Errorf("Location = %q, want Asia/Singapore", got)
	}
	b.SetLocation(nil)
	if got := b.Location(); got != time.UTC {
		t.Errorf("SetLocation(nil) Location = %v, want UTC", got)
	}
}

func TestBudgetSwitchDayPersistedBothDirections(t *testing.T) {
	sgt := sgtLoc(t)
	// 2026-12-18 01:00 SGT is still 2026-12-17 in UTC.
	now := time.Date(2026, 12, 18, 1, 0, 0, 0, sgt)
	write := func(day string) string {
		path := filepath.Join(t.TempDir(), "budget.json")
		body := `{"version":1,"day":"` + day + `","chats":{"111":{"used":500,"prompt":500,"completion":0,"subagent":0}}}`
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// Stored day equals today in the new zone: usage carries over.
	b := NewWithClock(0, func() time.Time { return now })
	b.SetLocation(sgt)
	n, err := b.SetFile(write("2026-12-18"))
	if err != nil || n != 1 || b.Usage(111) != 500 {
		t.Errorf("same SGT day: n=%d err=%v usage=%d, want 1/nil/500", n, err, b.Usage(111))
	}
	// Stored day is UTC-today but SGT-yesterday: loads empty.
	b2 := NewWithClock(0, func() time.Time { return now })
	b2.SetLocation(sgt)
	n, err = b2.SetFile(write("2026-12-17"))
	if err != nil || n != 0 || b2.Usage(111) != 0 {
		t.Errorf("SGT yesterday: n=%d err=%v usage=%d, want 0/nil/0", n, err, b2.Usage(111))
	}
}

func TestBudgetAlertDayShiftsWithLocation(t *testing.T) {
	sgt := sgtLoc(t)
	now := time.Date(2026, 12, 17, 23, 59, 0, 0, sgt)
	b := NewWithClock(0, func() time.Time { return now })
	b.SetLocation(sgt)
	b.SetAlertThreshold(100)
	_ = b.Record(111, 150)
	if _, _, crossed := b.CheckAlert(111); !crossed {
		t.Fatal("want alert crossing before SGT midnight")
	}
	if err := b.MarkAlerted(111); err != nil {
		t.Fatal(err)
	}
	if _, _, crossed := b.CheckAlert(111); crossed {
		t.Fatal("alerted chat must not re-cross same SGT day")
	}
	now = time.Date(2026, 12, 18, 0, 1, 0, 0, sgt)
	_ = b.Record(111, 150)
	if _, _, crossed := b.CheckAlert(111); !crossed {
		t.Error("alert must re-arm after SGT midnight")
	}
}
