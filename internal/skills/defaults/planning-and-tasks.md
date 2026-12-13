# planning-and-tasks

Plan/track multi-step.

<!-- orion-builtin: version=3 -->

For work with more than a couple of steps, write the plan down with todo_write or task_create before starting, then update it as steps complete so progress is visible and nothing is silently dropped.

- Break the goal into steps that each end in something checkable.
- Do the step that unblocks the most others first; surface risks and unknowns early.
- Ask the user with ask_user_question (a hidden tool: reveal it with tool_search first if it is not listed) only when a decision is truly theirs and cannot be inferred (Telegram chat only — it errors in the CLI); otherwise decide and state the decision.
- Mark a step done only when its check actually passed, not when the attempt finished.
- If a step fails or the plan changes, update the list and say why.
- Finish with a short summary: what was done, what was verified, what remains.

## Tools

- todo_write
- task_create
- task_list
- task_update
- ask_user_question
- tool_search
