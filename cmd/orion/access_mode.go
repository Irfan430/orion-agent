package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/config"
)

// cmdAccessMode is the `orion access-mode default|full|status`
// toggle for the one shared owner security mode (config
// access_mode; owner orders 2026-12-14/15, Atlas eb4c0563).
// Default is strong security: sensitive paths blocked/gated with
// a plain fallback message. Full is full access: Orion is the
// laptop's main user, sensitive paths enter, critical actions
// still ask at the permission gate. The toggle edits the config
// file only; a running daemon keeps its loaded mode until
// restarted, and the output says so (sandbox-toggle precedent).
// Telegram/UI toggles are later adapters over the same setting.
func cmdAccessMode(args []string) error {
	if len(args) > 0 && isHelpArg(args[0]) {
		fmt.Print(`Usage: orion access-mode default|full|status

Show or set the shared access mode. default: strong security,
sensitive paths blocked/gated. full: full access — Orion is the
laptop's main user, sensitive paths enter, critical actions
still ask. Saves access_mode to ~/.orion/config.json; restart
oriond to apply.
`)
		return nil
	}
	if len(args) > 1 {
		return fmt.Errorf("access-mode: takes at most one argument (default|full|status), got %q", strings.Join(args, " "))
	}
	action := "status"
	if len(args) == 1 {
		action = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch action {
	case "default", "full", "status":
	default:
		return fmt.Errorf("access-mode: unknown subcommand %q (try: orion access-mode default|full|status)", action)
	}
	path, err := config.DefaultPath()
	if err != nil {
		return err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if action == "status" {
		fmt.Printf("access_mode: %s\n", cfg.AccessMode.Normalize())
		return nil
	}
	mode, err := accessmode.Parse(action)
	if err != nil {
		return err
	}
	cfg.AccessMode = mode
	if err := cfg.Save(path); err != nil {
		return fmt.Errorf("access-mode %s: %w", action, err)
	}
	fmt.Printf("access-mode: %s (access_mode=%s saved to %s; restart oriond to apply)\n", action, mode, path)
	if mode.Full() {
		fmt.Fprintln(os.Stderr, "orion: WARNING: full access — sensitive paths enter without the default block; critical actions still ask for approval")
	}
	return nil
}
