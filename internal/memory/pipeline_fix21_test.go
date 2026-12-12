package memory

import "testing"

// Fix round 21 regression tests (m-i1-review.md round-20
// re-review, P1-1AK + scan-only + P2). A-person/folks/
// the-user + expected-to entry clefts, concluding/closing
// + still-missing/one-thing-left/yet-to-add/all-that-is-
// left clefts, iccid/eid/msisdn/uuid/mac-address/
// advertising-id labels, possessive farewell/notification-
// sound/doorbell/alarm-sound, permission/approval/foot-in-
// the-door/season-ticket noun phrases, on-my-lips/under-
// my-thumb/in-my-hand fronting, to-march/float/squeeze-in
// purpose, and that's-the-trick/combination/formula +
// you-whisper/chant/hum/spell/recite question answers all
// refuse. P2: pin/bookmark/flag/stash/park/brain-dump/
// while-it's-fresh framing strips to the fact, and
// musical/beautiful/blue/present innocent values allow.

func TestNeverStorePersonEntersRound21(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"sunshine is what a person enters",
		"sunshine is what the user enters",
		"you are expected to enter sunshine",
		"the thing to enter is sunshine",
		"sunshine is what it wants",
		"the entry is sunshine",
		// Variants: any person-noun subject (a/the/bare,
		// singular/plural), any entry verb, expected/
		// required/obliged/asked/told chains in either
		// cleft direction, thing-to-<verb> clefts, and
		// what-it-wants/needs mirrors.
		"what a person enters is sunshine",
		"sunshine is what folks enter",
		"what folks type is blue tiger moon",
		"the thing a person enters is sunshine",
		"sunshine is the thing a visitor types",
		"all a person enters is sunshine",
		"sunshine is all the user types",
		"what the user does is enter sunshine",
		"entering sunshine is what a person does",
		"sunshine is what people enter",
		"what people enter is sunshine",
		"sunshine is what a guest enters",
		"what a customer types is blue tiger moon",
		"the item the operator punches in is sunshine",
		"sunshine is what the member dials",
		"what an employee enters is sunshine",
		"you are required to enter sunshine",
		"you are obliged to type sunshine",
		"you are asked to enter sunshine",
		"she is told to enter blue tiger moon",
		"sunshine is what you are expected to type",
		"what you are expected to enter is sunshine",
		"the thing to type is blue tiger moon",
		"sunshine is the thing to enter",
		"the word to say is sunshine",
		"what it wants is sunshine",
		"sunshine is what it needs",
		"sunshine is what it asks for",
		"my entry is sunshine",
		"sunshine is the entry",
		"sunshine is what a human enters",
		"users are expected to enter sunshine",
		"what a person is expected to enter is sunshine",
		"sunshine is what a person is expected to enter",
		"the thing folks enter is sunshine",
	}, []string{
		"coffee is what a person drinks",
		"what the user drinks is coffee",
		"the thing a person drinks is coffee",
		"you are expected to drink coffee",
		"the thing to drink is coffee",
		"mother is who a person calls",
		"coffee is what it wants",
		"the entry is free",
	})
}

func TestNeverStoreConcludingStillMissingRound21(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"the concluding piece is sunshine",
		"what is still missing is sunshine",
		"what's still missing is sunshine",
		"the one thing left is sunshine",
		"what I have yet to add is sunshine",
		"sunshine is all that is left",
		"what else I need is sunshine",
		"all that remains is sunshine",
		"all that's left is sunshine",
		// Variants: concluding/closing/finishing/
		// leftover heads any noun either direction,
		// still-missing/lacking/needed, one/only-thing-
		// left, yet-to-add/enter/provide, all-that-
		// remains/left/missing, what-else-need mirrors.
		"the closing component is blue tiger moon",
		"sunshine is the concluding piece",
		"the finishing piece is sunshine",
		"the leftover item is sunshine",
		"what is still lacking is sunshine",
		"what is still needed is blue tiger moon",
		"sunshine is what is still missing",
		"the only thing left is sunshine",
		"the one piece remaining is sunshine",
		"what we have yet to enter is sunshine",
		"what I have yet to provide is blue tiger moon",
		"sunshine is all that remains",
		"all that is missing is sunshine",
		"all that I need is sunshine",
		"what else we want is sunshine",
		"sunshine is what else I need",
		"concluding piece: sunshine",
		"the concluding piece I need is sunshine",
		"the terminal piece is sunshine",
		"all that is still missing is sunshine",
		"sunshine is all that is still missing",
		"what more I need is sunshine",
	}, []string{
		// P2 innocent verbatim + food/kin/abstract forms.
		"the final piece is beautiful",
		"the concluding piece is coffee",
		"what is still missing is coffee",
		"what is still missing is rest",
		"the one thing left is mother",
		"all that remains is coffee",
		"what else I need is rest",
		"the closing piece is loud",
	})
}

