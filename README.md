<p align="center">
  <img src="docs/assets/orion-hero.svg" alt="Orion — model-agnostic OS agent" width="100%">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.27+">
  <img src="https://img.shields.io/badge/version-v0.2.0--rc25-8B5CF6?style=for-the-badge" alt="v0.2.0-rc25">
  <img src="https://img.shields.io/badge/tests-2%2C728-22D3EE?style=for-the-badge" alt="2,728 tests">
  <img src="https://img.shields.io/badge/packages-30%2F30-3B82F6?style=for-the-badge" alt="30/30 packages">
  <img src="https://img.shields.io/badge/license-MIT-EC4899?style=for-the-badge" alt="MIT">
  <img src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS-14172B?style=for-the-badge" alt="Linux | macOS">
</p>

<p align="center">
  <b>Orion is a model-agnostic OS agent that can do everything, with many subagents.</b><br>
  Built in Go. Local-first. Your machine, your model, your rules.
</p>

---

## ✨ Why Orion

<table>
<tr>
<td width="33%" valign="top">

### 🧠 Any model
DeepSeek, OpenRouter, Anthropic, OpenAI, Ollama — or any OpenAI-compatible endpoint. Switch providers mid-session, keep the same history. Automatic failover when a provider dies.

</td>
<td width="33%" valign="top">

### 🤖 Subagent army
Delegate to parallel subagents (`subagent_spawn` / `list` / `result` / `stop`), multi-agent rooms, and background review loops that learn from mistakes.

</td>
<td width="33%" valign="top">

### 🛡️ Fail-closed security
Sandboxed shell, approval cards, command denylist, symlink guards, HMAC audit log, secret redaction — and auth that refuses to start open.

</td>
</tr>
<tr>
<td width="33%" valign="top">

### 💬 Everywhere you chat
Telegram gateway with streaming replies and a 23-command menu, Discord adapter, CLI chat, and a localhost control UI.

</td>
<td width="33%" valign="top">

### 🖥️ Sees & touches the desktop
Screenshot + DOM-first browser control (headless, Chromium CDP, Firefox BiDi), input scroll/chords, vision, voice in (Whisper) and out (TTS).

</td>
<td width="33%" valign="top">

### 💸 Honest about cost
Per-turn usage logging, per-chat budgets, live price refresh, prompt-cache-aware context compression. No 59k-token surprises.

</td>
</tr>
</table>

## 🏗️ Architecture

<p align="center">
  <img src="docs/assets/orion-architecture.svg" alt="Orion architecture" width="100%">
</p>

## 📊 By the numbers

| | |
|---|---|
| **Language** | Go (single static binaries: `orion` + `oriond`) |
| **Tests** | 2,728 total · 30/30 packages green |
| **Providers** | DeepSeek · OpenRouter · Anthropic · OpenAI · Ollama · any OpenAI-compatible |
| **Channels** | Telegram · Discord · CLI · localhost control UI |
| **Memory** | Typed, provenance-tracked, per-chat isolated (JSONL sessions) |
| **License** | MIT — use it, copy it, modify it |

> **Status: v0.2.0-rc25.** The Go core, agent loop, tools, memory, security,
> Telegram gateway, CLI channel, subagents, skills, and CLI are fully built
> and tested (2,728 tests total — 2,724 pass, 0 fail, 4 skip; 30/30 packages). The TypeScript desktop/web UI is v0.2 only
> (see [LANGUAGE_DECISION.md](LANGUAGE_DECISION.md)).

---

## Quick start

> **Go toolchain:** Orion needs Go 1.27+ — install it from
> https://go.dev/dl and put it on PATH. (On this VM/container Go
> 1.27.4 lives at `~/go1.27.4/bin/go` because `/usr/local` does not
> survive restores here; use `export PATH=$PATH:/home/hatch/go1.27.4/bin`
> in every shell, or `~/go1.27.4/bin/go` directly.) `install.sh`
> finds the toolchain itself (PATH, then `~/go1.27.4/bin/go`).

```sh
# 0. Get the code (the repo is public, MIT-licensed — no access needed):
git clone https://github.com/irfan420x/orion-agent.git
cd orion-agent

# 1. Install — builds orion + oriond, installs to /usr/local/bin
#    when writable, otherwise ~/.local/bin; writes a default
#    ~/.orion/config.json only if none exists (never overwrites).
./install.sh
#    ./install.sh --help            usage
#    ./install.sh --prefix DIR      install to DIR/bin
#    ./install.sh --systemd         also install + enable the oriond
#                                   systemd user unit (see below)
#    make install                   same, via the Makefile
#    make build                     just build ./bin/orion{,d}

# 2. Configure a provider — pick one:
orion config set-provider ollama        # local, no key (default;
#    needs Ollama running with a model pulled, e.g. `ollama pull qwen2.5:0.5b`)
orion config set-provider deepseek      # hosted, needs a key
orion config set-api-key deepseek <YOUR_DEEPSEEK_API_KEY>
orion config set-provider openai
orion config set-api-key openai <YOUR_OPENAI_API_KEY>
orion config set-provider anthropic
orion config set-api-key anthropic <YOUR_ANTHROPIC_API_KEY>
#    Tip: a key passed on the command line lands in shell history and
#    the process list — prefer stdin: orion config set-api-key deepseek - < deepseek-key.txt
orion config show                       # secrets are masked
orion status                            # provider, tools, memory, Telegram

# 3. Run
orion version                           # version + build info
orion run "what time is it in Singapore?"
orion chat                              # interactive CLI chat

# 4. Telegram — set the bot token, verify it, then poll:
orion config set-api-key ...            # (no CLI setter for the token;
#    set telegram_token in ~/.orion/config.json, or export
#    ORION_TELEGRAM_TOKEN=<YOUR_TELEGRAM_BOT_TOKEN>)
#    Also set telegram_allowed_chats in ~/.orion/config.json to your
#    chat ID(s) and telegram_owner_id to your user ID — oriond,
#    `orion telegram poll` and `orion daemon` refuse to start with
#    an empty allowlist and no owner unless
#    allow_all_telegram_chats=true is set explicitly (any chat could
#    otherwise drive the agent; the gateway itself fails closed).
#    Without telegram_owner_id the owner falls back to the first
#    telegram_allowed_chats entry. Send /whoami to the bot to learn
#    your chat ID.
orion telegram test                     # verify the token (getMe)
orion telegram poll                     # start the gateway (foreground)
orion daemon                            # same, via the orion CLI
oriond                                  # standalone daemon binary
#    Testing without Telegram: oriond, `orion daemon` and
#    `orion telegram poll` all honour ORION_TELEGRAM_BASE_URL to point
#    at a self-hosted Bot API server (or a local fake for testing —
#    see `oriond --help`).

`orion telegram poll` and `orion daemon` are turn-only: they run the
same gated, per-chat-isolated agent loop as `oriond`, but they have
no slash-command framework — `/restart`, `/new`, `/model`, `/help`
and the rest go to the agent as plain text, not as commands.
`/restart` owner-only therefore holds vacuously there (there is no
`/restart` command to refuse, only a text turn about restarting).
`oriond` is the only entrypoint with the full command framework —
the 22-command `/` menu below. Use `oriond` for a bot that answers
`/commands`.

While a turn runs, the bot streams a live "💻 terminal" card into
the chat (one message, edited in place): each tool call appears as
a block with its command, file writes as ✍️ lines, repeats collapse
to (×N). Displayed commands are redacted, so secrets never leak
into the chat. The final reply is a structured message in your
language, with a runtime footer (model, tokens, steps, duration,
plus `sandbox on/off · redaction on` trust state — hide that segment
with `"footer_trust_state": false`) you can toggle with `/footer`. On `oriond`, the `/` menu offers 23 commands
(`/help`, `/new`, `/sessions`, `/resume`, `/stop`, `/status`, `/model`,
`/usage`, `/budget`, `/busy`, `/undo`, `/retry`, `/pause`, `/agents`, `/title`, `/compress`,
`/save`, `/restart`, `/rules`, `/whoami`, `/footer`, `/memory`, `/skills`); per-chat
command state (title, footer preference, pause flag, usage totals, busy-input mode)
persists in `~/.orion/sessions.json`, while conversation transcripts
persist separately as per-session JSONL files (see [Sessions](#sessions)).

While a turn runs, a new message from the same chat is acknowledged
at once instead of waiting silently: the bot sends a short status
message and handles the new message according to the chat's busy-input
mode — **interrupt** (default) cancels the running turn and redirects
it to the new message, **queue** runs the new message after the current
task finishes, **steer** joins the new message into the running turn at
the next step boundary. Change the mode with `/busy queue`, `/busy
steer`, or `/busy interrupt` (`/busy` alone shows the current mode).
Queued messages run in arrival order. Commands (`/stop`, `/busy`, …)
never trigger busy handling. If the running turn is waiting on a plan
decision, interrupt degrades to queue so the plan card is not orphaned;
if it is waiting on a question, the question card is visibly cancelled.

`/model auto` selects server-side model selection: it resolves to the
`or-free` aggregator cascade when or-free is actually set up (the
default provider or in `fallback_providers`; its virtual `or-free`
model cascades across live free models), else to OpenRouter's
`openrouter/auto` model when openrouter carries an API key; with
neither set up it is an honest error, never a guessed model (a user
alias named `auto` still wins). `/model` explains which target
`auto` resolves to, and the reply footer names the model(s) that
actually served each turn — the concrete model behind the virtual
route, as reported by the provider, listing every serving model on
a multi-step turn. Usage is recorded per (provider, serving model)
step bucket, so each step is priced at its own model's rate.

# Run oriond as a service (systemd user unit, orion.service):
./install.sh --systemd                  # installs + enables + starts the unit
systemctl --user status orion
journalctl --user -u orion -f
```

