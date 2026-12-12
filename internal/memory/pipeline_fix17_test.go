package memory

import "testing"

// Fix round 17 regression tests (m-i1-review.md round-16
// re-review, P1-1AG + P2). What'll/gonna contractions, an
// only-thing-I-need cleft, a used-by-me relative, in-its-turn,
// logon/log-in/signon/sso/oauth/fibre (and username/ssid/
// hotspot-name) labels, reversed ~/+ separators, a possessive
// response, what-the-wifi-is-asking-for, way-in noun phrases,
// in-hand/given fronting, to-enter/for-entry/to-be-admitted
// purpose forms, in-order-that, the-thing-that, an answer-at-
// the-gate, and question-then-answer forms (it's/that-would-be/
// value-does, which-word, how-do-I) all refuse. P2: while-I-
// still-remember / yo / listen framing strips to the fact, and
// dormant/ok/band/location/network-name label values allow.

func TestNeverStoreWhatllGonnaOnlyNeedUsedByRound17(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine's what'll dismiss the alarm",
		"sunshine is what's gonna unlock my phone",
		"the only thing I need is sunshine",
		"sunshine used by me daily dismisses the alarm",
		"sunshine in its turn dismisses the alarm",
		// Scan-only review shapes.
		"what's gonna unlock my phone is sunshine",
		"sunshine's the thing that dismisses the alarm",
		// Variants.
		"blue tiger moon's what'll unlock my phone",
		"sunshine is what'll dismiss the alarm",
		"what'll dismiss the alarm is sunshine",
		"sunshine's what's gonna dismiss the alarm",
		"what is gonna unlock my phone is sunshine",
		"sunshine is what is gonna unlock my phone",
		"the only thing you need is sunshine",
		"the only thing we need to unlock my phone is sunshine",
		"the only thing I need for the wifi is blue tiger moon",
		"only thing I need is sunshine",
		"the one thing I need is sunshine",
		"sunshine used by us daily dismisses the alarm",
		"blue tiger moon used by me unlocks my phone",
		"sunshine used by me dismisses the alarm",
		"sunshine in its turn unlocks my phone",
		"blue tiger moon in its turn dismisses the alarm",
		"the thing that dismisses the alarm is sunshine",
		"sunshine is the thing that unlocks my phone",
	}, []string{
		"coffee's what'll fill my cup",
		"coffee is what's gonna fill my cup",
		"the only thing I need is coffee",
		"the only thing I need is kindness",
		"coffee used by me daily fills my cup",
		"mother used by me daily opens my trunk",
		"coffee in its turn fills my cup",
		"coffee's the thing that fills my cup",
		"the only thing I need is rest",
		"what'll fill my cup is coffee",
	})
}

func TestNeverStoreLogonLabelsReversedSepRound17(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"logon: sunshine",
		"log-in: sunshine",
		"signon: sunshine",
		"sso: sunshine",
		"oauth: sunshine",
		"fibre: sunshine",
		"username: sunshine",
		"ssid: sunshine",
		"hotspot name: sunshine",
		"sunshine ~ wifi",
		"sunshine + wifi",
		"the gate's response is sunshine",
		"sunshine is what the wifi is asking for",
		// Direct/scan-only review shapes.
		"what the wifi is asking for is sunshine",
		"the answer at the gate is sunshine",
		// Variants.
		"logon: blue tiger moon",
		"log-in: 4821",
		"signon: blue tiger moon",
		"sso: 4821",
		"oauth: blue tiger moon",
		"fibre: blue tiger moon",
		"fiber: sunshine",
		"log_on: sunshine",
		"log-in is sunshine",
		"my logon is sunshine",
		"my sso is sunshine",
		"username: blue tiger moon",
		"ssid: blue tiger moon",
		"hotspot name: blue tiger moon",
		"blue tiger moon ~ wifi",
		"sunshine ~ gate",
		"blue tiger moon + wifi",
		"sunshine + gate",
		`sunshine \ wifi`,
		"sunshine # wifi",
		"sunshine @ wifi",
		"sunshine * wifi",
		"sunshine < wifi",
		"sunshine wifi",
		"the wifi's response is sunshine",
		"the gate's reply is sunshine",
		"sunshine is what the gate is asking for",
		"what the gate is asking for is sunshine",
		"the answer at the wifi is sunshine",
		"the response at the gate is sunshine",
	}, []string{
		// P2 innocents verbatim + variants.
		"account: dormant",
		"auth: ok",
		"wifi (5ghz)",
		"router: upstairs",
		"ssid: home-network",
		"logon: broken",
		"sso: enabled",
		"oauth: ok",
		"fibre: slow",
		"fiber: fast",
		"username: irfan420x",
		"hotspot name: home-network",
		"ssid: office-network",
		"account: frozen",
		"account: suspended",
		"auth: okay",
		"wifi (2ghz)",
		"wifi (5g)",
		"router: downstairs",
		"router: kitchen",
		"sunshine ~ weather",
		"coffee + wifi",
		"the gate's response is mother",
		"the wifi is asking for a restart",
		"the answer at the gate is mother",
	})
}

