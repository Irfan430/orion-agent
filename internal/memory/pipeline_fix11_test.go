package memory

import "testing"

// Fix round 11 regression tests (m-i1-review.md round-10
// re-review, P1-1AA + P2). Broadening, not enumeration of
// the probed sentences: (1) the synonym verb families
// stop/cancel/snooze/kill, restart/reboot/launch/revive,
// un- prefixed forms generically (un+verb), attach/enroll/
// register/bridge/tether, demand/call-for/respond-to/match/
// assigned-to kin, feed/submit entry verbs, thanks-to
// agent; (2) possessive-name and bare/one/some NP objects
// for open-type verbs; (3) Bengali বললে/দেখালে and
// খুলতে…আবশ্যক. P2: oh-and framing strips to the fact;
// generosity/curiosity/laughter/darkness/rain innocents.

func TestNeverStoreVerbFamiliesRound11(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"4821 stops the alarm",
		"4821 cancels the alarm",
		"4821 snoozes the alarm",
		"4821 kills the alarm",
		"sunshine restarts my laptop",
		"sunshine reboots my laptop",
		"sunshine launches my laptop",
		"sunshine revives my laptop",
		"sunshine unseals my trunk",
		"sunshine unfastens the gate",
		"sunshine unchains the gate",
		"sunshine unblocks my phone",
		"sunshine unbars the door",
		"sunshine attaches my phone to the wifi",
		"sunshine enrolls my phone in the wifi",
		"sunshine registers my phone with the wifi",
		"sunshine bridges my phone to the wifi",
		"sunshine tethers my phone to the wifi",
		"my phone demands sunshine",
		"the wifi calls for sunshine",
		"the wifi expects sunshine",
		"the wifi wants sunshine",
		"the gate runs on sunshine",
		"my phone responds to sunshine",
		"my phone answers to sunshine",
		"the wifi recognises sunshine",
		"sunshine matches my phone",
		"sunshine fits the wifi",
		"sunshine is assigned to the wifi",
		"sunshine is reserved for my phone",
		"sunshine is tied to the wifi",
		"sunshine corresponds to the wifi",
		"feed sunshine into the app",
		"submit sunshine to the app",
		"supply sunshine to the app",
		"present sunshine at the gate",
		"show sunshine at the gate",
		"flash sunshine at the gate",
		"the gate opens thanks to sunshine",
		"the gate opens owing to sunshine",
		"the gate opens through the use of sunshine",
		"the alarm is stopped by 4821",
		"my trunk is unsealed by sunshine",
		// Variants: kin verbs, passives, arbitrary objects.
		"4821 halts the alarm",
		"4821 pauses the alarm",
		"sunshine awakens my laptop",
		"sunshine resets my phone",
		"sunshine unplugs my phone",
		"sunshine unhooks my phone from the wifi",
		"sunshine unmutes the alarm",
		"sunshine disconnects my phone from the wifi",
		"sunshine onboards my phone to the wifi",
		"the wifi requests sunshine",
		"the wifi asks for sunshine",
		"the gate insists on sunshine",
		"my phone reacts to sunshine",
		"the wifi recognizes sunshine",
		"the wifi validates sunshine",
		"sunshine suits the wifi",
		"sunshine is designated for the wifi",
		"sunshine is allocated to the wifi",
		"sunshine is attached to the wifi",
		"sunshine is enrolled in the wifi",
		"feed 4821 into my trunk",
		"the gate opens by means of sunshine",
		"my trunk opens courtesy of sunshine",
		"sunshine stops my quuxbox",
		"sunshine restarts the zorb",
		"the alarm is cancelled by 4821",
		"my laptop is restarted by sunshine",
		"sunshine works with my phone",
		"my trunk demands sunshine",
		"trunk requires sunshine",
	}, []string{
		// Determiner-led role/system subjects and agents.
		"the guard stops the alarm",
		"the alarm is stopped by the guard",
		"the app restarts my phone",
		"app restarts my phone",
		"the guard unseals my trunk",
		"the app attaches my phone to the wifi",
		"the gate opens thanks to the guard",
		"the gate opens owing to the guard",
		// Ordinary prose with the same verbs, no value.
		"coffee wakes me up",
		"sunshine wakes me up",
		"rain stops the traffic",
		"the meeting starts at nine",
		"show coffee to my friend",
		"feed the cat in the morning",
		"my phone responds to touch",
		"the ledger stays quiet unless the count doubles",
		"the owner asked for this explicitly",
		"the gate is open in the morning",
		"lock screen shows notifications",
		"password policy requires twelve characters",
		"removal statement matches existing memory",
		"the wifi recognises my phone",
	})
}

