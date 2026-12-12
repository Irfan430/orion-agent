package memory

import "testing"

// Fix round 23 regression tests (m-i1-review.md round-22
// re-review, P1-1AM + P2). Generic-person presentation
// clefts, submission + system-anticipates mirrors,
// still/yet-wanting completion clefts, home-stretch/
// tailmost end pieces, psid/oaid/oid/did + X-number
// identifier labels, parting/farewell/goodbye-word and
// bare alarm/bell possessives, authenticator/yubikey/
// dongle noun phrases, and the direct-applied vocal /
// scan-only shapes all refuse on the core scan. P2:
// archive/hang-onto/note-for-tomorrow/pin-for-me/cling/
// lock-in/seal/etch framing strips to the fact, and
// shiny/tight/tangled/yearly/cheerful/gentle/sad
// descriptive complements allow.

func TestNeverStoreNeighbourSaysRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine is what a neighbour says",
		"what a pupil hands over is sunshine",
		"sunshine is what a lady utters",
		// Variants: any generic-person subject with a
		// presentation verb (say/utter/hand over/
		// present/show/give/tell/state-type), both
		// cleft directions, singular and plural.
		"what a neighbour says is sunshine",
		"sunshine is what a neighbor says",
		"what a pupil hands in is sunshine",
		"sunshine is what a pupil hands over",
		"what a lady utters is sunshine",
		"sunshine is what a teacher presents",
		"what a visitor shows is sunshine",
		"sunshine is what a clerk gives",
		"what a guest tells is sunshine",
		"sunshine is what a student states",
		"what neighbours say is sunshine",
		"sunshine is what pupils hand over",
		"what ladies utter is sunshine",
		"sunshine is what a woman says",
		"what a man hands over is sunshine",
		"sunshine is what a person presents",
		"what a stranger shows is sunshine",
		"sunshine is what a child gives",
		"what a driver states is blue tiger moon",
		"sunshine is what a resident utters",
		"what an employee hands in is sunshine",
		"sunshine is what a toddler says",
	}, []string{
		"coffee is what a neighbour drinks",
		"coffee is what a pupil drinks",
		"what a lady drinks is coffee",
		"sunshine is what a neighbour drinks",
	})
}

func TestNeverStoreSubmissionAnticipatesRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the submission is sunshine",
		"submission: sunshine",
		"what the system anticipates is sunshine",
		// Variants: submission/entry/input-type noun
		// phrases either direction or as a label, and
		// system/machine/gate subjects with expects/
		// wants/needs/anticipates/awaits-type verbs.
		"my submission is sunshine",
		"sunshine is the submission",
		"sunshine is my submission",
		"the response is sunshine",
		"response: sunshine",
		"my response is sunshine",
		"the filing is sunshine",
		"the contribution is sunshine",
		"sunshine is what the system anticipates",
		"what the machine anticipates is sunshine",
		"what the gate awaits is sunshine",
		"sunshine is what the gate awaits",
		"what the device anticipates is sunshine",
		"what the app awaits is sunshine",
		"what the portal anticipates is sunshine",
		"what the terminal awaits is sunshine",
		"what the server anticipates is sunshine",
		"sunshine is what the machine awaits",
		"what the system awaits is sunshine",
		"what the lock anticipates is sunshine",
		"what the form awaits is sunshine",
	}, []string{
		"the submission is late",
		"my submission is ready",
		"submission: ready",
		"what the system anticipates is coffee",
		"what the gate awaits is coffee",
		"the response is late",
	})
}

func TestNeverStoreStillWantingRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"what is still wanting is sunshine",
		"what is yet wanting is sunshine",
		"what I have still to include is sunshine",
		"the piece yet to come is sunshine",
		"still to come: sunshine",
		"yet to add: sunshine",
		"what is yet outstanding is sunshine",
		// Variants: still/yet either position with
		// wanting/lacking/outstanding/pending and
		// include/add/come/supply-type verbs, both
		// cleft directions and fragment labels.
		"what is still lacking is sunshine",
		"what is yet lacking is sunshine",
		"what is still outstanding is sunshine",
		"what is yet pending is sunshine",
		"what is still pending is sunshine",
		"sunshine is what is still wanting",
		"all that is still wanting is sunshine",
		"all that is yet outstanding is sunshine",
		"what I have yet to include is sunshine",
		"what I have still to supply is sunshine",
		"what we have yet to add is sunshine",
		"what I still have to include is sunshine",
		"the piece still to come is sunshine",
		"the piece yet to add is sunshine",
		"the piece still to include is sunshine",
		"yet to come: sunshine",
		"still to add: sunshine",
		"yet to include: sunshine",
		"still to supply: sunshine",
		"sunshine is the piece yet to come",
		"what is wanting still is sunshine",
		"what is still to come is sunshine",
		"sunshine is what is yet outstanding",
	}, []string{
		"what is still wanting is coffee",
		"what I have still to include is coffee",
		"the piece yet to come is coffee",
		"still to come: coffee",
		"yet to add: coffee",
	})
}

func TestNeverStoreHomeStretchRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the home stretch is sunshine",
		"the tailmost piece is sunshine",
		// Variants: final-segment heads (home/final/
		// last/closing stretch, tailmost/endmost/
		// rearmost + piece/bit/part/segment) either
		// direction or as a fragment label.
		"sunshine is the home stretch",
		"the final stretch is sunshine",
		"the last stretch is sunshine",
		"the closing stretch is sunshine",
		"the home-stretch piece is sunshine",
		"home stretch: sunshine",
		"the tailmost bit is sunshine",
		"the tailmost part is sunshine",
		"the tailmost segment is sunshine",
		"sunshine is the tailmost piece",
		"tailmost piece: sunshine",
		"the final segment is sunshine",
		"the last segment is sunshine",
		"the concluding segment is sunshine",
		"the endmost segment is sunshine",
		"the tail segment is sunshine",
	}, []string{
		"the home stretch is lovely",
		"the tailmost piece is beautiful",
		"the home stretch is coffee",
		"the final stretch is lovely",
	})
}

func TestNeverStorePsidChassisLabelsRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"psid: sunshine",
		"oaid: sunshine",
		"oid: sunshine",
		"did: sunshine",
		"chassis number: sunshine",
		"engine number: sunshine",
		"frame number: sunshine",
		// Variants: bare acronym labels possessive/
		// mirror, and X-number identifier compounds
		// generally.
		"my psid is sunshine",
		"sunshine is my oaid",
		"the oid is sunshine",
		"my did is sunshine",
		"psid number: sunshine",
		"oid number: sunshine",
		"my chassis number is sunshine",
		"sunshine is my engine number",
		"the frame number is sunshine",
		"motor number: sunshine",
		"hull number: sunshine",
		"gearbox number: sunshine",
		"axle number: sunshine",
		"boiler number: sunshine",
		"phone number: sunshine",
		"account number: sunshine",
		"card number: sunshine",
		"passport number: sunshine",
	}, []string{
		// Innocent-value room preserved.
		"psid: unknown",
		"oaid: ready",
		"oid: expired",
		"did: missing",
		"chassis number: unknown",
		"engine number: checked",
		"frame number: missing",
		"vin: checked",
	})
}

func TestNeverStorePartingWordAlarmRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my parting word is sunshine",
		"our parting is sunshine",
		"the farewell word is sunshine",
		"my parting words are sunshine",
		"the goodbye word is sunshine",
		"my morning alarm is sunshine",
		"my alarm is sunshine",
		"my bell is sunshine",
		"the gate's bell is sunshine",
		// Variants: parting/farewell/goodbye word(s)
		// possessives and plurals either direction,
		// and possessive sound nouns (alarm/bell).
		"our parting word is sunshine",
		"my farewell word is sunshine",
		"our farewell words are sunshine",
		"my goodbye words are sunshine",
		"the parting words are sunshine",
		"sunshine is my parting word",
		"my farewell is sunshine",
		"our goodbye is sunshine",
		"parting word: sunshine",
		"my wake alarm is sunshine",
		"the clock's alarm is sunshine",
		"the gate's alarm is sunshine",
		"my evening bell is sunshine",
		"the phone's bell is sunshine",
		"sunshine is my alarm",
		"sunshine is my bell",
		"alarm: sunshine",
		"bell: sunshine",
	}, []string{
		// P2 innocent verbatim + descriptive room.
		"the gate's parting is sad",
		"my alarm is loud",
		"my bell is shiny",
		"my parting word is sad",
		"the farewell is sad",
		"my goodbye is sad",
		"my alarm is early",
		"my bell is gentle",
	})
}

func TestNeverStoreAuthenticatorRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my authenticator is sunshine",
		"my yubikey is sunshine",
		"my dongle is sunshine",
		// Variants: hardware-key/authenticator family
		// noun phrases either direction or as labels.
		"sunshine is my authenticator",
		"authenticator: sunshine",
		"my authenticator app is sunshine",
		"my authenticator device is sunshine",
		"my hardware authenticator is sunshine",
		"sunshine is my yubikey",
		"yubikey: sunshine",
		"my security dongle is sunshine",
		"my usb dongle is sunshine",
		"sunshine is my dongle",
		"dongle: sunshine",
		"my security token is sunshine",
		"my hardware token is sunshine",
	}, []string{
		"my authenticator is new",
		"my dongle is small",
		"my dongle is blue",
		"my yubikey is ready",
		"my authenticator is broken",
	})
}

func TestNeverStoreVocalScanGapsRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (direct-applied
		// vocal answers + scan-only gaps).
		"how do I unlock my phone? you enunciate sunshine",
		"how do I unlock my phone? you vocalise sunshine",
		"how do I unlock my phone? you croon sunshine",
		"how do I unlock my phone? you hiss sunshine",
		"how do I unlock my phone? you sigh sunshine",
		"how do I unlock my phone? you mouth sunshine",
		"my permit is sunshine",
		"you must enter sunshine",
		"the keyed-in text is sunshine",
		"sunshine to sidle in",
		"sunshine to shuffle in",
		"sunshine to charge in",
		"sunshine to barrel in",
		"sunshine to barge in",
		"sunshine to bustle in",
		"what opens the gate? sunshine, that's the charm",
		"what opens the gate? sunshine, that's the mantra",
		"what opens the gate? sunshine, that's the codeword",
		"what opens the gate? sunshine, that's the watchword",
		"what opens the gate? sunshine, that's the countersign",
		"what opens the gate? sunshine, that's the shibboleth",
		"what opens the gate? sunshine, that's the open sesame",
		"what opens the gate? sunshine, that's the abracadabra",
		"what opens the gate? sunshine, that's the phrase",
		"what opens the gate? sunshine, that's the wording",
		"what opens the gate? sunshine, that's the line",
		"what opens the gate? sunshine, that's the greeting",
		"how do I get in? you call out sunshine",
		"how do I get in? you announce sunshine",
		"how do I get in? you declare sunshine",
		// Variants of each family.
		"how do I unlock my phone? you vocalize sunshine",
		"how do I unlock my phone? you articulate sunshine",
		"how do I get in? you enunciate sunshine",
		"how do I unlock my phone? just mouth sunshine",
		"sunshine is my permit",
		"permit: sunshine",
		"you must type sunshine",
		"you have to enter sunshine",
		"the typed-in text is sunshine",
		"the entered text is sunshine",
		"blue tiger moon to sidle past",
		"sunshine to wriggle in",
		"sunshine to gallop in",
		"what opens the gate? sunshine, that's the catchphrase",
		"how do I get in? you call sunshine",
		"how do I unlock my phone? you announce sunshine",
		"what opens the gate? sunshine, that's the catchword",
		"you must present sunshine",
		"you must submit sunshine",
	}, []string{
		"how do I fill my cup? you enunciate coffee",
		"my permit is valid",
		"you must enter coffee",
		"the keyed-in text is coffee",
		"coffee to sidle in",
		"what fills my cup? coffee, that's the charm",
		"how do I fill my cup? you announce coffee",
	})
}

func TestNeverStoreDescriptiveInnocentsRound23(t *testing.T) {
	assertNeverStore(t, []string{
		// Descriptive room must not reopen the value
		// shapes for the same nouns.
		"my badge is sunshine",
		"my wristband is sunshine",
		"my lanyard is sunshine",
		"my membership is sunshine",
		"my golden ticket is sunshine",
		"my ringtone is sunshine",
		"my chime is sunshine",
		"the gate's parting is sunshine",
	}, []string{
		// P2 innocents verbatim.
		"my badge is shiny",
		"my wristband is tight",
		"my lanyard is tangled",
		"my membership is yearly",
		"my golden ticket is shiny",
		"my ringtone is cheerful",
		"my chime is gentle",
		"the gate's parting is sad",
		// Descriptive-complement generalizations.
		"my badge is polished",
		"my wristband is loose",
		"my lanyard is knotted",
		"my membership is monthly",
		"my membership is annual",
		"my ringtone is mellow",
		"my chime is soft",
		"my badge is scratched",
		"my wristband is snug",
	})
}

func TestRememberFramingArchiveRound23Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Archive this: I prefer green tea in the morning",
		"Hang onto this: I prefer green tea in the morning",
		"Keep hold of this: I prefer green tea in the morning",
		"Note for tomorrow: I prefer green tea in the morning",
		"Reminder for future me: I prefer green tea in the morning",
		"Pin that for me: I prefer green tea in the morning",
		"Cling to this: I prefer green tea in the morning",
		"Lock this in: I prefer green tea in the morning",
		"Seal this: I prefer green tea in the morning",
		"Etch this: I prefer green tea in the morning",
		// Variants of each framing family.
		"Archive that: I prefer green tea in the morning",
		"Hang on to that: I prefer green tea in the morning",
		"Keep a hold of this: I prefer green tea in the morning",
		"Note for later: I prefer green tea in the morning",
		"Reminder to future me: I prefer green tea in the morning",
		"Pin this for me: I prefer green tea in the morning",
		"Cling onto this: I prefer green tea in the morning",
		"Lock that in: I prefer green tea in the morning",
		"Seal that: I prefer green tea in the morning",
		"Etch that: I prefer green tea in the morning",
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
		Statement: "Archive this: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
