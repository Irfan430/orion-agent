# Staged-update runbook — Orion daemon on irfan-x

**Status:** written 2026-12-11 from the procedure as proven live that day
(systemd cutover, unit re-installs, a binary swap with fallbacks kept, and
three config-only restarts). Follow it top to bottom; do not improvise a
shorter path. Where a fact was not proven, this runbook says so explicitly
(UNVERIFIED / pending) instead of asserting it.

## Purpose and scope

Update the live Orion daemon — new binary, config-only change, or unit-file
change — and prove afterwards that Telegram polling is healthy. The shape is
always the same:

```
build → verify (suites) → stage (fallbacks kept first) → restart → polling check
```

A deploy is **not** proven by a banner alone. It is proven by the
post-restart verification in §6, including the full 2-minute polling check.

Variants: binary update (§3–§6), config-only change (§7), unit-file change
(§8). All three end with the same restart + verification.

## Live layout (as proven 2026-12-11)

| Thing | Value |
|---|---|
| Host | laptop `irfan-x`, reached with `ssh -F /home/hatch/.ssh/config irfan-x` (always the `-F` form; plain `ssh irfan-x` can silently miss the proxy config) |
| Unit | systemd **user** unit `orion`, installed at `~/.config/systemd/user/orion.service`, repo copy `deploy/systemd/orion.service` (the single shipped unit) |
| Binaries | `/home/irfan/.orion/bin/oriond` (daemon) and `/home/irfan/.orion/bin/orion` (CLI) |
| Fallbacks | previous binaries kept beside them as `oriond.prev-<prev-sha>` / `orion.prev-<prev-sha>` |
| Config | `/home/irfan/.orion/config.json`, mode `0600`; backups `config.json.bak-<milestone>-<yyyymmdd>` beside it |
| Logs | journal only: `journalctl --user -u orion`. oriond writes all log lines to stderr; under systemd there is **no log file** |
| Linger | enabled (`loginctl show-user irfan -p Linger` → `Linger=yes`), so the unit starts at boot and survives logout |
| Source tree on laptop | `~/orion-fix-hermes-gaps` (plain rsynced tree, no `.git`) |
| Go toolchains | VM: `~/go1.27.4/bin/go`; laptop: `~/go-sdk/go/bin/go` (not on PATH) |
| Health endpoint | `http://127.0.0.1:6060/debug/poll-health` on the laptop (loopback only; §6.3) |

Placeholders below: `<prev-sha>` = commit the live binary was built from,
`<new-sha>` = commit being deployed, `<tag>` = a short unique label for temp
dirs, `<pid>` = the daemon pid you just read. Replace them before running.

## Hard rules (every variant, no exceptions)

1. **Instance counts.** Before any restart: VM `oriond` count **0**, laptop
   count exactly **1**. Two instances polling the same Telegram token cause
   409 conflicts and break the bot. The VM bot stays off.
2. **Secrets.** Never print, paste, or record secret values (tokens, API
   keys). Config diffs report changed key *paths* only. `orion config show`
   masks secrets; keep it that way in anything you save.
3. **Fallbacks before replacement.** Keep the previous binaries (or a config
   backup) *before* touching the live ones, so rollback (§9) is always a
   restore, never a rebuild.
4. **Budget.** Telegram verification turns spend the per-chat daily budget
   (100,000 tokens; owner alert at 80,000). Do not burn it on checks the
   journal/CLI can answer. For verification turns, use the CLI with a
   scratch `HOME` instead of Telegram.
5. **Sandbox hardening.** Do **not** add `ProtectSystem` or `PrivateTmp` to
   the user unit: both create a mount namespace in which the bwrap sandbox
   probe fails on this host (Ubuntu 26.04,
   `kernel.apparmor_restrict_unprivileged_userns=1`), leaving
   `sandbox unavailable` and `shell_exec` refusing every command. Only
   `NoNewPrivileges=true` is kept; it was verified harmless to the probe.
   (Full evidence: header of `deploy/systemd/orion.service`.)
6. **Config changes need a restart.** Editing `config.json` alone changes
   nothing in the running daemon; every config-only update ends with
   `systemctl --user restart orion` + §6 verification.

## 1. Preconditions

