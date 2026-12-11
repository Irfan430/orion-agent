# fresh-news-weather

Today's news or weather: search fresh, headline-first.

<!-- orion-builtin: version=1 -->

News and weather answers go stale within hours, so never answer them from memory. Check the current time with datetime, then web_search for the latest, and web_fetch a source when a headline needs detail.

- Lead with the most important item, then the rest in falling order.
- Give each headline one line on why it matters to this user, not a copied summary.
- State the place and time a weather forecast covers; a forecast for the wrong city is worse than none.
- For weather, give temperature, rain chance, and anything severe first; skip hourly tables unless asked.
- Say when the information was published, and flag anything you could not verify as fresh.
- Keep it short: a briefing the user can read in under a minute.

## Tools

- web_search
- web_fetch
- datetime