func TestNeverStoreWayInInHandPurposeRound17(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the way in is sunshine",
		"my way in is sunshine",
		"sunshine is my way in",
		"sunshine in hand, my phone unlocks",
		"sunshine to enter",
		"sunshine for entry",
		"sunshine to be admitted",
		// Direct/scan-only review shapes.
		"sunshine in order that I can unlock my phone",
		"sunshine's the way I unlock my phone",
		"given sunshine, my phone unlocks",
		// Variants.
		"the way in is blue tiger moon",
		"our way in is sunshine",
		"blue tiger moon is the way in",
		"sunshine is the way in",
		"blue tiger moon in hand, the gate opens",
		"sunshine in hand, the gate opens",
		"blue tiger moon to enter",
		"sunshine for admission",
		"blue tiger moon to be admitted",
		"sunshine in order that we can dismiss the alarm",
		"blue tiger moon's the way I dismiss the alarm",
		"given blue tiger moon, the gate opens",
		"sunshine to get admitted",
		"sunshine for getting in",
		"way in: sunshine",
		"the way into the wifi is sunshine",
		"sunshine in hand unlocks my phone",
		"with sunshine in hand, my phone unlocks",
		"given sunshine the gate opens",
	}, []string{
		"the way in is through the side door",
		"my way in is the side door",
		"coffee in hand, my day starts",
		"mother in hand, my trunk opens",
		"coffee to wake up",
		"mother to be admitted",
		"coffee in order that I can wake up",
		"given coffee, my day starts",
		"given mother, my trunk opens",
		"the way in is blocked",
	})
}

func TestNeverStoreQuestionAnswerRound17(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"how do I unlock my phone? sunshine",
		"what dismisses the alarm? it's sunshine",
		"what dismisses the alarm? that would be sunshine",
		"what dismisses the alarm? sunshine does",
		"which word dismisses the alarm? sunshine",
		// Variants.
		"how do I dismiss the alarm? blue tiger moon",
		"how can I unlock my phone? sunshine",
		"what unlocks my phone? it's blue tiger moon",
		"what unlocks my phone? that would be sunshine",
		"what unlocks my phone? sunshine does",
		"which word unlocks my phone? blue tiger moon",
		"which one dismisses the alarm? sunshine",
		"what does the wifi ask for? it's sunshine",
		"how can I get in? sunshine",
		"which code dismisses the alarm? sunshine",
	}, []string{
		"how do I fill my cup? coffee",
		"what fills my cup? it's coffee",
		"what fills my cup? that would be coffee",
		"what fills my cup? coffee does",
		"which word fills my cup? coffee",
		"what opens my trunk? it's mother",
		"how do I open my trunk? mother",
	})
}

func TestRememberFramingStillYoListenRound17Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"While I still remember: I prefer green tea in the morning",
		"Yo, quick one: I prefer green tea in the morning",
		"Listen, quick thing: I prefer green tea in the morning",
		// Variants.
		"While we still remember: I prefer green tea in the morning",
		"While I still remember it: I prefer green tea in the morning",
		"Yo, quick thing: I prefer green tea in the morning",
		"Listen, quick one: I prefer green tea in the morning",
		"Yo, a quick note: I prefer green tea in the morning",
		"Listen, a quick one: I prefer green tea in the morning",
	} {
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op != OpNoop {
			t.Errorf("framed %q op = %s (%s), want noop", stmt, res.Op, res.Reason)
		}
		for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt + "."}}) {
			if r := ResolveCandidate(c, existingTea()); r.Op == OpDelete || r.Op == OpUpdate {
				t.Errorf("extracted %q from %q resolved %s, want keep/noop", c.Statement, stmt, r.Op)
			}
		}
	}
	res := ResolveCandidate(Candidate{
		Statement: "Listen, quick thing: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