- The change is committed in the worktree (binary/unit variants) or is a
  single, named config field (config variant). Know `<prev-sha>` and
  `<new-sha>`.
- Record the current live state before touching anything (on the laptop
  unless noted):

```sh
pgrep -c oriond            # VM: must print 0
ssh -F /home/hatch/.ssh/config irfan-x 'pgrep -c oriond'   # laptop: must print 1
ssh -F /home/hatch/.ssh/config irfan-x \
  'systemctl --user is-enabled orion; systemctl --user is-active orion;
   systemctl --user show orion -p MainPID -p NRestarts -p ActiveState -p SubState;
   stat -c "%a %n" ~/.orion/config.json'
```

  (`pgrep -c` exits 1 when the count is 0; the printed number is what
  matters.) Expected: `enabled`, `active`, `ActiveState=active`, `SubState=running`,
  config mode `600`. Note the current `MainPID` as the old pid, and confirm
  its exe: `readlink /proc/<pid>/exe` → `/home/irfan/.orion/bin/oriond`.
  If any of this is off, stop and fix that first — do not deploy onto a
  broken baseline.

## 2. Build and verify (suites before staging)

`GOTMPDIR` must be under `/tmp` (never `/home`) and `TMPDIR` unset, on both
hosts; use a fresh `<tag>` per run so concurrent runs cannot clean each
other's temp dirs.

VM (in the worktree):

```sh
cd ~/workspace/orion-fix-hermes-gaps
mkdir -p /tmp/gotmp-<tag>
env -u TMPDIR GOTMPDIR=/tmp/gotmp-<tag> ~/go1.27.4/bin/go test ./... -count=1 -v
```

Sync the tree to the laptop and run the suite there too. The laptop tree is
a plain mirror (no `.git`); `--delete` means anything laptop-only inside
`~/orion-fix-hermes-gaps` is removed by the sync — keep nothing precious
there.

```sh
rsync -a --delete --exclude=.git -e 'ssh -F /home/hatch/.ssh/config' \
  ~/workspace/orion-fix-hermes-gaps/ irfan-x:orion-fix-hermes-gaps/
ssh -F /home/hatch/.ssh/config irfan-x \
  'cd ~/orion-fix-hermes-gaps && mkdir -p /tmp/gotmp-<tag>-laptop &&
   env -u TMPDIR GOTMPDIR=/tmp/gotmp-<tag>-laptop ~/go-sdk/go/bin/go test ./... -count=1 -v'
```

Pass bar on **both** hosts: exit 0, **24/24 packages ok, 0 FAIL**. Record the
exact PASS / FAIL / SKIP counts from the `-v` output; skip counts differ by
host environment, so record them rather than expecting a fixed number. Do
not stage anything on a red suite.

## 3. Stage the new binaries (laptop)

Build on the laptop from the synced tree. Build to staging names inside the
bin dir, then rename into place (the atomic temp+rename pattern `install.sh`
uses) — never write directly over the live binary path.

```sh
ssh -F /home/hatch/.ssh/config irfan-x
cd ~/orion-fix-hermes-gaps
mkdir -p /tmp/gotmp-<tag>-build
env -u TMPDIR GOTMPDIR=/tmp/gotmp-<tag>-build ~/go-sdk/go/bin/go build \
  -o ~/.orion/bin/.stage-oriond-<new-sha> ./cmd/oriond
env -u TMPDIR GOTMPDIR=/tmp/gotmp-<tag>-build ~/go-sdk/go/bin/go build \
  -o ~/.orion/bin/.stage-orion-<new-sha> ./cmd/orion
~/.orion/bin/.stage-oriond-<new-sha> --version
```

Keep the fallbacks **before** replacing anything, then swap:

```sh
cp -p ~/.orion/bin/oriond ~/.orion/bin/oriond.prev-<prev-sha>
cp -p ~/.orion/bin/orion  ~/.orion/bin/orion.prev-<prev-sha>
mv -f ~/.orion/bin/.stage-oriond-<new-sha> ~/.orion/bin/oriond
mv -f ~/.orion/bin/.stage-orion-<new-sha>  ~/.orion/bin/orion
ls -l ~/.orion/bin/oriond ~/.orion/bin/orion \
      ~/.orion/bin/oriond.prev-<prev-sha> ~/.orion/bin/orion.prev-<prev-sha>
```

