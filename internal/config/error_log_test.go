package config

import "testing"

func TestErrorLogSettingsDefaultOnAndOptOut(t *testing.T) {
	c := &Config{}
	if s := c.ErrorLogSettings(); !s.Enabled || s.MaxBytes <= 0 || s.MaxFiles <= 0 {
		t.Fatalf("default must be enabled with bounds: %+v", s)
	}
	c.ErrorLog = &ErrorLogConfig{Disabled: true}
	if s := c.ErrorLogSettings(); s.Enabled {
		t.Fatalf("opt-out ignored: %+v", s)
	}
	c.ErrorLog = &ErrorLogConfig{MaxBytes: 1 << 20, MaxFiles: 2}
	if s := c.ErrorLogSettings(); !s.Enabled || s.MaxBytes != 1<<20 || s.MaxFiles != 2 {
		t.Fatalf("custom bounds: %+v", s)
	}
}

func TestErrorLogValidateRejectsAbsurdBounds(t *testing.T) {
	base, err := DefaultE()
	if err != nil {
		t.Skip(err)
	}
	for _, el := range []*ErrorLogConfig{{MaxBytes: 10}, {MaxBytes: 1 << 40}, {MaxFiles: -1}, {MaxFiles: 999}} {
		c := *base
		c.ErrorLog = el
		if err := c.Validate(); err == nil {
			t.Fatalf("Validate accepted %+v", el)
		}
	}
}
