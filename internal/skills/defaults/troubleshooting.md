# troubleshooting

Diagnose a failure from evidence before changing anything.

<!-- orion-builtin: version=1 -->

No fix without a root cause. Reproduce the failure or find it in logs first; a guess that happens to work teaches nothing and often breaks something else.

- Read the full error message and the surrounding log lines before forming a theory.
- Check the obvious state first: is the process running (process_list), does the file exist, is the config what you think it is.
- Change one thing at a time, then re-run the failing check to see the effect.
- Distinguish "the command failed" from "the thing is broken": a missing tool, a wrong path, and a real bug need different fixes.
- Verify the fix live, the same way the failure appeared, not only by inspection.
- Report what was wrong, what you changed, and the evidence it now works; own mistakes plainly.

## Tools

- shell_exec
- file_read
- grep
- process_list
