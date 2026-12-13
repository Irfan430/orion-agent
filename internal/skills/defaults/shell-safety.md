# shell-safety

Safe shell use.

<!-- orion-builtin: version=3 -->

Use shell_exec for real system work, and read the full error output when a command fails instead of retrying blindly.

- Prefer read-only inspection first (list, status, version) before any command that changes state.
- Never run broad destructive commands: no recursive deletes on wide paths, no disk formatting, no killing processes you did not start.
- Quote paths, and check a path exists before deleting, moving, or overwriting anything under it.
- Keep command output short: pipe through head or grep so results stay readable and cheap.
- A long-running command belongs in the background; check it with process_list (a hidden tool: reveal it with tool_search first if it is not listed) instead of blocking.
- Never print secrets from config or credential files into the reply or logs.
- After a change, verify the result with a fresh check and report what you actually saw.
