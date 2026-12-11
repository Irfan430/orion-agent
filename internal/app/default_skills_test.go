package app

// M-D2 (P2-11): loadSkills seeds the curated builtin defaults into
// <dataDir>/skills before loading, so a fresh data dir lists them
// (source builtin) and a user edit survives the next load.

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/skills"
)

func TestLoadSkillsSeedsBuiltinDefaults(t *testing.T) {
	dataDir := t.TempDir()
	var logBuf bytes.Buffer
	logger := log.New(&logBuf, "", 0)

	reg := loadSkills(dataDir, logger, nil)
	defaults, err := skills.BuiltinDefaults()
	if err != nil {
		t.Fatalf("BuiltinDefaults: %v", err)
	}
	if got := len(reg.List()); got != len(defaults) {
		t.Fatalf("fresh data dir: loaded %d skills, want %d defaults", got, len(defaults))
	}
	for _, s := range reg.List() {
		if s.Source != "builtin" {
			t.Errorf("%s: Source = %q, want builtin", s.Name, s.Source)
		}
	}
	if !strings.Contains(logBuf.String(), "seeded") {
		t.Errorf("seeding not logged; log = %q", logBuf.String())
	}

	// Edit one seeded default and delete another: the next load
	// must keep the edit and keep the deletion deleted.
	edited := filepath.Join(dataDir, "skills", defaults[0].FileName)
	if err := os.WriteFile(edited, []byte(defaults[0].Content+"\nMine.\n"), 0o600); err != nil {
		t.Fatalf("edit seeded skill: %v", err)
	}
	deleted := filepath.Join(dataDir, "skills", defaults[1].FileName)
	if err := os.Remove(deleted); err != nil {
		t.Fatalf("delete seeded skill: %v", err)
	}
	reg = loadSkills(dataDir, logger, nil)
	if got := len(reg.List()); got != len(defaults)-1 {
		t.Errorf("after edit+delete: loaded %d, want %d", got, len(defaults)-1)
	}
	if s, ok := reg.Get(defaults[0].Name); !ok || s.Source != "user" || !strings.Contains(s.Content, "Mine.") {
		t.Errorf("edited default = source %q found %v, want user edit preserved", s.Source, ok)
	}
	if _, ok := reg.Get(defaults[1].Name); ok {
		t.Errorf("deleted default %q came back", defaults[1].Name)
	}
}
