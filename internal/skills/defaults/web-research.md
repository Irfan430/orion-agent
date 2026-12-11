# web-research

Research a topic on the web and answer with sources.

<!-- orion-builtin: version=1 -->

Search before answering anything that can change: prices, news, versions, rules, availability. Use web_search to find candidates, then web_fetch the pages that matter instead of trusting snippets.

- Prefer primary sources (official docs, the seller, the agency) over aggregators and reposts.
- Check the date on every page; say plainly when a source is old or undated.
- Cross-check a surprising claim against a second independent source before repeating it.
- Cite sources as links next to the claims they support. Never invent a link, price, or quote.
- Separate what sources say from your own inference, and label the inference.
- Stop when the question is answered; more searching after that only spends tokens.
- If sources disagree, report the disagreement instead of picking one silently.

## Tools

- web_search
- web_fetch
- datetime
