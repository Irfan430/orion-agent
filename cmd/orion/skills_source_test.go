package main

// M-D2 (P2-11): `orion skills` shows each skill's source —
// [builtin] for an untouched seeded default, [user] otherwise.

import (
	"testing"

	"github.com/irfan/orion/internal/skills"
)

func TestFormatSkillLineShowsSource(t *testing.T) {
	cases := []struct {
		skill skills.Skill
		want  string
	}{
		{skills.Skill{Name: "web-research", Description: "Research.", Source: "builtin"},
			"web-research [builtin] — Research."},
		{skills.Skill{Name: "mine", Description: "Mine.", Source: "user"},
			"mine [user] — Mine."},
		{skills.Skill{Name: "bare", Description: "Bare."},
			"bare — Bare."},
	}
	for _, c := range cases {
		if got := formatSkillLine(c.skill); got != c.want {
			t.Errorf("formatSkillLine(%+v) = %q, want %q", c.skill, got, c.want)
		}
	}
}
