package core

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Per-turn web_fetch budget (P2-9, M-C8). Steps are the cost
// driver: every extra step re-sends the whole static prompt, and
// the measured Dhaka weather turn spent 6 steps (1 search + 4
// fetches, then the answer) where the search snippets already
// answered the question. The system prompt now tells the model to
// answer from snippets when they suffice; this budget is the
// mechanical backstop for when it fetches anyway.
//
// Two allowances, chosen from that evidence:
//   - After a web_search that returned usable results, at most
//     maxFollowUpFetchesPerTurn page fetches: one to read the best
//     source, one more if the first fails or contradicts the
//     snippets. A simple current-information question then costs
//     at most search + 2 fetches + answer, and normally (guidance
//     followed) search + answer.
//   - With no usable search this turn (the user gave the pages, or
//     search found nothing), maxDirectFetchesPerTurn fetches:
//     explicit multi-page reading keeps working, bounded only
//     against a runaway loop.
//
// Batching does not bypass the cap (M-H3): fetches in the same
// parallel wave as a web_search are decided under the follow-up
// allowance, exactly as if the search had run in an earlier step
// (see executeToolWave in parallel_tools.go).
//
// The budget is per turn and resets next turn, so a larger
// research task is chunked — the model answers with what it has
// and the user can say "continue" for a fresh allowance — never
// errored. Paging a stored fetch (fetch_id + offset) is exempt:
// it reads a page already fetched, with no network call. Each
// subagent child runs its own turn with its own budget.
const (
	maxFollowUpFetchesPerTurn = 2
	maxDirectFetchesPerTurn   = 6
)

// isPagingFetch reports whether a web_fetch call pages a stored
// fetch (fetch_id set) rather than fetching a new URL. Unparseable
// arguments are not paging: the call goes to the tool, which
// reports the argument error exactly as before.
func isPagingFetch(arguments string) bool {
	var args struct {
		FetchID string `json:"fetch_id"`
	}
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return false
	}
	return strings.TrimSpace(args.FetchID) != ""
}

// searchResultUsable reports whether a web_search result carries
// actual results (the render header), as opposed to the
// no-results, bot-challenge, or error shapes — only a usable
// search tightens the fetch budget.
func searchResultUsable(result string) bool {
	return strings.Contains(result, "Search results for ")
}

// fetchBudgetResult is the graceful tool result a fetch attempt
// over budget receives. It is deliberately NOT an "Error:" result:
// the system prompt tells the model to retry technical failures
// another way, and a budget refusal retried via shell_exec/curl
// would defeat the cap. It tells the model to answer now from
// what it already has and how a larger task continues.
func fetchBudgetResult(fetches int, afterSearch bool) string {
	why := "this turn's page-fetch budget is used up"
	if afterSearch {
		why = "the search results and the pages already fetched this turn should answer the question"
	}
	return fmt.Sprintf("[fetch budget reached: %d web_fetch calls already made this turn and %s. "+
		"Do not fetch more pages this turn, and do not use another tool to fetch instead. "+
		"Answer now from the search results and pages you already have. "+
		"If the user asked for more pages or more depth than this covers, say plainly what remains uncovered and that they can ask you to continue — a new turn gets a fresh fetch budget.]",
		fetches, why)
}
