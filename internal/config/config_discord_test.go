// Discord channel config (M-E1, P2-13): opt-in, default OFF,
// fail-closed — enabling without a token or without an allowlisted
// user is a load-time error, never an open door.
package config

import (
	"strings"
	"testing"
)

func TestDiscordConfigDefaultsOffAndValidation(t *testing.T) {
	cfg := Default()
	if s := cfg.DiscordSettings(); s.Configured || s.Enabled {
		t.Errorf("default discord settings = %+v, want not configured / disabled", s)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config does not validate: %v", err)
	}

	valid := &DiscordConfig{
		Enabled:           true,
		Token:             "fake-discord-token-for-tests-only-0123456789",
		AllowedUserIDs:    []string{"222222222222222222"},
		AllowedChannelIDs: []string{"444444444444444444"},
	}
	cfg.Discord = valid
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid discord config rejected: %v", err)
	}
	if s := cfg.DiscordSettings(); !s.Configured || !s.Enabled || len(s.AllowedUserIDs) != 1 {
		t.Errorf("discord settings = %+v, want configured+enabled with 1 user", s)
	}

	cases := []struct {
		name string
		dc   *DiscordConfig
		want string
	}{
		{"enabled without token", &DiscordConfig{Enabled: true, AllowedUserIDs: []string{"222222222222222222"}}, "discord.token"},
		{"enabled with empty allowlist", &DiscordConfig{Enabled: true, Token: valid.Token}, "allowed_user_ids"},
		{"token with whitespace", &DiscordConfig{Enabled: true, Token: "bad token with spaces in it", AllowedUserIDs: valid.AllowedUserIDs}, "discord.token"},
		{"non-snowflake user id", &DiscordConfig{Enabled: true, Token: valid.Token, AllowedUserIDs: []string{"not-a-snowflake"}}, "allowed_user_ids"},
		{"non-snowflake channel id", &DiscordConfig{Enabled: true, Token: valid.Token, AllowedUserIDs: valid.AllowedUserIDs, AllowedChannelIDs: []string{"general"}}, "allowed_channel_ids"},
		{"zero user id", &DiscordConfig{Enabled: true, Token: valid.Token, AllowedUserIDs: []string{"0"}}, "allowed_user_ids"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Default()
			c.Discord = tc.dc
			err := c.Validate()
			if err == nil {
				t.Fatalf("Validate accepted %s", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not name %q", err, tc.want)
			}
			if strings.Contains(err.Error(), valid.Token) {
				t.Errorf("validation error leaks token: %v", err)
			}
		})
	}

	// Disabled with fields present is fine: the owner can stage the
	// section and flip one field to enable.
	c := Default()
	staged := *valid
	staged.Enabled = false
	c.Discord = &staged
	if err := c.Validate(); err != nil {
		t.Errorf("staged disabled discord rejected: %v", err)
	}
	if s := c.DiscordSettings(); !s.Configured || s.Enabled {
		t.Errorf("staged settings = %+v, want configured, disabled", s)
	}
}