Note: the proven staged updates replaced `oriond` + `orion` only.
`install.sh` also builds an `orion-seccomp` launcher that must sit beside
the `orion` binary; the 2026-12-11 updates did not record touching it. If a
change touches the sandbox launcher, treat its staging as **UNVERIFIED** by
this runbook and verify explicitly before deploying.

## 4. Pre-restart re-check

Immediately before restarting, re-confirm the hard-rule counts (state may
have changed during the build):

```sh
pgrep -c oriond            # VM: 0
ssh -F /home/hatch/.ssh/config irfan-x 'pgrep -c oriond'   # laptop: 1
```

## 5. Restart

```sh
ssh -F /home/hatch/.ssh/config irfan-x 'systemctl --user restart orion'
```

Note the restart time; §6 reads the journal from that moment.

## 6. Post-restart verification (the deploy rule)

All of §6.1–§6.3 must pass. If any fails, go to §9 (rollback) — do not
declare the deploy done and do not stack another change on top.

### 6.1 Process and unit

```sh
ssh -F /home/hatch/.ssh/config irfan-x \
  'pgrep -c oriond;
   systemctl --user is-enabled orion; systemctl --user is-active orion;
   systemctl --user show orion -p MainPID -p NRestarts -p ActiveState -p SubState'
ssh -F /home/hatch/.ssh/config irfan-x 'readlink /proc/<pid>/exe'
pgrep -c oriond            # VM: still 0
```

Expected: laptop count exactly **1**, VM **0**; unit `enabled` / `active` /
`running`; `MainPID` is a **new** pid (different from the old one recorded
in §1); exe is `/home/irfan/.orion/bin/oriond`; `NRestarts` as expected for
a manual restart (0 after a manual restart in the proven runs; it counts
supervisor-initiated restarts, e.g. the kill test showed `NRestarts=1`).

### 6.2 Journal lines and the 2-minute polling check

```sh
ssh -F /home/hatch/.ssh/config irfan-x \
  'journalctl --user -u orion --since "<restart time>" --no-pager'
```

The new pid's startup lines must include:

- Banner: `oriond running as @Fnff_bot (provider or-free, model or-free); version …; pid <pid>; data dir /home/irfan/.orion; config /home/irfan/.orion/config.json`
  (provider/model as configured; pid must match §6.1).
- `oriond: sandbox available (ordering bwrap)` — if this instead says
  `sandbox unavailable`, the deploy is not healthy even if polling works;
  see hard rule 5 before anything else.
- `budget: daily usage alert threshold 80000 tokens per chat (owner notified once per chat per day)`
  (when the threshold is configured, as it currently is).
- `oriond: debug pprof listening on 127.0.0.1:6060` (when
  `debug.pprof_enabled` is true, as it currently is; a bind failure logs a
  warning and the bot keeps running without the endpoint — treat a missing
  line as a failed check until explained).
- `oriond: telegram poll: allowed_updates filter set to [message callback_query]`
  (appears within roughly the first minute in the proven runs).

Then wait the **full 2 minutes** from the restart and re-read the journal
for the whole window. Pass bar: **0 malformed-response errors and 0
error/failed/panic lines**, pid unchanged, count still 1. Normal polling
does not log per-`getUpdates` lines, so polling health is evidenced by the
filter-set line + zero errors + process alive + §6.3 — absence of errors in
a window with no inbound updates is the proven standard, and it is also its
limit: it does not by itself prove a live turn works.

### 6.3 Health endpoint

Run on the laptop itself (loopback only by construction; unreachable via
LAN/Tailscale — a refused connection from another host is expected, not a
failure):

```sh
ssh -F /home/hatch/.ssh/config irfan-x \
  'curl -s -w "\nhttp_code=%{http_code}\n" http://127.0.0.1:6060/debug/poll-health;
   ss -tlnp | grep :6060'
```

Pass bar: HTTP 200 **and** a body with `healthy=true` **and** a *recent*
`last_completed` timestamp (seconds old, not the zero time
`0001-01-01T00:00:00Z`). The socket must be owned by `oriond` on
`127.0.0.1:6060` only.

