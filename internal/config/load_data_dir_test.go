package config

import (
	"os"
	"path/filepath"
	"testing"
)

// LoadDataDir (M-G1 fix round 1): offline report commands need
// only the data dir. It must resolve file data_dir and the env
// override with Load's precedence, without validating secrets —
// a config Load would reject (no API key for the default
// provider) still yields its data dir.
func TestLoadDataDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	// Deliberately invalid for Load: default provider needs a key.
	body := `{"default_provider":"openai","data_dir":"/tmp/orion-data-x","providers":{"openai":{"name":"openai","model":"gpt-4o-mini"}},"telegram_token":"123:secret"}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadDataDir(path)
	if err != nil {
		t.Fatalf("LoadDataDir: %v", err)
	}
	if got != "/tmp/orion-data-x" {
		t.Errorf("data dir = %q, want /tmp/orion-data-x", got)
	}
	t.Setenv("ORION_DATA_DIR", "/tmp/orion-data-env")
	if got, err = LoadDataDir(path); err != nil || got != "/tmp/orion-data-env" {
		t.Errorf("env override = %q, %v; want /tmp/orion-data-env", got, err)
	}
	// Missing file: default dir, no error (as Load).
	t.Setenv("ORION_DATA_DIR", "")
	def, err := DefaultE()
	if err != nil {
		t.Fatal(err)
	}
	if got, err = LoadDataDir(filepath.Join(dir, "nope.json")); err != nil || got != def.DataDir {
		t.Errorf("missing file = %q, %v; want default %q", got, err, def.DataDir)
	}
	// Malformed file is an error, not a silent default.
	if err := os.WriteFile(path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDataDir(path); err == nil {
		t.Error("malformed config: want error, got nil")
	}
	// Blank/relative resolved data_dir is rejected like Load's
	// Validate, not silently defaulted or cwd-relative (M-G1 fix
	// round 2 P3).
	for _, body := range []string{
		`{"data_dir":""}`,
		`{"data_dir":"   "}`,
		`{"data_dir":"relative/orion"}`,
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadDataDir(path); err == nil {
			t.Errorf("config %s: want error, got nil", body)
		}
	}
	// A bad file value the env overrides is not an error (Load
	// validates after applyEnv); a bad env value is.
	if err := os.WriteFile(path, []byte(`{"data_dir":"relative/orion"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORION_DATA_DIR", "/tmp/orion-data-env")
	if got, err = LoadDataDir(path); err != nil || got != "/tmp/orion-data-env" {
		t.Errorf("env rescuing relative file data_dir = %q, %v; want /tmp/orion-data-env", got, err)
	}
	for _, env := range []string{"relative/orion", "   "} {
		t.Setenv("ORION_DATA_DIR", env)
		if _, err := LoadDataDir(path); err == nil {
			t.Errorf("ORION_DATA_DIR=%q: want error, got nil", env)
		}
	}
}
