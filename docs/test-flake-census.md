# Test / CI failure census

Created 2026-12-16 (test/CI honesty slice S1, base main `cc795b6f`).
Owner rule: the author of a slice that observes or closes an entry
updates this file in that slice; the independent reviewer verifies
the update. A flake is a defect until root-caused: an entry leaves
only via a root-cause record plus isolation proof. Re-running until
green is not evidence. Harness-capacity failures (`/tmp` ENOSPC) are
excluded from the flake count only when the log shows the capacity
error verbatim, and the exclusion is stated here, not silent.

## Enforcement decision (D4a) — OWED, not yet decided

As of 2026-12-16 no Atlas decision on D4a (promote staging to main
only on green CI, run id + commit cited) is recorded. The de-facto
state is non-enforcement: runs 38–54 below were red at the gofmt
step while 17 further promotions landed on main. Until Atlas
records D4a here (date + deciding party), red CI forces nobody to
look and this census is the only backstop. Branch protection (D4b)
is a separate, later, owner-level decision and is not recorded here.

## Reference environment (D3, as measured in S1)

CI: `ubuntu-latest`, Go from `go.mod`, `TMPDIR` unset (runner
default `/tmp`), no `DISPLAY`/`WAYLAND_DISPLAY`, steps in order:
gofmt check, `go vet ./...`, `go build ./...`,
`go test -timeout 20m ./...` (`.github/workflows/ci.yml`, the only
workflow; no `-race`, `-shuffle`, `-count=1`, lint, govulncheck or
coverage yet). S4 (2026-12-17, base `1117a2a`) changes the test
step to `go test -timeout 20m -shuffle=on -count=1 -v ./...` with
the named skip census + shuffle seeds published to the job
summary, mirrored in `make test`/`make ci` (gate flags identical;
`-v`/summary is CI publishing instrumentation); no `-race`, lint,
govulncheck or coverage yet (S5). Local S1 run: `TMPDIR=/tmp`,
`GOTMPDIR=/tmp/gotmp-ci-199`, display variables unset. Any
pass/fail/skip count quoted from this file names its environment
or is UNVERIFIED. bwrap presence on the CI runner is UNVERIFIED.

## CI run census (main, runs 24–54, 2026-12-16)

Source: authenticated GitHub Actions API (runs, jobs, job logs),
fetched 2026-12-16. 30 runs on `main` in the window (run 34 is not
a `main` push run): 5 success, 25 failure — 17 at the gofmt step,
8 at the go test step. No vet or build step failure in the window.

| Runs | Head | Failing step | Cause (log-verified) |
|---|---|---|---|
| 38–54 | `91785c19`…`cc795b6f` | gofmt | `cmd/oriond/main.go`, `internal/messaging/access_card_test.go` unformatted (introduced by `91785c1`); vet/build/test skipped, so the test step has had no CI evidence since run 37 |
| 37, 35, 33, 29, 27 | `6ae8461b`, `1e11a1b8`, `a6953b1d`, `0fa12933`, `5968949e` | go test | `TestW3DaemonAndTelegramPollGatePrompts` TempDir cleanup race (entry 1) |
| 28 | `7156e909` | go test | `TestSteerCommandSteersRunningTurn` duplicate steer (entry 5) |
| 26 | `0c9155cb` | go test | three timing/load failures (entries 3–4) |
| 25 | `6295dabf` | go test | `TestRecordMistakeDoesNotBlockOnDelivery` TempDir cleanup race (entry 2) |
| 36, 32, 31, 30, 24 | `c161cbce`, `9343bfd9`, `c5594a2a`, `9cd67524`, `31eb5bce` | — | success (all steps) |

The gofmt defect is fixed in the S1 slice itself (mechanical
`gofmt -w` on the two named files, no behaviour change) so the
test step is no longer masked; entries below marked
closed-pending-CI-proof still need a green CI test step at a head
containing their fix before they can close.

## Open entries

