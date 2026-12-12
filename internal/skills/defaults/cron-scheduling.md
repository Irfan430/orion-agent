# cron-scheduling

Reminders, recurring jobs.

<!-- orion-builtin: version=5 -->

Use cron_schedule for recurring agent turns (5-field cron expression: minute hour day-of-month month day-of-week) and cron_once for a one-off reminder or turn at a single future time (`at` RFC3339 with offset, or `in` a duration like "2h30m"). When the user gives a local time, pass their IANA timezone (e.g. "Asia/Singapore") as `timezone` instead of converting by hand — the expression is then wall-clock time in that zone, DST-correctly, and cron_list shows the next local time. Without a timezone, times are UTC. Confirm the fire time back to the user in their local time. A cron_once job fires once and disappears; if the daemon is down it fires up to 1 hour late, then expires without running.

- Check cron_list before adding a job, so a repeated request does not create a duplicate.
- Write the job prompt so it stands alone: the scheduled turn runs unattended, with no memory of this conversation beyond what the prompt says.
- Keep unattended prompts safe: approval-needing tools are denied in scheduled/unattended turns (persisted always-allow rules are ignored too), so the prompt must only need safe tools — no destructive or credential-using actions.
- Report the job id and next run time after scheduling.
- Only when the user asks for a specific provider/model for the job, pass provider (and optionally model) to cron_schedule: the job is pinned to it (validated immediately, no fallback if it fails) and the chat's own model does not change. Never invent a provider/model the user did not name.
- To stop or pause a job, use cron_cancel or cron_enable with the id from cron_list; confirm which job you changed.

## Tools

- cron_schedule
- cron_once
- cron_list
- cron_cancel
- cron_enable
- datetime
