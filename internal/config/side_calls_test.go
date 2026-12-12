// M-H5: side_calls config block — parse, validate, defaults.
// Absent block = side calls stay on the main model (today's
// behaviour, unchanged). A present block names the ONE provider/
// model mechanical sub-tasks may route to; nothing is ever routed
// to a model the owner did not name here.
package config

import (
	"strings"
	"testing"
)

func TestSideCallsConfigDefaultsAndValidation(t *testing.T) {
	// Absent: not configured, escalation default reported true.
	cfg, err := loadFreePoolConfig(t, `"default_provider":"ollama"`)
	if err != nil {
		t.Fatalf("Load absent: %v", err)
	}
	if s := cfg.SideCallSettings(); s.Configured {
		t.Errorf("absent side_calls: Configured = true, want false (%+v)", s)
	}

	// Present, provider+model only: all tasks, escalate default on.
	cfg, err = loadFreePoolConfig(t, `"default_provider":"ollama","providers":{"openrouter":{"api_key":"k","model":"big/model"}},"side_calls":{"provider":"openrouter","model":"vendor/cheap:free"}`)
	if err != nil {
		t.Fatalf("Load present: %v", err)
	}
	s := cfg.SideCallSettings()
	if !s.Configured || s.Provider != "openrouter" || s.Model != "vendor/cheap:free" || !s.Escalate {
		t.Errorf("settings = %+v, want openrouter/vendor/cheap:free escalate=true", s)
	}
	if len(s.Tasks) != len(SideCallTasks) {
		t.Errorf("tasks = %v, want all %v", s.Tasks, SideCallTasks)
	}

	// Explicit tasks + escalate off.
	cfg, err = loadFreePoolConfig(t, `"default_provider":"ollama","side_calls":{"provider":"ollama","model":"tiny","tasks":["selector","review"],"escalate":false}`)
	if err != nil {
		t.Fatalf("Load explicit: %v", err)
	}
	s = cfg.SideCallSettings()
	if s.Escalate || len(s.Tasks) != 2 || s.Tasks[0] != "selector" || s.Tasks[1] != "review" {
		t.Errorf("settings = %+v, want tasks [selector review] escalate=false", s)
	}

	bad := []struct{ name, body, want string }{
		{"no provider", `"side_calls":{"model":"x"}`, "side_calls.provider"},
		{"unknown provider", `"side_calls":{"provider":"nope","model":"x"}`, "unknown provider"},
		{"paid provider without key", `"side_calls":{"provider":"openrouter","model":"vendor/cheap:free"}`, "requires an API key"},
		{"unknown task", `"side_calls":{"provider":"ollama","model":"tiny","tasks":["classify"]}`, "side_calls.tasks"},
		{"duplicate task", `"side_calls":{"provider":"ollama","model":"tiny","tasks":["selector","selector"]}`, "duplicate"},
		{"empty task", `"side_calls":{"provider":"ollama","model":"tiny","tasks":[""]}`, "side_calls.tasks"},
		// A typo'd key must not silently drop the owner's
		// intent (tasks/escalate ignored = every task routes,
		// escalation on) while they believe otherwise.
		{"unknown field task typo", `"side_calls":{"provider":"ollama","model":"tiny","task":["selector"]}`, `unknown field "task"`},
		{"unknown field escalat typo", `"side_calls":{"provider":"ollama","model":"tiny","escalat":false}`, `unknown field "escalat"`},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadFreePoolConfig(t, `"default_provider":"ollama",`+tc.body)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want containing %q", err, tc.want)
			}
		})
	}
}