### 1. `TestW3DaemonAndTelegramPollGatePrompts` — TempDir cleanup race
Class: goroutine lifetime / teardown. Evidence: CI runs 27, 29,
33, 35, 37 (subtests `daemon` and `telegram_poll`):
`testing.go:1619: TempDir RemoveAll cleanup: unlinkat
/tmp/TestW3DaemonAndTelegramPollGatePrompts…/001/.orion: directory
not empty` — background work writes under `.orion` during test
teardown (`cmd/orion/rc11_w3_test.go:513`). Most frequent CI test
failure in the window. Status: OPEN, root cause class known
(async writer outlives teardown, same class as entry 2), exact
writer not yet pinned. Revisit: drain/stop the writer before
cleanup, proven by repeated CI runs, not one green run. Local
occurrence 2026-12-17: S2 full suite (base `f59e8156`, subtest
`telegram_poll`, same signature) — sole failure in
3,834 pass / 1 fail / 9 skip; recorded, not rerun to green.

### 2. `TestRecordMistakeDoesNotBlockOnDelivery` — TempDir cleanup race
Class: goroutine lifetime / teardown (P2-12). Evidence: CI run 25,
same `directory not empty` cleanup signature under `…/001/review`.
Drain fix landed in main `7156e90` (run 28); the test did not fail
in runs 29–37. Status: CLOSED-PENDING-CI-PROOF — the gofmt mask
(runs 38–54) removed CI test evidence before a streak could form.

### 3. Inbox lock / queue timing (run 26)
`TestConcurrentAppendsAreSerialised` (`inbox_test.go:157: Append
error: inbox: lock busy or held by a wedged process`) and
`TestBusyQueuePersistsInboxRowAndDrains` (`inbox_queue_test.go:51:
timed out waiting for sent text containing Queued #1 …`), both at
`0c9155cb`, single occurrence each in the window. Class:
timing/load or lock-lifetime. Status: OPEN, not root-caused;
single occurrence is recorded, not dismissed as flake.

### 4. `TestRestartUpdateNotReplayedAfterRestart` (run 26)
`offset_persistence_test.go:115: handler never confirmed the
/restart update` at `0c9155cb`, single occurrence. Class:
timing/load. Status: OPEN, not root-caused.

### 5. `TestSteerCommandSteersRunningTurn` (run 28)
`busy_test.go:1066: steer calls = [{77 focus on the tests 2}
{77 focus on the tests 2}], want one …` at `7156e909` — duplicate
steer delivery, single occurrence. Class: duplicate-delivery /
timing. Status: OPEN, not root-caused.

### 6. Freepool registry order-dependence (P1-10)
Package-global registry keyed by baseURL+key-hash;
`ClearFreePoolRegistry` is called by exactly one test
(`internal/model/freepool_fix_test.go:295` at `cc795b6f`), so
ephemeral-port reuse can collide with stale cooldown state.
Seen historically as `TestFreePoolVisionFilter` and
`TestFreePoolBoundedAttemptsAndCooldown` failing in-suite and
passing isolated. Not observed in runs 24–54. Status:
CLOSED-PENDING-CI-PROOF by S2 (2026-12-17, base `f59e8156`):
test-only isolation — `newPoolProvider` keys each test with a
per-test nonce (`test-fake-key-<t.Name()>`, so same-test sharing
is preserved but cross-test port/URL reuse cannot collide) and
registers `t.Cleanup(ClearFreePoolRegistry)`; direct
constructions got the same cleanup. Seeded-collision pin
`TestFreePoolTestIsolationSeededCollision` (proof P-a) failed
before the fix (second subtest inherited cooldown, zero new
attempts) and passes after; shuffle-seed leg is slice S4. S4
(2026-12-17) puts `-shuffle=on` in CI and the local mirror; the
>=3-seed full-suite leg is owed by the S4 audit (Muse 3) before
promotion, and any seed failure enters this census as an
order-dependence defect — the seed is recorded in the job
summary, never pinned. A green CI test step at a head containing
S2 is still owed before this entry closes.

### 7. SSRF corpus teardown race
`TestBrowserCorpusAttackSSRFIntercept` historically refused
22/22 public hosts under load (handlers fail-closed before
classification when teardown raced event delivery). Test fix
landed in main `42fd17c` (run 44), but runs 38–54 never reached
the test step. Status: CLOSED-PENDING-CI-PROOF. S6 P-f
innocent leg (2026-12-17, base `5694ac01`): targeted
`TestBrowserCorpusAttackSSRFIntercept -count=3` PASS 3/3 —
non-reproduction of the refused-22 signature under no
constructed load, recorded as such; the entry still closes
only on a green CI test step, not on this leg.

