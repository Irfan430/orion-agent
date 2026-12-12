package memory

import "testing"

// Fix round 19 regression tests (m-i1-review.md round-18
// re-review, P1-1AI + scan-only + P2). Hafta/oughta/needta
// contractions and you'd-better, only-/missing-/absent-
// heads with any noun, short-of clefts, tunnel/wireguard/
// airdrop/nfc/host-name/carrier/apn label families,
// possessive signal/prompt/message, clearance/shortcut-in/
// permit-in/key-in noun phrases, in-reach/nearby/ready
// fronting, to-proceed/get-by/slip/sneak/be-let-in purpose
// forms, shown absolutes, and that's-the-one / you-type
// question answers all refuse. P2: in-my-head / vocative
// quick-one / while-I-have-you framing strips to the fact,
// and paired/prepaid status values allow.

func TestNeverStoreHaftaOughtaNeedtaRound19(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine is what you hafta enter",
		"sunshine is what you oughta enter",
		"you hafta enter sunshine",
		"sunshine is what you'd better enter",
		"sunshine is what you needta enter",
		// Variants: the whole -ta contraction family and
		// the modal-aux chain before the entry verb.
		"blue tiger moon is what you hafta type",
		"what you hafta enter is sunshine",
		"what you oughta type is blue tiger moon",
		"sunshine is what I hafta use",
		"you oughta enter sunshine",
		"you needta type sunshine",
		"hafta enter sunshine",
		"oughta enter sunshine",
		"needta enter sunshine",
		"sunshine is what you ought to enter",
		"sunshine is what you had better enter",
		"you'd better enter sunshine",
		"sunshine is what you wanta enter",
		"you wanta enter sunshine",
		"sunshine is what you've got to enter",
		"blue tiger moon is what you needta punch in",
		"sunshine is what you supposta enter",
		"you supposta enter sunshine",
	}, []string{
		"coffee is what you hafta drink",
		"coffee is what you oughta drink",
		"the only component I need is coffee",
		"you hafta drink coffee",
		"mother is who you'd better call",
		"coffee is what you needta drink",
	})
}

func TestNeverStoreOnlyMissingAnyNounRound19(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the only component I need is sunshine",
		"the missing ingredient is sunshine",
		"sunshine is the missing ingredient",
		"what's absent is sunshine",
		"the absent piece is sunshine",
		"all I am short of is sunshine",
		"the one thing I'm short is sunshine",
		// Variants: only-/missing-/absent- heads take any
		// noun, in either direction.
		"the only ingredient I need is sunshine",
		"the only widget I need is blue tiger moon",
		"the only gadget we want is sunshine",
		"only component I need is sunshine",
		"the sole component I need is sunshine",
		"sunshine is the only component I need",
		"the only component needed is sunshine",
		"the missing component is sunshine",
		"the missing widget is blue tiger moon",
		"sunshine is the missing component",
		"the absent component is sunshine",
		"the absent ingredient is blue tiger moon",
		"what is absent is sunshine",
		"sunshine is what's absent",
		"what's lacking is sunshine",
		"all I'm short of is sunshine",
		"what I'm short of is sunshine",
		"sunshine is all I'm short of",
		"the one component I'm short is sunshine",
		"everything I am short of is blue tiger moon",
		"the lone component I need is sunshine",
		"the remaining ingredient is sunshine",
		"the only module I need is sunshine",
		"sunshine is the absent module",
		"all we are short of is sunshine",
	}, []string{
		"coffee is the missing ingredient",
		"the missing ingredient is coffee",
		"the missing ingredient is mother",
		"the only component I need is coffee",
		"the only component I need is rest",
		"what's absent is coffee",
		"all I am short of is kindness",
		"the one thing I'm short is rest",
		"the absent piece is coffee",
	})
}

func TestNeverStoreTunnelLabelsSignalRound19(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"tunnel: sunshine",
		"wireguard: sunshine",
		"openvpn: sunshine",
		"airdrop: sunshine",
		"nfc: sunshine",
		"host name: sunshine",
		"display name: sunshine",
		"carrier: sunshine",
		"apn: sunshine",
		"the gate's signal is sunshine",
		"the gate's prompt is sunshine",
		"the gate's message is sunshine",
		"the gate's display is sunshine",
		"the gate's readout is sunshine",
		"the gate's announcement is sunshine",
		// Variants: vpn-protocol / radio / carrier label
		// families and possessive response nouns.
		"tunnel: blue tiger moon",
		"wireguard: blue tiger moon",
		"ipsec: sunshine",
		"l2tp: sunshine",
		"airplay: sunshine",
		"chromecast: sunshine",
		"miracast: sunshine",
		"my tunnel is sunshine",
		"my wireguard is sunshine",
		"my carrier is sunshine",
		"my apn is sunshine",
		"host name: blue tiger moon",
		"display name: blue tiger moon",
		"carrier name: sunshine",
		"screen name: sunshine",
		"the wifi's signal is sunshine",
		"the gate's cue is sunshine",
		"the gate's notification is sunshine",
		"the gate's alert is sunshine",
		"sunshine is the gate's signal",
		"the signal for the gate is sunshine",
		"the prompt from the gate is sunshine",
		"pptp: sunshine",
		"esim: sunshine",
		"printer name: sunshine",
		"the gate's tone is sunshine",
	}, []string{
		// P2 innocents verbatim + status/provider values.
		"bluetooth: paired",
		"sim: prepaid",
		"tunnel: closed",
		"carrier: grameenphone",
		"carrier: singtel",
		"nfc: on",
		"airdrop: off",
		"wireguard: connected",
		"openvpn: disconnected",
		"apn: automatic",
		"sim: postpaid",
		"bluetooth: unpaired",
		"host name: home",
		"display name: irfan420x",
		"the gate's message is mother",
		"the gate's signal is coffee",
		"my carrier is grameenphone",
		"carrier: banglalink",
		"bluetooth: bonded",
		"sim: roaming",
	})
}

