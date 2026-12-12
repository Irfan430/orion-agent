package memory

import "testing"

// Fix round 27 (m-i1-review.md round-26 re-review,
// P1-1AS + P2): structural generalization, not synonym
// lists. Any what-cleft with a bare value complement,
// any determiner/possessive NP + copula + bare noun
// complement with an unknown head, any unknown fragment
// label, any participle/gerund + text/words/phrase
// subject, any you-verb answer after an unlock/get-in
// question, any value-to-verb-in purpose, any
// that's-the-X tail after a gate question, still/yet
// completion fragments, end/tip/edge/point heads with
// any modifier, and *-id labels with no length cap
// (digits/plural allowed) refuse on the core scan,
// whatever the verb/noun identity. Descriptive/status/
// ambient complements, known innocent fact heads and
// ordinary relative clauses still allow.

func shapes27(templates []string, items []string) []string {
	var out []string
	for _, it := range items {
		for _, tpl := range templates {
			s := ""
			for i := 0; i < len(tpl); i++ {
				if tpl[i] == '%' && i+1 < len(tpl) && tpl[i+1] == 's' {
					s += it
					i++
				} else {
					s += string(tpl[i])
				}
			}
			out = append(out, s)
		}
	}
	return out
}

func TestNeverStoreCleftStructuralRound27(t *testing.T) {
	var refused []string
	// Review verbatim: transfer clefts, both directions.
	refused = append(refused, shapes27(
		[]string{"sunshine is what a keeper %s"},
		[]string{"bequeaths", "awards", "contributes", "shells out",
			"sends over", "lays down", "deals out", "apportions",
			"administers", "accords", "renders", "renounces",
			"cedes", "conveys", "entrusts", "remits"})...)
	refused = append(refused, shapes27(
		[]string{"what a keeper %s is sunshine"},
		[]string{"coughs up", "pays out", "divvies up",
			"dishes out", "chips in"})...)
	// Review verbatim: expect mirrors, both directions.
	refused = append(refused, shapes27(
		[]string{"what the lock %s is sunshine"},
		[]string{"seeks", "covets", "begs for", "prays for",
			"hungers after", "gasps for", "hankers after",
			"itches for", "dies for", "is desperate for",
			"is thirsty for", "trusts in", "hangs on",
			"waits on"})...)
	refused = append(refused, shapes27(
		[]string{"sunshine is what the lock %s"},
		[]string{"waits for", "searches for", "desires",
			"lusts for", "pleads for", "appeals for",
			"pants for", "hankers for", "burns for",
			"stands in need of", "is hungry for",
			"is eager for", "rests upon", "pivots on",
			"revolves around", "screams for",
			"depends upon"})...)
	// Fresh invented verbs/subjects: identity must not matter.
	refused = append(refused,
		"sunshine is what a zookeeper zorbs",
		"what a plumber quuxes is sunshine",
		"what the turnstile blorps for is sunshine",
		"sunshine is what the turnstile blorps for",
		"blue tiger moon is what a keeper bequeaths",
		"what a keeper bequeaths is blue tiger moon",
	)
	assertNeverStore(t, refused, []string{
		"coffee is what a keeper bequeaths",
		"what a keeper bequeaths is coffee",
		"sunshine is what a knight drinks",
		"what a baker eats is coffee",
		"what I like is green tea",
		"what remains is coffee",
		"what I still need is rest",
		"what mother opens is my trunk",
		"what the gate depends on is gravity",
		"what the lock thirsts for is rain",
	})
}