### 8. Environment-brittle tests (P1-11)
Screenshot tests set `DISPLAY` without clearing
`WAYLAND_DISPLAY`; `make test` has no `TMPDIR` pin and there is
no `make ci` local mirror of `ci.yml`. `TMPDIR` under `$HOME`
breaks sandbox tests by design and must stay an attributable,
documented failure — never fixed by weakening the sandbox.
Status: CLOSED-PENDING-CI-PROOF by S3 (2026-12-17, base
`97c05a1d`): screenshot/input fake-env helpers now clear
`WAYLAND_DISPLAY`/`XDG_SESSION_TYPE`/`XDG_CURRENT_DESKTOP`
(matching ground's hermetic helper; pin
`TestScreenshotEnvNeutralisesHostileSession`, red leg:
`TestScreenshotHappyPath` failed closed on KWin under
`WAYLAND_DISPLAY=wayland-bogus XDG_CURRENT_DESKTOP=KDE` pre-fix,
PASS post-fix); `make test` pins the reference env
(`TMPDIR=/tmp`, display unset, `-timeout 20m`) and `make ci`
mirrors ci.yml gate-for-gate (pin `TestMakefileCIParity`);
`make fmt` aligned to `gofmt -l .`. `TMPDIR` under `$HOME` for
direct `go test` stays FAIL BY DESIGN (I5). A green CI test
step at a head containing S3 is still owed before this entry
closes.

### 9. Systemd harness / environment
`TestInstallSystemdFailsWhenSystemctlFails` has failed in-suite
on harness capacity and passed isolated; a GOTMPDIR comment in
the systemd install path is suspected false under a hostile
`TMPDIR` (UNVERIFIED at `cc795b6f`). Status: OPEN, censused;
comment truth is slice S3 scope. Verified FALSE by reading at
`97c05a1d`: `gotmp` derived from `t.TempDir()`, which follows
`$TMPDIR`, so a hostile `TMPDIR` under `$HOME` put the child's
GOTMPDIR under `$HOME`. Status: CLOSED-PENDING-CI-PROOF by S3
(2026-12-17): `installTestGoTmpDir` pins the child GOTMPDIR
explicitly under `/tmp` for both systemd tests and the sibling
sandbox-default test, making the comment true; a green CI test
step at a head containing S3 is still owed.

### 10. `/tmp` ENOSPC harness capacity
A 512M tmpfs `/tmp` can fill mid-suite (984 `TempDir()` sites in
`*_test.go` at `cc795b6f`); a package can print PASS and then
fail writing its test log. Status: CLOSED-PENDING-CI-PROOF by
S6 (2026-12-17, base `5694ac01`, D8 preflight pick): `make ci`
runs `tmp-preflight` first — free KiB from `df -Pk /tmp`
against floor `ORION_TMP_MIN_FREE_KB` (default 262144 =
256MiB, half the censused tmpfs; a floor, not a measured
suite footprint) — and fails before any gate with the named
harness error `harness: /tmp ENOSPC preflight FAIL`, pinned
exact in `TestMakefileCIParity`. It is a local harness gate,
not a ci.yml gate; in CI an ENOSPC failure is excluded from
the flake count only when the log shows the capacity error
verbatim (contract I3), and the exclusion is stated here, not
silent. Negative leg proven targeted: floor override above
real free space fails named, exit non-zero; real /tmp passes.

### 11. Race-run sizing (P2-13)
A full `-race ./...` run exceeds the 10m default test timeout.
Status: OPEN, sizing only; scheduled race with an explicit
timeout is slice S5. Entry 1 must be fixed or censused with
root cause before race results are claimed clean.

