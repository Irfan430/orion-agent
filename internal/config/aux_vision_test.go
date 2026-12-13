package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestAuxVisionConfigValidates(t *testing.T) {
	cfg := loadMergedConfig(t, `"default_provider":"or-free","aux_vision":{"provider":"deepseek","model":"deepseek-flash"},"providers":{"deepseek":{"api_key":"test-fake-key"}}`)
	p, m, ok := cfg.AuxVisionSettings()
	if !ok || p != "deepseek" || m != "deepseek-flash" {
		t.Errorf("AuxVisionSettings = %q/%q/%v", p, m, ok)
	}
}

func TestAuxVisionConfigRejectsBad(t *testing.T) {
	for name, js := range map[string]string{
		"no provider":  `"aux_vision":{"model":"x"}`,
		"unknown key":  `"aux_vision":{"provider":"deepseek","modle":"x"},"providers":{"deepseek":{"api_key":"k"}}`,
		"keyless paid": `"aux_vision":{"provider":"deepseek","model":"deepseek-flash"}`,
		"unknown prov": `"aux_vision":{"provider":"nope","model":"x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := loadMergedConfigErr(t, js)
			if err == nil || !strings.Contains(err.Error(), "aux_vision") {
				t.Errorf("err = %v, want aux_vision load error", err)
			}
		})
	}
}

func loadMergedConfigErr(t *testing.T, body string) (*Config, error) {
	t.Helper()
	for _, env := range []string{"ORION_PROVIDER", "ORION_API_KEY", "ORION_MODEL", "ORION_PRICE_REFRESH"} {
		t.Setenv(env, "")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	full := `{"data_dir":` + strconv.Quote(dir) + `,` + body + `}`
	if err := os.WriteFile(path, []byte(full), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}
