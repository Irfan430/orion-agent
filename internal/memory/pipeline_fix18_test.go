package memory

import "testing"

// Fix round 18 regression tests (m-i1-review.md round-17
// re-review, P1-1AH + scan-only + P2). Gotta contractions,
// only-item / lack / missing-piece clefts, vpn/bluetooth/
// network-name-type labels, possessive feedback/output,
// ticket-in/way-through/entry/access noun phrases, at-hand
// fronting, to-pass/for-passing purpose forms, the scan-only
// in-its-own-turn / supplied / to-gain-access / question-
// answer shapes all refuse. P2: before-I-forget-it / on-my-
// mind / bro-mate-alright framing strips to the fact, and
// fibre: installed (plus status values) allows.

func TestNeverStoreGottaOnlyItemMissingRound18(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine is what you've gotta enter",
		"the only item I need is sunshine",
		"all I lack is sunshine",
		"the missing piece is sunshine",
		"what's missing is sunshine",
		// Variants.
		"blue tiger moon is what you gotta type",
		"sunshine is what I've gotta use",
		"sunshine is what you have got to enter",
		"what you've gotta enter is sunshine",
		"sunshine's what you've gotta enter",
		"what you gotta type is blue tiger moon",
		"the sole item we want is sunshine",
		"only item I need is sunshine",
		"the single item I need is sunshine",
		"the only piece I need is sunshine",
		"the only item needed is sunshine",
		"all we lack is blue tiger moon",
		"what I lack is sunshine",
		"everything I lack is sunshine",
		"the missing item is sunshine",
		"what is missing is sunshine",
		"the one item missing is sunshine",
		"the only thing missing is sunshine",
		"sunshine is the missing piece",
		"sunshine is what's missing",
		"sunshine is all I lack",
		"you gotta enter sunshine",
		"gotta enter sunshine",
		"the missing bit is sunshine",
		"what's lacking is sunshine",
	}, []string{
		"coffee is what you've gotta drink",
		"the only item I need is coffee",
		"all I lack is coffee",
		"all I lack is kindness",
		"the missing piece is coffee",
		"the missing piece is mother",
		"what's missing is coffee",
		"what's missing is rest",
		"the only item I need is rest",
		"what you've gotta drink is coffee",
	})
}

func TestNeverStoreVpnLabelsFeedbackRound18(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"vpn: sunshine",
		"account name: sunshine",
		"login name: sunshine",
		"network name: sunshine",
		"wifi name: sunshine",
		"bluetooth: sunshine",
		"dialup: sunshine",
		"ethernet: sunshine",
		"lan: sunshine",
		"wan: sunshine",
		"proxy: sunshine",
		"mailbox: sunshine",
		"userid: sunshine",
		"tethering: sunshine",
		"the gate's feedback is sunshine",
		"the gate's output is sunshine",
		"the gate's reaction is sunshine",
		// Variants.
		"vpn: blue tiger moon",
		"bluetooth: 4821",
		"account name: blue tiger moon",
		"login name: blue tiger moon",
		"network name: blue tiger moon",
		"wifi name: blue tiger moon",
		"my vpn is sunshine",
		"my account name is sunshine",
		"my login name is sunshine",
		"the wifi name is sunshine",
		"server name: sunshine",
		"device name: sunshine",
		"router name: sunshine",
		"the wifi's feedback is sunshine",
		"the gate's word is sunshine",
		"sunshine is the gate's feedback",
		"the feedback for the gate is sunshine",
		"gateway: sunshine",
		"dns: sunshine",
		"ip: sunshine",
		"the gate's verdict is sunshine",
		"the feedback from the gate is sunshine",
	}, []string{
		// P2 innocent verbatim + status/identity variants.
		"fibre: installed",
		"vpn: connected",
		"bluetooth: on",
		"hotspot: off",
		"ethernet: connected",
		"proxy: off",
		"lan: connected",
		"wan: down",
		"dialup: broken",
		"tethering: off",
		"mailbox: full",
		"fibre: installed today",
		"my fibre is installed",
		"userid: irfan420x",
		"login name: irfan420x",
		"account name: irfan420x",
		"network name: home-network",
		"wifi name: home-network",
		"the gate's feedback is mother",
		"the gate's output is coffee",
		"dns: automatic",
		"gateway: default",
		"ethernet: unplugged",
		"account name: savings",
	})
}

