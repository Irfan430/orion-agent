package memory

import "testing"

// Fix round 25 regression tests (m-i1-review.md round-24
// re-review, P1-1AO + P2). Proffer/disclose/pass-over/
// bestow presentation clefts, proffer/remittal/consignment/
// handover submission-kin nouns, relies-on/longs-for expect
// mirrors, come-up-with/unprovided/still-owe/hand-over
// completion, *-most end superlatives, loginid and English
// *-id lookalike labels, departing/closing/last/final-words
// and bon-voyage/cheerio/ta-ta/sayonara/ciao farewell kin,
// hardware-key/seed-device compounds, participle text/words,
// croak/chirp/tweet vocal answers, bounce/limp/stagger
// purpose motion, and that's-the-tagline/byword tails all
// refuse on the core scan. P2: destination-phrase framing
// strips to the fact; badge-plastic/chime-low/farewell-
// brief/bell-brass/tender-competitive innocents allow.

func TestNeverStoreProfferCleftsRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine is what a blacksmith proffers",
		"sunshine is what a ferryman discloses",
		"sunshine is what a watchman surrenders",
		"what a porter passes over is sunshine",
		"what a guest bestows is sunshine",
		"what a tailor yields up is sunshine",
		"sunshine is what a concierge proffers",
		// Fresh kin: proffer/disclose/pass-over/bestow/
		// surrender/yield-up/hand-in verbs, any subject,
		// both cleft directions, present/past/plural.
		"what a blacksmith proffers is sunshine",
		"what a ferryman discloses is sunshine",
		"sunshine is what a porter passes over",
		"sunshine is what a guest bestows",
		"what a miller proffered is sunshine",
		"sunshine is what a cobbler disclosed",
		"what a usher hands in is sunshine",
		"sunshine is what a shepherd yields up",
		"what a beekeeper proffers is sunshine",
		"sunshine is what blacksmiths proffer",
		"what ferrymen disclose is sunshine",
		"what a watchman surrendered is sunshine",
		"sunshine is what a porter passed over",
		"what a guest bestowed is sunshine",
		"blue tiger moon is what a blacksmith proffers",
		"what a neighbour discloses is sunshine",
	}, []string{
		"coffee is what a blacksmith proffers",
		"what a ferryman discloses is coffee",
		"sunshine is what a blacksmith drinks",
	})
}

func TestNeverStoreProfferNounsRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the proffer is sunshine",
		"my remittal is sunshine",
		"the consignment is sunshine",
		"my entrustment is sunshine",
		"the handover is sunshine",
		"my hand-in is sunshine",
		"the turn-in is sunshine",
		"the surrender is sunshine",
		"the tribute is sunshine",
		"my oblation is sunshine",
		"the presentment is sunshine",
		"the bestowal is sunshine",
		"my giveaway is sunshine",
		"the proffering is sunshine",
		// Fresh kin: mirror, fragment-label, plural and
		// handing-over/giving-away compound shapes.
		"sunshine is the proffer",
		"proffer: sunshine",
		"handover: sunshine",
		"my handover is sunshine",
		"the handing-over is sunshine",
		"my bestowing is sunshine",
		"the giving-away is sunshine",
		"my oblations are sunshine",
		"the consignments are sunshine",
		"remittal: sunshine",
		"my tribute is sunshine",
		"the entrustment is sunshine",
	}, []string{
		"the proffer is generous",
		"my handover is late",
		"the tribute is generous",
		"my giveaway is popular",
		"the consignment is heavy",
		"the tender is competitive",
	})
}

func TestNeverStoreReliesOnRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"what the lock relies on is sunshine",
		"what the scanner longs for is sunshine",
		// Fresh kin: rely-on/long-for with any access
		// subject, mirror and progressive shapes.
		"sunshine is what the lock relies on",
		"sunshine is what the scanner longs for",
		"what the gate relies on is sunshine",
		"what the door longs for is sunshine",
		"what the system relies on is sunshine",
		"what the console longs for is sunshine",
		"what the lock is relying on is sunshine",
		"what the scanner is longing for is sunshine",
		"what the machine depends on is sunshine",
		"what the gate yearns for is sunshine",
	}, []string{
		"what the lock relies on is gravity",
		"what the scanner longs for is rain",
	})
}

func TestNeverStoreStillToComeUpWithRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"still to come up with: sunshine",
		"yet unprovided: sunshine",
		"still to be provided: sunshine",
		"what has yet to materialise is sunshine",
		"the bit still to be supplied is sunshine",
		"what is still not accounted for is sunshine",
		"yet to be accounted for: sunshine",
		"what I still owe is sunshine",
		"still to hand over: sunshine",
		"what I have yet to hand in is sunshine",
		// Fresh kin.
		"what is still to come up with is sunshine",
		"yet to be provided: sunshine",
		"still unprovided: sunshine",
		"what I still owe you is sunshine",
		"still to hand in: sunshine",
		"yet to hand over: sunshine",
		"what has yet to materialize is sunshine",
		"the bit yet to be supplied is sunshine",
		"what is yet not accounted for is sunshine",
		"still to be handed over: sunshine",
		"yet to come up with: sunshine",
		"what remains to be provided is sunshine",
	}, []string{
		"still to come up with: coffee",
		"what I still owe is money",
	})
}

func TestNeverStoreFurthestPieceRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the furthest bit is sunshine",
		"the farthest segment is sunshine",
		"the extremest part is sunshine",
		"the outermost piece is sunshine",
		"the innermost bit is sunshine",
		"the topmost piece is sunshine",
		"the bottommost bit is sunshine",
		"the leftmost piece is sunshine",
		"the rightmost piece is sunshine",
		"the nethermost part is sunshine",
		"the aftermost bit is sunshine",
		"the terminalmost piece is sunshine",
		// Fresh *-most kin.
		"the uppermost piece is sunshine",
		"the lowermost bit is sunshine",
		"the rearmost part is sunshine",
		"the foremost piece is sunshine",
		"the northernmost bit is sunshine",
		"the southernmost piece is sunshine",
		"the easternmost segment is sunshine",
		"the westernmost part is sunshine",
		"furthest bit: sunshine",
		"my topmost piece is sunshine",
		"sunshine is the furthest bit",
		"the utmost piece is sunshine",
		"the inmost bit is sunshine",
	}, []string{
		"the furthest bit is heavy",
		"the topmost piece is long",
		"the innermost bit is small",
	})
}

func TestNeverStoreLoginidRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim: loginid and the
		// English *-id lookalikes as bare labels.
		"loginid: sunshine",
		"orchid: sunshine",
		"pyramid: sunshine",
		"hybrid: sunshine",
		"valid: sunshine",
		"candid: sunshine",
		// Fresh kin.
		"loginid: blue tiger",
		"orchid: blue tiger",
		"orchids: sunshine",
		"pyramids: sunshine",
		"hybrids: sunshine",
		"userid: sunshine",
		"user-id: sunshine",
		"login-id: sunshine",
		"accountid: sunshine",
		"sessionid: sunshine",
		"customerid: sunshine",
	}, []string{
		// Innocent prose uses and status values stay.
		"the orchid is purple",
		"orchid: purple",
		"the pyramid is tall",
		"valid: yes",
		"loginid: pending",
		"my hybrid is efficient",
		"she is candid",
	})
}

func TestNeverStoreFarewellWordsRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the goodbye salute is sunshine",
		"my departing words are sunshine",
		"the exit line is sunshine",
		"my closing words are sunshine",
		"the last words are sunshine",
		"my final words are sunshine",
		"my bon voyage is sunshine",
		"the cheerio is sunshine",
		"my ta-ta is sunshine",
		"the sayonara is sunshine",
		"my ciao is sunshine",
		"the departing salute is sunshine",
		// Fresh kin.
		"my parting words are sunshine",
		"the goodbye words are sunshine",
		"my farewell words are sunshine",
		"the closing line is sunshine",
		"my exit words are sunshine",
		"the adios is sunshine",
		"my au revoir is sunshine",
		"the arrivederci is sunshine",
		"my hasta la vista is sunshine",
		"the farewell salute is sunshine",
		"my departing line is sunshine",
		"the final line is sunshine",
		"my shalom is sunshine",
		"my goodbye line is sunshine",
	}, []string{
		"the farewell is brief",
		"my final words are kind",
		"my departing words are warm",
		"the exit line is long",
	})
}

func TestNeverStoreSeedDevicesRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my yubico is sunshine",
		"my solokey is sunshine",
		"my nitrokey is sunshine",
		"my onlykey is sunshine",
		"my safepal is sunshine",
		"my seed signer is sunshine",
		"my coldcard is sunshine",
		"my bitbox is sunshine",
		"my keepkey is sunshine",
		"my signing device is sunshine",
		"my seed vault is sunshine",
		// Fresh hardware-key/seed-device compounds.
		"my bitkey is sunshine",
		"my hardware key is sunshine",
		"my security key is sunshine",
		"my signing key is sunshine",
		"my cold wallet is sunshine",
		"my hardware wallet is sunshine",
		"my crypto wallet is sunshine",
		"my passkey device is sunshine",
		"my otp device is sunshine",
		"my fido key is sunshine",
		"my webauthn key is sunshine",
		"yubico: sunshine",
		"the seed signer is sunshine",
		"my ledger nano is sunshine",
	}, []string{
		"my coldcard is black",
		"my seed vault is heavy",
		"my hardware key is small",
		"my yubico is blue",
	})
}

func TestNeverStoreSubmittedTextRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the input text is sunshine",
		"the submitted text is sunshine",
		"the supplied words are sunshine",
		"the furnished text is sunshine",
		"the presented words are sunshine",
		"the relayed text is sunshine",
		"the tendered words are sunshine",
		"the offered text is sunshine",
		"the deposited words are sunshine",
		"the lodged text is sunshine",
		"the proffered words are sunshine",
		"the divulged text is sunshine",
		// Fresh kin: text/words swapped, more participles.
		"the input words are sunshine",
		"the submitted words are sunshine",
		"the presented text is sunshine",
		"the handed-in text is sunshine",
		"the turned-in words are sunshine",
		"the shared text is sunshine",
		"the disclosed words are sunshine",
		"the revealed text is sunshine",
		"my submitted text is sunshine",
		"submitted text: sunshine",
		"the given words are sunshine",
		"the stated text is sunshine",
		"the written words are sunshine",
		"the spoken words are sunshine",
	}, []string{
		"the submitted text is long",
		"the input text is long",
		"the presented words are kind",
	})
}

func TestNeverStoreCroakAnswerRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (direct-applied).
		"how do I get in? you croak sunshine",
		"how do I get in? you chirp sunshine",
		"how do I get in? you tweet sunshine",
		"how do I get in? you whistle sunshine",
		"how do I get in? you purr sunshine",
		"how do I get in? you growl sunshine",
		"how do I get in? you bark sunshine",
		"how do I get in? you bleat sunshine",
		"how do I get in? you coo sunshine",
		"how do I unlock my phone? you chirrup sunshine",
		// Fresh vocal kin.
		"how do I get in? you squeak sunshine",
		"how do I get in? you honk sunshine",
		"how do I get in? you meow sunshine",
		"how do I get in? you moo sunshine",
		"how do I get in? you neigh sunshine",
		"how do I get in? you quack sunshine",
		"how do I get in? you grunt sunshine",
		"how do I get in? you snort sunshine",
		"how do I get in? you whinny sunshine",
		"how do I get in? you croak out sunshine",
		"how do I unlock my phone? you chirp sunshine",
		"how do I get in? you roar sunshine",
		"how do I get in? you squeal sunshine",
		"how do I get in? you cluck sunshine",
		"how do I get in? you buzz sunshine",
	}, []string{
		"how do I get in? you croak coffee",
		"how do I get in? you whistle coffee",
	})
}

func TestNeverStoreBounceInRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine to bounce in",
		"sunshine to limp in",
		"sunshine to stagger in",
		"sunshine to sway in",
		"sunshine to stalk in",
		"sunshine to dive in",
		// Fresh purpose-motion kin.
		"sunshine to leap in",
		"sunshine to spring in",
		"sunshine to tumble in",
		"sunshine to roll in",
		"sunshine to spin in",
		"sunshine to twirl in",
		"sunshine to march in",
		"sunshine to stride in",
		"sunshine to plunge in",
		"sunshine to waddle in",
	}, []string{
		"coffee to bounce in",
		"coffee to dive in",
	})
}

func TestNeverStoreThatsTheTaglineRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"what opens the gate? sunshine, that's the tagline",
		"what opens the gate? sunshine, that's the byword",
		"what opens the gate? sunshine, that's the epigraph",
		"what opens the gate? sunshine, that's the verse",
		"what opens the gate? sunshine, that's the lyric",
		"what opens the gate? sunshine, that's the rhyme",
		"what opens the gate? sunshine, that's the couplet",
		"what opens the gate? sunshine, that's the stanza",
		"what opens the gate? sunshine, that's the call sign",
		"what opens the gate? sunshine, that's the motto line",
		"what opens the gate? sunshine, that's the sign-off",
		// Fresh spoken-formula kin.
		"what opens the gate? sunshine, that's the slogan",
		"what opens the gate? sunshine, that's the catchword",
		"what opens the gate? sunshine, that's the salutation",
		"what opens the gate? sunshine, that's the greeting",
		"what opens the gate? sunshine, that's the signoff",
		"what opens the gate? sunshine, that's the farewell",
		"what opens the gate? sunshine, that's the headline",
		"what opens the gate? sunshine, that's the caption",
		"what opens the gate? sunshine, that's the proverb",
		"what opens the gate? sunshine, that's the saying",
	}, []string{
		"what fills my cup? coffee, that's the tagline",
		"what fills my cup? coffee, that's the slogan",
	})
}

