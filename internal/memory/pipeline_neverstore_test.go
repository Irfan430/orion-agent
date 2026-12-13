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