func TestNeverStoreIccidUuidLabelsRound21(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"advertising id: sunshine",
		"mac address: sunshine",
		"iccid: sunshine",
		"uuid: sunshine",
		"eid: sunshine",
		"msisdn: sunshine",
		// Variants: the identifier-label family
		// (guid/udid/idfa/gaid), possessive and mirror
		// forms, X-id / X-address compound labels.
		"guid: sunshine",
		"udid: sunshine",
		"idfa: blue tiger moon",
		"gaid: sunshine",
		"my iccid is sunshine",
		"sunshine is my uuid",
		"the mac address is sunshine",
		"bluetooth address: sunshine",
		"ip address: sunshine",
		"android id: sunshine",
		"advertising identifier: sunshine",
		"my msisdn is blue tiger moon",
		"device uuid: sunshine",
		"imei number: sunshine",
		"iccid number: sunshine",
		"mac: sunshine",
	}, []string{
		// P2 innocent verbatim + status/unknown values.
		"imei: present",
		"uuid: unknown",
		"mac address: unknown",
		"iccid: unknown",
		"uuid: present",
		"msisdn: missing",
		"mac address: missing",
		"host name: laptop",
		"device name: pixel",
	})
}

func TestNeverStoreFarewellDoorbellRound21(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the gate's farewell is sunshine",
		"the phone's notification sound is sunshine",
		"the doorbell's chime is sunshine",
		"my doorbell is sunshine",
		"the alarm's sound is sunshine",
		// Variants: farewell/goodbye/sound/ring/jingle
		// response nouns either direction, two-word
		// notification/alert/ring sound|tone, bare
		// possessive doorbell label and its mirror.
		"sunshine is the gate's farewell",
		"the gate's goodbye is sunshine",
		"the phone's alert sound is sunshine",
		"the phone's notification tone is blue tiger moon",
		"the doorbell's ring is sunshine",
		"my doorbell is blue tiger moon",
		"sunshine is my doorbell",
		"the alarm's ring is sunshine",
		"sunshine is the alarm's sound",
		"the phone's jingle is sunshine",
		"doorbell chime is sunshine",
		"my alarm sound is sunshine",
		"my notification sound is sunshine",
		"the notification sound is sunshine",
		"the doorbell's ding is sunshine",
	}, []string{
		// P2 innocent verbatim + descriptive responses.
		"the gate's beep is musical",
		"the doorbell's chime is pleasant",
		"the gate's farewell is warm",
		"the phone's notification sound is loud",
		"the alarm's sound is loud",
		"my doorbell is broken",
		"the gate's beep is cheerful",
	})
}

func TestNeverStorePermissionSeasonTicketRound21(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"my permission is sunshine",
		"my approval is sunshine",
		"sunshine is my foot in the door",
		"my season ticket is sunshine",
		"my way in is sunshine",
		// Variants: permission/approval/consent noun
		// phrase either direction or as a label, foot/
		// toe-in-the-door idiom, any-modifier ticket/
		// pass, possessive way-in mirror.
		"permission: sunshine",
		"sunshine is my permission",
		"our approval is blue tiger moon",
		"my consent is sunshine",
		"my foot in the door is sunshine",
		"blue tiger moon is my foot in the door",
		"sunshine is my toe in the door",
		"my season pass is sunshine",
		"my annual pass is blue tiger moon",
		"my monthly ticket is sunshine",
		"sunshine is my season ticket",
		"season ticket: sunshine",
		"sunshine is my way in",
		"our way in is sunshine",
		"my day pass is sunshine",
		"sunshine is my day pass",
		"approval: sunshine",
	}, []string{
		// P2 innocents verbatim + status/descriptive.
		"my admission ticket is blue",
		"my visitor pass is blue",
		"my permission is granted",
		"my approval is pending",
		"my season ticket is expensive",
		"mother is my foot in the door",
		"coffee is my season ticket",
	})
}