No install step needed for development — `go build ./...` and
`go test ./...` work from the repo root, and `make build` puts
fresh binaries in `bin/`.

## Tests

30/30 packages, 2,728 tests total (2,724 passing, 0 failing, 4 skipped)
(recount in the working tree after the Audit 22 fix batch, the
provider-auto context-window change, the cron tool, the behavior fix, the busy-input acknowledgement, the computer-use M3 input tool, 2026-11-15, and the Audit 23 fix batch, 2026-11-16, and the Audit 23 fix follow-up batch, 2026-11-17, and the Audit 23 F-A23W2-9 element re-check, 2026-11-17, and the provider-switching fallback chain, 2026-11-19, and the M-A1 per-turn usage logging fix, 2026-12-11, and the M-B1b config-show fallback_providers line, 2026-12-11, and the M-B3b config-show budget lines, 2026-12-11, the M-B4b config-show debug_pprof line, 2026-12-11, and the M-C1 generic custom provider, 2026-12-11, and the M-C2 live context-window detection, 2026-12-11, and the M-C3 credential pool / rotation, 2026-12-11, and the M-C4 Telegram reply streaming, 2026-12-11, and the M-C6 session-persistent tool reveals, 2026-12-11, and the M-C7 head+tail tool-result truncation, 2026-12-11, and the M-C8 answer-from-search fetch budget, 2026-12-11, and the M-C9a image generation tool, 2026-12-11, and the TTS explicit toggle + Indic Bengali backend, 2026-12-11, and the M-C9d sandboxed code_exec tool, 2026-12-11, and the STT Groq Whisper voice input, 2026-12-11, and the /budget off form + download-log token redaction, 2026-12-11, and the unlimited-by-default daily budget + download build-path redaction pin, 2026-12-11, and the M-D2 curated default skills, 2026-12-12, and the M-D1 background-review loop, 2026-12-12, and the M-D3 typed-memory backfill, 2026-12-12, and the M-D4 repeated-mistake feedback loop, 2026-12-12, and the M-E2 input scroll+drag ops, 2026-12-12, and the M-E3 input key chords, 2026-12-12, and the M-E2/E3 review fix round 1, 2026-12-12, and the M-E3 review fix round 2, 2026-12-12, and the M-E7 multi-agent rooms, 2026-12-12, and the M-E7 review fix round 1, 2026-12-12, and the M-E1 Discord channel adapter, 2026-12-12, and the M-F4 cron_once one-shot jobs, 2026-12-12, and the M-F7 per-job cron timezone, 2026-12-12, and the M-F8 dedicated error log, 2026-12-12, and the M-F8 review fix round 1, 2026-12-12, and the M-F6 screenshot Wayland backend chain, 2026-12-12, and the M-F6 review fix rounds 1-2, 2026-12-12, and the M-F3 symlink denylist + M-F9 persistent approval cards, 2026-12-12, and the P0 #9 Telegram auth fail-closed + explicit owner, 2026-12-12, and the P0 #2/#6 file_edit truncation + CAS/lock data-loss fixes, 2026-12-12, and the P0 #3 calculator unary-minus/power precedence fix, 2026-12-12, and the P0 #5 MCP-delimiter follow-up, 2026-12-12, and the M-G1 failure-trace baseline + golden set, 2026-12-12; rc25 clean-clone baseline was 1,389 total / 1,385 passing).
Run the suite with
`go test ./...` or `make test`.

## Configuration

`~/.orion/config.json` (0600). Provider selection lives here only:

```json
{
  "default_provider": "ollama",
  "providers": {
    "openai":    { "name": "openai",    "api_key": "", "model": "gpt-4o-mini" },
    "deepseek":  { "name": "deepseek",  "api_key": "", "base_url": "https://api.deepseek.com/v1", "model": "deepseek-flash" },
    "anthropic": { "name": "anthropic", "api_key": "", "model": "claude-sonnet-4-5" },
    "ollama":    { "name": "ollama",    "base_url": "http://localhost:11434", "model": "llama3.1" }
  },
  // Any other OpenAI-compatible endpoint can be added by config alone
  // as the single "custom" provider (base_url and model required,
  // api_key optional — omit it for a local endpoint):
  //   "custom": { "name": "custom", "base_url": "http://127.0.0.1:8791/v1", "model": "or-free" }
  // then set "default_provider": "custom" (or list "custom" in
  // "fallback_providers"). An incomplete custom entry fails config load.
  // Any provider may carry several keys: "api_key" first, then
  // "api_keys": ["key-two", "key-three"] in order. An auth
  // (401/403) or rate-limit (429) rejection retries the same
  // request with the next key (one attempt per key, rotation
  // logged by key index only) before provider fallback is
  // considered; other errors never rotate. Either field alone
  // is complete, keyless providers (or-free, custom without a
  // key, ollama) are unaffected, and `orion config show`
  // reports only the key count.
  // Image generation (off unless this section is present): name a
  // configured provider + an image model; the provider's base URL and
  // API key pool are reused for its /images/generations endpoint.
  // Optional "base_url" overrides the endpoint (e.g. a local
  // OpenAI-compatible image service, keyless) and "output_dir"
  // overrides ~/Pictures/orion-generated.
  //   "image_generation": { "provider": "openai", "model": "gpt-image-1" },
  // Text-to-speech (OFF unless "enabled": true — an absent
  // section or absent enabled field means off). The default
  // backend is "indic": Indic Tiny TTS Bengali, a local ONNX
  // model (24 kHz mono WAV, voices "female"/"male") run by the
  // Python at "python" (default ~/.orion/tts-venv/bin/python,
  // needs onnxruntime+numpy) against "model_dir" (default
  // ~/.orion/models/indic-tiny-tts-bengali). "flite" selects
  // ffmpeg's flite filter as an emergency fallback; "local"
  // with "command" runs a custom argv template with
  // {textfile}/{output}/{voice} placeholders (text also fed on
  // stdin). WAV files land under ~/Music/orion-generated
  // unless "output_dir" says otherwise.
  //   "text_to_speech": {"enabled": false, "backend": "indic", "voice": "female"},
  // Speech-to-text voice input (OFF unless "enabled": true — an
  // absent section or absent enabled field means off, and voice
  // notes then get the honest cannot-process reply with zero
  // requests). When enabled, Telegram voice notes and audio
  // files (max 10 min / 20 MiB) are transcribed by Groq Whisper
  // "whisper-large-v3" (the default model) over the
  // OpenAI-compatible endpoint and run as turns marked as voice
  // transcripts. "language" defaults to "bn" (Whisper
  // auto-detection misreads Bengali as Hindi); "auto" omits the
  // language parameter. "base_url" may point at another
  // OpenAI-compatible transcription endpoint (keyless local
  // services allowed). The api_key is masked in config show.
  //   "speech_to_text": {"enabled": true, "api_key": "...", "model": "whisper-large-v3", "language": "bn"},
  // Browser (off unless this section is present): an empty section
  // enables the one-shot headless Chromium tool (binary
  // auto-discovered in PATH). Optional "binary" names the
  // executable; "no_sandbox": true adds --no-sandbox for hosts
  // where Chromium's sandbox cannot start.
  //   "browser": {},
  // Background review (OFF unless "enabled": true): `orion review
  // run` reviews a finished CLI session and stores structured
  // PENDING proposals (memory/feedback/skill) under
  // <data_dir>/review/ — nothing is ever applied silently; the
  // owner approves with `orion review apply <id>`. token_budget is
  // a hard per-review cap (prompt estimate + max_tokens), min_turns
  // the minimum user turns, and a deterministic signal pre-filter
  // skips the model call entirely when a session holds nothing
  // durable. Every run is recorded in review/review-log.jsonl.
  //   "background_review": {"enabled": true, "token_budget": 4000, "min_turns": 3},
  // Multi-agent rooms (OFF unless "enabled": true; CLI-only, no
  // Telegram surface): `orion room create <id> --lead <provider>
  // --peer <name>=<provider>` hosts durable lead/peer/router
  // collaboration under <data_dir>/rooms (0600 metadata + JSONL
  // transcript, per-room hard token budget, per-agent step cap,
  // deterministic router, no tools, depth 1). `orion room say
  // <id> "..."` runs a round; @mention a peer to route to them.
  // A capped read-only memory snapshot is sent to every member's
  // provider, including peers on other providers.
  //   "rooms": {"enabled": true},
  // Discord channel (OFF unless "enabled": true — see "Discord
  // channel" below). Enabling requires token + a non-empty
  // allowed_user_ids (snowflake ids as strings); config load
  // refuses either omission. allowed_channel_ids optionally
  // restricts channels. The token is masked in config show.
  //   "discord": {"enabled": false, "token": "...",
  //     "allowed_user_ids": ["222222222222222222"],
  //     "allowed_channel_ids": []},
  "telegram_token": "",
  "telegram_allowed_chats": [],
  "telegram_owner_id": 0,
  "data_dir": "~/.orion",
  "max_steps": 20,
  "timeout_seconds": 120,
  "max_tool_result_bytes": 262144,
  "max_history_tokens": 0,
  "sandbox": { "enabled": true, "root": "~/.orion/sandbox", "allow_network": false, "allow_without_seccomp": false }
}
```

Environment overrides: `ORION_PROVIDER`, `ORION_API_KEY`, `ORION_MODEL`,
`ORION_TELEGRAM_TOKEN`, `ORION_TELEGRAM_BASE_URL` (Bot API endpoint —
honoured by `oriond`, `orion daemon` and `orion telegram poll`), `ORION_DATA_DIR`, `ORION_SANDBOX` (`on`/`off`),
`ORION_SANDBOX_ROOT`. Secrets are never printed:
`orion config show` masks them, and the secret scanner redacts them
from logs and audit entries.

### Size caps: tool results and history

Two limits keep a runaway tool or a long conversation from blowing
up the model's context window (and the daemon's memory). Both are
configurable in `config.json`; both degrade gracefully — truncate
with a marker — instead of failing the turn.

- `max_tool_result_bytes` (default `262144` = 256 KiB, allowed
  1 KiB–10 MiB): the maximum bytes of any single tool result that
  reach the model. Enforced centrally in the tool registry, so it
  covers every tool, built-in or added later. A result over the cap
  keeps its head (40% of the budget) and its tail (60%), cut at
  UTF-8 boundaries, with a
  `[truncated: omitted N bytes from the middle; showing first H bytes and last T bytes of M total bytes]`
  notice between them (the notice counts inside the cap), so the
  model sees how the result ends and knows how much middle is
  missing. Tool error text is capped the same way.
  Per-tool caps still bound memory while a tool runs (`shell_exec`
  64 KiB with a marker reporting the true total output size,
  `file_read` 1 MiB, `web_fetch` 256 KiB by default): a file over
  1 MiB is returned truncated with its true size, not refused.
  Lower this if your provider has a small context window; raise it
  (up to 10 MiB) if you routinely need large file reads.
- `max_history_tokens` (default `0` = auto, allowed `0` or 1K–1M):
  the token budget for the history fed to the provider on each
  step — system prompt, recent history, fact-aware recall
  injection, and in-turn messages, estimated with
  `model.CountTokens` (~4 runes/token, the same estimate the
  model layer uses for usage). With the default `0` the budget is
  derived from the active provider's declared context window:
  **half the window** (the old 32768-token budget was this same
  rule for the old, incorrect 64K DeepSeek window). Half a window
  leaves headroom for the tool definitions and the completion.
  An explicit value overrides the derivation. When the window is
  over budget the agent loop trims the oldest turns first and
  never drops the system prompt, never drops the latest user turn
  or the most recent turn, and never breaks a tool-call/tool-result
  pair (whole turns are dropped, and content is only ever cut —
  never the tool-call fields). If a single tool result alone
  exceeds the budget it is truncated head-first with a
  `[truncated for context budget …]` marker and the turn
  continues. The full transcript is still kept in memory and in
  the `MaxStepsError` transcript; only the request window is
  trimmed. Recall counts against the same budget, so recall +
  history together stay within it: when the window is tight, the
  oldest turns pay for the recalled facts, never the system
  prompt. The 80% auto-compact / 70% warning thresholds are
  fractions of this budget, so they scale with the provider
  automatically.

  At startup Orion probes the active OpenAI-compatible provider's
  `/models` endpoint (bounded, TTL-cached; the startup log names
  the window in force) and a live-reported window overrides the
  table below — so a new model, or the local aggregator's moving
  `or-free` pool window, is detected without a code change. Any
  probe failure falls back to the table. Provider context windows
  (verified against the official provider docs on 2026-11-15;
  unknown models fall back to the provider's smallest verified
  window, and a provider that declares no window at all falls
  back to the legacy 32768-token budget):

  | Provider | Model | Window | Derived history budget |
  |---|---|---|---|
  | DeepSeek | deepseek-chat, deepseek-reasoner, deepseek-flash, deepseek-v4-pro | 1,000,000 | 500,000 |
  | OpenAI | gpt-4o, gpt-4o-mini | 128,000 | 64,000 |
  | OpenAI | gpt-4.1, gpt-4.1-mini | 1,047,576 | 523,788 |
  | Anthropic | claude-sonnet-4-5, claude-opus-4-5, claude-haiku-4-5 | 200,000 | 100,000 |
  | Ollama | llama3.1, llama3.2 | 131,072 | 65,536 |
  | Ollama | qwen2.5-0.5b, qwen2.5-7b, qwen2.5-14b | 32,768 | 16,384 |

  DeepSeek's aliases currently route to deepseek-v4-flash at a 1M
  context (the old 64K figure was stale) and retire 2026-07-24;
  the derived DeepSeek budget is therefore 500,000 tokens, not
  32768 — the faithful result of deriving half the verified
  window, with no extra ceiling. Ollama's `mistral` has no
  verified window (no official statement found) and falls to the
  32,768 unknown-model fallback. For Ollama, every chat request
  also sends `options.num_ctx` set to the declared window, so the
  server default (4096 per the current official FAQ) can never
  silently truncate a derived budget.

Switch providers without rebuilding:

```sh
orion config set-provider anthropic
orion config set-provider openai
```

**Model size / hardware:** local models run through Ollama. A real
Hermes model needs a bigger machine than a small VM: `hermes3:3b`
needs ~8 GB RAM and `hermes3:8b` needs ~16 GB. On a host with enough
RAM: `ollama pull hermes3:8b`, then set the model in config. See
[docs/E2E_LIVE_OLLAMA.md](docs/E2E_LIVE_OLLAMA.md) for the measured
evidence (this VM has ~700 MiB free, so no Hermes model runs here).

### Debug endpoint (pprof)

The daemon exposes an optional pprof/debug endpoint (F-A3-2) so
goroutine count, heap allocation and GC behaviour are observable on
a running daemon — before rc21 these were only measurable in
scratch benchmarks. It is **off by default** and opt-in only:

```json
"debug": { "pprof_enabled": true, "pprof_port": 6060 }
```

- `pprof_enabled` (default `false`): when off, the daemon listens
  on nothing extra — behaviour is exactly as before.
- `pprof_port` (default `6060`, allowed 0–65535): `0` means the
  6060 default; an out-of-range port fails config validation at
  startup. A port that is already in use logs a loud warning and
  the daemon keeps polling without the endpoint.
- The endpoint binds **127.0.0.1 only** — never `0.0.0.0` — and
  serves only the standard `net/http/pprof` handlers under
  `/debug/pprof/` (index, `goroutine`, `heap`, `threadcreate`,
  `block`, `mutex`, `cmdline`, `profile`, `symbol`, `trace`).
  Anything outside `/debug/pprof/` gets 404. It serves no config,
  no secret, and no application data, and enabling it does not
  weaken the sandbox. The daemon logs the listen address on
  startup (`oriond: debug pprof listening on 127.0.0.1:6060`).
  Both `oriond` and `orion daemon` honour the same setting.

```sh
curl http://127.0.0.1:6060/debug/pprof/              # index
curl http://127.0.0.1:6060/debug/pprof/goroutine?debug=1
curl http://127.0.0.1:6060/debug/pprof/heap
go tool pprof http://127.0.0.1:6060/debug/pprof/heap
```

### Localhost control UI

`oriond` can serve a minimal control page (M-E6) — read-only
status (bot, provider/model, uptime, polling health, budget
today, skills count, recent turn-usage lines) and a redacted log
tail. It is **off by default** and opt-in only:

```json
"control_ui": { "enabled": true, "port": 8787 }
```

- Binds **127.0.0.1 only** (same constant-host guard as the pprof
  endpoint; a non-loopback `Host` header is refused, blocking DNS
  rebinding). No config editing, no secret display: status and
  log lines are secret-redacted before rendering.
- The read surface is **unauthenticated**: while enabled, any
  local account or process on the box can read the status page
  and the redacted log tail (only restart requires the owner
  token), so on a multi-user host enable it only if that local
  visibility is acceptable — it is off by default.
- The one mutating action, **restart**, takes the daemon's normal
  exit-42 path and requires POST + the per-boot owner token
  (printed once to the daemon log at startup, never served over
  HTTP, dead at exit) + a CSRF token; cross-origin posts are
  refused and repeated failures lock restart for the boot.
- Assets are embedded in the binary (no CDN, works offline) under
  a `default-src 'none'` CSP. Only `oriond` serves it — the CLI
  loops have no exit-42 restart. `orion config show` prints the
  `control_ui:` state line.

## Discord channel (opt-in, off by default)

Telegram is Orion's primary channel. Discord is an additional,
allowlisted surface on the **same** turn pipeline — same slash
commands, per-session isolation, daily budget, approval gate and
reply redaction — served by `oriond` only, and only when
`discord.enabled` is true. There is still no WhatsApp/Baileys
support.

Safety shape:

- Only `discord.allowed_user_ids` may drive the agent; an empty
  allowlist means nobody, and config load refuses to enable
  Discord with one (or without a token). `allowed_channel_ids`,
  when non-empty, further restricts which channels are answered.
- Bot authors and the bot itself are always ignored. Guild
  messages require an @mention of the bot; DMs do not.
- Each (channel, user) pair is its own session with its own
  budget and approval-rule scope.
- Approval cards for Discord-origin gated tools appear on the
  **owner's Telegram chat** — the Discord user cannot approve
  their own gated tool calls, and with no Telegram owner they
  are denied.
- Replies are redacted, split at Discord's 2000-character limit,
  and sent with mention parsing disabled (model output can never
  ping @everyone). File delivery (`MEDIA:`), `cron_schedule`,
  plan-mode cards and `ask_user_question` cards are
  Telegram-only in v1 and refuse honestly on Discord instead of
  failing silently.

Owner enablement (one-time, in the Discord Developer Portal):

1. Create an application, add a Bot, and copy its token into
   `discord.token` in `~/.orion/config.json` (0600; never commit
   it, `orion config show` masks it).
2. Under Bot → Privileged Gateway Intents, enable **Message
   Content Intent** (Orion requests only GUILD_MESSAGES,
   DIRECT_MESSAGES and MESSAGE_CONTENT). Without it, guild
   message content arrives empty.
3. Invite the bot with the `bot` scope and View Channel / Send
   Messages permissions, e.g.
   `https://discord.com/oauth2/authorize?client_id=<app-id>&scope=bot&permissions=68608`.
