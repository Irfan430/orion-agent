package memory

import "testing"

// Fix round 22 regression tests (m-i1-review.md round-21
// re-review, P1-1AL + P2). Stranger/child + bound-to +
// bare-input + system-expects entry clefts, yet-missing/
// still-to-add/tail-end completion clefts, vendor/vin/esn/
// subscriber/session/installation/fingerprint/motherboard/
// cid/customer identifier labels, possessive parting/
// buzzer/ringtone/chime, licence/badge/wristband/lanyard/
// membership/golden-ticket/passkey noun phrases, behind-
// my-ear fronting, to-scurry-in purpose, that's-the-knack/
// incantation tails and you-intone/breathe answers all
// refuse. P2: tuck/keep-handy/hold-onto/future-me/mark/
// star/posterity framing strips to the fact, and melodic/
// ready/loud/name-label/refused innocent values allow.

func TestNeverStoreStrangerBoundInputRound22(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (end-to-end + scan-only).
		"sunshine is what a stranger enters",
		"sunshine is what a child enters",
		"you are bound to enter sunshine",
		"the input is sunshine",
		"my input is sunshine",
		"what the system expects is sunshine",
		// Variants: any generic-person subject (bare or
		// determiner-led, singular/plural), bound/
		// obligated obligation chains either direction,
		// bare/possessive input and keystrokes/typed-text
		// noun phrases, and what-the-system/machine/
		// device/app/gate expects/wants/needs mirrors.
		"what a stranger types is sunshine",
		"sunshine is what a kid enters",
		"sunshine is what a newcomer enters",
		"sunshine is what an outsider types",
		"sunshine is what a passerby enters",
		"sunshine is what an attendee enters",
		"sunshine is what an applicant types",
		"sunshine is what children enter",
		"sunshine is what strangers enter",
		"what a child enters is blue tiger moon",
		"one is bound to type sunshine",
		"users are bound to enter sunshine",
		"you are obligated to enter sunshine",
		"sunshine is what you are bound to enter",
		"what you are bound to enter is sunshine",
		"input: sunshine",
		"sunshine is the input",
		"sunshine is my input",
		"the keystrokes are sunshine",
		"my keystrokes are sunshine",
		"the typed text is sunshine",
		"sunshine is what the system expects",
		"what the machine expects is sunshine",
		"what the device wants is sunshine",
		"what the app needs is sunshine",
		"what the portal asks for is sunshine",
		"what the terminal requires is sunshine",
		"sunshine is what the system demands",
		"what the gate expects is sunshine",
		"what the server expects is sunshine",
		"sunshine is what the machine wants",
	}, []string{
		"coffee is what a stranger drinks",
		"coffee is what a child drinks",
		"you are bound to drink coffee",
		"the input is free",
		"my input is welcome",
		"what the system expects is coffee",
	})
}

func TestNeverStoreYetMissingTailEndRound22(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"what is yet missing is sunshine",
		"what I have still to add is sunshine",
		"the tail end piece is sunshine",
		// Variants: yet/still either side of be and of
		// have, still-to-add placeholder clefts, and
		// tail/end/trailing heads any noun either
		// direction or as a fragment label.
		"what's yet missing is sunshine",
		"sunshine is what is yet missing",
		"what is yet lacking is sunshine",
		"what is yet needed is sunshine",
		"what we still have to add is sunshine",
		"what I still need to add is sunshine",
		"what remains to be added is sunshine",
		"the piece still to add is sunshine",
		"sunshine is what I have still to add",
		"the tail-end piece is sunshine",
		"the tail piece is sunshine",
		"the end piece is sunshine",
		"the tail end is sunshine",
		"sunshine is the tail end piece",
		"the trailing piece is sunshine",
		"the last bit is sunshine",
		"tail end piece: sunshine",
		"what is yet to be added is sunshine",
		"all that is yet missing is sunshine",
		"the very end piece is sunshine",
		"sunshine is the end piece",
	}, []string{
		"what is yet missing is coffee",
		"what I have still to add is coffee",
		"the tail end piece is beautiful",
		"the tail end piece is coffee",
	})
}

func TestNeverStoreVendorVinLabelsRound22(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"vendor id: sunshine",
		"vin: sunshine",
		"esn: sunshine",
		"subscriber id: sunshine",
		"session id: sunshine",
		"installation id: sunshine",
		"device fingerprint: sunshine",
		"motherboard id: sunshine",
		"cid: sunshine",
		"customer id: sunshine",
		// Variants: any-modifier id/identifier/
		// fingerprint compound labels, bare acronym
		// labels, possessive and mirror forms.
		"client id: sunshine",
		"member id: sunshine",
		"player id: sunshine",
		"browser fingerprint: sunshine",
		"canvas fingerprint: sunshine",
		"hardware fingerprint: sunshine",
		"cpu id: sunshine",
		"board id: sunshine",
		"chip id: sunshine",
		"unit id: sunshine",
		"asset id: sunshine",
		"merchant id: sunshine",
		"tenant id: sunshine",
		"workspace id: sunshine",
		"instance id: sunshine",
		"machine id: sunshine",
		"engine id: sunshine",
		"uid: sunshine",
		"my vin is sunshine",
		"sunshine is my session id",
		"the customer id is sunshine",
		"my device fingerprint is sunshine",
		"fingerprint: sunshine",
		"host name: blue tiger moon",
		"order id: sunshine",
		"phone fingerprint: sunshine",
		"vin number: sunshine",
		"session identifier: sunshine",
	}, []string{
		// P2 innocents verbatim + status/name values.
		"uuid: ready",
		"iccid: ready",
		"imei: ready",
		"host name: sunshine",
		"device name: sunshine",
		"session id: unknown",
		"vin: unknown",
		"customer id: missing",
	})
}

