package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// openJournalTurnLog reads the daemon's per-turn lines from the
// systemd journal. It is a var so tests can stub the journal
// without a live systemd. The returned string names the source
// for the report note.
var openJournalTurnLog = journalTurnLog

// journalTurnLog is the production journal reader: oriond logs
// to stderr, so under systemd (deploy/systemd/orion.service)
// the per-turn usage lines exist only in the journal — there is
// no <data_dir>/oriond.log unless run-oriond.sh created one.
// Try the user unit first (the laptop install), then the system
// unit (the VM install). -o cat yields the raw daemon lines the
// parser already understands; --grep keeps the export to turn
// records only. journalctl exits non-zero when nothing matches,
// which is the fall-through signal to the next unit.
func journalTurnLog() (io.ReadCloser, string, error) {
	var errs []string
	for _, args := range [][]string{
		{"--user", "-u", "orion"},
		{"-u", "orion"},
	} {
		full := append(append([]string{}, args...),
			"--no-pager", "-o", "cat", "--grep", `turn (usage|refused)`)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		out, err := exec.CommandContext(ctx, "journalctl", full...).Output()
		cancel()
		if err != nil {
			errs = append(errs, fmt.Sprintf("journalctl %s: %v", strings.Join(args, " "), err))
			continue
		}
		if len(bytes.TrimSpace(out)) == 0 {
			errs = append(errs, fmt.Sprintf("journalctl %s: no turn records", strings.Join(args, " ")))
			continue
		}
		return io.NopCloser(bytes.NewReader(out)), "journalctl " + strings.Join(args, " "), nil
	}
	return nil, "", fmt.Errorf("%s", strings.Join(errs, "; "))
}
