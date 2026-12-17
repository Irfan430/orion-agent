package config

// Per-chat isolation S3 (F-08): budget_timezone validation.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBudgetTimezoneValidate(t *testing.T) {
	for _, good := range []string{"", "UTC", "Asia/Singapore", " America/New_York "} {
		cfg := Default()
		cfg.BudgetTimezone = good
		if err := cfg.Validate(); err != nil {
			t.Errorf("budget_timezone %q: Validate = %v, want nil", good, err)
		}
	}
	bad := []string{"Local", "Bogus/Zone", "Asia/ Singapore", "Asia/\x01Singapore", strings.Repeat("A", 65)}
	for _, zone := range bad {
		cfg := Default()
		cfg.BudgetTimezone = zone
		err := cfg.Validate()
		if err == nil {
			t.Errorf("budget_timezone %q: Validate = nil, want error", zone)
		} else if !strings.Contains(err.Error(), "budget_timezone") {
			t.Errorf("budget_timezone %q: error %q must name budget_timezone", zone, err)
		}
	}
}

func TestBudgetTimezoneLocationAndJSON(t *testing.T) {
	cfg := Default()
	loc, err := cfg.BudgetLocation()
	if err != nil || loc != time.UTC {
		t.Errorf("empty zone BudgetLocation = %v, %v; want UTC, nil", loc, err)
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "budget_timezone") {
		t.Error("empty budget_timezone must be omitted from JSON (legacy byte-identical)")
	}
	cfg.BudgetTimezone = "Asia/Singapore"
	loc, err = cfg.BudgetLocation()
	if err != nil || loc.String() != "Asia/Singapore" {
		t.Errorf("SGT BudgetLocation = %v, %v", loc, err)
	}
	data, err = json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"budget_timezone":"Asia/Singapore"`) {
		t.Errorf("JSON missing budget_timezone: %s", data)
	}
	cfg.BudgetTimezone = "Bogus/Zone"
	if _, err := cfg.BudgetLocation(); err == nil || !strings.Contains(err.Error(), "Bogus/Zone") {
		t.Errorf("invalid zone BudgetLocation error = %v, want it to name the zone", err)
	}
}