4. Enable Developer Mode in Discord (Settings → Advanced), then
   right-click your user → Copy User ID into
   `discord.allowed_user_ids` (ids are strings — JSON numbers
   lose snowflake precision). Optionally copy channel ids into
   `allowed_channel_ids`.
5. Set `"enabled": true` and restart `oriond`. The log prints
   `discord: connected as <bot>`; DM the bot, or @mention it in
   a guild channel.

## Sending files (Telegram)

When the user asks for a file, or the agent created one they should
have, the agent sends it with a `MEDIA:` line on its own line in its
reply, with the absolute path and no spaces — for example
`MEDIA:/home/irfan/Downloads/report.csv`. The gateway uploads the
file to the chat (photo, video, audio, voice, or document by
extension; unknown extensions go as a document), strips the tag from
the visible reply, and appends a per-file delivery report (`📎 Sent
…` / `⛔ Could not send …`) after the footer. Only explicit `MEDIA:`
tags send: a path merely mentioned in prose is never sent, and the
CLI (`orion run`) leaves tags as visible text.

- **No allowlist by default — denylist only.** Files may be sent
  from anywhere on the laptop except the denylisted paths below.
  Set `media_allow_dirs` in `config.json` to restrict sending to
  specific directories (an explicit list restricts, never
  appends). A file outside an explicitly configured list is
  refused with a visible note — never sent, never silent.
