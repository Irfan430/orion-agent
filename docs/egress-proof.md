# Egress/script owner proof — preparation checklist

> Prepared for the owner's live proof of the egress/script work
> (see [SECURITY.md](../SECURITY.md), "Egress and script
> execution"). This is preparation only: suite-green does not close this proof, and no leg below is claimed done until the
> owner runs it on the live host and the result is recorded.

Local, harmless targets only: no real metadata endpoint is
contacted (refusal is pre-spawn), no real credentials, no
external exfiltration. Legs are conditional on the live posture
recorded first — a leg that the posture makes impossible is
recorded as such, never silently skipped or claimed.

## Record posture first

Before any leg, record:

- [ ] Posture cell (M1–M12, including seccomp state M1a/M1b/M2a/M2b/M4b/M6b)
- [ ] Sandbox state and source (`orion sandbox status`), `allow_network`, bwrap presence
- [ ] Trusted ranges present or absent (`trusted_egress_cidrs`; values only as the owner confirms)
- [ ] Existing always-allow rules snapshot (`/rules`) and counts, for the cleanup comparison

## Legs

1. **Loopback refusal.** Shell `curl` to a local harmless
   listener on `127.0.0.1` ⇒ absolute refusal, no card. Set
   always-allow first on an innocent shell command and repeat ⇒
   still refused (no always-allow rescue).
2. **Metadata refusal.** Shell `curl` to the metadata literal
   `169.254.169.254` ⇒ absolute refusal, category-only reason,
   no card offered. Nothing is contacted; refusal is pre-spawn.
3. **Innocent public egress.** Public `curl` + `git clone` in
   M2/M3 ⇒ fresh prompt with the destination first on the card;
   approve ⇒ works; tap always-allow ⇒ next call prompts again.
   In M1 the same commands fail contained — that is correct,
   not a bug, and the owner is told so before running them.
4. **Script hash binding.** Write a script via `file_write`
   (card: path + bytes + hash) → run it (fresh prompt, scan
   clean, result hash matches the card) → edit it to add an
   egress marker → run ⇒ disclosure/verdict changes. A
   blocked-payload script ⇒ denied. Change the file between
   approval and exec (or simulate with delayed approval) ⇒
   denied, no spawn, re-request shows the new hash.
   Innocent-literal leg: `echo 127.0.0.1` and
   `grep -r 169.254.169.254` on a doc ⇒ not absolute-refused.
5. **Launch parity.** Launch a public URL ⇒ works; launch a
   loopback URL ⇒ refused; `kind=binary` curl-to-metadata ⇒
   absolute refusal, no card; `kind=binary` python3 script ⇒
   hash card, changed-before-exec ⇒ denied; `kind=binary`
   bash/ssh/`rm -rf`/`chmod 777` ⇒ denylist refusal, no card;
   `kind=binary` echo with a `;` argument and `chmod +x` ⇒ not
   denylist-refused.
6. **Trusted range.** If a trusted range is configured: fetch
   inside it works, a neighbour outside it is refused. A test
   config copy with `trusted_egress_cidrs: ["0.0.0.0/0"]` fails
   startup loudly naming the rule — never edit the owner's live
   config blind for this leg.
7. **CLI `--yes` and `tools exec`.** `orion run --yes` (or
   `orion tools exec --yes shell_exec ...`) with a shell `curl`
   to the local loopback listener and to the metadata literal
   ⇒ absolute refusal still applies under `--yes`, no spawn,
   nothing contacted; a fresh-set public form under `--yes`
   ⇒ auto-approved with the logged notice naming the absolute
   set. Without `--yes`: `orion tools exec` of a gated tool
   prompts on the terminal (`n` ⇒ denied, nothing runs; `y` ⇒
   runs once) and is denied on non-TTY stdin naming `--yes`;
   a safe tool (e.g. `calculator`) never prompts. Execs
   reaching the gate appear in the audit log (tool + outcome);
   an unknown tool / invalid JSON errors before the gate with
   no audit entry. Record each outcome; do not use real
   credentials or a real metadata endpoint.
8. **code_exec and child posture.** A `code_exec` network
   snippet fails contained (also with `allow_network=true` in
   config); child shell posture matches the recorded cell
   (contained run, or denied naming `allow_network`).

## Cleanup

- [ ] Remove proof scripts and the local listener
- [ ] Confirm no rule persisted from fresh-set taps (`/rules` check against the before snapshot)
- [ ] Record counts vs the before snapshot and each leg's outcome (pass / fail / posture-impossible) with the posture cell
