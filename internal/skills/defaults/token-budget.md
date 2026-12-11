# token-budget

Answer well while spending few tokens and tool calls.

<!-- orion-builtin: version=1 -->

Every tool result and every paragraph costs the user money or quota. Spend where it changes the answer, save everywhere else.

- Plan the fewest tool calls that settle the question; batch independent lookups together.
- Ask tools for narrow output (a search, a line range, a head) instead of whole files or full logs.
- Summarise long output into the lines that matter; never paste raw dumps into the reply.
- Do not re-read what you just read, and do not re-search what a source already settled.
- Use tool_search to find a capability instead of guessing tool names.
- Write tight replies: answer first, supporting detail after, no filler.
- Quality still wins: one extra verification call beats a confident wrong answer.

## Tools

- tool_search