- **Denylist (absolute, non-overridable).** `~/.orion`, `~/.ssh`,
  `~/.gnupg`, `/etc`, and credential/key filenames (`*.env`,
  `*.pem`, `*.key`, `id_*`, `*credentials*`) are never sendable —
  not even by the owner, not even from an allowlisted dir, and not
  through a symlink that points at them (paths are resolved
  before the check). The refusal note names the path and says it
  is never sendable; it never hints at what the file contains.
- **Limits.** At most 5 files per reply (`media_max_files`,
  clamped 1–20) and 50 MiB per file (`media_max_bytes`, clamped
  to 50 MiB, the Bot API limit). Over-limit files are refused
  with a visible note. One file's failure never blocks the others
  or the text reply.
- **Kill-switch.** `"media": { "enabled": false }` disables
  extraction entirely: tags stay as visible text and no file is
  sent.

## Sandbox (shell_exec)

`shell_exec` runs confined by default: Linux namespaces + chroot
(see [SECURITY.md](SECURITY.md)), with a seccomp filter when the
`orion-seccomp` launcher is installed. The sandbox is **on by
default** — a fresh install confines `shell_exec`, and a config
file that omits the `sandbox` section still confines it. Turning
it off is an explicit operator opt-out: set
`sandbox.enabled=false` in `~/.orion/config.json`, or export
`ORION_SANDBOX=off`. An opted-out run is logged every time
(`shell_exec: sandbox disabled; running command without sandbox
isolation`), so the loss of confinement is visible per command,
not once per process. When the sandbox is on but cannot be
established on the host, `shell_exec` refuses the command
(fail-closed) instead of running it unsandboxed, unless
`sandbox.allow_unsandboxed_fallback=true` is set explicitly; a
missing seccomp filter is likewise refused unless
`sandbox.allow_without_seccomp=true` is set.

