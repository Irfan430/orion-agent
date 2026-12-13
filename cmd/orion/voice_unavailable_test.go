package main

// M-J2 fix round 1 (P3): /voice in this turn-only entrypoint
// must answer honestly unavailable instead of running an agent
// turn that could claim the toggle changed (no session store,
// no synthesizer wiring here — oriond owns /voice).

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/budget"
)

func TestDaemonTurnHandlerVoiceUnavailable(t *testing.T) {
	prov := &daemonScriptProvider{}
	a := daemonTestApp(t, prov)
	defer a.Close()
	a.Budget = budget.New(100000)
	a.Config.TelegramAllowedChats = []int64{111}
	handler := daemonTurnHandler(a)
	reply, stats, err := handler(context.Background(), 111, "/voice on", nil, nil)
	if err != nil {
		t.Fatalf("/voice on: err = %v", err)
	}
	if stats != nil {
		t.Errorf("/voice stats = %+v, want nil", stats)
	}
	if !strings.Contains(reply, "unavailable") || !strings.Contains(reply, "oriond") {
		t.Errorf("/voice reply = %q, want unavailable-in-this-entrypoint (use oriond)", reply)
	}
	if got := prov.Calls(); got != 0 {
		t.Errorf("provider calls after /voice = %d, want 0 (no agent turn)", got)
	}
}
