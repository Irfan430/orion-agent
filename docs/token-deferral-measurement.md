# Token measurement: Dhaka weather question (2026-12-11)

Question: `আজ ঢাকার আবহাওয়া কেমন?` — same question on both runs.
Method: Orion's own `model.CountTokens` over the exact JSON the
provider sends, plus a recording provider wrapper on the laptop
(live run through the local or-free aggregator, scratch HOME, no
personality file, no skills, no permission gate — CLI-equivalent).
Provider-reported usage is ground truth; CountTokens is Orion's
conservative estimator and overcounts JSON (see calibration).

## Static per-call prompt (CountTokens, wire JSON)

| Component | Tokens |
|---|---|
| System prompt (built-in personality; no `personality.md` on the laptop) | 1,284 |
| User question | 15 |
| All tool definitions (see below) | 8,711 |
| Static total per call | 10,010 |

## Tool definitions (CountTokens, wire JSON, per tool)

DefaultRegistry (27 tools): 7,609. `skill` (late-registered): 379.
Subagent tools ×4 (late-registered by app.Build): 723.
Daemon total: **32 tools, 8,711 tokens**. (The "28 tools" audit
figure is DefaultRegistry + skill; it omits the subagent tools.)

| Tool | Tokens | Tool | Tokens |
|---|---|---|---|
| input | 767 | task_update | 245 |
| ground | 586 | cron_cancel | 219 |
| screenshot | 554 | cron_enable | 217 |
| ask_user_question | 427 | file_edit | 201 |
| web_fetch | 420 | web_search | 197 |
| enter_plan_mode | 418 | subagent_spawn | 309 |
| skill | 379 | datetime | 179 |
| cron_schedule | 374 | file_write | 164 |
| todo_write | 334 | shell_exec | 163 |
| glob | 322 | cron_list | 159 |
| task_create | 251 | calculator | 139 |
| file_read | 135 | task_get | 133 |
| file_list | 123 | exit_plan_mode | 119 |
| subagent_result | 184 | process_list | 72 |
| subagent_stop | 131 | | |

## Live per-call composition (BASE code, 32 defs, laptop)

| Call | System | Tools | History+user | Tool results | Provider prompt |
|---|---|---|---|---|---|
| 1 | 1,284 | 8,296* | 15 | 0 | 8,585 |
| 2 | 1,284 | 8,296* | 101 | 704 | 9,354 |
| 3 | 1,284 | 8,296* | 209 | 1,132 | 9,815 |
| 4 | 1,284 | 8,296* | 424 | 1,398 | 10,155 |
| 5 | 1,284 | 8,296* | 626 | 1,980 | 10,710 |

\* Tools column is the definitions as a JSON array (CountTokens);
the wire form (each wrapped in `{"type":"function",...}`) is 8,711.
Turn: **49,619 tokens, prompt 48,619, cached 44,740, 5 steps,
5 provider calls** (36.0s). An earlier 28-def run of the same
question measured 51,158 tokens / 5 steps — run-to-run variance
in fetched pages dominates the results portion; the static part
is the deterministic part.

## Decomposition (provider-reported)

- Prompt sum 48,619 over 5 calls. Static (call-1 prompt, no
  results yet) 8,585/call → ~42,925 (88%) is re-sent every call.
- Tool results + history growth: ~5,694 (12%).
- Tool definitions are ~87% of the static prompt (CountTokens
  share), i.e. ~77% of the whole prompt sum. Every extra step
  re-sends ~8.6k static tokens — steps, not results, are the cost.

## Calibration

CountTokens overcounts the provider's tokenizer on JSON:
call-1 static is 10,010 by CountTokens vs 8,585 provider-reported
(~15% high). Savings below are quoted in CountTokens and are
therefore upper bounds; provider-realised savings run ~15% lower.

## Deferral split (what this branch implements)

Core (sent every call, 15 tools): web_search, web_fetch,
file_read, file_write, file_edit, file_list, shell_exec,
calculator, datetime, skill, ask_user_question, grep, glob,
process_list, tool_search — 3,552 tokens (CountTokens; the
tool_search schema itself is 165). The system prompt grows by
65 tokens for the one-paragraph tool_search note (1,284 → 1,349).
Deferred (via tool_search, 18 tools): input, ground, screenshot,
enter_plan_mode, exit_plan_mode, cron_cancel, cron_enable,
cron_list, cron_schedule, task_create, task_get, task_list,
task_update, todo_write, subagent_spawn, subagent_list,
subagent_result, subagent_stop — 5,324 tokens.
Net saving per call: 10,010 → 4,916 static tokens (CountTokens),
i.e. **5,094/call (~51%)**, ~4,400/call provider-realised —
~22,000 prompt tokens over a 5-call turn (~40% of the prompt
sum). A turn that needs a deferred tool pays one tool_search
round-trip instead.