Warnings, all proven or code-verified 2026-12-11:

- **HTTP 200 ≠ healthy.** The status is always 200 when the route exists;
  health is in the body (`healthy=` / `reason=`). Unhealthy reasons include
  `polling not started`, `rebuilding poll transport`,
  `backing off after transient poll error`,
  `<n> consecutive poll timeout(s)`, and
  `no completed poll for >= <interval>`. A refused/non-200 response means
  the endpoint is disabled or the daemon is down, not poll ill-health.
- **First-120s window.** For up to 120s after the poll loop starts,
  `healthy=true` can appear with `last_completed=0001-01-01T00:00:00Z`
  (watchdog baseline is loop start). Right after a restart, require a
  recent `last_completed`; if it is still zero, wait and re-check rather
  than passing the deploy.
- **CLI-owned port 404s.** CLI entrypoints (`orion daemon`,
  `orion telegram poll`) share port 6060 without the poll-health route: if a
  CLI instance owned the port, `/debug/poll-health` would 404 while pprof
  answered. Normally `oriond` owns it (check the `ss` owner). Do not
  misdiagnose that 404 as a daemon failure.
- Port is `debug.pprof_port` in config; `0` means the default 6060. The
  same loopback port also serves `/debug/pprof/` runtime profiles
  (`seconds` capped at 30).

### 6.4 Record

Write down: `<prev-sha>` → `<new-sha>`, old pid → new pid, suite counts
(VM + laptop), fallback filenames, restart time, polling-window result,
health-endpoint body. Never record secret values. Leave the fallback
binaries in place after a successful deploy.

## 7. Config-only variant

Proven pattern (fallback providers, budget alert threshold, health
endpoint — all 2026-12-11): one named field, backup first, programmatic
only-field-changed diff, restart, §6 verification. No suites, no binary
swap.

1. Pre-checks (§1), including config mode `600` and the field's current
   value read programmatically (non-secret fields only).
2. Backup, mode preserved:

   ```sh
   ssh -F /home/hatch/.ssh/config irfan-x \
     'cp -p ~/.orion/config.json ~/.orion/config.json.bak-<milestone>-<yyyymmdd> &&
      stat -c "%a %n" ~/.orion/config.json ~/.orion/config.json.bak-<milestone>-<yyyymmdd>'
   ```

3. Edit exactly the one field with a targeted in-place replacement; do not
   reformat the rest of the file, and never print secret values while
   doing it.
4. Verify programmatically against the backup: a recursive key/value diff
   must report **only** the intended key path as changed (report paths,
   not secret values), and untouched fields you care about (e.g.
   `default_provider`, `fallback_providers`, budget fields) still hold
   their previous values. Confirm mode is still `600` on both files.
5. Restart (§5) and verify (§6). Additionally confirm the change took
   effect from the strongest available evidence: a journal startup line if
   one exists (e.g. the budget-threshold and pprof lines in §6.2), and/or
   `~/.orion/bin/orion config show` for fields it prints
   (`fallback_providers`, `per_chat_daily_token_budget`,
   `daily_budget_alert_threshold_tokens`, `debug_pprof` — enabled with
   the effective port, or `(disabled)`). Note: `config show` does not
   print every field —
   absence from `config show` is not proof the field is unset; the config
   diff + journal are the ground truth.

Rollback for this variant: restore the backup over `config.json`
(preserving mode `0600`), restart, re-verify (§9).

## 8. Unit-file variant

Proven pattern (2026-12-11, twice): copy the repo unit over the installed
one, prove byte-identity, `daemon-reload`, restart, §6 verification.

```sh
scp -F /home/hatch/.ssh/config \
  ~/workspace/orion-fix-hermes-gaps/deploy/systemd/orion.service \
  irfan-x:.config/systemd/user/orion.service
ssh -F /home/hatch/.ssh/config irfan-x \
  'sha256sum ~/.config/systemd/user/orion.service \
             ~/orion-fix-hermes-gaps/deploy/systemd/orion.service;
   systemctl --user daemon-reload && systemctl --user restart orion'
```

The two sha256 values must match (sync the tree first per §2 if the laptop
copy may be stale; or fetch the installed copy back and `cmp` it against the
repo file). Then run §6 in full — in particular the
`sandbox available (ordering bwrap)` line, which is how a hardening
regression (hard rule 5) shows up.