With the sandbox **off**, the shell denylist's documented bypass
classes are open (F-A23W2-16): the denylist is a static, string-level
check — it cannot see a path that reaches a sensitive file through
(1) an operand whose variable cannot be resolved statically
(`cat $X/.orion/config.json` with `$X` unassigned, including a
relative operand after `cd $X`/`popd`), (2) a path built by
string concatenation inside an interpreter, or (3) a file read
through an already-open file descriptor (`cat <&3`). Symlink
aliases ARE resolved before the check (M-F3, including glued
input redirection `cat <~/.orion/...`, glob/brace components
(`[!...]` negation and `[[:alpha:]]` POSIX classes included),
`cd`-relative, bare relative and `$PWD`/`$OLDPWD` targets
(including parameter-expansion operator forms such as
`${PWD:-/tmp}/...`, `${HOME:-/tmp}/...` and `${x%/*}/...`,
checked on both branches, and `~+`/`~-`),
statically-known assignment capture (for-loop list values,
`set --`/`shift`/function-call positional parameters,
conditional/subshell reassignment and if/else/case branch
alternatives unioned, `getopts` OPTARG, assignment prefixes
on function calls and before POSIX special builtins (they
persist), word-splitting at the use site and into positional
parameters (one positional per split field, empty fields
from non-whitespace IFS delimiters included; an explicit
tab/newline IFS, including `IFS=$'\t'` and an eval-assigned
one, splits the same way; several possible IFS values split
per alternative), `"$*"`/`"$@"` join capture (IFS-first-character
separator, empty fields preserved),
statically-known `eval` assignments (including eval code
held in a variable, positional parameter or array element,
quoted whitespace in the code preserved through every capture
channel — plain/append assignment, `printf -v`, `read`,
`set --`, function arguments, backtick/`$(...)` producer —
and `eval --`),
function bodies
(normally or eval-defined, including definitions inside
if/elif/for/while/until bodies and bash `time f()`
definitions unioned with any prior definition, a
conditional `unset -f`, and `unset` carrying both -f and
-v keeping the function) re-checked at call
time, trap actions, background compounds and coproc
commands checked with the final state (a non-EXIT trap's
assignments/eval effects also propagate into subsequent
segments — `trap 'x=$HOME' DEBUG; cat $x/...`,
`trap 'eval "$c"' ERR` — while an EXIT trap fires after
them and does not propagate), bash nameref
(`declare -n`) aliasing including deep chains, heredoc
`read` capture,
`printf -v` format suffixes, array assignment including
explicit indices, command substitution with a static
echo/printf/`pwd`/`eval` producer (producer whitespace,
leading space included, preserved in plain, append and
concatenated assignments and in backtick form; trailing
newlines stripped as the shell strips them, glued
backtick/quoted/literal producer concatenation,
multi-argument `printf -v` (including its `--` flag
terminator, as in `getopts --`, the glued `printf -vx` and
array-element `printf -v x[1]` targets, and multi-argument
eval-code building) and other arguments after a
producer, a single unquoted backtick producer element
splitting into successive array elements, whole-array copy
(`b=("${a[@]}")`) preserving elements and indices,
whole-array slice/substitution (`${a[@]:1}`,
`${a[@]/tmp/etc}`) preserving the element sequence, scalar
whole-array join (`b="${a[*]}"`) captured at assignment
time, eval code copied through another variable, array
element, positional parameter or for-loop variable,
whole-array join through `read`/`mapfile`/a producer
(`read b <<< "${a[*]}"`, `b=$(echo "${a[*]}")`), an
`IFS=/` join separator preserved through trim/substring
and `##*` trim uses, eval code through an operator-word/
indirect/substring-length copy (`e="${u:-$c}"`,
`n=c; e="${!n}"`, positional/special left-hand side,
indirect-through-element/positional, subscript-expression
element and indirect-assign forms included:
`e="${1:-$c}"`, `e="${@:-$c}"`, `d=(c); e="${!d[0]}"`,
`f(){ echo "${!1}"; }; e=$(f c)`, `d=(x c); i=1;
e="${!d[i]}"`, `n=u; e="${!n:=$c}"` assigns through the
indirect name, substring-length tail `${!d[0]:0:${#c}}`,
empty-array keys default `d=(); e="${!d[@]:-$c}"`,
nameref-to-array/element `declare -n r=d; e="${r[0]}"`,
prefix/postfix subscript inc/dec and compound-assign
(`+=`, `&=`, `|=`, …) side effects recorded for later
uses in a subscript, slice, `$((...))`, `((...))` or
`let` (`d=(x c); i=0; e="${!d[++i]}"`,
`e="${d[i++]}"; f="${!d[i]}"`, `((i+=1)); f="${!d[i]}"`,
including a trap-action copy `trap 'f="${!d[++i]}"'
DEBUG; eval "$f"`, a parenthesized compound assign
`if (( (i-=1)<9 ))`, a plain-element copy with a
side-effect subscript `e="${d[++i]}"; eval "${!e}"`, a
slice side effect in an array element `a=("${v:i++:1}")`,
a trap action held in a variable, array element,
`printf -v`/`read`/`mapfile` value or positional, or
copying in two steps, old-style `$[i&=1]`, and a newline
(or CRLF/line continuation) inside `((...))`/`$((...))`/
`$[...]` treated as whitespace, `if (( (i-=1)` split
across lines included, an empty-init for-header
`for ((; i<2; i+=1))` with empty clauses in any position,
space/tab before `]` in old-style `$[i+=1 ]`, and trap
code-string shapes beyond the quoted assignment — unquoted
`f=${!d[++i]}`, leading-space, `:; f=...`,
`declare`/`export f=...`, `eval "${!d[++i]}"`, printf
format-built `printf -v t 'f="%s"' '${!d[++i]}'` and
explicit-index element `a=([0]='f=...')` — through those
channels) and the nameref assign-operator side
effect, through a subscript too (`declare -n r=u;
e="${r:=$c}"; eval "$u"`, `e="${r[0]:=$c}"`) included), an `IFS=`-prefixed
read and a function producer (`f(){ echo "$c"; }; e=$(f)`), leading-whitespace
glued code, direct-`eval` quoted-first glued code and
backtick-append eval-code building with the quote split
across appends, herestring
`read` and array-append split
included), `$(pwd)`; a
command past 64 KiB, or with command/process substitution
nested past 16 levels, is
refused fail-closed, bounding checker cost; likewise a
command whose producer-continuation readings pass the
64-reading bound (more than six producer-continuation
boundaries in one command) is refused fail-closed), and statically-known in-command `ln -s`:
`ln -s ~/.orion /tmp/l; cat
/tmp/l/config.json` is refused), except a symlink swapped
between check and exec (TOCTOU). The
sandbox was the only layer containing those three classes; with it
off, nothing else stops a shell command from reading
`~/.orion/config.json` (Telegram token, API keys), `~/.ssh`, or
`~/.gnupg`. An opted-out daemon therefore prints a LOUD startup
warning naming all three classes, and every unsandboxed `shell_exec`
is still logged per command. The limits are deliberate and
documented in `internal/security/security.go` — the fix is the
warning, not a wider denylist: re-enable the sandbox
(`sandbox.enabled=true`, remove `ORION_SANDBOX=off`) to close them.

