# cron-scheduling

Schedule, list and cancel reminders and recurring jobs.

<!-- orion-builtin: version=1 -->

Use cron_schedule for reminders and recurring agent turns. Its schedule is a 5-field cron expression (minute hour day-of-month month day-of-week) in UTC — convert the user's local time to UTC first, and confirm both times back to the user.

- Check cron_list before adding a job, so a repeated request does not create a duplicate.
- Write the job prompt so it stands alone: the scheduled turn runs unattended, with no memory of this conversation beyond what the prompt says.
- Keep unattended prompts safe: no destructive or credential-using actions, since approvals do not apply to scheduled turns.
- Report the job id and next run time after scheduling.
- To stop or pause a job, use cron_cancel or cron_enable with the id from cron_list; confirm which job you changed.
- A one-off reminder still needs a schedule; pick the exact minute and cancel after it fires if the user asks.

## Tools

- cron_schedule
- cron_list
- cron_cancel
- cron_enable
- datetime