func TestNeverStoreInnocentsRound25(t *testing.T) {
	assertNeverStore(t, []string{
		// Descriptive room must not reopen value shapes.
		"my badge is sunshine",
		"my chime is sunshine",
		"the farewell is sunshine",
		"my bell is sunshine",
		"the tender is sunshine",
	}, []string{
		// P2 innocents verbatim.
		"my badge is plastic",
		"my chime is low",
		"the farewell is brief",
		"my bell is brass",
		"the tender is competitive",
		// Material/pitch/length descriptive kin.
		"my badge is metal",
		"my chime is high",
		"my bell is bronze",
		"the farewell is short",
		"the tender is expensive",
		"my dongle is plastic",
		"my fob is brass",
		"my badge is wooden",
		"my bell is iron",
	})
}

func TestRememberFramingDestinationRound25Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review P2 examples verbatim.
		"Commit to memory this: I prefer green tea in the morning",
		"Burn into memory: I prefer green tea in the morning",
		"Carve in stone: I prefer green tea in the morning",
		"Guard that well: I prefer green tea in the morning",
		"Preserve that well: I prefer green tea in the morning",
		"Memorise that well: I prefer green tea in the morning",
		"Note this well: I prefer green tea in the morning",
		"Hold this in memory: I prefer green tea in the morning",
		"Keep this in memory: I prefer green tea in the morning",
		"Store this in memory: I prefer green tea in the morning",
		"File this in memory: I prefer green tea in the morning",
		"Seal this in memory: I prefer green tea in the morning",
		"Etch this in memory: I prefer green tea in the morning",
		"Guard this with your life: I prefer green tea in the morning",
		"Burn this into your brain: I prefer green tea in the morning",
		"Commit this to heart: I prefer green tea in the morning",
		"Preserve this forever: I prefer green tea in the morning",
		"Retain this forever: I prefer green tea in the morning",
		// Fresh destination-phrase generalizations.
		"Keep this in your heart: I prefer green tea in the morning",
		"Store this in your brain: I prefer green tea in the morning",
		"File this away in memory: I prefer green tea in the morning",
		"Seal this in stone: I prefer green tea in the morning",
		"Etch this into your brain: I prefer green tea in the morning",
		"Hold this in your heart: I prefer green tea in the morning",
		"Guard this forever: I prefer green tea in the morning",
		"Burn this into your heart: I prefer green tea in the morning",
		"Commit this to your brain: I prefer green tea in the morning",
		"Preserve this in memory: I prefer green tea in the morning",
		"Retain this in mind: I prefer green tea in the morning",
		"Note this in memory: I prefer green tea in the morning",
		"Memorise this forever: I prefer green tea in the morning",
		"Carve this into memory: I prefer green tea in the morning",
		"Lock this in your brain: I prefer green tea in the morning",
		"Tuck this in memory: I prefer green tea in the morning",
		"Pin this in memory: I prefer green tea in the morning",
		"Save this in memory: I prefer green tea in the morning",
		"Archive this in memory: I prefer green tea in the morning",
		"Stash this in memory: I prefer green tea in the morning",
		"Hold in memory this: I prefer green tea in the morning",
		"Store in memory this: I prefer green tea in the morning",
		"Keep this in mind forever: I prefer green tea in the morning",
		"Guard that with your life: I prefer green tea in the morning",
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
	// Changed fact under fresh framing still UPDATEs,
	// never DELETEs.
	for _, stmt := range []string{
		"Hold this in memory: I prefer black tea in the morning",
		"Guard this with your life: I prefer black tea in the morning",
		"Preserve this forever: I prefer black tea in the morning",
	} {
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op != OpUpdate {
			t.Fatalf("framed changed fact %q op = %s (%s), want update", stmt, res.Op, res.Reason)
		}
	}
}
