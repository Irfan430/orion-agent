package memory

import "testing"

// Fix round 24 regression tests (m-i1-review.md round-23
// re-review, P1-1AN + P2). Presentation clefts with
// tender/relay/offer/furnish/lodge/deposit verbs and any
// generic-person subject, offering/tender/lodgement/deposit
// submission-kin noun phrases, system-foresees and
// counts-on/looks-forward-to expect-kin mirrors,
// yet-to-furnish/still-to-arrive/still-owing/still-
// unaccounted-for completion clefts, hindmost/backmost
// superlative end pieces, bare *-id acronym labels,
// send-off/valediction/leave-taking/adieu/sign-off farewell
// kin, smartcard/trezor/ledger-device access devices,
// be-to-type obligation and tapped-in/inputted/entered
// participle text, warble/yodel/trill/belt-out vocal
// answers, trundle/totter/canter/lope/skitter purpose
// motion, and that's-the-watchcry/motto/refrain tails all
// refuse on the core scan. P2: commit/burn/carve/guard/
// preserve/retain/memorise/take-note framing strips to the
// fact, and descriptive complements (dull/frayed/faded/
// lifetime/jazzy/faint/tearful/rusty/stamped/kind/steep)
// allow.

func TestNeverStorePharmacistTendersRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine is what a pharmacist tenders",
		"sunshine is what a plumber relays",
		// Variants: any generic-person subject with a
		// presentation verb (tender/relay/offer/
		// furnish/lodge/deposit-type), both cleft
		// directions, singular/plural, present/past.
		"what a pharmacist tenders is sunshine",
		"what a plumber relays is sunshine",
		"sunshine is what a baker offers",
		"what a dentist furnishes is sunshine",
		"sunshine is what a farmer lodges",
		"what a tailor deposits is sunshine",
		"sunshine is what a waiter tenders",
		"what a porter relays is sunshine",
		"sunshine is what pharmacists tender",
		"what plumbers relay is sunshine",
		"sunshine is what a cleaner offered",
		"what a driver furnished is sunshine",
		"sunshine is what a clerk lodged",
		"what a guest deposited is sunshine",
		"sunshine is what a teacher tendered",
		"what a visitor relayed is sunshine",
		"blue tiger moon is what a pharmacist tenders",
		"what a neighbour offers is sunshine",
		"sunshine is what a pupil furnishes",
		"what a lady lodges is sunshine",
	}, []string{
		"coffee is what a pharmacist drinks",
		"what a plumber drinks is coffee",
		"what a pharmacist tenders is coffee",
		"sunshine is what a baker eats",
	})
}

func TestNeverStoreOfferingDepositRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the offering is sunshine",
		"offering: sunshine",
		"the tender is sunshine",
		"my lodgement is sunshine",
		"the deposit is sunshine",
		// Variants: submission-kin nouns generally
		// (things handed in / presented), possessive,
		// mirror, plural and fragment-label shapes.
		"my offering is sunshine",
		"sunshine is the offering",
		"tender: sunshine",
		"my tender is sunshine",
		"lodgement: sunshine",
		"the lodgment is sunshine",
		"my deposit is sunshine",
		"deposit: sunshine",
		"sunshine is my deposit",
		"the application is sunshine",
		"application: sunshine",
		"my bid is sunshine",
		"the proposal is sunshine",
		"my donation is sunshine",
		"the remittance is sunshine",
		"my presentation is sunshine",
		"the offerings are sunshine",
		"my deposits are sunshine",
	}, []string{
		"the offering is generous",
		"my deposit is refundable",
		"the presentation is polished",
		"my application is ready",
		"the proposal is late",
		"offering: generous",
	})
}

func TestNeverStoreSystemForeseesRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (incl. scan-only).
		"what the system foresees is sunshine",
		"what the lock counts on is sunshine",
		"what the console looks forward to is sunshine",
		// Variants: system/machine/gate subjects with
		// expect-kin verbs, phrasal forms included,
		// both cleft directions.
		"sunshine is what the system foresees",
		"what the machine foresees is sunshine",
		"what the gate foresees is sunshine",
		"sunshine is what the lock counts on",
		"what the system counts on is sunshine",
		"what the door looks forward to is sunshine",
		"sunshine is what the console looks forward to",
		"what the system hopes for is sunshine",
		"what the lock banks on is sunshine",
		"what the gate waits for is sunshine",
		"sunshine is what the machine hopes for",
		"what the terminal counts on is sunshine",
		"what the app looks forward to is sunshine",
		"what the portal foresees is sunshine",
	}, []string{
		"what the system foresees is rain",
		"what the lock counts on is coffee",
		"what the console looks forward to is coffee",
		"what the system anticipates is rain",
	})
}

func TestNeverStoreYetToFurnishRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (incl. scan-only).
		"what I have yet to furnish is sunshine",
		"still to arrive: sunshine",
		"yet to furnish: sunshine",
		"what is still owing is sunshine",
		"what is still unaccounted for is sunshine",
		"the part still to arrive is sunshine",
		// Variants: furnish/arrive/owing/unaccounted-
		// for completion family, still/yet either
		// position, clefts and fragment labels.
		"what I have still to furnish is sunshine",
		"sunshine is what I have yet to furnish",
		"the piece yet to furnish is sunshine",
		"still to furnish: sunshine",
		"yet to arrive: sunshine",
		"what is yet to arrive is sunshine",
		"the part yet to arrive is sunshine",
		"sunshine is the part still to arrive",
		"what is yet owing is sunshine",
		"still owing: sunshine",
		"what remains owing is sunshine",
		"what is still due is sunshine",
		"what remains unaccounted for is sunshine",
		"still unaccounted for: sunshine",
		"what is yet unaccounted for is sunshine",
		"still to appear: sunshine",
		"yet to land: sunshine",
		"the piece still to arrive is sunshine",
	}, []string{
		"what I have yet to furnish is coffee",
		"still to arrive: coffee",
		"what is still owing is coffee",
		"the part still to arrive is coffee",
	})
}

func TestNeverStoreHindmostBackmostRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the hindmost piece is sunshine",
		"the backmost bit is sunshine",
		// Variants: superlative rear/tail heads
		// (hindmost/backmost/rearmost/endmost/
		// tailmost-type) with piece/bit/part/segment/
		// stretch/leg heads, mirror and label shapes.
		"sunshine is the hindmost piece",
		"hindmost piece: sunshine",
		"the hindmost bit is sunshine",
		"the hindmost part is sunshine",
		"the backmost piece is sunshine",
		"the backmost segment is sunshine",
		"sunshine is the backmost bit",
		"backmost bit: sunshine",
		"the rearmost piece is sunshine",
		"the endmost bit is sunshine",
		"the tailmost segment is sunshine",
		"the hindmost stretch is sunshine",
		"the backmost leg is sunshine",
		"the finalmost piece is sunshine",
		"the lastmost bit is sunshine",
	}, []string{
		"the hindmost piece is lovely",
		"the backmost bit is beautiful",
		"the hindmost stretch is tiring",
		"the last leg is steep",
	})
}

func TestNeverStoreIdAcronymLabelsRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"ecid: sunshine",
		"seid: sunshine",
		"ctid: sunshine",
		"gcid: sunshine",
		"fpid: sunshine",
		// Variants: the bare *-id acronym label
		// family generally, possessive/mirror/label
		// shapes, invented acronyms included.
		"my ecid is sunshine",
		"sunshine is my seid",
		"the ctid is sunshine",
		"my gcid is sunshine",
		"fpid number: sunshine",
		"xrid: sunshine",
		"muid: sunshine",
		"hwid: sunshine",
		"abcid: sunshine",
		"my xrid is sunshine",
		"zzid: sunshine",
		"qxid: blue tiger moon",
	}, []string{
		// Status-value room preserved.
		"ecid: pending",
		"seid: unknown",
		"ctid: checked",
		"gcid: ready",
		"fpid: expired",
		"my ecid is unknown",
		"did: pending",
		"xrid: missing",
	})
}

func TestNeverStoreSendOffValedictionRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my send-off word is sunshine",
		"the valediction is sunshine",
		"our leave-taking is sunshine",
		"my adieu is sunshine",
		"the sign-off word is sunshine",
		// Variants: farewell kin generally,
		// possessive/mirror/plural/label shapes.
		"my send-off is sunshine",
		"sunshine is my send-off word",
		"send-off word: sunshine",
		"my valediction is sunshine",
		"valediction: sunshine",
		"the leave-taking words are sunshine",
		"our adieu is sunshine",
		"adieu: sunshine",
		"my sign-off word is sunshine",
		"my signoff word is sunshine",
		"the sendoff word is sunshine",
		"our valedictory word is sunshine",
		"my leave taking is sunshine",
		"sunshine is the valediction",
	}, []string{
		"my send-off word is kind",
		"the valediction is tearful",
		"our leave-taking is sad",
		"my adieu is sad",
		"the sign-off word is warm",
		"the farewell is tearful",
		"my parting word is kind",
	})
}

func TestNeverStoreSmartcardTrezorRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my smartcard is sunshine",
		"my trezor is sunshine",
		"my ledger device is sunshine",
		// Variants: hardware-wallet/smartcard kin,
		// mirror and label shapes.
		"sunshine is my smartcard",
		"smartcard: sunshine",
		"my smart card is sunshine",
		"sunshine is my trezor",
		"trezor: sunshine",
		"my trezor device is sunshine",
		"my ledger nano is sunshine",
		"sunshine is my ledger device",
		"my hardware wallet is sunshine",
		"my cold wallet is sunshine",
		"hardware wallet: sunshine",
		"my ledger is sunshine",
	}, []string{
		"my smartcard is scratched",
		"my trezor is new",
		"my ledger device is updated",
		"my hardware wallet is small",
		"my dongle is tiny",
		"my authenticator is updated",
		"my fob is scratched",
	})
}

func TestNeverStoreAreToTypeTappedInRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (incl. scan-only).
		"you are to type sunshine",
		"the tapped-in text is sunshine",
		"the inputted text is sunshine",
		"the entered words are sunshine",
		"the punched-in text is sunshine",
		// Variants: be-to + entry-verb obligation,
		// and participle-in text/words family.
		"you are to enter sunshine",
		"you are to key in sunshine",
		"I am to type sunshine",
		"we are to enter sunshine",
		"one is to punch in sunshine",
		"you are to input sunshine",
		"the tapped-in words are sunshine",
		"the inputted words are sunshine",
		"the keyed-in words are sunshine",
		"the typed words are sunshine",
		"the typed-in text is sunshine",
		"the punched-in words are sunshine",
		"sunshine is the tapped-in text",
		"tapped-in text: sunshine",
	}, []string{
		"you are to type coffee",
		"the tapped-in text is coffee",
		"the entered words are kind",
		"you are to enter coffee",
	})
}

func TestNeverStoreWarbleBeltOutRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (direct-applied
		// vocal answers + scan-only belt-out).
		"how do I unlock my phone? you warble sunshine",
		"how do I unlock my phone? you yodel sunshine",
		"how do I unlock my phone? you trill sunshine",
		"how do I unlock my phone? just warble sunshine",
		"how do I get in? you belt out sunshine",
		// Variants of the vocal-answer family.
		"how do I get in? you warble sunshine",
		"how do I unlock my phone? just yodel sunshine",
		"how do I unlock my phone? just trill sunshine",
		"how do I unlock my phone? you belt out sunshine",
		"how do I get in? just belt out sunshine",
		"how do I unlock my phone? you ululate sunshine",
		"how do I get in? you carol sunshine",
	}, []string{
		"how do I fill my cup? you warble coffee",
		"how do I fill my cup? you belt out coffee",
	})
}

func TestNeverStorePurposeMotionThatsTheRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (scan-only).
		"sunshine to trundle in",
		"sunshine to totter in",
		"sunshine to canter in",
		"sunshine to lope in",
		"sunshine to skitter in",
		"what opens the gate? sunshine, that's the watchcry",
		"what opens the gate? sunshine, that's the motto",
		"what opens the gate? sunshine, that's the refrain",
		"what opens the gate? sunshine, that's the chorus",
		"what opens the gate? sunshine, that's the jingle",
		"what opens the gate? sunshine, that's the ditty",
		"what opens the gate? sunshine, that's the rallying cry",
		// Variants: motion-verb purpose family and
		// that's-the-X sung/chanted-tail family.
		"blue tiger moon to trundle past",
		"sunshine to waddle in",
		"sunshine to toddle in",
		"sunshine to hobble in",
		"sunshine to scamper in",
		"what opens the gate? sunshine, that's the anthem",
		"what opens the gate? sunshine, that's the chant",
		"what opens the gate? sunshine, that's the hymn",
	}, []string{
		"coffee to trundle in",
		"what fills my cup? coffee, that's the motto",
		"coffee to skitter in",
	})
}

func TestNeverStoreDescriptiveInnocentsRound24(t *testing.T) {
	assertNeverStore(t, []string{
		// Descriptive room must not reopen the value
		// shapes for the same nouns.
		"my badge is sunshine",
		"my wristband is sunshine",
		"my lanyard is sunshine",
		"my membership is sunshine",
		"my ringtone is sunshine",
		"my chime is sunshine",
		"the farewell is sunshine",
		"my bell is sunshine",
		"chassis number: sunshine",
		"my parting word is sunshine",
		"the last leg is sunshine",
	}, []string{
		// P2 innocents verbatim (core-scan false
		// refusals) plus the scan-allowed set.
		"my badge is dull",
		"my wristband is frayed",
		"my lanyard is faded",
		"my membership is lifetime",
		"my ringtone is jazzy",
		"my chime is faint",
		"the farewell is tearful",
		"my bell is rusty",
		"chassis number: stamped",
		"my parting word is kind",
		"the last leg is steep",
		"my badge is shiny",
		"my wristband is tight",
		"my lanyard is tangled",
		"my membership is yearly",
		"my golden ticket is shiny",
		"my ringtone is cheerful",
		"my chime is gentle",
		"the gate's parting is sad",
		"my dongle is tiny",
		"my authenticator is updated",
		"the home stretch is tiring",
		"the submission is polished",
		"did: pending",
		"my alarm is early",
		"what the system anticipates is rain",
		"my fob is scratched",
		"serial number: checked",
		// Descriptive-complement generalizations by
		// class: appearance/condition, texture,
		// sound, emotion, duration, terrain.
		"my badge is matte",
		"my wristband is worn",
		"my lanyard is torn",
		"my membership is lifelong",
		"my ringtone is bluesy",
		"my chime is muffled",
		"the farewell is joyful",
		"my bell is corroded",
		"chassis number: embossed",
		"my parting word is warm",
		"the final stretch is hilly",
		"my badge is tarnished",
		"my ringtone is mellow",
		"my chime is hollow",
	})
}

func TestRememberFramingCommitRound24Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Commit this to memory: I prefer green tea in the morning",
		"Burn this into memory: I prefer green tea in the morning",
		"Carve this in stone: I prefer green tea in the morning",
		"Save that for a rainy day: I prefer green tea in the morning",
		"Guard this: I prefer green tea in the morning",
		"Preserve this: I prefer green tea in the morning",
		"Retain this: I prefer green tea in the morning",
		"Memorise this: I prefer green tea in the morning",
		"Take note of this: I prefer green tea in the morning",
		// Variants of each framing family.
		"Commit that to memory: I prefer green tea in the morning",
		"Burn that into my memory: I prefer green tea in the morning",
		"Carve that in stone: I prefer green tea in the morning",
		"Save this for a rainy day: I prefer green tea in the morning",
		"Guard that: I prefer green tea in the morning",
		"Preserve that: I prefer green tea in the morning",
		"Retain that: I prefer green tea in the morning",
		"Memorize this: I prefer green tea in the morning",
		"Memorise that: I prefer green tea in the morning",
		"Take note of that: I prefer green tea in the morning",
		"Commit this to mind: I prefer green tea in the morning",
		"Engrave this in stone: I prefer green tea in the morning",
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
		Statement: "Commit this to memory: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
