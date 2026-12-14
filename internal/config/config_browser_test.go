package config

// M-C9c (P2-8c): browser config — absent means the browser tool is
// OFF; present enables a local headless Chromium explicitly.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadBrowserConfig(t *testing.T, body string) (*Config, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	full := strings.Replace(body, "__DIR__", dir, 1)
	if err := os.WriteFile(path, []byte(full), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestBrowserOffByDefault(t *testing.T) {
	cfg, err := loadBrowserConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__"}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Browser != nil {
		t.Fatalf("Browser = %+v, want nil (off) when absent", cfg.Browser)
	}
	if _, _, enabled := cfg.BrowserSettings(); enabled {
		t.Fatal("BrowserSettings enabled with no browser config")
	}
}

func TestBrowserDefaultsAndExplicit(t *testing.T) {
	cfg, err := loadBrowserConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","browser":{}}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	binary, noSandbox, enabled := cfg.BrowserSettings()
	if !enabled || binary != "" || noSandbox {
		t.Fatalf("settings = binary %q noSandbox %v enabled %v, want auto/false/true", binary, noSandbox, enabled)
	}
	cfg, err = loadBrowserConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","browser":{"binary":"/usr/bin/chromium","no_sandbox":true}}`)
	if err != nil {
		t.Fatalf("Load explicit: %v", err)
	}
	binary, noSandbox, enabled = cfg.BrowserSettings()
	if !enabled || binary != "/usr/bin/chromium" || !noSandbox {
		t.Fatalf("settings = binary %q noSandbox %v enabled %v", binary, noSandbox, enabled)
	}
}

func TestBrowserValidateErrors(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"relative binary path", `{"default_provider":"ollama","data_dir":"__DIR__","browser":{"binary":"bin/chromium"}}`, "binary"},
		{"binary with newline", "{\"default_provider\":\"ollama\",\"data_dir\":\"__DIR__\",\"browser\":{\"binary\":\"chromium\\n--evil\"}}", "binary"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadBrowserConfig(t, tc.body)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("Load err = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestBrowserSessionConfig(t *testing.T) {
	// Headless enabled, session absent: session stays off.
	cfg, err := loadBrowserConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","browser":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	if enabled, _ := cfg.BrowserSessionSettings(); enabled {
		t.Fatal("session enabled without browser.session.enabled")
	}
	// Explicit opt-in, default port (0 = 9222 in the tool).
	cfg, err = loadBrowserConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","browser":{"session":{"enabled":true}}}`)
	if err != nil {
		t.Fatal(err)
	}
	enabled, bidi := cfg.BrowserSessionSettings()
	if !enabled || bidi != 0 {
		t.Fatalf("session settings = %v %d, want true 0", enabled, bidi)
	}
	// Explicit port.
	cfg, err = loadBrowserConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","browser":{"session":{"enabled":true,"firefox_bidi_port":9222}}}`)
	if err != nil {
		t.Fatal(err)
	}
	enabled, bidi = cfg.BrowserSessionSettings()
	if !enabled || bidi != 9222 {
		t.Fatalf("session settings = %v %d, want true 9222", enabled, bidi)
	}
	// Session-only: "enabled": false disables headless extract
	// while the session opt-in stays on.
	cfg, err = loadBrowserConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","browser":{"enabled":false,"session":{"enabled":true}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, headless := cfg.BrowserSettings(); headless {
		t.Fatal("headless enabled despite browser.enabled=false")
	}
	if enabled, _ := cfg.BrowserSessionSettings(); !enabled {
		t.Fatal("session disabled in session-only config")
	}
	// Out-of-range port rejected at load, field named.
	_, err = loadBrowserConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","browser":{"session":{"enabled":true,"firefox_bidi_port":70000}}}`)
	if err == nil || !strings.Contains(err.Error(), "firefox_bidi_port") {
		t.Fatalf("err = %v, want firefox_bidi_port validation", err)
	}
}