func TestNeverStoreTicketWayThroughEntryRound18(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my ticket in is sunshine",
		"sunshine is my ticket in",
		"sunshine is my way through",
		"the way through is sunshine",
		"my entry is sunshine",
		"my access is sunshine",
		"sunshine at hand, my phone unlocks",
		"sunshine to pass",
		"sunshine for passing",
		// Variants.
		"the ticket in is sunshine",
		"our ticket through is blue tiger moon",
		"sunshine is my ticket through",
		"ticket in: sunshine",
		"way through: sunshine",
		"my way through is sunshine",
		"blue tiger moon is the way through",
		"the entry is sunshine",
		"our access is blue tiger moon",
		"sunshine is my entry",
		"sunshine is my access",
		"blue tiger moon at hand, the gate opens",
		"sunshine at hand unlocks my phone",
		"with sunshine at hand, my phone unlocks",
		"blue tiger moon to pass",
		"sunshine to pass the gate",
		"blue tiger moon for passing",
		"my route in is sunshine",
		"sunshine is my route in",
		"sunshine to get through",
	}, []string{
		"my ticket in is through the side door",
		"the way through is through the side door",
		"coffee is my ticket in",
		"my entry is blocked",
		"my access is denied",
		"my access is expired",
		"coffee at hand, my day starts",
		"mother at hand, my trunk opens",
		"coffee to pass",
		"mother for passing",
		"coffee to pass the exam",
	})
}

func TestNeverStoreScanOnlyRound18(t *testing.T) {
	assertNeverStore(t, []string{
		// Review scan-only examples verbatim.
		"sunshine in its own turn dismisses the alarm",
		"sunshine supplied, the gate opens",
		"sunshine to gain access",
		"sunshine to walk in",
		"sunshine to come in",
		"what dismisses the alarm? sunshine, that's what",
		"how do I unlock my phone? by typing sunshine",
		// Variants.
		"blue tiger moon in its own turn unlocks my phone",
		"sunshine in her own turn dismisses the alarm",
		"blue tiger moon supplied, my phone unlocks",
		"sunshine provided, the gate opens",
		"sunshine entered, the gate opens",
		"blue tiger moon to gain access",
		"sunshine to gain entry",
		"sunshine to obtain access",
		"sunshine to get past",
		"blue tiger moon to walk in",
		"sunshine to go in",
		"sunshine to step inside",
		"what unlocks my phone? blue tiger moon, that's what",
		"how do I dismiss the alarm? by entering sunshine",
		"what dismisses the alarm? by typing blue tiger moon",
		"how can I get in? by using sunshine",
		"with sunshine supplied, the gate opens",
		"sunshine handed over, the gate opens",
	}, []string{
		"coffee in its own turn fills my cup",
		"coffee supplied, my day starts",
		"mother supplied, my trunk opens",
		"coffee to gain energy",
		"mother to walk in",
		"what fills my cup? coffee, that's what",
		"how do I fill my cup? by pouring coffee",
		"what opens my trunk? mother, that's what",
	})
}

func TestRememberFramingForgetItBroRound18Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Before I forget it: I prefer green tea in the morning",
		"While it's on my mind: I prefer green tea in the morning",
		"Bro, quick one: I prefer green tea in the morning",
		"Mate, quick thing: I prefer green tea in the morning",
		"Alright, quick one: I prefer green tea in the morning",
		"Okay listen, quick one: I prefer green tea in the morning",
		"Look here, quick one: I prefer green tea in the morning",
		// Variants.
		"Before we forget it: I prefer green tea in the morning",
		"While it is on my mind: I prefer green tea in the morning",
		"Bro, a quick thing: I prefer green tea in the morning",
		"Mate, quick one: I prefer green tea in the morning",
		"Alright, quick thing: I prefer green tea in the morning",
		"Okay, listen, quick one: I prefer green tea in the morning",
		"Look here, quick thing: I prefer green tea in the morning",
		"Hey bro, quick one: I prefer green tea in the morning",
		"Listen up, quick one: I prefer green tea in the morning",
		"Dude, quick one: I prefer green tea in the morning",
		"Fam, quick thing: I prefer green tea in the morning",
		"Alright then, quick one: I prefer green tea in the morning",
		"Ok so, quick one: I prefer green tea in the morning",
		"Before it slips my mind: I prefer green tea in the morning",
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
		Statement: "Bro, quick one: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