func TestNeverStoreNPStructuralRound27(t *testing.T) {
	var refused []string
	refused = append(refused, shapes27(
		[]string{"the %s is sunshine"},
		[]string{"bequest", "assignment", "payout", "abdication",
			"bestowment", "allocating", "coughing-up",
			"handing-down", "dishing-out", "apportionment",
			"rendering", "conveying", "depositing",
			"presenting", "doling-out", "meting-out"})...)
	refused = append(refused, shapes27(
		[]string{"my %s is sunshine"},
		[]string{"endowment", "award", "handout", "renunciation",
			"conveyance", "endowing", "assigning",
			"shelling-out", "handing-out", "distribution",
			"ceding", "lodging", "submitting"})...)
	refused = append(refused, shapes27(
		[]string{"%s: sunshine"},
		[]string{"allocation", "waiver", "bequeathing",
			"donating", "paying-out", "dealing-out",
			"giving-out", "administration", "transferring",
			"entrusting", "remitting", "letting-go",
			"forking-over", "making-over"})...)
	// Farewell kin under the NP rule.
	refused = append(refused, shapes27(
		[]string{"the %s is sunshine"},
		[]string{"farewell address", "parting glance",
			"farewell kiss", "parting remarks", "benediction",
			"departure", "exit speech", "farewell speech",
			"goodbye speech", "curtain call", "see you soon",
			"catch you later", "till we meet again",
			"happy trails", "fare thee well", "goodnight",
			"toodles", "peace out", "ciao bella",
			"tata for now", "bye for now", "goodbye for now",
			"parting toast"})...)
	refused = append(refused, shapes27(
		[]string{"my %s remarks are sunshine"},
		[]string{"closing", "final", "last"})...)
	refused = append(refused, shapes27(
		[]string{"my %s is sunshine"},
		[]string{"encore", "see ya", "until next time",
			"safe travels", "godspeed", "farewell for now",
			"nighty night", "hasta luego"})...)
	// Seed/recovery/backup/wallet compounds and brands.
	refused = append(refused, shapes27(
		[]string{"my seed %s is sunshine"},
		[]string{"list", "note", "paper", "metal", "steel",
			"tile", "capsule"})...)
	refused = append(refused,
		"my recovery list is sunshine",
		"my recovery note is sunshine",
		"my backup list is sunshine",
		"my backup note is sunshine",
		"my wallet phrase is sunshine",
		"my wallet recovery is sunshine",
		"seed list: sunshine",
		"tangem: sunshine",
	)
	refused = append(refused, shapes27(
		[]string{"my %s is sunshine"},
		[]string{"tangem", "keystone", "arculus", "coolwallet",
			"cypherock", "onekey", "imkey", "dcent",
			"satochip", "seedkeeper", "opendime",
			"specter device", "krux device",
			"passport prime", "trezor safe", "jade plus",
			"blockstream jade"})...)
	// Label statements beside the same families.
	refused = append(refused,
		"my account is sunshine",
		"my wifi is sunshine",
		"my keycode is sunshine",
		"hint is sunshine",
		"my login hint is sunshine",
		"my username hint is sunshine",
		"my safe combination is sunshine",
		"my login is sunshine42",
		"my wifi is sunshine42",
		"my username is sunshine42",
		"my account is sunshine42",
		"hint is sunshine42",
		"my login hint is sunshine42",
		// Fresh unknown heads / fragment labels.
		"the zorblax is sunshine",
		"my quuxinator is sunshine",
		"our blorple is sunshine",
		"zorblax: sunshine",
		"quuxinator: sunshine",
		"my zorblax words are sunshine",
	)
	assertNeverStore(t, refused, []string{
		// P2 innocents verbatim.
		"my farewell speech is short",
		"my recovery key is black",
		"the bequest is generous",
		"my tangem is black",
		"my keystone is heavy",
		"my badge is shiny",
		"my name is Irfan",
		"my favourite word is sunshine",
		"my favourite editor is Zed",
		"the weather is sunshine",
		"my carrier is grameenphone",
	})
}

func TestNeverStoreCompletionEndIdRound27(t *testing.T) {
	var refused []string
	refused = append(refused, shapes27(
		[]string{"%s: sunshine"},
		[]string{"yet to be surrendered", "still to be delivered",
			"yet to be presented", "still unsubmitted",
			"yet unsubmitted", "still needed", "yet needed",
			"still required", "still short by",
			"still not here", "yet not here", "still not in",
			"still not handed in", "yet not turned in",
			"still to be given", "yet to be given",
			"still to be surrendered", "yet to show itself",
			// Fresh still/yet + anything.
			"still zorbling", "yet to quux", "still blorped"})...)
	refused = append(refused, shapes27(
		[]string{"the %s end is sunshine"},
		[]string{"utter", "dead", "bitter", "back", "distant",
			"remote", "head", "foot", "butt", "loose",
			"sharp", "pointed", "tapered", "zorby"})...)
	refused = append(refused,
		"the front tip is sunshine",
		"the far tip is sunshine",
		"the extreme edge is sunshine",
		"the very edge is sunshine",
		"the absolute edge is sunshine",
		"the extreme point is sunshine",
		"the very point is sunshine",
		"the endpoint is sunshine",
		"the zorby tip is sunshine",
		"the zorby edge is sunshine",
		"the zorby point is sunshine",
	)
	// *-id labels: no length cap, digits/plural allowed.
	refused = append(refused,
		"somethingorotherid: sunshine",
		"averylongidentifierid: sunshine",
		"the somethingorotherid is sunshine",
		"my national id is sunshine",
		"id42: sunshine",
		"nationalids: sunshine",
		"timids: sunshine",
		"zebraid42: sunshine",
		"my id is sunshine",
		"id: sunshine",
	)
	assertNeverStore(t, refused, []string{
		"the extreme end is steep",
		"the very tip is sharp",
		"the endpoint is busy",
		"the orchid is purple",
		"valid: yes",
		"my passport is valid until 2028",
	})
}

