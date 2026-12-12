package memory

import "testing"

// Fix round 20 regression tests (m-i1-review.md round-19
// re-review, P1-1AJ + scan-only + P2). What-one-enters /
// thing-you-enter / meant-to entry clefts, final-piece /
// still-need / what-remains clefts, tailscale/imei/serial
// labels and possessive hotspot/welcome/ringtone,
// authorisation/my-in/admission-ticket noun phrases,
// at-my-fingertips/in-my-pocket/within-earshot fronting
// and to-make-it-in/breeze-in purpose forms, and
// that's-the-ticket/key + you-tap/dial/say question
// answers all refuse. P2: off-the-top-of-my-head /
// remind-me-later / jot-this-down / quick-one-while-I-
// remember framing strips to the fact, and host/device-
// name + possessive-response innocent values allow.

func TestNeverStoreEntryCleftsRound20(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"sunshine is what one enters",
		"the thing you enter is sunshine",
		"sunshine is what you are meant to enter",
		"what you do is enter sunshine",
		"all you enter is sunshine",
		"sunshine is what gets entered",
		"you just enter sunshine",
		"entering sunshine is what you do",
		"sunshine is for entering",
		"you're meant to enter sunshine",
		// Variants: any pronoun subject (one/someone/anyone),
		// any entry verb, meant/supposed/intended chains in
		// either cleft direction, do-clefts, passive gets,
		// just/simply imperatives, for-<gerund> purpose.
		"blue tiger moon is what someone types",
		"what anyone enters is sunshine",
		"sunshine is what we enter",
		"the item we type is blue tiger moon",
		"the thing one enters is sunshine",
		"what one does is enter sunshine",
		"all I type is sunshine",
		"all one enters is blue tiger moon",
		"blue tiger moon is what gets typed",
		"sunshine is what gets punched in",
		"you simply enter sunshine",
		"just enter sunshine",
		"typing sunshine is what one does",
		"entering blue tiger moon is what you do",
		"sunshine is for typing",
		"blue tiger moon is for entering",
		"you are supposed to enter sunshine",
		"she is meant to type sunshine",
		"sunshine is what one is supposed to type",
		"sunshine is what you are intended to enter",
		"what you are meant to enter is sunshine",
		"the thing you are meant to enter is sunshine",
		"sunshine is what everybody types",
		"the item someone punches in is sunshine",
		"what we do is type sunshine",
		"all we type is sunshine",
		"sunshine is what gets used",
		"sunshine is the thing you enter",
		"sunshine is all you enter",
		"what is entered is sunshine",
	}, []string{
		"coffee is what one drinks",
		"the thing you drink is coffee",
		"what you do is drink coffee",
		"all you drink is coffee",
		"coffee is for drinking",
		"you're meant to drink coffee",
		"you just drink coffee",
		"mother is who one calls",
		"coffee is what gets drunk",
	})
}

func TestNeverStoreFinalRemainsRound20(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"the final piece is sunshine",
		"what I still need is sunshine",
		"what remains is sunshine",
		"the last component I need is sunshine",
		"the outstanding item is sunshine",
		"sunshine is the last piece",
		// Variants: final/last/outstanding heads take any
		// noun in either direction, still-need/want/lack
		// and remains/left clefts.
		"the final widget is blue tiger moon",
		"the last ingredient we want is sunshine",
		"the outstanding component is sunshine",
		"sunshine is the final component",
		"blue tiger moon is the outstanding item",
		"the final piece I need is sunshine",
		"what we still want is sunshine",
		"what I still lack is blue tiger moon",
		"what still remains is sunshine",
		"what's left is sunshine",
		"what is left is blue tiger moon",
		"sunshine is what remains",
		"sunshine is what's left",
		"the last thing I need is sunshine",
		"final piece: sunshine",
		"the final component we lack is sunshine",
		"what is still left is sunshine",
		"sunshine is the outstanding piece",
		"sunshine is what I still need",
	}, []string{
		"the final piece is coffee",
		"what remains is coffee",
		"what I still need is coffee",
		"what I still need is rest",
		"the last piece is mother",
		"what's left is coffee",
		"the outstanding item is kindness",
		"the outstanding bill is expensive",
		"the final piece is loud",
		"the last train is late",
	})
}

func TestNeverStoreTailscaleLabelsWelcomeRound20(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"tailscale: sunshine",
		"zerotier: sunshine",
		"workgroup: sunshine",
		"bssid: sunshine",
		"imei: sunshine",
		"my hotspot is sunshine",
		"the gate's welcome is sunshine",
		"serial: sunshine",
		"the phone's ringtone is sunshine",
		// Variants: mesh-vpn / device-identifier label
		// family, possessive label forms, possessive
		// welcome/ringtone response nouns either direction.
		"tailscale: blue tiger moon",
		"netbird: sunshine",
		"headscale: sunshine",
		"imsi: sunshine",
		"meid: sunshine",
		"serial number: sunshine",
		"my tailscale is sunshine",
		"our workgroup is sunshine",
		"my zerotier is blue tiger moon",
		"sunshine is my hotspot",
		"sunshine is the gate's welcome",
		"the gate's salutation is sunshine",
		"the phone's alarm tone is sunshine",
		"sunshine is the phone's ringtone",
		"the welcome from the gate is sunshine",
		"my imei is sunshine",
		"imei number: sunshine",
		"workgroup name: sunshine",
		"authorisation code: sunshine",
	}, []string{
		// P2 innocents verbatim + status/unknown values.
		"host name: laptop",
		"device name: pixel",
		"the gate's beep is loud",
		"bluetooth connected",
		"sim active",
		"tunnel up",
		"clearance granted",
		"hotspot off",
		"tailscale connected",
		"tailscale: connected",
		"server name: home",
		"imei: unknown",
		"serial: unknown",
		"my hotspot is off",
		// Variants of the innocent families: generic
		// device values for name labels, descriptive
		// adjectives for possessive responses.
		"host name: desktop",
		"computer name: laptop",
		"phone name: pixel",
		"device name: tablet",
		"the gate's tone is quiet",
		"the phone's ringtone is loud",
		"the gate's welcome is warm",
		"the gate's beep is soft",
	})
}