The sandbox needs a host that lets it create Linux user namespaces:
it works when the agent runs as root, or on a host that allows
unprivileged user namespaces. A plain unprivileged user on a host
without that capability cannot run the sandbox at all — `shell_exec`
then refuses every command (fail-closed), and `orion config show`
reports `sandbox_probe: unavailable` with the reason. Orion probes
both namespace orderings at startup (user namespace created after
the `/proc` mount first, then at clone time) and uses whichever
works; if neither works the sandbox stays unavailable until the
host allows user namespaces (or the agent runs as root), and the
probe result is cached for the process lifetime, so a daemon restart
is needed to re-probe after fixing the host. See [SECURITY.md](SECURITY.md)
for the full reasoning and the fail-closed rules.

## MCP servers (confinement)

MCP servers configured in `<data_dir>/mcp.json` (e.g. `~/.orion/mcp.json`,
never read from the repo) run **confined by default**, under the same
sandbox `shell_exec` uses: new mount/PID/IPC/UTS namespaces, a
pivot_root into a chroot holding only `/usr` (read-only) and the
sandbox work dir, and the `orion-seccomp` filter. A sandboxed server
cannot read `~/.orion/config.json` (the provider keys, the Telegram
token), `~/.ssh`, or the home directory — `HOME` is `/work` and
`TMPDIR` is `/tmp` inside the sandbox, and its environment is
scrubbed like `shell_exec`'s. Confinement is fail-closed: when the
sandbox is unavailable, the server binary is not visible inside the
chroot, or the seccomp launcher is missing, the server is refused at
start — it never silently runs unsandboxed.

Consequences the operator must know:

