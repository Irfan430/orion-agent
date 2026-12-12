package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/errlog"
	"github.com/irfan/orion/internal/failstats"
)

// cmdStats is `orion stats` (M-G1): offline reports over the logs
// already on disk. Like `orion errors` it loads config only — no
// app build, no provider, no network — so it works while the
// daemon is down and never touches live state.
func cmdStats(args []string) error {
	if len(args) == 0 || isHelpArg(args[0]) {
		fmt.Print(`Usage: orion stats failures [--log PATH]

Failure-trace baseline (M-G1): judge every recorded turn pass/fail
from the daemon log's per-turn lines, and print first-error
categories with rates, sample size and date range. The error log
(<data_dir>/errors.log) is categorised as a separate table — it is
not per-turn. Aggregate only: no chat ids, no message text.

  --log PATH   daemon log to read (default <data_dir>/oriond.log;
               point it at a journal export if oriond logs there)
`)
		if len(args) == 0 {
			return fmt.Errorf("stats: needs a subcommand (try: orion stats failures)")
		}
		return nil
	}
	if args[0] != "failures" {
		return fmt.Errorf("stats: unknown subcommand %q (try: orion stats failures)", args[0])
	}
	// LoadDataDir, not Load: stats needs only the data dir, so it
	// must not decode (or validate) the config's secrets — a
	// missing API key should not block an offline report.
	dataDir, err := config.LoadDataDir("")
	if err != nil {
		return err
	}
	return runStatsFailures(args[1:], dataDir, os.Stdout)
}

func runStatsFailures(args []string, dataDir string, out io.Writer) error {
	logPath := filepath.Join(dataDir, "oriond.log")
	explicitLog := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--log":
			if i+1 >= len(args) {
				return fmt.Errorf("stats failures: --log needs a value")
			}
			i++
			logPath = args[i]
			explicitLog = true
		default:
			if isHelpArg(args[i]) {
				return cmdStats([]string{"--help"})
			}
			return fmt.Errorf("stats failures: unknown argument %q (try: orion stats --help)", args[i])
		}
	}
	var turns []failstats.TurnRecord
	f, err := os.Open(logPath)
	switch {
	case err == nil:
		var skipped int
		turns, skipped = failstats.ParseLog(f)
		_ = f.Close()
		if skipped > 0 {
			fmt.Fprintf(out, "note: skipped %d oversized log line(s) (>1MiB) while parsing %s\n", skipped, logPath)
		}
	case explicitLog:
		return fmt.Errorf("stats failures: open daemon log: %w", err)
	default:
		// The default path is a convention (run-oriond.sh), not a
		// guarantee: a systemd/journald install has no such file.
		// Say so and still report the error log, rather than
		// failing the whole command.
		fmt.Fprintf(out, "note: no daemon log at %s — turn table empty (use --log PATH for a journal export)\n", logPath)
	}
	// ReadTail with a large n returns every entry across rotations
	// (its internal trimming only bounds memory at 2n).
	errs, err := errlog.ReadTail(dataDir, 100000, errlog.Filter{})
	if err != nil {
		return err
	}
	rep := failstats.Aggregate(turns, errs)
	var b strings.Builder
	failstats.Format(&b, rep)
	_, err = io.WriteString(out, b.String())
	return err
}
