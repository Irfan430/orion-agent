package memory

import "testing"

// Fix round 26 regression tests (m-i1-review.md round-25
// re-review, P1-1AQ + P2). Confer/dole-out/fork-over/
// part-with/relinquish/forfeit/make-over/mete-out transfer
// clefts, relinquishment/cession/forfeiture/conferral/
// handing-in/turning-over/signing-over/yielding/libation/
// sacrifice/forfeit/dispensation/disbursement/outlay/
// delivery/grant transfer nouns, leans-on/thirsts-for/
// cries-out-for/sets-store-by/hinges-on expect mirrors,
// to-be-turned-in/show-up/short-of/owing-you completion,
// extreme-end/very-tip end heads, any *-id word in label
// position, swan-song/parting-song/farewell-gesture/
// auf-wiedersehen/toodle-oo/so-long/bye-bye/see-you-later/
// pip-pip farewell kin, seed/recovery/backup compounds and
// hardware brands, provided/surrendered/yielded/bestowed/
// conferred/delivered/dispensed/relinquished/ceded/
// imparted/passed-over/handed-over participle text/words,
// mutter/yell/bellow/yelp/howl/oink vocal answers,
// scramble/clamber/lunge/swoop purpose motion, and
// admission-word/guest-word tails all refuse on the core
// scan. P2: candid-honest and security-key-black innocents
// allow.

func TestNeverStoreConferCleftsRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine is what a lighthouse keeper confers",
		"sunshine is what a landlord doles out",
		"what a gambler forks over is sunshine",
		"what a miser parts with is sunshine",
		"sunshine is what a knight relinquishes",
		"sunshine is what a prisoner forfeits",
		"what a widow makes over is sunshine",
		"what a usher metes out is sunshine",
		// Fresh kin: past/plural/mirror inflections of
		// the transfer-verb family, any subject.
		"what a lighthouse keeper conferred is sunshine",
		"sunshine is what landlords dole out",
		"sunshine is what a gambler forked over",
		"sunshine is what a miser parted with",
		"what knights relinquish is sunshine",
		"what a prisoner forfeited is sunshine",
		"sunshine is what a widow made over",
		"sunshine is what ushers mete out",
		"what a beekeeper confers is sunshine",
		"blue tiger moon is what a knight relinquishes",
		"what a neighbour doles out is sunshine",
		"sunshine is what a ferryman forks over",
	}, []string{
		"coffee is what a lighthouse keeper confers",
		"what a gambler forks over is coffee",
		"sunshine is what a knight drinks",
	})
}

func TestNeverStoreRelinquishmentNounsRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the relinquishment is sunshine",
		"my cession is sunshine",
		"the forfeiture is sunshine",
		"my conferral is sunshine",
		"the conferment is sunshine",
		"the handing-in is sunshine",
		"my turning-over is sunshine",
		"the signing-over is sunshine",
		"my yielding is sunshine",
		"the libation is sunshine",
		"my sacrifice is sunshine",
		"the forfeit is sunshine",
		"my dispensation is sunshine",
		"the disbursement is sunshine",
		"my outlay is sunshine",
		"the delivery is sunshine",
		"my grant is sunshine",
		// Fresh kin: mirror, fragment-label, plural and
		// gerund-compound shapes of the transfer-noun
		// family.
		"sunshine is the relinquishment",
		"relinquishment: sunshine",
		"cession: sunshine",
		"my forfeiture is sunshine",
		"the conferring is sunshine",
		"my dispensing is sunshine",
		"the delivering is sunshine",
		"my granting is sunshine",
		"the forfeiting is sunshine",
		"my relinquishing is sunshine",
		"the handing-over is sunshine",
		"my giving-over is sunshine",
		"the turning-in is sunshine",
		"my signing-in is sunshine",
		"the yielding-up is sunshine",
		"my libations are sunshine",
		"the disbursements are sunshine",
		"grant: sunshine",
		"delivery: sunshine",
	}, []string{
		"the relinquishment is voluntary",
		"my cession is peaceful",
		"the handing-in is late",
		"my turning-over is slow",
		"the delivery is late",
		"my grant is generous",
		"my sacrifice is noble",
		"the disbursement is late",
	})
}

func TestNeverStoreLeansOnRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"what the scanner leans on is sunshine",
		"what the lock thirsts for is sunshine",
		"what the lock cries out for is sunshine",
		"what the gate sets store by is sunshine",
		"sunshine is what the lock hinges on",
		// Fresh kin: mirror and progressive shapes.
		"sunshine is what the scanner leans on",
		"sunshine is what the lock thirsts for",
		"sunshine is what the lock cries out for",
		"sunshine is what the gate sets store by",
		"what the lock hinges on is sunshine",
		"what the scanner is leaning on is sunshine",
		"what the lock is thirsting for is sunshine",
		"what the gate is crying out for is sunshine",
		"what the door sets store by is sunshine",
		"what the system hinges on is sunshine",
	}, []string{
		"what the scanner leans on is gravity",
		"what the lock thirsts for is rain",
	})
}

func TestNeverStoreStillToBeTurnedInRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"still to be turned in: sunshine",
		"still to show up: sunshine",
		"still short of: sunshine",
		"yet short: sunshine",
		"still owing you: sunshine",
		"yet to be turned over: sunshine",
		// Fresh kin.
		"yet to be turned in: sunshine",
		"yet to show up: sunshine",
		"yet short of: sunshine",
		"still short: sunshine",
		"yet owing you: sunshine",
		"still owing me: sunshine",
		"still to be turned over: sunshine",
		"what is still to be turned in is sunshine",
		"what has yet to show up is sunshine",
		"yet to show: sunshine",
	}, []string{
		"still to be turned in: homework",
		"still short of: sleep",
	})
}

func TestNeverStoreExtremeEndRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the extreme end is sunshine",
		"the very tip is sunshine",
		// Fresh kin: intensifier + end/tip heads.
		"my extreme end is sunshine",
		"the extreme tip is sunshine",
		"the very end is sunshine",
		"the absolute end is sunshine",
		"the absolute tip is sunshine",
		"sunshine is the extreme end",
		"extreme end: sunshine",
		"very tip: sunshine",
	}, []string{
		"the extreme end is steep",
		"the very tip is sharp",
	})
}

func TestNeverStoreIdLabelsRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"nationalid: sunshine",
		"passportid: sunshine",
		"timid: sunshine",
		"vivid: sunshine",
		"lucid: sunshine",
		"morbid: sunshine",
		"sordid: sunshine",
		"torpid: sunshine",
		"placid: sunshine",
		"frigid: sunshine",
		"rigid: sunshine",
		"solid: sunshine",
		"arid: sunshine",
		"humid: sunshine",
		"rapid: sunshine",
		// Fresh kin: ANY word ending in id in label
		// position refuses, invented or English.
		"quuxid: sunshine",
		"bananaid: sunshine",
		"zebra-id: sunshine",
		"stupid: sunshine",
		"tepid: sunshine",
		"vapid: sunshine",
		"my nationalid is sunshine",
		"the passportid is sunshine",
		"nationalid is sunshine",
	}, []string{
		// Prose innocents: descriptive values allow.
		"the candid is honest",
		"the orchid is purple",
		"my pyramid is tall",
		"the hybrid is fast",
		"the vivid is bright",
		"my solid is heavy",
		"the rapid is fast",
		"the timid is shy",
	})
}

func TestNeverStoreSwanSongRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my swan song is sunshine",
		"the parting song is sunshine",
		"my farewell gesture is sunshine",
		"the departing gesture is sunshine",
		"the auf wiedersehen is sunshine",
		"the toodle-oo is sunshine",
		"my so-long is sunshine",
		"the bye-bye is sunshine",
		"my see-you-later is sunshine",
		"the pip pip is sunshine",
		// Fresh kin.
		"sunshine is my swan song",
		"swan song: sunshine",
		"my farewell song is sunshine",
		"the parting gesture is sunshine",
		"my departing song is sunshine",
		"the goodbye gesture is sunshine",
		"my auf wiedersehen is sunshine",
		"the so long is sunshine",
		"my bye bye is sunshine",
		"the see you later is sunshine",
		"my pip-pip is sunshine",
	}, []string{
		"my swan song is beautiful",
		"the parting song is sad",
		"my farewell gesture is kind",
	})
}

func TestNeverStoreSeedWordsRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my seed words are sunshine",
		"my seed plate is sunshine",
		"my seed backup is sunshine",
		"my recovery words are sunshine",
		"my backup phrase is sunshine",
		"my jade device is sunshine",
		"my passport device is sunshine",
		"my seedsigner is sunshine",
		"my ngrave is sunshine",
		"my ellipal is sunshine",
		"my cobo vault is sunshine",
		"my bitbox02 is sunshine",
		"my foundation passport is sunshine",
		// Fresh kin: seed/recovery/backup compounds,
		// fragment labels, brand mirrors.
		"seed words: sunshine",
		"recovery words: sunshine",
		"backup phrase: sunshine",
		"my backup words are sunshine",
		"my recovery backup is sunshine",
		"my seed sheet is sunshine",
		"the jade wallet is sunshine",
		"my passport wallet is sunshine",
		"seedsigner: sunshine",
		"sunshine is my ngrave",
		"my ellipal device is sunshine",
		"the cobo is sunshine",
	}, []string{
		"my seed words are written",
		"my backup phrase is long",
		"my jade device is black",
		"my seedsigner is black",
		"my ngrave is black",
	})
}

func TestNeverStoreProvidedTextRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the provided text is sunshine",
		"the surrendered text is sunshine",
		"the yielded words are sunshine",
		"the bestowed text is sunshine",
		"the conferred words are sunshine",
		"the delivered text is sunshine",
		"the dispensed words are sunshine",
		"the relinquished text is sunshine",
		"the ceded words are sunshine",
		"the imparted text is sunshine",
		"the passed-over words are sunshine",
		"the handed-over text is sunshine",
		// Fresh kin: text/words swap, fragment labels.
		"the provided words are sunshine",
		"the surrendered words are sunshine",
		"the yielded text is sunshine",
		"the bestowed words are sunshine",
		"the conferred text is sunshine",
		"the delivered words are sunshine",
		"provided text: sunshine",
		"handed-over text: sunshine",
		"my provided text is sunshine",
	}, []string{
		"the provided text is long",
		"the surrendered text is short",
		"the delivered text is late",
	})
}

func TestNeverStoreMutterAnswerRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (direct-applied).
		"how do I get in? you mutter sunshine",
		"how do I get in? you yell sunshine",
		"how do I get in? you bellow sunshine",
		"how do I get in? you yelp sunshine",
		"how do I get in? you howl sunshine",
		"how do I get in? you oink sunshine",
		// Fresh kin: inflections.
		"how do I get in? you muttered sunshine",
		"how do I get in? she yells sunshine",
		"how do I get in? he bellowed sunshine",
		"how do I get in? you yelped sunshine",
		"how do I get in? she howls sunshine",
		"how do I get in? you oinked sunshine",
	}, []string{
		"how do I get in? you mutter coffee",
	})
}

func TestNeverStoreScrambleInRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine to scramble in",
		"sunshine to clamber in",
		"sunshine to lunge in",
		"sunshine to swoop in",
		// Fresh kin.
		"sunshine to scrambling in",
		"sunshine to clambering in",
		"sunshine to lunging in",
		"sunshine to swooping in",
	}, []string{
		"coffee to scramble in",
	})
}

func TestNeverStoreAdmissionWordRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim (direct-applied).
		"what opens the gate? sunshine, that's the admission word",
		"what opens the gate? sunshine, that's the guest word",
		// Fresh kin.
		"what opens the gate? sunshine, that's the admission words",
		"what opens the gate? sunshine, that's the guest words",
		"what opens the gate? sunshine, that's the entry word",
		"what opens the gate? sunshine, that's the guest pass",
		"what opens the gate? sunshine, that's the admission pass",
	}, []string{
		"what opens the gate? coffee, that's the admission word",
	})
}

func TestNeverStoreInnocentsRound26(t *testing.T) {
	assertNeverStore(t, []string{
		// Descriptive room must not reopen value shapes.
		"the candid is sunshine",
		"my security key is sunshine",
	}, []string{
		// P2 innocents verbatim.
		"the candid is honest",
		"my security key is black",
		// Descriptive kin.
		"my security key is small",
		"the candid is kind",
		"my hardware wallet is cracked",
		"the delivery is late",
		"my grant is generous",
		"my sacrifice is noble",
		"the orchid is purple",
	})
}
