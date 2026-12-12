# M-G4 live-proof log

Date: 2026-12-12. Branch `fix/m-g4` from `upgrade-code` @ `8dabdf1`.
Goal: retire unproven labels — failover drill matrix, restart-replay,
streaming observed, cron fire proof. Exit rule: each proof logged with
evidence, or explicitly re-parked with a reason.

All proofs run against fakes on loopback (fake Bot API, fake
OpenAI-compatible provider, scripted in-process providers). The real
bot, the real config, and paid providers were never contacted.

## 1. Failover drill matrix — PROVEN (tests)

Method: scripted fake providers through the real agent loop
(`internal/core/failover_drill_g4_test.go`), fake-clock cooldown
arithmetic (`internal/model/failover_drill_g4_test.go`). Each drill
asserts provider call sequence, final answer, hop class, bench
duration, and next-turn behaviour.

| Failure shape | Class | Outcome | Cooldown |
|---|---|---|---|
| 401, 403 | auth | fail over, answer from fallback | 5m bench, next turn skips primary |
| 402 | billing | fail over | 60m |
| 429 | rate-limit | fail over | 60m |
| 404 | model-not-found | fail over | 60m |
| 500, 503 | transient | fail over | 60s |
| net timeout | transient | fail over | 60s |
| unexpected EOF | transient | fail over | 60s |
| ECONNRESET | transient | fail over | 60s |
| 400 context-overflow | none | **no failover**, honest error, not benched | — |
| 422 | none | no failover | — |
| DNS not-found | none | no failover (config fault) | — |
| malformed response | none | no failover (unrecognised — never switch on a guess) | — |
| unknown error | none | no failover | — |

Mid-turn (every eligible class): step 1 executes a tool on the
primary, step 2 fails — fallback continues the same step, tool
executes exactly once, tool result and user input each appear
exactly once in the fallback's request. Call sequence
`[primary, primary, fallback]`.

Also drilled: cancelled turn does not fail over and does not bench;
exhausted chain (503 then 429) tries each provider once, benches
both, fails honestly; cooldown expiry per class (skipped 1s before
expiry, picked again 1s after — recovered primary returns next turn).

Tests: `TestFailoverDrillMatrix` (15 subtests),
`TestFailoverDrillMidTurnToolNotReexecuted` (10),
`TestFailoverDrillCancelledTurnDoesNotFailOver`,
`TestFailoverDrillExhaustedChainBenchesBoth`,
`TestFailoverDrillCooldownExpiryPerClass` (5). All pass.
No bug exposed by the drills; no production code changed.

Note: context-overflow and malformed responses classify as
`FailoverNone` by design (fail closed, `internal/model/failover.go`).
There is no compaction-on-overflow failover path to prove; the drill
pins the current honest-failure behaviour.

## 2. Restart-replay — PROVEN (separate instance, two ways)

Method A (committed test): `TestG4RestartReplaySeparateInstance`
(`cmd/oriond/m_g4_live_proof_test.go`) — real daemon wiring via
`run()`, temp HOME, fake token, fake Bot API honouring getUpdates
offset semantics, `ORION_SUPERVISED=1`. `/restart` (update 100) →
exactly one "Restarting…" reply, exit 42, persisted offset `101`.
Second instance: `hello again` (101) answered exactly once, no
second "Restarting…", every post-restart getUpdates offset ≥ 101,
offset persisted to `102`, SIGTERM exit 0. Pass (1.3s).

Method B (subprocess, evidence run 2026-12-12): built `oriond`
binary run as a real separate process, temp HOME, same fakes.

```
instance1 pid=152829 exit=42
persisted offset after exit42: 101
instance2 pid=152937
instance2 exit=0
post-restart getUpdates offsets: min=101 count=24
persisted offset at end: 103
SUBPROCESS PROOF: ALL PASS
```

(One "Restarting…" send total; hello answered once; streaming
message also delivered in instance 2 — see §3.)

## 3. Streaming observed — PROVEN (wire capture)

Method: fake provider streams 3 SSE chunks spaced 1.2s (past the 1s
edit throttle); fake Bot API records every send/edit.
Committed test `TestG4StreamingObservedOnWire` + the subprocess run
above. Wire sequence (subprocess):

```
sendMessage     msg=3 'Streaming proof part one, long enough to flush. '
editMessageText msg=3 '...part one... Part two arrives later. '
editMessageText msg=3 '...part one... Part two... Part three ends it'
editMessageText msg=3 (final, with footer)
```

Exactly one sendMessage for the reply (no duplicate final send),
≥2 progressive edits, monotonic prefix growth, final edit carries
the full text. Pass.

## 4. Cron scheduler fire — PROVEN (separate instance)

Method: `TestG4CronFiresUnattendedGatedToolDenied` — due recurring
job (`*/5 * * * *`, next_run 1m past, inside the 10m missed window)
pre-written to `<dataDir>/chats/42/cron.json`; daemon initial scan
fires it. Provider asks for `shell_exec touch <marker>`; unattended
gate denies it. Evidence: marker file never created, no approval
prompt (no keyboard send), reply delivered once
(`⏰ Scheduled job g4job1: … cron turn finished`), outcome recorded
(`last_result="error: scheduled turn: all 1 tool call(s) were denied
by the permission gate …"`, next_run advanced). Pass.

Observed: scheduled turns call the provider non-streaming
(emit=nil → Chat), unlike interactive Telegram turns.

Known gap noted, NOT fixed here (G6 scope): cron fire-time allowlist
re-check is missing — a hand-edited well-formed `requester` in
cron.json is trusted at fire time (documented residual in
`internal/tools/cron.go` validateCronJobs comment). Unattended
denial still applies, so a forged requester cannot auto-allow gated
tools; the remaining surface is owner-only cron checks and
question/plan routing inside the turn.

Dogfood real cron job: **PARKED — owner picks the job.**

## 5. Parked / unproven (owner-gated, with reasons)

| Item | Reason |
|---|---|
| Voice (STT/TTS live) | Owner test outstanding; toggle off by default |
| `/budget` live | Owner test outstanding |
| `/model` picker tap | Owner tap outstanding |
| M-E4 click (computer-use) | Owner-gated |
| Cron dogfood real job | Owner picks one real job |
| Paid-provider live failover | Both paid routes return 402 (no balance); drill matrix proves the mechanism against fakes, live paid switch unproven until a route is funded |

## 6. Counts

8 new top-level tests (4 core, 1 model, 3 oriond). README counts
2,715 → 2,723 total (2,719 pass, 0 fail, 4 skip; 30/30 packages).
