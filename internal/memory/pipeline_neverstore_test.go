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
