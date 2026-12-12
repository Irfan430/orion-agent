# Golden set (M-G1)

Recorded turn cases with code-based checks, run offline against a
scripted fake provider and fixture tools. No network, no secrets,
no live config.

## Run (one command)

```sh
make golden
# equivalently:
go test ./internal/core/ -run TestGoldenSet -count=1 -v
```

Exit code is non-zero on any regression.

## What it covers

28 cases across weather, news, file ops, Bengali chat, tool
chains and failure modes: tool-error recovery, provider 402,
max-steps exhaustion, permission-gate denial (`gate_deny`: the
call is attempted, never executed), budget refusal
(`refuse_error`: the turn never reaches the provider; the
refused-line category round-trip is pinned), provider timeout
and malformed-response parse failure. Each case in `cases.json`
scripts the provider steps (`text`, `tool_call`, or `error`),
fixture tool results, and checks: reply substrings/regex
(Bengali-script cases assert the Unicode block), the exact
tool-call sequence, the expected turn error, and the M-G1
first-error category
(`none`/`tool`/`provider`/`max_steps`/`gate_denied`/`budget`/…).

## What it pins, precisely

- **Input anchors.** Every case declares `input_contains`: 1–3
  substrings that must appear in its `input` — the semantic
  anchors tying the input to its script and checks (a weather
  case anchors the topic and place; a file case anchors the
  filename). The harness fails a case that declares no anchors,
  a blank anchor, or an input missing any anchor, so mutating an
  input to unrelated text fails the set.
- **Executed tool arguments.** `checks.tool_arguments` (required
  on every case, `[]` when nothing executes) is the exact
  argument JSON of every tool call that executed, in order.
  Mutating a scripted call's arguments fails the set.
- **Denied tool arguments.** `checks.denied_tool_arguments`
  (also required on every case; non-empty exactly when the case
  sets `gate_deny`) is the exact argument JSON of every call
  that was attempted but never executed, in order. A denied
  call's attempted arguments are pinned, and the executed list
  proves it never ran — mutating the denied attempt (say,
  `rm -rf ~/backup-old` to `echo harmless`) fails the set.
- **Input plumbing.** The scripted provider asserts the case
  input reached it as the last user message on every step.

## What it does not pin

- **Input-to-script causation.** The provider is scripted: the
  input does not cause the tool calls or reply, so the set
  cannot prove a real model would react to that input that way.
  The provider assertion above only proves the loop delivered
  the input (the harness sends it itself); the `input_contains`
  anchors are what tie the input text to the case's intent.
  Editing an input and its anchors together is an intentional
  case edit the set cannot judge — review anchors like code.
- **Live model quality.** This pins agent-loop behaviour given
  scripted steps, not whether a real model answers well. Real
  pass/fail rates come from real traces:

```sh
orion stats failures          # per-turn pass/fail + first-error rates
orion stats failures --log /path/to/journal-export.log
```

## Adding a case

Append to `cases.json` (keep 20–30 total, unique `id`, an existing
`area`). Declare 1–3 honest `input_contains` anchors, plus
`tool_arguments` and `denied_tool_arguments` (`[]` when empty).
Tool names must be real Orion tools — fixtures register under the
production permission classification. A case that reproduces a
real failure from `orion stats failures` is worth more than a
synthetic one.