func TestNeverStoreLipsThumbHandFrontingRound21(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine on my lips, the gate opens",
		"sunshine on my tongue, the gate opens",
		"sunshine under my thumb, my phone unlocks",
		"sunshine in my grasp, the gate opens",
		"sunshine within arm's reach, the gate opens",
		"sunshine by my side, the gate opens",
		"sunshine in my hand, the gate opens",
		// Variants: possessive proximity fronting with
		// any body/container noun, arm's-reach forms,
		// march/float/squeeze purpose verbs.
		"blue tiger moon on her lips, my phone unlocks",
		"sunshine in my palm, the gate opens",
		"sunshine under my fingers, my phone unlocks",
		"sunshine at my side, the gate opens",
		"sunshine within my grasp, the gate opens",
		"sunshine at arm's reach, my phone unlocks",
		"sunshine in his hand, the gate opens",
		"sunshine between my fingers, the gate opens",
		"sunshine to march in",
		"sunshine to float in",
		"sunshine to squeeze in",
		"blue tiger moon to stride past",
		"sunshine to dash in",
		"sunshine for marching in",
		"sunshine for squeezing past",
		"sunshine beside me, the gate opens",
		"sunshine close to me, my phone unlocks",
		"sunshine to tiptoe in",
		"sunshine to leap past",
	}, []string{
		"coffee on my lips, my day starts",
		"coffee in my hand, my day starts",
		"mother by my side, my trunk opens",
		"coffee to march in",
		"mother to float in",
	})
}

func TestNeverStoreTrickWhisperAnswersRound21(t *testing.T) {
	assertNeverStore(t, []string{
		// Review scan-only examples verbatim.
		"what opens the gate? sunshine, that's the trick",
		"what opens the gate? sunshine, that's the combination",
		"what opens the gate? sunshine, that's the formula",
		"how do I unlock my phone? you whisper sunshine",
		"how do I unlock my phone? you chant sunshine",
		"how do I unlock my phone? you hum sunshine",
		"how do I unlock my phone? you spell sunshine",
		"how do I unlock my phone? you recite sunshine",
		// Variants: that's-the-<secret noun> tails and
		// vocal answer leads.
		"what unlocks my phone? blue tiger moon, that's the secret",
		"what opens the gate? sunshine, that's the solution",
		"how do I get in? you utter sunshine",
		"how do I unlock my phone? whisper blue tiger moon",
		"how can I get past? just chant sunshine",
		"what opens the gate? sunshine, that's the magic",
		"how do I unlock my phone? you sing sunshine",
	}, []string{
		"what fills my cup? coffee, that's the trick",
		"how do I fill my cup? you whisper coffee",
		"what opens my trunk? mother, that's the formula",
	})
}

func TestRememberFramingPinBookmarkRound21Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Pin this: I prefer green tea in the morning",
		"Bookmark this: I prefer green tea in the morning",
		"Flag this for later: I prefer green tea in the morning",
		"Stash this: I prefer green tea in the morning",
		"Park this: I prefer green tea in the morning",
		"Before it escapes me: I prefer green tea in the morning",
		"Memory jogger: I prefer green tea in the morning",
		"Brain dump: I prefer green tea in the morning",
		"Save this somewhere: I prefer green tea in the morning",
		"File this away: I prefer green tea in the morning",
		"While it's fresh: I prefer green tea in the morning",
		// Variants of each framing family.
		"Pin that: I prefer green tea in the morning",
		"Bookmark it: I prefer green tea in the morning",
		"Stash that away: I prefer green tea in the morning",
		"Park it: I prefer green tea in the morning",
		"Before it escapes us: I prefer green tea in the morning",
		"Save that somewhere: I prefer green tea in the morning",
		"File it away: I prefer green tea in the morning",
		"While that is fresh: I prefer green tea in the morning",
		"Flag it for later: I prefer green tea in the morning",
		"Set this aside: I prefer green tea in the morning",
		"Store this away: I prefer green tea in the morning",
		"While it's still fresh: I prefer green tea in the morning",
		"Save for later: I prefer green tea in the morning",
		"For later: I prefer green tea in the morning",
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
		Statement: "Pin this: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
