package app

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/runs"
)

// Multitask S1: the /status body carries a Runs block for the runs
// the registry knows about (live values, per chat), and a finished
// turn leaves no live entry behind.
func TestStatusLineShowsRunningRuns(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Runs = runs.New()
	run := a.Runs.Begin(111, runs.KindMain, "")
	a.Runs.Update(run.ID, 4, "shell_exec")

	line := a.StatusLineForChat(111)
	for _, want := range []string{"running 1", run.ID, "step 4", "shell_exec"} {
		if !strings.Contains(line, want) {
			t.Errorf("StatusLineForChat = %q, missing %q", line, want)
		}
	}
	if other := a.StatusLineForChat(222); strings.Contains(other, run.ID) {
		t.Errorf("chat 222 status shows chat 111's run: %q", other)
	}
	if g := a.StatusLine(); !strings.Contains(g, run.ID) {
		t.Errorf("StatusLine = %q, missing the global run", g)
	}
	// A negative group chat id is a real chat: its /status must not
	// show another chat's run (Muse #1 S1 review P2).
	grp := a.Runs.Begin(-1001234567890, runs.KindMain, "")
	if s := a.StatusLineForChat(111); strings.Contains(s, grp.ID) {
		t.Errorf("chat 111 status leaks the group run: %q", s)
	}
	if s := a.StatusLineForChat(-1001234567890); !strings.Contains(s, grp.ID) || strings.Contains(s, run.ID) {
		t.Errorf("group status = %q, want only the group run", s)
	}
	a.Runs.End(grp.ID, runs.StatusDone)
	a.Runs.End(run.ID, runs.StatusDone)
	if strings.Contains(a.StatusLineForChat(111), run.ID) {
		t.Error("ended run still shown in /status")
	}
}

func TestTurnRegistersAndClearsRun(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Runs = runs.New()
	if _, _, err := a.HandleStreamForChat(context.Background(), 111, "hello", nil); err != nil {
		t.Fatal(err)
	}
	if got := a.Runs.Active(111); len(got) != 0 {
		t.Errorf("after the turn, Active(111) = %+v, want empty", got)
	}
}