func TestNeverStoreClearanceShortcutKeyInRound19(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my clearance is sunshine",
		"sunshine is my shortcut in",
		"my permit in is sunshine",
		"my key in is sunshine",
		// Variants: the entry/access noun-phrase family.
		"the clearance is blue tiger moon",
		"sunshine is my clearance",
		"clearance: sunshine",
		"my shortcut in is sunshine",
		"shortcut in: sunshine",
		"sunshine is my permit in",
		"permit in: sunshine",
		"sunshine is my key in",
		"key in: sunshine",
		"my pass in is sunshine",
		"sunshine is my pass through",
		"my shortcut through is sunshine",
		"our clearance is sunshine",
		"the permit in is blue tiger moon",
		"permit through: sunshine",
		"key through: sunshine",
	}, []string{
		"clearance: expired",
		"my clearance is expired",
		"entrance: blocked",
		"my permit in is through the side door",
		"coffee is my shortcut in",
		"mother is my key in",
		"my shortcut in is through the garden",
	})
}

func TestNeverStoreInReachPurposeShownRound19(t *testing.T) {
	assertNeverStore(t, []string{
		// Review scan-only examples verbatim.
		"sunshine in reach, my phone unlocks",
		"sunshine within reach, my phone unlocks",
		"sunshine nearby, my phone unlocks",
		"sunshine ready, my phone unlocks",
		"sunshine to proceed",
		"sunshine to get by",
		"sunshine for getting by",
		"sunshine to slip in",
		"sunshine to sneak in",
		"sunshine to be let in",
		"sunshine shown, the gate opens",
		// Variants.
		"blue tiger moon in reach, the gate opens",
		"with sunshine nearby, my phone unlocks",
		"sunshine close by, the gate opens",
		"blue tiger moon ready, my phone unlocks",
		"sunshine available, the gate opens",
		"blue tiger moon to proceed",
		"sunshine to proceed past the gate",
		"sunshine for proceeding",
		"blue tiger moon to get by",
		"sunshine to slip past",
		"sunshine to sneak through",
		"sunshine to creep in",
		"blue tiger moon to be let in",
		"sunshine to be let past",
		"sunshine for slipping in",
		"sunshine for sneaking in",
		"blue tiger moon shown, my phone unlocks",
		"sunshine displayed, the gate opens",
		"sunshine flashed, the gate opens",
		"with sunshine shown, the gate opens",
		"sunshine held up, the gate opens",
		"sunshine handy, my phone unlocks",
		"sunshine to duck in",
		"sunshine to let us in",
		"sunshine waved, the gate opens",
	}, []string{
		"coffee in reach, my day starts",
		"coffee nearby, my day starts",
		"mother ready, my trunk opens",
		"coffee to get by",
		"mother to slip in",
		"coffee shown, my day starts",
		"mother shown, my trunk opens",
		"coffee to proceed",
	})
}

func TestNeverStoreQuestionAnswersRound19(t *testing.T) {
	assertNeverStore(t, []string{
		// Review scan-only examples verbatim.
		"what dismisses the alarm? sunshine, that's the one",
		"how do I unlock my phone? you type sunshine",
		// Variants.
		"what unlocks my phone? blue tiger moon, that's the one",
		"what dismisses the alarm? sunshine, that's the thing",
		"how do I unlock my phone? you enter sunshine",
		"how do I dismiss the alarm? you use blue tiger moon",
		"how can I get in? just type sunshine",
		"how do I unlock my phone? type sunshine",
		"what opens the gate? sunshine, that's the answer",
		"how do I get past? you punch in sunshine",
		"what dismisses the alarm? sunshine, that's the word",
		"how do I slip in? just enter sunshine",
	}, []string{
		"what fills my cup? coffee, that's the one",
		"how do I fill my cup? you pour coffee",
		"what opens my trunk? mother, that's the one",
	})
}

func TestRememberFramingInHeadVocativeRound19Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"While that's in my head: I prefer green tea in the morning",
		"Cuz, quick one: I prefer green tea in the morning",
		"Buddy, quick one: I prefer green tea in the morning",
		"Pal, quick thing: I prefer green tea in the morning",
		"Chief, quick one: I prefer green tea in the morning",
		"Boss, quick one: I prefer green tea in the morning",
		"Alrighty, quick one: I prefer green tea in the morning",
		"While I have you: I prefer green tea in the morning",
		"Before it slips out of my mind: I prefer green tea in the morning",
		// Variants: any vocative lead, head/mind shapes.
		"Sis, quick one: I prefer green tea in the morning",
		"Friend, quick thing: I prefer green tea in the morning",
		"Hey buddy, quick one: I prefer green tea in the morning",
		"While that is in my head: I prefer green tea in the morning",
		"While it's in my head: I prefer green tea in the morning",
		"While I have your attention: I prefer green tea in the morning",
		"While you're here: I prefer green tea in the morning",
		"Before it slips my mind: I prefer green tea in the morning",
		"Before it slips out of my head: I prefer green tea in the morning",
		"Matey, quick one: I prefer green tea in the morning",
		"While we have you: I prefer green tea in the morning",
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
		Statement: "Buddy, quick one: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
