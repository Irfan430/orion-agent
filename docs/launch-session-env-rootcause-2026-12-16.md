# Launch session-env verify — root cause (2026-12-16, round 171 slice A)

Trigger: Muse #1 verdict 09:30 SGT — "Launch promoted 31eb5bc
deployed. CLI Downloads 66996 token verify FAIL. Fix session-env
verify." (Earlier same lane: 08:34, 37672 tokens, window verify
FAIL.) No live CLI transcript/log of the failing turn is in
muse-notes — only the verdict lines. What follows is verified
from code at 31eb5bc; the live-turn step sequence is NOT verified
and is not claimed.

## What "session-env" means in code

`internal/tools/launch.go` assumes Orion's own process
environment IS the desktop session environment (header comment,
launch.go:35-42): children and query helpers get `scrubEnv()`
(launch.go:2297 shell, :2344 detached start, :2399 query/window
scan), which only *preserves* DISPLAY / WAYLAND_DISPLAY /
DBUS_SESSION_BUS_ADDRESS / XAUTHORITY if already present
(shell.go:103 scrubEnv). Nothing anywhere discovers the session
environment when it is absent (grep: no /run/user, bus-socket, or
X-socket discovery in internal/ or cmd/).

## Failure chain when CLI runs outside the graphical session

A CLI proof run over SSH / systemd / nohup has none of
DISPLAY/WAYLAND_DISPLAY/DBUS_SESSION_BUS_ADDRESS/XDG_RUNTIME_DIR
(the VM shell reproducing this slice has all four unset), while
the owner may be logged into GNOME on the same machine. Then:

1. The handler child (nautilus/xdg-open/gio) inherits no display
   and no session bus: it cannot open a window or D-Bus-activate
   the already-running Files. Verify sees died/already-running,
   the chain walks fallbacks, each burning wait_ms.
2. The window verify (`wmctrl -l`, launch.go scanWindowTitles via
   launchRunQuery) inherits the same empty env and fails:
   "baseline window scan unavailable" — window verify can never
   pass, however the launch went.
3. The unverified claim limit (launchVerifyReport) orders the
   model to "check once with screenshot or ground first" — but
   screenshot/ground/input hard-fail on the identical missing
   env (screenshot.go:551, ground.go:1214, input.go:802). The
   model is sent to tools that cannot work, then improvises
   (shell ps/wmctrl/xdotool…) — that loop is the token burn
   (37k, then 67k), not the launch call itself.
4. No early, terminal diagnosis exists: launch never says "no
   graphical session environment" in one stop-and-report message.

## Fix (this slice)

- Recover missing session vars from the user's own runtime dir
  before launching/querying: XDG_RUNTIME_DIR=/run/user/<uid>,
  DBUS_SESSION_BUS_ADDRESS=unix:path=<runtime>/bus,
  WAYLAND_DISPLAY=wayland-<n> socket, DISPLAY=:<n> from
  /tmp/.X11-unix/X<n>, XAUTHORITY=<runtime>/xauth_* or
  ~/.Xauthority. Allowlist only, never overrides a present var,
  only when the socket/file actually exists, still through the
  scrubEnv base (no credentials added).
- If after recovery there is still no DISPLAY/WAYLAND_DISPLAY,
  GUI kinds (app/file/url) fail fast in ONE terminal message
  naming the missing session env and forbidding the
  screenshot/ground/shell verify loop; kind=binary (headless
  programs) is unaffected.
- Report names recovered vars so the model/owner can see the
  CLI env was repaired, not silently assumed.

Unverified: the exact live CLI env on the laptop during the
66996-token turn, and whether wmctrl on GNOME-Wayland sees the
Files window (XWayland-only listing). Process verify + recovered
DBUS activation do not depend on that; window bind for a bare
"Downloads" title remains deliberately weak (generic token) and
is not loosened here.
