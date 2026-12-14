# Screenshot on Wayland (and X11) — backends and the PipeWire limitation

M-F6 (P3-7). The `screenshot` tool captures through the desktop's own
non-interactive capture tool, detected per call. This page records what
works where, what does not, and why the portal ScreenCast/PipeWire path
is documented rather than vendored.

## Backend chain

Tried in desktop-preferred order (`XDG_CURRENT_DESKTOP` promotes its own
tool), filtered by session kind, with fall-through on probe failure
(not installed / does not run), capture failure (installed but cannot
capture on this compositor — e.g. `grim` needs wlr-screencopy, which KDE
and GNOME do not provide; `spectacle` is KDE's tool) and garbage output
(exits 0 with a non-image file). Probing is lazy, in chain order, after
the approval/budget/sensitive gates: a later backend is never probed
when an earlier one captures, and every probe (5 s) and capture (15 s)
exec runs under its own timeout with output capped at 1 MiB per stream,
so a hanging or spewing binary times out / is truncated and falls
through instead of blocking the tool:

| Backend | Desktop | Session | Command |
|---|---|---|---|
| `spectacle` | KDE Plasma | Wayland, X11 | `spectacle -b -n -o <file>` |
| `grim` | wlroots (sway, Hyprland, …) | Wayland only | `grim -t png <file>` |
| `portal` | any with xdg-desktop-portal (preferred on GNOME) | Wayland, X11 | `org.freedesktop.portal.Screenshot` via the Python `gi` helper |
| `gnome-screenshot` | GNOME | Wayland, X11 | `gnome-screenshot -f <file>` |
| `scrot` | any | X11 only | `scrot <file>` |

The portal backend is the one-shot `org.freedesktop.portal.Screenshot`
interface (version 2). Probe by introspecting the portal object with
`gdbus` for the Screenshot interface; the call + wait runs in the
embedded Python `gi` helper `portal_screenshot.py` on one Gio bus
connection, because the portal sends the `Request.Response` signal
**unicast to the caller's unique bus name** — a separate `gdbus monitor`
process can never receive it (the first implementation did exactly that
and timed out live). The helper prints one JSON line `{code, uri}`; the
returned `file://` URI is copied into the raw capture path under the same
size bound and the portal's own copy is removed when it lives under the
home dir. It exists because GNOME Shell denies the
`org.gnome.Shell.Screenshot` D-Bus API that `gnome-screenshot` uses, so
on GNOME the portal is the sanctioned route and is tried first;
`gnome-screenshot` remains the fall-through when the portal is absent or
its consent dialog is declined (response 1). The desktop may show its
own consent dialog for a portal capture — that gate is the desktop's,
on top of Orion's approval and sensitive-window gates. The portal
capture bound is 60 s (a dialog waits for a human); `ground`'s whole-
grounding budget is 30 s, so a ground-embedded portal capture is cut by
that tighter deadline. This is not portal ScreenCast/PipeWire streaming
(below), which remains unvendored.

Session kind: `wayland` when `WAYLAND_DISPLAY` is set — even if
`DISPLAY` is also set, because that `DISPLAY` is XWayland and an X11-only
tool would capture the XWayland root window, not the desktop — else
`x11` when `DISPLAY` is set, else no graphical session (clean error).

Every backend feeds the same pipeline behind the same gates; the chain
changes how pixels are obtained, never what is allowed:

- approval class Network (the image is sent to the model provider),
  refused outright in unattended/cron turns;
- sensitive-window check before any capture (password manager / bank /
  payment / OTP window focused or visible ⇒ refusal naming only the
  category), fail-closed when no window list can be read where a
  source is expected to answer (X11, Plasma/unknown Wayland via KWin);
  on a known non-Plasma Wayland desktop the `xdotool` list is advisory
  — with only native Wayland windows open it errors, which is the
  normal desktop shape, so the capture proceeds labelled
  `sensitive_check: "partial"` instead of refusing blind (a sensitive
  title it can see still refuses). A fail-closed denial names the
  source that failed and why;
- shared capture budget (min 1 s between captures, per-turn and
  per-hour caps) — one charge covers the whole fall-through chain.
  The charge happens at the budget gate, before probing: a call
  where every installed backend then fails its probe still counts
  against the budget/min-interval (it is not refunded). Only the
  nothing-installed case errors before the gate and is uncharged;
- raw PNG bounded before decode twice over: 64 MiB compressed size
  (bounded read, so a file growing after the size check is still
  refused) and a 64-megapixel cap checked at `DecodeConfig`, so a
  small-compressed huge-dimension PNG cannot force a multi-GB decode
  allocation; then crop/scale/format with the finished image capped
  per image. The finished screenshot is written 0600 under the 0700
  `~/.orion/screenshots/` dir; the raw file is backend-created, so its
  mode is the process umask inside that 0700 dir (the dir is what
  protects it), and it is removed after the call. Finished screenshots
  auto-delete after 24 h;
- the summary JSON names the backend that actually captured and the
  session kind (`backend`, `session`).

When no backend is usable the error is `invalid_args` naming the
session, the desktop (truncated/sanitised), what was tried and why,
and the capture packages installable for that session. Nothing is
faked: no backend, no image.

## The PipeWire / portal ScreenCast limitation (precise)

Portal ScreenCast (`org.freedesktop.portal.ScreenCast` + a PipeWire
stream) is the compositor-agnostic Wayland capture route, and it was
proven end-to-end on the owner's laptop by the M1 probe (granted node
92, BGRA 1920×1080 frames via a small C consumer,
`~/orion-computer-use/m1/m1-pw-capture.c`). It is **not** vendored into
Orion, for two concrete reasons:

