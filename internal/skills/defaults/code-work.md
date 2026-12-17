# code-work

Read/test/verify code.

<!-- orion-builtin: version=4 -->

Understand the existing code before changing it: grep for the relevant symbols, read the surrounding code and its tests, and match the project's style.

- For a bug, reproduce it with a failing test or command before fixing; for a feature, write the test first when the project has tests.
- Make the smallest change that solves the problem; do not refactor unrelated code in the same pass.
- Run the relevant tests with shell_exec after the change, and the wider suite when the change touches shared code.
- grep and glob are hidden tools: reveal each with tool_search before its first use in a session.
- Report exact results: test counts, pass/fail, and any failure you could not fix, with its output.
- Never claim a fix works from reading the diff alone when a live check is possible.
- Keep secrets, tokens, and personal data out of code, commits, and replies.

## Tools

- file_read
- file_edit
- file_write
- grep
- glob
- shell_exec
- tool_search