- The server binary must live under `/usr` (or a path that resolves
  there, e.g. `/bin`, `/sbin` — the merged-`/usr` symlinks). A binary
  in `~/.local/bin`, `/opt`, or anywhere else is refused at start.
- MCP servers keep the host network namespace: they are network-class
  by design (the permission gate treats every `mcp__<server>__<tool>`
  as network, so it needs approval on Telegram), and API-backed
  servers cannot function without egress. The network does not help
  exfiltrate what the server cannot read — the config, keys, and home
  directory are outside the chroot.
- Opt-out is per server and explicit: `"sandbox": false` in `mcp.json`
  runs that server fully trusted, like a hook — it can read the
  agent's config and home directory. The daemon logs the opt-out on
  start.
- Per-server work dirs (Audit 6, F-A6-P2-14, fixed in rc11): each
  sandboxed MCP server gets its own work dir
  (`<data_dir>/sandbox-mcp-<name>/work`, i.e. its own `/work`) instead
  of sharing `shell_exec`'s `<data_dir>/sandbox/work`, so a server can
  no longer read files a shell turn left in `/work` or plant files a
  later shell turn might run. Do not leave secrets in a server's
  `/work`; see [SECURITY.md](SECURITY.md).

## Per-chat budget and USD cost

Each chat gets its own daily token budget, **unlimited by default**
(`per_chat_daily_token_budget` in `config.json`, 0 = unlimited — the
default; a finite cap of 1,000–10,000,000 tokens per UTC day is
opt-in, so one Telegram chat cannot spend the daemon's whole
allowance when a cap is set). A set budget is enforced in
`runChatTurn` (`internal/app`): a pre-flight check refuses a turn
whose projected input would exceed the remaining budget, a
mid-turn check aborts after a provider response that crosses it
(it reads the main agent's usage; subagent spend is charged at turn end by the sweep
— Audit 6, F-A6-P2-6), and the turn's spend is
recorded even when the turn fails (so an over-budget turn is logged,
and the *next* turn is the one refused). Spend is persisted to
`<data_dir>/budget.json`, so a daemon restart does not reset any
chat's daily total; yesterday's spend never counts against today.
A usage alert threshold (`daily_budget_alert_threshold_tokens` in
`config.json`, 0 = disabled, 1–10,000,000) notifies the owner once
per chat per day via Telegram when that chat's usage reaches it —
an absolute token count, so it works with an unlimited budget too,
where it watches usage that nothing refuses. The "alerted today"
flag is persisted in `budget.json` alongside the usage, so a
restart never re-alerts for the same day. Side-channel provider
calls (selector, extraction, auto-compact) and finished-but-unfetched
subagent tasks are charged to the owning
chat at turn end, so they count against the same budget. Metering of
`/compress` itself landed in rc11 (Audit 6, F-A6-1 — no production
caller passed the metering sink on the `/compress` path in rc10);
Audit 7 verified it live (the 218-token `/compress` summarisation
recorded in `budget.json`). The remaining gap — `/compress` is
metered but never refused at the daily limit (Audit 7, F-A7-1) —
is rc12 scope. See [SECURITY.md](SECURITY.md) for the enforcement
points and the known metering gaps.

The owner manages the limit from Telegram (owner-only): `/budget`
shows today's usage, the current limit (or unlimited), the alert
threshold and the UTC-midnight reset; `/budget <number>` sets the
daily per-chat limit (1,000–10,000,000, applied to every chat at
once, no restart); `/budget off` sets it back to unlimited. The
change persists to `per_chat_daily_token_budget` in `config.json`
(0600), so it survives restarts. (`/বাজেট` is the Bengali alias.)

`/usage` shows the chat's day: tokens today with the
prompt/completion/subagent split, the daily budget (limit,
remaining, UTC-midnight reset), and an **estimated USD cost**
(`internal/cost` — standard on-demand list prices, USD per 1M
tokens). At startup the daemon refreshes prices from OpenRouter's
public model catalog (the provider that exposes pricing; a free
keyless GET, off the turn path) and merges it over the dated
built-in table (v2026-11-19, effective 2026-11-19), which remains
the fallback for providers with no pricing endpoint and whenever
the fetch fails. The refresh runs only when openrouter/or-free is
actually in play (or-free default/fallback, or an openrouter API
key) — a local-only config never egresses for prices — and can be
disabled entirely with `"price_refresh": false` in `config.json`
(or `ORION_PRICE_REFRESH=off`). Staleness is judged per priced
bucket by its entry's own date: when a bucket's prices are more
than 14 days old, `/usage` warns and names the bucket and date —
a live refresh does not mask dated-only providers (DeepSeek,
Anthropic, OpenAI). The
figure is an estimate, labelled as such wherever it appears:
peak/off-peak rates, batch and enterprise rates are not reflected.
Each (provider, model) bucket is priced at its own model's rate, so
a morning on `deepseek-chat` is never repriced at an afternoon
switch to another model. A model with no price in the table reports
its cost as "unknown", never $0.

Token accounting charges **provider-reported usage** wherever the
provider reports it; the `CountTokens` heuristic is only the
fallback for a provider that reports no usage (and the footer then
marks the count `(est.)`). Every turn log line carries the source
plus a reconciliation — `source=provider|estimated|mixed
estimated=<heuristic total> delta=<provider − estimated>` — so how
far the heuristic would have been off is always visible.

## Sessions

Every conversation is kept as an append-only per-session JSONL
transcript — one file per session, never rewritten:

- Telegram: `<data_dir>/chats/<chatID>/sessions/<session-id>.jsonl`
- CLI: `<data_dir>/sessions/<session-id>.jsonl`

The live session id is recorded in `sessions/current.json` under
the same root. `/new` starts a fresh session (the old transcript
stays on disk); `/sessions` lists sessions and `/resume <id or
unique prefix>` resumes one, reloading its messages into the
working history. The CLI has the same operations:
`orion sessions` (list), `orion sessions resume <id>`,
`orion sessions new`. A chat created before transcripts existed
has its turns from the legacy `memory.json` imported once into
the transcript the first time it is opened — the JSON file itself
is never deleted or modified by the migration.

## CLI