1. **No stock consumer.** There is no usable CLI/GStreamer/ffmpeg
   shortcut on a stock install that turns a portal-granted PipeWire
   node into a PNG. A ScreenCast backend therefore needs a native
   PipeWire consumer — Go cgo against `libpipewire`, or a vendored C
   helper with its own build/distribution story — in a repo that is
   otherwise pure Go stdlib with zero external dependencies. That
   build decision is still open; shipping an unproven consumer that
   cannot be exercised headless would be worse than the documented
   limitation.
2. **A portal dialog click per session.** ScreenCast grants do not
   persist (M1 W1 probe): every new session costs the user a portal
   dialog approval. That makes ScreenCast the wrong routine path for
   single screenshots even where it works — it belongs to
   live-stream/continuous capture, where one dialog buys a stream.

Fallback guidance: install your desktop's capture tool from the table
above (`spectacle` on KDE, `grim` on sway/Hyprland,
`xdg-desktop-portal` + `gdbus` or `gnome-screenshot` on GNOME, `scrot`
on X11); the desktop tools work with no dialog, the portal may show
the desktop's consent dialog. If a future milestone needs continuous capture, that is when
the PipeWire consumer earns its build cost — behind these same
sensitive-window and approval gates, with bounded frame size/format.

## Known limits that remain

- **Sensitive-window check on Wayland (M-J1).** The standalone check
  unions `xdotool` titles (XWayland windows only) with the KWin
  window list on Plasma — captions are matched inside KWin and only
  the matched pattern leaves it, so native Wayland password-manager /
  bank / OTP windows refuse the capture. Plasma fails closed when
  KWin enumeration fails, and so does an unclassifiable desktop
  (empty/unrecognised `XDG_CURRENT_DESKTOP` — possibly Plasma with a
  stripped environment): KWin must verify, or the capture refuses.
  Malformed KWin output (no `kwin_windows` array) counts as an
  enumeration failure, never as an empty window list. Only a known
  non-Plasma Wayland desktop (GNOME, wlroots, …), which has no
  window-enumeration source, proceeds with
  `sensitive_check: "partial"` — honestly labelled, never a false
  `"ok"`. `ground` enforces the same matrix (fix rounds 2–4): on
  Plasma/unknown Wayland a KWin failure refuses the grounding even
  with a clean AT-SPI tree (native Qt windows are invisible to the
  tree), known non-Plasma proceeds partial, and whenever `DISPLAY`
  is set and KWin has not verified, ground unions the `xdotool`
  titles (every window on X11, XWayland windows on Wayland) into
  its check before capture — a sensitive window the tree cannot
  see refuses the grounding, an `xdotool` failure falls back to
  the active window like the standalone check, and on Wayland the
  union is refusal-only: a clean `xdotool` list never upgrades
  partial to `"ok"` and never rescues a tree-less grounding. The
  `input` guard unions the same sources (fix round 4): every KWin
  sens flag and the `xdotool` titles, with a sensitive window seen
  only through those sources refusing click/scroll/drag outright
  (no precise box — that exception is only for tree windows).
  `input` also enforces the same fail-closed matrix (fix round 5):
  on Plasma/unknown Wayland a KWin helper failure, malformed
  output, or missing window list refuses type/key/click/scroll/
  drag/move even with a clean AT-SPI tree and clean XWayland
  titles — neither sees a native Qt sensitive window — and losing
  KWin verification between the check and the keystrokes/press
  refuses too. Known non-Plasma Wayland keeps the partial/tree
  policy and X11 is unaffected.
  Both the ground summary and its embedded capture carry the
  honest label — `"ok"` only when an every-window source (KWin
  on Wayland, `xdotool` on X11) and the tree both verified. Live
  native-Wayland refusal proof is parked until the owner +
  laptop are available.
- **Sending a screenshot to the user (F-A24-4, M-J1).** Finished
  screenshots live in `~/.orion/screenshots`, which the MEDIA
  denylist refuses absolutely — by design, no exception. With
  `send_to_user: true` the already-checked capture is staged to
  `~/Pictures/orion-screenshots` (0700/0600, size-capped, 24 h TTL)
  and the summary returns `media_tag` (`MEDIA:<path>`) to relay.
  Sendability is validated first (MEDIA enabled, explicit
  `media_allow_dirs`, size cap): if staging or sendability fails,
  the capture still returns with `media_error` noted and no tag
  promised. A symlinked staging dir is refused outright, so the
  TTL prune can never delete files outside it.
- **Cursor not rendered.** Screenshots on the probed laptop do not
  render the pointer (spectacle and PipeWire frames alike, M1 W3), so
  the summary reports the cursor position numerically and marks
  `cursor_visible_in_image: false`.
- **Primary display only.** `display: "all"` and named displays are
  still `invalid_args`; multi-monitor mapping is open.
- **KWin ScreenShot2 D-Bus** was dead on the probed session
  (`UnknownObject`) and is not attempted.