### 12. Counts drift at `cc795b6f` — deterministic, masked by gofmt
`TestReadmeCounts` fails deterministically at the S1 base: docs
say 3,834 total / 3,830 passing, `go test -list` counts 3,840,
want 3,836 passing (3,840 − 0 fail − 4 known skip)
(`readme_counts_test.go:452,461`, S1 local full-suite log).
Six tests were added without the counts bump; CI could not show
it because runs 38–54 stopped at gofmt. This is not a flake.
Status: CLOSED-PENDING-CI-PROOF by S0 (2026-12-16, base
`710521cb`): promotions after the S1 base partially bumped the
counts, leaving docs at 3,842 total / 3,838 passing against a
`go test -list` count of 3,843; S0 bumped every pinned statement
to 3,843 / 3,839 passing / 0 failing / 4 skipped in the
reference environment, added the live CI badge and the
environment qualifier to the claim shape (D1/D2), and made the
counts pin fail instead of skip when `go` is absent (I6).
Local targeted `TestReadmeCounts` PASS; a green CI test step at
a head containing S0 is still owed before this entry closes.

### 13. prlimit cache poisoning — order dependence (Vega S4 seed 424242)
Found by the S4 shuffle audit (seed 424242, recorded never
pinned): `TestShellExecOutputCap`, `TestShellExecSandboxed`,
`TestShellFloodingCommandBounded` failed and the two
spawn-limit tests skipped with "prlimit not found in daemon
PATH" although `/usr/bin/prlimit` exists. Root cause:
prlimit resolution was cached once per process
(`sync.Once` + `exec.LookPath`), failure included; if the
first shell_exec ran under `hermeticLauncherEnv`'s empty
PATH (shuffle order), "unavailable" froze for the process —
every later shell_exec appended the spawn-limit warning and
spawn-limit tests skipped. Production twin: the daemon's
PATH at first shell_exec decided spawn-limit availability
for its lifetime. Status: CLOSED-PENDING-CI-PROOF by S6
(2026-12-17, base `5694ac01`): only success is cached
(mutex-guarded), a failed lookup retries on next use and is
logged once; absolute-path and daemon-PATH semantics
unchanged. Pin: subtest "failed lookup is not cached" in
`TestSpawnLimitPrlimitPidPgidExitPassthrough` — red before
the fix (cached failure after PATH restored), green after.
A green shuffled CI test step at a head containing S6 is
still owed before this entry closes.

## Local S1 full-suite run (2026-12-16, VM reference env)

`TMPDIR=/tmp GOTMPDIR=/tmp/gotmp-ci-199`, display variables
unset, `go test -count=1 -timeout 20m -v ./...` at `cc795b6f`
plus the S1 gofmt/census change (no tests added or removed):
3,830 pass / 1 fail / 9 skip, 39/40 packages ok. The single
failure is entry 12. None of entries 1–5 reproduced in this run;
non-reproduction is recorded, not claimed as fixed. Note: a
concurrent targeted test run from another worker overlapped
part of this run, so load-sensitive entries were not isolated.

## Skip census

115 `t.Skip` sites in `*_test.go` at `cc795b6f` (grep count,
sites, not executions; corrected from 117 per the S1 review P3 —
114 at `f59e8156` after S0 removed one skip site). Local S1 run measured 9 skips: the 4
known-skip tests (`TestOllamaSmokeIfAvailable`,
`TestLiveOllamaAgentE2E`, `TestLiveOllamaMultiTurnE2E`,
`TestFakeMCPServerProcess`) plus 5 bwrap sandbox tests skipping
on this VM. The published skip split in the README is the
reference-environment split pinned by `readme_counts_test.go`;
the CI skip census is not yet published per run. Publishing it
(job summary + this file) is slice S4; until then CI skip
counts are UNVERIFIED and silent skip growth would not be
visible. S4 (2026-12-17, base `1117a2a`) publishes it: every CI
run's job summary carries pass/fail/skip counts, every skipped
test named, and the shuffle seeds, on red runs too (the census
lives inside the test step and the step exits with the test
status). D6 ceiling binds to the first measured CI census at a
head containing S4; that measurement is UNVERIFIED until such a
run exists, and any skip growth past it blocks review. Update
this section with the measured CI count + run id when it lands.

## Update triggers

Update this file in the same slice when any of these happen: an
in-suite FAIL with isolated PASS, a shuffle or race failure, a
red CI run, a skip-count change, or an entry closure. Each
update cites the run id / commit / log line it rests on.