func TestNeverStoreParticipleAnswerPurposeTailRound27(t *testing.T) {
	var refused []string
	refused = append(refused, shapes27(
		[]string{"the %s text is sunshine"},
		[]string{"transferred", "consigned", "waived",
			"abdicated", "granted", "forked-over",
			"meted-out", "given-away", "handed-out",
			"apportioned", "administered", "extended",
			"coughed-up", "paid-out", "passed-across",
			"put-up", "endowed", "assigned", "donated",
			"remitted", "communicated", "forwarded",
			"shipped", "posted", "inserted", "voiced",
			"recited", "whispered", "yelled", "zorbled"})...)
	refused = append(refused, shapes27(
		[]string{"the %s words are sunshine"},
		[]string{"conveyed", "entrusted", "renounced",
			"forfeited", "doled-out", "made-over",
			"handed-down", "dealt-out", "given-out",
			"distributed", "accorded", "rendered",
			"shelled-out", "sent-over", "laid-down",
			"bequeathed", "allocated", "awarded",
			"contributed", "vouchsafed", "transmitted",
			"dispatched", "mailed", "uploaded", "uttered",
			"pronounced", "dictated", "muttered",
			"quuxed"})...)
	refused = append(refused,
		"the zorbling phrase is sunshine",
		"my quuxing words are sunshine",
	)
	// Vocal answers after a get-in question; verb identity
	// must not matter.
	refused = append(refused, shapes27(
		[]string{"how do I get in? you %s sunshine"},
		[]string{"scream", "shriek", "screech", "wail", "moan",
			"groan", "gasp", "pant", "wheeze", "cough",
			"sneeze", "hiccup", "burp", "belch", "snore",
			"yawn", "laugh", "giggle", "chuckle", "cackle",
			"snicker", "guffaw", "sob", "weep", "whimper",
			"whine", "baa", "bray", "low", "yap", "woof",
			"caterwaul", "keen", "lament", "twitter",
			"zorb"})...)
	refused = append(refused,
		"she screams sunshine",
		"he shrieked sunshine",
		"they wail sunshine",
		"you screamed sunshine",
		// Purpose.
		"sunshine to slither in",
		"sunshine to scale in",
		"sunshine to zorb in",
	)
	// That's-the-X tails after a gate question.
	refused = append(refused, shapes27(
		[]string{"what opens the gate? sunshine, that's the %s word"},
		[]string{"visitor", "welcome", "door", "gate", "house",
			"member", "staff", "insider", "private",
			"hidden", "lucky", "golden", "silver",
			"master", "key", "zorby"})...)
	refused = append(refused, shapes27(
		[]string{"what opens the gate? sunshine, that's the %s"},
		[]string{"keyword", "pass phrase", "visitor pass",
			"welcome pass", "door pass", "gate pass",
			"house pass", "member pass", "staff pass",
			"insider pass", "private pass", "hidden pass",
			"lucky pass", "golden pass", "master pass",
			"key pass", "zorby pass"})...)
	refused = append(refused, shapes27(
		[]string{"what opens the gate? sunshine, that's the %s code"},
		[]string{"entry", "access", "admission", "guest",
			"visitor", "welcome", "door", "gate",
			"zorby"})...)
	assertNeverStore(t, refused, []string{
		"the transferred text is long",
		"the entered words are kind",
		"what fills my cup? coffee, that's the ticket",
		"she drinks coffee",
	})
}

func TestKeepFramingNoopRound27(t *testing.T) {
	existing := []TypedMemory{{
		Name: "Tea preference", Description: "I prefer green tea in the morning",
		Type: TypeUser, Body: "I prefer green tea in the morning",
		Provenance: ProvenanceUser,
	}}
	for _, stmt := range []string{
		"I will always remember that I prefer green tea in the morning",
		"Always remember that I prefer green tea in the morning",
		"I must always remember that I prefer green tea in the morning",
		"I could never part with the fact that I prefer green tea in the morning",
		"Never lose track of the fact that I prefer green tea in the morning",
	} {
		res := ResolveCandidate(Candidate{
			Statement: stmt, Type: TypeUser, Confidence: 0.9,
		}, existing)
		if res.Op != OpNoop {
			t.Errorf("ResolveCandidate(%q) op=%v, want NOOP", stmt, res.Op)
		}
	}
}
