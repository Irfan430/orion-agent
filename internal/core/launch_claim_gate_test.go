package core

// Round 21: the model claimed Firefox opened and media was
// playing from a launch result that only proved a transient pid.
// The system prompt must gate open/playback claims on the launch
// result's verification line plus a screenshot/ground check.

import (
	"strings"
	"testing"
)

func TestSystemPromptGatesLaunchClaims(t *testing.T) {
	for _, want := range []string{
		"never claim an app, window or tab is open or media is playing",
		"only proves what its verification line states",
		"verify with screenshot/ground first, or say it is unverified",
	} {
		if !strings.Contains(systemPrompt, want) {
			t.Errorf("systemPrompt missing launch claim gate %q", want)
		}
	}
}