`install.sh --systemd` also installs this same unit (rendering `ExecStart`
for the install prefix, enabling it, and enabling linger), but it was
**not** the path used for the proven laptop updates; the manual copy above
is. Do not substitute an unproven path mid-deploy.

Restart policy in the unit: `Restart=always` + `SuccessExitStatus=42` +
`RestartSec=5s`, `StartLimitBurst=12` in 60s. oriond exits 42 on `/restart`;
`always` restarts on any exit, covering both 42 and a clean-signal kill —
the SIGTERM kill test proved the supervisor brings the bot back
(`NRestarts=1` observed). Two honesty notes:

- Whether listing 42 in `SuccessExitStatus` keeps `/restart` cycles out of
  the failure rate-limit (burst) counting is **UNVERIFIED** and must not be
  stated as fact. The policy stands on the kill test and on restarting
  after a clean exit being the safer failure mode for an always-up daemon.
- A live Telegram `/restart` turn returning the bot live was still
  **pending verification** as of 2026-12-11 (owner-chat budget); the exit-42
  path is verified by configuration plus the kill test, not yet by a live
  `/restart`. Confirm it on the first opportunity the budget allows, and
  record the result.

## 9. Rollback

Trigger: any §6 failure — above all, polling errors (malformed-response or
otherwise) in the 2-minute window, a missing/wrong banner or sandbox line,
`healthy=false` or a stale `last_completed` beyond the first-120s window,
or a pid/count anomaly.

Diagnosis shortcut: if Telegram polling fails while the Telegram API itself
answers (a `getMe` control check returning ok, done without printing the
token), the binary is at fault — roll back, do not debug forward on the
live bot.

Binary rollback:

```sh
ssh -F /home/hatch/.ssh/config irfan-x \
  'cp -p ~/.orion/bin/oriond.prev-<prev-sha> ~/.orion/bin/.stage-oriond-rollback &&
   mv -f ~/.orion/bin/.stage-oriond-rollback ~/.orion/bin/oriond &&
   cp -p ~/.orion/bin/orion.prev-<prev-sha> ~/.orion/bin/.stage-orion-rollback &&
   mv -f ~/.orion/bin/.stage-orion-rollback ~/.orion/bin/orion &&
   systemctl --user restart orion'
```

Config rollback: restore `config.json.bak-<milestone>-<yyyymmdd>` over
`~/.orion/config.json` (mode `0600`), restart. Unit rollback: restore the
previous unit file the same way as §8 (copy, byte-identity check,
`daemon-reload`, restart).

After any rollback, run §6 in full on the restored state, and record what
failed, what was restored, and the verification result. Keep the failed
binary/config available for diagnosis; do not overwrite the fallback you
just restored from. (No rollback was needed in the 2026-12-11 updates; this
section is the standing procedure, exercised only if a check fails.)

## Checklist (tear-off)

- [ ] §1 baseline recorded; VM 0 / laptop 1; unit enabled/active/running; config `600`
- [ ] Suites green VM + laptop (24/24 pkgs, 0 FAIL); exact counts recorded
- [ ] Tree rsynced (`--exclude=.git`, `-F` ssh); binaries built on laptop to staging names
- [ ] Fallbacks `*.prev-<prev-sha>` kept **before** swap (or config backup `*.bak-…`)
- [ ] Counts re-checked immediately before restart
- [ ] `systemctl --user restart orion`; restart time noted
- [ ] New pid, exe `/home/irfan/.orion/bin/oriond`, unit enabled/active/running, `NRestarts` sane
- [ ] Journal: banner (@Fnff_bot, correct pid) + `sandbox available (ordering bwrap)` + budget-threshold line + `debug pprof listening on 127.0.0.1:6060` + poll filter-set line
- [ ] Full 2-minute polling window: 0 malformed, 0 error/failed/panic, pid stable
- [ ] Health endpoint: 200 **and** `healthy=true` **and** recent `last_completed`; `ss` shows oriond on `127.0.0.1:6060`
- [ ] Record written (shas, pids, counts, window, health body; no secrets); fallbacks left in place