func TestNeverStorePartingBuzzerRound22(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the gate's parting is sunshine",
		"my buzzer is sunshine",
		"the buzzer's sound is sunshine",
		"the intercom's buzz is sunshine",
		"my ringtone is sunshine",
		"the phone's wake sound is sunshine",
		"my chime is sunshine",
		// Variants: parting/buzzer/intercom/chime
		// response nouns either direction, two-word
		// wake/call/message/text sound|tone.
		"sunshine is my buzzer",
		"sunshine is the gate's parting",
		"my buzzer sound is sunshine",
		"the intercom's sound is sunshine",
		"my intercom is sunshine",
		"the phone's wake tone is sunshine",
		"my wake sound is sunshine",
		"the buzzer's buzz is sunshine",
		"my ring tone is sunshine",
		"my call tone is sunshine",
		"my message tone is sunshine",
		"my wake-up sound is sunshine",
		"the phone's startup sound is sunshine",
		"the phone's unlock sound is sunshine",
		"my text tone is sunshine",
		"my buzzer tone is sunshine",
		"the intercom's chime is sunshine",
	}, []string{
		// P2 innocents verbatim + descriptive responses.
		"the gate's beep is melodic",
		"my doorbell is loud",
		"my buzzer is loud",
		"my ringtone is loud",
		"my ringtone is pleasant",
		"my chime is melodic",
		"the intercom's buzz is loud",
		"the gate's parting is warm",
	})
}

func TestNeverStoreLicenceBadgeRound22(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my licence is sunshine",
		"my license is sunshine",
		"my badge is sunshine",
		"my wristband is sunshine",
		"my lanyard is sunshine",
		"my membership is sunshine",
		"my golden ticket is sunshine",
		"my passkey is sunshine",
		// Variants: modified access-object noun phrases
		// either direction or as a label, fob/keycard
		// analogues.
		"my driving licence is sunshine",
		"sunshine is my badge",
		"badge: sunshine",
		"my id badge is sunshine",
		"my access badge is sunshine",
		"my staff badge is sunshine",
		"my membership card is sunshine",
		"my golden pass is sunshine",
		"passkey: sunshine",
		"my fob is sunshine",
		"my key fob is sunshine",
		"my keycard is sunshine",
		"sunshine is my passkey",
		"my wristband is blue tiger moon",
		"my gym membership is sunshine",
		"sunshine is my licence",
		"licence: sunshine",
	}, []string{
		// P2 innocent verbatim + status/descriptive.
		"my approval is refused",
		"my badge is blue",
		"my licence is expired",
		"my wristband is red",
		"my lanyard is blue",
		"my membership is expensive",
		"my membership is active",
		"my golden ticket is expensive",
		"my badge is ready",
		"my passkey is ready",
	})
}

func TestNeverStoreBehindEarScurryKnackRound22(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (fronting, scan-only
		// and direct-answer shapes).
		"sunshine behind my ear, the gate opens",
		"sunshine to scurry in",
		"what opens the gate? sunshine, that's the knack",
		"what opens the gate? sunshine, that's the incantation",
		"how do I unlock my phone? you intone sunshine",
		"how do I unlock my phone? you breathe sunshine",
		// Variants: behind/up possessive fronting,
		// scurry/scamper/scuttle/bolt purpose verbs,
		// that's-the-<secret noun> tails, vocal leads.
		"blue tiger moon behind her ear, my phone unlocks",
		"sunshine behind my back, the gate opens",
		"sunshine up my sleeve, the gate opens",
		"sunshine to scamper in",
		"blue tiger moon to scurry past",
		"sunshine to scuttle in",
		"sunshine to bolt in",
		"what opens the gate? sunshine, that's the chant",
		"what opens the gate? sunshine, that's the spell",
		"what opens the gate? sunshine, that's the magic word",
		"what opens the gate? sunshine, that's the secret word",
		"what opens the gate? sunshine, that's the passphrase",
		"how do I unlock my phone? you voice sunshine",
		"how do I get in? just breathe sunshine",
		"sunshine behind the ear, the gate opens",
		"what opens the gate? sunshine, that's the secret phrase",
		"how do I unlock my phone? breathe blue tiger moon",
	}, []string{
		"coffee behind my ear, my day starts",
		"mother behind my ear, my trunk opens",
		"coffee to scurry in",
		"what fills my cup? coffee, that's the knack",
		"how do I fill my cup? you intone coffee",
		"how do I fill my cup? you breathe coffee",
	})
}

func TestRememberFramingTuckFutureMeRound22Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Tuck this away: I prefer green tea in the morning",
		"Keep this handy: I prefer green tea in the morning",
		"Hold onto this: I prefer green tea in the morning",
		"Note for future me: I prefer green tea in the morning",
		"Future me: I prefer green tea in the morning",
		"Mark this: I prefer green tea in the morning",
		"Star this: I prefer green tea in the morning",
		"Save this for posterity: I prefer green tea in the morning",
		// Variants of each framing family.
		"Tuck that away: I prefer green tea in the morning",
		"Keep that handy: I prefer green tea in the morning",
		"Hold on to this: I prefer green tea in the morning",
		"Note to future me: I prefer green tea in the morning",
		"For future me: I prefer green tea in the morning",
		"Mark that: I prefer green tea in the morning",
		"Star that: I prefer green tea in the morning",
		"Save for posterity: I prefer green tea in the morning",
		"Keep this safe: I prefer green tea in the morning",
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
		Statement: "Tuck this away: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