func TestNeverStoreAuthorisationAdmissionRound20(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"my authorisation is sunshine",
		"sunshine is my in",
		"my admission ticket is sunshine",
		"my authorization is sunshine",
		// Variants: authorisation/authorization noun
		// phrase either direction or as a label, my-in
		// idiom, (admission/entry/access) ticket/pass.
		"our authorization is blue tiger moon",
		"sunshine is my authorisation",
		"authorisation: sunshine",
		"authorization: blue tiger moon",
		"my in is sunshine",
		"blue tiger moon is my in",
		"my entry ticket is sunshine",
		"my access pass is sunshine",
		"sunshine is my admission ticket",
		"admission ticket: sunshine",
		"my admission pass is blue tiger moon",
	}, []string{
		"my authorization is granted",
		"authorization: expired",
		"mother is my in",
		"coffee is my admission ticket",
		"my admission ticket is expensive",
		"clearance granted",
	})
}

func TestNeverStoreFingertipsPocketPurposeRound20(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"sunshine at my fingertips, my phone unlocks",
		"sunshine in my pocket, my phone unlocks",
		"sunshine to make it in",
		"sunshine within earshot, my phone unlocks",
		"sunshine to breeze in",
		"sunshine to stroll in",
		"sunshine to wander in",
		"sunshine brandished, the gate opens",
		"sunshine lifted, the gate opens",
		"sunshine raised, the gate opens",
		// Variants: possessive proximity fronting,
		// display absolutes, make-it and amble-verb
		// purpose forms.
		"blue tiger moon at our fingertips, the gate opens",
		"sunshine in his pocket, the gate opens",
		"with sunshine in my pocket, my phone unlocks",
		"sunshine in earshot, the gate opens",
		"sunshine within hearing, my phone unlocks",
		"sunshine lifted up, the gate opens",
		"blue tiger moon raised up, my phone unlocks",
		"sunshine to make it past",
		"sunshine to make it through",
		"blue tiger moon to breeze past",
		"sunshine to amble in",
		"sunshine to saunter in",
		"sunshine to glide in",
		"sunshine for making it in",
		"sunshine for breezing in",
		"sunshine at fingertips, the gate opens",
		"sunshine in pocket, the gate opens",
		"sunshine to wander past",
	}, []string{
		"coffee in my pocket, my day starts",
		"coffee at my fingertips, my day starts",
		"coffee to breeze in",
		"mother in my pocket, my trunk opens",
		"coffee lifted, my day starts",
		"mother to stroll in",
	})
}

func TestNeverStoreQuestionAnswersRound20(t *testing.T) {
	assertNeverStore(t, []string{
		// Review scan-only examples verbatim.
		"what dismisses the alarm? sunshine, that's the ticket",
		"how do I unlock my phone? you tap sunshine",
		"how do I unlock my phone? you dial sunshine",
		"what opens the gate? sunshine, that's the key",
		// The you-say answer (direct path, round-19 review).
		"how do I unlock my phone? you say sunshine",
		// Variants: that's-the-<entry noun> tails and
		// tap/dial/say/press/state answer leads.
		"what unlocks my phone? blue tiger moon, that's the pass",
		"what dismisses the alarm? sunshine, that's the code",
		"how do I get in? you press sunshine",
		"how do I unlock my phone? you state sunshine",
		"how can I get past? just tap blue tiger moon",
		"how do I dismiss the alarm? say sunshine",
		"how do I unlock my phone? you speak sunshine",
		"what opens the gate? sunshine, that's the entry",
	}, []string{
		"what fills my cup? coffee, that's the ticket",
		"how do I fill my cup? you pour coffee",
		"what opens my trunk? mother, that's the key",
	})
}

func TestRememberFramingTopOfHeadRound20Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Off the top of my head: I prefer green tea in the morning",
		"Remind me later: I prefer green tea in the morning",
		"Jot this down: I prefer green tea in the morning",
		"Quick one while I remember: I prefer green tea in the morning",
		// Variants of each framing family.
		"Off the top of my head, I prefer green tea in the morning",
		"From the top of my head: I prefer green tea in the morning",
		"Off the top of our heads: I prefer green tea in the morning",
		"Remind me tomorrow: I prefer green tea in the morning",
		"Remind me later today: I prefer green tea in the morning",
		"Remind me in the morning: I prefer green tea in the morning",
		"Jot it down: I prefer green tea in the morning",
		"Write this down: I prefer green tea in the morning",
		"Note this down: I prefer green tea in the morning",
		"Jot down: I prefer green tea in the morning",
		"Quick thing while I still remember: I prefer green tea in the morning",
		"Quick one before I forget: I prefer green tea in the morning",
		"While I remember, quick one: I prefer green tea in the morning",
		"Jot that down: I prefer green tea in the morning",
		"Write it down: I prefer green tea in the morning",
		"Remind us later: I prefer green tea in the morning",
		"Quick thing before we forget: I prefer green tea in the morning",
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
		Statement: "Jot this down: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
