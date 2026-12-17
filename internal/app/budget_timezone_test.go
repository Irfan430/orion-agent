package app

// Per-chat isolation S3 (F-08): alert text, /usage reset line,
// BudgetLocation helper, Build wiring.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/budget"
	"github.com/irfan/orion/internal/config"
)

func TestFormatBudgetAlertMessageLocation(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	msg := FormatBudgetAlertMessage(111, 120, 100, 0, sgt)
	if !strings.Contains(msg, "Usage resets at midnight Asia/Singapore.") {
		t.Errorf("SGT alert:\n%s", msg)
	}
	msg = FormatBudgetAlertMessage(111, 120, 100, 0, nil)
	if !strings.Contains(msg, "Usage resets at UTC midnight.") {
		t.Errorf("legacy alert:\n%s", msg)
	}
}

func TestAppBudgetLocationNilSafe(t *testing.T) {
	var nilApp *App
	if got := nilApp.BudgetLocation(); got != time.UTC {
		t.Errorf("nil App BudgetLocation = %v, want UTC", got)
	}
	a := &App{}
	if got := a.BudgetLocation(); got != time.UTC {
		t.Errorf("nil Budget BudgetLocation = %v, want UTC", got)
	}
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	a.Budget = budget.New(0)
	a.Budget.SetLocation(sgt)
	if got := a.BudgetLocation().String(); got != "Asia/Singapore" {
		t.Errorf("BudgetLocation = %q, want Asia/Singapore", got)
	}
}

func TestUsageLineResetZone(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Budget: budget.New(100000)}
	a.Budget.SetLocation(sgt)
	line := a.UsageLineForChat(111)
	if !strings.Contains(line, "00:00 +08 (Asia/Singapore)") {
		t.Errorf("/usage SGT reset line:\n%s", line)
	}
	legacy := &App{Budget: budget.New(100000)}
	line = legacy.UsageLineForChat(111)
	if !strings.Contains(line, "00:00 UTC)") || strings.Contains(line, "(UTC)") {
		t.Errorf("/usage legacy reset line:\n%s", line)
	}
}

func TestBuildBudgetTimezone(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.Default()
	cfg.DataDir = filepath.Join(dir, "data")
	cfg.BudgetTimezone = "Asia/Singapore"
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatalf("Save config: %v", err)
	}
	a, err := Build(cfgPath)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer a.Close()
	if got := a.BudgetLocation().String(); got != "Asia/Singapore" {
		t.Errorf("Build BudgetLocation = %q, want Asia/Singapore", got)
	}
}

func TestBuildBudgetTimezoneInvalidFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	body := `{"data_dir":"` + filepath.Join(dir, "data") + `","budget_timezone":"Bogus/Zone"}`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Build(cfgPath)
	if err == nil || !strings.Contains(err.Error(), "Bogus/Zone") {
		t.Errorf("Build invalid zone error = %v, want it to name Bogus/Zone", err)
	}
}