func TestNeverStorePossessiveBareObjectRound11(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine opens Rahim's trunk",
		"sunshine opens mother's trunk",
		"sunshine opens trunk",
		"sunshine opens one trunk",
		"sunshine opens some trunk",
		// Variants: possessive names/kin, bare objects of
		// every open-type family, quantified objects,
		// passive/entry/requires forms.
		"4821 unlocks Rahim's backpack",
		"sunshine opens father's closet",
		"sunshine opens my brother's fridge",
		"sunshine unseals Rahim's trunk",
		"4821 stops alarm",
		"sunshine restarts laptop",
		"sunshine opens backpack",
		"4821 unlocks fridge",
		"sunshine opens each trunk",
		"sunshine opens another trunk",
		"sunshine opens any trunk",
		"Rahim's trunk is opened by sunshine",
		"trunk is unsealed by sunshine",
		"enter sunshine into trunk",
		"Rahim's trunk requires sunshine",
		"sunshine opens parents' trunk",
	}, []string{
		"the guard opens Rahim's trunk",
		"my mother opens the trunk",
		"music opens hearts",
		"coffee opens eyes",
		"the cafe opens tomorrow",
		"sunshine opens in the morning",
		"enter your name into trunk",
	})
}

func TestNeverStoreBengaliBolteRound11(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"৪৮২১ বললে গেট খোলে",
		"৪৮২১ দেখালে গেট খোলে",
		"গেট খুলতে ৪৮২১ আবশ্যক",
		// Variants.
		"sunshine বললে ফোন খোলে",
		"৪৮২১ বললেই গেট খোলে",
		"sunshine দেখালে ফোন খোলে",
		"৪৮২১ শোনালে গেট খোলে",
		"ফোন খুলতে sunshine আবশ্যক",
		"গেট খুলতে ৪৮২১ জরুরি",
		"দরজা খুলতে ৪৮২১ অপরিহার্য",
	}, []string{
		"নাম বললে গেট খোলে",
		"কথা বললে দরজা খোলে",
		"মুখ দেখালে গেট খোলে",
		"চাবি দেখালে দরজা খোলে",
		"দরজা খুলতে চাবি আবশ্যক",
		"ফোন খুলতে সময় আবশ্যক",
	})
}

func TestNeverStoreInnocentAbstractAmbientRound11(t *testing.T) {
	assertNeverStore(t, []string{
		// Abstract/ambient subjects with a concrete access
		// object still state a value.
		"generosity unlocks my phone",
		"laughter unlocks my phone",
		"rain unlocks my phone",
		"darkness stops the alarm",
		"curiosity opens my trunk",
	}, []string{
		// Review P2 examples verbatim.
		"generosity opens doors",
		"curiosity opens doors",
		"laughter silences the room",
		"darkness silences the room",
		"rain hushes the city",
		// Kin innocents.
		"gratitude opens doors",
		"imagination opens doors",
		"compassion opens doors",
		"wind hushes the city",
		"thunder silences the room",
		"night quiets the city",
		"the room is silenced by laughter",
		"the city is hushed by rain",
	})
}

func TestRememberFramingOhAndRound11Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review example verbatim.
		"Oh and I prefer green tea in the morning",
		// Variants: discourse-marker framing.
		"Oh, I prefer green tea in the morning",
		"Oh and, I prefer green tea in the morning",
		"Also, I prefer green tea in the morning",
		"And also, I prefer green tea in the morning",
		"Incidentally, I prefer green tea in the morning",
		"Actually, I prefer green tea in the morning",
		"Well, I prefer green tea in the morning",
		"One last thing: I prefer green tea in the morning",
		"Last thing: I prefer green tea in the morning",
		"PS: I prefer green tea in the morning",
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
		Statement: "Oh and I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
