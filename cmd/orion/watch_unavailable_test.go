package main

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/budget"
)

// M-J3 fix1 P3: /watch in this turn-only entrypoint answers
// honestly unavailable (like /voice) instead of an agent turn
// claiming a watcher was enabled.
func TestDaemonTurnHandlerWatchUnavailable(t *testing.T) {
	prov := &daemonScriptProvider{}
	a := daemonTestApp(t, prov)
	defer a.Close()
	a.Budget = budget.New(100000)
	a.Config.TelegramAllowedChats = []int64{111}
	handler := daemonTurnHandler(a)
	reply, stats, err := handler(context.Background(), 111, "/watch news on cricket", nil, nil)
	if err != nil {
		t.Fatalf("/watch: err = %v", err)
	}
	if stats != nil {
		t.Errorf("/watch stats = %+v, want nil", stats)
	}
	if !strings.Contains(reply, "unavailable") || !strings.Contains(reply, "oriond") {
		t.Errorf("/watch reply = %q, want unavailable (use oriond)", reply)
	}
	if got := prov.Calls(); got != 0 {
		t.Errorf("provider calls after /watch = %d, want 0", got)
	}
}
