# CLI Downloads verify loop — root cause (2026-12-16, round 174)

Trigger: session-env fix promoted to main 6295dab and deployed;
CLI Downloads turn still FAIL, 79,063 tokens, outcome error.
No live CLI transcript is in muse-notes (only the 10:15 verdict
line) — the live step sequence, the laptop's exact env, whether
wmctrl was present, and whether Files was already running are
UNVERIFIED. Everything below is traced in code at 6295dab.

## Why the session-env fix did not close the loop

1. Recovery is launch-local. `launchEnv()`/`fillSessionEnv`
   (launch.go:234/251) repair the env of launch children and the
   wmctrl query (launch.go:2478, 2525, 2581) only. The tools the
   unverified claim limit sends the model to — screenshot
   (screenshot.go:551), ground (ground.go:1213), input
   (input.go:801) — read Orion's own `os.Getenv` and still
   hard-fail "no graphical session" in a CLI run outside the
   desktop session. The fail-fast gate (launch.go:424) fires only
   when NO display can be recovered; when one is recovered, the
   report still orders "check once with screenshot or ground
   first" (launch.go:2112) — directions to tools that provably
   cannot work in that same run. Shell probes likewise get the
   unrecovered scrubEnv (shell.go:103).

2. A folder window can never bind by title. For ~/Downloads,
   fileCandidates sets bind=["Downloads"] (launch.go:1394);
   "downloads" is a generic token (launch.go:1797), so bindAlso
   requires a handler token (nautilus/Files) in the same title
   (launch.go:1420-1430). GNOME Files titles the window exactly
   "Downloads" — no handler word — so a genuinely new Downloads
   window is reported "seen but not bound" forever.

3. Already-running handler = unverified by design. If Files is
   already running, the new nautilus pid hands off and exits,
   baseMatch suppresses "died", and no new process evidence
   exists (launch.go:1600-1705): state unverified, claim limit
   orders the screenshot/ground check from (1). If the folder
   was already open, no new title appears either.

So every CLI Downloads path that is not "Files was not running
at all" ends unverified + an instruction to verify with tools
that fail (recovered-env case) or with repeated screenshots
(display-present case). The model improvises shell/wmctrl/input
probes and relaunches with varied target/kind.

## Why the guards did not stop it sooner

- Same-error stop (toolbudget.go:472-510, threshold 3 identical
  normalised errors): an unverified launch is a SUCCESS result
  (nil error), so relaunches never count; screenshot/ground
  failures share one text but interleaved successful shell
  probes and varied tools keep the turn alive, and when a
  display IS present screenshots succeed (image tokens each
  step) so no error repeats at all.
- Per-turn ceiling 65,536 (turnceiling.go:80-98, agent.go:1097):
  checked AFTER a provider response, only when tool calls are
  pending, so the final total overshoots by that step's spend.
  79,063 - 65,536 = 13,527 is one screenshot/history step —
  consistent with the ceiling being the stop that produced
  "outcome error", not with it being unenforced. The ceiling
  bounded the burn; it cannot make the turn succeed.

## Fix (this slice, launch.go only)

- Directory targets: a NEW window whose title is exactly the
  folder basename binds (baseline-diffed, launch-serialised;
  substring/segment titles still do not bind). Exact-title is
  the real Files/Dolphin/Thunar folder title shape; the generic
  bindAlso rule stays for every non-exact title.
- Recovered-display reports: when DISPLAY/WAYLAND_DISPLAY had
  to be recovered (Orion's own env lacks them), the claim limit
  is terminal — do not relaunch, do not check with
  screenshot/ground/shell probes (they read the unrecovered
  env), tell the user plainly what is/isn't confirmed. Claim
  limits themselves are unchanged; only the impossible
  verification direction is removed. When the display is in
  Orion's own env, the check-once direction stays.

Unverified: live transcript/env/wmctrl presence/already-running
state on the laptop; whether the 79,063 stop was the ceiling
error specifically. Live CLI Downloads proof still owed after
deploy.
