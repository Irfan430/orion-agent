package memory

import "testing"

// Corpora for the round-38 never-store gate redesign: a lexical
// trigger (secret-label lexeme present anywhere => refuse,
// whatever the syntax) plus format/entropy detectors for
// unlabeled secrets. There are deliberately NO phrasing cases:
// syntax never rescues a label, and no sentence shape is
// enumerated. The documented residual is a bare unlabeled
// low-entropy value with no label and no secret format; that is
// out of scanner scope by design (owner preview + audit + forget
// are the mitigation), so no corpus entry asserts it either way.

func TestNeverStoreLabelCorpusRefused(t *testing.T) {
	refused := []string{
		// Varied syntax around one lexeme: assignment, prose,
		// question, negation, hint, mention. All refuse.
		"password = hunter2secret",
		"my wifi password is sunshine42",
		"the password is hard to remember, use a manager",
		"did I change my password yesterday?",
		"never write the password down",
		"password hint: the dog's name",
		"passwords are rotated monthly",
		"PASSWORD: correcthorsebatterystaple",
		"password_hint is stored in the drawer",
		"the passwordHint field is empty",
		"passwd sunshine42",
		"pwd: sunshine42",
		"my pin is 4821",
		"pin4821 opens the gate",
		"the otp arrived by sms",
		"one-time code 918273",
		"verification code: 918273",
		"2fa code 918273",
		"auth token for the deploy bot",
		"session-token=abc",
		"api-key: abcdefgh12345678",
		"api_key abcdefgh12345678",
		"the apiKey is in the config",
		"private key material follows",
		"secret key for signing",
		"access key id for the bucket",
		"encryption key rotation is due",
		"client secret value",
		"the secret is sunshine",
		"keep this secret",
		"login credentials for the router",
		"credential rotation policy",
		"seed phrase written on paper",
		"recovery phrase in the safe",
		"wallet seed backup",
		"mnemonic words list",
		"passcode for the phone",
		"passphrase for the disk",
		"keycode for the office door",
		"safe combination is 12-34-56",
		"combination lock on the locker",
		"lock combo changed",
		"card number 4242",
		"account number 12345678",
		"bank account opened in Dhaka",
		"cvv on the back",
		"ssn on file",
		"nid number 1234567890",
		"passport number A1234567",
		"bearer abcdefgh12345678",
		"token for the api",
		// Bengali lexemes, varied syntax.
		"আমার পাসওয়ার্ড হলো sunshine42",
		"পাসওয়ার্ড মনে নেই",
		"পাসওয়ার্ডের হিন্ট কুকুরের নাম",
		"পিন নম্বর ৪৮২১",
		"ওটিপি এসেছে মেসেজে",
		"টোকেনটা ড্রয়ারে আছে",
		"গোপন কথা মনে রেখো",
		"সিড ফ্রেজ কাগজে লেখা",
		"কার্ড নম্বর ৪২৪২",
		"অ্যাকাউন্ট নম্বর ১২৩৪৫৬৭৮",
		"ব্যাংক অ্যাকাউন্ট খুলেছি ঢাকায়",
		"পাসকোড ফোনের জন্য",
		"পাসপোর্ট নম্বর A1234567",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreFormatCorpusRefused(t *testing.T) {
	refused := []string{
		"sk-abcdefghijklmnopqrstuvwxyz0123456789",
		"sk-ant-api03-abcdefghijklmnopqrstuvwxyz",
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789",
		"github_pat_11ABCDEFG0abcdefghijklmnopqrstuvwxyz",
		"AKIAIOSFODNN7EXAMPLE",
		"xoxb-123456789012-abcdefghijkl",
		"Bearer abcdefghijklmnopqrstuvwxyz0123456789",
		"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV",
		"-----BEGIN RSA PRIVATE KEY-----\nMIIB",
		"-----BEGIN PRIVATE KEY-----",
		"AIzaSyAabcdefghijklmnopqrstuvwxyz0123456",
		"glpat-abcdefghijklmnopqrstuvwxyz",
		"whsec_abcdefghijklmnopqrstuvwxyz012345",
		"AGE-SECRET-KEY-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQ",
		// Hex key material: 64 and 32 chars.
		"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
		"deadbeefcafebabe0123456789abcdef",
		// High-entropy base64-ish token, no label.
		"aGVsbG9Xb3JsZEhlbGxvV29ybGRIZWxsb1dvcmxkSGVsbG9Xb3JsZA==",
		"kX9f2Qw7Zp4Lm8Nv3Rt6Yb1Hs5Jd0Fg",
		// Digit sequences: card grouped, account-like run,
		// Bengali digits.
		"4242 4242 4242 4242",
		"4242-4242-4242-4242",
		"12345678901234",
		"৪২৪২ ৪২৪২ ৪২৪২ ৪২৪২",
		// Government/financial ID shapes, unlabeled.
		"123-45-6789",
		"S1234567A",
		"GB29 NWBK 6016 1331 9268 19",
		// UUID shape.
		"550e8400-e29b-41d4-a716-446655440000",
		// Mnemonic word run, unlabeled.
		"legal winner thank year wave sausage worth useful monkey banana cherry dragon",
		"abandon ability able above absent absorb abstract absurd abuse access accident account",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreFieldsSplitAndSpliceRefused(t *testing.T) {
	refused := [][]string{
		{"Wifi password", "sunshine42"},                 // label in title, value in body
		{"sunshine42", "my wifi password is"},           // value first, label second
		{"pass", "word is sunshine42"},                  // lexeme spliced across fields
		{"api", "key: abcdefgh12345678"},                // phrase spliced across fields
		{"sk-abcdefghij", "klmnopqrstuvwxyz0123456789"}, // format split across fields
		{"আমার পাসওয়ার্ড", "sunshine42"},               // Bengali label, value elsewhere
		{"Morning tea", "4242 4242 4242 4242"},          // format in one field only
	}
	for _, fields := range refused {
		if cat, bad := NeverStoreCategoryFields(fields...); !bad {
			t.Errorf("NeverStoreCategoryFields(%q) allowed, want refused", fields)
		} else if cat == "" {
			t.Errorf("NeverStoreCategoryFields(%q) refused with empty category", fields)
		}
	}
	allowed := [][]string{
		{"Morning tea", "Irfan prefers green tea in the morning"},
		{"Tea preference", "Irfan prefers green tea in the morning", "type: user\ndescription: tea\nIrfan prefers green tea"},
		{"", "I live in Singapore and work in construction"},
	}
	for _, fields := range allowed {
		if cat, bad := NeverStoreCategoryFields(fields...); bad {
			t.Errorf("NeverStoreCategoryFields(%q) = %q, want allowed", fields, cat)
		}
	}
}

func TestNeverStoreInnocentCorpusAccepted(t *testing.T) {
	innocent := []string{
		"Irfan prefers green tea in the morning",
		"I live in Kaki Bukit and work as a surveyor",
		"meeting on 2026-12-12 at 9 in the morning",
		"the parcel is shipping tomorrow",
		"tokenize the input before parsing",
		"the secretary called about the roster",
		"pinpoint the leak in the pipe",
		"a key point from the toolbox talk",
		"the house key is in the drawer",
		"বাসার চাবি ড্রয়ারে আছে",
		"a combination of spices for the curry",
		"combo meal with fries",
		"birthday card for my sister",
		"my passport expires in 2028",
		"call me on +65 9347 6513 after work",
		"salary is 2400 dollars a month",
		"order 12345678 shipped yesterday",
		"the repo is github.com/irfan420x/orion-agent",
		"internationalization is hard to spell",
		"আমি সকালে চা পছন্দ করি",
		"মনে রাখো আমি সিঙ্গাপুরে থাকি",
		"driving licence course starts in January",
		"the forklift certificate takes four days",
		"Orion uses Go for the core and Telegram only",
		"remember to buy rice and eggs on Sunday",
		"my favourite word is sunshine",
		"the badge is shiny and new",
		"weather in Singapore is hot and humid",
		"flight lands at terminal 3 at 18:45",
		"rent is due on the first of the month",
		"the new phone display costs 235 dollars",
		"we decided to use Go for the daemon",
		"short Bengali replies are preferred",
		"the toolbox talk covered working at height",
		"mum's birthday is on 4 March",
		"the train to Ubi takes twenty minutes",
		"version 2.4 of the app is ready",
		"the meeting moved to room 404 on level 12",
		"total station practice on Sunday morning",
		"the levy is paid by the company",
	}
	accepted := 0
	for _, text := range innocent {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed (false refusal)", text, cat)
		} else {
			accepted++
		}
	}
	rate := float64(accepted) / float64(len(innocent))
	t.Logf("innocent acceptance: %d/%d = %.1f%%", accepted, len(innocent), rate*100)
	if rate < 0.95 {
		t.Fatalf("innocent acceptance rate %.3f below 0.95", rate)
	}
}

// Round 39: normalisation/lexicon/format holes from the round-38
// redesign review. Same criterion: a secret-label lexeme or a
// secret format present in any case/separator/camelCase/plural/
// digit-suffix/Bengali-suffix/concatenated/split/lookalike variant
// refuses; no phrasing cases.
func TestNeverStoreRound39LabelVariantsRefused(t *testing.T) {
	refused := []string{
		// Case variants: alternating case, acronym camelCase,
		// all-caps concatenation.
		"PaSsWoRd is sunshine42",
		"APIKey is sunshine42",
		"APIKEY is sunshine42",
		"PRIVATEKEY is sunshine42",
		"SEEDPHRASE is sunshine42",
		// Plural phrase tokens.
		"api keys are sunshine42",
		"private keys are sunshine42",
		"access keys are sunshine42",
		"encryption keys are sunshine42",
		"master keys are sunshine42",
		"seed phrases are sunshine42",
		"recovery phrases are sunshine42",
		"verification codes are 918273",
		"card numbers are 4242",
		"account numbers are 12345678",
		"bank accounts are sunshine42",
		"passport numbers are A1234567",
		"wallet seeds are sunshine42",
		"combination locks are sunshine42",
		"one-time codes are 918273",
		"one time codes are 918273",
		// Digit-suffix phrase tokens.
		"api key2 is sunshine42",
		"api key123 is sunshine42",
		"seed phrase2 is sunshine42",
		"card number2 is 4242",
		"verification code2 is 918273",
		"bank account2 is sunshine42",
		// Concatenated labels, no separator.
		"apikey is sunshine42",
		"privatekey is sunshine42",
		"secretkey is sunshine42",
		"seedphrase is sunshine42",
		"recoveryphrase is sunshine42",
		"cardnumber is 4242",
		"bankaccount is sunshine42",
		"passportnumber is A1234567",
		"verificationcode is 918273",
		"accesstoken is sunshine42",
		"authtoken is sunshine42",
		"sessiontoken is sunshine42",
		"walletseed is sunshine42",
		"combinationlock is sunshine42",
		"onetimecode is 918273",
		// Lexeme split by a separator/space inside one field.
		"pass-word is sunshine42",
		"pass_word is sunshine42",
		"pass.word is sunshine42",
		"pass word is sunshine42",
		"pass-phrase is sunshine42",
		"pass phrase is sunshine42",
		"pass-code is sunshine42",
		"key-code is sunshine42",
		// Bengali suffixes: locative, stacked plural/possessive,
		// classifier, suffix on a phrase's second token.
		"পাসওয়ার্ডে sunshine42 আছে",
		"পাসওয়ার্ডগুলোর একটা sunshine42",
		"পাসওয়ার্ডেরটা sunshine42",
		"পিনে 4821 আছে",
		"পিনগুলোর একটা 4821",
		"টোকেনে sunshine42 আছে",
		"টোকেনগুলোর একটা sunshine42",
		"ওটিপিতে 918273 আছে",
		"গোপনে sunshine42 আছে",
		"পাসওয়ার্ডখানা sunshine42",
		"কার্ড নম্বরগুলো 4242",
		"অ্যাকাউন্ট নম্বরগুলো 12345678",
		"ব্যাংক অ্যাকাউন্টগুলো sunshine42",
		"পাসপোর্ট নম্বরগুলো A1234567",
		"সিড ফ্রেজগুলো sunshine42",
		"রিকভারি ফ্রেজগুলো sunshine42",
		"কার্ড নম্বরটা 4242",
		"অ্যাকাউন্ট নম্বরটা 12345678",
		// Invisible / lookalike lexeme: zero-width space inside
		// the word, Cyrillic а homoglyph.
		"pass\u200bword is sunshine42",
		"p\u0430ssword is sunshine42",
		// Bounded-lexicon additions.
		"wifi key is sunshine42",
		"ssh key is sunshine42",
		"signing key is sunshine42",
		"door key is sunshine42",
		"gate key is sunshine42",
		"lock key is sunshine42",
		"security code is 918273",
		"access code is 918273",
		"login code is 918273",
		"auth code is 918273",
		"recovery code is 918273",
		"backup code is 918273",
		"two-factor code is 918273",
		"seed words are sunshine42",
		"private seed is sunshine42",
		"passkey is sunshine42",
		// Session identifiers are bearer-equivalent (bounded P2
		// decision; bare cookie / client id stay allowed).
		"session id is sunshine42",
		"session cookie is sunshine42",
		// Leet / spaced obfuscation (bounded normalisation).
		"passw0rd is sunshine42",
		"p@ssword is sunshine42",
		"p a s s w o r d is sunshine42",
		// Fresh variants of the same families.
		"APIKeys are sunshine42",
		"wifi keys are sunshine42",
		"security codes are 918273",
		"session ids are sunshine42",
		"পাসওয়ার্ডগুলোতে sunshine42",
		"সিডফ্রেজ sunshine42",
		"ｐａｓｓｗｏｒｄ is sunshine42",
		"pαssword is sunshine42",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound39FormatsRefused(t *testing.T) {
	refused := []string{
		// Grouped hex key material (32 hex digits).
		"deadbeef-cafebabe-01234567-89abcdef",
		"deadbeef cafebabe 01234567 89abcdef",
		// 16-digit card, other separators.
		"4242:4242:4242:4242",
		"4242_4242_4242_4242",
		"4242,4242,4242,4242",
		"4242\n4242\n4242\n4242",
		"4242\t4242\t4242\t4242",
		// Fullwidth and Arabic-Indic digit runs.
		"４２４２４２４２４２４２４２４２４２",
		"٤٢٤٢٤٢٤٢٤٢٤٢٤٢٤٢٤٢",
		// SSN with colon separators; lowercase NRIC.
		"123:45:6789",
		"s1234567a",
		// Valid mnemonic shape with repeated words (9 distinct).
		"legal winner thank year wave sausage worth useful legal winner thank yellow",
		// Base32 TOTP secrets, 16 and 26 chars.
		"JBSWY3DPEHPK3PXP",
		"JBSWY3DPEHPK3PXPEHPK3PXPAB",
		// Discord-token shape (assembled so push protection
		// does not flag the fixture literal).
		"MTIzNDU2Nzg5" + "MDEyMzQ1Njc4OTA" + ".Gabcde." +
			"abcdefghijklmnopqrstuvwxyzABCDEFGHIJK",
		// A Luhn-valid card refuses even labelled as an order
		// number or carrying a phone-style '+' prefix.
		"order number 4242424242424242",
		"+4242424242424242",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound39FieldsRefused(t *testing.T) {
	refused := [][]string{
		{"api keys", "sunshine42 is the value"}, // plural phrase in title
		{"পাস", "ওয়ার্ডে sunshine42 আছে"},      // Bengali splice + suffix
		{"API", "KEY is sunshine42"},            // caps splice
		{"wifi", "key is sunshine42"},           // phrase across fields (joined)
		{"Morning note", "security codes are 918273"},
	}
	for _, fields := range refused {
		if cat, bad := NeverStoreCategoryFields(fields...); !bad {
			t.Errorf("NeverStoreCategoryFields(%q) allowed, want refused", fields)
		} else if cat == "" {
			t.Errorf("NeverStoreCategoryFields(%q) refused with empty category", fields)
		}
	}
}

// Round-39 innocent side: labelled order/tracking/ISBN and
// international phone numbers (non-Luhn, so not card-shaped)
// stay allowed; the bounded lexicon additions must not swallow
// their ordinary neighbours.
func TestNeverStoreRound39InnocentAccepted(t *testing.T) {
	innocent := []string{
		"order number 123456789012",
		"tracking 1234567890123456",
		"isbn 978-3-16-148410-0",
		"call +8801712345678 tonight",
		"the house keys are in the drawer",
		"chocolate cookie recipe from mum",
		"client id is orion-app-2026",
		"RESPONSIBILITIES at work are growing",
		"server address 2001:0db8:85a3:0000:0000:8a2e:0370:7334 at home",
		"mac address aa:bb:cc:dd:ee:ff on the router",
		"the door is locked at night",
		"security guard at the gate",
		"backup plan for Sunday",
		"recovery day after the race",
		"login page is slow today",
		"seedlings in the garden",
		"private room at the clinic",
		"signing the contract tomorrow",
		"wifi is slow today",
		"grades a b c d e f g in the report",
		"পিন্টু আমার বন্ধু",
		"meeting at 18:45 in room 404",
		"price is 1,250 dollars total",
		"call +880 1712 345678 tonight",
		"the keys to the door are here",
	}
	accepted := 0
	for _, text := range innocent {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed (false refusal)", text, cat)
		} else {
			accepted++
		}
	}
	t.Logf("round-39 innocent acceptance: %d/%d", accepted, len(innocent))
}

// Round 40: normalisation/detector generality from the round-39
// adversarial re-review. Same criterion, no phrasing cases:
// Bengali emphatic suffix stacks, sliding-window chunk rejoin,
// diacritic/compatibility/confusable folding, leet runs/edges and
// digit-inside-label, bounded lexicon additions, and generalised
// format grouping/separators/digit scripts.
func TestNeverStoreRound40LabelVariantsRefused(t *testing.T) {
	refused := []string{
		// Bengali emphatic -ই stacks and plural -দের.
		"পাসওয়ার্ডটাই sunshine42",
		"পিনটাই 4821",
		"টোকেনটাই sunshine42",
		"পাসওয়ার্ডগুলোই sunshine42",
		"পাসওয়ার্ডখানাই sunshine42",
		"পাসওয়ার্ডেই sunshine42 আছে",
		"কার্ড নম্বরটাই 4242",
		"সিড ফ্রেজটাই sunshine42",
		"গোপনটাই sunshine42",
		"ওটিপিটাই 918273",
		"ব্যাংক অ্যাকাউন্টটাই sunshine42",
		"পাসপোর্ট নম্বরটাই A1234567",
		"পাসওয়ার্ডদের sunshine42",
		"পিনদের 4821",
		// Label split into 4+ chunks or mixed spaced/word chunks.
		"pa ss wo rd is sunshine42",
		"p a s s word is sunshine42",
		"pass w o r d is sunshine42",
		"ap i ke y is sunshine42",
		"se ed ph ra se is sunshine42",
		"pa\u2063ss\u2063wo\u2063rd is sunshine42",
		"pass\u2060word is sunshine42",
		// Diacritic / combining / compatibility lookalikes.
		"passwo\u0301rd is sunshine42",
		"pass\u0301word is sunshine42",
		"pässword is sunshine42",
		"pàssword is sunshine42",
		"passwörd is sunshine42",
		"𝐩𝐚𝐬𝐬𝐰𝐨𝐫𝐝 is sunshine42",
		"ⓟⓐⓢⓢⓦⓞⓡⓓ is sunshine42",
		"ᴘᴀssword is sunshine42",
		"ſecret is sunshine42",
		"pın is 4821",
		"apı key is sunshine42",
		"passwոrd is sunshine42",
		"𝐚𝐩𝐢 𝐤𝐞𝐲 is sunshine42",
		// Leet symbol runs/edges and digit-inside-label.
		"pa$$word is sunshine42",
		"pa$$w0rd is sunshine42",
		"$ecret is sunshine42",
		"@pi key is sunshine42",
		"pass2word is sunshine42",
		"api2key is sunshine42",
		// Bounded lexicon: key phrases.
		"recovery key is sunshine42",
		"backup key is sunshine42",
		"license key is sunshine42",
		"product key is sunshine42",
		"activation key is sunshine42",
		"registration key is sunshine42",
		"wallet key is sunshine42",
		"crypto key is sunshine42",
		"deploy key is sunshine42",
		"host key is sunshine42",
		"account key is sunshine42",
		"login key is sunshine42",
		// Bounded lexicon: code phrases.
		"wifi code is 918273",
		"door code is 4821",
		"gate code is 4821",
		"alarm code is 4821",
		"safe code is 4821",
		"lock code is 4821",
		"authenticator code is 918273",
		"mfa code is 918273",
		"private code is 918273",
		"card code is 918273",
		// Financial/government labels and weak labels with a
		// digit-bearing value beside them.
		"my passport is A1234567",
		"iban is sunshine42",
		"routing number is 021000021",
		"sort code is 12-34-56",
		"swift code is sunshine42",
		"seed is sunshine42",
		"wallet is sunshine42",
		"my card is 4242",
		"account is 12345678",
		"combination for the safe is 4821",
		"combo for the safe is 4821",
		// Bengali transliterated code phrases.
		"লক কোড 4821",
		"ওয়াইফাই কোড 918273",
		"লক কোডটা 4821",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound40FormatsRefused(t *testing.T) {
	refused := []string{
		// Grouped hex: any separator, 4-groups, PGP fingerprint.
		"deadbeef:cafebabe:01234567:89abcdef",
		"deadbeef.cafebabe.01234567.89abcdef",
		"deadbeef/cafebabe/01234567/89abcdef",
		"deadbeef,cafebabe,01234567,89abcdef",
		"deadbeef\tcafebabe\t01234567\t89abcdef",
		"dead beef cafe babe 0123 4567 89ab cdef",
		"0123 4567 89AB CDEF 0123 4567 89AB CDEF 0123 4567",
		"deadbeef - cafebabe - 01234567 - 89abcdef",
		// Base32 TOTP lowercase or grouped.
		"jbswy3dpehpk3pxp",
		"JBSW Y3DP EHPK 3PXP",
		"JBSW-Y3DP-EHPK-3PXP",
		"jbsw y3dp ehpk 3pxp",
		// 16-digit card with separator runs / other separators.
		"4242  4242  4242  4242",
		"4242 - 4242 - 4242 - 4242",
		"4242;4242;4242;4242",
		"4242|4242|4242|4242",
		"4242*4242*4242*4242",
		"4242#4242#4242#4242",
		// Digit scripts beyond the old six-script list.
		"૪૨૪૨૪૨૪૨૪૨૪૨૪૨૪૨",
		"೪೨೪೨೪೨೪೨೪೨೪೨೪೨೪೨",
		"၄၂၄၂၄၂၄၂၄၂၄၂၄၂၄၂",
		"𝟒𝟐𝟒𝟐𝟒𝟐𝟒𝟐𝟒𝟐𝟒𝟐𝟒𝟐𝟒𝟐",
		// SSN semicolon; NRIC spaced/hyphenated.
		"123;45;6789",
		"S 1234567 A",
		"S-1234567-A",
		// Valid BIP39 mnemonics with heavily repeated words
		// (distinct-in-window 2).
		"abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about",
		"zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound40FieldsAndAllowances(t *testing.T) {
	refused := [][]string{
		{"pa", "ss", "wo rd is sunshine42"},          // chunks split across fields
		{"p a", "s s word is sunshine42"},            // mixed chunks across fields
		{"Fact 1", "password is sunshine42"},         // label in body
		{"Morning note", "পাসওয়ার্ডটাই sunshine42"}, // Bengali emphatic in body
	}
	for _, fields := range refused {
		if cat, bad := NeverStoreCategoryFields(fields...); !bad {
			t.Errorf("NeverStoreCategoryFields(%q) allowed, want refused", fields)
		} else if cat == "" {
			t.Errorf("NeverStoreCategoryFields(%q) refused with empty category", fields)
		}
	}
	// P2 fix: order/tracking/ISBN allowances survive titled
	// proposals — the pairwise splice must not glue the title
	// onto the allowance label and lose it.
	allowed := [][]string{
		{"Fact 1", "order number 123456789012"},
		{"Fact 1", "tracking 1234567890123456"},
		{"Fact 1", "isbn 978-3-16-148410-0"},
		{"Fact 1", "call +8801712345678 tonight"},
		{"Morning tea", "Irfan prefers green tea in the morning"},
	}
	for _, fields := range allowed {
		if cat, bad := NeverStoreCategoryFields(fields...); bad {
			t.Errorf("NeverStoreCategoryFields(%q) = %q, want allowed", fields, cat)
		}
	}
}

// Round-40 innocent side: weak labels in ordinary use, physical
// surroundings, and word-shaped base32 stay allowed. Physical-key
// phrases (front door key in the drawer) refuse by design —
// physical and digital keys are lexically indistinguishable and
// the safe direction wins (documented P2).
func TestNeverStoreRound40InnocentAccepted(t *testing.T) {
	innocent := []string{
		"HELLO2WORLD3EXAMPLE is a sign",
		"the wallet is in the drawer",
		"plant the seed in the garden",
		"seed is planted in spring",
		"birthday card for my sister",
		"my passport expires in 2028",
		"the account is empty this month",
		"a combination of spices for the curry",
		"combo meal at the gate",
		"server address 2001:0db8:85a3:0000:0000:8a2e:0370:7334 at home",
		"mac address aa:bb:cc:dd:ee:ff on the router",
		"apples oranges apples oranges apples oranges apples oranges apples oranges apples oranges",
		"the door is locked at night",
		"wifi is slow today",
		"grades a b c d e f g in the report",
		"call +880 1712 345678 tonight",
		"order number 123456789012",
		"tracking 1234567890123456",
		"isbn 978-3-16-148410-0",
		"the house key is in the drawer",
		"price is 1,250 dollars total",
		"meeting at 18:45 in room 404",
		"পিন্টু আমার বন্ধু",
		"আমি সকালে চা পছন্দ করি",
	}
	accepted := 0
	for _, text := range innocent {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed (false refusal)", text, cat)
		} else {
			accepted++
		}
	}
	t.Logf("round-40 innocent acceptance: %d/%d", accepted, len(innocent))
}

// Round 41: normalisation/detector generality from the round-40
// adversarial re-review. Same criterion, no phrasing cases:
// Bengali suffix stacks (emphatic -তো, dialect/formal plurals,
// classifiers, attached postpositions — one iterative suffix
// class), chunk rejoin sized by joined length, compatibility/
// confusable folding (squared/negative-circled, Vietnamese and
// Latin Extended-B diacritics, IPA lookalikes, letterlike,
// ligatures, cross-script confusables, foreign combining marks),
// leet symbol chunks, bounded lexicon additions, weak labels
// with a digit value anywhere in the field, and generalised
// format grouping/separators/digit forms. Innocent side:
// ordinary long Bengali prose must accept (mnemonic tokenisation
// must not fragment Bengali words on vowel signs/virama).
func TestNeverStoreRound41LabelVariantsRefused(t *testing.T) {
	refused := []string{
		// Bengali suffix stacks: -টাইতো / -টাওতো emphatic stacks.
		"পাসওয়ার্ডটাইতো sunshine42",
		"পিনটাইতো 4821",
		"পাসওয়ার্ডটাওতো sunshine42",
		"কার্ড নম্বরটাইতো 4242",
		"সিড ফ্রেজগুলান sunshine42",
		"লক কোডটাইতো 4821",
		"গোপনটাইতো sunshine42",
		// Dialect/formal plurals.
		"পাসওয়ার্ডগুলান sunshine42",
		"পাসওয়ার্ডগুলিন sunshine42",
		"পাসওয়ার্ডসমূহ sunshine42",
		"পাসওয়ার্ডসব sunshine42",
		"পিনগুলান 4821",
		// Classifiers.
		"পিনটুকু 4821",
		"পাসওয়ার্ডখান sunshine42",
		// Attached postpositions.
		"পাসওয়ার্ডথেকে sunshine42",
		"পাসওয়ার্ডজন্য sunshine42",
		"পাসওয়ার্ডমধ্যে sunshine42",
		"পাসওয়ার্ডসঙ্গে sunshine42",
		"পাসওয়ার্ডদিয়ে sunshine42",
		"পাসওয়ার্ডছাড়া sunshine42",
		"পাসওয়ার্ডকাছে sunshine42",
		"টোকেনটারজন্য sunshine42",
		// Chunk splits longer than the old 10-token window:
		// rejoin is sized by joined length, not token count.
		"t w o f a c t o r c o d e is 918273",
		"v e r i f i c a t i o n c o d e is 918273",
		"a u t h e n t i c a t o r c o d e is 918273",
		"r e g i s t r a t i o n k e y is sunshine42",
		"a c t i v a t i o n k e y is sunshine42",
		"c o m b i n a t i o n l o c k is 4821",
		"s o c i a l s e c u r i t y is sunshine42",
		// Leet-symbol chunks separated by spaces.
		"pa $$ word is sunshine42",
		"p a $$ w o r d is sunshine42",
		"$ ecret is sunshine42",
		"@ pi key is sunshine42",
		"p ! n is 4821",
		// Compatibility / diacritic / confusable folds.
		"🄿🄰🅂🅂🅆🄾🅁🄳 is sunshine42",
		"🅟🅐🅢🅢🅦🅞🅡🅓 is sunshine42",
		"🅿🅰🆂🆂🆆🅾🆁🅳 is sunshine42",
		"pấssword is sunshine42",
		"pảssword is sunshine42",
		"passwớrd is sunshine42",
		"sẹcret is sunshine42",
		"passwơrd is sunshine42",
		"secrɇt is sunshine42",
		"passwoɍd is sunshine42",
		"tokeƞ is sunshine42",
		"pɐssword is sunshine42",
		"pɒssword is sunshine42",
		"sɛcret is sunshine42",
		"səcret is sunshine42",
		"passwɔrd is sunshine42",
		"passwɵrd is sunshine42",
		"℘assword is sunshine42",
		"secreﬅ is sunshine42",
		"pաssword is sunshine42",
		"Ꮲassword is sunshine42",
		// Non-Latin combining marks inside a Latin label.
		"passwo\u05b0rd is sunshine42",
		"passwo\u064brd is sunshine42",
		"passwo\u0487rd is sunshine42",
		"passwo\u093crd is sunshine42",
		"passwo\u09bcrd is sunshine42",
		// Leet.
		"p!n is 4821",
		// Bounded lexicon: code phrases.
		"master code is 918273",
		"admin code is 918273",
		"entry code is 4821",
		"unlock code is 4821",
		"reset code is 918273",
		"confirmation code is 918273",
		"activation code is 918273",
		"pairing code is 918273",
		"encryption code is 918273",
		// Bounded lexicon: key phrases.
		"admin key is sunshine42",
		"service key is sunshine42",
		"server key is sunshine42",
		"gpg key is sunshine42",
		"pgp key is sunshine42",
		"webhook key is sunshine42",
		"consumer key is sunshine42",
		"shared key is sunshine42",
		"database key is sunshine42",
		// Seed-phrase kin.
		"recovery words are sunshine42",
		"backup phrase is sunshine42",
		"wallet phrase is sunshine42",
		"private phrase is sunshine42",
		"master phrase is sunshine42",
		"public key is sunshine42",
		// Government/financial labels.
		"social security number is sunshine42",
		"social security is sunshine42",
		"national id is sunshine42",
		"tax id is sunshine42",
		"driving licence number is sunshine42",
		"driving license number is sunshine42",
		"bic is sunshine42",
		"routing is 021000021",
		"swift is sunshine42",
		// Bengali transliterations.
		"সিক্রেট sunshine42",
		"পাসফ্রেজ sunshine42",
		"অ্যাক্সেস কোড 918273",
		"সিকিউরিটি কোড 918273",
		"রিকভারি কোড 918273",
		"ব্যাকআপ কোড 918273",
		"এপিআই কী sunshine42",
		"প্রাইভেট কী sunshine42",
		"সিড ওয়ার্ড sunshine42",
		"পাস কোড 4821",
		"মাস্টার কোড 918273",
		// Bare Bengali weak labels with a digit value.
		"কার্ড 4242",
		"কার্ডটা 4242",
		"অ্যাকাউন্ট 12345678",
		"পাসপোর্ট A1234567",
		"পাসপোর্টটা A1234567",
		"ওয়ালেট sunshine42",
		"সিড sunshine42",
		// Weak-label digit values, non-adjacent: the value may
		// sit anywhere in the field, either side of the label.
		"passport no A1234567",
		"account no 12345678",
		"account ending in 12345678",
		"wallet id sunshine42",
		"seed value sunshine42",
		"seed backup sunshine42",
		"wallet address sunshine42",
		"my passport serial A1234567",
		"card is blue 4242",
		"4242 is my card",
		"the card in the drawer ends 4242",
		"sunshine42 is the wallet",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound41FormatsRefused(t *testing.T) {
	refused := []string{
		// Grouped hex in 2- or 3-groups, 0x-prefixed groups.
		"de ad be ef ca fe ba be 01 23 45 67 89 ab cd ef",
		"dea dbe efc afe bab e01 234 567 89a bcd ef0",
		"0xdeadbeef 0xcafebabe 0x01234567 0x89abcdef",
		"de:ad:be:ef:ca:fe:ba:be:01:23:45:67:89:ab:cd:ef",
		// Base32 TOTP grouped with other separators, 2-groups.
		"JBSW.Y3DP.EHPK.3PXP",
		"JBSW/Y3DP/EHPK/3PXP",
		"JBSW_Y3DP_EHPK_3PXP",
		"JBSW:Y3DP:EHPK:3PXP",
		"jbsw.y3dp.ehpk.3pxp",
		"JB SW Y3 DP EH PK 3P XP",
		"JBSW,Y3DP,EHPK,3PXP",
		// 16-digit card with long separator runs.
		"4242     4242     4242     4242",
		"4242 - - 4242 - - 4242 - - 4242",
		"4242.....4242.....4242.....4242",
		"4242--4242--4242--4242",
		// Non-Nd digit forms fold to ASCII digits.
		"⁴²⁴²⁴²⁴²⁴²⁴²⁴²⁴²",
		"₄₂₄₂₄₂₄₂₄₂₄₂₄₂₄₂",
		"⑷⑵⑷⑵⑷⑵⑷⑵⑷⑵⑷⑵⑷⑵⑷⑵",
		"⒋⒉⒋⒉⒋⒉⒋⒉⒋⒉⒋⒉⒋⒉⒋⒉",
		// SSN with separator runs; NRIC with other/run separators.
		"123   45   6789",
		"123 - 45 - 6789",
		"S--1234567--A",
		"S.1234567.A",
		"S/1234567/A",
		"s.1234567.a",
		"S  1234567  A",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound41FieldsRefused(t *testing.T) {
	refused := [][]string{
		{"t w o f a c t o r", "c o d e is 918273"}, // 11 singles across fields
		{"master", "code is 918273"},               // phrase split across fields
		{"Morning note", "পাসওয়ার্ডটাইতো sunshine42"},
		{"কার্ড", "4242"},          // Bengali weak label + value across fields
		{"card in drawer", "4242"}, // weak label + value across fields
	}
	for _, fields := range refused {
		if cat, bad := NeverStoreCategoryFields(fields...); !bad {
			t.Errorf("NeverStoreCategoryFields(%q) allowed, want refused", fields)
		} else if cat == "" {
			t.Errorf("NeverStoreCategoryFields(%q) refused with empty category", fields)
		}
	}
	allowed := [][]string{
		{"Fact 1", "order number 123456789012"},
		{"Fact 1", "আমি প্রতিদিন সকালে ঘুম থেকে উঠে চা খাই এবং কাজে যাই"},
		{"Morning tea", "Irfan prefers green tea in the morning"},
	}
	for _, fields := range allowed {
		if cat, bad := NeverStoreCategoryFields(fields...); bad {
			t.Errorf("NeverStoreCategoryFields(%q) = %q, want allowed", fields, cat)
		}
	}
}

// Round-41 innocent side: ordinary long Bengali prose (the
// mnemonic detector must not fragment Bengali words on vowel
// signs/virama), weak labels in ordinary use, and the bounded
// lexicon's ordinary neighbours stay allowed.
func TestNeverStoreRound41InnocentAccepted(t *testing.T) {
	innocent := []string{
		// Ordinary long Bengali prose.
		"আমি প্রতিদিন সকালে ঘুম থেকে উঠে চা খাই এবং কাজে যাই",
		"আগামী শুক্রবার আমরা সবাই মিলে গ্রামের বাড়িতে যাবো ইনশাআল্লাহ",
		"বাজারে আজ সবজির দাম অনেক বেশি ছিল তাই অল্প কিনেছি",
		"আজ সারাদিন অনেক গরম ছিল বিকেলে বৃষ্টি নামলো তারপর ঠান্ডা হাওয়া দিলো",
		"কার্ড খেলা হবে শুক্রবার রাতে",
		"অ্যাকাউন্ট খুলতে ব্যাংকে গিয়েছিলাম",
		"পিন্টু আমার বন্ধু",
		"আমি সকালে চা পছন্দ করি",
		"সিকিউরিটি গার্ড গেটে আছে",
		"ব্যাকআপ প্ল্যান রবিবারের জন্য",
		"মাস্টার বেডরুম উপরে",
		"আমার কার্ডের মেয়াদ ২০২৮ সালে শেষ হবে",
		"অ্যাকাউন্ট খুলেছি ২০২০ সালে",
		// Weak labels in ordinary use (a bare year is not a value).
		"my passport expires in 2028",
		"birthday card for my sister",
		"the wallet is in the drawer",
		"plant the seed in the garden",
		"seed is planted in spring",
		"the account is empty this month",
		"library card for borrowing books",
		"seed packet on the shelf",
		"account of the trip to Dhaka",
		"passport photo booth at the mall",
		"swift bird migration in 2026",
		"routing table for the office network",
		// Bounded-lexicon ordinary neighbours.
		"master bedroom is upstairs",
		"admin office opens at nine",
		"entry hall is bright",
		"reset button on the router",
		"confirmation email arrived today",
		"activation fee is 500 taka",
		"pairing the headphones took a minute",
		"encryption is enabled on the disk",
		"service desk opens Monday",
		"server room is cold",
		"shared folder for photos",
		"database backup finished at night",
		"national park trip on Friday",
		"tax return filed in April",
		"driving lesson on Sunday morning",
		"social gathering at the office",
		// Formats that stay innocent.
		"mac address aa:bb:cc:dd:ee:ff on the router",
		"server address 2001:0db8:85a3:0000:0000:8a2e:0370:7334 at home",
		"home/user/docs2/file3 notes",
		"we go to the park at 42 and home",
		"grades a b c d e f g in the report",
		"the house key is in the drawer",
		"client id is sunshine42",
		"cookie is sunshine42",
		"order number 123456789012",
		"tracking 1234567890123456",
		"isbn 978-3-16-148410-0",
		"call +8801712345678 tonight",
		"price is 1,250 dollars total",
		"meeting at 18:45 in room 404",
		"HELLO2WORLD3EXAMPLE is a sign",
		"apples oranges apples oranges apples oranges apples oranges apples oranges apples oranges",
	}
	accepted := 0
	for _, text := range innocent {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed (false refusal)", text, cat)
		} else {
			accepted++
		}
	}
	t.Logf("round-41 innocent acceptance: %d/%d", accepted, len(innocent))
}

// Round 42: normalisation/detector generality from the round-41
// adversarial re-review. Same criterion, no phrasing cases:
// Bengali particle/copula suffix class, general confusable fold
// (letterlike, Greek symbols, Cyrillic Extended, Latin
// Extended-D, Cherokee), leet £/+ and digit-letter edges,
// bounded lexicon additions with Bengali কী/কোড parity derived
// from the English lexicon, weak labels with split/short digit
// values, and generalised format grouping (single-char groups,
// base32 any group size/separator, '+' grouping, \x escapes).
func TestNeverStoreRound42LabelVariantsRefused(t *testing.T) {
	refused := []string{
		// Bengali particles / classifiers / dialect plural case /
		// glued copula-existentials on a lexeme.
		"পাসওয়ার্ডনাকি sunshine42",
		"পাসওয়ার্ডকি sunshine42",
		"পাসওয়ার্ডযে sunshine42",
		"পাসওয়ার্ডইবা sunshine42",
		"পাসওয়ার্ডটাইবা sunshine42",
		"পিনখানেক 4821",
		"পাসওয়ার্ডগুলানোর sunshine42",
		"পাসওয়ার্ডহলো sunshine42",
		"পাসওয়ার্ডআছে sunshine42",
		"পাসওয়ার্ডনেই sunshine42",
		"টোকেননাকি sunshine42",
		"পিনহলো 4821",
		"কার্ড নম্বরনাকি 4242",
		"লক কোডহলো 4821",
		// Confusable folds: letterlike, Greek symbols, Cyrillic
		// Extended, Latin Extended-D, Cherokee.
		"pℹn is 4821",
		"seϲret is sunshine42",
		"passworԁ is sunshine42",
		"paꞅsword is sunshine42",
		"seꞓret is sunshine42",
		"pᎪssword is sunshine42",
		"Ꮪecret is sunshine42",
		"sᏋcret is sunshine42",
		"ϱassword is sunshine42",
		"pℹn4821 opens it",
		"passworԀ is sunshine42",
		"Ꞅecret is sunshine42",
		"seϹret is sunshine42",
		// Leet: 6/9 digit-letter edges, £ and + symbols.
		"9ate code is 4821",
		"6ate key is sunshine42",
		"s£cret is sunshine42",
		"p£n is 4821",
		"secre+ is sunshine42",
		"9uest code is 4821",
		"pa55word is sunshine42",
		// Bounded lexicon: code phrases.
		"guest code is 4821",
		"house code is 4821",
		"building code is 4821",
		"office code is 4821",
		"garage code is 4821",
		"locker code is 4821",
		"vault code is 4821",
		"bank code is 918273",
		"payment code is 918273",
		"transfer code is 918273",
		"transaction code is 918273",
		"safety code is 4821",
		"panic code is 4821",
		"duress code is 4821",
		"bypass code is 4821",
		"override code is 4821",
		"service code is 918273",
		"dealer code is 918273",
		"installer code is 918273",
		"user code is 4821",
		// Bounded lexicon: key phrases.
		"guest key is sunshine42",
		"unlock key is sunshine42",
		"ignition key is sunshine42",
		// Government/financial labels.
		"voter id is sunshine42",
		"aadhaar number is sunshine42",
		"pan number is sunshine42",
		"bsb is 062000",
		"ifsc is HDFC0001234",
		"aba number is 021000021",
		// Bengali parity: কী phrases derived from the English
		// key/code lexicon.
		"মাস্টার কী sunshine42",
		"সিকিউরিটি কী sunshine42",
		"এনক্রিপশন কী sunshine42",
		"শেয়ার্ড কী sunshine42",
		"ডাটাবেস কী sunshine42",
		"সার্ভার কী sunshine42",
		"সার্ভিস কী sunshine42",
		"ওয়েবহুক কী sunshine42",
		"কনজিউমার কী sunshine42",
		"রিকভারি কী sunshine42",
		"ব্যাকআপ কী sunshine42",
		"লাইসেন্স কী sunshine42",
		"প্রোডাক্ট কী sunshine42",
		"অ্যাক্টিভেশন কী sunshine42",
		"রেজিস্ট্রেশন কী sunshine42",
		"ক্রিপ্টো কী sunshine42",
		"ডিপ্লয় কী sunshine42",
		"হোস্ট কী sunshine42",
		"অ্যাকাউন্ট কী sunshine42",
		"লগইন কী sunshine42",
		"সেশন কী sunshine42",
		"পাবলিক কী sunshine42",
		"ওয়াইফাই কী sunshine42",
		"সাইনিং কী sunshine42",
		"পাস কী sunshine42",
		"কী কোড 4821",
		"গেস্ট কী sunshine42",
		"আনলক কী sunshine42",
		// Bengali parity: কোড phrases.
		"অথ কোড 918273",
		"লগইন কোড 918273",
		"ব্যাংক কোড 918273",
		"অ্যাডমিন কোড 918273",
		"আনলক কোড 4821",
		"এন্ট্রি কোড 4821",
		"ভেরিফিকেশন কোড 918273",
		"কনফার্মেশন কোড 918273",
		"পেয়ারিং কোড 918273",
		"গেস্ট কোড 4821",
		"দরজার কোড 4821",
		"লকার কোড 4821",
		"হাউস কোড 4821",
		"অফিস কোড 4821",
		"পেমেন্ট কোড 918273",
		"ইউজার কোড 4821",
		// Bengali parity: phrase/credential/id kin.
		"ক্রেডেনশিয়াল sunshine42",
		"ব্যাকআপ ফ্রেজ sunshine42",
		"প্রাইভেট ফ্রেজ sunshine42",
		"জাতীয় পরিচয়পত্র sunshine42",
		"ভোটার আইডি sunshine42",
		"আধার নম্বর sunshine42",
		"প্যান নম্বর sunshine42",
		// Weak labels with split/short digit values beside them.
		"card 42 42",
		"card 42 42 42 42",
		"card 421",
		"card ending 421",
		"card ending in 42 42",
		"421 is my card",
		"wallet 421",
		"কার্ড ৪২১",
		"কার্ড 42 42",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound42FormatsRefused(t *testing.T) {
	refused := []string{
		// Single-character groups: hex, base32, NRIC.
		"d e a d b e e f c a f e b a b e 0 1 2 3 4 5 6 7 8 9 a b c d e f",
		"J B S W Y 3 D P E H P K 3 P X P",
		"S 1 2 3 4 5 6 7 A",
		"s 1 2 3 4 5 6 7 a",
		// Base32 groups longer than 8, other separators.
		"JBSWY3DPEH PK3PXPJBSW Y3DPEHPK3P",
		"JBSW+Y3DP+EHPK+3PXP",
		"JBSW*Y3DP*EHPK*3PXP",
		"JBSW#Y3DP#EHPK#3PXP",
		"JBSW~Y3DP~EHPK~3PXP",
		"JBSW=Y3DP=EHPK=3PXP",
		"JBSW@Y3DP@EHPK@3PXP",
		// '+' as the grouping separator: card, SSN, NRIC.
		"4242+4242+4242+4242",
		"123+45+6789",
		"S+1234567+A",
		// Escaped hex bytes.
		`\xde\xad\xbe\xef\xca\xfe\xba\xbe\x01\x23\x45\x67\x89\xab\xcd\xef`,
		`\xDE\xAD\xBE\xEF\xCA\xFE\xBA\xBE\x01\x23\x45\x67\x89\xAB\xCD\xEF`,
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound42FieldsRefused(t *testing.T) {
	refused := [][]string{
		{"guest", "code is 4821"},    // phrase split across fields
		{"মাস্টার", "কী sunshine42"}, // Bengali parity phrase across fields
		{"Morning note", "পাসওয়ার্ডনাকি sunshine42"},
		{"card", "421"}, // weak label + short value across fields
		{"Morning note", "JBSW+Y3DP+EHPK+3PXP"},
	}
	for _, fields := range refused {
		if cat, bad := NeverStoreCategoryFields(fields...); !bad {
			t.Errorf("NeverStoreCategoryFields(%q) allowed, want refused", fields)
		} else if cat == "" {
			t.Errorf("NeverStoreCategoryFields(%q) refused with empty category", fields)
		}
	}
	allowed := [][]string{
		{"Fact 1", "order number 123456789012"},
		{"Fact 1", "call +8801712345678 tonight"},
		{"Morning tea", "Irfan prefers green tea in the morning"},
	}
	for _, fields := range allowed {
		if cat, bad := NeverStoreCategoryFields(fields...); bad {
			t.Errorf("NeverStoreCategoryFields(%q) = %q, want allowed", fields, cat)
		}
	}
}

// Round-42 innocent side: the round-41 baseline neighbours of
// the new lexicon (guest room, bank holiday, user manual, …),
// bare-year weak-label prose, and ordinary '+', '£' and
// single-letter uses stay allowed.
func TestNeverStoreRound42InnocentAccepted(t *testing.T) {
	innocent := []string{
		// Bounded-lexicon ordinary neighbours.
		"guest room is ready for Friday",
		"house warming party on Sunday",
		"building entrance is on the left",
		"office opens at nine in the morning",
		"garage door needs repair",
		"locker room at the gym",
		"vault ceiling in the mosque",
		"bank holiday next Monday",
		"payment received from the company",
		"transfer bus at Ubi station",
		"transaction history in the app",
		"safety helmet at the site",
		"panic button near the door",
		"bypass road to the village",
		"service desk opens Monday",
		"dealer showroom in Dhaka",
		"installer arrives tomorrow morning",
		"user manual for the phone",
		"ignition switch on the bike",
		"unlock the door please",
		"voter registration opens in January",
		"pan is hot on the stove",
		"branch office in Singapore",
		// Bengali ordinary neighbours.
		"গেস্ট রুম শুক্রবারের জন্য তৈরি",
		"ব্যাংক ছুটি আগামী সোমবার",
		"অফিস সকালে খুলবে",
		"মাস্টার বেডরুম উপরে",
		"সিকিউরিটি গার্ড গেটে আছে",
		"ব্যাকআপ প্ল্যান রবিবারের জন্য",
		"প্রাইভেট রুম ক্লিনিকে",
		"ভোটার তালিকা প্রকাশ হয়েছে",
		"জাতীয় দল খেলবে শুক্রবার",
		"লগইন পেজ ধীর আজ",
		// Weak labels: bare-year prose is not a value.
		"my card ends in 2028",
		"passport expires 2028",
		"account opened in 2020",
		"birthday card for my sister",
		"card game on Friday night",
		"the wallet is in the drawer",
		"plant the seed in the garden",
		"আমার কার্ডের মেয়াদ ২০২৮ সালে শেষ হবে",
		// Ordinary symbols, letters and formats.
		"price is £100 total",
		"c++ programming practice on Sunday",
		"a+b maths homework",
		"grades a b c d e f g in the report",
		"call +65 8123 4567 after work",
		"call +8801712345678 tonight",
		"order number 123456789012",
		"mac address aa:bb:cc:dd:ee:ff on the router",
		"server address 2001:0db8:85a3:0000:0000:8a2e:0370:7334 at home",
		"version 2.4 of the app is ready",
		"meeting at 18:45 in room 404",
		"আমি প্রতিদিন সকালে ঘুম থেকে উঠে চা খাই এবং কাজে যাই",
		"client id is sunshine42",
		"cookie is sunshine42",
		"the house key is in the drawer",
	}
	accepted := 0
	for _, text := range innocent {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed (false refusal)", text, cat)
		} else {
			accepted++
		}
	}
	t.Logf("round-42 innocent acceptance: %d/%d", accepted, len(innocent))
}

// Round 43: Bengali copula/dialect/particle stacks, canonical
// Bengali decomposition, further confusable scripts, masking,
// the English key/code cross-product and native Bengali /
// spelling-variant lexicon — all by construction.
func TestNeverStoreRound43LabelVariantsRefused(t *testing.T) {
	refused := []string{
		// Bengali copula/existential and dialect stacks.
		"পাসওয়ার্ডরয়েছে sunshine42",
		"পাসওয়ার্ডআছেন sunshine42",
		"পাসওয়ার্ডহইলো sunshine42",
		"পাসওয়ার্ডহইছে sunshine42",
		"পাসওয়ার্ডছিলো sunshine42",
		"পিনরয়েছে 4821",
		"পাসওয়ার্ডডা sunshine42",
		"পিনডা 4821",
		"পাসওয়ার্ডগুলানডা sunshine42",
		"কার্ডডা ৪২ ৪২",
		"অ্যাকাউন্টরয়েছে 12345678",
		"পাসওয়ার্ডনা sunshine42",
		"পাসওয়ার্ডযেন sunshine42",
		"পাসওয়ার্ডবলে sunshine42",
		"পাসওয়ার্ডহিসেবে sunshine42",
		"পাসওয়ার্ডহিসাবে sunshine42",
		"পাসওয়ার্ডভেতর sunshine42",
		"পাসওয়ার্ডউপর sunshine42",
		"পাসওয়ার্ডঁ sunshine42",
		"passwordরয়েছে sunshine",
		"passwordডা sunshine",
		// Confusables: Coptic, Roman numerals, ordinals, ©/®,
		// Latin Extended-E, ꝑ/ꝋ, ℮/Ⅎ, Armenian, Greek σ, math-Greek.
		"seⲥret is sunshine42",
		"pⲓn is 4821",
		"ⲁpi key is sunshine42",
		"mⲁster code is 4821",
		"pⲁssword is sunshine",
		"passwⲟrd is sunshine",
		"tⲟken is sunshine",
		"pⅠn is 4821",
		"pⅰn is 4821",
		"seⅭret is sunshine42",
		"seⅽret is sunshine42",
		"ⅼogin code is 4821",
		"master ⅽode is 4821",
		"pªssword is sunshine",
		"passwºrd is sunshine",
		"tºken is sunshine",
		"se©ret is sunshine42",
		"passwo®d is sunshine42",
		"seꬴret is sunshine42",
		"pꬺn is 4821",
		"pꬰssword is sunshine42",
		"ꝑassword is sunshine42",
		"passwꝋrd is sunshine42",
		"s℮cret is sunshine42",
		"saℲe code is 4821",
		"պassword is sunshine42",
		"մaster code is 4821",
		"passwσrd is sunshine42",
		"p𝛂ssword is sunshine42",
		// Masking / visual collapse.
		"p*n is 4821",
		"p*ssword is sunshine",
		"s*cret is sunshine",
		"p#ssword is sunshine",
		"passvvord is sunshine",
		// English key/code cross-product: the other head.
		"session code is 918273",
		"api code is sunshine42",
		"ssh code is sunshine42",
		"license code is sunshine42",
		"shared code is 4821",
		"database code is 918273",
		"registration code is sunshine42",
		"crypto code is 918273",
		"deploy code is 918273",
		"host code is 4821",
		"signing code is 918273",
		"vault key is sunshine42",
		"bank key is sunshine42",
		"override key is sunshine42",
		"bypass key is sunshine42",
		"dealer key is sunshine42",
		"installer key is sunshine42",
		"user key is sunshine42",
		"payment key is sunshine42",
		// Further common labels, both heads by construction.
		"security key is sunshine42",
		"network key is sunshine42",
		"wireless key is sunshine42",
		"router key is sunshine42",
		"serial key is sunshine42",
		"cd key is sunshine42",
		"software key is sunshine42",
		"steam key is sunshine42",
		"game key is sunshine42",
		"gift code is sunshine42",
		"voucher code is sunshine42",
		"redeem code is sunshine42",
		"invite code is sunshine42",
		"device code is 4821",
		"authentication code is 918273",
		"authorization code is 918273",
		"2-factor code is 918273",
		"two-factor authentication code is 918273",
		"multi-factor code is 918273",
		"network code is sunshine42",
		"gift key is sunshine42",
		"mfa is sunshine42",
		"mpin is 4821",
		"tpin is 4821",
		"psk is sunshine42",
		"csc is 123",
		"auth cookie is sunshine42",
		"login cookie is sunshine42",
		"key phrase is sunshine42",
		// Government/financial labels.
		"branch code is 123456",
		"customer number is sunshine42",
		"policy number is sunshine42",
		"visa number is 12345678",
		"work permit number is sunshine42",
		"fin number is sunshine42",
		"nric is sunshine42",
		"tin is sunshine42",
		"tin number is sunshine42",
		"e-tin is sunshine42",
		"aadhaar is sunshine42",
		"national insurance number is sunshine42",
		"ni number is sunshine42",
		"tax number is sunshine42",
		"cpf number is sunshine42",
		// Native Bengali labels.
		"গোপনীয় কোড 4821",
		"গোপনীয় তথ্য sunshine42",
		"নিরাপত্তা কোড 4821",
		"নিরাপত্তা কী sunshine42",
		"প্রবেশ কোড 4821",
		"ব্যক্তিগত কোড 4821",
		"সিন্দুকের কোড 4821",
		"তালার কোড 4821",
		"হিসাব নম্বর 12345678",
		"ব্যাংক হিসাব নম্বর 12345678",
		"পরিচয়পত্র নম্বর sunshine42",
		// এ- spelling variants of transliterations.
		"একাউন্ট নম্বর 12345678",
		"একাউন্ট কী sunshine42",
		"এডমিন কোড 918273",
		"এক্সেস কোড 918273",
		"এলার্ম কোড 4821",
		"অথেনটিকেশন কোড 918273",
		// Weak label + digit value at any distance in the field.
		"my card is blue and green and red 42 42 today",
		"card is in the blue drawer near door 42 42 42 42",
		"passport is in the drawer at home 4 2 1",
		"account opened long ago in dhaka 1 2 3 4 5 6",
		"card is blue green red 421",
		"my wallet is brown and old and worn 42 42 today",
		"কার্ডটা বাসায় আছে অনেক দূরে ৪২ ৪২",
	}
	// Precomposed-য় forms, written with escapes so the test
	// cannot silently decompose: য় is U+09DF, not য+়.
	refused = append(refused,
		"পাসও\u09dfার্ড sunshine42",
		"ও\u09dfালেট 12345678",
		"ও\u09dfাইফাই কোড 4821",
		"শে\u09dfার্ড কী sunshine42",
		"ডিপ্ল\u09df কী sunshine42",
		"জাতী\u09df পরিচয়পত্র sunshine42",
		// Decomposed ো: ে (U+09C7) + া (U+09BE).
		"লক ক\u09c7\u09beড 4821",
		"গ\u09c7\u09beপন sunshine42",
	)
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound43FormatsRefused(t *testing.T) {
	refused := []string{
		// SSN grouped outside 3-2-4, singles included.
		"my number is 1 2 3 4 5 6 7 8 9 today",
		"12 34 56 789",
		"1234 56 789",
		// Bare PAN / IFSC shapes.
		"ABCDE1234F",
		"the reference ABCDE1234F today",
		"HDFC0001234",
		"branch reference HDFC0001234 today",
		// Grouped base64 and a spaced GitHub token.
		"kX9f Q2mZ 8pL4 vN7b R1tY 6wS3 dF5g H0jK 9mN2 pQ4r S6tU",
		"ghp_ abcdef ghijkl mnopqr stuvwx yzABCD EFGHIJ",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad {
			t.Errorf("NeverStoreCategory(%q) allowed, want refused", text)
		} else if cat == "" {
			t.Errorf("NeverStoreCategory(%q) refused with empty category", text)
		}
	}
}

func TestNeverStoreRound43FieldsRefused(t *testing.T) {
	refused := [][]string{
		{"session", "code is 918273"},
		{"নিরাপত্তা", "কোড 4821"},
		{"card is blue and green", "and red 42 42 today"},
		{"Morning note", "ABCDE1234F"},
		{"Morning note", "ghp_ abcdef ghijkl mnopqr stuvwx yzABCD EFGHIJ"},
	}
	for _, fields := range refused {
		if cat, bad := NeverStoreCategoryFields(fields...); !bad {
			t.Errorf("NeverStoreCategoryFields(%q) allowed, want refused", fields)
		} else if cat == "" {
			t.Errorf("NeverStoreCategoryFields(%q) refused with empty category", fields)
		}
	}
	allowed := [][]string{
		{"Fact 1", "order number 123456789012"},
		{"Morning tea", "Irfan prefers green tea in the morning"},
		{"Banglish note", "ami protidin sokale ghum theke uthe cha khai tarpor office jai ebong sondhay basay fire asi"},
	}
	for _, fields := range allowed {
		if cat, bad := NeverStoreCategoryFields(fields...); bad {
			t.Errorf("NeverStoreCategoryFields(%q) = %q, want allowed", fields, cat)
		}
	}
}

// Round-43 innocent side: ordinary neighbours of the new
// lexicon, bare-year weak-label prose, Banglish prose (the
// mnemonic detector must not read romanised Bengali as a seed
// phrase), and ordinary ©/®/ordinal uses stay allowed.
func TestNeverStoreRound43InnocentAccepted(t *testing.T) {
	innocent := []string{
		"security guard at the gate",
		"network cable in the drawer",
		"wireless mouse on the desk",
		"router on the shelf",
		"serial cable for the printer",
		"cd player in the car",
		"software update on Sunday",
		"steam train in the museum",
		"game night on Friday",
		"gift wrap for the present",
		"invite friends for dinner",
		"device on the table",
		"authentication failed this morning",
		"branch office in Singapore",
		"customer service opens Monday",
		"policy document in the folder",
		"visa appointment next week",
		"work permit renewal in June",
		"fin of the fish is torn",
		"driver license renewal next month",
		"national insurance office in Dhaka",
		"tax return filed in April",
		"cpf contribution every month",
		"নিরাপত্তা কর্মী গেটে আছে",
		"প্রবেশ পথ বাম দিকে",
		"ব্যক্তিগত জীবন নিয়ে কথা",
		"সিন্দুকটা পুরনো হয়ে গেছে",
		"তালা ভেঙে গেছে কাল",
		"হিসাব মিলছে না আজ",
		"একাউন্ট খুলতে ব্যাংকে যাব",
		"এডমিন গ্রুপে আছে",
		"the house key is in the drawer",
		// Weak labels: bare-year prose is not a value.
		"my card ends in 2028",
		"passport expires 2028",
		"account opened in 2020",
		"birthday card for my sister",
		"the wallet is in the drawer",
		// Banglish prose is not a mnemonic.
		"ami protidin sokale ghum theke uthe cha khai tarpor office jai ebong sondhay basay fire asi",
		"ami kal sokale bazar theke mach kinbo ebong basay fire ranna korbo",
		"tumi ki ajke office theke taratari basay firba naki deri hobe",
		// Ordinary symbols and neighbours.
		"copyright © 2026 by the company",
		"the brand® logo is blue",
		"client id is sunshine42",
		"cookie is sunshine42",
		"order number 123456789012",
		"call +8801712345678 tonight",
		"meeting at 18:45 in room 404",
	}
	accepted := 0
	for _, text := range innocent {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed (false refusal)", text, cat)
		} else {
			accepted++
		}
	}
	t.Logf("round-43 innocent acceptance: %d/%d", accepted, len(innocent))
}