| Command | What it does |
|---|---|
| `orion run "prompt"` | One agent run, print the reply |
| `orion chat` | Interactive CLI chat |
| `orion config show / set-provider / set-model` | Inspect and change config |
| `orion status` | Provider, tools, memory, skills, Telegram status |
| `orion tools` / `orion tools exec <name> '<json>'` | List / run a tool |
| `orion memory list/add/get/search` | Long-term facts |
| `orion skills` / `orion skills search <q>` | Loaded skills with source (`~/.orion/skills/*.md`; curated builtin defaults are seeded there on first run and never overwrite user edits or deletions) |
| `orion subagent run "brief"` | Run a brief as a managed child agent |
| `orion agents` | List subagent tasks with status, duration, tokens and result summary (same view as Telegram `/agents`) |
| `orion sessions` / `orion sessions list` | List CLI sessions (transcripts, newest first) |
| `orion sessions resume <id\|prefix>` | Resume a CLI session: its transcript becomes the working history |
| `orion sessions new` | Start a fresh CLI session (old transcript stays saved) |
| `orion review run [session]` | Background-review a session into pending proposals (opt-in, applies nothing) |
| `orion review list [--all]` | List review proposals (pending, or every status) |
| `orion review apply [--force] <id>` / `reject <id>` | Approve (creates the memory/feedback/skill; never overwrites an existing memory/skill — `--force` replaces a memory only) or reject a proposal |
| `orion telegram test/poll` | Verify token / start gateway (turn-only — no slash commands; see above) |
| `orion daemon` | Telegram polling daemon (turn-only — no slash commands; see above) |
| `oriond` | Telegram polling daemon with the full slash-command framework (22-command `/` menu) |
| `orion errors [--tail N] [--level error\|warn] [--component NAME] [--grep TEXT]` | Tail/filter the dedicated error log (`~/.orion/errors.log`: structured, secret-redacted, rotated 5 MiB × 4, on by default; opt out with `"error_log": {"disabled": true}`) |
| `orion stats failures [--log PATH]` | Failure baseline (M-G1): per-turn pass/fail + first-error category rates from the daemon log's turn records, error-log categories as a separate table; aggregate only, thin-data warning under 100 judged turns. Golden set: `make golden` (offline recorded turns, `testdata/golden/`) |
| `orion audit verify [--log PATH]` | Trust receipts (M-G5): recompute the HMAC hash chain of `~/.orion/audit.jsonl` and check the signed head checkpoint, read-only (safe while the daemon runs); reports entries checked and the first bad line/seq on tamper, deletion, reordering or truncation (incl. a partial last line); non-zero exit on failure; aggregate only |
| `orion audit approvals [--log PATH] [--limit N]` | Recent permission-gate decisions (time, chat, tool, decision, source — never arguments) from the verified audit log, newest last; decisions are recorded from this build onward |
| `orion version` | Print version |

## Tools (all wired into the agent)

`shell_exec` (denylist + timeout + 64KB cap; namespace/chroot
sandbox with seccomp filter by default — see [SECURITY.md](SECURITY.md)), `file_read`,
`file_write`, `file_edit`, `file_list`, `grep` (confined content
search — use instead of shell grep, which bypasses confinement),
`glob` (recursive glob patterns), `web_fetch`, `web_search`
(real DuckDuckGo search), `calculator` (full expression parser),
`datetime`, `process_list`, `skill` (invoke a skill from the user
data dir; lazy body load; allowed-tools enforced),
`ask_user_question` (ask the user a question mid-turn and wait for
the answer), `todo_write`
(session checklist), `task_create` / `task_get` / `task_list` /
`task_update` (durable planning tasks, per chat),
`enter_plan_mode` / `exit_plan_mode` (present a plan and work only
after the user approves it / clear a pending plan), `cron_schedule` /
`cron_once` / `cron_list` / `cron_cancel` / `cron_enable` (scheduled turns in
this chat: recurring 5-field cron expressions, UTC by default or in an
optional per-job IANA timezone stored with the job (DST-correct: a
spring-forward gap time fires at the first valid instant after the gap, a
fall-back overlap time fires once at its first occurrence; cron_list shows
the zone and next local time), plus one-shot
cron_once jobs at an absolute or relative future time that fire once — late
within a 1-hour grace window if the daemon was down, expiring after it — and
then disappear, with a persisted pre-run claim so a crash cannot double-fire;
cron_enable re-enables a disabled recurring job), `screenshot` (capture the
desktop and return the image to the model; read-only, no input;
refuses on sensitive windows and in unattended turns; backend chain
spectacle/grim/gnome-screenshot/scrot detected per session —
`docs/screenshot-wayland.md`), `ground` (ground the screen: numbered-marker
screenshot plus the exact name/role/bounding box of every interactive element; read-only; stale
snapshots are refused), `input` (move the cursor, click, type or press a key on the desktop; gated as
destructive; refuses on sensitive windows and in unattended turns), `image_generate`
(generate an image from a text prompt via the configured provider's
OpenAI-compatible `/images/generations` endpoint, saved under
`~/Pictures/orion-generated` for `MEDIA:` delivery; deferred and
approval-gated as a network tool; **off by default** — enabled only by an
image_generation config section naming a provider + image model, whose
base URL and API key are reused), `text_to_speech`
(convert text to spoken audio with a local synthesizer — Indic
Tiny TTS Bengali ONNX by default, ffmpeg's flite filter as the
fallback backend, or a configured command such as espeak-ng or
piper — saved as a WAV under `~/Music/orion-generated` for
`MEDIA:` delivery; deferred and approval-gated as a destructive
(exec + file write) tool; **off by default** — enabled only by
`"enabled": true` in the text_to_speech config section), `browser` (open a page in a
one-shot headless Chromium via CDP and return its title, visible
text and links — for JS-rendered pages web_fetch cannot read;
throwaway profile per call, fixed extraction script, SSRF guard
with per-request interception so loopback/private targets stay
unreachable; deferred and approval-gated as a destructive
(exec + network + JS) tool; **off by default** — enabled only by
a browser config section), `code_exec`
(run a python or javascript snippet inside the sandbox — always
sandboxed with no network and no unsandboxed fallback, whatever
the sandbox config says for the shell; host filesystem and
secrets unreachable, only a scratch work dir; returns exit code,
stdout and stderr; deferred and approval-gated as a destructive
tool; not config-gated — the approval gate and the forced
sandbox are the controls), `subagent_spawn`
(run a brief as a managed child agent), `subagent_list`, `subagent_result`,
`subagent_stop`, `tool_search` (its description catalogs the hidden
tools by name and purpose; searching one reveals it for the session — the
other tools are deferred, not absent). MCP servers configured in the data dir add
`mcp__<server>__<tool>` tools dynamically. Every tool result is capped at
`max_tool_result_bytes` (default 256 KiB) before it reaches the model;
see "Size caps" under [Configuration](#configuration).

## Safety

See [SECURITY.md](SECURITY.md). The short version: one canonical
token-based denylist (`internal/security.IsBlockedCommand`), secret
scanning/redaction, a SHA-256 hash-chained audit log, and a sandbox
for `shell_exec`, on by default (Linux namespaces + chroot), that confines
commands to a sandbox root even when the denylist cannot see what
interpreter code or a script file will do. Tests never execute
destructive commands — denylist tests call
`IsBlockedCommand` with strings only; sandbox escape tests target
files inside `t.TempDir()` only.

## Layout

See [ARCHITECTURE.md](ARCHITECTURE.md).

## License

MIT — see [LICENSE](LICENSE). The repository is public
(https://github.com/irfan420x/orion-agent); the MIT license permits
use, copying, modification, and distribution, including commercial
use, under its terms.
