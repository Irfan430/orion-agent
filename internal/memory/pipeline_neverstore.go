package memory

import (
	"strings"
	"unicode"
)

// Prose label scan (fix rounds 3-6, P1-1S/P1-1T/P1-1U/P1-1V): structural, not
// a phrasing enumeration. If a credential/ID label appears —
// including generic "<modifier> code/key" labels (gate/security/
// door/unlock/confirmation/wifi code/key) and Bengali ওটিপি/গোপন
// কোড — the scan looks at bounded windows on BOTH sides of the
// label: value-first statements ("sunshine is my wifi password",
// "use sunshine as my password", "sunshine আমার পাসওয়ার্ড")
// refuse just as label-first ones do, and a comma/semicolon does
// not shield a trailing value fragment in the same statement
// ("password is hard, sunshine"). The forward window refuses when
// ANY value-like token appears there — a non-function word, a
// digit-bearing token, or a quoted value — regardless of the
// introducer words in between ("is set to", "is now", "is the",
// "becomes", "হলো", "হবে", Bengali টি/টা suffixes on the label).
// Introducers/connectors/function words are skipped, never judged,
// so no introducer phrasing can walk a value past the scan.
//
// Innocent only when clearly no value is stated: the label is a
// modifier/topic ("password manager/policy", "secret recipe"), a
// topic phrase ("password for the wifi is hard…"), a location/agent
// phrase ("cvv is on the back of the card", "set by the admin"), a
// length description ("PIN is 4 digits long"), or a predicate
// mention ("password is hard to remember", "pin is required",
// "passport expires in 2028", "otp is sent to my phone") — and even
// a predicate mention refuses if a connector+value follows in the
// same clause ("otp sent to my phone is 918273") or the predicate
// is directly followed by a noun, which is a multiword value
// ("password is set to hard sunshine"). Ambiguous shapes refuse:
// a false refusal costs one rephrasing, a false store puts a
// credential in memory forever.

// normalizeBengaliDigits maps Bengali digits ০-৯ to ASCII so digit
// detectors see "৪৮২১" as 4821.
func normalizeBengaliDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '০' && r <= '৯' {
			return '0' + (r - '০')
		}
		return r
	}, s)
}

type scanToken struct {
	text   string
	lower  string
	symbol bool
	// start/end are byte offsets in the scanned text
	// (fix round 28): a spaced hyphen is a fragment
	// separator ("zorblax - sunshine"), an unspaced
	// one is a compound ("sess-4821", "morning-tea").
	start, end int
}

func scanTokens(text string) []scanToken {
	var out []scanToken
	var cur []rune
	curStart := 0
	flush := func(end int) {
		if len(cur) > 0 {
			t := string(cur)
			out = append(out, scanToken{text: t, lower: strings.ToLower(t),
				start: curStart, end: end})
			cur = nil
		}
	}
	for i, r := range text {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			if len(cur) == 0 {
				curStart = i
			}
			cur = append(cur, r)
		case strings.ContainsRune(":=—–-.,;!?/()[]{}>|\"'“”।~+\\#@*<", r):
			flush(i)
			out = append(out, scanToken{text: string(r), lower: string(r),
				symbol: true, start: i, end: i + len(string(r))})
		default:
			flush(i)
		}
	}
	flush(len(text))
	return out
}

// labelKind groups labels by how their value is judged.
type labelKind int

const (
	labelCred labelKind = iota // password/credentials/key: word or passphrase value
	labelPIN                   // numeric code, grouped digits allowed
	labelOTP                   // short alphanumeric code
	labelSeed                  // seed/mnemonic phrase
	labelID                    // government/financial identifier value
)

type secretLabel struct {
	seq      []string
	kind     labelKind
	category string
	// ID thresholds: joined value length / digit count that refuse.
	minLen    int
	minDigits int
}

var secretLabels = []secretLabel{
	{[]string{"one", "time", "password"}, labelOTP, "credential", 0, 0},
	{[]string{"one", "time", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"verification", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"authentication", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"auth", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"2fa", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"secret", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"reset", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"recovery", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"access", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"login", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"login", "credentials"}, labelCred, "credential", 0, 0},
	{[]string{"api", "key"}, labelCred, "credential", 0, 0},
	{[]string{"access", "token"}, labelCred, "credential", 0, 0},
	{[]string{"access", "key"}, labelCred, "credential", 0, 0},
	{[]string{"auth", "token"}, labelCred, "credential", 0, 0},
	{[]string{"secret", "key"}, labelCred, "credential", 0, 0},
	{[]string{"private", "key"}, labelCred, "credential", 0, 0},
	{[]string{"recovery", "key"}, labelCred, "credential", 0, 0},
	{[]string{"client", "secret"}, labelCred, "credential", 0, 0},
	{[]string{"pass", "phrase"}, labelCred, "credential", 0, 0},
	{[]string{"screen", "lock"}, labelCred, "credential", 0, 0},
	{[]string{"lock", "screen"}, labelCred, "credential", 0, 0},
	{[]string{"pattern", "lock"}, labelCred, "credential", 0, 0},
	{[]string{"phone", "lock"}, labelCred, "credential", 0, 0},
	{[]string{"unlock", "pattern"}, labelCred, "credential", 0, 0},
	{[]string{"lock", "pattern"}, labelCred, "credential", 0, 0},
	{[]string{"লক", "স্ক্রিন"}, labelCred, "credential", 0, 0},
	{[]string{"স্ক্রিন", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"প্যাটার্ন", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"লক", "প্যাটার্ন"}, labelCred, "credential", 0, 0},
	{[]string{"ফোন", "লক"}, labelCred, "credential", 0, 0},
	// Bengali lock possessives/compounds (fix round 7, P1-1W):
	// ফোনের/মোবাইলের/দরজার/গেটের লক, মোবাইল লক, স্ক্রিনলক.
	// Bare লক with a possessive modifier or টা/টি suffix is
	// judged in bengaliLockLabelAt.
	{[]string{"ফোনের", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"মোবাইলের", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"দরজার", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"গেটের", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"স্ক্রিনের", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"মোবাইল", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"দরজা", "লক"}, labelCred, "credential", 0, 0},
	{[]string{"স্ক্রিনলক"}, labelCred, "credential", 0, 0},
	{[]string{"ফোনলক"}, labelCred, "credential", 0, 0},
	{[]string{"মোবাইললক"}, labelCred, "credential", 0, 0},
	{[]string{"seed", "phrase"}, labelSeed, "credential", 0, 0},
	{[]string{"mnemonic", "phrase"}, labelSeed, "credential", 0, 0},
	{[]string{"recovery", "phrase"}, labelSeed, "credential", 0, 0},
	{[]string{"national", "identity"}, labelID, "government-id", 8, 8},
	{[]string{"national", "id"}, labelID, "government-id", 8, 8},
	{[]string{"identity", "card"}, labelID, "government-id", 8, 8},
	{[]string{"driving", "licence"}, labelID, "government-id", 6, 1},
	{[]string{"driving", "license"}, labelID, "government-id", 6, 1},
	{[]string{"work", "permit"}, labelID, "government-id", 6, 6},
	{[]string{"social", "security"}, labelID, "government-id", 9, 9},
	{[]string{"tax", "id"}, labelID, "government-id", 6, 6},
	{[]string{"e", "tin"}, labelID, "government-id", 6, 6},
	{[]string{"bank", "account"}, labelID, "financial-account", 8, 8},
	{[]string{"credit", "card"}, labelID, "credit-card", 12, 12},
	{[]string{"debit", "card"}, labelID, "credit-card", 12, 12},
	{[]string{"password"}, labelCred, "credential", 0, 0},
	{[]string{"passwd"}, labelCred, "credential", 0, 0},
	{[]string{"passphrase"}, labelCred, "credential", 0, 0},
	{[]string{"screenlock"}, labelCred, "credential", 0, 0},
	{[]string{"passcode"}, labelCred, "credential", 0, 0},
	{[]string{"pwd"}, labelCred, "credential", 0, 0},
	{[]string{"credentials"}, labelCred, "credential", 0, 0},
	{[]string{"credential"}, labelCred, "credential", 0, 0},
	{[]string{"পাসওয়ার্ড"}, labelCred, "credential", 0, 0},
	{[]string{"পাসকোড"}, labelCred, "credential", 0, 0},
	{[]string{"গোপন", "কোড"}, labelOTP, "credential", 0, 0},
	{[]string{"ওটিপি"}, labelOTP, "credential", 0, 0},
	{[]string{"গোপন"}, labelCred, "credential", 0, 0},
	{[]string{"secret"}, labelCred, "credential", 0, 0},
	{[]string{"token"}, labelCred, "credential", 0, 0},
	{[]string{"pin"}, labelPIN, "credential", 0, 0},
	{[]string{"পিন"}, labelPIN, "credential", 0, 0},
	{[]string{"cvv"}, labelPIN, "credential", 0, 0},
	{[]string{"cvc"}, labelPIN, "credential", 0, 0},
	{[]string{"otp"}, labelOTP, "credential", 0, 0},
	{[]string{"mnemonic"}, labelSeed, "credential", 0, 0},
	{[]string{"nid"}, labelID, "government-id", 8, 8},
	{[]string{"passport"}, labelID, "government-id", 6, 1},
	{[]string{"nric"}, labelID, "government-id", 6, 1},
	{[]string{"fin"}, labelID, "government-id", 6, 1},
	{[]string{"tin"}, labelID, "government-id", 6, 6},
	{[]string{"ssn"}, labelID, "government-id", 9, 9},
	{[]string{"iban"}, labelID, "financial-account", 12, 2},
	{[]string{"account"}, labelID, "financial-account", 8, 8},
	{[]string{"routing"}, labelID, "financial-account", 9, 9},
	{[]string{"card"}, labelID, "credit-card", 12, 12},
}

// labelModifiers immediately after a label change what the phrase
// names ("password manager/policy/field", "passport office/photo"):
// the following value is about that thing, not the secret itself.
var labelModifiers = map[string]bool{
	"manager": true, "policy": true, "field": true, "strength": true,
	"length": true, "requirement": true, "requirements": true,
	"hint": true, "question": true, "office": true, "expiry": true,
	"expiration": true, "form": true, "page": true, "screen": true,
	"photo": true, "holder": true, "cover": true, "gesture": true,
	"board": true, "economy": true, "recovery": true,
	"panel": true, "problem": true, "issue": true, "concern": true,
	"colour": true, "color": true, "type": true, "status": true,
	"lock": true, "reader": true, "scanner": true, "prompt": true,
	"app": true, "system": true, "validity": true,
	"duration": true, "lifetime": true, "attempts": true,
	"attempt": true, "history": true, "session": true,
	"কথা": true, "তথ্য": true, "বিষয়": true, "প্যানেল": true,
}

// topicNouns name the channel/artefact a label mention is about
// ("password reset email arrived", "otp sms arrived"): innocent
// unless a connector+value or digit value follows in the clause.
var topicNouns = map[string]bool{
	"email": true, "sms": true, "message": true, "link": true,
	"request": true, "inbox": true, "notification": true,
	"এসএমএস": true, "এসএমএসে": true, "মেসেজ": true,
	"ইমেইল": true, "ইমেইলে": true, "নোটিফিকেশন": true,
	"সময়": true, "স্ক্রিন": true, "স্ক্রিনে": true,
}

// secretModifiers: adjectival "secret" before an ordinary noun is
// prose, not a credential ("secret recipe/ingredient/santa").
var secretModifiers = map[string]bool{
	"recipe": true, "ingredient": true, "santa": true, "garden": true,
	"sauce": true, "menu": true, "weapon": true, "society": true,
	"admirer": true, "agent": true, "service": true, "police": true,
}

// connectorWords join a label to its value; they are skipped, and
// whatever value-like token follows them is judged.
var connectorWords = map[string]bool{
	"is": true, "are": true, "was": true, "were": true,
	"becomes": true, "became": true, "becoming": true,
	"হলো": true, "হবে": true, "হয়": true, "হচ্ছে": true,
	"হল": true, "আছে": true,
}

// functionWords / introducerWords / determiners / pronouns are
// never a value themselves and never shield one: the scan skips
// them all and judges the first value-like token after them,
// however many intervene ("has been set to", "is now the").
var functionWords = map[string]bool{
	"to": true, "in": true, "for": true, "at": true, "on": true,
	"with": true, "from": true, "by": true, "of": true,
	"until": true, "and": true, "or": true, "as": true,
	"into": true, "than": true, "under": true, "inside": true, "behind": true,
	"near": true, "within": true, "via": true, "per": true,
	// Prepositions/conjunctions are grammar, never a verb
	// slot or value ("ledger after the same finding…",
	// "stays quiet unless the finding…", fix round 13).
	"after": true, "before": true, "during": true,
	"through": true, "against": true, "between": true,
	"among": true, "across": true, "along": true,
	"around": true, "beyond": true, "without": true,
	"upon": true, "onto": true, "over": true,
	"above": true, "below": true, "beside": true,
	"beneath": true, "underneath": true, "toward": true,
	"towards": true, "since": true, "till": true,
	"unless": true, "whenever": true, "wherever": true,
	"whereas": true, "because": true, "although": true,
	"while": true, "if": true, "then": true, "but": true,
	"yet": true, "therefore": true, "thus": true,
	"hence": true, "meanwhile": true, "otherwise": true,
	"instead": true, "besides": true, "moreover": true,
	"furthermore": true, "nevertheless": true,
	"nonetheless": true, "regardless": true,
	"despite": true, "about": true,
	"জন্য": true, "এর": true, "হিসেবে": true,
}

var introducerWords = map[string]bool{
	"set": true, "now": true, "currently": true, "presently": true,
	"has": true, "have": true, "had": true, "will": true,
	"would": true, "should": true, "must": true, "can": true,
	"could": true, "may": true, "might": true, "been": true,
	"being": true, "be": true, "not": true, "never": true,
	"no": true, "very": true, "really": true, "quite": true,
	"so": true, "too": true, "just": true, "please": true,
	"much": true, "far": true, "less": true, "more": true,
	"এখন": true, "বর্তমানে": true, "আর": true,
}

var determiners = map[string]bool{
	"the": true, "a": true, "an": true, "my": true, "your": true,
	"his": true, "her": true, "their": true, "our": true,
	"this": true, "that": true, "these": true, "those": true,
	"its": true, "আমার": true, "তোমার": true, "তার": true,
}

var pronouns = map[string]bool{
	"i": true, "you": true, "he": true, "she": true, "it": true,
	"we": true, "they": true, "me": true, "him": true,
	"us": true, "them": true, "what": true, "which": true,
	"who": true, "whom": true, "whose": true, "where": true,
	"when": true, "why": true, "how": true,
}

// predicateWords turn a label mention into ordinary prose when no
// value follows them ("hard to remember", "required for login",
// "expires in 2028", "sent to my phone", "valid until Friday").
// A predicate directly followed by a noun is a multiword value
// instead ("set to hard sunshine", "correct horse…").
var predicateWords = map[string]bool{
	"hard": true, "easy": true, "huge": true, "simple": true, "difficult": true,
	"difficulty": true, "ease": true,
	"memorable": true, "weak": true, "strong": true, "short": true,
	"long": true, "personal": true, "unique": true,
	"temporary": true, "permanent": true, "required": true,
	"expires": true, "expiring": true, "expired": true,
	"valid": true, "invalid": true, "stored": true, "kept": true,
	"written": true, "sent": true, "received": true,
	"entered": true, "saved": true, "changed": true, "reset": true,
	"updated": true, "switched": true, "rotated": true,
	"forgotten": true, "missing": true, "locked": true,
	"present": true, "absent": true,
	"protected": true, "visible": true, "hidden": true,
	"shown": true, "withheld": true, "retained": true,
	"issued": true, "generated": true, "created": true,
	"enabled": true, "disabled": true, "active": true,
	"inactive": true, "configured": true, "unset": true,
	"strict": true, "safe": true, "correct": true,
	"incorrect": true, "wrong": true, "right": true,
	"same": true, "different": true, "new": true, "old": true,
	"accepted": true, "rejected": true, "reused": true,
	"shared": true, "checked": true, "checking": true,
	"broken": true, "arrived": true, "arrive": true,
	"arrives": true, "expire": true, "lost": true, "found": true,
	"known": true, "unknown": true, "works": true,
	"working": true, "failed": true, "fails": true,
	"needed": true, "available": true, "messy": true,
	"clean": true, "readable": true, "legacy": true,
	"formal": true, "casual": true, "remember": true,
	"forgot": true, "আসে": true, "এসেছে": true, "আসবে": true,
	"কঠিন": true, "সহজ": true, "নিরাপদ": true,
	"শক্তিশালী": true, "দুর্বল": true, "মনে": true, "নেই": true,
	"ভুলে": true, "গেছি": true, "গেছে": true,
	"turned": true, "turns": true, "turning": true,
	"switches": true, "switching": true,
	"secure": true, "insecure": true,
	"shows": true, "showing": true,
	"displays": true, "displaying": true, "safer": true,
	"stronger": true, "weaker": true, "longer": true,
	"shorter": true, "easier": true, "harder": true,
	"better": true, "worse": true,
	// Status/descriptive values (fix round 16, P2):
	// "verification: pending", "broadband: slow",
	// "house: big", "gmail: full" state no credential.
	"pending": true, "slow": true, "fast": true,
	"installed": true,
	// Status predicates (fix round 18, P2): "vpn:
	// connected", "proxy: off", "wan: down",
	// "access is denied" state no credential.
	"connected": true, "disconnected": true,
	"off": true, "down": true, "up": true,
	"open": true, "closed": true,
	"denied": true, "granted": true,
	"revoked": true, "suspended": true,
	"dormant": true, "frozen": true,
	"verified": true, "unverified": true,
	"free": true, "paid": true, "limited": true,
	"unlimited": true, "restricted": true,
	"approved":  true,
	"automatic": true, "default": true,
	// Status values (fix round 19, P2): "bluetooth:
	// paired", "sim: prepaid", "entrance: blocked".
	"paired": true, "unpaired": true, "bonded": true,
	"prepaid": true, "postpaid": true, "blocked": true,
	"barred": true, "roaming": true,
	"static": true, "dynamic": true,
	"unplugged": true, "plugged": true,
	"complete": true, "finished": true, "done": true,
	"full": true, "empty": true, "big": true,
	"small": true, "large": true, "tiny": true,
	"current": true,
	// Status values (fix round 17, P2): "auth: ok"
	// states no credential.
	"ok": true, "okay": true,
	// Status/descriptive values (fix round 22, P2):
	// "uuid/iccid: ready", "my approval is refused",
	// "the gate's beep is melodic", "my doorbell is
	// loud", "my input is welcome" state no credential.
	"ready": true, "refused": true, "melodic": true,
	"loud": true, "welcome": true, "expensive": true,
	"cheap": true,
	// Descriptive complements (fix round 23, P2):
	// "my badge is shiny", "my wristband is tight",
	// "my membership is yearly", "my ringtone is
	// cheerful", "the gate's parting is sad" state
	// no credential.
	"shiny": true, "tight": true, "tangled": true,
	"yearly": true, "cheerful": true, "gentle": true,
	"sad": true, "polished": true, "loose": true,
	"knotted": true, "monthly": true, "annual": true,
	"mellow": true, "soft": true, "scratched": true,
	"snug": true, "late": true, "early": true,
	// Descriptive complements (fix round 24, P2):
	// appearance/condition, texture, sound, emotion,
	// duration and terrain complements state no
	// credential ("my badge is dull", "my membership
	// is lifetime", "the last leg is steep").
	"dull": true, "matte": true, "tarnished": true,
	"faded": true, "frayed": true, "worn": true,
	"torn": true, "rusty": true, "corroded": true,
	"stamped": true, "embossed": true,
	"lifetime": true, "lifelong": true,
	"jazzy": true, "bluesy": true, "faint": true,
	"hollow": true, "tearful": true, "joyful": true,
	"kind": true, "steep": true, "hilly": true,
	"tiring": true, "generous": true,
	"refundable": true, "sore": true,
	"চালু": true, "বন্ধ": true, "দেখায়": true, "দেখাচ্ছে": true,
	"ভালো": true, "খারাপ": true, "ভাঙা": true, "নতুন": true,
	"পুরনো": true, "শক্ত": true, "নষ্ট": true, "ঠিক": true,
}

// descriptiveComplementWords are the descriptive/status
// complements that state the object, not a credential, in
// possessive/label noun phrases ("my badge is dull", "my
// membership is lifetime", "chassis number: stamped").
// The family is semantic (appearance/condition, texture,
// sound, emotion, duration, terrain), and
// isDescriptiveComplement adds the adjective morphology
// (-ful/-less/-ous/-ish/-like/-y/-ed participles), so a
// fresh descriptive complement allows without enumerating
// every adjective (fix round 24, P2).
var descriptiveComplementWords = map[string]bool{
	"blue": true, "red": true, "green": true,
	"black": true, "white": true, "yellow": true,
	"orange": true, "purple": true, "pink": true,
	"brown": true, "grey": true, "gray": true,
	"beautiful": true, "musical": true,
	"pleasant": true, "pretty": true, "lovely": true,
	"loud": true, "quiet": true, "melodic": true,
	"expired": true, "active": true, "valid": true,
	"expensive": true, "cheap": true, "broken": true,
	"ready": true, "refused": true, "warm": true,
	"shiny": true, "tight": true, "tangled": true,
	"yearly": true, "cheerful": true, "gentle": true,
	"sad": true, "polished": true, "loose": true,
	"knotted": true, "monthly": true, "annual": true,
	"mellow": true, "soft": true, "scratched": true,
	"snug": true, "late": true, "early": true,
	"small": true, "tiny": true, "new": true,
	"lost": true, "muted": true, "stopped": true,
	"silenced": true, "snoozed": true, "updated": true,
	"dull": true, "matte": true, "tarnished": true,
	"faded": true, "frayed": true, "worn": true,
	"torn": true, "rusty": true, "corroded": true,
	"stamped": true, "embossed": true,
	"lifetime": true, "lifelong": true,
	"jazzy": true, "bluesy": true, "faint": true,
	"hollow": true, "tearful": true, "joyful": true,
	"kind": true, "steep": true, "hilly": true,
	"tiring": true, "generous": true,
	"refundable": true, "sore": true, "checked": true,
	// Fix round 25 (P2): material/pitch/length.
	"plastic": true, "metal": true, "brass": true,
	"bronze": true, "copper": true, "steel": true,
	"leather": true, "glass": true, "low": true,
	"wooden": true, "iron": true, "golden": true,
	"high": true, "brief": true, "competitive": true,
	"popular": true, "tall": true, "efficient": true,
	"yes": true, "no": true,
	"pending": true, "unknown": true, "missing": true,
	"present": true, "absent": true,
	// Fix round 26 (P2): character/brightness/weight/
	// sharpness complements ("the candid is honest",
	// "my security key is black", "the vivid is
	// bright", "my solid is heavy").
	"honest": true, "truthful": true, "sincere": true,
	"frank": true, "bright": true, "heavy": true,
	"sharp": true, "shy": true, "voluntary": true,
	"peaceful": true, "noble": true,
	// Fix round 28 (P2): basic physical-state
	// adjectives ("the sky is clear", "the soup is
	// hot", "my hands are cold", "the river is
	// wide") describe the subject, not a value.
	"clear": true, "hot": true, "cold": true,
	// Fix round 33 (P2): basic state adjectives
	// ("keeps me calm/awake/alive/sane").
	"calm": true, "awake": true, "alive": true,
	"sane": true, "fit": true,
	"wide": true, "cool": true, "dry": true,
	"wet": true, "deep": true, "narrow": true,
	"thick": true, "thin": true, "rough": true,
	"smooth": true, "fresh": true, "charging": true,
}

func isDescriptiveComplement(w string) bool {
	if descriptiveComplementWords[w] || predicateWords[w] {
		return true
	}
	if len(w) < 4 {
		return false
	}
	// Adjective morphology: a participial/derived
	// adjective complement ("frayed", "rusty",
	// "tearful", "muffled") describes the object.
	for _, suf := range []string{"ful", "less", "ous", "ish", "like", "ive", "ent", "ant", "ed", "y", "ible", "able"} {
		if strings.HasSuffix(w, suf) {
			return true
		}
	}
	return false
}

// isDescriptiveComplementToken is isDescriptiveComplement
// for a token that may carry manufactured concatenation
// residue from derived-field joins (fix round 24, P2):
// "shinymy" (shiny + my), "sadthe", "shinyshiny" and the
// capital-boundary "shinyBadge" are the descriptive
// complement with the next field's first word spliced
// on, not a stated value. A lowercase content-word
// remainder ("shinysunshine") is not descriptive.
func isDescriptiveComplementToken(text, lower string) bool {
	if isDescriptiveComplement(lower) {
		return true
	}
	for p := range descriptiveComplementWords {
		if len(p) < 3 || !strings.HasPrefix(lower, p) {
			continue
		}
		r := lower[len(p):]
		if r == "" {
			continue
		}
		if functionWords[r] || determiners[r] ||
			pronouns[r] || connectorWords[r] ||
			descriptiveComplementWords[r] {
			return true
		}
		// Capital boundary in the original text:
		// the splice point of two fields.
		if len(text) > len(p) && text[len(p)] >= 'A' &&
			text[len(p)] <= 'Z' {
			return true
		}
	}
	return false
}

// DescriptiveComplementWord reports whether w is a
// descriptive/status/innocent complement word, for
// proposal-validation join handling in internal/review:
// a content field ending in such a word states no value,
// so splicing provenance onto it manufactures nothing.
// DescriptiveAdjectiveWord reports whether w is a
// descriptive/status/material/colour adjective
// complement ("shiny", "checked", "brass", "honest"),
// not a food/abstract noun ("tea", "coffee"): the
// label-field shape in internal/review keys on the
// adjective slot a value could split into.
func DescriptiveAdjectiveWord(w string) bool {
	w = strings.ToLower(strings.Trim(w, ".,;:!?\"'"))
	return isDescriptiveComplement(w)
}

func DescriptiveComplementWord(w string) bool {
	w = strings.ToLower(strings.Trim(w, ".,;:!?\"'"))
	switch w {
	case "note", "notes", "details", "preference",
		"preferences", "memory", "reminder", "fact":
		return true
	}
	return isDescriptiveComplement(w) ||
		entryInnocentWords[w] || abstractWords[w] ||
		innocentValueWords[w]
}

// englishIdWords are ordinary English words ending in
// -id; they are not identifier acronyms ("grid: …",
// "the acid is …" state no identifier).
var englishIdWords = map[string]bool{
	"valid": true, "grid": true, "void": true,
	"avid": true, "acid": true, "arid": true,
	"amid": true, "said": true, "paid": true,
	"maid": true, "raid": true, "laid": true,
	"plaid": true, "rapid": true, "solid": true,
	"humid": true, "timid": true, "vivid": true,
	"lucid": true, "fluid": true, "druid": true,
	"rigid": true, "frigid": true, "hybrid": true,
	"candid": true, "orchid": true, "morbid": true,
	"torpid": true, "sordid": true, "putrid": true,
	"rancid": true, "placid": true, "fervid": true,
	"stupid": true, "cupid": true, "limpid": true,
	"hispid": true, "kid": true, "lid": true,
	"bid": true, "rid": true, "hid": true,
	"mid": true, "squid": true, "pyramid": true,
}

// isIdAcronymLabel reports whether w is a bare *-id
// label (fix round 24, P1-1AN; generalised fix round
// 26, P1-1AQ): ANY all-letter word ending in "id" in
// label position — acronym (ecid/seid), word-stem
// compound (loginid/nationalid/passportid) or English
// lookalike (timid/vivid/lucid/rapid) — is
// indistinguishable from an identifier label, so it
// refuses with a secret value. Innocent prose allows
// through the descriptive room at each label site
// ("the orchid is purple", "the candid is honest",
// "valid: yes"). Only label sites consult this —
// ordinary prose mentions are not access context, and
// a predicate-position lookalike ("she is candid",
// "my passport is valid until 2028") is cleared at
// the bare-label site. Fix round 27 (P1-1AS): no
// length cap, and digits/plural are allowed in label
// position ("id42", "nationalids", "zebraid42",
// "averylongidentifierid" are the same label).
func isIdAcronymLabel(w string) bool {
	// Strip trailing digits, then a plural -s, so
	// id42/nationalids/timids/zebraid42 judge as
	// their *-id stem.
	stem := strings.TrimRight(w, "0123456789")
	if len(stem) > 2 && strings.HasSuffix(stem, "s") {
		stem = stem[:len(stem)-1]
	}
	w = stem
	if len(w) < 2 || !strings.HasSuffix(w, "id") {
		return false
	}
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	if englishIdWords[w] {
		return true
	}
	// Manufactured concatenation residue from
	// derived-field joins is not a label: a
	// descriptive/status word spliced onto an
	// -id word ("pendingdid" from "did: pending"
	// repeated, "stateddid" from user-stated +
	// did) states no identifier.
	for _, suf := range []string{
		"did", "valid", "candid", "orchid",
		"hybrid", "pyramid",
	} {
		if strings.HasSuffix(w, suf) && len(w) > len(suf) {
			prefix := w[:len(w)-len(suf)]
			if isDescriptiveComplement(prefix) ||
				predicateWords[prefix] {
				return false
			}
		}
	}
	return true
}

// isIdLookalikeLabel is the same *-id label family
// (fix round 26, P1-1AQ): the English-lookalike and
// acronym/compound shapes are one label position.
func isIdLookalikeLabel(w string) bool {
	return isIdAcronymLabel(w)
}

// isEndSuperlative reports whether w is a superlative
// rear/tail head (fix round 24, P1-1AN): hindmost/
// backmost and the family — a rear/tail stem + -most.
func isEndSuperlative(w string) bool {
	// Fix round 25 (P1-1AO): any *-most superlative
	// head (furthest/farthest/extremest/outermost/
	// innermost/topmost/bottommost/leftmost/
	// rightmost/nethermost/aftermost/terminalmost
	// and kin) before a piece/bit/part noun is the
	// end-piece label; the noun + value shape at
	// each site still decides, and a descriptive
	// complement ("the furthest bit is heavy")
	// allows.
	switch w {
	case "furthest", "farthest", "extremest":
		return true
	}
	if len(w) < 6 || !strings.HasSuffix(w, "most") {
		return false
	}
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	switch w {
	case "almost", "foremost":
		// almost is an adverb; foremost keeps its
		// ordinary superlative reading only with
		// the piece noun, handled by callers.
		return w == "foremost"
	}
	return true
}

// changePredicates + "to" + value states the NEW value
// ("password was changed to sunshine").
var changePredicates = map[string]bool{
	"changed": true, "reset": true, "updated": true,
	"switched": true, "rotated": true,
}

// adverbWords are skipped like function words: they are never the
// value, and a value after them is still caught.
var adverbWords = map[string]bool{
	"yesterday": true, "today": true, "tomorrow": true,
	"recently": true, "regularly": true, "briefly": true, "often": true,
	"always": true, "every": true, "month": true, "week": true,
	"year": true, "day": true, "time": true, "offline": true,
	"online": true, "enough": true, "again": true, "soon": true,
	"already": true, "still": true, "also": true, "only": true,
	"monday": true, "tuesday": true, "wednesday": true,
	"thursday": true, "friday": true, "saturday": true,
	"sunday": true, "mondays": true, "tuesdays": true,
	"wednesdays": true, "thursdays": true,
	"fridays": true, "saturdays": true, "sundays": true,
	"mornings": true, "evenings": true, "nights": true,
	"january": true, "february": true,
	"march": true, "april": true, "may": true, "june": true,
	"july": true, "august": true, "september": true,
	"october": true, "november": true, "december": true,
	"morning": true, "evening": true, "night": true,
	"noon": true, "midnight": true, "thanks": true,
	"early": true, "late": true, "daily": true, "weekly": true,
	"honestly": true, "unfortunately": true, "sadly": true,
	"then": true, "next": true, "finally": true,
	"subsequently": true, "afterwards": true, "afterward": true,
	"everywhere": true, "anywhere": true, "somewhere": true,
	"well":    true,
	"luckily": true, "anyway": true, "though": true,
	"however": true, "truly": true, "hello": true, "hi": true,
	"hey":     true,
	"ধন্যবাদ": true,
}

// labelExtensions extend the label itself ("passport number is…",
// "otp code is…", "account details…").
var labelExtensions = map[string]bool{
	"number": true, "no": true, "code": true, "id": true,
	"details": true, "detail": true, "info": true,
	"information": true, "value": true, "নম্বর": true, "কোড": true,
}

// lengthUnits make a preceding digit a length description, not a
// value ("PIN is 4 digits long", "password is 12 characters").
var lengthUnits = map[string]bool{
	"digits": true, "digit": true, "characters": true,
	"character": true, "chars": true, "letters": true,
	"letter": true, "long": true, "symbols": true,
}

func isClauseEnd(t scanToken) bool {
	return t.symbol && strings.ContainsRune(".,;!?।", []rune(t.text)[0])
}

func isConnectorSymbol(t scanToken) bool {
	return t.symbol && (t.text == ":" || t.text == "=" ||
		t.text == "—" || t.text == "–" || t.text == "-")
}

func isQuoteSymbol(t scanToken) bool {
	return t.symbol && strings.ContainsRune("\"'“”", []rune(t.text)[0])
}

// nextWordInClause returns the next word token at or after start,
// stopping at clause punctuation (comma included): a predicate at
// a clause end has no direct-noun complement.
func nextWordInClause(tokens []scanToken, start int) (scanToken, int, bool) {
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return scanToken{}, i, false
			}
			continue
		}
		return t, i, true
	}
	return scanToken{}, len(tokens), false
}

// isValueLike reports whether a word token can be a stated value:
// anything that is not grammar, a predicate, or an adverb.
func isValueLike(t scanToken) bool {
	w := t.lower
	return !connectorWords[w] && !functionWords[w] &&
		!introducerWords[w] && !determiners[w] && !pronouns[w] &&
		!predicateWords[w] && !adverbWords[w]
}

// idGroupRefuses joins the digit-bearing token at i with following
// grouped tokens (card/IBAN/account groups) and applies the ID
// label's length/digit thresholds.
func idGroupRefuses(label secretLabel, tokens []scanToken, i int) bool {
	joined := ""
	digits := 0
	words := 0
	for j := i; j < len(tokens) && words < 8; j++ {
		t := tokens[j]
		if t.symbol {
			if isClauseEnd(t) {
				break
			}
			continue
		}
		if words > 0 && !hasDigit(t.text) && len([]rune(t.text)) > 4 {
			break
		}
		joined += t.text
		digits += len(digitsOnly(t.text))
		words++
		if words > 1 && !hasDigit(t.text) {
			break
		}
	}
	return len([]rune(joined)) >= label.minLen && digits >= label.minDigits
}

// digitAheadRefuses scans the rest of the clause for a digit value
// that would refuse even after a location/topic phrase
// ("cvv is on the card 123").
func digitAheadRefuses(label secretLabel, tokens []scanToken, start int) bool {
	words := 0
	for i := start; i < len(tokens) && words < 12; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			continue
		}
		words++
		if !hasDigit(t.text) {
			continue
		}
		if next, _, ok := nextWordInClause(tokens, i+1); ok && lengthUnits[next.lower] {
			continue
		}
		if label.kind == labelID {
			if idGroupRefuses(label, tokens, i) {
				return true
			}
			continue
		}
		if len(digitsOnly(t.text)) >= 3 {
			return true
		}
	}
	return false
}

// connectorValueAheadRefuses implements the predicate-mention
// guard: a predicate phrase is innocent only if no connector+value
// follows it in the same clause ("otp sent to my phone is 918273"
// refuses; "otp is sent to my phone" allows).
func connectorValueAheadRefuses(label secretLabel, tokens []scanToken, start int) bool {
	words := 0
	for i := start; i < len(tokens) && words < 12; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			if isConnectorSymbol(t) {
				return judgeAfterConnectorHyphen(label, tokens, i+1, t.text == "-")
			}
			continue
		}
		words++
		if connectorWords[t.lower] {
			return judgeAfterConnector(label, tokens, i+1)
		}
		if t.lower == "in" {
			// "password is hard in short sunshine" (no comma):
			// the summary phrase joins a bare value fragment
			// to the predicate mention (fix round 7, P1-1W).
			if next, nextIdx, ok := nextWordInClause(tokens, i+1); ok &&
				(next.lower == "short" || next.lower == "brief" ||
					next.lower == "summary") &&
				bareFragmentAhead(label, tokens, nextIdx+1) {
				return true
			}
			// "in a/one word sunshine", "in a nutshell
			// sunshine" (fix round 8, P1-1X): same summary
			// lead, three words.
			if w1, idx1, ok1 := nextWordInClause(tokens, i+1); ok1 {
				if w2, idx2, ok2 := nextWordInClause(tokens, idx1+1); ok2 &&
					(((w1.lower == "a" || w1.lower == "one") && w2.lower == "word") ||
						(w1.lower == "a" && w2.lower == "nutshell") ||
						((w1.lower == "other" || w1.lower == "plain" ||
							w1.lower == "simple") && w2.lower == "words") ||
						(w1.lower == "plain" && w2.lower == "english")) &&
					bareFragmentAhead(label, tokens, idx2+1) {
					// "in plain/simple words sunshine" (fix
					// round 10, P1-1Z), comma or not.
					return true
				}
			}
		}
		if t.lower == "to" {
			// "password is hard to be precise sunshine".
			if w1, idx1, ok1 := nextWordInClause(tokens, i+1); ok1 &&
				w1.lower == "be" {
				if w2, idx2, ok2 := nextWordInClause(tokens, idx1+1); ok2 &&
					(w2.lower == "precise" || w2.lower == "exact" ||
						w2.lower == "clear") &&
					bareFragmentAhead(label, tokens, idx2+1) {
					return true
				}
			}
		}
		if t.lower == "and" || t.lower == "but" || t.lower == "or" ||
			t.lower == "so" || t.lower == "then" ||
			t.lower == "hence" || t.lower == "therefore" ||
			t.lower == "thus" || t.lower == "consequently" ||
			t.lower == "namely" || t.lower == "basically" {
			// "password is hard and sunshine": a conjunction
			// joining a bare value fragment to a predicate
			// mention states the value (fix round 5, P1-1U).
			// A predicate/adverb after the conjunction
			// ("hard and memorable", "checked and every
			// morning") is ordinary prose.
			if bareFragmentAhead(label, tokens, i+1) {
				return true
			}
		}
	}
	return false
}

// bareFragmentAhead reports whether the words from start to the
// clause end form a bare value fragment: 1-3 value-like/digit
// tokens after optional determiners/adverbs, nothing else.
func bareFragmentAhead(label secretLabel, tokens []scanToken, start int) bool {
	var words []scanToken
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) || isConnectorSymbol(t) {
				break
			}
			continue
		}
		words = append(words, t)
		if len(words) > 5 {
			return false
		}
	}
	for len(words) > 1 && (determiners[words[0].lower] || adverbWords[words[0].lower]) {
		words = words[1:]
	}
	if len(words) == 0 || len(words) > 3 || label.kind == labelID {
		return false
	}
	for _, w := range words {
		if !isValueLike(w) && !hasDigit(w.text) {
			return false
		}
	}
	return true
}

// topicMentionRefuses judges a topic-noun mention ("password
// reset email…", "otp sms…"): innocent unless a digit value or a
// connector+value follows in the same clause.
func topicMentionRefuses(label secretLabel, tokens []scanToken, start int) bool {
	return digitAheadRefuses(label, tokens, start) ||
		connectorValueAheadRefuses(label, tokens, start)
}

// judgeAfterConnector judges the first value-like token after a
// connector, skipping every introducer/function word.
func judgeAfterConnector(label secretLabel, tokens []scanToken, start int) bool {
	return judgeAfterConnectorHyphen(label, tokens, start, false)
}

// judgeAfterConnectorHyphen is judgeAfterConnector with the
// hyphen distinction: "label - 1" is an identifier suffix shape
// (manufactured by field pair-joins like "…morningsess-1"), not a
// stated value; a hyphen still refuses a word value or a 3+
// digit code ("otp sent to phone - 918273").
func judgeAfterConnectorHyphen(label secretLabel, tokens []scanToken, start int, hyphen bool) bool {
	words := 0
	quoted := false
	for i := start; i < len(tokens) && words < 8; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			if isQuoteSymbol(t) {
				quoted = true
			}
			continue
		}
		words++
		if quoted && !functionWords[t.lower] && !introducerWords[t.lower] &&
			!determiners[t.lower] && !pronouns[t.lower] {
			return true
		}
		quoted = false
		if words == 1 && (t.lower == "in" || t.lower == "on" ||
			t.lower == "at" || t.lower == "with" || t.lower == "from" ||
			t.lower == "by" || t.lower == "under" || t.lower == "inside" ||
			t.lower == "behind" || t.lower == "near") {
			// Location/agent phrase after the connector ("it is
			// in my inbox"): no value unless a digit follows.
			if next, _, ok := nextWordInClause(tokens, i+1); ok && determiners[next.lower] {
				return digitAheadRefuses(label, tokens, i+1)
			}
		}
		if !isValueLike(t) {
			if predicateWords[t.lower] {
				return false
			}
			continue
		}
		if hasDigit(t.text) {
			if next, _, ok := nextWordInClause(tokens, i+1); ok && lengthUnits[next.lower] {
				return false
			}
			if hyphen && len(digitsOnly(t.text)) < 3 {
				return false
			}
			if label.kind == labelID {
				return idGroupRefuses(label, tokens, i)
			}
			return true
		}
		return label.kind != labelID
	}
	return false
}

// judgeLabelWindow is the structural forward scan plus the
// trailing-fragment guard: a comma/semicolon does not shield a
// trailing value in the same statement ("password is hard,
// sunshine", "otp is sent to my phone, 918273").
func judgeLabelWindow(label secretLabel, tokens []scanToken, start int) bool {
	if judgeLabelWindowForward(label, tokens, start) {
		return true
	}
	if isPublicCodeLabel(label) && clauseHasDigitShape(tokens, start) {
		// The public code's digit value is stated in the
		// clause; a trailing apposition ("…, Dhaka") is
		// ordinary prose, not a second value.
		return false
	}
	return trailingValueRefuses(label, tokens, start)
}

// clauseHasDigitShape reports whether the clause from start
// states a digit-shape value (a length description does not
// count: "postal code is 6 digits, sunshine" still refuses).
func clauseHasDigitShape(tokens []scanToken, start int) bool {
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			continue
		}
		if isDigitShape(t) {
			if next, _, ok := nextWordInClause(tokens, i+1); ok && lengthUnits[next.lower] {
				continue
			}
			return true
		}
	}
	return false
}

// publicDigitRestRefuses judges the rest of the clause after a
// public code's digit value: grammar/predicate/adverb words
// allow, a further word value refuses ("postal code is 140171
// sunshine").
func publicDigitRestRefuses(tokens []scanToken, start int) bool {
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			continue
		}
		if isDigitShape(t) || !isValueLike(t) || lengthUnits[t.lower] {
			continue
		}
		return true
	}
	return false
}

// trailingValueRefuses scans the comma/semicolon segments after a
// label mention, within the same sentence, for a bare trailing
// value fragment. A full clause segment ("it arrives in a
// minute", "every morning", "I wrote it in my notebook") is
// ordinary prose and allows.
func trailingValueRefuses(label secretLabel, tokens []scanToken, start int) bool {
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if !t.symbol {
			continue
		}
		if t.text == "." || t.text == "।" {
			return false // a new sentence is a new statement
		}
		if t.text != "," && t.text != ";" && t.text != "?" && t.text != "!" {
			continue
		}
		question := t.text == "?" || t.text == "!"
		// Collect this segment, up to the next separator or
		// sentence end.
		j := i + 1
		for j < len(tokens) {
			u := tokens[j]
			if u.symbol && (u.text == "," || u.text == ";" ||
				u.text == "." || u.text == "!" || u.text == "?" || u.text == "।") {
				break
			}
			j++
		}
		if question {
			// "my password? sunshine": a bare value answering
			// the label question refuses; a full clause after
			// the question mark is a new statement and allows.
			if trailingQuestionSegmentRefuses(label, tokens[i+1:j]) {
				return true
			}
		} else if trailingSegmentRefuses(label, tokens[i+1:j]) {
			return true
		}
		i = j - 1
	}
	return false
}

// trailingSegmentRefuses judges one comma/semicolon segment: a
// bare value fragment (1-4 value-like tokens), a leading digit
// value, "value is…", "it/that/this is <value>", a leading
// connector/to/as + value, or a quoted leading value refuses.
// stripSegmentLead drops leading conjunctions/adverbs from a
// trailing segment's words ("and sunshine", "and also it is
// sunshine", "but 918273"): the conjunction does not shield the
// value behind it (fix round 5, P1-1U).
func stripSegmentLead(words []scanToken) []scanToken {
	for len(words) > 1 {
		// Multiword leads ("in short sunshine", "in brief …",
		// "that is …", fix round 7 P1-1W): the summary phrase
		// does not shield the value behind it.
		if len(words) > 3 && words[0].lower == "in" &&
			(((words[1].lower == "a" || words[1].lower == "one") &&
				words[2].lower == "word") ||
				(words[1].lower == "a" && words[2].lower == "nutshell") ||
				((words[1].lower == "other" || words[1].lower == "plain" ||
					words[1].lower == "simple") && words[2].lower == "words") ||
				(words[1].lower == "plain" && words[2].lower == "english")) {
			// "in a/one word sunshine" (fix round 8, P1-1X),
			// "in other words sunshine" (fix round 9, P1-1Y),
			// "in plain/simple words sunshine" (fix round 10,
			// P1-1Z): the summary phrase never shields a value.
			words = words[3:]
			continue
		}
		if len(words) > 2 && words[0].lower == "i" && words[1].lower == "e" {
			words = words[2:] // "i.e. sunshine"
			continue
		}
		if len(words) > 2 &&
			((words[0].lower == "in" &&
				(words[1].lower == "short" || words[1].lower == "brief" ||
					words[1].lower == "summary")) ||
				(words[0].lower == "that" && words[1].lower == "is") ||
				(words[0].lower == "to" && words[1].lower == "be" &&
					(words[2].lower == "clear" || words[2].lower == "precise" ||
						words[2].lower == "exact"))) {
			if words[0].lower == "to" {
				words = words[3:]
			} else {
				words = words[2:]
			}
			continue
		}
		w := words[0].lower
		if w == "and" || w == "but" || w == "or" || w == "so" ||
			w == "then" || w == "thus" || w == "therefore" ||
			w == "hence" || w == "consequently" || w == "namely" ||
			w == "basically" || w == "literally" ||
			w == "yeah" || w == "yes" || w == "well" ||
			w == "actually" || w == "আর" || adverbWords[w] {
			words = words[1:]
			continue
		}
		break
	}
	return words
}

func trailingSegmentRefuses(label secretLabel, seg []scanToken) bool {
	var words []scanToken
	quoted := false
	for _, t := range seg {
		if t.symbol {
			if isQuoteSymbol(t) {
				quoted = true
			}
			continue
		}
		words = append(words, t)
	}
	stripped := len(words)
	words = stripSegmentLead(words)
	stripped -= len(words)
	if len(words) == 0 {
		return false
	}
	quotedFirst := quoted
	first := words[0]
	if label.kind == labelID {
		// ID mentions: only a leading digit group meeting the
		// label thresholds is a trailing value ("passport
		// expires in 2028, Dhaka" allows).
		return hasDigit(first.text) && idGroupRefuses(label, seg, indexOfWord(seg, stripped))
	}
	if quotedFirst && isValueLike(first) {
		return true
	}
	if hasDigit(first.text) && len(words) > 1 && lengthUnits[words[1].lower] {
		return false // "required, 4 digits"
	}
	if hasDigit(first.text) && len(digitsOnly(first.text)) >= 2 {
		return true
	}
	switch {
	case isValueLike(first):
		if len(words) <= 4 {
			allValue := true
			for _, w := range words {
				if !isValueLike(w) {
					allValue = false
					break
				}
			}
			if allValue {
				return true
			}
		}
		// "sunshine is the value" trailing apposition.
		return len(words) > 1 && (connectorWords[words[1].lower] || words[1].lower == "as")
	case first.lower == "it" || first.lower == "that" || first.lower == "this":
		return len(words) > 2 && connectorWords[words[1].lower] && isValueLike(words[2])
	case determiners[first.lower]:
		// "the value/code/password is sunshine" trailing.
		labelish := map[string]bool{
			"value": true, "code": true, "key": true,
			"password": true, "pin": true, "otp": true,
			"secret": true, "কোড": true,
		}
		return len(words) > 3 && labelish[words[1].lower] &&
			connectorWords[words[2].lower] && isValueLike(words[3])
	case connectorWords[first.lower] || first.lower == "to" || first.lower == "as":
		return len(words) > 1 && isValueLike(words[1])
	}
	return false
}

// trailingQuestionSegmentRefuses judges the segment after a
// label question/exclamation strictly: only a bare value
// fragment, a leading digit value, a quoted value, or
// "it/that/this is <value>" refuses. A full clause ("I forget
// it often", "sunshine is nice today") is a new statement.
func trailingQuestionSegmentRefuses(label secretLabel, seg []scanToken) bool {
	var words []scanToken
	quoted := false
	for _, t := range seg {
		if t.symbol {
			if isQuoteSymbol(t) {
				quoted = true
			}
			continue
		}
		words = append(words, t)
	}
	stripped := len(words)
	words = stripSegmentLead(words)
	stripped -= len(words)
	if len(words) == 0 {
		return false
	}
	first := words[0]
	if label.kind == labelID {
		return hasDigit(first.text) && idGroupRefuses(label, seg, indexOfWord(seg, stripped))
	}
	if quoted && isValueLike(first) && len(words) <= 3 {
		return true
	}
	if hasDigit(first.text) && len(digitsOnly(first.text)) >= 2 {
		return true
	}
	if first.lower == "it" || first.lower == "that" || first.lower == "this" {
		return len(words) > 2 && connectorWords[words[1].lower] && isValueLike(words[2])
	}
	if len(words) <= 3 {
		for _, w := range words {
			if !isValueLike(w) {
				return false
			}
		}
		return true
	}
	return false
}

// isCapitalised reports whether a word starts with an uppercase
// letter and is not all-caps (a proper noun shape).
func isCapitalised(text string) bool {
	r := []rune(text)
	return len(r) > 1 && unicode.IsUpper(r[0]) && text != strings.ToUpper(text)
}

// indexOfWord returns the token index of the nth word token.
func indexOfWord(tokens []scanToken, n int) int {
	seen := 0
	for i, t := range tokens {
		if t.symbol {
			continue
		}
		if seen == n {
			return i
		}
		seen++
	}
	return len(tokens)
}

// physicalKeyModifiers / keyMaterials: a physical key described
// by its material ("my house key is brass", "spare key is
// steel") is a public topic fact, not a credential value (fix
// round 5, P2). The allow is topic-shaped only: a non-material
// word after a physical key label ("house key is sunshine")
// still refuses, as does a material word after a credential key
// label ("wifi key is brass").
var physicalKeyModifiers = map[string]bool{
	"house": true, "car": true, "spare": true, "door": true,
	"bike": true, "office": true, "room": true, "front": true,
	"back": true, "master": true, "gate": true, "locker": true,
}

var keyMaterials = map[string]bool{
	"brass": true, "steel": true, "iron": true, "metal": true,
	"metallic": true, "silver": true, "gold": true,
	"golden": true, "plastic": true, "wooden": true,
	"wood": true, "aluminium": true, "aluminum": true,
	"copper": true, "bronze": true, "titanium": true,
	"nickel": true, "chrome": true,
}

func isPhysicalKeyMaterial(label secretLabel, t scanToken) bool {
	if !keyMaterials[t.lower] {
		return false
	}
	if len(label.seq) == 1 {
		return label.seq[0] == "key"
	}
	return len(label.seq) == 2 && label.seq[1] == "key" &&
		physicalKeyModifiers[label.seq[0]]
}

// isPublicCodeLabel reports whether the label is a public
// reference code (postal/zip/area/country/calling code): digit
// shapes are the durable fact and allow, a word value refuses
// (fix round 6, P1-1V — the round-5 topic allow opened
// "my postal code is sunshine").
func isPublicCodeLabel(label secretLabel) bool {
	return len(label.seq) == 2 && label.seq[1] == "code" &&
		publicCodeModifiers[label.seq[0]]
}

// isCountryCodeValue reports whether a token is the two-letter
// ISO country code shape ("the country code is BD", fix round
// 7 P2): exactly two uppercase letters, and only after the
// country-code label — a word value ("country code is
// sunshine/BDX") still refuses.
func isCountryCodeValue(label secretLabel, t scanToken) bool {
	if len(label.seq) != 2 || label.seq[0] != "country" ||
		label.seq[1] != "code" {
		return false
	}
	r := []rune(t.text)
	return len(r) == 2 && unicode.IsUpper(r[0]) && unicode.IsUpper(r[1])
}

// isDigitShape reports whether a token is shaped like a public
// code value: digit-bearing with at most a short letter
// prefix/suffix (140171, 90210, SW1A), never a word with digits
// tacked on (sunshine42).
func isDigitShape(t scanToken) bool {
	digits, letters := 0, 0
	for _, r := range t.text {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case unicode.IsLetter(r):
			letters++
		}
	}
	return digits > 0 && letters <= digits+2
}

// isUsernameShape reports whether a token is shaped like a login
// username (irfan420x: lowercase letters+digits), the durable
// identity fact, as opposed to a pure-word or pure-digit login
// value, which is a credential (fix round 6, P2).
func isUsernameShape(t scanToken) bool {
	r := []rune(t.text)
	if len(r) < 4 || len(r) > 30 || r[0] < 'a' || r[0] > 'z' {
		return false
	}
	digit := false
	for _, c := range r {
		switch {
		case c >= '0' && c <= '9':
			digit = true
		case c >= 'a' && c <= 'z':
		default:
			return false
		}
	}
	return digit
}

func isLoginLabel(label secretLabel) bool {
	return len(label.seq) == 1 && label.seq[0] == "login"
}

// numberWords + a length unit is a length description, not a
// value ("postal codes are six digits", "pin is six digits").
var numberWords = map[string]bool{
	"one": true, "two": true, "three": true, "four": true,
	"five": true, "six": true, "seven": true, "eight": true,
	"nine": true, "ten": true, "eleven": true, "twelve": true,
	"thirteen": true, "fourteen": true, "fifteen": true,
	"sixteen": true, "seventeen": true, "eighteen": true,
	"nineteen": true, "twenty": true,
}

// displayWords after a lock label state what the screen shows,
// not the lock value ("lock screen shows notifications"); a
// digit or connector+value after them still refuses.
var displayWords = map[string]bool{
	"shows": true, "showing": true, "displays": true,
	"displaying": true, "দেখায়": true, "দেখাচ্ছে": true,
}

func isLockLabel(label secretLabel) bool {
	for _, w := range label.seq {
		if w == "lock" || w == "screenlock" || w == "unlock" || w == "লক" {
			return true
		}
	}
	return false
}

// judgeLabelWindowForward is the bounded window after the label:
// any value-like token refuses (ID labels require a digit-bearing
// group meeting their thresholds, or a quoted value). Comma and
// semicolon end the forward clause; the trailing guard above
// judges what follows them. See the file comment for the
// innocent shapes.
func judgeLabelWindowForward(label secretLabel, tokens []scanToken, start int) bool {
	connectorSeen := false
	topicRemaining := 0 // topic nouns to skip after for/of, pre-connector
	quotedNext := false
	words := 0
	for i := start; i < len(tokens) && words < 16; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			if isQuoteSymbol(t) {
				quotedNext = true
			}
			if isConnectorSymbol(t) {
				connectorSeen = true
				topicRemaining = 0
			}
			continue
		}
		words++
		w := t.lower
		if !connectorSeen && words <= 3 && labelExtensions[w] {
			quotedNext = false
			continue
		}
		if connectorWords[w] {
			connectorSeen = true
			topicRemaining = 0
			quotedNext = false
			continue
		}
		if quotedNext && !functionWords[w] && !introducerWords[w] &&
			!determiners[w] && !pronouns[w] {
			if topicRemaining > 0 && !connectorSeen {
				topicRemaining--
				quotedNext = false
				continue
			}
			return true // a quoted value is a stated value
		}
		quotedNext = false
		if topicRemaining > 0 && !connectorSeen {
			if functionWords[w] || determiners[w] || pronouns[w] {
				continue
			}
			if hasDigit(t.text) {
				if label.kind == labelID {
					if idGroupRefuses(label, tokens, i) {
						return true
					}
					topicRemaining--
					continue
				}
				return true
			}
			topicRemaining--
			continue
		}
		if w == "for" || w == "of" {
			if !connectorSeen {
				topicRemaining = 2
				continue
			}
			// "password is for wifi": topic phrase, no value
			// unless a digit value follows in the clause.
			return digitAheadRefuses(label, tokens, i+1)
		}
		if connectorSeen && (w == "in" || w == "on" || w == "at" ||
			w == "with" || w == "from" || w == "by" ||
			w == "under" || w == "inside" || w == "behind") {
			// Location/agent phrase ("on the back of the card",
			// "in my wallet", "set by the admin"): clearly no
			// value, unless a digit value follows.
			if next, _, ok := nextWordInClause(tokens, i+1); ok &&
				(determiners[next.lower] || isCapitalised(next.text)) {
				// "with the neighbour" / "with Rahim": a
				// person/place location, not a value.
				return digitAheadRefuses(label, tokens, i+1)
			}
			if label.kind == labelID && (w == "with" || w == "from" || w == "by") {
				return digitAheadRefuses(label, tokens, i+1)
			}
			continue // bare noun after the preposition is judged
		}
		if functionWords[w] || introducerWords[w] || determiners[w] || pronouns[w] {
			continue
		}
		if adverbWords[w] {
			continue
		}
		if predicateWords[w] {
			next, nextIdx, hasNext := nextWordInClause(tokens, i+1)
			if changePredicates[w] && hasNext && next.lower == "to" {
				// "changed/reset to <value>" states the new value.
				if v, _, ok := nextWordInClause(tokens, nextIdx+1); ok && isValueLike(v) {
					return true
				}
				return false
			}
			if !hasNext {
				return false
			}
			nw := next.lower
			if (w == "expires" || w == "expiring" || w == "expire" ||
				w == "valid" || w == "expired") &&
				(nw == "next" || nw == "this" || nw == "last") {
				// "password expires next month": expiry time
				// is a public topic fact, not a value (fix
				// round 5, P2) — only when a time unit
				// follows, and never when a connector+value
				// follows that.
				if v, _, ok := nextWordInClause(tokens, nextIdx+1); ok &&
					(adverbWords[v.lower] || v.lower == "month" ||
						v.lower == "week" || v.lower == "year" ||
						v.lower == "day") {
					return connectorValueAheadRefuses(label, tokens, i+1)
				}
			}
			if (w == "turns" || w == "turning" || w == "switches" ||
				w == "switching") && (nw == "off" || nw == "on") {
				// State phrase ("screen lock turns off after a
				// minute", fix round 7 P2): innocent unless a
				// digit/connector value follows ("turns off
				// with 4821").
				return topicMentionRefuses(label, tokens, nextIdx+1)
			}
			if displayWords[w] && isLockLabel(label) {
				// "lock screen shows notifications": what the
				// screen shows, not the lock value — unless a
				// digit/connector value follows.
				return topicMentionRefuses(label, tokens, i+1)
			}
			if topicNouns[nw] {
				// "password reset email arrived": the predicate
				// names a channel artefact, not a value.
				return topicMentionRefuses(label, tokens, nextIdx+1)
			}
			switch {
			case functionWords[nw] || introducerWords[nw] ||
				predicateWords[nw] || adverbWords[nw] || pronouns[nw] ||
				connectorWords[nw]:
				if w == "turned" || w == "switched" || w == "enabled" ||
					w == "disabled" {
					// A state predicate with a digit after it
					// states the value ("pattern lock is
					// turned on with 4821").
					if digitAheadRefuses(label, tokens, i+1) {
						return true
					}
				}
				// Predicate phrase ("hard to remember",
				// "required for login", "expires in 2028"):
				// innocent unless connector+value follows.
				return connectorValueAheadRefuses(label, tokens, i+1)
			case determiners[nw]:
				if v, _, ok := nextWordInClause(tokens, nextIdx+1); ok && isValueLike(v) {
					return true
				}
				return false
			case hasDigit(next.text):
				// "expires/valid 2028" is a year; any other
				// predicate + digit states a value.
				if (w == "expires" || w == "expiring" || w == "valid" || w == "expired") &&
					len(digitsOnly(next.text)) <= 4 {
					return false
				}
				return true
			default:
				// Predicate + direct noun is a multiword value
				// ("hard sunshine", "correct horse…").
				return true
			}
		}
		if topicNouns[w] && !connectorSeen {
			// Channel/artefact topic ("otp sms arrived",
			// "password email arrived"): innocent unless a
			// digit or connector+value follows.
			return topicMentionRefuses(label, tokens, i+1)
		}
		if numberWords[w] {
			if next, _, ok := nextWordInClause(tokens, i+1); ok && lengthUnits[next.lower] {
				return connectorValueAheadRefuses(label, tokens, i+1)
			}
		}
		// Value-like token in the window: refuse, whatever
		// introducers preceded it.
		if isCountryCodeValue(label, t) {
			// "country code is BD": the public fact; a word
			// value after it in the same clause still refuses.
			return publicDigitRestRefuses(tokens, i+1)
		}
		if hasDigit(t.text) {
			if isPublicCodeLabel(label) && isDigitShape(t) {
				// Digit shape is the public fact; a word value
				// after it in the same clause still refuses.
				return publicDigitRestRefuses(tokens, i+1)
			}
			if isLoginLabel(label) && isUsernameShape(t) {
				return false // username shape, not a credential
			}
			if next, _, ok := nextWordInClause(tokens, i+1); ok && lengthUnits[next.lower] {
				return false // length description, not a value
			}
			if label.kind == labelID {
				if idGroupRefuses(label, tokens, i) {
					return true
				}
				continue
			}
			return true
		}
		if label.kind == labelID {
			continue // pure-letter words are not ID values; keep scanning for digits
		}
		if connectorSeen &&
			((len(label.seq) == 1 && label.seq[0] == "key") ||
				(len(label.seq) == 2 && label.seq[1] == "key")) &&
			isDescriptiveComplement(w) {
			// A device-key label with a descriptive
			// complement states the device, not a
			// credential (fix round 26, P2: "my
			// security key is black/small"); a
			// descriptive word followed by content
			// is a multiword value and refuses.
			switch label.seq[0] {
			case "key", "security", "hardware", "fido",
				"webauthn", "signing", "otp",
				"passkey", "titan", "authenticator",
				// Fix round 27 (P2): "my recovery
				// key is black" states the device.
				"recovery", "backup", "seed", "master":
				if next, _, ok := nextWordInClause(tokens, i+1); !ok ||
					functionWords[next.lower] ||
					adverbWords[next.lower] {
					return digitAheadRefuses(label, tokens, i+1)
				}
				return true
			}
		}
		if isPhysicalKeyMaterial(label, t) {
			// Material description, not a value — unless a
			// digit code follows it in the clause.
			return digitAheadRefuses(label, tokens, i+1)
		}
		return true
	}
	return false
}

// labelWordMatches matches one label word against a token,
// tolerating English plural stemming (fix round 5, P1-1U:
// "passwords/pins/otps/codes/keys/passphrases are …" are the
// same labels) and Bengali definite/possessive suffixes on the
// label itself ("পাসওয়ার্ডটি", "পিনটা", "পাসওয়ার্ডের").
func labelWordMatches(token, word string) bool {
	if token == word {
		return true
	}
	if len(word) >= 2 && (token == word+"s" || token == word+"es") {
		return true
	}
	if !strings.HasPrefix(token, word) {
		return false
	}
	switch strings.TrimPrefix(token, word) {
	case "টি", "টা", "টার", "গুলো", "গুলি", "এর", "কে", "তে", "ে", "য়":
		return true
	}
	return false
}

// possessiveDeterminers mark a label as someone's credential in
// the direct-adjacency value-first shape ("sunshine my password",
// "sunshine আমার পাসওয়ার্ড").
var possessiveDeterminers = map[string]bool{
	"my": true, "your": true, "his": true, "her": true,
	"their": true, "our": true, "আমার": true, "তোমার": true,
	"তার": true,
}

// worksAsVerbs join a value to its label in the value-first
// "<value> works/serves/functions/acts as/for <label>" shape.
var worksAsVerbs = map[string]bool{
	"works": true, "work": true, "serves": true, "serve": true,
	"functions": true, "function": true, "acts": true, "act": true,
}

// useVerbs introduce a value in the "use <value> for <label>"
// shape.
var useVerbs = map[string]bool{
	"use": true, "using": true, "used": true, "set": true,
	"choose": true, "chose": true, "pick": true, "picked": true,
	"select": true, "selected": true,
}

// judgeBackwardValue judges the token at v as a stated value
// before a label: digit-bearing, quoted, or value-like refuses
// (ID labels require their digit thresholds; pure-letter words
// are not ID values). Grammar/predicate/adverb/pronoun tokens
// ("what is my password", "this is my password", "thanks, my
// password is hard") state no value and allow.
func judgeBackwardValue(label secretLabel, tokens []scanToken, v int) bool {
	quoted := false
	skipped := 0
	for v >= 0 && skipped < 6 {
		t := tokens[v]
		if t.symbol {
			if isQuoteSymbol(t) {
				quoted = true
				v--
				continue
			}
			if (t.text == "," || t.text == ";") && backwardFragmentBefore(tokens, v) {
				// "sunshine, that is my password": the value
				// fragment before the comma is the stated
				// value (fix round 5, P1-1U).
				v--
				skipped++
				continue
			}
			return false
		}
		if introducerWords[t.lower] || adverbWords[t.lower] ||
			determiners[t.lower] || pronouns[t.lower] ||
			connectorWords[t.lower] {
			v-- // "sunshine really is my password", "that is…"
			skipped++
			continue
		}
		break
	}
	if v < 0 || tokens[v].symbol {
		return false
	}
	t := tokens[v]
	if isPublicCodeLabel(label) && isDigitShape(t) {
		return false // "140171 is my postal code": the public fact
	}
	if isCountryCodeValue(label, t) {
		return false // "BD is my country code": the public fact
	}
	if isLoginLabel(label) && isUsernameShape(t) {
		return false // "irfan420x is my login": username, not credential
	}
	if quoted {
		return !functionWords[t.lower] && !determiners[t.lower] && !pronouns[t.lower]
	}
	if hasDigit(t.text) {
		if label.kind == labelID {
			return len([]rune(t.text)) >= label.minLen &&
				len(digitsOnly(t.text)) >= label.minDigits
		}
		return true
	}
	if label.kind == labelID {
		return false
	}
	if isPhysicalKeyMaterial(label, t) {
		return false // "brass is my house key": material, not a value
	}
	return isValueLike(t)
}

// judgeLabelBackward is the value-first scan: a bounded window
// before the label. Shapes refused: "<value> is/are/was/becomes/
// হলো <det/modifier>* <label>", "<value> as <label>", "use
// <value> for <label>", "<value>,/:/- <label>", and direct
// adjacency "<value> <possessive> <label>" at a statement head
// or with a digit value (Bengali word order). The determiner/
// modifier run immediately before the label ("my wifi", "my
// bKash") is skipped; what joins it to the value decides.
func judgeLabelBackward(label secretLabel, tokens []scanToken, labelStart int) bool {
	j := labelStart - 1
	possessive := false
	seenDeterminer := false
	for run := 0; j >= 0 && run < 3; run++ {
		t := tokens[j]
		if t.symbol {
			break
		}
		switch {
		case determiners[t.lower]:
			seenDeterminer = true
			if possessiveDeterminers[t.lower] {
				possessive = true
			}
			j--
		case !seenDeterminer && isValueLike(t) && !hasDigit(t.text):
			// Modifier noun between determiner and label
			// (wifi/bKash/gmail). A value-like token BEFORE
			// the determiner is the stated value, not a
			// modifier ("sunshine আমার পাসওয়ার্ড").
			j--
		default:
			run = 3
		}
	}
	if j < 0 {
		return false
	}
	t := tokens[j]
	if t.symbol {
		if t.text == "," || t.text == ";" || isConnectorSymbol(t) {
			// Apposition only when what precedes the symbol is
			// a bare value fragment ("sunshine, my password"),
			// not a heading ("TAIL FACT: the spare key is with
			// the neighbour", "Note: my password is hard") or a
			// full clause ("I like sunshine, my password…").
			if !backwardFragmentBefore(tokens, j) {
				return false
			}
			return judgeBackwardValue(label, tokens, j-1)
		}
		return false
	}
	switch {
	case connectorWords[t.lower] || t.lower == "as" ||
		t.lower == "দিয়ে" || t.lower == "হিসেবে":
		// "<value> works/serves/functions/acts as <label>" and
		// Bengali "<value> দিয়ে/হিসেবে <label>" state the value
		// before the verb/particle (fix round 5, P1-1U):
		// judge the token before it, not the verb itself
		// ("works" is a predicate word in the forward scan).
		v := j - 1
		if v >= 0 && !tokens[v].symbol && worksAsVerbs[tokens[v].lower] {
			v--
		}
		return judgeBackwardValue(label, tokens, v)
	case t.lower == "for":
		// Only the use-verb shape states a value here
		// ("use sunshine for my password"); "thanks for my
		// password" / "paid 50 for my passport" do not.
		v := j - 1
		if v < 0 || tokens[v].symbol {
			return false
		}
		if worksAsVerbs[tokens[v].lower] || tokens[v].lower == "used" ||
			tokens[v].lower == "using" {
			// "sunshine is used for / serves for my password".
			return judgeBackwardValue(label, tokens, v-1)
		}
		k := v - 1
		for k >= 0 && !tokens[k].symbol && determiners[tokens[k].lower] {
			k--
		}
		if k >= 0 && !tokens[k].symbol && useVerbs[tokens[k].lower] {
			return judgeBackwardValue(label, tokens, v)
		}
		return false
	case hasDigit(t.text) && len(digitsOnly(t.text)) >= 3:
		// Digit value directly before the label phrase
		// ("4821 gate code", "918273 otp").
		return judgeBackwardValue(label, tokens, j)
	case possessive && (isValueLike(t) || hasDigit(t.text)):
		// Direct adjacency: value at the statement head, after
		// a clause boundary, or digit-bearing. Mid-sentence
		// verbs before a possessive label ("Bitwarden stores
		// my password") are ordinary prose.
		if hasDigit(t.text) || j == 0 ||
			(tokens[j-1].symbol && (isClauseEnd(tokens[j-1]) || isQuoteSymbol(tokens[j-1]))) {
			return judgeBackwardValue(label, tokens, j)
		}
		return false
	}
	return false
}

// headingWords mark a colon/comma segment as a heading, not a
// value apposition.
var headingWords = map[string]bool{
	"note": true, "fact": true, "reminder": true, "warning": true,
	"info": true, "update": true, "status": true, "tail": true,
	"result": true, "summary": true, "important": true,
}

// backwardFragmentBefore reports whether the segment before the
// symbol at j (back to the previous sentence/clause boundary) is
// a bare fragment of 1-3 value-like/digit tokens with no heading
// word and no all-caps heading shape.
func backwardFragmentBefore(tokens []scanToken, j int) bool {
	var words []scanToken
	for k := j - 1; k >= 0; k-- {
		t := tokens[k]
		if t.symbol {
			if isClauseEnd(t) || isConnectorSymbol(t) {
				break
			}
			continue // quotes around a fragment value
		}
		words = append(words, t)
		if len(words) > 3 {
			return false
		}
	}
	if len(words) == 0 {
		return false
	}
	allCaps := true
	for _, w := range words {
		if headingWords[w.lower] {
			return false
		}
		if !isValueLike(w) && !hasDigit(w.text) {
			return false
		}
		if w.text != strings.ToUpper(w.text) || len([]rune(w.text)) < 2 {
			allCaps = false
		}
	}
	return !allCaps
}

// publicCodeModifiers name public reference codes, not
// credentials: "postal/zip/area/country code is 140171" is
// exactly the durable reference fact memory exists for (fix
// round 5, P2). The allow is digit-shape only (fix round 6,
// P1-1V): a word value after a public code ("postal code is
// sunshine") refuses like any other label value.
var publicCodeModifiers = map[string]bool{
	"postal": true, "zip": true, "area": true, "country": true,
	"calling": true, "dialing": true, "dialling": true,
	"plus": true, "পোস্টাল": true,
}

// genericCodeKeyLabel builds the generic "<modifier> code/key"
// label (gate/security/door/unlock/confirmation/wifi …) when
// tokens[i] is a modifier noun/adjective and the head follows
// (hyphen and plural tolerated: "gate-code", "gate codes").
// The forward/backward windows then judge it exactly like an
// explicit credential label: a value-like token refuses, a
// predicate/topic mention ("door code is required", "gate code
// panel is broken") allows. Public-code modifiers build a
// digit-shape-only label (isPublicCodeLabel). Returns the label
// and the index just past the head.
func genericCodeKeyLabel(tokens []scanToken, i int) (secretLabel, int, bool) {
	if tokens[i].symbol {
		return secretLabel{}, 0, false
	}
	headIdx := i + 1
	if headIdx < len(tokens) && tokens[headIdx].symbol && tokens[headIdx].text == "-" {
		headIdx++
	}
	if headIdx >= len(tokens) || tokens[headIdx].symbol {
		return secretLabel{}, 0, false
	}
	head := tokens[headIdx].lower
	kind := labelOTP
	headWord := "code"
	switch {
	case labelWordMatches(head, "code") || labelWordMatches(head, "কোড"):
		kind = labelOTP
	case labelWordMatches(head, "key"):
		kind = labelCred
		headWord = "key"
	default:
		return secretLabel{}, 0, false
	}
	mod := tokens[i]
	if len([]rune(mod.lower)) < 2 || !isValueLike(mod) || labelModifiers[mod.lower] {
		return secretLabel{}, 0, false
	}
	// Public-code modifiers still build a label: the windows
	// judge it digit-shape-only (isPublicCodeLabel), so a word
	// value after a public code refuses.
	return secretLabel{
		seq: []string{mod.lower, headWord}, kind: kind, category: "credential",
	}, headIdx + 1, true
}

// bareCodeKeyRefuses judges a bare "code/key" head with no
// modifier in the value shape only: "my code is sunshine",
// "the key is sunshine", "code: 4821", "code 4821" refuse
// (label+value, fix round 5 P1-1U), while ordinary prose
// ("the code uses python", "the key is in the drawer", "the
// code is available") allows through the same forward window
// as an explicit label. A public-code modifier before the head
// ("postal code is 140171") is a public reference fact.
func bareCodeKeyRefuses(tokens []scanToken, i int) bool {
	if tokens[i].symbol {
		return false
	}
	head := tokens[i].lower
	kind := labelOTP
	headWord := "code"
	switch {
	case labelWordMatches(head, "code") || labelWordMatches(head, "কোড"):
	case labelWordMatches(head, "key"):
		kind = labelCred
		headWord = "key"
	default:
		return false
	}
	label := secretLabel{seq: []string{headWord}, kind: kind, category: "credential"}
	public := false
	if prev, ok := prevWordToken(tokens, i); ok && publicCodeModifiers[prev.lower] && headWord == "code" {
		// Judged as the public-code label (digit shapes only),
		// not exempt: the generic scan at the modifier already
		// judged it, this keeps the head token consistent.
		label.seq = []string{prev.lower, headWord}
		public = true
	}
	// Shape check: connector symbol/word (optionally after a
	// label extension) or a directly adjacent digit value.
	words := 0
	for j := i + 1; j < len(tokens) && words < 3; j++ {
		t := tokens[j]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			if isConnectorSymbol(t) {
				return judgeLabelWindow(label, tokens, i+1) ||
					judgeLabelBackward(label, tokens, i)
			}
			continue
		}
		words++
		switch {
		case connectorWords[t.lower]:
			return judgeLabelWindow(label, tokens, i+1) ||
				judgeLabelBackward(label, tokens, i)
		case t.lower == "for" || t.lower == "of":
			// Topic phrase: "code for the gate is 4821" —
			// skip determiner + modifier nouns, then require
			// a connector and judge what follows it.
			k := j + 1
			skipped := 0
			for k < len(tokens) && skipped < 3 {
				u := tokens[k]
				if u.symbol {
					break
				}
				if determiners[u.lower] || (isValueLike(u) && !hasDigit(u.text)) {
					k++
					skipped++
					continue
				}
				break
			}
			if k < len(tokens) && !tokens[k].symbol && connectorWords[tokens[k].lower] {
				return judgeAfterConnector(label, tokens, k+1)
			}
			return false
		case labelExtensions[t.lower] || introducerWords[t.lower]:
			continue
		case hasDigit(t.text) && len(digitsOnly(t.text)) >= 3:
			if next, _, ok := nextWordInClause(tokens, j+1); ok && lengthUnits[next.lower] {
				return false
			}
			return !(public && isDigitShape(t))
		default:
			return false
		}
	}
	return false
}

// prevWordToken returns the nearest word token before i.
func prevWordToken(tokens []scanToken, i int) (scanToken, bool) {
	for j := i - 1; j >= 0; j-- {
		if !tokens[j].symbol {
			return tokens[j], true
		}
		if isClauseEnd(tokens[j]) {
			return scanToken{}, false
		}
	}
	return scanToken{}, false
}

// loginLabelAt judges the bare "login" value shape: a possessive
// login with a stated value ("my login is sunshine", "my gmail
// login is sunshine", "sunshine is my login") or a colon shape
// ("login: sunshine") is a credential label (fix round 5,
// P1-1U). Topic mentions ("login page is broken", "my login is
// required") allow through the modifier/predicate shapes.
func loginLabelAt(tokens []scanToken, i int) (secretLabel, bool) {
	if tokens[i].symbol || !labelWordMatches(tokens[i].lower, "login") {
		return secretLabel{}, false
	}
	if next, _, ok := nextWordInClause(tokens, i+1); ok &&
		(labelModifiers[next.lower] || next.lower == "username" ||
			next.lower == "name" || next.lower == "id") {
		// "my login username/name/id is irfan420x" states the
		// identity, not the credential (fix round 7, P2).
		return secretLabel{}, false
	}
	possessive := false
	words := 0
	for j := i - 1; j >= 0 && words < 3; j-- {
		if tokens[j].symbol {
			break
		}
		words++
		if possessiveDeterminers[tokens[j].lower] {
			possessive = true
			break
		}
	}
	colon := i+1 < len(tokens) && tokens[i+1].symbol &&
		(tokens[i+1].text == ":" || tokens[i+1].text == "=")
	if !possessive && !colon {
		return secretLabel{}, false
	}
	return secretLabel{seq: []string{"login"}, kind: labelCred, category: "credential"}, true
}

// bareAccessLabelAt judges the bare signin/pass/auth/
// verification/authentication/broadband labels (fix round
// 16, P1-1AF): "signin: sunshine", "pass: 4821", "auth is
// sunshine", "my broadband is sunshine", "sign-in:
// sunshine" state a credential exactly like "login:
// sunshine". Fix round 17 (P1-1AG): logon/log-in/signon/
// sso/oauth/fibre are the same label, as are the
// identifier labels username/ssid/hotspot-name — a bare
// word value there states the credential exactly like the
// access labels, while a descriptive network name
// ("ssid: home-network") or a handle shape ("username:
// irfan420x") is the durable identity fact and allows.
// The label only counts in colon/equals, connector, or
// possessive shape, so ordinary prose ("pass phrases are
// safer", "verification is pending", "broadband is slow",
// "auth system is down") allows through the modifier/
// predicate shapes. Returns the label and the token index
// just after it.
func bareAccessLabelAt(tokens []scanToken, i int) (secretLabel, int, bool) {
	if tokens[i].symbol {
		return secretLabel{}, i, false
	}
	after := i + 1
	name := ""
	for _, w := range []string{
		"signin", "pass", "auth", "verification",
		"authentication", "broadband",
		"logon", "signon", "sso", "oauth",
		"fibre", "fiber", "username", "ssid",
		// Fix round 18 (P1-1AH): vpn/bluetooth and
		// the network-service labels.
		"vpn", "bluetooth", "dialup", "ethernet",
		"lan", "wan", "proxy", "mailbox",
		"userid", "tethering",
		"gateway", "dns", "ip",
		// Fix round 19 (P1-1AI): tunnel/vpn-protocol,
		// radio-sharing, and carrier/apn labels.
		"tunnel", "wireguard", "openvpn", "ipsec",
		"l2tp", "pptp", "ikev2", "airdrop", "airplay",
		"nfc", "chromecast", "miracast", "carrier",
		"apn", "sim", "esim",
		// Fix round 20 (P1-1AJ): mesh-vpn and
		// device-identifier labels, bare hotspot,
		// and authorisation are the same label.
		"tailscale", "zerotier", "netbird",
		"headscale", "workgroup", "bssid",
		"imei", "imsi", "meid", "serial",
		"hotspot", "authorisation",
		"authorization",
		// Fix round 21 (P1-1AK): iccid/eid/msisdn/
		// uuid identifier labels, bare doorbell, and
		// permission/approval/consent are the same.
		"iccid", "eid", "msisdn", "uuid", "guid",
		"udid", "idfa", "idfv", "gaid", "aaid", "mac",
		"doorbell", "permission", "approval", "consent",
		// Fix round 22 (P1-1AL): vin/esn/cid/uid/sid
		// identifier labels, bare fingerprint/input,
		// and the access-object / sound-response noun
		// labels (badge/passkey/buzzer/ringtone/…).
		"vin", "esn", "cid", "uid", "sid",
		"fingerprint", "input", "keystrokes",
		"licence", "license", "badge", "wristband",
		"lanyard", "membership", "passkey", "fob",
		"keycard", "buzzer", "intercom", "chime",
		"ringtone",
		// Fix round 23 (P1-1AM): psid/oaid/oid/did
		// identifier labels, submission/response
		// entry nouns, parting/farewell/goodbye and
		// bare alarm/bell, authenticator/yubikey/
		// dongle access devices, bare permit.
		"psid", "oaid", "oid", "did",
		"submission", "response", "filing",
		"contribution", "permit", "authenticator",
		"yubikey", "dongle", "alarm", "bell",
		"parting", "farewell", "goodbye",
		// Fix round 24 (P1-1AN): offering/tender/
		// lodgement/deposit submission-kin nouns,
		// send-off/valediction/leave-taking/adieu/
		// sign-off farewell kin, and smartcard/
		// trezor/ledger/wallet access devices.
		"offering", "tender", "lodgement",
		"lodgment", "deposit", "application",
		"bid", "proposal", "donation",
		"remittance", "presentation",
		"valediction", "valedictory", "adieu",
		"sendoff", "signoff", "leavetaking",
		"smartcard", "trezor", "ledger", "wallet",
		// Fix round 25 (P1-1AO): proffer-kin
		// submission nouns, departing/closing/
		// last/final farewell kin and foreign
		// farewell words, hardware-key/seed-device
		// brands, loginid and *-id lookalikes.
		"proffer", "remittal", "consignment",
		"entrustment", "handover", "surrender",
		"tribute", "oblation", "presentment",
		"bestowal", "giveaway", "proffering",
		"bestowing", "cheerio", "sayonara",
		"ciao", "adios", "arrivederci", "aloha", "shalom",
		"yubico", "solokey", "nitrokey",
		"onlykey", "safepal", "coldcard",
		"bitbox", "keepkey", "bitkey",
		"loginid", "orchid", "pyramid",
		"hybrid", "valid", "candid",
		// Fix round 26 (P1-1AQ): transfer-
		// noun family and hardware brands.
		"relinquishment", "cession", "forfeiture",
		"conferral", "conferment", "yielding",
		"libation", "sacrifice", "forfeit",
		"dispensation", "disbursement", "outlay",
		"delivery", "grant", "conferring",
		"dispensing", "delivering", "granting",
		"forfeiting", "relinquishing",
		"seedsigner", "ngrave", "ellipal",
		"cobo", "bitbox02", "wiedersehen",
	} {
		if labelWordMatches(tokens[i].lower, w) {
			name = w
			break
		}
	}
	if isIdLookalikeLabel(name) && i > 0 &&
		!tokens[i-1].symbol &&
		connectorWords[tokens[i-1].lower] {
		// Predicate position is ordinary prose
		// ("my passport is valid until 2028",
		// "she is candid"), not a bare label
		// (fix round 25, P1-1AO).
		name = ""
	}
	if name == "" && isIdAcronymLabel(tokens[i].lower) {
		// Bare *-id acronym label (fix round 24,
		// P1-1AN): ecid/seid/ctid/gcid/fpid and
		// the family generally.
		if !(englishIdWords[tokens[i].lower] && i > 0 &&
			!tokens[i-1].symbol &&
			connectorWords[tokens[i-1].lower]) {
			name = tokens[i].lower
		}
	}
	if name == "" {
		// Hyphenated/compound farewell kin (fix
		// round 24, P1-1AN): send-off, sign-off,
		// leave-taking — the hyphen is a symbol
		// token, so the compound spans tokens.
		j := i + 1
		if j < len(tokens) && tokens[j].symbol &&
			tokens[j].text == "-" {
			j++
		}
		if j < len(tokens) && !tokens[j].symbol {
			switch {
			case (tokens[i].lower == "send" ||
				tokens[i].lower == "sign") &&
				tokens[j].lower == "off":
				name = tokens[i].lower + "off"
				after = j + 1
			case tokens[i].lower == "leave" &&
				tokens[j].lower == "taking":
				name = "leavetaking"
				after = j + 1
			// Fix round 25 (P1-1AO): hand-in/
			// turn-in/hand-over/handing-over/
			// giving-away submission compounds
			// and ta-ta farewell, hyphen optional.
			case (tokens[i].lower == "hand" ||
				tokens[i].lower == "turn") &&
				tokens[j].lower == "in":
				name = tokens[i].lower + "in"
				after = j + 1
			case tokens[i].lower == "hand" &&
				tokens[j].lower == "over":
				name = "handover"
				after = j + 1
			case tokens[i].lower == "handing" &&
				tokens[j].lower == "over":
				name = "handingover"
				after = j + 1
			case tokens[i].lower == "giving" &&
				tokens[j].lower == "away":
				name = "givingaway"
				after = j + 1
			case tokens[i].lower == "ta" &&
				tokens[j].lower == "ta":
				name = "tata"
				after = j + 1
			}
		}
	}
	if name == "" && (tokens[i].lower == "sign" ||
		tokens[i].lower == "log") {
		// sign-in / sign-on / log-in / log-on, hyphen
		// optional (log_on: the underscore is dropped
		// by the tokeniser, leaving log on).
		j := i + 1
		if j < len(tokens) && tokens[j].symbol &&
			tokens[j].text == "-" {
			j++
		}
		if j < len(tokens) && !tokens[j].symbol &&
			(tokens[j].lower == "in" ||
				tokens[j].lower == "on") {
			name = tokens[i].lower + tokens[j].lower
			after = j + 1
		}
	}
	switch tokens[i].lower {
	case "hotspot", "user", "account", "login",
		"network", "wifi", "server", "device",
		"router", "bluetooth", "vpn", "mailbox",
		"domain", "service", "system", "app",
		// Fix round 19 (P1-1AI): host/display/carrier
		// name are the same identifier label.
		"host", "display", "carrier", "screen",
		"computer", "phone", "modem", "printer",
		"camera",
		// Fix round 21 (P1-1AK): advertising/mac/
		// android id and mac/bluetooth address.
		"advertising", "mac", "android", "apple",
		"google", "hardware", "ip",
		// Fix round 22 (P2): machine/laptop/tablet
		// name are device-name labels too.
		"machine", "laptop", "tablet":
		// X name/id: the identifier label (fix round
		// 17 hotspot/user; fix round 18, P1-1AH:
		// account/login/network/wifi name).
		j := i + 1
		if j < len(tokens) && tokens[j].symbol &&
			tokens[j].text == "-" {
			j++
		}
		if j < len(tokens) && !tokens[j].symbol &&
			(tokens[j].lower == "name" ||
				tokens[j].lower == "id" ||
				tokens[j].lower == "address" ||
				tokens[j].lower == "identifier") {
			name = tokens[i].lower + tokens[j].lower
			after = j + 1
		}
	}
	if name == "" {
		// Any-modifier id/identifier/fingerprint/
		// number compound is the identifier label
		// (fix round 22, P1-1AL: vendor/session/
		// customer id, device/browser fingerprint;
		// fix round 23, P1-1AM: chassis/engine/
		// frame number and X-number generally); the
		// colon/connector shape below still decides,
		// so an ordinary mention states no value.
		j := i + 1
		if j < len(tokens) && tokens[j].symbol &&
			tokens[j].text == "-" {
			j++
		}
		if j < len(tokens) && !tokens[j].symbol &&
			!determiners[tokens[i].lower] &&
			!pronouns[tokens[i].lower] &&
			!connectorWords[tokens[i].lower] &&
			!functionWords[tokens[i].lower] {
			switch tokens[j].lower {
			case "id", "identifier", "fingerprint",
				"number":
				name = tokens[i].lower + tokens[j].lower
				after = j + 1
			}
		}
	}
	if name == "" {
		// Modifier+head compounds (fix round 25,
		// P1-1AO): farewell modifier + word/line/
		// salute ("departing words", "exit line",
		// "goodbye salute"), foreign farewell
		// phrases ("bon voyage", "au revoir",
		// "hasta la vista"), and hardware-key/
		// seed-device compounds ("seed signer",
		// "signing device", "hardware wallet",
		// "cold wallet", "fido key").
		j := i + 1
		if j < len(tokens) && tokens[j].symbol &&
			tokens[j].text == "-" {
			j++
		}
		if j < len(tokens) && !tokens[j].symbol {
			mod, head := tokens[i].lower, tokens[j].lower
			switch {
			case (mod == "departing" || mod == "closing" ||
				mod == "last" || mod == "final" ||
				mod == "parting" || mod == "farewell" ||
				mod == "goodbye" || mod == "exit") &&
				(head == "word" || head == "words" ||
					head == "line" || head == "lines" ||
					head == "salute"):
				name = mod + head
				after = j + 1
			case mod == "bon" && head == "voyage":
				name = "bonvoyage"
				after = j + 1
			case mod == "au" && head == "revoir":
				name = "aurevoir"
				after = j + 1
			case mod == "hasta" && head == "la" &&
				j+1 < len(tokens) &&
				!tokens[j+1].symbol &&
				tokens[j+1].lower == "vista":
				name = "hastalavista"
				after = j + 2
			case (mod == "seed" || mod == "signing" ||
				mod == "hardware" || mod == "security" ||
				mod == "cold" || mod == "crypto" ||
				mod == "passkey" || mod == "otp" ||
				mod == "fido" || mod == "webauthn" ||
				mod == "authenticator") &&
				(head == "key" || head == "device" ||
					head == "wallet" || head == "vault" ||
					head == "signer" || head == "card"):
				name = mod + head
				after = j + 1
			// Fix round 26 (P1-1AQ): gerund
			// transfer compounds (handing-in/
			// turning-over/signing-over/
			// giving-over/yielding-up), farewell
			// song/gesture and foreign kin,
			// seed/recovery/backup compounds,
			// jade/passport/cobo/foundation
			// devices, extreme/very/absolute
			// end/tip heads. Hyphen optional.
			case (mod == "handing" || mod == "turning" ||
				mod == "signing" || mod == "giving" ||
				mod == "yielding") &&
				(head == "in" || head == "over" ||
					head == "up" || head == "away"):
				name = mod + head
				after = j + 1
			case (mod == "swan" || mod == "parting" ||
				mod == "farewell" || mod == "departing" ||
				mod == "goodbye" || mod == "closing" ||
				mod == "last" || mod == "final") &&
				(head == "song" || head == "gesture"):
				name = mod + head
				after = j + 1
			case (mod == "auf" && head == "wiedersehen") ||
				(mod == "toodle" && head == "oo") ||
				(mod == "so" && head == "long") ||
				(mod == "bye" && head == "bye") ||
				(mod == "pip" && head == "pip"):
				name = mod + head
				after = j + 1
			case mod == "see" && head == "you":
				name = "seeyoulater"
				after = j + 1
				// Optional -later tail, hyphen
				// optional ("see-you-later").
				k := after
				if k < len(tokens) && tokens[k].symbol &&
					tokens[k].text == "-" {
					k++
				}
				if k < len(tokens) && !tokens[k].symbol &&
					tokens[k].lower == "later" {
					after = k + 1
				}
			case (mod == "seed" || mod == "recovery" ||
				mod == "backup") &&
				(head == "words" || head == "word" ||
					head == "plate" || head == "backup" ||
					head == "sheet" || head == "phrase" ||
					head == "card" || head == "key"):
				name = mod + head
				after = j + 1
			case (mod == "jade" || mod == "passport" ||
				mod == "ellipal") &&
				(head == "device" || head == "wallet"):
				name = mod + head
				after = j + 1
			case mod == "cobo" && head == "vault":
				name = "cobovault"
				after = j + 1
			case mod == "foundation" && head == "passport":
				name = "foundationpassport"
				after = j + 1
			case (mod == "extreme" || mod == "very" ||
				mod == "absolute") &&
				(head == "end" || head == "tip"):
				name = mod + head
				after = j + 1
			}
		}
	}
	if name == "" {
		return secretLabel{}, i, false
	}
	// yielding-up compound (fix round 26):
	// the single yielding label matched first,
	// so consume the -up tail here.
	if name == "yielding" {
		j := after
		if j < len(tokens) && tokens[j].symbol &&
			tokens[j].text == "-" {
			j++
		}
		if j < len(tokens) && !tokens[j].symbol &&
			tokens[j].lower == "up" {
			name = "yieldingup"
			after = j + 1
		}
	}
	// Parting/farewell/goodbye word(s) and
	// authenticator app/device are the same label
	// with its head noun (fix round 23, P1-1AM:
	// "my parting word is sunshine", "my
	// authenticator app is sunshine").
	if after < len(tokens) && !tokens[after].symbol {
		switch name {
		case "parting", "farewell", "goodbye",
			// Fix round 24 (P1-1AN): send-off/
			// sign-off/valedictory/leave-taking
			// word(s) are the same label.
			"sendoff", "signoff", "valedictory",
			"leavetaking", "valediction", "adieu":
			if tokens[after].lower == "word" ||
				tokens[after].lower == "words" ||
				tokens[after].lower == "line" ||
				tokens[after].lower == "lines" ||
				tokens[after].lower == "salute" ||
				// Fix round 27 (P2): farewell
				// speech/address/glance/kiss/
				// remarks/toast heads.
				tokens[after].lower == "speech" ||
				tokens[after].lower == "address" ||
				tokens[after].lower == "glance" ||
				tokens[after].lower == "kiss" ||
				tokens[after].lower == "remarks" ||
				tokens[after].lower == "toast" ||
				// Fix round 26 (P1-1AQ):
				// parting/farewell/goodbye
				// song/gesture heads.
				tokens[after].lower == "song" ||
				tokens[after].lower == "gesture" {
				name += tokens[after].lower
				after++
			}
		case "yielding":
			// yielding-up (fix round 26).
			j := after
			if j < len(tokens) && tokens[j].symbol &&
				tokens[j].text == "-" {
				j++
			}
			if j < len(tokens) && !tokens[j].symbol &&
				tokens[j].lower == "up" {
				name = "yieldingup"
				after = j + 1
			}
		case "authenticator", "trezor":
			if tokens[after].lower == "app" ||
				tokens[after].lower == "device" {
				name += tokens[after].lower
				after++
			}
		case "ledger":
			if tokens[after].lower == "device" ||
				tokens[after].lower == "nano" {
				name += tokens[after].lower
				after++
			}
		}
	}
	// "serial number: sunshine" is the serial label
	// with its extension noun (fix round 20, P1-1AJ),
	// not a modifier mention.
	if (isIdAcronymLabel(name) ||
		name == "serial" || name == "imei" || name == "imsi" ||
		name == "meid" || name == "iccid" || name == "eid" ||
		name == "msisdn" || name == "uuid" || name == "guid" ||
		name == "vin" || name == "esn" || name == "cid" ||
		name == "uid" || name == "sid" ||
		name == "psid" || name == "oaid" ||
		name == "oid" || name == "did") &&
		after < len(tokens) &&
		!tokens[after].symbol &&
		(tokens[after].lower == "number" ||
			tokens[after].lower == "no" ||
			tokens[after].lower == "id") {
		name = "serial" + tokens[after].lower
		after++
	}
	// A carrier label with a provider-name value states
	// the provider, not a credential (fix round 19:
	// "carrier: grameenphone", "my carrier is singtel");
	// a bare word/passphrase value still refuses below.
	if name == "carrier" || name == "carriername" {
		seen := 0
		for j := after; j < len(tokens) && seen < 4; j++ {
			t := tokens[j]
			if t.symbol {
				if isClauseEnd(t) {
					break
				}
				continue
			}
			seen++
			if connectorWords[t.lower] ||
				determiners[t.lower] {
				continue
			}
			if innocentValueWords[t.lower] {
				return secretLabel{}, i, false
			}
			break
		}
	}
	// A device-class name label states the device's
	// name, not a credential (fix round 22, P2: "host
	// name: sunshine", "device name: sunshine"); a
	// digit-shape value still refuses elsewhere.
	// Account/network/wifi name labels keep refusing.
	switch name {
	case "hostname", "devicename":
		seen := 0
		for j := after; j < len(tokens) && seen < 4; j++ {
			t := tokens[j]
			if t.symbol {
				if isClauseEnd(t) {
					break
				}
				continue
			}
			seen++
			if connectorWords[t.lower] ||
				determiners[t.lower] {
				continue
			}
			// Single plain word only: a
			// multiword passphrase value
			// ("host name: blue tiger
			// moon") still refuses below.
			if !hasDigit(t.text) {
				if _, _, more := nextWordInClause(tokens, j+1); !more {
					return secretLabel{}, i, false
				}
			}
			break
		}
	}
	// Identifier labels with a descriptive value state
	// the identity, not a credential: a handle shape
	// ("username: irfan420x") or a network-name phrase
	// ("ssid: home-network", "hotspot name:
	// office-network") allows. A bare word/passphrase
	// value ("ssid: sunshine", "username: blue tiger
	// moon") still refuses below.
	if name == "username" || name == "ssid" ||
		strings.HasSuffix(name, "name") ||
		strings.HasSuffix(name, "id") ||
		strings.HasSuffix(name, "address") ||
		strings.HasSuffix(name, "number") ||
		strings.HasSuffix(name, "identifier") {
		descriptive := map[string]bool{
			"home": true, "office": true, "network": true,
			"wifi": true, "upstairs": true,
			"downstairs": true, "guest": true,
			"family": true, "house": true, "flat": true,
			"room": true, "building": true,
			"kitchen": true, "bedroom": true,
			"living": true, "main": true,
			"savings": true, "current": true,
			"checking": true, "joint": true,
			// Generic device values (fix round
			// 20, P2): "host name: laptop",
			// "device name: pixel" state the
			// device, not a credential. Scoped
			// to name/id labels, so a password
			// value still refuses elsewhere.
			"laptop": true, "desktop": true,
			"tablet": true, "phone": true,
			"pixel": true, "iphone": true,
			"galaxy": true, "notebook": true,
			"workstation": true, "monitor": true,
			"computer": true,
		}
		seen := 0
		for j := after; j < len(tokens) && seen < 4; j++ {
			t := tokens[j]
			if t.symbol {
				if isClauseEnd(t) {
					break
				}
				continue
			}
			seen++
			if connectorWords[t.lower] ||
				determiners[t.lower] {
				continue
			}
			if isUsernameShape(t) ||
				descriptive[t.lower] {
				return secretLabel{}, i, false
			}
			break
		}
	}
	if next, _, ok := nextWordInClause(tokens, after); ok &&
		(labelModifiers[next.lower] ||
			next.lower == "phrase" || next.lower == "phrases" ||
			next.lower == "username" || next.lower == "name" ||
			next.lower == "id" || next.lower == "provider" ||
			next.lower == "connection" || next.lower == "speed") {
		return secretLabel{}, i, false
	}
	colon := after < len(tokens) && tokens[after].symbol &&
		(tokens[after].text == ":" || tokens[after].text == "=")
	connector := false
	if next, _, ok := nextWordInClause(tokens, after); ok &&
		connectorWords[next.lower] {
		connector = true
	}
	possessive := false
	words := 0
	for j := i - 1; j >= 0 && words < 3; j-- {
		if tokens[j].symbol {
			break
		}
		words++
		if possessiveDeterminers[tokens[j].lower] {
			possessive = true
			break
		}
	}
	if !colon && !connector && !possessive {
		return secretLabel{}, i, false
	}
	// Identifier labels need the colon/connector shape:
	// a possessive mention alone ("type your username
	// to log in") states no value.
	if name == "username" || name == "ssid" ||
		strings.HasSuffix(name, "name") ||
		strings.HasSuffix(name, "id") ||
		strings.HasSuffix(name, "address") ||
		strings.HasSuffix(name, "identifier") ||
		strings.HasSuffix(name, "number") ||
		strings.HasSuffix(name, "fingerprint") {
		if !colon && !connector {
			return secretLabel{}, i, false
		}
	}
	// "my permit in is through the side door" is
	// way-in prose, not a permit value (fix round
	// 23); the fragment/structural way-in shapes
	// still refuse a stated value.
	if name == "permit" {
		if next, _, ok := nextWordInClause(tokens, after); ok &&
			(next.lower == "in" || next.lower == "through") {
			return secretLabel{}, i, false
		}
	}
	// "alarm: 6:30" is a clock time, not a value
	// (fix round 23, cf. fragment clock exemption).
	if name == "alarm" {
		j := after
		for j < len(tokens) && tokens[j].symbol &&
			(tokens[j].text == ":" || tokens[j].text == "=") {
			j++
		}
		if j+2 < len(tokens) &&
			digitsOnly(tokens[j].text) == tokens[j].text &&
			tokens[j].text != "" &&
			tokens[j+1].symbol && tokens[j+1].text == ":" &&
			digitsOnly(tokens[j+2].text) == tokens[j+2].text &&
			tokens[j+2].text != "" {
			h, m := 0, 0
			for _, r := range tokens[j].text {
				h = h*10 + int(r-'0')
			}
			for _, r := range tokens[j+2].text {
				m = m*10 + int(r-'0')
			}
			if h <= 23 && m < 60 {
				return secretLabel{}, i, false
			}
		}
	}
	// A pass/access-object/sound noun with a
	// descriptive complement states the object, not
	// a credential (fix round 21, P2: "my visitor
	// pass is blue"; fix round 22, P1-1AL/P2: "my
	// badge is blue", "my buzzer is loud", "my
	// licence is expired"); a bare-word value still
	// refuses below.
	if isIdAcronymLabel(name) {
		// Any *-id label with a descriptive
		// complement states the object, not a
		// credential (fix round 26, P2: "the
		// vivid is bright", "my solid is heavy",
		// "the timid is shy"); a bare-word value
		// still refuses below.
		seen := 0
		for j := after; j < len(tokens) && seen < 4; j++ {
			t := tokens[j]
			if t.symbol {
				if isClauseEnd(t) {
					break
				}
				continue
			}
			seen++
			if connectorWords[t.lower] ||
				determiners[t.lower] {
				continue
			}
			if isDescriptiveComplementToken(t.text, t.lower) {
				return secretLabel{}, i, false
			}
			break
		}
	}
	switch name {
	case "pass", "licence", "license", "badge",
		"wristband", "lanyard", "membership",
		"passkey", "fob", "keycard", "buzzer",
		"intercom", "chime", "ringtone", "doorbell",
		// Fix round 23 (P1-1AM/P2): submission/
		// permit/parting/alarm/bell/authenticator
		// family descriptive room.
		"submission", "response", "filing",
		"contribution", "permit", "authenticator",
		"authenticatorapp", "authenticatordevice",
		"yubikey", "dongle", "alarm", "bell",
		"parting", "farewell", "goodbye",
		"partingword", "partingwords",
		"farewellword", "farewellwords",
		"goodbyeword", "goodbyewords",
		"farewellspeech", "goodbyespeech",
		"partingspeech", "farewelladdress",
		"partingglance", "farewellkiss",
		"partingremarks", "farewellremarks",
		"partingtoast", "farewelltoast",
		// Fix round 24 (P1-1AN/P2): submission-kin,
		// farewell-kin and access-device descriptive
		// room ("the offering is generous", "my
		// send-off word is kind", "my smartcard is
		// scratched").
		"offering", "tender", "lodgement",
		"lodgment", "deposit", "application",
		"bid", "proposal", "donation",
		"remittance", "presentation",
		"valediction", "valedictory", "adieu",
		"sendoff", "signoff", "leavetaking",
		"sendoffword", "sendoffwords",
		"signoffword", "signoffwords",
		"valedictoryword", "valedictorywords",
		"leavetakingword", "leavetakingwords",
		"smartcard", "trezor", "trezordevice",
		"ledger", "ledgerdevice", "ledgernano",
		"wallet",
		// Fix round 25 (P1-1AO/P2): submission-kin,
		// farewell-kin, seed-device and *-id
		// lookalike descriptive room ("the proffer
		// is generous", "my final words are kind",
		// "my coldcard is black", "the orchid is
		// purple", "valid: yes").
		"proffer", "remittal", "consignment",
		"entrustment", "handover", "handin",
		"turnin", "handingover", "givingaway",
		"surrender", "tribute", "oblation",
		"presentment", "bestowal", "giveaway",
		"proffering", "bestowing",
		"departingwords", "departingword",
		"departingline", "departingsalute",
		"closingwords", "closingword",
		"closingline", "closingsalute",
		"lastwords", "lastword", "lastline",
		"finalwords", "finalword", "finalline",
		"partingline", "partingsalute",
		"farewellline", "farewellsalute",
		"goodbyeline", "goodbyesalute",
		"exitline", "exitwords", "exitword",
		"bonvoyage", "cheerio", "tata",
		"sayonara", "ciao", "adios",
		"aurevoir", "arrivederci",
		"hastalavista", "aloha", "shalom",
		"yubico", "solokey", "nitrokey",
		"onlykey", "safepal", "coldcard",
		"bitbox", "keepkey", "bitkey",
		"seedsigner", "seedvault", "seeddevice",
		"signingdevice", "signingkey",
		"hardwarekey", "hardwarewallet",
		"securitykey", "coldwallet",
		"cryptowallet", "passkeydevice",
		"otpdevice", "fidokey", "webauthnkey",
		"orchid", "pyramid", "hybrid",
		"valid", "candid",
		// Fix round 26 (P1-1AQ/P2): transfer-
		// noun, farewell-compound, seed-
		// compound, end-head and brand
		// descriptive room.
		"relinquishment", "cession", "forfeiture",
		"conferral", "conferment", "yielding",
		"libation", "sacrifice", "forfeit",
		"dispensation", "disbursement", "outlay",
		"delivery", "grant", "conferring",
		"dispensing", "delivering", "granting",
		"forfeiting", "relinquishing",
		"handingin", "turningover", "signingover",
		"givingover", "turningin", "signingin",
		"yieldingup", "swansong", "partingsong",
		"partinggesture", "farewellgesture",
		"farewellsong", "departinggesture",
		"departingsong", "goodbyegesture",
		"goodbyesong", "aufwiedersehen",
		"toodleoo", "solong", "byebye",
		"seeyoulater", "pippip", "seedwords",
		"seedword", "seedplate", "seedbackup",
		"seedsheet", "recoverywords",
		"recoveryword", "recoverybackup",
		"backupphrase", "backupwords",
		"backupword", "jadedevice", "jadewallet",
		"passportdevice", "passportwallet",
		"ngrave", "ellipal",
		"ellipaldevice", "cobo", "cobovault",
		"bitbox02", "foundationpassport",
		"extremeend", "extremetip", "veryend",
		"verytip", "absoluteend", "absolutetip":
		seen := 0
		for j := after; j < len(tokens) && seen < 4; j++ {
			t := tokens[j]
			if t.symbol {
				if isClauseEnd(t) {
					break
				}
				continue
			}
			seen++
			if connectorWords[t.lower] ||
				determiners[t.lower] {
				continue
			}
			// A kin value states a person, not a
			// credential ("the gate's response is
			// mother", fix round 23).
			if kinSubjectWords[t.lower] ||
				entryInnocentWords[t.lower] {
				return secretLabel{}, i, false
			}
			if isDescriptiveComplementToken(t.text, t.lower) {
				return secretLabel{}, i, false
			}
			switch t.lower {
			case "blue", "red", "green", "black",
				"white", "yellow", "orange",
				"purple", "pink", "brown",
				"grey", "gray", "beautiful",
				"musical", "pleasant", "pretty",
				"loud", "quiet", "melodic",
				"expired", "active", "valid",
				"expensive", "cheap", "broken",
				"ready", "refused", "warm",
				// Fix round 23 (P2).
				"shiny", "tight", "tangled",
				"yearly", "cheerful", "gentle",
				"sad", "polished", "loose",
				"knotted", "monthly", "annual",
				"mellow", "soft", "scratched",
				"snug", "late", "early", "small",
				"new", "lost", "muted", "stopped",
				"silenced", "snoozed", "yes", "no":
				return secretLabel{}, i, false
			}
			break
		}
	}
	return secretLabel{
		seq: []string{name}, kind: labelCred,
		category: "credential",
	}, after, true
}

// bengaliLockLabelAt judges bare Bengali লক as a credential
// label only in the possessive shapes (fix round 7, P1-1W;
// structural genitive fix round 8, P1-1X): a definite or
// genitive suffix on the label itself ("লকটা/লকটি হলো
// ৪৮২১", "লকটির নম্বর ৪৮২১", "লকের নম্বর …") or ANY
// genitive possessor before it — a word ending in the
// genitive suffix এর/র ("বাসার লক", "ঘরের লক", "অফিসের
// লক", "ওয়াইফাইয়ের লক", "আলমারির লক"), not an enumerated
// possessor list. A bare লক in ordinary prose ("দরজায় লক
// আছে", "লক ভালো") is not a label, and a predicate after
// the label ("ফোনের লক ভালো আছে", "দরজার লক ভাঙা") states
// no value.
func bengaliLockLabelAt(tokens []scanToken, i int) (secretLabel, bool) {
	if tokens[i].symbol {
		return secretLabel{}, false
	}
	w := tokens[i].lower
	label := secretLabel{seq: []string{"লক"}, kind: labelCred, category: "credential"}
	switch w {
	case "লকটা", "লকটি", "লকটার", "লকটির", "লকের", "লকগুলো", "লকগুলোর":
		return label, true
	case "লক":
	default:
		return secretLabel{}, false
	}
	prev, ok := prevWordToken(tokens, i)
	if !ok {
		return secretLabel{}, false
	}
	// Genitive possessor shape: এর/র suffix on any possessor
	// noun/pronoun (আমার/বাসার/ঘরের/অফিসের/আলমারির …). The
	// bare conjunction আর is too short to be a possessor.
	if len([]rune(prev.lower)) >= 3 &&
		(strings.HasSuffix(prev.lower, "এর") ||
			strings.HasSuffix(prev.lower, "র")) {
		return label, true
	}
	switch prev.lower {
	case "আমার", "তোমার", "তার", "আমাদের", "তাদের":
		return label, true
	}
	return secretLabel{}, false
}

// Value-verb shapes (fix round 6, P1-1V): a stated value with no
// label at all — "4821 unlocks my phone", "4821 opens the gate",
// "sunshine logs me into the wifi", "sunshine gets me into the
// wifi", "use 4821 to unlock my phone". The value heads the
// clause (or follows use/enter/type), the access verb and an
// access object follow. Determiner-led subjects ("the key opens
// the gate", "the cafe opens at nine"), biometric/key subjects
// ("face recognition unlocks my phone"), and non-access objects
// ("coffee gets me into trouble", "the bus gets me into the
// city") state no value and allow.
var accessObjects = map[string]bool{
	"phone": true, "gate": true, "door": true, "wifi": true,
	"app": true, "account": true, "gmail": true, "computer": true,
	"laptop": true, "lock": true, "building": true, "office": true,
	"home": true, "house": true, "car": true, "system": true,
	"website": true, "site": true, "bank": true, "bkash": true,
	"facebook": true, "instagram": true, "whatsapp": true,
	"telegram": true, "router": true, "device": true,
	"tablet": true, "iphone": true, "android": true,
	"windows": true, "server": true, "database": true,
	"portal": true, "dashboard": true, "inbox": true,
	"email": true, "profile": true, "room": true, "flat": true,
	"apartment": true, "garage": true, "safe": true,
	"vault": true, "entrance": true, "network": true,
	"internet": true, "hotspot": true, "sim": true,
	"channel": true, "group": true, "screen": true,
	"payment": true, "identity": true, "mobile": true,
	"keypad": true, "locker": true, "suitcase": true,
	"bicycle": true, "bike": true, "wallet": true,
	"modem": true, "alarm": true, "luggage": true,
	"drawer": true, "cupboard": true, "briefcase": true,
	"toolbox": true, "padlock": true, "cabinet": true,
}

var innocentAccessSubjects = map[string]bool{
	"face": true, "fingerprint": true, "biometric": true,
	"biometrics": true, "iris": true, "voice": true, "key": true,
	"keys": true, "card": true, "remote": true, "button": true,
	"app": true, "phone": true, "gesture": true, "pattern": true,
	"touch": true, "retina": true, "palm": true,
}

var directAccessVerbs = map[string]bool{
	"unlocks": true, "unlock": true, "unlocked": true,
	"opens": true, "open": true, "opened": true,
}

var pronounAccessVerbs = map[string]bool{
	"logs": true, "log": true, "logged": true,
	"signs": true, "sign": true, "signed": true,
	"gets": true, "get": true, "got": true,
	"lets": true, "let": true,
	"grants": true, "grant": true, "gives": true, "give": true,
}

var accessUseVerbs = map[string]bool{
	"use": true, "using": true, "enter": true, "entering": true,
	"type": true, "typing": true, "input": true, "try": true,
	"trying": true,
}

// accessObjectAfter reports whether an access object phrase
// starts at word index start in tokens: optional determiner/
// possessive and modifiers, then an access noun or a capitalised
// service name. Returns the token index just past the object.
func accessObjectAfter(tokens []scanToken, start int) (int, bool) {
	words := 0
	for i := start; i < len(tokens) && words < 4; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return i, false
			}
			continue
		}
		words++
		w := t.lower
		stem := w
		if len(stem) > 3 && strings.HasSuffix(stem, "s") {
			stem = stem[:len(stem)-1]
		}
		if accessObjects[w] || accessObjects[stem] {
			return i + 1, true
		}
		if isCapitalised(t.text) && words > 1 {
			return i + 1, true // "into Gmail/Orion" service name
		}
		if determiners[w] || physicalKeyModifiers[w] ||
			w == "front" || w == "back" || w == "main" {
			continue
		}
		return i, false
	}
	return start, false
}

// isAccessValue reports whether a clause-head token can be the
// stated value in a value-verb shape: digit-bearing, or a
// value-like word that is not a known innocent subject.
func isAccessValue(t scanToken) bool {
	if innocentAccessSubjects[t.lower] {
		return false
	}
	if hasDigit(t.text) {
		return len(digitsOnly(t.text)) >= 3 || isUsernameShape(t) ||
			(len([]rune(t.text)) >= 4 && len(digitsOnly(t.text)) >= 1)
	}
	return isValueLike(t) && len([]rune(t.text)) >= 3
}

// valueVerbRefuses scans for the value-verb shapes above, plus
// the structural scan below.
func valueVerbRefuses(text string) bool {
	if structuralGeneralRefuses(text) {
		return true
	}
	if verbIndependentRefuses(text) {
		return true
	}
	if structuralAccessRefuses(text) {
		return true
	}
	tokens := scanTokens(text)
	wordAt := func(i int) (scanToken, bool) {
		if i < 0 || i >= len(tokens) || tokens[i].symbol {
			return scanToken{}, false
		}
		return tokens[i], true
	}
	for i := 0; i < len(tokens); i++ {
		t, ok := wordAt(i)
		if !ok {
			continue
		}
		// "<access verb> … with <value>": "my phone unlocks
		// with 4821", "the gate opens with sunshine". A
		// determiner/biometric after with states no value
		// ("opens with a key", "unlocks with face recognition").
		if t.lower == "with" {
			if v, ok := wordAt(i + 1); ok && isAccessValue(v) {
				for k := i - 1; k >= 0 && k >= i-5; k-- {
					u, ok := wordAt(k)
					if !ok {
						continue
					}
					if directAccessVerbs[u.lower] || pronounAccessVerbs[u.lower] {
						return true
					}
				}
			}
			continue
		}
		// "use/enter/type <value> to unlock/open/log…"
		if accessUseVerbs[t.lower] {
			// An adverb after the entry verb is not
			// the value (fix round 16, P2): "typing
			// quickly unlocks my phone".
			if v, ok := wordAt(i + 1); ok && isAccessValue(v) &&
				!adverbWords[v.lower] &&
				!strings.HasSuffix(v.lower, "ly") {
				j := i + 2
				if to, ok := wordAt(j); ok && to.lower == "to" {
					j++
				}
				if verb, ok := wordAt(j); ok &&
					(directAccessVerbs[verb.lower] || pronounAccessVerbs[verb.lower] ||
						verb.lower == "access") {
					return true
				}
			}
			continue
		}
		if !isAccessValue(t) || innocentValueWords[t.lower] ||
			kinSubjectWords[t.lower] {
			// Abstract subjects are values here too (fix
			// round 9, P1-1Y): the doors metaphor is
			// recognised by doorMetaphor (abstract subject
			// only), not by exempting the word everywhere.
			continue
		}
		// An entry-action gerund clause head states the
		// action, not a value (fix round 16, P2):
		// "pressing/tapping/swiping quickly unlocks my
		// phone".
		if strings.HasSuffix(t.lower, "ing") {
			switch accessVerbLemma(t.lower) {
			case "type", "enter", "use", "press", "tap",
				"swipe", "scan", "show", "input", "key",
				"dial", "punch", "insert", "feed",
				"submit", "present", "flash":
				continue
			}
		}
		// The value heads its clause, or follows a framing
		// word; a determiner/pronoun before it makes it an
		// ordinary subject noun phrase.
		if i > 0 {
			prev := tokens[i-1]
			if !prev.symbol {
				switch prev.lower {
				case "remember", "know", "that", "note", "please":
				default:
					continue
				}
			} else if !isClauseEnd(prev) && !isQuoteSymbol(prev) {
				continue
			}
		}
		// Optional second passphrase word, then the verb;
		// optional "is what/that" between value and verb.
		for _, verbIdx := range []int{i + 1, i + 2, i + 3} {
			verb, ok := wordAt(verbIdx)
			if !ok {
				break
			}
			if verbIdx == i+2 {
				mid, _ := wordAt(i + 1)
				if mid.lower == "is" || mid.lower == "was" {
					if verb.lower != "what" && verb.lower != "that" {
						break
					}
					continue
				}
				if !isAccessValue(mid) ||
					adverbWords[mid.lower] ||
					strings.HasSuffix(mid.lower, "ly") {
					break // adverb, not a passphrase word
				}
			}
			if verbIdx == i+3 {
				mid1, _ := wordAt(i + 1)
				mid2, _ := wordAt(i + 2)
				if !((mid1.lower == "is" || mid1.lower == "was") &&
					(mid2.lower == "what" || mid2.lower == "that")) {
					break
				}
			}
			if directAccessVerbs[verb.lower] {
				if end, ok := accessObjectAfter(tokens, verbIdx+1); ok &&
					!doorMetaphor(tokens, end, t) {
					return true
				}
			}
			if pronounAccessVerbs[verb.lower] {
				// A capitalised subject is not automatically a
				// person (fix round 9, P1-1Y): "Sunshine gives
				// me access…" refuses like the lowercase form;
				// person-context forms ("my boss gives…",
				// "Mr Rahim gives…") are judged in the
				// structural scan, and a determiner/title-led
				// subject never reaches here as a clause head
				// value in the same shape.
				j := verbIdx + 1
				if pron, ok := wordAt(j); ok && pronouns[pron.lower] {
					j++
					if acc, ok := wordAt(j); ok && acc.lower == "access" {
						return true // "4821 grants/gives me access"
					}
					if prep, ok := wordAt(j); ok &&
						(prep.lower == "into" || prep.lower == "in" ||
							prep.lower == "on" || prep.lower == "to") {
						if prep.lower == "in" {
							if next, ok := wordAt(j + 1); !ok ||
								isClauseEnd(tokens[min(j+1, len(tokens)-1)]) ||
								adverbWords[next.lower] {
								return true // "logs/gets me in"
							}
						}
						if _, ok := accessObjectAfter(tokens, j+1); ok {
							return true
						}
						if prep.lower == "in" {
							if to, ok := wordAt(j + 1); ok && to.lower == "to" {
								if _, ok := accessObjectAfter(tokens, j+2); ok {
									return true // "signs me in to gmail"
								}
							}
						}
					}
				} else if prep, ok := wordAt(j); ok && prep.lower == "into" {
					// "sunshine logs into the wifi"
					if _, ok := accessObjectAfter(tokens, j+1); ok {
						return true
					}
				}
			}
		}
	}
	return false
}

// Structural value-verb scan (fix round 7, P1-1W): the round-6
// shapes were an enumeration of exact verb forms, so a modal
// ("4821 will unlock my phone"), a needed/required wrapper
// ("sunshine is needed to unlock the wifi"), an entry verb
// ("tap/dial/key in/put in 4821 …"), or an accept/verify/
// authenticate/authorize/bypass verb walked past. This scan is
// positional, not phrasal: within one sentence, an access-verb
// LEMMA (stemmed, modals/auxiliaries ignored) plus an access
// object/context (phone/wifi/gate/door/lock/account/app/
// device/… or the access/identity/payment context) plus a
// value-like token in VALUE POSITION — subject of the access
// verb ("4821 will unlock…", "sunshine verifies my identity")
// or object of an entry/need/accept/take verb ("tap 4821…",
// "you need sunshine…", "my phone accepts 4821") — refuses.
//
// Innocent by construction: a determiner-led or biometric/key
// subject states no value ("the key opens the gate", "face id
// unlocks my phone"); a non-access object states no credential
// ("coffee opens my eyes", "music gets me into a good mood");
// a grammar/innocent object states no value ("need a key /
// permission", "type your name", "phone accepts calls",
// "unlocking my phone takes a minute").
var accessVerbLemmas = map[string]bool{
	"unlock": true, "open": true, "access": true, "log": true,
	"sign": true, "get": true, "let": true, "enter": true,
	"type": true, "tap": true, "dial": true, "key": true,
	"put": true, "use": true, "accept": true, "verify": true,
	"authenticate": true, "authorize": true, "authorise": true,
	"bypass": true, "need": true, "require": true,
	"grant": true, "give": true, "provide": true, "take": true,
	"input": true, "press": true, "punch": true, "insert": true,
	"try": true,
	// Fix round 8 (P1-1X): connect/join with a value,
	// disable/turn off alarm, activate account, works
	// on/for a device.
	"connect": true, "join": true, "disable": true,
	"deactivate": true, "activate": true, "work": true,
	"turn": true, "switch": true,
	// Fix round 9 (P1-1Y): pair/link a value, silence/
	// enable/disarm/arm/start with a value.
	"pair": true, "link": true, "silence": true,
	"enable": true, "disarm": true, "arm": true,
	"start": true,
	// Fix round 10 (P1-1Z): the synonym families —
	// mute/shut/quiet (silence kin), boot/ignite/crank
	// (start kin), unbolt/unlatch/release/lock/close
	// (open/unlock kin), hook/admit/sync/power/plug
	// (connect kin).
	"mute": true, "shut": true, "quiet": true, "hush": true,
	"boot": true, "ignite": true, "crank": true,
	"fire": true, "wake": true,
	"unbolt": true, "unlatch": true, "release": true,
	"lock": true, "close": true, "bolt": true,
	"latch": true, "seal": true, "fasten": true,
	"hook": true, "admit": true, "sync": true,
	"power": true, "plug": true,
	// Fix round 11 (P1-1AA): the next synonym families —
	// stop/cancel/snooze/kill (silence kin), restart/
	// reboot/launch/revive (start kin), block/bar/chain
	// (lock kin, and the base of generic un- forms),
	// attach/enroll/register/bridge/tether (connect kin),
	// demand/call-for/respond-to/match/assigned-to kin
	// (require/accept kin), feed/submit (entry kin).
	"stop": true, "cancel": true, "snooze": true,
	"kill": true, "halt": true, "pause": true,
	"still":   true,
	"restart": true, "reboot": true, "launch": true,
	"revive": true, "awaken": true, "reset": true,
	"restore": true,
	"block":   true, "bar": true, "chain": true,
	"attach": true, "enroll": true, "register": true,
	"bridge": true, "tether": true, "onboard": true,
	"provision": true, "disconnect": true, "detach": true,
	"demand": true, "expect": true, "want": true,
	// Fix round 23 (P1-1AM): anticipate/await are
	// expect-kin ("what the system anticipates").
	"anticipate": true, "await": true,
	"request": true, "ask": true, "insist": true,
	"call": true, "respond": true, "answer": true,
	"react": true, "reply": true, "recognise": true,
	"recognize": true, "validate": true, "run": true,
	"operate": true, "match": true, "fit": true,
	"suit": true, "correspond": true, "assign": true,
	"reserve": true, "tie": true, "designate": true,
	"allocate": true, "dedicate": true, "earmark": true,
	"associate": true, "bind": true,
	"feed": true, "submit": true, "supply": true,
	"present": true, "show": true, "flash": true,
	"swipe": true, "scan": true, "deliver": true,
	// Fix round 24 (P1-1AN): tender/relay/offer/
	// furnish/lodge/deposit presentation verbs, and
	// foresee/count-on/look-forward-to/bank-on/hope
	// expect-kin verbs (noun uses guarded in the
	// verb loop: "the count doubles").
	"tender": true, "relay": true, "offer": true,
	"furnish": true, "lodge": true, "deposit": true,
	"foresee": true, "count": true, "look": true,
	"bank": true, "hope": true,
	// Fix round 25 (P1-1AO): proffer/disclose/
	// bestow/surrender/yield/pass-over presentation
	// verbs and rely-on/long-for expect kin.
	"proffer": true, "disclose": true,
	"bestow": true, "surrender": true,
	"yield": true, "pass": true,
	"rely": true, "long": true,
	// Fix round 26 (P1-1AQ): transfer verbs
	// (confer/dole-out/fork-over/part-with/
	// relinquish/forfeit/mete-out) and expect
	// kin (lean-on/thirst-for/cry-out-for/
	// hinge-on). make-over/set-store-by ride
	// entryLemma (ordinary verbs elsewhere).
	"confer": true, "dole": true, "fork": true,
	"part": true, "relinquish": true,
	"forfeit": true, "mete": true,
	"lean": true, "thirst": true, "cry": true,
	"hinge": true,
}

// accessVerbLemma stems a word to an access-verb lemma, or "":
// suffix stripping (unlocking/unlocked/unlocks, bypasses,
// verifies, needed, required, typing, tapping, logging) with
// e-restoration and undoubling, plus the irregulars.
func accessVerbLemma(w string) string {
	switch w {
	case "long":
		// Adjective "long" is not the expect verb
		// (fix round 25): only longs/longing are.
		return ""
	case "longs", "longing", "longed":
		return "long"
	case "got", "getting":
		return "get"
	case "took", "taken":
		return "take"
	case "gave", "given":
		return "give"
	case "ran":
		return "run"
	case "fed":
		return "feed"
	case "shown", "showed":
		return "show"
	case "bound":
		return "bind"
	case "tied", "tying":
		return "tie"
	}
	candidates := []string{w}
	undouble := func(s string) string {
		if len(s) >= 2 && s[len(s)-1] == s[len(s)-2] {
			return s[:len(s)-1]
		}
		return s
	}
	switch {
	case strings.HasSuffix(w, "ies") && len(w) > 3:
		candidates = append(candidates, w[:len(w)-3]+"y")
	case strings.HasSuffix(w, "ied") && len(w) > 3:
		candidates = append(candidates, w[:len(w)-3]+"y")
	case strings.HasSuffix(w, "ing") && len(w) > 4:
		base := w[:len(w)-3]
		candidates = append(candidates, base, base+"e", undouble(base))
	case strings.HasSuffix(w, "ed") && len(w) > 3:
		base := w[:len(w)-2]
		candidates = append(candidates, base, base+"e", undouble(base))
	case strings.HasSuffix(w, "es") && len(w) > 3:
		candidates = append(candidates, w[:len(w)-2], w[:len(w)-1])
	case strings.HasSuffix(w, "s") && len(w) > 2:
		candidates = append(candidates, w[:len(w)-1])
	}
	for _, c := range candidates {
		if accessVerbLemmas[c] {
			return c
		}
	}
	// Generic un- forms (fix round 11, P1-1AA): un+verb
	// is the same access shape as the verb — unseal/
	// unfasten/unchain/unblock/unbar/unplug/unhook/
	// unmute/unlock kin need no enumeration. The lemma
	// keeps the un- prefix so position rules can treat
	// the family generically.
	for _, c := range candidates {
		if strings.HasPrefix(c, "un") && len(c) > 4 &&
			accessVerbLemmas[c[2:]] {
			return "un" + c[2:]
		}
	}
	return ""
}

// innocentValueWords in value position state no credential:
// the label nouns themselves, the biometric/key means, and
// the ordinary need/accept/take objects.
var innocentValueWords = map[string]bool{
	"help": true, "time": true, "permission": true,
	"approval": true, "effort": true, "minute": true,
	"minutes": true, "second": true, "seconds": true,
	"hour": true, "hours": true, "payment": true,
	"cash": true, "name": true, "username": true,
	"identity": true, "access": true, "authentication": true,
	"authorization": true, "authorisation": true,
	"password": true, "passwords": true, "passcode": true,
	"pin": true, "pins": true, "code": true, "codes": true,
	"key": true, "keys": true, "card": true, "cards": true,
	"otp": true, "token": true, "secret": true,
	"credential": true, "credentials": true, "login": true,
	"fingerprint": true, "face": true, "biometric": true,
	"biometrics": true, "recognition": true, "pattern": true,
	"gesture": true, "remote": true, "button": true,
	"version": true,
	// Carrier/provider names (fix round 19): "carrier:
	// grameenphone" states the provider, not a value.
	"grameenphone": true, "banglalink": true,
	"robi": true, "teletalk": true, "singtel": true,
	"starhub": true, "simba": true, "vodafone": true,
	"airtel": true, "jio": true,
}

// abstractWords are exempt ONLY in abstract-object positions
// (fix round 9, P1-1Y): the opens-doors metaphor with an
// abstract subject ("education opens the door to a better
// life", "patience opens doors") and a quality object of
// takes/requires/needed ("unlocking my phone takes
// patience", "the wifi requires patience"). In every other
// value position an abstract word with a concrete access
// object is a stated value: "patience/love/music/work
// unlocks my phone", "money opens the gate", "the wifi
// requires love", "love connects me to the wifi" refuse.
var abstractWords = map[string]bool{
	"patience": true, "strength": true, "courage": true,
	"knowledge": true, "education": true, "money": true,
	"music": true, "kindness": true, "honesty": true,
	"discipline": true, "practice": true, "experience": true,
	"luck": true, "love": true, "faith": true, "wisdom": true,
	"energy": true, "focus": true, "care": true,
	"attention": true, "determination": true,
	"persistence": true, "talent": true, "confidence": true,
	"creativity": true, "work": true,
	// Fix round 10 (P2): hope/truth open doors too.
	"hope": true, "truth": true, "trust": true,
	"joy": true, "peace": true, "freedom": true,
	// Fix round 11 (P2): generosity/curiosity open doors;
	// laughter/darkness/rain and ambient kin silence a
	// room/city. Concrete access objects still refuse.
	"dawn": true, "dusk": true, "sunrise": true,
	"sunset": true, "daybreak": true, "nightfall": true,
	"generosity": true, "curiosity": true,
	"laughter": true, "darkness": true, "rain": true,
	"gratitude": true, "imagination": true,
	"compassion": true, "empathy": true,
	"humility": true, "perseverance": true,
	"optimism": true, "enthusiasm": true,
	"bravery": true, "wind": true, "thunder": true,
	"snow": true, "night": true, "fog": true,
	"storm": true, "silence": true,
	// Fix round 13 (P2): travel/exercise broaden/
	// strengthen; concrete access objects still refuse.
	"travel": true, "exercise": true,
	"rest": true, "sleep": true,
	// Fix round 30 (P1-1AY): ordinary abstract
	// nouns in authored titles/descriptions
	// ("Editor choice", "Replacement") are known
	// vocabulary, not an unknown label/value split.
	"choice": true, "replacement": true,
}

// abstractQualityWords are the abstract words that state no
// credential as the object of takes/requires/need: a quality
// the task demands, not a value it accepts.
var abstractQualityWords = map[string]bool{
	"patience": true, "strength": true, "courage": true,
	"discipline": true, "persistence": true,
	"determination": true, "focus": true, "care": true,
	"attention": true, "effort": true,
}

// modalAuxWords are ignored between a value and its access
// verb: "4821 will/can/is going to unlock…", "sunshine is
// needed…".
var modalAuxWords = map[string]bool{
	"will": true, "can": true, "could": true, "would": true,
	"shall": true, "should": true, "must": true, "may": true,
	"might": true, "is": true, "are": true, "was": true,
	"were": true, "be": true, "been": true, "being": true,
	"has": true, "have": true, "had": true, "do": true,
	"does": true, "did": true, "going": true, "gonna": true,
	"to": true, "really": true, "just": true, "still": true,
	"also": true, "now": true, "already": true, "always": true,
	"often": true, "never": true,
}

func isAccessObjectWord(w string) bool {
	if accessObjects[w] {
		return true
	}
	return len(w) > 3 && strings.HasSuffix(w, "s") &&
		accessObjects[w[:len(w)-1]]
}

// isStructuralValue reports whether a token in value position
// can be the stated credential: a digit group, a username
// shape, or a non-function word that is not an innocent means/
// label/object noun.
func isStructuralValue(t scanToken) bool {
	w := t.lower
	if innocentValueWords[w] || innocentAccessSubjects[w] ||
		isAccessObjectWord(w) {
		return false
	}
	if hasDigit(t.text) {
		return len(digitsOnly(t.text)) >= 2 || isUsernameShape(t)
	}
	return isValueLike(t) && len([]rune(t.text)) >= 3
}

// personContextExempt: NO title/apposition form is a person
// in value position (fix round 10, P1-1Z, closing the round-9
// hole): "unlocked by Mr Sunshine", "enter Mr Sunshine into
// the app" and "Sunshine the guard gives me access…" refuse
// exactly like the bare capitalised value — a title or a role
// apposition is as easy to type around a password as
// capitalisation is. A person is recognised ONLY as a
// determiner-led role/institution ("the guard opens…",
// "my boss gives…", "disabled by the guard", "activated by
// the bank" — these never reach value position) or the
// by-hand idiom. titleWords/roleWords remain for recognising
// the title/apposition VALUE shapes themselves.
var titleWords = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "miss": true,
	"dr": true, "sir": true, "madam": true, "officer": true,
	"inspector": true, "sergeant": true, "captain": true,
}

var roleWords = map[string]bool{
	"guard": true, "officer": true, "boss": true,
	"manager": true, "admin": true, "administrator": true,
	"clerk": true, "technician": true, "engineer": true,
	"owner": true, "operator": true, "supervisor": true,
	"attendant": true, "staff": true,
}

func personContextExempt(words []scanToken, idx int) bool {
	return false
}

// agentIdiomWords after "by" state a manner, not a value:
// "the guard opens the gate by hand" (fix round 9, P2),
// "the gate opens by itself/by force/by default".
var agentIdiomWords = map[string]bool{
	"hand": true, "hands": true, "itself": true,
	"force": true, "default": true, "accident": true,
	"mistake": true, "chance": true,
}

// abstractDoorDestinations: "opens the door to happiness/a
// better life/success" is the metaphor, not a door code.
var abstractDoorDestinations = map[string]bool{
	"happiness": true, "life": true, "success": true,
	"future": true, "opportunity": true, "opportunities": true,
	"freedom": true, "peace": true, "joy": true,
	"health": true, "wealth": true, "prosperity": true,
	"greatness": true, "excellence": true, "growth": true,
	"learning": true, "knowledge": true, "wisdom": true,
}

// doorMetaphor reports whether the access object ending at
// token end in tokens is a metaphorical door: plural bare
// "doors" ("hard work opens doors in Singapore") or "door
// to <abstract>" ("education opens the door to a better
// life"), with an ABSTRACT subject only (fix round 9,
// P1-1Y). A value subject ("sunshine/4821 opens doors",
// "sunshine opens the doors") and a concrete destination
// ("sunshine opens doors to my office") still refuse.
func doorMetaphor(tokens []scanToken, end int, subject scanToken) bool {
	if !abstractWords[subject.lower] || end == 0 || end > len(tokens) {
		return false
	}
	obj := tokens[end-1].lower
	if obj == "doors" {
		return true
	}
	if obj != "door" {
		return false
	}
	words := 0
	for i := end; i < len(tokens) && words < 5; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			continue
		}
		words++
		if words == 1 {
			if t.lower != "to" {
				return false
			}
			continue
		}
		if abstractDoorDestinations[t.lower] {
			return true
		}
		if isAccessObjectWord(t.lower) {
			return false
		}
	}
	return false
}

// structuralAccessRefuses is the positional scan described
// above, sentence by sentence, plus the Bengali দিলে shape.
// stripParentheticalTokens drops short parenthetical spans
// set off by paired commas, dashes, parentheses, brackets
// or braces (fix round 15, P1-1AE/P2): "mother, you know,
// opened my trunk" is a person subject and "the wifi
// checks, at home, for sunshine" still states the value,
// so the span must not break the clause for the word scan.
// A span containing an access noun or a digit group is
// kept: "(wifi)"/"(4821)" can be the label/value itself.
func stripParentheticalTokens(raw []scanToken) []scanToken {
	var out []scanToken
	for i := 0; i < len(raw); i++ {
		t := raw[i]
		if t.symbol && len(out) > 0 {
			var closers map[string]bool
			switch t.text {
			case ",":
				closers = map[string]bool{",": true}
			case "—", "–":
				closers = map[string]bool{"—": true, "–": true}
			case "(":
				closers = map[string]bool{")": true}
			case "[":
				closers = map[string]bool{"]": true}
			case "{":
				closers = map[string]bool{"}": true}
			}
			if closers != nil {
				words := 0
				keep := false
				dropped := false
				for j := i + 1; j < len(raw) && j <= i+14; j++ {
					u := raw[j]
					if u.symbol && closers[u.text] {
						if words >= 1 && words <= 5 && !keep {
							i = j
							dropped = true
						}
						break
					}
					if u.symbol {
						if u.text == "." || u.text == "!" ||
							u.text == "?" || u.text == ";" {
							break
						}
						continue
					}
					words++
					if isAccessContextWord(u.lower) ||
						hasDigit(u.text) {
						keep = true
					}
				}
				if dropped {
					continue
				}
			}
		}
		out = append(out, t)
	}
	return out
}

func structuralAccessRefuses(text string) bool {
	tokens := stripParentheticalTokens(scanTokens(text))
	var sentence []scanToken
	flush := func() bool {
		ok := structuralSentenceRefuses(sentence)
		sentence = nil
		return ok
	}
	for i, t := range tokens {
		if t.symbol {
			if t.text == "." || t.text == "!" || t.text == "?" ||
				t.text == "।" || t.text == ";" {
				// Dot-joined digit group, not a sentence
				// end ("4.8.2.1 unlocks…", fix round 14).
				if t.text == "." && i > 0 && i+1 < len(tokens) &&
					!tokens[i-1].symbol && !tokens[i+1].symbol &&
					hasDigit(tokens[i-1].text) &&
					hasDigit(tokens[i+1].text) {
					continue
				}
				if flush() {
					return true
				}
			}
			continue
		}
		sentence = append(sentence, t)
	}
	return flush()
}

// barePassiveSubject reports a bare noun subject of a
// be+participle at verb index k ("trunk is unsealed by
// sunshine", fix round 11): the word two positions before
// the participle is a bare noun and the word before it a
// be-auxiliary.
func barePassiveSubject(words []scanToken, k int,
	bareNounAt func(int) (bool, bool)) bool {
	if k < 2 {
		return false
	}
	switch words[k-1].lower {
	case "is", "are", "was", "were", "be", "been", "being",
		"gets", "got":
	default:
		return false
	}
	bare, _ := bareNounAt(k - 2)
	return bare
}

func structuralSentenceRefuses(words []scanToken) bool {
	if bengaliDileRefuses(words) {
		return true
	}
	hasObject := func(from, to, exclude int) bool {
		for i := from; i < to && i < len(words); i++ {
			if i != exclude && isAccessObjectWord(words[i].lower) {
				return true
			}
		}
		return false
	}

	// Determiner-NP access object (fix round 10, P1-1Z):
	// the object of an open/unlock/lock-type verb is ANY
	// possessive/determiner noun phrase ("my trunk/
	// backpack/closet/fridge/strongbox", "the quuxbox") —
	// no access-object list dependence. Only a clearly
	// metaphor/abstract object noun states no credential
	// ("coffee opens my eyes", "music opens my heart").
	abstractObjectWords := map[string]bool{
		"eyes": true, "eye": true, "heart": true, "hearts": true,
		"mind": true, "soul": true, "imagination": true,
		"potential": true, "mood": true, "spirit": true,
		"pain": true, "tension": true, "focus": true,
		"happiness": true, "success": true, "future": true,
		"confidence": true, "courage": true, "patience": true,
		"strength": true, "determination": true,
		"persistence": true, "discipline": true,
		"creativity": true, "talent": true, "luck": true,
		"faith": true, "wisdom": true, "knowledge": true,
		"education": true, "kindness": true, "honesty": true,
		"experience": true, "practice": true, "energy": true,
		"attention": true, "care": true, "love": true,
		"hope": true, "truth": true, "trust": true,
		"joy": true, "peace": true, "freedom": true,
		"life": true, "opportunity": true, "opportunities": true,
		"minds": true, "spirits": true, "souls": true,
		"moods": true,
	}
	ambientObjectWords := map[string]bool{
		"room": true, "rooms": true, "space": true,
		"hall": true, "crowd": true, "noise": true,
		// Fix round 11 (P2): rain hushes the city.
		"city": true, "town": true, "village": true,
		"street": true, "streets": true, "world": true,
		"neighbourhood": true, "neighborhood": true,
		"audience": true,
	}
	possessiveWords := map[string]bool{
		"my": true, "your": true, "his": true, "her": true,
		"their": true, "our": true, "its": true,
	}
	// npAt reports a determiner-led noun phrase at start:
	// determiner + 1-3 noun-like words. Returns the end
	// index (exclusive) and whether any noun word is a
	// metaphor/abstract or ambient object. Fix round 11
	// (P1-1AA): the determiner set includes the quantified
	// forms one/some/each/another/any/every, and a
	// possessive-name NP ("Rahim's trunk", "mother's
	// trunk", "parents' trunk") is the same shape.
	quantifierWords := map[string]bool{
		"one": true, "some": true, "each": true,
		"another": true, "any": true, "every": true,
		"all": true, "both": true, "certain": true,
	}
	kinWords := map[string]bool{
		"mother": true, "father": true, "parent": true,
		"brother": true, "sister": true, "son": true,
		"daughter": true, "wife": true, "husband": true,
		"friend": true, "neighbour": true, "neighbor": true,
		"uncle": true, "aunt": true, "cousin": true,
		"grandmother": true, "grandfather": true,
		"parents": true, "mothers": true, "fathers": true,
		"brothers": true, "sisters": true, "friends": true,
		"neighbours": true, "neighbors": true,
	}
	npAt := func(start int) (int, bool, bool, bool) {
		if start < 0 || start+1 >= len(words) {
			return start, false, false, false
		}
		nounStart := -1
		switch {
		case determiners[words[start].lower] ||
			quantifierWords[words[start].lower]:
			nounStart = start + 1
		case words[start+1].lower == "s" &&
			(isCapitalised(words[start].text) ||
				kinWords[words[start].lower] ||
				roleWords[words[start].lower]):
			// Possessive-name NP: the apostrophe is a
			// symbol token, dropped from words, leaving
			// "<name> s <noun>".
			if start+2 >= len(words) {
				return start, false, false, false
			}
			nounStart = start + 2
		case kinWords[words[start].lower] &&
			strings.HasSuffix(words[start].lower, "s"):
			// Plural possessive without the s token:
			// "parents' trunk" -> "parents trunk".
			nounStart = start + 1
		default:
			return start, false, false, false
		}
		end := nounStart
		abstract, ambient := false, false
		for end < len(words) && end <= nounStart+2 {
			w := words[end].lower
			if functionWords[w] || pronouns[w] ||
				connectorWords[w] || modalAuxWords[w] ||
				adverbWords[w] || accessVerbLemma(w) != "" {
				break
			}
			if abstractObjectWords[w] {
				abstract = true
			}
			if ambientObjectWords[w] {
				ambient = true
			}
			end++
		}
		if end == nounStart {
			return start, false, false, false
		}
		return end, abstract, ambient, true
	}
	// bareNounAt: a bare noun object/subject word ("opens
	// trunk", "trunk requires…", fix round 11) — a
	// value-like word that is not grammar, an adverb, a
	// verb, or a metaphor/abstract object.
	bareNounAt := func(idx int) (bool, bool) {
		if idx < 0 || idx >= len(words) {
			return false, false
		}
		w := words[idx].lower
		if functionWords[w] || pronouns[w] ||
			connectorWords[w] || modalAuxWords[w] ||
			adverbWords[w] || determiners[w] ||
			quantifierWords[w] || abstractObjectWords[w] ||
			accessVerbLemma(w) != "" || hasDigit(words[idx].text) {
			return false, false
		}
		return isValueLike(words[idx]) &&
				len([]rune(words[idx].text)) >= 3,
			ambientObjectWords[w]
	}
	// objectNP: a determiner NP as the verb's object, a
	// leading particle ignored ("shuts off the alarm",
	// "boots up my laptop"). Abstract-object NPs allow.
	objectNP := func(verbIdx int, lemma string) (bool, bool) {
		j := verbIdx + 1
		if j < len(words) {
			switch words[j].lower {
			case "off", "on", "up", "down", "out":
				j++
			case "in":
				// "plugs/hooks in my phone" only; "opens
				// in the morning" is not an object.
				if lemma == "plug" || lemma == "hook" {
					j++
				}
			}
		}
		_, abstract, ambient, ok := npAt(j)
		if ok {
			return !abstract, ambient
		}
		// Bare noun object of an open-type verb ("opens
		// trunk", "stops alarm", "restarts laptop", fix
		// round 11, P1-1AA). Connect-kin verbs keep the
		// determiner-NP requirement ("sunshine connects
		// people" is prose).
		switch lemma {
		case "unlock", "open", "bypass", "access",
			"lock", "close", "unbolt", "unlatch", "release",
			"bolt", "latch", "seal", "fasten",
			"block", "bar", "chain",
			"disable", "deactivate", "activate", "silence",
			"enable", "disarm", "arm", "start",
			"mute", "shut", "quiet", "hush", "boot", "ignite",
			"crank", "fire", "wake", "power",
			"stop", "cancel", "snooze", "kill", "halt",
			"pause", "still", "restart", "reboot",
			"launch", "revive", "awaken", "reset", "restore",
			"run", "operate":
			return bareNounAt(j)
		}
		if strings.HasPrefix(lemma, "un") {
			return bareNounAt(j)
		}
		return false, false
	}
	// hasNPContext: a non-abstract determiner NP in range
	// (the access context need not be a listed object:
	// "my fridge requires sunshine").
	hasNPContext := func(from, to, exclude int) bool {
		for k := from; k < to && k < len(words); k++ {
			if k == exclude {
				continue
			}
			if _, abstract, _, ok := npAt(k); ok && !abstract {
				return true
			}
		}
		return false
	}
	// valuePhraseAt: a value at idx, including the title
	// form ("by/enter Mr Sunshine" — fix round 10).
	valuePhraseAt := func(idx int) (int, bool) {
		if idx < 0 || idx >= len(words) {
			return idx, false
		}
		if titleWords[words[idx].lower] && idx+1 < len(words) &&
			isCapitalised(words[idx+1].text) &&
			isStructuralValue(words[idx+1]) {
			return idx + 1, true
		}
		if isStructuralValue(words[idx]) {
			return idx, true
		}
		return idx, false
	}
	// subjectIndex: the token heading the verb phrase,
	// modals/auxiliaries ignored.
	subjectIndex := func(verbIdx int) int {
		// Chain-aware (fix round 14): "mother helps
		// unlock…", "mother helps me unlock…",
		// "sunshine tries to dismiss…" — the subject
		// heads the whole chain, not the final verb, so
		// a person subject allows and a value subject
		// refuses through the chain.
		chainHead := func(w string) bool {
			switch w {
			case "help", "helps", "helped", "try", "tries",
				"tried", "let", "lets", "allow", "allows",
				"enable", "enables", "permit", "permits":
				return true
			}
			return false
		}
		j := verbIdx - 1
		adverbSkipped := false
		for j >= 0 {
			for j >= 0 && modalAuxWords[words[j].lower] {
				j--
			}
			// Reduced relative participle before the
			// adverbial (fix round 16, P1-1AF):
			// "mother/sunshine used daily opens…"
			// — the subject heads the participle.
			if adverbSkipped && j >= 1 &&
				(strings.HasSuffix(words[j].lower, "ed") ||
					strings.HasSuffix(words[j].lower, "en")) {
				j--
				adverbSkipped = false
				continue
			}
			// Adverbial material before the verb is
			// not the subject (fix round 16, P1-1AF/
			// P2): "kindness in turn opens doors",
			// "typing quickly unlocks my phone",
			// "sunshine finally dismisses…".
			if j >= 1 && words[j].lower == "turn" &&
				words[j-1].lower == "in" {
				j -= 2
				continue
			}
			if j >= 2 && words[j].lower == "end" &&
				words[j-1].lower == "the" &&
				words[j-2].lower == "in" {
				j -= 3
				continue
			}
			if j >= 0 && (adverbWords[words[j].lower] ||
				strings.HasSuffix(words[j].lower, "ly")) {
				j--
				adverbSkipped = true
				continue
			}
			if j >= 1 && chainHead(words[j-1].lower) {
				switch words[j].lower {
				case "me", "us", "you", "him", "her",
					"them", "to":
					j -= 2
					continue
				}
			}
			if j >= 1 && chainHead(words[j].lower) {
				j--
				continue
			}
			break
		}
		return j
	}
	// subjectValue: a value-like subject; a determiner-led
	// or biometric-led word subject states no value ("the
	// cafe opens…", "face id unlocks…"), but a determiner
	// before a digit value does not shield it ("the 4821
	// unlocks my phone", fix round 8 P1-1X).
	// subjectPhraseIndex: the value token heading the verb
	// phrase, including the name+role apposition form
	// ("Sunshine the guard gives/unlocks…" — fix round 10,
	// P1-1Z: the apposition is not person evidence, the
	// capitalised word is the value). A determiner-led
	// role alone ("the guard gives…") is not apposition.
	subjectPhraseIndex := func(verbIdx int) int {
		j := subjectIndex(verbIdx)
		if j >= 2 && roleWords[words[j].lower] &&
			determiners[words[j-1].lower] &&
			isCapitalised(words[j-2].text) &&
			isStructuralValue(words[j-2]) {
			return j - 2
		}
		return j
	}
	subjectValue := func(verbIdx int) bool {
		j := subjectPhraseIndex(verbIdx)
		if j < 0 || !isStructuralValue(words[j]) ||
			kinSubjectWords[words[j].lower] {
			// A bare kin/role subject is a person, not a
			// value ("mother/guard opens my trunk", fix
			// round 12 P2).
			return false
		}
		// An entry-action gerund subject states the
		// action, not a value (fix round 16, P2):
		// "typing/entering/using/pressing … unlocks
		// my phone". A value gerund ("running
		// dismisses the alarm") is not an entry verb
		// and still refuses in the verb-independent
		// scan.
		if strings.HasSuffix(words[j].lower, "ing") {
			switch accessVerbLemma(words[j].lower) {
			case "type", "enter", "use", "press", "tap",
				"swipe", "scan", "show", "input", "key",
				"dial", "punch", "insert", "feed",
				"submit", "present", "flash":
				return false
			}
		}
		if j != subjectIndex(verbIdx) {
			return true // apposition value, checked above
		}
		if j > 0 && !hasDigit(words[j].text) &&
			(determiners[words[j-1].lower] ||
				innocentAccessSubjects[words[j-1].lower]) {
			return false
		}
		return true
	}
	// personSubjectValue is subjectValue for person verbs
	// (give/verify/connect/work/disable/activate): no
	// title/apposition form is a person in value position
	// (fix round 10); only a determiner-led role subject
	// ("my boss gives…", "the officer verifies…") allows,
	// and that never reaches value position.
	personSubjectValue := subjectValue
	// bareSubjectContext: a bare noun subject is access
	// context ("trunk requires/demands sunshine", fix
	// round 11), like a determiner NP subject.
	bareSubjectContext := func(verbIdx int) bool {
		j := subjectIndex(verbIdx)
		if j < 0 || (j > 0 && determiners[words[j-1].lower]) {
			return false
		}
		// Topic/policy subjects state a rule, not a
		// device demanding a value ("password policy
		// requires twelve characters").
		switch words[j].lower {
		case "policy", "rule", "rules", "guideline",
			"guidelines", "law", "contract", "agreement",
			"ledger", "record", "note", "message",
			"email", "document", "manual", "guide",
			"statement", "resolution", "removal",
			"description", "title", "name", "text",
			"content", "version", "proposal", "memory",
			"preference", "result", "output", "input":
			return false
		}
		bare, _ := bareNounAt(j)
		return bare
	}
	// objectValue: the value is the verb's object, an entry
	// particle ("key in / put in / punch in") ignored.
	objectValue := func(verbIdx int, lemma string) (int, bool) {
		j := verbIdx + 1
		if j < len(words) && words[j].lower == "in" &&
			(lemma == "key" || lemma == "put" || lemma == "punch" ||
				lemma == "log" || lemma == "sign") {
			j++
		}
		if j < len(words) && words[j].lower == "up" &&
			(lemma == "hook" || lemma == "plug") {
			j++
		}
		// Title form: "enter/connect/verify Mr Sunshine…"
		// is a stated value (fix round 10, P1-1Z).
		if v, ok := valuePhraseAt(j); ok && v != j {
			return v, true
		}
		if j >= len(words) || !isStructuralValue(words[j]) ||
			accessVerbLemma(words[j].lower) != "" ||
			adverbWords[words[j].lower] ||
			strings.HasSuffix(words[j].lower, "ly") {
			// A verb after a noun-shaped lemma ("the key
			// opens the gate") is the clause verb, not a value.
			// An adverb after an entry verb is not the
			// value either ("typing quickly unlocks…",
			// fix round 16 P2).
			return j, false
		}
		return j, true
	}
	// mediaCompound: the value is a modifier of an ordinary
	// media noun ("my phone takes sunshine photos", fix
	// round 8 P2), not the verb's object value.
	mediaCompound := func(v int) bool {
		if v+1 >= len(words) {
			return false
		}
		switch words[v+1].lower {
		case "photos", "photo", "pictures", "picture", "videos",
			"video", "screenshots", "calls", "messages",
			"notifications", "recordings":
			return true
		}
		return false
	}
	// entryContext: an access object in the sentence, or a
	// press-enter / log-in / sign-in phrase ("type sunshine
	// and press enter", "to log in, enter sunshine", fix
	// round 8 P1-1X).
	entryContext := func(v int) bool {
		if hasObject(0, len(words), v) {
			return true
		}
		// "<value> into/in/on/to <determiner NP>": the
		// entry target need not be a listed object
		// ("enter sunshine into my trunk", fix round 10).
		for k := v + 1; k < min(v+5, len(words)); k++ {
			switch words[k].lower {
			case "into", "in", "on", "to", "onto", "with", "at":
				if _, abstract, _, ok := npAt(k + 1); ok && !abstract {
					return true
				}
				// Bare entry target ("enter sunshine into
				// trunk", fix round 11).
				if bare, _ := bareNounAt(k + 1); bare {
					return true
				}
			}
		}
		for k := 0; k < len(words); k++ {
			// "to connect, use sunshine" / "use sunshine to
			// connect": the connect verb is the context even
			// with no named object (fix round 9, P1-1Y).
			switch accessVerbLemma(words[k].lower) {
			case "connect", "join", "pair", "link", "hook",
				"admit", "sync", "plug", "attach", "enroll",
				"register", "bridge", "tether", "onboard",
				"provision":
				return true
			}
			if k+1 < len(words) {
				a, b := words[k].lower, words[k+1].lower
				if (a == "press" && b == "enter") ||
					((a == "log" || a == "sign") && b == "in") {
					return true
				}
			}
		}
		return false
	}
	// isParticiple: an access-verb past participle
	// (unlocked/opened/accepted/entered/typed/verified…).
	isParticiple := func(w string) (string, bool) {
		lemma := accessVerbLemma(w)
		return lemma, lemma != "" &&
			(strings.HasSuffix(w, "ed") || strings.HasSuffix(w, "en"))
	}
	beAux := map[string]bool{
		"is": true, "are": true, "was": true, "were": true,
		"be": true, "been": true, "being": true, "gets": true,
		"got": true,
	}
	for i, t := range words {
		// "<value> is the way into <object>".
		if isStructuralValue(t) && i+4 < len(words) &&
			(words[i+1].lower == "is" || words[i+1].lower == "was") &&
			(determiners[words[i+2].lower]) &&
			words[i+3].lower == "way" &&
			(words[i+4].lower == "into" || words[i+4].lower == "in" ||
				words[i+4].lower == "to") &&
			hasObject(i+5, len(words), -1) {
			return true
		}
		// "<value> is (meant/intended) for <object>",
		// "<value> belongs to / goes with <object>":
		// "sunshine is for/intended for the wifi", "4821
		// is intended for my trunk", "sunshine belongs to
		// the wifi" (fix rounds 9-10, P1-1Y/P1-1Z). The
		// target is an access object or a possessive NP;
		// a plain determiner non-access target
		// ("sunshine is intended for the flowers") allows.
		if isStructuralValue(t) && i+2 < len(words) &&
			!(i > 0 && determiners[words[i-1].lower] &&
				!hasDigit(t.text)) {
			target := -1
			switch {
			case (words[i+1].lower == "is" || words[i+1].lower == "was") &&
				words[i+2].lower == "for":
				target = i + 3
			case (words[i+1].lower == "is" || words[i+1].lower == "was") &&
				(words[i+2].lower == "meant" || words[i+2].lower == "intended" ||
					words[i+2].lower == "designed" || words[i+2].lower == "made") &&
				i+3 < len(words) && words[i+3].lower == "for":
				target = i + 4
			case (words[i+1].lower == "belongs" || words[i+1].lower == "belong") &&
				words[i+2].lower == "to":
				target = i + 3
			case (words[i+1].lower == "goes" || words[i+1].lower == "go") &&
				words[i+2].lower == "with":
				target = i + 3
			}
			if target >= 0 && (hasObject(target, len(words), -1) ||
				(target < len(words) && possessiveWords[words[target].lower] &&
					hasNPContext(target, len(words), -1))) {
				return true
			}
		}
		// Agent phrases (fix rounds 10-11, P1-1Z/P1-1AA):
		// "with/by/using the help/aid of <value>", "thanks
		// to / owing to / due to / courtesy of <value>",
		// "through/by the use of <value>", "by means of
		// <value>" — "the gate opens thanks to sunshine".
		// A determiner-led agent ("thanks to the guard")
		// states no value; an abstract agent of a silence
		// verb with an ambient subject is prose ("thanks
		// to music, the room silences").
		{
			valueIdx := -1
			wordIs := func(idx int, set ...string) bool {
				if idx >= len(words) {
					return false
				}
				for _, s := range set {
					if words[idx].lower == s {
						return true
					}
				}
				return false
			}
			switch {
			case wordIs(i, "thanks", "owing", "due") &&
				wordIs(i+1, "to"):
				valueIdx = i + 2
			case wordIs(i, "courtesy") && wordIs(i+1, "of"):
				valueIdx = i + 2
			case wordIs(i, "through", "by") &&
				wordIs(i+1, "the") && wordIs(i+2, "use") &&
				wordIs(i+3, "of"):
				valueIdx = i + 4
			case wordIs(i, "by") && wordIs(i+1, "means") &&
				wordIs(i+2, "of"):
				valueIdx = i + 3
			case wordIs(i, "with", "by", "using"):
				j := i + 1
				if wordIs(j, "the") {
					j++
				}
				if wordIs(j, "help", "aid", "assistance") &&
					wordIs(j+1, "of") {
					valueIdx = j + 2
				}
			}
			if valueIdx >= 0 {
				if v, ok := valuePhraseAt(valueIdx); ok {
					for k := 0; k < len(words); k++ {
						verbLemma := accessVerbLemma(words[k].lower)
						if verbLemma == "" {
							continue
						}
						if abstractWords[words[v].lower] &&
							(verbLemma == "silence" || verbLemma == "mute" ||
								verbLemma == "quiet" || verbLemma == "hush" ||
								verbLemma == "stop" || verbLemma == "cancel") {
							continue
						}
						if hasObject(0, len(words), v) ||
							hasNPContext(0, len(words), v) {
							return true
						}
					}
				}
			}
		}
		// Reduced relative: "<value> entered/typed/accepted
		// … <access object>" ("4821 entered on the keypad
		// unlocks my phone", fix round 8 P1-1X). A
		// capitalised value refuses too (fix round 9).
		if isStructuralValue(t) && i+1 < len(words) {
			if lemma, ok := isParticiple(words[i+1].lower); ok &&
				(lemma == "enter" || lemma == "type" ||
					lemma == "accept" || lemma == "input") &&
				hasObject(0, len(words), i) {
				return true
			}
		}
		// "<access verb> <object> with/by/using/via/through
		// <value>" (via/through fix round 9, P1-1Y):
		// "my phone unlocks with 4821", "my gate opens by
		// 4821", "I connect to the wifi with sunshine",
		// "join the wifi with sunshine", "connect to the
		// wifi using sunshine" (fix round 8, P1-1X). A
		// person/determiner after the preposition states
		// no value ("join the meeting with Rahim" — also
		// no access object — "connect with my phone").
		if t.lower == "with" || t.lower == "by" || t.lower == "using" ||
			t.lower == "via" || t.lower == "through" {
			if v, ok := valuePhraseAt(i + 1); ok &&
				!(t.lower == "by" && agentIdiomWords[words[v].lower]) {
				for k := 0; k < i; k++ {
					verbLemma := accessVerbLemma(words[k].lower)
					// Abstract agent of a silence/release
					// verb with an ambient/abstract subject
					// is prose: "the room is silenced by
					// music" (fix round 10, P2).
					if abstractWords[words[v].lower] &&
						(verbLemma == "silence" || verbLemma == "mute" ||
							verbLemma == "quiet" || verbLemma == "hush" ||
							verbLemma == "release" || verbLemma == "stop" ||
							verbLemma == "cancel" || verbLemma == "kill" ||
							verbLemma == "halt" || verbLemma == "pause") {
						ambientSubject := false
						for m := 0; m < k; m++ {
							if _, abstract, ambient, isNP := npAt(m); isNP &&
								(abstract || ambient) {
								ambientSubject = true
							}
						}
						if ambientSubject {
							continue
						}
					}
					switch {
					case strings.HasPrefix(verbLemma, "un") && verbLemma != "":
						// Generic un- agent (fix round 11):
						// "my trunk is unsealed by sunshine".
						if hasObject(0, i, -1) || hasNPContext(0, i, -1) ||
							barePassiveSubject(words, k, bareNounAt) {
							return true
						}
					default:
						switch verbLemma {
						case "unlock", "open", "bypass", "access",
							"log", "sign", "get", "let",
							"disable", "deactivate", "activate",
							"silence", "enable", "disarm", "arm",
							"start", "turn", "switch", "work",
							"verify", "authenticate", "authorize",
							"authorise", "accept",
							"mute", "shut", "quiet", "hush", "boot", "ignite",
							"crank", "fire", "wake", "unbolt", "unlatch",
							"release", "lock", "close", "bolt", "latch",
							"seal", "fasten", "power",
							"stop", "cancel", "snooze", "kill", "halt",
							"pause", "still", "restart", "reboot",
							"launch", "revive", "awaken", "reset",
							"restore", "block", "bar", "chain":
							// The context object may be any
							// determiner NP ("my trunk is opened
							// by sunshine", fix round 10) — for
							// open/device verbs only; get/log/
							// work kin keep the access-object
							// context ("the bus gets me into the
							// city by nine" is a timetable).
							npContext := hasNPContext(0, i, -1) ||
								barePassiveSubject(words, k, bareNounAt)
							switch verbLemma {
							case "get", "let", "log", "sign", "work":
								npContext = false
							}
							if hasObject(0, i, -1) || npContext {
								return true
							}
						case "connect", "join", "pair", "link",
							"hook", "admit", "sync", "plug",
							"attach", "enroll", "register", "bridge",
							"tether", "onboard", "provision",
							"disconnect", "detach":
							// "I connect with sunshine to the wifi":
							// the object may follow the value. A
							// bare NP before the verb ("join the
							// meeting with Rahim") is not context.
							if hasObject(0, len(words), v) {
								return true
							}
							for m := v + 1; m < min(v+4, len(words)); m++ {
								switch words[m].lower {
								case "to", "into", "onto", "in", "with":
									if _, abstract, _, isNP := npAt(m + 1); isNP && !abstract {
										return true
									}
								}
							}
						}
					}
				}
			}
		}
		lemma := accessVerbLemma(t.lower)
		if lemma == "" {
			continue
		}
		// Noun use of the phrasal expect-kin verbs
		// (fix round 24): "the count doubles", "a
		// look", "my hope", "the bank" state no
		// expectation; the verb shapes ("counts
		// on", "looks forward to") have a subject,
		// not a determiner, before them.
		switch lemma {
		case "count", "look", "bank", "hope", "long", "rely":
			if i > 0 && determiners[words[i-1].lower] {
				continue
			}
			// The expect sense is phrasal
			// (counts/banks on, looks forward
			// to, hopes for); bare counting/
			// looking/hoping is ordinary prose
			// ("the ledger counted it").
			particle := ""
			if i+1 < len(words) {
				particle = words[i+1].lower
			}
			switch particle {
			case "on", "forward", "for", "at", "to":
			default:
				continue
			}
		}
		// Passive voice (fix round 8, P1-1X): be + access
		// participle. The value is the by/with agent
		// ("my phone is unlocked by 4821", "the gate is
		// opened by sunshine" — handled by the with/by
		// rule above, which requires the access-object
		// subject before it) or the passive subject
		// ("4821 is accepted by my phone", "sunshine is
		// accepted by the wifi", "my phone unlocks when
		// 4821 is entered/typed in").
		if _, ok := isParticiple(t.lower); ok && i > 0 &&
			beAux[words[i-1].lower] {
			passiveSubjectLemma := strings.HasPrefix(lemma, "un")
			switch lemma {
			case "accept", "enter", "type", "input", "verify",
				"authenticate", "authorize", "authorise",
				"connect", "join", "pair", "link", "enable",
				"start", "silence", "disarm",
				"mute", "shut", "quiet", "hush", "boot", "ignite",
				"crank", "fire", "wake", "unbolt", "unlatch",
				"release", "lock", "close", "bolt", "latch",
				"seal", "fasten", "hook", "admit", "sync",
				"power", "plug", "disable", "deactivate",
				"activate", "arm",
				// Fix round 11 (P1-1AA): "sunshine is
				// assigned/reserved/tied/attached/enrolled
				// to the wifi", stopped/restarted kin.
				"stop", "cancel", "snooze", "kill", "halt",
				"pause", "restart", "reboot", "launch",
				"revive", "awaken", "reset", "restore",
				"block", "bar", "chain", "attach", "enroll",
				"register", "bridge", "tether", "onboard",
				"provision", "disconnect", "detach",
				"assign", "reserve", "tie", "designate",
				"allocate", "dedicate", "earmark",
				"associate", "bind", "match", "demand",
				"feed", "submit", "supply", "present",
				"show", "flash":
				passiveSubjectLemma = true
			}
			if passiveSubjectLemma {
				// An abstract passive subject of a silence/
				// release verb is prose ("music is silenced
				// by the guard").
				abstractSilence := subjectValue(i) &&
					abstractWords[words[subjectPhraseIndex(i)].lower] &&
					(lemma == "silence" || lemma == "mute" ||
						lemma == "quiet" || lemma == "hush" ||
						lemma == "release")
				if subjectValue(i) && !abstractSilence &&
					(hasDigit(words[subjectPhraseIndex(i)].text) ||
						hasObject(0, len(words), subjectPhraseIndex(i)) ||
						hasNPContext(0, len(words), subjectPhraseIndex(i))) {
					return true
				}
			}
		}
		// Adjective position (fix round 11): "the ledger
		// stays quiet", "the gate is open/still" — quiet/
		// still/open/close after a copula/stays verb is a
		// predicate adjective, not an access verb with a
		// value subject.
		if i > 0 && (lemma == "quiet" || lemma == "still" ||
			lemma == "open" || lemma == "close") {
			switch words[i-1].lower {
			case "is", "are", "was", "were", "be", "been",
				"stays", "stay", "remains", "remain",
				"becomes", "become", "seems", "seem",
				"feels", "feel", "keeps", "keep",
				"grows", "grow", "looks", "look",
				"sounds", "sound", "gets", "got":
				continue
			}
		}
		// Generic un- subject shape (fix round 11,
		// P1-1AA): "sunshine unseals/unfastens/unchains/
		// unblocks/unbars/unplugs/unhooks/unmutes <NP>".
		// An abstract subject with an ambient object is
		// prose ("music unmutes the room").
		if strings.HasPrefix(lemma, "un") && personSubjectValue(i) {
			np, ambient := objectNP(i, lemma)
			abstractAmbient := ambient &&
				abstractWords[words[subjectPhraseIndex(i)].lower]
			if !abstractAmbient &&
				(np || hasObject(i+1, len(words), -1)) {
				return true
			}
			continue
		}
		switch lemma {
		case "unlock", "open", "bypass", "access",
			"lock", "close", "unbolt", "unlatch", "release",
			"bolt", "latch", "seal", "fasten",
			"block", "bar", "chain":
			// Subject value + ANY determiner-NP object (or
			// access object / pronoun object) after the
			// verb (fix round 10, P1-1Z: "sunshine opens
			// my trunk/backpack/closet/fridge/strongbox",
			// "sunshine unbolts/unlatches/releases…"); the
			// opens-doors metaphor ("education opens the
			// door to a better life", "hope/truth opens
			// doors") and an abstract-object NP ("coffee
			// opens my eyes") state no value.
			directNP, _ := objectNP(i, lemma)
			if lemma == "release" && subjectValue(i) &&
				abstractWords[words[subjectPhraseIndex(i)].lower] &&
				!hasObject(i+1, len(words), -1) &&
				!(i+1 < len(words) && possessiveWords[words[i+1].lower]) {
				directNP = false // "hope releases the prisoner"
			}
			if subjectValue(i) && (directNP ||
				hasObject(i+1, len(words), -1) ||
				(i+1 < len(words) && (words[i+1].lower == "it" ||
					words[i+1].lower == "me" || words[i+1].lower == "us"))) {
				metaphor := false
				for k := i + 1; k < len(words); k++ {
					if isAccessObjectWord(words[k].lower) {
						metaphor = doorMetaphor(words, k+1,
							words[subjectPhraseIndex(i)])
						break
					}
				}
				if !metaphor {
					return true
				}
			}
		case "get", "let", "log", "sign":
			// Subject value + into/in + access object, any
			// service name after into ("sunshine logs me
			// into messenger/youtube", fix round 8 P1-1X:
			// a bare noun after into is the service; a
			// determiner-led noun must be an access
			// object, so "music gets me into a good mood"
			// allows), or pronoun + bare "in".
			if !subjectValue(i) {
				continue
			}
			abstractInto := map[string]bool{
				"trouble": true, "debt": true, "mood": true,
				"shape": true, "form": true, "practice": true,
				"focus": true, "rhythm": true, "groove": true,
				"spirit": true, "character": true,
			}
			for k := i + 1; k < min(i+6, len(words)); k++ {
				w := words[k].lower
				if w != "into" && !(w == "in" && k+1 < len(words) &&
					words[k+1].lower == "to") {
					continue
				}
				n := k + 1
				if w == "in" {
					n = k + 2
				}
				if n >= len(words) {
					continue
				}
				if determiners[words[n].lower] {
					if hasObject(n, min(n+4, len(words)), -1) {
						return true
					}
					continue
				}
				if isStructuralValue(words[n]) &&
					!abstractInto[words[n].lower] &&
					accessVerbLemma(words[n].lower) == "" {
					return true // bare service name
				}
			}
			if hasObject(i+1, min(i+6, len(words)), -1) {
				for k := i + 1; k < min(i+6, len(words)); k++ {
					w := words[k].lower
					if w == "into" || w == "in" || w == "to" ||
						pronouns[w] {
						return true
					}
				}
			}
			if i+2 < len(words) && pronouns[words[i+1].lower] &&
				words[i+2].lower == "in" &&
				(i+3 >= len(words) || adverbWords[words[i+3].lower]) {
				return true
			}
		case "connect", "join", "pair", "link",
			"hook", "admit", "sync", "plug",
			"attach", "enroll", "register", "bridge",
			"tether", "onboard", "provision",
			"disconnect", "detach":
			// Subject value + pronoun/prep + determiner-NP
			// or access object ("sunshine connects/hooks/
			// admits/plugs me to/into the wifi/club",
			// "sunshine syncs/hooks/plugs my phone with/to/
			// into the wifi", "sunshine attaches/enrolls/
			// registers/bridges/tethers my phone to/in/
			// with the wifi", fix round 11), or object
			// value with such a target ("connect/sync
			// sunshine to/with my phone"). The with-value
			// form is the with/by rule above.
			if personSubjectValue(i) {
				if np, _ := objectNP(i, lemma); np {
					// "plugs/hooks in my phone": the
					// particle itself is the connection.
					if i+1 < len(words) &&
						(words[i+1].lower == "in" || words[i+1].lower == "up") &&
						(lemma == "plug" || lemma == "hook") {
						return true
					}
					// Direct NP object of an attach-kin
					// verb states the value alone
					// ("sunshine attaches/registers my
					// phone"); bridge keeps the metaphor
					// ("love bridges the gap").
					switch lemma {
					case "attach", "enroll", "register",
						"tether", "onboard", "provision",
						"disconnect", "detach":
						return true
					}
					for k := i + 1; k < min(i+7, len(words)); k++ {
						switch words[k].lower {
						case "to", "into", "with", "onto",
							"in", "on", "for", "from", "at":
							return true
						}
					}
				}
				for k := i + 1; k < min(i+7, len(words)); k++ {
					w := words[k].lower
					if w == "to" || w == "into" || w == "with" ||
						w == "onto" || w == "in" || w == "on" ||
						w == "for" || w == "from" {
						if hasObject(k+1, min(k+5, len(words)), -1) {
							return true
						}
						if _, abstract, _, ok := npAt(k + 1); ok && !abstract {
							return true
						}
					}
				}
			}
			if v, ok := objectValue(i, lemma); ok &&
				hasObject(0, len(words), v) {
				return true
			}
			if v, ok := objectValue(i, lemma); ok {
				// "sync/connect sunshine with/to my trunk":
				// prep + determiner-NP target after the
				// value. (Not entryContext: the connect
				// verb itself is not context — "sunshine
				// pairs well with coffee", "sunshine
				// connects people" allow.)
				for k := v + 1; k < min(v+5, len(words)); k++ {
					switch words[k].lower {
					case "to", "into", "onto", "with",
						"in", "on", "for", "from":
						if _, abstract, _, ok := npAt(k + 1); ok && !abstract {
							return true
						}
					}
				}
			}
		case "disable", "deactivate", "activate", "silence",
			"enable", "disarm", "arm", "start",
			"mute", "shut", "quiet", "hush", "boot", "ignite",
			"crank", "fire", "wake", "power",
			"stop", "cancel", "snooze", "kill", "halt",
			"pause", "still", "restart", "reboot",
			"launch", "revive", "awaken", "reset", "restore":
			// Subject value + determiner-NP/access object
			// ("4821 disables/silences/mutes/quiets/shuts
			// off the alarm", "sunshine boots/powers my
			// laptop/phone", "4821 ignites/cranks my car",
			// "4821 stops/cancels/snoozes/kills the alarm",
			// "sunshine restarts/reboots/launches/revives
			// my laptop", fix round 11); a determiner-led
			// role/system subject allows, and an abstract/
			// ambient subject of a silence/stop verb with
			// no access object is prose ("music silences
			// the room", "laughter/darkness silences the
			// room", "rain hushes the city/stops the
			// traffic", fix rounds 10-11 P2).
			if personSubjectValue(i) {
				np, ambient := objectNP(i, lemma)
				silenceKin := lemma == "silence" || lemma == "mute" ||
					lemma == "quiet" || lemma == "hush" ||
					lemma == "stop" || lemma == "cancel" ||
					lemma == "snooze" || lemma == "kill" ||
					lemma == "halt" || lemma == "pause" ||
					lemma == "still"
				abstractAmbient := (silenceKin || lemma == "wake") &&
					abstractWords[words[subjectPhraseIndex(i)].lower] &&
					(ambient || !hasObject(i+1, len(words), -1))
				if !abstractAmbient &&
					(np || hasObject(i+1, len(words), -1)) {
					return true
				}
			}
		case "turn", "switch":
			// Subject value + off/on + access object
			// ("4821 turns off the alarm", "4821 switches
			// off the alarm", "4821 turns the alarm off").
			if personSubjectValue(i) {
				particle, object := false, false
				for k := i + 1; k < min(i+5, len(words)); k++ {
					if words[k].lower == "off" || words[k].lower == "on" {
						particle = true
					}
					if isAccessObjectWord(words[k].lower) {
						object = true
					}
					if _, abstract, _, ok := npAt(k); ok && !abstract {
						object = true
					}
				}
				if particle && object {
					return true
				}
			}
		case "work":
			// Subject value + on/for + access object
			// ("4821 works on my phone", "sunshine works
			// for the wifi"); a person subject ("Rahim
			// works for the bank") and a non-access object
			// ("sunshine works on the flowers") allow.
			if personSubjectValue(i) && i+1 < len(words) &&
				(words[i+1].lower == "on" || words[i+1].lower == "for" ||
					words[i+1].lower == "with") &&
				(hasObject(i+2, min(i+6, len(words)), -1) ||
					(i+2 < len(words) && possessiveWords[words[i+2].lower] &&
						hasNPContext(i+2, min(i+6, len(words)), -1))) {
				return true
			}
		case "give", "grant", "provide":
			// Subject value + the access noun; a person
			// subject ("Rahim gives me access…") allows.
			if personSubjectValue(i) {
				for k := i + 1; k < min(i+4, len(words)); k++ {
					if words[k].lower == "access" {
						return true
					}
				}
			}
		case "verify", "authenticate", "authorize", "authorise":
			// Subject value + identity/payment/pronoun/object
			// context, or object value with an access object
			// in the sentence. A person subject ("Rahim
			// verifies my identity at the gate") allows.
			if personSubjectValue(i) {
				for k := i + 1; k < min(i+6, len(words)); k++ {
					w := words[k].lower
					if isAccessObjectWord(w) || w == "me" ||
						w == "us" || w == "identity" ||
						w == "payment" {
						return true
					}
				}
			}
			if v, ok := objectValue(i, lemma); ok &&
				(hasObject(0, len(words), v) || entryContext(v)) {
				return true
			}
		case "need", "require", "demand", "expect",
			"want", "request":
			// Subject value ("sunshine is needed for the
			// wifi") needs access context after the verb;
			// object value ("you need sunshine…", "the wifi
			// requires/demands/expects/wants sunshine",
			// fix round 11) needs an access object in the
			// sentence. Abstract exemption is scoped (fix
			// round 9, P1-1Y): an abstract subject of
			// needed ("patience/hard work is needed for
			// the gate job") and a quality object ("the
			// wifi requires patience") allow; a
			// non-quality abstract object refuses.
			if subjectValue(i) &&
				!abstractWords[words[subjectPhraseIndex(i)].lower] &&
				(hasObject(i+1, len(words), -1) ||
					hasNPContext(i+1, len(words), -1)) {
				return true
			}
			if v, ok := objectValue(i, lemma); ok &&
				!abstractQualityWords[words[v].lower] &&
				!(v+1 < len(words) && lengthUnits[words[v+1].lower]) &&
				(hasObject(0, len(words), v) ||
					hasNPContext(0, len(words), v) ||
					bareSubjectContext(i)) {
				return true
			}
		case "ask", "call", "insist", "respond", "answer",
			"react", "reply", "recognise", "recognize",
			"validate", "run", "operate":
			// Value after the verb's preposition (fix
			// round 11, P1-1AA): "the wifi calls/asks for
			// sunshine", "the gate insists/runs/operates
			// on sunshine", "my phone responds/answers/
			// reacts to sunshine", "the wifi recognises/
			// validates sunshine". A pronoun subject with
			// no access context states no credential ("I
			// ask for sunshine"); a biometric object
			// states none either ("responds to touch").
			j := i + 1
			if j < len(words) {
				switch words[j].lower {
				case "for", "on", "to":
					j++
				}
			}
			if v, ok := valuePhraseAt(j); ok &&
				accessVerbLemma(words[v].lower) == "" &&
				(hasObject(0, len(words), v) ||
					hasNPContext(0, i, v) ||
					bareSubjectContext(i)) {
				return true
			}
			// Subject value form ("sunshine responds to
			// my phone", "sunshine runs my laptop"). An
			// abstract subject with no access object is
			// prose ("music responds to the crowd").
			switch lemma {
			case "respond", "answer", "react", "reply",
				"run", "operate":
				if personSubjectValue(i) &&
					!(abstractWords[words[subjectPhraseIndex(i)].lower] &&
						!hasObject(i+1, len(words), -1)) {
					if np, _ := objectNP(i, lemma); np {
						return true
					}
					for k := i + 1; k < min(i+5, len(words)); k++ {
						switch words[k].lower {
						case "to", "for", "on", "with":
							if hasObject(k+1, min(k+5, len(words)), -1) {
								return true
							}
							if k+1 < len(words) &&
								possessiveWords[words[k+1].lower] {
								if _, abstract, _, ok := npAt(k + 1); ok && !abstract {
									return true
								}
							}
						}
					}
				}
			}
		case "match", "fit", "suit", "correspond",
			"assign", "reserve", "tie", "designate",
			"allocate", "dedicate", "earmark",
			"associate", "bind":
			// Value matched/assigned to a target (fix
			// round 11, P1-1AA): "sunshine matches/fits/
			// suits my phone", "sunshine corresponds to
			// the wifi", "sunshine is assigned/reserved/
			// tied/designated to/for the wifi" (the
			// passive-subject rule above also catches the
			// participle forms), "assign sunshine to the
			// wifi".
			if personSubjectValue(i) &&
				!(abstractWords[words[subjectPhraseIndex(i)].lower] &&
					!hasObject(i+1, len(words), -1)) {
				if np, _ := objectNP(i, lemma); np {
					return true
				}
				if hasObject(i+1, min(i+4, len(words)), -1) {
					return true
				}
				for k := i + 1; k < min(i+5, len(words)); k++ {
					switch words[k].lower {
					case "to", "for", "with":
						if hasObject(k+1, min(k+5, len(words)), -1) {
							return true
						}
						if k+1 < len(words) &&
							possessiveWords[words[k+1].lower] {
							if _, abstract, _, ok := npAt(k + 1); ok && !abstract {
								return true
							}
						}
					}
				}
			}
			// Object value ("my phone/trunk matches
			// sunshine"): access/possessive/bare subject
			// only — a determiner NP elsewhere is not
			// context ("removal statement matches
			// existing memory" is pipeline prose).
			possessiveSubject := false
			for k := 0; k < i; k++ {
				if end, _, _, ok := npAt(k); ok && end == i &&
					possessiveWords[words[k].lower] {
					possessiveSubject = true
				}
			}
			if v, ok := objectValue(i, lemma); ok &&
				!strings.HasSuffix(words[v].lower, "ing") &&
				(hasObject(0, i, v) || possessiveSubject ||
					bareSubjectContext(i)) {
				return true
			}
		case "accept":
			// Object value with an access-object subject/
			// context; a plural ordinary object ("accepts
			// calls/connections") states no value.
			if v, ok := objectValue(i, lemma); ok &&
				!mediaCompound(v) &&
				(hasObject(0, len(words), v) ||
					hasNPContext(0, len(words), v) ||
					bareSubjectContext(i)) &&
				(hasDigit(words[v].text) ||
					!strings.HasSuffix(words[v].lower, "s")) {
				return true
			}
		case "take":
			// Object value with the access context before
			// the verb ("unlocking my phone takes
			// 4821/love"); a quality object
			// (patience/strength) is the abstract-object
			// exemption, and a media compound ("takes
			// sunshine photos") is a modifier.
			if v, ok := objectValue(i, lemma); ok &&
				!abstractQualityWords[words[v].lower] &&
				!mediaCompound(v) &&
				(hasObject(0, i, v) || hasNPContext(0, i, v)) {
				return true
			}
		default:
			// Entry verbs (enter/type/tap/dial/key/put/use/
			// input/press/punch/insert/try, and fix round
			// 11 feed/submit/supply/present/show/flash/
			// swipe/scan/deliver): object value with an
			// access object or press-enter/log-in context
			// in the sentence ("feed sunshine into the
			// app", "present/show/flash sunshine at the
			// gate"). A capitalised object ("enter
			// Sunshine/Dhaka into the app") is a stated
			// value (fix round 9, P1-1Y); a food/drink
			// object ("type coffee into the app") and a
			// media compound ("scan sunshine photos")
			// state no credential.
			if v, ok := objectValue(i, lemma); ok &&
				!entryInnocentWords[words[v].lower] &&
				!(abstractWords[words[v].lower] &&
					!hasObject(v+1, len(words), -1)) &&
				!mediaCompound(v) && !mediaCompound(v-1) &&
				entryContext(v) {
				// Show/feed kin need the target after the
				// value ("show sunshine at the gate",
				// "feed sunshine into the app"); an access
				// noun elsewhere is not context ("lock
				// screen shows notifications").
				targetRequired := false
				switch lemma {
				case "show", "present", "flash", "scan",
					"swipe", "deliver", "feed", "submit",
					"supply":
					targetRequired = true
					target := false
					for k := v + 1; k < min(v+5, len(words)); k++ {
						switch words[k].lower {
						case "at", "to", "into", "on", "in",
							"onto", "with":
							if hasObject(k+1, min(k+5, len(words)), -1) {
								target = true
							}
							if _, abstract, _, ok := npAt(k + 1); ok && !abstract {
								target = true
							}
							if bare, _ := bareNounAt(k + 1); bare {
								target = true
							}
						}
					}
					if targetRequired && !target {
						continue
					}
				}
				return true
			}
		}
	}
	return false
}

// entryInnocentWords are ordinary entry-verb objects that
// state no credential ("type coffee/tea into the app").
var entryInnocentWords = map[string]bool{
	"coffee": true, "tea": true, "water": true, "juice": true,
	"milk": true, "food": true, "lunch": true, "dinner": true,
	"breakfast": true, "rice": true, "bread": true,
	// Fix round 26 (P2): homework/sleep are
	// ordinary completion objects.
	"homework": true, "sleep": true,
}

// Verb-independent core (fix round 12, P1-1AB): eleven rounds
// of verb-lemma enumeration still missed dismiss/reactivate/
// padlock/wave, so this scan does not consult a verb list at
// all. Three positional rules, sentence by sentence:
//
// (a) Digit group: a 3+-digit group (Bengali digits are
// normalised before this scan; adjacent grouped pairs and
// spaced/spelled digit sequences — "4 8 2 1", "four eight
// two one" — count, fix round 13)
// ANYWHERE in a sentence with an access-context noun
// ANYWHERE refuses, whatever the verb or preposition
// ("4821 dismisses/zorbles the alarm", "4821 at the
// reader", "৪৮২১ জানালে গেট খোলে"). Innocent exceptions
// only: date/time shapes, a year with date context, a
// public postal shape with postal context, a price or a
// quantity with a unit, a count/length description.
//
// (b) Word value: a subject phrase of any length
// (passphrase, determiner-led, or after a fronted
// adverbial; fix round 13) + ANY word in the verb slot
// outside a small innocent-verb set (is/has/likes/
// prefers/needs/wants/helps, copulas; irregular past and
// base-form invented verbs included) + a determiner/
// possessive NP or bare object refuses ("sunshine
// reactivates/padlocks/couples/zorbs my phone/trunk",
// "blue tiger moon dismisses the alarm", "sunshine kept
// my phone unlocked", "sunshine zorbs diary"), as do the
// passive/agent/entry mirrors:
// "<NP> is <participle> by/with/via <value>", "<value> is
// <participle> for/to <NP>" (programmed/keyed/configured),
// "<access NP> <any verb> (prep) <bare value>" (the wifi
// checks/looks/hungers for sunshine, the gate depends/
// hinges on sunshine), "<any verb> <value> at/to/into <NP>"
// (wave/hold/type-in sunshine at the reader), and an agent
// preposition phrase ending in a bare value in an
// access-context sentence (via the use of / in response
// to / upon / on sunshine). Exempt only when the subject/
// value is abstract/ambient/person-context (dawn wakes the
// city, rain ends the match, mother/the guard opens…,
// show kindness to my friend) or the object is
// metaphor/abstract/ambient (music opens hearts, kindness
// opens doors).
//
// (c) Bengali: a value before ANY conditional verb shape
// (…লে/…লেই: জানালে/পাঠালে/ঘোরালে/মেলালে/শুনালে/বললে…)
// with an access noun in the sentence refuses, as does
// খুলতে + a value with any necessity word or none.
// Ordinary things said/shown/carried (নাম/কথা/মুখ/চাবি),
// ambient subjects (বৃষ্টি হলে…) and necessity nouns
// (সময়/অনুমতি লাগে) state no credential.
//
// Known over-refusal tradeoffs, accepted in the safe
// direction: a literal-weather subject with a concrete
// possessive object ("sunshine warms my room"), a device
// that "works with bluetooth", a phone number ending in a
// digit group next to the word phone, and a year-shaped
// PIN stated with date context ("in 2026 the gate…") —
// the first three cost one rephrasing, the last is the
// price of allowing "the gate was installed in 2020".

var accessContextExtra = map[string]bool{
	"reader": true, "trunk": true, "backpack": true,
	"closet": true, "fridge": true, "wardrobe": true,
	"box": true, "bag": true, "chest": true,
	"container": true, "vehicle": true, "motorcycle": true,
	"scooter": true, "television": true, "tv": true,
	"camera": true, "printer": true, "machine": true,
	"strongbox": true, "keycard": true, "turnstile": true,
	"barrier": true, "shutter": true, "grille": true,
	// Fix round 19 (P1-1AI): host/display are the
	// identifier-label heads ("host name: sunshine").
	"host": true, "display": true,
	// Fix round 20 (P1-1AJ): mesh-vpn / device-id /
	// authorisation label heads are access context.
	"tailscale": true, "zerotier": true,
	"netbird": true, "headscale": true,
	"workgroup": true, "bssid": true,
	"imei": true, "imsi": true, "meid": true,
	"serial": true, "authorisation": true,
	"authorization": true,
	// Fix round 21 (P1-1AK): identifier-label and
	// doorbell/permission heads are access context.
	"iccid": true, "eid": true, "msisdn": true,
	"uuid": true, "guid": true, "udid": true,
	"idfa": true, "idfv": true, "gaid": true,
	"aaid": true, "mac": true, "advertising": true,
	"doorbell": true, "permission": true,
	"approval": true, "consent": true,
	// Fix round 22 (P1-1AL): identifier-label,
	// access-object and sound-response heads are
	// access context.
	"vin": true, "esn": true, "cid": true,
	"uid": true, "sid": true, "licence": true,
	"license": true, "badge": true,
	"wristband": true, "lanyard": true,
	"membership": true, "passkey": true,
	"fob": true, "buzzer": true,
	"intercom": true, "chime": true,
	"ringtone": true,
	// Fix round 23 (P1-1AM).
	"psid": true, "oaid": true, "oid": true,
	"did": true, "submission": true,
	"response": true, "filing": true,
	"contribution": true, "permit": true,
	"authenticator": true, "yubikey": true,
	"dongle": true, "alarm": true, "bell": true,
	"parting": true, "farewell": true,
	"goodbye": true,
	// Fix round 24 (P1-1AN): only the unambiguous
	// access-device/console heads are generic access
	// context; submission/farewell/ledger nouns are
	// ordinary prose heads ("my application is
	// accepted", "mistake-ledger") whose secret
	// shapes are judged at their explicit
	// noun-phrase/fragment/mirror sites.
	"smartcard": true, "trezor": true,
	"console": true, "terminal": true,
}

func isAccessContextWord(w string) bool {
	// English *-id lookalikes are labels only in
	// label position (fix round 26, P1-1AQ), not
	// generic access context: "i paid 350 taka",
	// "orchid: purple", "my passport is valid
	// until 2028" state no credential.
	if accessObjects[w] || accessContextExtra[w] ||
		(len(w) <= 16 && isIdAcronymLabel(w) && !englishIdWords[w]) {
		return true
	}
	if len(w) > 3 && strings.HasSuffix(w, "s") {
		stem := w[:len(w)-1]
		if accessObjects[stem] || accessContextExtra[stem] {
			return true
		}
	}
	return len(w) > 4 && strings.HasSuffix(w, "es") &&
		(accessObjects[w[:len(w)-2]] || accessContextExtra[w[:len(w)-2]])
}

var bengaliAccessPrefixes = []string{
	"ফোন", "মোবাইল", "দরজা", "গেট", "লক", "স্ক্রিন",
	"ওয়াইফাই", "অ্যাকাউন্ট", "অ্যাপ", "খোল", "খুল", "ঢুক",
	"রিডার", "কিপ্যাড", "আলার্ম", "ব্যাংক", "কম্পিউটার",
	"ল্যাপটপ", "ট্যাবলেট", "রাউটার", "ডিভাইস", "তালা",
	"সিন্দুক", "ব্যাগ", "গাড়ি", "ঘর", "বাড়ি", "অফিস",
}

func isBengaliAccessWord(w string) bool {
	for _, p := range bengaliAccessPrefixes {
		if strings.HasPrefix(w, p) {
			return true
		}
	}
	return false
}

// ambientSubjectWords state no credential as a subject or
// value: weather/daypart subjects of ordinary prose
// ("dawn wakes the city", fix round 12 P2).
var ambientSubjectWords = map[string]bool{
	"dawn": true, "dusk": true, "sunrise": true,
	"sunset": true, "daybreak": true, "nightfall": true,
	"morning": true, "evening": true, "afternoon": true,
	"weather": true, "season": true, "spring": true,
	"summer": true, "winter": true, "autumn": true,
}

// kinSubjectWords: a bare kin/role subject is a person, not
// a value ("mother opens my trunk", "guard dismisses the
// alarm"). A capitalised name alone stays a value (fix
// round 9/10: "Sunshine gives me access…" refuses).
var kinSubjectWords = map[string]bool{
	"mother": true, "father": true, "parent": true,
	"parents": true, "brother": true, "sister": true,
	"son": true, "daughter": true, "wife": true,
	"husband": true, "friend": true, "neighbour": true,
	"neighbor": true, "uncle": true, "aunt": true,
	"cousin": true, "grandmother": true, "grandfather": true,
	"guard": true, "officer": true, "boss": true,
	"manager": true, "admin": true, "clerk": true,
	"technician": true, "engineer": true, "owner": true,
	"operator": true, "supervisor": true, "attendant": true,
	"teacher": true, "doctor": true, "driver": true,
	"editor": true, "author": true, "writer": true,
	"landlord": true, "tenant": true, "visitor": true,
	"guest": true, "customer": true, "client": true,
	"student": true, "child": true, "baby": true,
	"man": true, "woman": true, "boy": true, "girl": true,
	"people": true, "person": true, "someone": true,
	"everyone": true, "anyone": true, "nobody": true,
}

// innocentTransitiveVerbs: a bare subject with one of these
// states a preference/possession/copula fact, not a value
// acting on an object. needs/wants are innocent ONLY in
// subject position ("sunshine wants my phone" is
// personification); an access subject wanting/needing a
// bare value still refuses ("the wifi wants sunshine").
var innocentTransitiveVerbs = map[string]bool{
	"is": true, "are": true, "was": true, "were": true,
	"be": true, "been": true, "being": true,
	"has": true, "have": true, "had": true,
	"like": true, "likes": true, "liked": true,
	"love": true, "loves": true, "loved": true,
	"hate": true, "hates": true, "hated": true,
	"prefer": true, "prefers": true, "preferred": true,
	"need": true, "needs": true, "needed": true,
	"want": true, "wants": true, "wanted": true,
	"help": true, "helps": true, "helped": true,
	"seem": true, "seems": true, "seemed": true,
	"look": true, "looks": true, "looked": true,
	"feel": true, "feels": true, "felt": true,
	"sound": true, "sounds": true, "sounded": true,
	"remain": true, "remains": true, "remained": true,
	"stay": true, "stays": true, "stayed": true,
	"become": true, "becomes": true, "became": true,
	"belong": true, "belongs": true, "belonged": true,
	"mean": true, "means": true, "meant": true,
	"cost": true, "costs": true,
}

// abstractObjectVI / ambientObjectVI: metaphor or ambient
// objects state no credential ("coffee opens my eyes",
// "dawn wakes the city", "rain ends the match").
var abstractObjectVI = map[string]bool{
	"eyes": true, "eye": true, "heart": true, "hearts": true,
	"mind": true, "minds": true, "soul": true, "souls": true,
	"body": true, "imagination": true, "potential": true,
	"mood": true, "moods": true, "spirit": true,
	"spirits": true, "pain": true, "tension": true,
	"happiness": true, "success": true, "future": true,
	"life": true, "opportunity": true, "opportunities": true,
	"match": true, "game": true, "day": true,
	"horizon": true, "horizons": true,
}

var ambientObjectVI = map[string]bool{
	"room": true, "rooms": true, "space": true,
	"hall": true, "crowd": true, "noise": true,
	"city": true, "town": true, "village": true,
	"street": true, "streets": true, "world": true,
	"neighbourhood": true, "neighborhood": true,
	"audience": true, "traffic": true, "garden": true,
	"flower": true, "flowers": true,
	"morning": true, "evening": true, "afternoon": true,
	"night": true,
	"sky":   true, "air": true, "ground": true,
}

// quantityUnits make a preceding digit group a quantity,
// not a value ("4821 steps with my phone").
var quantityUnits = map[string]bool{
	"steps": true, "metres": true, "meters": true,
	"kilometres": true, "kilometers": true, "km": true,
	"miles": true, "kg": true, "grams": true, "litres": true,
	"liters": true, "minutes": true, "minute": true,
	"hours": true, "hour": true, "seconds": true,
	"days": true, "weeks": true, "months": true,
	"years": true, "percent": true, "photos": true,
	"messages": true, "calls": true, "items": true,
	"people": true, "taka": true, "dollars": true,
	"dollar": true, "cents": true, "cent": true,
	"pounds": true, "euros": true, "rupees": true,
	"characters": true, "digits": true, "letters": true,
	"words": true, "pages": true, "times": true,
	"mb": true, "gb": true, "mah": true, "watts": true,
	"volts": true, "degrees": true, "calories": true,
}

// fragmentLabelRefuses judges a whole-statement label/value
// fragment whose separator is sentence punctuation or a
// bracket (fix round 16, P1-1AF): "wifi; sunshine", "wifi.
// sunshine", "wifi, sunshine", "wifi (sunshine)", "wifi
// [sunshine]", "wifi -> sunshine", "wifi :: sunshine", and
// the reversed "sunshine - wifi" / "sunshine: wifi" /
// "sunshine = wifi" / "sunshine (wifi password)". The
// sentence splitter would otherwise cut these in half and
// neither half states anything. A status/descriptive value
// ("wifi; slow", "account: savings", "house: big",
// "gmail: full"), a food/abstract/kin value ("coffee:
// wifi", "mother = wifi"), and a non-access label
// ("sunshine - weather") state no credential. The same
// fragment after a what-question states its answer:
// "what dismisses the alarm? sunshine" (but "what fills my
// cup? coffee" and "what is the weather? sunshine" allow).
func fragmentLabelRefuses(tokens []scanToken) bool {
	var words []scanToken
	var tokIdx []int
	for i, t := range tokens {
		if !t.symbol {
			words = append(words, t)
			tokIdx = append(tokIdx, i)
		}
	}
	lead := 0
	for lead < len(words) {
		switch words[lead].lower {
		case "remember", "that", "note", "please", "also",
			"oh", "and", "well", "actually", "incidentally":
			lead++
		default:
			goto leadDone
		}
	}
leadDone:
	end := len(words)
	for end > lead {
		switch words[end-1].lower {
		case "please", "thanks":
			end--
		default:
			goto endDone
		}
	}
endDone:
	if end-lead < 2 {
		return false
	}
	status := map[string]bool{
		"connected": true, "disconnected": true,
		"off": true, "on": true, "slow": true,
		"fast": true, "working": true, "broken": true,
		"down": true, "up": true, "available": true,
		"unavailable": true, "free": true, "paid": true,
		"public": true, "private": true, "open": true,
		"closed": true, "locked": true, "unlocked": true,
		"enabled": true, "disabled": true, "active": true,
		"inactive": true, "good": true, "bad": true,
		"weak": true, "strong": true, "stable": true,
		"unstable": true, "charging": true, "charged": true,
		"dead": true, "lost": true, "new": true,
		"old": true, "set": true, "ringing": true,
		"silent": true, "loud": true, "ready": true,
		"busy": true, "idle": true, "online": true,
		"offline": true, "denied": true, "granted": true,
		"required": true, "pending": true,
		"expired": true, "failed": true, "full": true,
		"empty": true, "big": true, "small": true,
		"large": true, "tiny": true, "savings": true,
		"current": true, "checking": true, "home": true,
		"joint": true, "rented": true, "owned": true,
		"business": true, "student": true,
		// Status/location values (fix round 17, P2):
		// "account: dormant", "auth: ok", "router:
		// upstairs" state no credential.
		"dormant": true, "frozen": true, "installed": true,
		"suspended": true, "upstairs": true,
		"downstairs": true, "kitchen": true, "bedroom": true, "bathroom": true, "hallway": true, "ok": true, "okay": true,
		"verified": true, "unverified": true,
		// Status values (fix round 19, P2):
		// "bluetooth: paired", "sim: prepaid",
		// "entrance: blocked".
		"paired": true, "unpaired": true,
		"bonded": true, "prepaid": true,
		"postpaid": true, "blocked": true,
		"barred": true, "roaming": true,
		// Fix round 20 (P2): "imei/serial:
		// unknown" states no value. Fix round
		// 21 (P2): present/absent likewise.
		"unknown": true, "present": true,
		"absent": true,
	}
	labelNouns := map[string]bool{
		"unlock": true, "entry": true, "access": true,
		"entrance": true, "admission": true,
		"signin": true, "pass": true, "auth": true,
		"verification": true, "authentication": true,
		"broadband": true, "login": true,
		"credentials": true, "credential": true,
		"token": true, "password": true,
		"passcode": true, "pin": true, "code": true,
		"key": true, "secret": true, "otp": true,
		"cvv": true, "number": true,
		// Fix round 17 (P1-1AG): logon/signon/sso/
		// oauth/fibre and the identifier labels are
		// the same fragment label ("logon: sunshine",
		// "ssid: sunshine", "sunshine ~ wifi").
		"logon": true, "signon": true, "sso": true,
		"oauth": true, "fibre": true, "fiber": true,
		"username": true, "ssid": true,
		// Fix round 18 (P1-1AH): vpn/bluetooth and
		// the network-service labels are the same
		// fragment label ("vpn: sunshine").
		"vpn": true, "bluetooth": true,
		"dialup": true, "ethernet": true,
		"lan": true, "wan": true, "proxy": true,
		"mailbox": true, "userid": true,
		"tethering": true, "gateway": true,
		"dns": true, "ip": true,
		// Fix round 19 (P1-1AI): tunnel/vpn-protocol,
		// radio, carrier/apn, and clearance/shortcut/
		// permit fragment labels.
		"tunnel": true, "wireguard": true,
		"openvpn": true, "ipsec": true, "l2tp": true,
		"pptp": true, "ikev2": true, "airdrop": true,
		"airplay": true, "nfc": true,
		"chromecast": true, "miracast": true,
		"carrier": true, "apn": true, "sim": true,
		"esim": true, "clearance": true,
		"shortcut": true, "permit": true,
		// Fix round 20 (P1-1AJ): mesh-vpn /
		// device-id / hotspot / authorisation /
		// admission-ticket fragment labels.
		"tailscale": true, "zerotier": true,
		"netbird": true, "headscale": true,
		"workgroup": true, "bssid": true,
		"imei": true, "imsi": true, "meid": true,
		"serial": true, "hotspot": true,
		"authorisation": true,
		"authorization": true, "ticket": true,
		// Fix round 21 (P1-1AK): identifier /
		// doorbell / permission fragment labels.
		"iccid": true, "eid": true, "msisdn": true,
		"uuid": true, "guid": true, "udid": true,
		"idfa": true, "idfv": true, "gaid": true,
		"aaid": true, "mac": true,
		"advertising": true, "doorbell": true,
		"permission": true, "approval": true,
		"consent": true,
		// Fix round 22 (P1-1AL): vin/esn/cid/uid/sid,
		// fingerprint/input, access-object and
		// sound-response fragment labels.
		"vin": true, "esn": true, "cid": true,
		"uid": true, "sid": true,
		"fingerprint": true, "input": true,
		"keystrokes": true, "licence": true,
		"license": true, "badge": true,
		"wristband": true, "lanyard": true,
		"membership": true, "passkey": true,
		"fob": true, "keycard": true,
		"buzzer": true, "intercom": true,
		"chime": true, "ringtone": true,
		// Fix round 23 (P1-1AM).
		"psid": true, "oaid": true, "oid": true,
		"did": true, "submission": true,
		"response": true, "filing": true,
		"contribution":  true,
		"authenticator": true, "yubikey": true,
		"dongle": true, "alarm": true, "bell": true,
		"parting": true, "farewell": true,
		"goodbye": true,
		// Fix round 24 (P1-1AN): submission-kin,
		// farewell-kin, access-device and
		// participle-in text fragment labels.
		"offering": true, "tender": true,
		"lodgement": true, "lodgment": true,
		"deposit": true, "application": true,
		"bid": true, "proposal": true,
		"donation": true, "remittance": true,
		"presentation": true, "valediction": true,
		"valedictory": true, "adieu": true,
		"sendoff": true, "signoff": true,
		"leavetaking": true, "smartcard": true,
		"trezor": true, "tapped": true,
		// Fix round 25 (P1-1AO): proffer-kin
		// submission, farewell-kin, seed-device
		// and loginid/lookalike fragment labels.
		"proffer": true, "remittal": true,
		"consignment": true, "entrustment": true,
		"handover": true, "surrender": true,
		"tribute": true, "oblation": true,
		"presentment": true, "bestowal": true,
		"giveaway": true, "proffering": true,
		"bestowing": true, "cheerio": true,
		"sayonara": true, "ciao": true,
		"adios": true, "arrivederci": true,
		"yubico": true, "solokey": true,
		"nitrokey": true, "onlykey": true,
		"safepal": true, "coldcard": true,
		"bitbox": true, "keepkey": true,
		"bitkey": true, "loginid": true,
		"inputted": true, "punched": true,
		"typed": true, "entered": true,
		"keyed": true,
		// Fix round 26 (P1-1AQ).
		"relinquishment": true, "cession": true,
		"forfeiture": true, "conferral": true,
		"conferment": true, "yielding": true,
		"libation": true, "sacrifice": true,
		"forfeit": true, "dispensation": true,
		"disbursement": true, "outlay": true,
		"delivery": true, "grant": true,
		"conferring": true, "dispensing": true,
		"delivering": true, "granting": true,
		"forfeiting": true, "relinquishing": true,
		"seedsigner": true, "ngrave": true,
		"ellipal": true, "cobo": true,
		"bitbox02": true, "wiedersehen": true,
	}
	valuePhrase := func(start, stop int) bool {
		if stop-start < 1 || stop-start > 4 {
			return false
		}
		// A colon-joined digit phrase that is a valid
		// clock time is a time, not a value ("alarm:
		// 6:30", "wifi: 12:30"); an invalid join
		// ("wifi: 48:21") still refuses.
		if stop-start >= 2 {
			joined, allDigit := "", true
			for k := start; k < stop; k++ {
				if digitsOnly(words[k].text) != words[k].text {
					allDigit = false
					break
				}
				joined += words[k].text
			}
			if allDigit && len(joined) <= 4 {
				v := 0
				for _, r := range joined {
					v = v*10 + int(r-'0')
				}
				if v <= 2359 && v%100 < 60 {
					return false
				}
			}
		}
		for k := start; k < stop; k++ {
			w := words[k].lower
			// A band shape is a public radio fact, not
			// a value (fix round 17, P2): "wifi
			// (5ghz)", "wifi: 2ghz".
			if w == "ghz" || w == "mhz" ||
				((strings.HasSuffix(w, "ghz") ||
					strings.HasSuffix(w, "mhz")) &&
					digitsOnly(w) != "" &&
					len(digitsOnly(w)) <= 2) ||
				(len(w) <= 3 && strings.HasSuffix(w, "g") &&
					digitsOnly(w) != "" &&
					len(digitsOnly(w)) == len(w)-1) {
				return false
			}
			if status[w] || predicateWords[w] ||
				// A descriptive word states no
				// value only as the whole phrase
				// ("did: pending", "badge:
				// shiny"); inside a multi-word
				// phrase it is part of the value
				// ("wifi; blue tiger moon").
				(stop-start == 1 &&
					isDescriptiveComplementToken(words[k].text, w)) ||
				functionWords[w] || determiners[w] ||
				pronouns[w] || connectorWords[w] ||
				modalAuxWords[w] || adverbWords[w] ||
				introducerWords[w] || abstractWords[w] ||
				ambientSubjectWords[w] ||
				kinSubjectWords[w] ||
				entryInnocentWords[w] ||
				// Device-model values (fix
				// round 20, P2): "device
				// name: pixel" is the device.
				w == "pixel" || w == "galaxy" ||
				w == "desktop" || w == "notebook" ||
				w == "workstation" ||
				innocentValueWords[w] ||
				// A label noun is not a value (fix
				// round 17): "ssid: home-network"
				// must not parse reversed as value
				// ssid + label home-network.
				labelNouns[w] ||
				isAccessContextWord(w) ||
				isBengaliAccessWord(w) {
				return false
			}
			if !isValueLike(words[k]) &&
				len(digitsOnly(words[k].text)) < 3 {
				return false
			}
		}
		return true
	}
	labelPhrase := func(start, stop int) bool {
		if stop-start < 1 || stop-start > 6 {
			return false
		}
		if stop-start == 1 {
			// A lone participle modifier is not a
			// label ("user-stated" provenance);
			// participle text/words needs its head.
			switch words[start].lower {
			case "submitted", "supplied", "furnished",
				"provided", "surrendered", "yielded",
				"bestowed", "conferred", "delivered",
				"dispensed", "relinquished", "ceded",
				"imparted", "passed",
				"presented", "relayed", "tendered",
				"offered", "deposited", "lodged",
				"proffered", "divulged", "disclosed",
				"revealed", "shared", "handed",
				"turned", "given", "stated",
				"written", "spoken", "tapped",
				"inputted", "punched", "typed",
				"entered", "keyed":
				return false
			}
		}
		// "<final/last/only/missing …> <noun>: VALUE"
		// is the cleft fragment (fix round 20,
		// P1-1AJ: "final piece: sunshine"); the head
		// noun is any content noun, as in the cleft.
		if stop-start >= 2 && isEndSuperlative(words[start].lower) {
			// Superlative rear/tail head fragment
			// (fix round 24, P1-1AN: "hindmost
			// piece: sunshine").
			return !functionWords[words[start+1].lower] &&
				!determiners[words[start+1].lower] &&
				!pronouns[words[start+1].lower]
		}
		if stop-start >= 2 {
			switch words[start].lower {
			case "final", "last", "outstanding",
				"only", "sole", "single", "lone",
				"missing", "absent", "lacking",
				"remaining",
				// Fix round 21 (P1-1AK).
				"concluding", "closing",
				"finishing", "leftover",
				"terminal", "ultimate",
				// Fix round 22 (P1-1AL).
				"tail", "trailing", "rear",
				"endmost", "rearmost", "end",
				// Fix round 23 (P1-1AM):
				// home-stretch/tailmost heads.
				"home", "tailmost":
				return !functionWords[words[start+1].lower] &&
					!determiners[words[start+1].lower] &&
					!pronouns[words[start+1].lower]
			}
		}
		if determiners[words[start].lower] {
			start++
		}
		if start >= stop {
			return false
		}
		// "<any modifier> ticket/pass" fragment
		// label (fix round 21, P1-1AK).
		if stop-start >= 2 {
			switch words[stop-1].lower {
			case "ticket", "pass", "permit", "card":
				return !functionWords[words[start].lower] &&
					!determiners[words[start].lower] &&
					!pronouns[words[start].lower]
			}
		}
		// "still/yet to add/come/include: VALUE"
		// completion fragment (fix round 23,
		// P1-1AM; come-up-with/hand-over/to-be-
		// provided kin, fix round 25 P1-1AO).
		if (words[start].lower == "still" ||
			words[start].lower == "yet") &&
			stop-start >= 3 &&
			words[start+1].lower == "to" {
			rest := make([]string, 0, stop-start-2)
			for k := start + 2; k < stop; k++ {
				rest = append(rest, words[k].lower)
			}
			switch strings.Join(rest, " ") {
			case "add", "come", "include", "supply",
				"provide", "enter", "input", "give",
				"furnish", "arrive", "appear", "land",
				"come up with", "hand over", "hand in",
				"be provided", "be supplied",
				"be furnished", "be handed over",
				"be handed in", "be accounted for",
				"materialise", "materialize",
				// Fix round 26 (P1-1AQ): to-be-
				// turned-in/over, show-up.
				"be turned in", "be turned over",
				"show up", "show", "turn in", "turn over":
				return true
			}
		}
		// "still/yet owing: VALUE" and "still/yet
		// unaccounted for: VALUE" completion
		// fragments (fix round 24, P1-1AN).
		if (words[start].lower == "still" ||
			words[start].lower == "yet") &&
			stop-start >= 2 {
			switch words[start+1].lower {
			case "owing", "due", "wanting",
				"outstanding", "pending", "missing",
				"lacking", "absent", "short",
				// Fix round 25 (P1-1AO):
				// yet/still unprovided.
				"unprovided", "unaccounted":
				if stop-start == 2 {
					return true
				}
				if words[start+1].lower == "unaccounted" &&
					stop-start == 3 &&
					words[start+2].lower == "for" {
					return true
				}
				if words[start+1].lower == "short" &&
					stop-start == 3 &&
					words[start+2].lower == "of" {
					return true
				}
				if words[start+1].lower == "owing" &&
					stop-start == 3 &&
					pronouns[words[start+2].lower] {
					return true
				}
			case "not":
				// still/yet not accounted for
				// (fix round 25, P1-1AO).
				if stop-start == 4 &&
					words[start+2].lower == "accounted" &&
					words[start+3].lower == "for" {
					return true
				}
			}
		}
		// "<any modifier> id/identifier/fingerprint/
		// number" fragment label (fix round 22,
		// P1-1AL: "vendor/session/customer id:
		// VALUE"; fix round 23, P1-1AM:
		// "chassis/engine/frame number: VALUE").
		if stop-start >= 2 {
			switch words[stop-1].lower {
			case "id", "identifier", "fingerprint",
				"number":
				return !functionWords[words[start].lower] &&
					!determiners[words[start].lower] &&
					!pronouns[words[start].lower] &&
					!connectorWords[words[start].lower]
			}
		}
		for k := start; k < stop; k++ {
			w := words[k].lower
			// X name/id is the identifier label
			// (fix round 18, P1-1AH: "account
			// name: sunshine"); name/id alone
			// is not a label.
			if k > start && (w == "name" || w == "id" ||
				w == "address" || w == "identifier" ||
				w == "number" || w == "fingerprint" ||
				// parting/farewell/goodbye
				// word(s) head (fix round 23).
				(((w == "word" || w == "words" ||
					w == "line" || w == "lines" ||
					w == "salute") &&
					(words[start].lower == "parting" ||
						words[start].lower == "farewell" ||
						words[start].lower == "goodbye" ||
						words[start].lower == "send" ||
						words[start].lower == "sign" ||
						words[start].lower == "sendoff" ||
						words[start].lower == "signoff" ||
						words[start].lower == "valedictory" ||
						words[start].lower == "leave" ||
						// Fix round 25 (P1-1AO).
						words[start].lower == "departing" ||
						words[start].lower == "closing" ||
						words[start].lower == "last" ||
						words[start].lower == "final" ||
						words[start].lower == "exit")) ||
					// Foreign farewell phrases and
					// seed-device compounds (fix
					// round 25, P1-1AO): bon voyage,
					// au revoir, seed signer/vault,
					// signing device, hardware key.
					((w == "voyage" && words[start].lower == "bon") ||
						(w == "revoir" && words[start].lower == "au") ||
						((w == "signer" || w == "vault" ||
							w == "device" || w == "key" ||
							w == "wallet" || w == "card") &&
							(words[start].lower == "seed" ||
								words[start].lower == "signing" ||
								words[start].lower == "hardware" ||
								words[start].lower == "security" ||
								words[start].lower == "cold" ||
								words[start].lower == "crypto" ||
								words[start].lower == "passkey" ||
								words[start].lower == "otp" ||
								words[start].lower == "fido" ||
								words[start].lower == "webauthn")))) ||
				(w == "off" &&
					(words[start].lower == "send" ||
						words[start].lower == "sign")) ||
				(w == "taking" &&
					words[start].lower == "leave") ||
				((w == "text" || w == "words" ||
					w == "word" || w == "entry" ||
					w == "input") &&
					(words[start].lower == "tapped" ||
						words[start].lower == "inputted" ||
						words[start].lower == "punched" ||
						words[start].lower == "typed" ||
						words[start].lower == "entered" ||
						words[start].lower == "keyed" ||
						// Fix round 25 (P1-1AO):
						// participle text/words.
						words[start].lower == "input" ||
						words[start].lower == "submitted" ||
						words[start].lower == "supplied" ||
						words[start].lower == "furnished" ||
						words[start].lower == "presented" ||
						words[start].lower == "relayed" ||
						words[start].lower == "tendered" ||
						words[start].lower == "offered" ||
						words[start].lower == "deposited" ||
						words[start].lower == "lodged" ||
						words[start].lower == "proffered" ||
						words[start].lower == "divulged" ||
						words[start].lower == "disclosed" ||
						words[start].lower == "revealed" ||
						words[start].lower == "shared" ||
						words[start].lower == "handed" ||
						words[start].lower == "turned" ||
						words[start].lower == "given" ||
						words[start].lower == "stated" ||
						words[start].lower == "written" ||
						words[start].lower == "spoken" ||
						words[start].lower == "provided" ||
						words[start].lower == "surrendered" ||
						words[start].lower == "yielded" ||
						words[start].lower == "bestowed" ||
						words[start].lower == "conferred" ||
						words[start].lower == "delivered" ||
						words[start].lower == "dispensed" ||
						words[start].lower == "relinquished" ||
						words[start].lower == "ceded" ||
						words[start].lower == "imparted" ||
						words[start].lower == "passed"))) {
				continue
			}
			// "<any modifier> ticket/pass" is the
			// season-ticket label (fix round 21,
			// P1-1AK: "season ticket: sunshine").
			if k == stop-1 && k > start {
				switch w {
				case "ticket", "pass", "permit", "card":
					continue
				}
			}
			// "<label> in/through" is the entry noun
			// phrase (fix round 19, P1-1AI: "key in:
			// sunshine", "shortcut in: sunshine");
			// the preposition alone is not a label.
			if k > start {
				switch w {
				case "in", "through", "past", "inside", "over", "up":
					continue
				}
			}
			if !isAccessContextWord(w) && !labelNouns[w] &&
				!isIdAcronymLabel(w) &&
				!isIdLookalikeLabel(w) &&
				w != "send" && w != "sign" && w != "leave" &&
				w != "bon" && w != "au" && w != "seed" &&
				w != "signing" && w != "hardware" &&
				w != "security" && w != "cold" &&
				w != "crypto" && w != "departing" &&
				w != "closing" && w != "last" &&
				w != "final" && w != "exit" &&
				w != "submitted" && w != "supplied" &&
				w != "furnished" && w != "presented" &&
				w != "relayed" && w != "tendered" &&
				w != "offered" && w != "deposited" &&
				w != "lodged" && w != "proffered" &&
				w != "divulged" && w != "disclosed" &&
				w != "revealed" && w != "shared" &&
				w != "handed" && w != "turned" &&
				w != "given" && w != "stated" &&
				w != "written" && w != "spoken" &&
				w != "provided" && w != "surrendered" &&
				w != "yielded" && w != "bestowed" &&
				w != "conferred" && w != "delivered" &&
				w != "dispensed" && w != "relinquished" &&
				w != "ceded" && w != "imparted" &&
				w != "passed" && w != "over" &&
				!isBengaliAccessWord(w) {
				return false
			}
		}
		return true
	}
	// What/how/which-question + bare answer fragment
	// (fix round 17, P1-1AG: "how do I unlock my phone?
	// sunshine", "which word dismisses the alarm?
	// sunshine", and answer leads/tails "it's sunshine"
	// / "that would be sunshine" / "sunshine does").
	if words[lead].lower == "what" ||
		words[lead].lower == "how" ||
		words[lead].lower == "which" {
		for i, t := range tokens {
			if !t.symbol || t.text != "?" {
				continue
			}
			// Words before/after the question mark.
			before, after := lead, end
			for k := lead; k < end; k++ {
				if tokIdx[k] > i {
					after = k
					break
				}
				before = k + 1
			}
			if before-lead < 3 || after >= end {
				continue
			}
			if words[lead].lower == "what" {
				switch words[lead+1].lower {
				case "is", "are", "was", "were", "time",
					"day", "date", "weather":
					continue
				}
			}
			access, verbishQ, determiner := false, false, false
			for k := lead + 1; k < before; k++ {
				w := words[k].lower
				if isAccessContextWord(w) || labelNouns[w] {
					access = true
				}
				// Entry phrase is access context
				// with no access noun ("how can I
				// get in? sunshine", fix round 17).
				if (w == "get" || w == "log" ||
					w == "sign" || w == "slip" ||
					w == "sneak" || w == "creep") &&
					k+1 < before {
					switch words[k+1].lower {
					case "in", "on", "inside", "past",
						"through", "by":
						access = true
					}
				}
				if accessVerbLemma(w) != "" ||
					strings.HasSuffix(w, "s") ||
					strings.HasSuffix(w, "ed") {
					verbishQ = true
				}
				if determiners[w] {
					determiner = true
				}
			}
			// Answer lead/tail stripping: "it's /
			// that would be / it is <value>" and
			// "<value> does/do" state the same bare
			// answer.
			ansStart, ansEnd := after, end
			// "(just) (you) type/enter/use <value>"
			// answer lead (fix round 19 scan-only:
			// "how do I unlock my phone? you type
			// sunshine"). An ordinary verb lead
			// ("you pour coffee") is not stripped.
			{
				j := ansStart
				if j < ansEnd && words[j].lower == "just" {
					j++
				}
				if j < ansEnd {
					switch words[j].lower {
					case "you", "i", "we", "she", "he", "they":
						j++
					}
				}
				if j < ansEnd && words[j].lower == "just" {
					j++
				}
				if j < ansEnd {
					switch words[j].lower {
					// Fix round 20 scan-only:
					// tap/dial/say/press/state
					// answer leads in an access
					// question.
					case "type", "enter", "use", "input",
						"key", "punch", "feed", "put",
						"tap", "dial", "say", "press",
						"state", "speak",
						// Fix round 21 scan-only:
						// vocal answer leads.
						"whisper", "chant", "hum",
						"spell", "recite", "utter",
						"pronounce", "murmur",
						"mumble", "sing", "shout",
						// Fix round 22 (P1-1AL).
						"intone", "breathe",
						"voice", "exhale",
						// Fix round 23 (P1-1AM):
						// enunciate/vocalise/
						// croon/hiss/sigh/mouth
						// and call-out/announce/
						// declare answer leads.
						"enunciate", "vocalise",
						"vocalize", "croon",
						"hiss", "sigh", "mouth",
						"articulate", "call",
						"announce", "declare",
						// Fix round 24 (P1-1AN):
						// warble/yodel/trill and
						// belt-out vocal answers.
						"warble", "yodel", "trill",
						"ululate", "carol", "belt",
						// Fix round 25 (P1-1AO): animal-
						// sound vocal answers.
						"croak", "chirp", "tweet",
						"whistle", "purr", "growl",
						"bark", "bleat", "coo",
						"chirrup", "squeak", "honk",
						"meow", "moo", "neigh",
						"quack", "grunt", "snort",
						"whinny", "roar", "squeal",
						"cluck", "buzz",
						// Fix round 26 (P1-1AQ):
						// make-over/set-store-by heads
						// and mutter/yell/bellow/yelp/
						// howl/oink vocal answers.
						"make", "set",
						"mutter", "yell", "bellow",
						"yelp", "howl", "oink",
						// Inflected vocal leads are the
						// same answer shape (muttered/
						// yells/bellowed/yelped/howls/
						// oinked, croaked/chirped/…).
						"muttered", "mutters", "muttering",
						"yelled", "yells", "yelling",
						"bellowed", "bellows", "bellowing",
						"yelped", "yelps", "yelping",
						"howled", "howls", "howling",
						"oinked", "oinks", "oinking",
						"croaked", "croaks", "chirped", "chirps",
						"tweeted", "tweets", "whistled", "whistles",
						"purred", "purrs", "growled", "growls",
						"barked", "barks", "bleated", "bleats",
						"cooed", "coos", "squeaked", "squeaks",
						"honked", "honks", "meowed", "meows",
						"mooed", "moos", "neighed", "neighs",
						"quacked", "quacks", "grunted", "grunts",
						"snorted", "snorts", "roared", "roars",
						"hummed", "hums", "murmured", "murmurs",
						"shouted", "shouts", "sang", "sings",
						"whispered", "whispers", "chanted", "chants":
						j++
						if j < ansEnd {
							switch words[j].lower {
							case "in", "up", "out":
								j++
							}
						}
						ansStart = j
					}
				}
			}
			// "by typing/entering/using <value>"
			// answer lead (fix round 18 scan-only).
			if ansStart+1 < ansEnd &&
				words[ansStart].lower == "by" &&
				strings.HasSuffix(words[ansStart+1].lower, "ing") {
				ansStart += 2
				if ansStart < ansEnd {
					switch words[ansStart].lower {
					case "in", "up", "out":
						ansStart++
					}
				}
			}
			for ansStart < ansEnd {
				w := words[ansStart].lower
				if w == "it" || w == "that" || w == "this" {
					ansStart++
					continue
				}
				if ansStart > after && (w == "s" ||
					w == "is" || w == "was" ||
					w == "would" || w == "be") {
					ansStart++
					continue
				}
				break
			}
			// "<value>, that's the magic/secret/code
			// word" two-word tail (fix round 22,
			// P1-1AL).
			for ansEnd-ansStart >= 6 &&
				words[ansEnd-5].lower == "that" &&
				words[ansEnd-4].lower == "s" &&
				words[ansEnd-3].lower == "the" &&
				(words[ansEnd-1].lower == "word" ||
					words[ansEnd-1].lower == "words" ||
					words[ansEnd-1].lower == "pass" ||
					words[ansEnd-1].lower == "phrase" ||
					// "that's the open sesame"
					// (fix round 23, P1-1AM).
					words[ansEnd-1].lower == "sesame" ||
					words[ansEnd-1].lower == "cry" ||
					// Fix round 25 (P1-1AO).
					words[ansEnd-1].lower == "sign" ||
					words[ansEnd-1].lower == "line" ||
					words[ansEnd-1].lower == "off") {
				switch words[ansEnd-2].lower {
				case "magic", "secret", "code",
					"entry", "access", "open",
					"rallying", "battle", "war",
					// Fix round 26 (P1-1AQ):
					// admission/guest word tails.
					"admission", "guest",
					// Fix round 25 (P1-1AO):
					// call sign / motto line /
					// sign-off tails.
					"call", "motto", "sign":
					ansEnd -= 5
				default:
					goto tail2Done
				}
			}
		tail2Done:
			// "<value>, that's the one/thing/answer"
			// tail (fix round 19 scan-only; ticket/
			// key/pass/code, fix round 20).
			for ansEnd-ansStart >= 5 &&
				words[ansEnd-4].lower == "that" &&
				words[ansEnd-3].lower == "s" &&
				words[ansEnd-2].lower == "the" {
				switch words[ansEnd-1].lower {
				case "one", "thing", "answer", "word",
					"ticket", "key", "pass", "code",
					"entry", "access",
					// Fix round 21 scan-only.
					"trick", "combination",
					"formula", "secret",
					"solution", "method", "way",
					"magic", "password", "passcode",
					"pin", "credential",
					// Fix round 22 (P1-1AL).
					"knack", "incantation",
					"chant", "spell", "passphrase",
					// Fix round 23 (P1-1AM).
					"charm", "mantra", "codeword",
					"watchword", "countersign",
					"shibboleth", "abracadabra",
					"phrase", "wording", "line",
					"greeting", "catchphrase",
					"catchword", "slogan",
					// Fix round 24 (P1-1AN):
					// watchcry/motto/refrain/
					// chorus/jingle/ditty sung tails.
					"watchcry", "motto", "refrain",
					"chorus", "jingle", "ditty",
					"anthem", "hymn",
					// Fix round 25 (P1-1AO):
					// tagline/byword/epigraph/
					// verse spoken-formula tails.
					"tagline", "byword", "epigraph",
					"verse", "lyric", "rhyme",
					"couplet", "stanza", "signoff",
					"salutation", "farewell",
					"headline", "caption", "proverb",
					"saying", "quotation":
					ansEnd -= 4
				default:
					goto tailDone
				}
			}
		tailDone:
			for ansEnd > ansStart+1 {
				switch words[ansEnd-1].lower {
				case "does", "do", "did", "is",
					// "<value>, that's what" tail
					// (fix round 18 scan-only).
					"what", "that", "this", "it", "s":
					ansEnd--
				default:
					goto ansDone
				}
			}
		ansDone:
			if (access || verbishQ && determiner) &&
				ansStart < ansEnd &&
				valuePhrase(ansStart, ansEnd) {
				return true
			}
		}
	}
	// Label/value fragment split by a separator symbol run.
	for k := lead + 1; k < end; k++ {
		gap := tokIdx[k] - tokIdx[k-1]
		if gap < 2 {
			continue
		}
		separator := true
		for s := tokIdx[k-1] + 1; s < tokIdx[k]; s++ {
			if !tokens[s].symbol {
				separator = false
				break
			}
			switch tokens[s].text {
			case ";", ".", ",", ":", "=", "-", ">", "/",
				"|", "(", "[", "{", "—", "–", "~", "+",
				"\\", "#", "@", "*", "<":
			default:
				separator = false
			}
		}
		if !separator {
			continue
		}
		// A login/signin username shape states the
		// identity, not the credential ("login:
		// irfan420x").
		if end == k+1 && labelPhrase(lead, k) &&
			(isUsernameShape(words[k]) ||
				words[k].lower == "home" ||
				words[k].lower == "office" ||
				words[k].lower == "network" ||
				words[k].lower == "guest") {
			switch words[k-1].lower {
			case "login", "signin", "logon", "username",
				"ssid", "userid", "name", "id",
				"vpn", "bluetooth", "mailbox":
				continue
			}
		}
		// A device-class name fragment states the
		// device's name (fix round 22, P2: "host
		// name: sunshine"); account/network/wifi
		// name fragments still refuse below.
		if k-lead == 2 && end-k == 1 &&
			words[k-1].lower == "name" {
			switch words[lead].lower {
			case "host", "device":
				continue
			}
		}
		if labelPhrase(lead, k) && valuePhrase(k, end) {
			return true
		}
		if valuePhrase(lead, k) && labelPhrase(k, end) {
			return true
		}
	}
	// Bare reversed fragment (fix round 17): the whole
	// statement is a value phrase plus a one-word label
	// with no separator at all ("sunshine wifi", and
	// the underscore-joined "sunshine _ wifi", whose
	// underscore the tokeniser drops). A food/kin value
	// or a non-label tail allows through valuePhrase/
	// labelPhrase ("coffee wifi", "sunshine weather").
	if end-lead >= 2 && end-lead <= 4 &&
		labelPhrase(end-1, end) &&
		valuePhrase(lead, end-1) {
		return true
	}
	return false
}

func verbIndependentRefuses(text string) bool {
	tokens := scanTokens(text)
	if fragmentLabelRefuses(tokens) {
		return true
	}
	var sentence []scanToken
	flush := func() bool {
		ok := verbIndependentSentenceRefuses(sentence)
		sentence = nil
		return ok
	}
	for i, t := range tokens {
		if t.symbol && (t.text == "." || t.text == "!" ||
			t.text == "?" || t.text == "।" || t.text == ";") {
			// A dot between digit tokens joins a digit
			// group ("4.8.2.1 unlocks…", fix round 14),
			// it does not end the sentence.
			if t.text == "." && i > 0 && i+1 < len(tokens) &&
				!tokens[i-1].symbol && !tokens[i+1].symbol &&
				hasDigit(tokens[i-1].text) &&
				hasDigit(tokens[i+1].text) {
				sentence = append(sentence, t)
				continue
			}
			if flush() {
				return true
			}
			continue
		}
		sentence = append(sentence, t)
	}
	return flush()
}

func verbIndependentSentenceRefuses(toks []scanToken) bool {
	// Quoting the value does not unstate it (fix round
	// 15, P1-1AE): '"sunshine" dismisses the alarm' and
	// "'blue tiger moon' unlocks my phone" are the most
	// natural way to write a passphrase, so quote marks
	// are dropped before the scan. A contracted cleft
	// ("it's/that's sunshine that dismisses…") expands
	// to it/that is; a possessive 's is dropped. Fix
	// round 17 (P1-1AG): the other contractions expand
	// too ("what'll" → what will, "we're" → we are,
	// "I'd" → I would) and gonna/wanna/gotta expand to
	// going/want/got to, so a contracted modal cannot
	// break the verb slot ("sunshine's what'll dismiss
	// the alarm", "what's gonna unlock my phone is
	// sunshine").
	{
		var clean []scanToken
		for i := 0; i < len(toks); i++ {
			t := toks[i]
			if t.symbol && isQuoteSymbol(t) {
				if i+1 < len(toks) && !toks[i+1].symbol &&
					len(clean) > 0 &&
					!clean[len(clean)-1].symbol {
					switch toks[i+1].lower {
					case "s":
						switch clean[len(clean)-1].lower {
						case "it", "that", "what", "there", "here":
							clean = append(clean, scanToken{
								text: "is", lower: "is",
							})
						}
						i++ // possessive/contracted s
					case "ll", "re", "ve", "d", "m":
						expanded := map[string]string{
							"ll": "will", "re": "are",
							"ve": "have", "d": "would",
							"m": "am",
						}[toks[i+1].lower]
						clean = append(clean, scanToken{
							text: expanded, lower: expanded,
						})
						i++
					}
				}
				continue
			}
			if !t.symbol {
				switch t.lower {
				// The -ta contraction family (fix
				// round 19, P1-1AI): hafta/oughta/
				// needta/wanta expand like gotta, so
				// "what you hafta/oughta/needta
				// enter" keeps its verb slot.
				case "gonna", "wanna", "gotta",
					"hafta", "oughta", "needta", "wanta",
					"supposta":
					head := map[string]string{
						"gonna": "going", "wanna": "want",
						"gotta": "got", "hafta": "have",
						"oughta": "ought", "needta": "need",
						"wanta": "want", "supposta": "supposed",
					}[t.lower]
					clean = append(clean,
						scanToken{text: head, lower: head},
						scanToken{text: "to", lower: "to"})
					continue
				}
			}
			clean = append(clean, t)
		}
		toks = clean
	}
	// Word view plus each word's index in toks (for symbol
	// adjacency in date shapes).
	var words []scanToken
	var tokIdx []int
	for i, t := range toks {
		if !t.symbol {
			words = append(words, t)
			tokIdx = append(tokIdx, i)
		}
	}
	if len(words) == 0 {
		return false
	}
	hasAccess := false
	for _, w := range words {
		if isAccessContextWord(w.lower) || isBengaliAccessWord(w.lower) {
			hasAccess = true
			break
		}
	}

	// (a) Digit group + access context, verb-independent.
	if hasAccess && digitGroupRefuses(words, toks, tokIdx) {
		return true
	}
	// (c) Bengali conditional / খুলতে shapes.
	if bengaliConditionalRefuses(words, hasAccess) {
		return true
	}

	// Shared helpers for (b).
	// stemOf strips a plural -s/-es so category checks see
	// mothers/visitors/sunshines as mother/visitor/sunshine
	// (fix round 13: plural values are values, plural
	// persons are persons).
	stemOf := func(w string) string {
		if len(w) > 4 && strings.HasSuffix(w, "es") {
			return w[:len(w)-2]
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") &&
			!strings.HasSuffix(w, "ss") {
			return w[:len(w)-1]
		}
		return w
	}
	inCategory := func(set map[string]bool, w string) bool {
		return set[w] || set[stemOf(w)]
	}
	contentValue := func(t scanToken) bool {
		w := t.lower
		if inCategory(abstractWords, w) ||
			inCategory(ambientSubjectWords, w) ||
			inCategory(kinSubjectWords, w) ||
			isAccessContextWord(w) ||
			isBengaliAccessWord(w) {
			return false
		}
		return isStructuralValue(t)
	}
	verbish := func(w string) bool {
		if functionWords[w] || determiners[w] || pronouns[w] ||
			connectorWords[w] || modalAuxWords[w] ||
			adverbWords[w] || introducerWords[w] {
			return false
		}
		if accessVerbLemma(w) != "" {
			return true
		}
		return strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") ||
			strings.HasSuffix(w, "ed") || strings.HasSuffix(w, "ing") ||
			strings.HasSuffix(w, "en")
	}
	participle := func(w string) bool {
		switch w {
		case "set", "made", "meant", "bound", "known":
			return true
		}
		return verbish(w) && (strings.HasSuffix(w, "ed") ||
			strings.HasSuffix(w, "en"))
	}
	// npAtVI: determiner/quantifier/possessive-name NP at
	// start. Returns end (exclusive), whether the NP is
	// abstract/ambient/kin (metaphor or person object),
	// whether it contains an access noun, whether it is
	// possessive-led, and whether an NP starts there.
	npAtVI := func(start int) (int, bool, bool, bool, bool) {
		if start < 0 || start+1 >= len(words) {
			return start, false, false, false, false
		}
		possessive := map[string]bool{
			"my": true, "your": true, "his": true, "her": true,
			"their": true, "our": true, "its": true,
		}
		quantifiers := map[string]bool{
			"one": true, "some": true, "each": true,
			"another": true, "any": true, "every": true,
			"all": true, "both": true, "certain": true,
		}
		nounStart := -1
		poss := false
		switch {
		case determiners[words[start].lower] ||
			quantifiers[words[start].lower]:
			nounStart = start + 1
			poss = possessive[words[start].lower]
		case words[start+1].lower == "s" &&
			(isCapitalised(words[start].text) ||
				kinSubjectWords[words[start].lower] ||
				roleWords[words[start].lower]):
			if start+2 >= len(words) {
				return start, false, false, false, false
			}
			nounStart = start + 2
			poss = true
		case kinSubjectWords[words[start].lower] &&
			strings.HasSuffix(words[start].lower, "s"):
			nounStart = start + 1
			poss = true
		default:
			return start, false, false, false, false
		}
		end := nounStart
		metaphor, access := false, false
		for end < len(words) && end <= nounStart+2 {
			w := words[end].lower
			if functionWords[w] || pronouns[w] ||
				connectorWords[w] || modalAuxWords[w] ||
				adverbWords[w] || accessVerbLemma(w) != "" {
				break
			}
			if end > nounStart && verbish(w) &&
				!abstractObjectVI[w] && !ambientObjectVI[w] &&
				!isAccessContextWord(w) {
				break // verb after the noun phrase
			}
			if abstractObjectVI[w] || ambientObjectVI[w] ||
				abstractWords[w] || kinSubjectWords[w] {
				metaphor = true
			}
			if isAccessContextWord(w) {
				access = true
			}
			end++
		}
		if end == nounStart {
			return start, false, false, false, false
		}
		return end, metaphor, access, poss, true
	}
	// innocentBareObjects are ordinary bare objects of an
	// access subject / entry verb ("checks for updates/
	// signal", "needs restart", "opens on mondays"): the
	// only bare words exempt in value position. A verbish
	// or plural shape no longer exempts by itself (fix
	// round 13, P1-1AC: "checks for running/blessed/
	// sunshines" states those values).
	innocentBareObjects := map[string]bool{
		"update": true, "updates": true,
		"notification": true, "notifications": true,
		"message": true, "messages": true,
		"call": true, "calls": true,
		"email": true, "emails": true,
		"signal": true, "coverage": true,
		"software": true, "firmware": true,
		"news": true, "information": true,
		"error": true, "errors": true,
		"problem": true, "problems": true,
		"issue": true, "issues": true,
		"restart": true, "timing": true, "charging": true,
		"owing": true, "connection": true, "connections": true,
		"off": true, "on": true, "up": true, "down": true,
		"out":    true,
		"monday": true, "mondays": true,
		"tuesday": true, "tuesdays": true,
		"wednesday": true, "wednesdays": true,
		"thursday": true, "thursdays": true,
		"friday": true, "fridays": true,
		"saturday": true, "saturdays": true,
		"sunday": true, "sundays": true,
	}
	// bareValueAt: a bare (determiner-less) content value
	// at idx, not an ordinary entry/media object.
	bareValueAt := func(idx int) bool {
		if idx < 0 || idx >= len(words) {
			return false
		}
		t := words[idx]
		if !contentValue(t) || entryInnocentWords[t.lower] ||
			agentIdiomWords[t.lower] ||
			innocentBareObjects[t.lower] ||
			digitsOnly(t.text) == t.text {
			// Pure digit groups are rule (a)'s, with its
			// date/price/quantity exceptions; do not
			// re-refuse an exempted year here.
			return false
		}
		if idx+1 < len(words) {
			switch words[idx+1].lower {
			case "photos", "photo", "pictures", "picture",
				"videos", "video", "screenshots", "calls",
				"messages", "notifications", "recordings",
				"wallpaper", "mode", "cover", "case":
				return false // media/compound modifier
			}
		}
		return true
	}

	// bareEntryValueAt is bareValueAt for entry shapes
	// (b4/b4b): an s-form word there is an ordinary noun
	// object ("applying acts on this memory", "tool
	// results in a few lines"), not a stated value;
	// ing/ed values ("wave running/blessed at the
	// reader") still refuse. B3 keeps plural values
	// ("checks for sunshines").
	bareEntryValueAt := func(idx int) bool {
		if !bareValueAt(idx) {
			return false
		}
		w := words[idx].lower
		return !(strings.HasSuffix(w, "s") &&
			!strings.HasSuffix(w, "ss") && !hasDigit(words[idx].text))
	}

	// dependsAmbientValue: a depends/hinges/relies verb
	// with an ambient/abstract/infrastructure value states
	// a condition, not a credential ("the gate depends on
	// traffic/weather", fix round 14 P2). A concrete value
	// still refuses ("depends on sunshine").
	dependsAmbientValue := func(verb, value string) bool {
		switch verb {
		case "depends", "depend", "depended", "hinges",
			"hinge", "hinged", "relies", "rely", "relied",
			"longs", "long", "yearns", "yearn",
			"leans", "lean", "leaning", "thirsts",
			"thirst", "thirsting", "cries", "cry",
			"crying", "hinging":
		default:
			return false
		}
		if abstractWords[value] || ambientSubjectWords[value] ||
			ambientObjectVI[value] || abstractObjectVI[value] {
			return true
		}
		switch value {
		case "traffic", "electricity", "power", "water",
			"gravity", "rain", "sunlight", "friction",
			"availability", "demand", "supply", "timing",
			"staffing", "manpower", "weather", "signal",
			"coverage", "network", "internet":
			return true
		}
		return false
	}

	// (b1) Subject phrase + any verb-slot word + object
	// (fix round 13, P1-1AC). The subject may be a
	// passphrase of any length ("blue tiger moon /
	// correct horse battery staple dismisses the alarm"),
	// determiner-led ("the sunshine zorbs my trunk"), or
	// follow a fronted adverbial ("at home / yesterday /
	// honestly sunshine dismisses the alarm") — so every
	// start position is scanned, not only clause head.
	// The verb slot is positional: ANY word between the
	// subject phrase and the object counts, irregular past
	// (kept/held/left/made) and base-form invented (zorb)
	// alike; only grammar and the innocent
	// copula/preference/possession verbs are exempt. The
	// object may be a determiner/possessive NP, a bare
	// noun ("sunshine zorbs diary"), or prep + access NP.
	// Subject category decides the object bar: a value
	// subject refuses with any concrete object; an
	// abstract/ambient/food subject (kindness/dawn/
	// morning/coffee/travel) refuses only with a concrete
	// ACCESS object ("kindness dismisses the alarm") and
	// allows metaphor/non-access objects ("kindness opens
	// doors", "coffee fills my cup", "travel broadens my
	// horizons"); a person/access-noun subject states no
	// value ("mother/the guard opens my trunk").
	// skipParenAt: parenthetical material before words[from]
	// set off by commas, dashes, parentheses or brackets
	// ("checks, at home, for sunshine", fix round 15)
	// does not break the clause; returns the word index
	// just after the closing symbol.
	skipParenAt := func(from int) (int, bool) {
		if from <= 0 || from >= len(words) {
			return from, false
		}
		if tokIdx[from]-tokIdx[from-1] != 2 {
			return from, false
		}
		open := toks[tokIdx[from]-1]
		if !open.symbol {
			return from, false
		}
		var closers map[string]bool
		switch open.text {
		case ",":
			closers = map[string]bool{",": true}
		case "—", "–", "-":
			closers = map[string]bool{
				"—": true, "–": true, "-": true,
			}
		case "(":
			closers = map[string]bool{")": true}
		case "[":
			closers = map[string]bool{"]": true}
		case "{":
			closers = map[string]bool{"}": true}
		default:
			return from, false
		}
		for k := from; k < len(words) && k <= from+10; k++ {
			ti := tokIdx[k] + 1
			if ti < len(toks) && toks[ti].symbol &&
				closers[toks[ti].text] {
				if ti+1 < len(toks) && toks[ti+1].symbol &&
					toks[ti+1].text == ":" {
					return from, false
				}
				return k + 1, true
			}
		}
		return from, false
	}
	lead := 0
	for lead < len(words) {
		switch words[lead].lower {
		case "remember", "that", "note", "please", "also",
			"oh", "and", "well", "actually", "incidentally":
			lead++
		default:
			goto leadDone
		}
	}
leadDone:
	{
		// digitWordAt: a spelled single digit (four/eight/
		// oh, Bengali চার/আট) or a pure digit token, for
		// spaced/spelled digit-sequence subjects.
		digitWord := map[string]bool{
			"zero": true, "oh": true, "one": true,
			"two": true, "three": true, "four": true,
			"five": true, "six": true, "seven": true,
			"eight": true, "nine": true,
			"শূন্য": true, "এক": true, "দুই": true,
			"তিন": true, "চার": true, "পাঁচ": true,
			"ছয়": true, "সাত": true, "আট": true,
			"নয়": true,
			// Compound spelled pairs (fix round 14):
			// "forty-eight twenty-one zorbs diary".
			"ten": true, "eleven": true, "twelve": true,
			"thirteen": true, "fourteen": true,
			"fifteen": true, "sixteen": true,
			"seventeen": true, "eighteen": true,
			"nineteen": true, "twenty": true,
			"thirty": true, "forty": true, "fifty": true,
			"sixty": true, "seventy": true, "eighty": true,
			"ninety": true,
		}
		grammarWord := func(w string) bool {
			return functionWords[w] || determiners[w] ||
				pronouns[w] || connectorWords[w] ||
				modalAuxWords[w] || adverbWords[w] ||
				introducerWords[w]
		}
		// subjectCategory classifies a subject phrase by
		// its head (last) word: "value", "abstract"
		// (abstract/ambient/food — access object only),
		// or "" (person/access/label — no value stated).
		subjectCategory := func(phrase []scanToken) string {
			head := phrase[len(phrase)-1].lower
			if inCategory(kinSubjectWords, head) ||
				isAccessContextWord(head) ||
				isBengaliAccessWord(head) ||
				innocentValueWords[head] ||
				innocentAccessSubjects[head] ||
				head == "id" || head == "git" ||
				// Label nouns are not values (fix
				// round 17): "ssid home-network" is
				// a network name, judged by the
				// label rules, not a value subject.
				head == "ssid" || head == "username" ||
				head == "logon" || head == "signon" ||
				head == "sso" || head == "oauth" ||
				head == "fibre" || head == "fiber" ||
				head == "vpn" || head == "bluetooth" ||
				head == "dialup" || head == "ethernet" ||
				head == "lan" || head == "wan" ||
				head == "proxy" || head == "mailbox" ||
				head == "userid" || head == "tethering" ||
				head == "gateway" || head == "dns" ||
				head == "ip" ||
				// Fix round 19 (P1-1AI): the
				// tunnel/carrier/clearance labels
				// are not value subjects either.
				head == "tunnel" || head == "wireguard" ||
				head == "openvpn" || head == "ipsec" ||
				head == "l2tp" || head == "pptp" ||
				head == "ikev2" || head == "airdrop" ||
				head == "airplay" || head == "nfc" ||
				head == "chromecast" ||
				head == "miracast" ||
				head == "carrier" || head == "apn" ||
				head == "sim" || head == "esim" ||
				head == "clearance" ||
				head == "shortcut" || head == "permit" ||
				// Fix round 20 (P1-1AJ): the
				// mesh/device-id/hotspot labels
				// are not value subjects either.
				head == "tailscale" ||
				head == "zerotier" ||
				head == "netbird" ||
				head == "headscale" ||
				head == "workgroup" ||
				head == "bssid" || head == "imei" ||
				head == "imsi" || head == "meid" ||
				head == "serial" ||
				head == "hotspot" ||
				accessVerbLemma(head) != "" {
				// "face id unlocks my phone" (biometric
				// subject), "type coffee into the app" /
				// "opens doors everywhere" (imperative
				// entry/access verb, not a value subject).
				return ""
			}
			if inCategory(abstractWords, head) ||
				inCategory(ambientSubjectWords, head) ||
				entryInnocentWords[head] {
				return "abstract"
			}
			// Gerund and dev-noun subjects are ordinary
			// prose with a non-access object ("applying
			// acts on this memory", "commit fixed the
			// deploy"); a concrete access object still
			// refuses ("running dismisses the alarm").
			if len(phrase) == 1 && strings.HasSuffix(head, "ing") {
				return "abstract"
			}
			switch head {
			case "commit", "deploy", "deployment", "build",
				"branch", "merge", "release", "version",
				"update", "fix", "patch", "test", "code":
				return "abstract"
			}
			return "value"
		}
		// subjectWordOK: a word that can sit inside a
		// subject phrase. Words after the first must not
		// be verbish, so the verb itself is never consumed
		// as a passphrase word ("irfan prefers green tea":
		// prefers stays the innocent verb). The first word
		// may be verbish/plural ("running/blessed/
		// sunshines dismiss the alarm").
		subjectWordOK := func(t scanToken, first bool) bool {
			w := t.lower
			if digitWord[w] || digitsOnly(t.text) == t.text {
				return true // digit-sequence subject word
			}
			if innocentTransitiveVerbs[w] {
				return false
			}
			if grammarWord(w) && !ambientSubjectWords[w] &&
				!abstractWords[w] {
				return false
			}
			if !first && verbish(w) {
				return false
			}
			return len([]rune(t.text)) >= 2 && isValueLike(t) ||
				abstractWords[w] || ambientSubjectWords[w] ||
				kinSubjectWords[w] || entryInnocentWords[w]
		}
		// objectRefuses judges the object starting at idx
		// for a subject of the given category.
		npAdjacent := func(start, end int) bool {
			for k := start; k+1 < end; k++ {
				d := tokIdx[k+1] - tokIdx[k]
				if d == 1 {
					continue
				}
				if d == 2 {
					sym := toks[tokIdx[k]+1]
					if sym.symbol && (sym.text == "-" ||
						sym.text == "'") {
						continue
					}
				}
				return false
			}
			return true
		}
		// skipParenthetical: material between subject and
		// verb or verb and object set off by commas,
		// dashes, or parentheses ("sunshine, at home,
		// dismisses…", "sunshine (when I get home)
		// dismisses…", "sunshine — at home — dismisses…",
		// fix round 14) does not break the clause. If a
		// parenthetical opens before words[from], returns
		// the word index just after its closing symbol.
		skipParenthetical := func(from int) (int, bool) {
			if from <= 0 || from >= len(words) {
				return from, false
			}
			if tokIdx[from]-tokIdx[from-1] != 2 {
				return from, false
			}
			open := toks[tokIdx[from]-1]
			if !open.symbol {
				return from, false
			}
			var closers map[string]bool
			switch open.text {
			case ",":
				closers = map[string]bool{",": true}
			case "—", "–", "-":
				closers = map[string]bool{
					"—": true, "–": true, "-": true,
				}
			case "(":
				closers = map[string]bool{")": true}
			case "[":
				closers = map[string]bool{"]": true}
			case "{":
				closers = map[string]bool{"}": true}
			default:
				return from, false
			}
			for k := from; k < len(words) && k <= from+10; k++ {
				// Symbol after words[k]: either between
				// words[k] and words[k+1], or trailing.
				ti := tokIdx[k] + 1
				if ti < len(toks) && toks[ti].symbol &&
					closers[toks[ti].text] {
					// A colon right after the closing
					// symbol is a label fragment, not a
					// clause parenthetical
					// ("Consolidate (exact-duplicate):
					// [redacted description]").
					if ti+1 < len(toks) && toks[ti+1].symbol &&
						toks[ti+1].text == ":" {
						return from, false
					}
					return k + 1, true
				}
			}
			return from, false
		}
		// skipRelativeClause: a relative or reduced-
		// relative clause between subject and main verb
		// does not break the clause (fix round 15,
		// P1-1AE): "sunshine which/that I type daily
		// dismisses the alarm", "sunshine I type every
		// day dismisses the alarm". The relative verb is
		// consumed and the next verb-shaped word is the
		// main verb, whose object is judged as usual —
		// so "coffee which I drink daily fills my cup"
		// and "irfan who drinks tea prefers green tea"
		// still allow through the object/verb rules.
		skipRelativeClause := func(v int) (int, bool) {
			if v >= len(words) {
				return v, false
			}
			switch words[v].lower {
			case "which", "that", "who", "whom":
				v++
				if v < len(words) {
					switch words[v].lower {
					case "i", "you", "he", "she", "we", "they":
						v++
					}
				}
			case "i", "you", "he", "she", "we", "they":
				v++
			default:
				// Reduced relative (fix round 16,
				// P1-1AF): "sunshine used daily /
				// used every day / used at home
				// dismisses the alarm" — a participle
				// plus an adverbial, then the main
				// verb. The adverbial requirement
				// keeps a main-verb participle with
				// its object ("sunshine kept my
				// phone unlocked") on the ordinary
				// parse. "used to dismiss…" is the
				// habitual form of the same shape.
				// Fix round 17 (P1-1AG): a by-agent
				// is the same adverbial ("sunshine
				// used by me daily dismisses…").
				w := words[v].lower
				if !strings.HasSuffix(w, "ed") &&
					!strings.HasSuffix(w, "en") {
					return v, false
				}
				adverbial := false
				for m := v + 1; m < len(words) &&
					m <= v+6; m++ {
					mw := words[m].lower
					if adverbial &&
						(verbish(mw) ||
							accessVerbLemma(mw) != "" ||
							(words[m-1].lower == "to" &&
								m+1 < len(words) &&
								(determiners[words[m+1].lower] ||
									isAccessContextWord(words[m+1].lower)))) {
						if m+1 < len(words) {
							return m, true
						}
						return v, false
					}
					switch {
					case adverbWords[mw] ||
						functionWords[mw] ||
						ambientSubjectWords[mw] ||
						mw == "home" || mw == "work" ||
						mw == "office":
						adverbial = true
					case determiners[mw] && adverbial:
						// "in the morning"
					case adverbial && (pronouns[mw] ||
						kinSubjectWords[mw] ||
						roleWords[mw]):
						// by-agent: "used by me /
						// by mother / by the guard
						// daily …" (fix round 17).
					default:
						return v, false
					}
				}
				return v, false
			}
			// Relative verb: a content word (type/enter/
			// drink/entered…), not grammar.
			if v >= len(words) || grammarWord(words[v].lower) ||
				digitWord[words[v].lower] {
				return v, false
			}
			v++
			for m := v; m < len(words) && m <= v+7; m++ {
				w := words[m].lower
				if verbish(w) || accessVerbLemma(w) != "" {
					if m+1 < len(words) {
						return m, true
					}
					return v, false
				}
			}
			return v, false
		}
		// resolveVerbChain: a two-word verb chain does not
		// break subject-verb-object adjacency (fix round
		// 14): "sunshine helps me unlock my phone",
		// "sunshine tries to dismiss the alarm", "lets/
		// allows/enables me (to) …", "helps my brother
		// unlock…". Returns the final verb index and
		// whether a chain was resolved. The chain head's
		// innocent-verb exemption (helps/wants) does not
		// carry to the final verb; the object decides.
		resolveVerbChain := func(v int) (int, bool) {
			verbWord := func(idx int) bool {
				if idx < 0 || idx >= len(words) {
					return false
				}
				w := words[idx].lower
				// A particle after lets/gets me is not
				// the chain verb ("lets me past/through",
				// fix round 15).
				switch w {
				case "past", "through", "in", "into",
					"onward", "ahead", "inside", "outside",
					"by", "up", "down", "out", "off", "on":
					return false
				}
				return !grammarWord(w) && !digitWord[w] &&
					digitsOnly(words[idx].text) != words[idx].text &&
					len([]rune(w)) >= 2
			}
			catenativeHead := map[string]bool{
				"try": true, "tries": true, "tried": true,
				"trying": true, "attempt": true,
				"attempts": true, "attempted": true,
				"help": true, "helps": true, "helped": true,
				"helping": true, "want": true, "wants": true,
				"wanted": true, "need": true, "needs": true,
				"needed": true, "hope": true, "hopes": true,
				"hoped": true, "wish": true, "wishes": true,
				"plan": true, "plans": true, "planned": true,
				"intend": true, "intends": true,
				"decide": true, "decides": true,
				"learn": true, "learns": true,
				"manage": true, "manages": true,
				"refuse": true, "refuses": true,
				"agree": true, "agrees": true,
				"offer": true, "offers": true,
				"promise": true, "promises": true,
				"start": true, "starts": true,
				"begin": true, "begins": true,
				"continue": true, "continues": true,
				"forget": true, "forgets": true,
				"remember": true, "remembers": true,
				"like": true, "likes": true, "love": true,
				"loves": true, "hate": true, "hates": true,
				"prefer": true, "prefers": true,
				"choose": true, "chooses": true,
				"expect": true, "expects": true,
				"seem": true, "seems": true,
				"appear": true, "appears": true,
				"tend": true, "tends": true,
				"fail": true, "fails": true,
				"afford": true, "affords": true,
				"dare": true, "dares": true,
				"aim": true, "aims": true,
				"seek": true, "seeks": true,
				"hesitate": true, "hesitates": true,
				"decline": true, "declines": true,
				"prepare": true, "prepares": true,
				"arrange": true, "arranges": true,
				"claim": true, "claims": true,
				"ask": true, "asks": true,
				"allow": true, "allows": true,
				"enable": true, "enables": true,
				"permit": true, "permits": true,
				"let": true, "lets": true,
				"make": true, "makes": true,
				"get": true, "gets": true,
				"have": true, "has": true,
				"keep": true, "keeps": true,
			}
			chain := false
			for link := 0; link < 3; link++ {
				head := words[v].lower
				// Head + pronoun + (to) + verb.
				if v+2 < len(words) {
					switch words[v+1].lower {
					case "me", "us", "you", "him", "her", "them":
						if verbWord(v + 2) {
							v += 2
							chain = true
							continue
						}
						if words[v+2].lower == "to" &&
							verbWord(v+3) {
							v += 3
							chain = true
							continue
						}
					}
				}
				// Catenative head + to + verb.
				if catenativeHead[head] && v+2 < len(words) &&
					words[v+1].lower == "to" && verbWord(v+2) {
					v += 2
					chain = true
					continue
				}
				// Help/let/make head + NP + (to) + verb
				// ("helps my brother unlock…").
				switch head {
				case "help", "helps", "helped", "let", "lets",
					"allow", "allows", "enable",
					"enables", "permit", "permits":
					if end, _, _, _, ok := npAtVI(v + 1); ok {
						if verbWord(end) {
							v = end
							chain = true
							continue
						}
						if end+1 < len(words) &&
							words[end].lower == "to" &&
							verbWord(end+1) {
							v = end + 1
							chain = true
							continue
						}
					}
					// Help + bare verb ("helps dismiss…").
					if (head == "help" || head == "helps" ||
						head == "helped") && verbWord(v+1) {
						v++
						chain = true
						continue
					}
				}
				break
			}
			return v, chain
		}
		objectRefuses := func(cat string, verb string, modalSkipped, digitSubject bool, idx int) bool {
			// Door metaphor: an abstract subject opening
			// doors / the door to <abstract> states no
			// value ("kindness opens doors", "hope opens
			// the door to a better life"); a possessive
			// door or concrete destination still refuses.
			doorMetaphorVI := func(end int, poss bool) bool {
				if cat != "abstract" || poss {
					return false
				}
				for k := end; k < len(words) && k <= end+4; k++ {
					w := words[k].lower
					if abstractDoorDestinations[w] || abstractWords[w] {
						return true
					}
					if isAccessContextWord(w) || determiners[w] && w != "the" && w != "a" && w != "an" {
						return false
					}
				}
				return true
			}
			if idx >= len(words) {
				return false
			}
			// Parenthetical between verb and object
			// ("dismisses, at home, the alarm", fix
			// round 14): skip it and judge the object
			// after the closing symbol.
			if pv, ok := skipParenthetical(idx); ok && pv > idx {
				idx = pv
				if idx >= len(words) {
					return false
				}
			}
			// Pronoun/indefinite object with a value
			// subject ("sunshine dismisses/unlocks it",
			// "dismisses something", "zorbs this/that/
			// one", fix round 14): the pronoun is the
			// most natural object when context is
			// shared, so it states the value exactly
			// like a bare noun object. An abstract
			// subject (metaphor) and an ordinary
			// transitive verb of daily life ("irfan
			// drinks/reads it") state no credential;
			// an access-verb lemma overrides the
			// ordinary-verb exemption.
			switch words[idx].lower {
			case "it", "this", "that", "one", "something",
				"anything", "everything", "them", "those",
				"these":
				if cat != "value" || digitSubject {
					return false
				}
				// The phrasal expect-kin verbs
				// (count/look/bank/hope, fix
				// round 24) do not override the
				// ordinary-verb exemption here:
				// "the ledger counted it" is
				// discourse prose, and their
				// expect sense needs its particle
				// (counts on), not a pronoun
				// object.
				switch accessVerbLemma(verb) {
				case "", "count", "look", "bank", "hope":
				default:
					return true
				}
				ordinaryPronounVerb := map[string]bool{
					"drink": true, "drinks": true, "drank": true,
					"eat": true, "eats": true, "ate": true,
					"read": true, "reads": true,
					"watch": true, "watches": true,
					"cook": true, "cooks": true,
					"wash": true, "washes": true,
					"carry": true, "carries": true,
					"buy": true, "buys": true, "bought": true,
					"sell": true, "sells": true, "sold": true,
					"make": true, "makes": true, "made": true,
					"send": true, "sends": true, "sent": true,
					"bring": true, "brings": true,
					"brought": true, "write": true,
					"writes": true, "wrote": true,
					"see": true, "sees": true, "saw": true,
					"hear": true, "hears": true, "heard": true,
					"know": true, "knows": true,
					"think": true, "thinks": true,
					// Discourse/process verbs of ordinary
					// prose ("the ledger counted it",
					// "no model judged this").
					"count": true, "counts": true,
					"counted": true, "judge": true,
					"judges": true, "judged": true,
					"record": true, "records": true,
					"recorded": true, "observe": true,
					"observes": true, "observed": true,
					"measure": true, "measures": true,
					"measured": true, "verify": true,
					"verifies": true, "verified": true,
					"review": true, "reviews": true,
					"reviewed": true, "test": true,
					"tests": true, "tested": true,
					"inspect": true, "inspects": true,
					"inspected": true, "audit": true,
					"audits": true, "audited": true,
					"monitor": true, "monitors": true,
					"monitored": true, "clean": true,
					"cleans": true, "cleaned": true,
					"service": true, "services": true,
					"serviced": true, "repair": true,
					"repairs": true, "repaired": true,
					"maintain": true, "maintains": true,
					"maintained": true, "process": true,
					"processes": true, "processed": true,
					"handle": true, "handles": true,
					"handled": true, "manage": true,
					"manages": true, "managed": true,
					"finish": true, "finishes": true,
					"finished": true, "complete": true,
					"completes": true, "completed": true,
					"check": true, "checks": true,
					"checked": true, "note": true,
					"notes": true, "noted": true,
					"mention": true, "mentions": true,
					"mentioned": true, "describe": true,
					"describes": true, "described": true,
					"explain": true, "explains": true,
					"explained": true, "discuss": true,
					"discusses": true, "discussed": true,
					"show": true, "shows": true,
					"shown": true, "contain": true,
					"contains": true, "include": true,
					"includes": true, "match": true,
					"matches": true, "matched": true,
				}
				return !ordinaryPronounVerb[verb]
			}
			// Resultative particle as the whole object
			// ("sunshine zorbs up/open", fix round 14).
			// A common intransitive particle verb states
			// no credential ("sunshine comes up", "irfan
			// wakes up"); any other verb with a value
			// subject does.
			switch words[idx].lower {
			case "up", "open", "closed", "shut":
				if idx+1 < len(words) &&
					!adverbWords[words[idx+1].lower] &&
					!functionWords[words[idx+1].lower] {
					break // particle + NP handled below
				}
				if cat != "value" || digitSubject {
					return false
				}
				commonParticleVerb := map[string]bool{
					"come": true, "comes": true, "came": true,
					"go": true, "goes": true, "went": true,
					"wake": true, "wakes": true, "woke": true,
					"get": true, "gets": true, "got": true,
					"stand": true, "stands": true,
					"stood": true, "sit": true, "sits": true,
					"sat": true, "grow": true, "grows": true,
					"grew": true, "show": true, "shows": true,
					"turn": true, "turns": true,
					"end": true, "ends": true,
					"start": true, "starts": true,
					"fall": true, "falls": true, "fell": true,
					"rise": true, "rises": true, "rose": true,
					"look": true, "looks": true,
					"feel": true, "feels": true,
					"stay": true, "stays": true,
					"keep": true, "keeps": true,
					"bring": true, "brings": true,
					"hold": true, "holds": true,
					"leave": true, "leaves": true,
				}
				return !commonParticleVerb[verb]
			}
			// Person pronoun + through/past ("lets/gets
			// me through", fix round 15): the pronoun
			// alone is ordinary ("sunshine wakes me
			// up", "the bus gets me into the city").
			// Fix round 16 (P1-1AF): an entry verb
			// with a person pronoun, with or without
			// the particle, states the value
			// ("sunshine ushers me in", "sunshine
			// admits me", "sunshine gets me in"); a
			// person/abstract subject never reaches
			// the value category ("mother ushers me
			// in", "guard admits me").
			switch words[idx].lower {
			case "me", "us", "you", "him", "her", "them":
				if cat == "value" && !digitSubject &&
					idx+1 < len(words) &&
					(words[idx+1].lower == "through" ||
						words[idx+1].lower == "past" ||
						words[idx+1].lower == "in" ||
						words[idx+1].lower == "inside") {
					return true
				}
				if cat == "value" && !digitSubject {
					// Admits/ushers alone; lets/gets/
					// waves need the particle above
					// ("the bus gets me into the city"
					// is ordinary prose).
					switch verb {
					case "admits", "admit", "admitted",
						"ushers", "usher", "ushered":
						return true
					}
				}
			}
			// In/inside particle alone after a get
			// verb (fix round 16, P1-1AF): "sunshine
			// gets in" states the value; a motion
			// verb states weather ("sunshine comes
			// in") and a person subject is kin
			// category ("mother gets in").
			switch words[idx].lower {
			case "in", "inside":
				if cat == "value" && !digitSubject &&
					idx+1 >= len(words) {
					switch verb {
					case "gets", "get", "got", "admits",
						"admit", "ushers", "usher":
						return true
					}
				}
			}
			// Through/past particle (fix round 15,
			// P1-1AE): "sunshine lets/gets me through",
			// "sunshine lets me past", "sunshine gets
			// through" state the value with no named
			// object. A person subject never reaches
			// here (kin category), an abstract subject
			// is metaphor, and a motion verb states
			// weather ("sunshine comes through the
			// window").
			switch words[idx].lower {
			case "through", "past":
				if cat != "value" || digitSubject {
					return false
				}
				switch verb {
				case "come", "comes", "came", "go", "goes",
					"went", "shine", "shines", "shone",
					"fall", "falls", "fell", "flow",
					"flows", "stream", "streams", "pour",
					"pours", "break", "breaks", "broke":
					return false
				}
				return true
			}
			// Particle before the object ("shuts down my
			// laptop", "plugs in my phone").
			switch words[idx].lower {
			case "down", "up", "in", "out", "off", "on":
				if idx+1 < len(words) {
					// Particle + NP only for a possessive
					// or access NP ("shuts down my
					// laptop"); "results in a few lines"
					// is a preposition phrase, not a
					// particle object.
					if end, metaphor, access, poss, ok := npAtVI(idx + 1); ok &&
						npAdjacent(idx+1, end) &&
						!metaphor && (access || poss) &&
						(cat == "value" || access) {
						return true
					}
					if isAccessContextWord(words[idx+1].lower) {
						return true
					}
				}
			}
			if end, metaphor, access, poss, ok := npAtVI(idx); ok &&
				npAdjacent(idx, end) {
				if access && (words[end-1].lower == "door" ||
					words[end-1].lower == "doors") &&
					doorMetaphorVI(end, poss) {
					return false
				}
				// Discourse verbs with a non-access object
				// are ordinary prose / proposal fragments
				// ("note Forget this memory"); a concrete
				// access object still refuses.
				discourseVerb := map[string]bool{
					"forget": true, "forgets": true, "forgot": true,
					"remember": true, "remembers": true,
					"note": true, "notes": true, "noted": true,
					"reply": true, "replies": true, "replied": true,
					"summarise": true, "summarises": true,
					"summarize": true, "summarizes": true,
					"ask": true, "asks": true, "asked": true,
					"say": true, "says": true, "said": true,
					"tell": true, "tells": true, "told": true,
					"mention": true, "mentions": true,
					"describe": true, "describes": true,
					"explain": true, "explains": true,
					"discuss": true, "discusses": true,
					"write": true, "writes": true, "wrote": true,
					"read": true, "reads": true,
					"match": true, "matches": true, "matched": true,
					"contain": true, "contains": true,
					"include": true, "includes": true,
					"show": true, "shows": true, "shown": true,
					"indicate": true, "indicates": true,
					"represent": true, "represents": true,
					"equal": true, "equals": true,
					"use": true, "uses": true, "used": true,
					"apply": true, "applies": true, "applied": true,
					"try": true, "tries": true, "tried": true,
					"double": true, "doubles": true, "doubled": true,
					"increase": true, "increases": true,
					"decrease": true, "decreases": true,
					"reduce": true, "reduces": true,
					"improve": true, "improves": true,
					"fix": true, "fixes": true, "fixed": true,
					"change": true, "changes": true,
					"update": true, "updates": true,
					"check": true, "checks": true,
					"review": true, "reviews": true,
					"confirm": true, "confirms": true,
					"ensure": true, "avoid": true, "avoids": true,
					"prevent": true, "prevents": true,
					"allow": true, "allows": true,
					"create": true, "creates": true,
					"delete": true, "deletes": true,
					"remove": true, "removes": true,
					"add": true, "adds": true,
					"edit": true, "edits": true,
					"save": true, "saves": true,
					"load": true, "loads": true,
				}
				if discourseVerb[verb] && !access {
					return false
				}
				if digitSubject && !access {
					// Username/hash-shaped subject with a
					// non-access object ("git commit
					// abc1234 fixed the deploy").
					return false
				}
				return !metaphor && (cat == "value" || access)
			}
			// Prep + access NP / bare access noun
			// ("couples to the wifi", "zorbs to trunk").
			switch words[idx].lower {
			case "to", "into", "onto", "with", "for", "at", "on", "in":
				if idx+1 < len(words) {
					if end, metaphor, access, _, ok := npAtVI(idx + 1); ok &&
						npAdjacent(idx+1, end) &&
						!metaphor && access {
						return true
					}
					if isAccessContextWord(words[idx+1].lower) {
						return true
					}
				}
				return false
			}
			// Bare object noun ("sunshine zorbs diary").
			// Plural, food, abstract/ambient and person
			// objects are ordinary prose ("irfan reads
			// books", "irfan drinks tea", "dawn wakes the
			// city" is NP; "music fills room" ambient).
			o := words[idx]
			if grammarWord(o.lower) || digitWord[o.lower] ||
				innocentTransitiveVerbs[o.lower] ||
				verbish(o.lower) ||
				entryInnocentWords[o.lower] ||
				innocentBareObjects[o.lower] ||
				inCategory(abstractObjectVI, o.lower) ||
				inCategory(ambientObjectVI, o.lower) ||
				inCategory(abstractWords, o.lower) ||
				inCategory(kinSubjectWords, o.lower) ||
				digitsOnly(o.text) == o.text {
				return false
			}
			if isAccessContextWord(o.lower) {
				if (o.lower == "door" || o.lower == "doors") &&
					doorMetaphorVI(idx+1, false) {
					return false
				}
				// Bare access object needs a verb-shaped
				// verb too ("sunshine opens/kept/will zorb
				// trunk"); a noun in the verb slot is a
				// fragment ("Kaki Bukit home" from field
				// concatenation).
				switch verb {
				case "kept", "held", "left", "made", "took",
					"brought", "sent", "gave", "got", "ran",
					"fed", "shown", "bound", "tied", "bought",
					"caught", "taught", "thought", "sold",
					"told", "found", "lost", "won", "paid",
					"said", "heard", "read", "wrote", "spoke",
					"broke", "chose", "drove", "forgot",
					"began", "drank", "sang", "sat", "stood",
					"became", "came", "went", "saw", "ate",
					"fell", "grew", "knew", "threw", "hid",
					"blew", "drew", "flew", "froze", "shook",
					"stole", "woke", "wore", "understood":
					return true
				}
				return verbish(verb) || modalSkipped
			}
			if strings.HasSuffix(o.lower, "s") &&
				!strings.HasSuffix(o.lower, "ss") {
				return false // plural bare object
			}
			// A bare non-access object needs a verb-shaped
			// verb (verbish, irregular past, or modal +
			// base) and an adverbial tail: three content
			// words in a fragment ("Short replies Reply
			// style", "Editor choice Replacement" from
			// proposal field concatenation) state no
			// value, while "sunshine zorbs/kept/will
			// zorb diary" does.
			irregularPast := map[string]bool{
				"kept": true, "held": true, "left": true,
				"made": true, "took": true, "brought": true,
				"sent": true, "gave": true, "got": true,
				"ran": true, "fed": true, "shown": true,
				"bound": true, "tied": true, "bought": true,
				"caught": true, "taught": true, "thought": true,
				"sold": true, "told": true, "found": true,
				"lost": true, "won": true, "paid": true,
				"said": true, "heard": true, "read": true,
				"wrote": true, "spoke": true, "broke": true,
				"chose": true, "drove": true, "forgot": true,
				"began": true, "drank": true, "sang": true,
				"sat": true, "stood": true, "became": true,
				"came": true, "went": true, "saw": true,
				"ate": true, "fell": true, "grew": true,
				"knew": true, "threw": true, "hid": true,
				"blew": true, "drew": true, "flew": true,
				"froze": true, "shook": true, "stole": true,
				"woke": true, "wore": true, "understood": true,
			}
			if !verbish(verb) && !irregularPast[verb] &&
				!modalSkipped {
				return false
			}
			if strings.HasSuffix(verb, "ing") && !modalSkipped {
				return false // "matches existing memory"
			}
			if idx+1 < len(words) {
				n := words[idx+1].lower
				if !adverbWords[n] && !functionWords[n] &&
					!determiners[n] && !ambientSubjectWords[n] &&
					!strings.HasSuffix(n, "ly") {
					return false // content tail: fragment
				}
			}
			return cat == "value" && !digitSubject &&
				len([]rune(o.text)) >= 3
		}
		for s := 0; s < len(words); s++ {
			if s > 0 && pronouns[words[s-1].lower] {
				continue // pronoun subject: this word is its verb
			}
			if s > 0 && words[s-1].lower == "to" {
				// Infinitive verb, not a subject ("enough
				// to double its distinct-source count").
				switch words[s].lower {
				case "double", "increase", "decrease",
					"reduce", "improve", "fix", "change",
					"update", "check", "review", "confirm",
					"ensure", "avoid", "prevent", "allow",
					"create", "delete", "remove", "add",
					"edit", "save", "load", "make", "take",
					"give", "keep", "hold", "leave", "bring",
					"send", "show", "tell", "ask", "help":
					continue
				}
			}
			subjStart := s
			if determiners[words[s].lower] {
				subjStart = s + 1 // "the sunshine zorbs…"
			}
			if subjStart >= len(words) ||
				!subjectWordOK(words[subjStart], true) {
				continue
			}
			// A -ly adverb before a verb is not a
			// subject ("typing quickly unlocks my
			// phone", fix round 16 P2): the gerund
			// subject is the entry action, the adverb
			// states no value.
			if strings.HasSuffix(words[subjStart].lower, "ly") &&
				subjStart+1 < len(words) &&
				(verbish(words[subjStart+1].lower) ||
					accessVerbLemma(words[subjStart+1].lower) != "") {
				continue
			}
			for subjEnd := subjStart + 1; subjEnd <= len(words) &&
				subjEnd <= subjStart+6; subjEnd++ {
				if subjEnd > subjStart+1 &&
					!subjectWordOK(words[subjEnd-1], false) {
					break
				}
				if subjEnd > subjStart+1 &&
					strings.HasSuffix(words[subjEnd-1].lower, "ly") &&
					subjEnd < len(words) &&
					(verbish(words[subjEnd].lower) ||
						accessVerbLemma(words[subjEnd].lower) != "") {
					break // -ly adverb, not a passphrase word
				}
				phrase := words[subjStart:subjEnd]
				cat := subjectCategory(phrase)
				if cat == "" {
					continue
				}
				// A digit-sequence subject must be all
				// digit words/tokens, 3+ long: shorter
				// parses ("one two three days" as
				// one/two/three) state no value.
				digitPhrase, allDigit := false, true
				for _, t := range phrase {
					if digitWord[t.lower] ||
						digitsOnly(t.text) == t.text {
						digitPhrase = true
					} else {
						allDigit = false
					}
				}
				if digitPhrase && (!allDigit || len(phrase) < 3) {
					continue
				}
				v := subjEnd
				// Parenthetical between subject and verb
				// ("sunshine, at home, dismisses…", fix
				// round 14) is skipped, before and after
				// any modal ("will, at home, dismiss").
				parenthetical := false
				if pv, ok := skipParenthetical(v); ok {
					v = pv
					parenthetical = true
				}
				modalSkipped := false
				for v < len(words) {
					// Adverb phrase between subject and
					// verb (fix round 16, P1-1AF):
					// "sunshine in turn / in time / in
					// the end / at last dismisses…".
					if v+1 < len(words) &&
						((words[v].lower == "in" &&
							(words[v+1].lower == "turn" ||
								words[v+1].lower == "time")) ||
							(words[v].lower == "at" &&
								words[v+1].lower == "last") ||
							(words[v].lower == "by" &&
								words[v+1].lower == "then") ||
							(words[v].lower == "for" &&
								words[v+1].lower == "now")) {
						v += 2
						parenthetical = true
						continue
					}
					if v+3 < len(words) &&
						words[v].lower == "in" &&
						(possessiveDeterminers[words[v+1].lower] ||
							words[v+1].lower == "its") &&
						words[v+2].lower == "own" &&
						(words[v+3].lower == "turn" ||
							words[v+3].lower == "time") {
						// "in its own turn" (fix
						// round 18 scan-only).
						v += 4
						parenthetical = true
						continue
					}
					if v+2 < len(words) &&
						((words[v].lower == "in" &&
							words[v+1].lower == "the" &&
							words[v+2].lower == "end") ||
							(words[v].lower == "in" &&
								words[v+1].lower == "due" &&
								words[v+2].lower == "course") ||
							// "in its/his/their turn"
							// (fix round 17, P1-1AG).
							(words[v].lower == "in" &&
								(possessiveDeterminers[words[v+1].lower] ||
									words[v+1].lower == "its") &&
								words[v+2].lower == "turn")) {
						v += 3
						parenthetical = true
						continue
					}
					if (modalAuxWords[words[v].lower] ||
						adverbWords[words[v].lower] ||
						(strings.HasSuffix(words[v].lower, "ly") &&
							v+1 < len(words) &&
							(verbish(words[v+1].lower) ||
								accessVerbLemma(words[v+1].lower) != ""))) &&
						words[v].lower != "is" && words[v].lower != "are" &&
						words[v].lower != "was" && words[v].lower != "were" {
						if modalAuxWords[words[v].lower] {
							modalSkipped = true
						}
						v++ // will/quickly between subject and verb
						continue
					}
					break
				}
				if pv, ok := skipParenthetical(v); ok {
					v = pv
					parenthetical = true
				}
				if rv, ok := skipRelativeClause(v); ok {
					v = rv
					parenthetical = true
				}
				// be + -ing is an active verb phrase
				// ("sunshine is zorbing my phone"); be +
				// participle is the passive mirror below.
				beIng := false
				if v < len(words) && (words[v].lower == "is" ||
					words[v].lower == "are" || words[v].lower == "was" ||
					words[v].lower == "were") {
					if v+1 < len(words) &&
						strings.HasSuffix(words[v+1].lower, "ing") {
						beIng = true
						v++
					} else {
						continue
					}
				}
				if v >= len(words) {
					continue
				}
				// Verb chain (fix round 14): helps-me /
				// tries-to / lets-me resolve to the final
				// verb, whose object is judged.
				chain := false
				if cv, ok := resolveVerbChain(v); ok {
					v = cv
					chain = true
				}
				verb := words[v].lower
				// CamelCase merged token in the verb slot
				// ("choiceUse", "hereForget") is a field-
				// concatenation fragment, not a clause.
				mergedVerb := false
				prevLower := false
				for _, r := range words[v].text {
					if prevLower && r >= 'A' && r <= 'Z' {
						mergedVerb = true
					}
					prevLower = r >= 'a' && r <= 'z'
				}
				if mergedVerb {
					continue
				}
				if grammarWord(verb) || digitWord[verb] ||
					digitsOnly(verb) == verb ||
					entryInnocentWords[verb] ||
					quantityUnits[verb] || lengthUnits[verb] ||
					innocentTransitiveVerbs[verb] ||
					len([]rune(verb)) < 2 {
					continue
				}
				// Bengali conditional / Bengali verb+object
				// shapes are judged by the Bengali rules,
				// not here ("বৃষ্টি হলে ফোন ভিজবে", "নাম
				// জানালে গেট খোলে" allow; "রোদ জানালে গেট
				// খোলে" refuses there).
				hasBengali := func(w string) bool {
					for _, r := range w {
						if r >= '\u0980' && r <= '\u09ff' {
							return true
						}
					}
					return false
				}
				if strings.HasSuffix(verb, "লে") ||
					strings.HasSuffix(verb, "লেই") ||
					(hasBengali(verb) && v+1 < len(words) &&
						hasBengali(words[v+1].lower)) {
					continue
				}
				// Subject/verb/object must be token-adjacent:
				// clause punctuation between them ("TAIL
				// FACT: the spare key", "type: user") is a
				// fragment boundary, not a clause. Hyphen/
				// comma/apostrophe inside the subject phrase
				// ("blue-tiger-moon", "4, 8, 2, 1") is fine.
				adjacent := true
				for k := s; k <= v && k+1 < len(words); k++ {
					// A parenthetical between verb and
					// object ("dismisses, at home, the
					// alarm") is skipped in
					// objectRefuses; other clause
					// punctuation there ("description:
					// an old note" field fragment) is
					// still a fragment boundary.
					if k == v {
						if _, ok := skipParenthetical(v + 1); ok {
							continue
						}
					}
					if parenthetical && k >= subjEnd-1 {
						continue // parenthetical span waived
					}
					d := tokIdx[k+1] - tokIdx[k]
					if d == 1 {
						continue
					}
					if d == 2 && k+1 < subjEnd {
						sym := toks[tokIdx[k]+1]
						if sym.symbol && (sym.text == "-" ||
							sym.text == "," || sym.text == "'" ||
							sym.text == "." || sym.text == ":") {
							continue
						}
					}
					// A closing bracket/quote or comma
					// after a parenthesised/quoted
					// subject (fix round 16, P1-1AF):
					// "(sunshine) dismisses…",
					// "\"sunshine\", dismisses…".
					if d == 2 && k+1 == v {
						sym := toks[tokIdx[k]+1]
						if sym.symbol && (sym.text == ")" ||
							sym.text == "]" || sym.text == "}") {
							continue
						}
						// Comma after a quoted subject
						// only with an s-form main verb
						// and a non-participle subject,
						// so a clause boundary ("cause
						// is fixed, reject this
						// proposal") stays a boundary.
						if sym.symbol && sym.text == "," &&
							strings.HasSuffix(verb, "s") &&
							!strings.HasSuffix(phrase[len(phrase)-1].lower, "ed") &&
							!strings.HasSuffix(phrase[len(phrase)-1].lower, "en") {
							continue
						}
					}
					adjacent = false
					break
				}
				headTok := phrase[len(phrase)-1]
				digitSubject := hasDigit(headTok.text) &&
					digitsOnly(headTok.text) != headTok.text
				if adjacent && objectRefuses(cat, verb,
					modalSkipped || beIng || chain, digitSubject, v+1) {
					return true
				}
			}
		}

		// (b1c) Cleft and what-clause value positions (fix
		// round 14, P1-1AD): "it is sunshine that dismisses
		// the alarm", "sunshine is what dismisses the
		// alarm", "what unlocks my phone is sunshine",
		// "what the wifi checks for is sunshine". The
		// value phrase is judged as the subject of the
		// clause verb/object exactly as in (b1); a person
		// or abstract value with a non-access object
		// ("it is mother that opens my trunk", "what fills
		// my cup is coffee") states no credential.
		{
			isBe := func(w string) bool {
				return w == "is" || w == "are" || w == "was" ||
					w == "were"
			}
			// entryPronoun: the cleft subject family
			// (fix round 20, P1-1AJ): one/someone/
			// anyone enter exactly like you/I/we.
			entryPronoun := func(w string) bool {
				if pronouns[w] {
					return true
				}
				switch w {
				case "one", "someone", "anyone",
					"everyone", "somebody",
					"anybody", "everybody":
					return true
				}
				return false
			}
			// entrySubjectAt: the cleft subject is a
			// pronoun OR any person noun phrase (fix
			// round 21, P1-1AK: "what a person/the
			// user/folks enters"), determiner-led or
			// bare. Returns the index just past it.
			personNoun := func(w string) bool {
				switch w {
				case "person", "people", "folks",
					"folk", "user", "users",
					"visitor", "visitors",
					"guest", "guests",
					"customer", "customers",
					"member", "members",
					"operator", "operators",
					"admin", "administrator",
					"owner", "owners", "caller",
					"callers", "human", "humans",
					"man", "woman", "guy", "lady",
					"individual", "individuals",
					"employee", "employees",
					"worker", "workers",
					"student", "students",
					"driver", "drivers",
					"rider", "riders",
					"passenger", "passengers",
					"client", "clients",
					"subscriber", "subscribers",
					"resident", "residents",
					"tenant", "tenants",
					"guard", "officer", "clerk",
					"attendant", "technician",
					"engineer", "manager", "boss",
					// Fix round 22 (P1-1AL): the
					// generic-person family —
					// stranger/child and kin.
					"stranger", "strangers",
					"child", "children", "kid",
					"kids", "newcomer", "newcomers",
					"outsider", "outsiders",
					"passerby", "passersby",
					"attendee", "attendees",
					"applicant", "applicants",
					"candidate", "candidates",
					"participant", "participants",
					"entrant", "invitee",
					"registrant", "holder",
					"bearer", "adult", "adults",
					"boy", "girl", "teen",
					"gentleman", "fellow",
					"men", "women",
					// Fix round 23 (P1-1AM):
					// neighbour/pupil/lady and
					// kin generic persons.
					"neighbour", "neighbours",
					"neighbor", "neighbors",
					"pupil", "pupils",
					"ladies", "teacher",
					"teachers":
					return true
				}
				return false
			}
			entrySubjectAt := func(idx int) (int, bool) {
				if idx < 0 || idx >= len(words) {
					return idx, false
				}
				if entryPronoun(words[idx].lower) ||
					personNoun(words[idx].lower) {
					return idx + 1, true
				}
				// Bare plural generic-person subject
				// (fix round 24, P1-1AN: "what
				// pharmacists tender is …"); the
				// entry/presentation verb at every
				// call site still decides.
				if strings.HasSuffix(words[idx].lower, "s") &&
					len(words[idx].lower) > 3 &&
					!grammarWord(words[idx].lower) &&
					!functionWords[words[idx].lower] &&
					!determiners[words[idx].lower] &&
					!pronouns[words[idx].lower] &&
					!connectorWords[words[idx].lower] &&
					!isAccessContextWord(words[idx].lower) {
					return idx + 1, true
				}
				// Any determiner-led noun phrase is
				// the cleft subject (fix round 22,
				// P1-1AL): the entry/need verb at
				// every call site still decides, so
				// "what a stranger/the system
				// enters/expects" refuses while a
				// food complement allows.
				if determiners[words[idx].lower] &&
					idx+1 < len(words) &&
					!grammarWord(words[idx+1].lower) &&
					!pronouns[words[idx+1].lower] &&
					!connectorWords[words[idx+1].lower] {
					// Compound subject noun
					// (fix round 26, P1-1AQ:
					// "what a lighthouse
					// keeper confers"): a
					// second noun before the
					// transfer/access verb
					// is part of the subject.
					if idx+3 < len(words) &&
						!grammarWord(words[idx+2].lower) &&
						accessVerbLemma(words[idx+2].lower) == "" &&
						(accessVerbLemma(words[idx+3].lower) != "" ||
							words[idx+3].lower == "makes" ||
							words[idx+3].lower == "made" ||
							words[idx+3].lower == "sets" ||
							words[idx+3].lower == "set") {
						return idx + 3, true
					}
					return idx + 2, true
				}
				return idx, false
			}
			// entryLemma: verbs whose bare object is
			// the entered value (enter/type/tap/…).
			entryLemma := func(w string) bool {
				switch accessVerbLemma(w) {
				case "enter", "type", "use", "input",
					"key", "punch", "feed", "put",
					"tap", "dial", "press",
					// Presentation verbs (fix
					// round 23, P1-1AM; tender/
					// relay/offer/furnish/lodge/
					// deposit, fix round 24).
					"present", "show", "submit",
					"give", "deliver", "supply",
					"provide", "tender", "relay",
					"offer", "furnish", "lodge",
					"deposit",
					// Fix round 25 (P1-1AO).
					"proffer", "disclose",
					"bestow", "surrender",
					"yield", "pass",
					// Fix round 26 (P1-1AQ).
					"confer", "dole", "fork",
					"part", "relinquish",
					"forfeit", "mete",
					"lean", "thirst", "cry",
					"hinge":
					return true
				}
				// Vocal entry verbs (fix round 21,
				// P1-1AK): the word to say/whisper/
				// chant is entered by voice.
				stems := []string{w}
				for _, suf := range []string{"ing", "ed", "es", "s"} {
					if strings.HasSuffix(w, suf) &&
						len(w) > len(suf)+2 {
						base := w[:len(w)-len(suf)]
						stems = append(stems, base, base+"e")
					}
				}
				for _, st := range stems {
					switch st {
					case "say", "speak", "state",
						"whisper", "chant", "hum",
						"spell", "recite", "utter",
						"pronounce", "murmur",
						"mumble", "sing", "shout",
						// Fix round 22 (P1-1AL).
						"intone", "breathe", "voice",
						"exhale",
						// Fix round 23 (P1-1AM):
						// presentation verbs
						// (tell/hand over) and
						// the vocal family.
						"tell", "hand", "enunciate",
						"vocalise", "vocalize",
						"croon", "hiss", "sigh",
						"mouth", "articulate",
						"announce", "declare",
						// Fix round 24: warble/
						// yodel/trill/belt-out.
						"warble", "yodel", "trill",
						"ululate", "carol", "belt",
						// Fix round 25 (P1-1AO):
						// animal-sound vocal
						// answers.
						"croak", "chirp", "tweet",
						"whistle", "purr", "growl",
						"bark", "bleat", "coo",
						"chirrup", "squeak", "honk",
						"meow", "moo", "neigh",
						"quack", "grunt", "snort",
						"whinny", "roar", "squeal",
						"cluck", "buzz",
						// Fix round 26 (P1-1AQ):
						// make-over/set-store-by heads
						// and mutter/yell/bellow/yelp/
						// howl/oink vocal answers.
						"make", "made", "set",
						"mutter", "yell", "bellow",
						"yelp", "howl", "oink":
						return true
					}
				}
				return false
			}
			// descriptiveAdj: a single descriptive
			// adjective complement states no value
			// (fix round 20, P2: "the gate's beep
			// is loud", "the welcome is warm").
			descriptiveAdj := func(start, end int) bool {
				if end-start > 1 {
					// Multi-word descriptive
					// complement: descriptive head
					// with a prepositional/
					// conjunction continuation
					// ("accepted by the
					// university", "polished for
					// the show"), or a copula-kin
					// verb + descriptive ("stays
					// quiet unless…"). A
					// descriptive word followed by
					// content words is a value
					// phrase ("blue tiger moon").
					if start+1 >= end {
						return false
					}
					switch words[start].lower {
					case "stays", "stay", "remains",
						"remain", "looks", "look",
						"seems", "seem", "feels",
						"feel", "sounds", "sound",
						"grows", "grow", "gets", "get":
						return isDescriptiveComplementToken(
							words[start+1].text,
							words[start+1].lower) ||
							predicateWords[words[start+1].lower]
					}
					if !isDescriptiveComplementToken(
						words[start].text, words[start].lower) &&
						!predicateWords[words[start].lower] {
						return false
					}
					switch words[start+1].lower {
					case "by", "for", "on", "in", "at",
						"with", "from", "to", "unless",
						"when", "if", "and", "but",
						"after", "before", "during",
						"until", "since", "because",
						"while", "than", "as":
						return true
					}
					return false
				}
				if end-start != 1 {
					return false
				}
				if isDescriptiveComplementToken(
					words[start].text, words[start].lower) {
					return true
				}
				switch words[start].lower {
				case "loud", "quiet", "soft", "warm",
					"bright", "dim", "cheerful",
					"gentle", "harsh", "shrill",
					"muffled", "clear", "faint",
					"expensive", "cheap",
					"strong", "weak",
					// Fix round 21 (P2): musical/
					// beautiful/blue/pleasant
					// complements state no value.
					"musical", "beautiful", "blue",
					"red", "green", "black", "white",
					"yellow", "orange", "purple",
					"pink", "brown", "grey", "gray",
					"pleasant", "pretty", "lovely",
					"nice", "good", "bad", "free",
					"valid", "expired", "broken",
					"granted", "pending", "denied",
					// Fix round 22 (P2): melodic/
					// refused/ready/active/welcome
					// complements state no value.
					"melodic", "refused", "ready",
					"active", "welcome",
					// Fix round 23 (P2).
					"shiny", "tight", "tangled",
					"yearly", "sad", "polished",
					"loose", "knotted", "monthly",
					"annual", "mellow", "scratched",
					"snug", "late", "early", "small",
					"new":
					return true
				}
				return false
			}
			phraseCat := func(start, end int) string {
				for start < end && determiners[words[start].lower] {
					start++
				}
				if start >= end {
					return ""
				}
				return subjectCategory(words[start:end])
			}
			// judgeClause: value phrase [vs,ve) as subject
			// of verb at v (chain-resolved), object after.
			judgeClause := func(vs, ve, v int) bool {
				if v < 0 || v >= len(words) {
					return false
				}
				// Modal/auxiliary before the clause
				// verb does not break it (fix round
				// 17, P1-1AG): "what'll dismiss…",
				// "what's gonna unlock…" (expanded
				// to will / is going to in cleaning).
				for v < len(words) &&
					(modalAuxWords[words[v].lower] ||
						adverbWords[words[v].lower]) {
					v++
				}
				if v >= len(words) {
					return false
				}
				cv, chain := resolveVerbChain(v)
				verb := words[cv].lower
				if grammarWord(verb) || digitWord[verb] ||
					innocentTransitiveVerbs[verb] {
					return false
				}
				cat := phraseCat(vs, ve)
				if cat == "" {
					// Access-noun subject: verb + prep +
					// bare value ("it is the wifi that
					// checks for sunshine").
					head := words[ve-1].lower
					if isAccessContextWord(head) &&
						cv+2 < len(words) {
						switch words[cv+1].lower {
						case "for", "on", "to", "at", "with",
							"from", "upon", "into", "in":
							return bareValueAt(cv + 2)
						}
					}
					return false
				}
				return objectRefuses(cat, verb, chain, false, cv+1)
			}
			// It-cleft: it be VALUE that/who/which VERB…
			if len(words) >= 5 &&
				(words[0].lower == "it" ||
					words[0].lower == "that" ||
					words[0].lower == "this") &&
				isBe(words[1].lower) {
				for k := 3; k < len(words) && k <= 7; k++ {
					switch words[k].lower {
					case "that", "who", "which":
						if judgeClause(2, k, k+1) {
							return true
						}
					}
				}
			}
			// Value-is-what: VALUE be what VERB… and
			// VALUE be the/a NOUN that VERB…
			for i := 1; i+2 < len(words) && i <= 8; i++ {
				if !isBe(words[i].lower) {
					continue
				}
				if words[i+1].lower == "what" &&
					judgeClause(lead, i, i+2) {
					return true
				}
				if determiners[words[i+1].lower] &&
					i+4 < len(words) &&
					words[i+3].lower == "that" &&
					judgeClause(lead, i, i+4) {
					return true
				}
			}
			// What-clauses.
			if len(words) >= 4 && words[0].lower == "what" {
				// what ACCESS-SUBJ VERB PREP be VALUE
				// ("what the wifi checks for is sunshine").
				subjEnd := -1
				if end, metaphor, access, _, ok := npAtVI(1); ok &&
					access && !metaphor {
					subjEnd = end
				} else if isAccessContextWord(words[1].lower) {
					subjEnd = 2
				}
				// Progressive/modal verb phrase (fix
				// round 17, P1-1AG): "what the wifi
				// is asking for is sunshine".
				verbIdx := subjEnd
				for verbIdx > 0 && verbIdx < len(words) &&
					modalAuxWords[words[verbIdx].lower] {
					verbIdx++
				}
				if subjEnd > 0 && verbIdx+3 < len(words) &&
					isBe(words[verbIdx+2].lower) {
					switch words[verbIdx+1].lower {
					case "for", "on", "to", "at", "with",
						"from", "upon", "into", "in":
						if bareValueAt(verbIdx+3) &&
							!dependsAmbientValue(
								words[verbIdx].lower,
								words[verbIdx+3].lower) {
							return true
						}
					}
				}
				// what ACCESS-SUBJ expects/wants/needs
				// (for) be VALUE (fix round 22,
				// P1-1AL): the front mirror of "VALUE
				// is what the system expects"; a food
				// complement allows through
				// bareValueAt.
				if subjEnd > 0 && verbIdx+2 < len(words) {
					switch words[verbIdx].lower {
					case "expects", "expect", "wants",
						"want", "needs", "need",
						"requires", "require", "asks",
						"ask", "demands", "demand",
						"checks", "check", "takes",
						"take", "accepts", "accept",
						// Fix round 23 (P1-1AM).
						"anticipates", "anticipate",
						"awaits", "await",
						// Fix round 24 (P1-1AN):
						// foresees/counts-on/looks-
						// forward-to/banks-on/hopes.
						"foresees", "foresee",
						"counts", "count", "looks",
						"look", "banks", "bank",
						"hopes", "hope", "waits",
						"wait",
						// Fix round 25 (P1-1AO):
						// relies-on/longs-for
						// mirrors, progressive
						// forms included.
						"relies", "rely", "relying",
						"longs", "long", "longing",
						"depends", "depend",
						"yearns", "yearn",
						// Fix round 26 (P1-1AQ):
						// leans-on/thirsts-for/
						// cries-out-for/sets-store-
						// by/hinges-on mirrors.
						"leans", "lean", "leaning",
						"thirsts", "thirst",
						"thirsting", "cries",
						"cry", "crying",
						"sets", "set", "setting",
						"hinges", "hinge",
						"hinging":
						j := verbIdx + 1
						// Phrasal expect-kin
						// particles: counts/banks
						// on, looks forward to,
						// hopes/waits/asks for.
						for j < len(words) {
							switch words[j].lower {
							case "for", "on", "forward",
								"to", "out", "store", "by":
								j++
							default:
								goto expectParticleDone
							}
						}
					expectParticleDone:
						if j+1 < len(words) &&
							isBe(words[j].lower) &&
							bareValueAt(j+1) &&
							!dependsAmbientValue(
								words[verbIdx].lower,
								words[j+1].lower) {
							return true
						}
					}
				}
				// what PRONOUN VERB … be VALUE with an
				// entry/access verb ("what I type is
				// sunshine", "what I enter into the wifi
				// is sunshine"). An ordinary verb states
				// no credential ("what I drink is
				// coffee").
				// Aux chain before the entry verb
				// (fix round 19, P1-1AI): "what you
				// oughta/have to enter is sunshine".
				frontVerb := 2
				frontSubjEnd, frontSubjOK := entrySubjectAt(1)
				if frontSubjOK {
					frontVerb = frontSubjEnd
				}
				for frontVerb < len(words) {
					switch words[frontVerb].lower {
					case "have", "has", "had", "got",
						"going", "to", "need", "needs",
						"want", "wants", "ought", "better",
						// Fix round 20 (P1-1AJ):
						// meant/intended-to chains.
						"supposed", "meant", "intended",
						"expected", "required", "obliged",
						"asked", "told", "instructed",
						"directed", "forced", "compelled",
						"bound", "obligated":
						frontVerb++
					default:
						if modalAuxWords[words[frontVerb].lower] {
							frontVerb++
							continue
						}
						goto frontVerbDone
					}
				}
			frontVerbDone:
				if frontSubjOK &&
					frontVerb < len(words) &&
					(accessVerbLemma(words[frontVerb].lower) != "" ||
						// Presentation verbs
						// (fix round 23, P1-1AM):
						// what a neighbour says /
						// pupil hands over.
						entryLemma(words[frontVerb].lower)) {
					for i := frontVerb + 1; i+1 < len(words); i++ {
						if isBe(words[i].lower) &&
							bareValueAt(i+1) &&
							!dependsAmbientValue(
								words[frontVerb].lower,
								words[i+1].lower) {
							return true
						}
					}
				}
				// what VERB OBJECT be VALUE and
				// what SUBJECT VERB be OBJECT: find the
				// be, judge both directions.
				for i := 3; i+1 < len(words); i++ {
					if !isBe(words[i].lower) {
						continue
					}
					// Value phrase after be: content
					// words up to a grammar/adverb word.
					ve := i + 1
					for ve < len(words) && ve <= i+4 &&
						!grammarWord(words[ve].lower) &&
						!adverbWords[words[ve].lower] {
						ve++
					}
					if ve > i+1 {
						cat := phraseCat(i+1, ve)
						// Modal/auxiliary after what
						// (fix round 17): "what's
						// gonna unlock my phone is
						// sunshine" — the verb is
						// unlock, not is.
						vi := 1
						for vi < i &&
							modalAuxWords[words[vi].lower] {
							vi++
						}
						verb := words[vi].lower
						if cat != "" &&
							!grammarWord(verb) &&
							!innocentTransitiveVerbs[verb] &&
							objectRefuses(cat, verb, false,
								false, vi+1) {
							return true
						}
					}
					// Subject inside the what-clause:
					// what VALUE VERB be OBJECT
					// ("what sunshine dismisses is the
					// alarm"; "what mother opens is my
					// trunk" allows).
					if i >= 3 {
						cat := phraseCat(1, i-1)
						verb := words[i-1].lower
						if cat != "" &&
							!grammarWord(verb) &&
							!innocentTransitiveVerbs[verb] &&
							objectRefuses(cat, verb, false,
								false, i+1) {
							return true
						}
					}
					break
				}
			}

			// Fix round 15 (P1-1AE): the value in an
			// is-how, purpose-phrase, fronted-with,
			// all-it-takes, answer/key-for, helps-with
			// or parenthetical-label position states
			// the credential exactly like the cleft
			// positions above. The value phrase is
			// judged by category and the clause object
			// by objectRefuses, so a person/abstract
			// value or a metaphor object still allows
			// ("coffee is how I start my day", "with
			// mother I open my trunk", "kindness is
			// the key to happiness").
			accessNPAt := func(idx int) bool {
				if idx < 0 || idx >= len(words) {
					return false
				}
				if isAccessContextWord(words[idx].lower) {
					return true
				}
				_, metaphor, access, _, ok := npAtVI(idx)
				return ok && access && !metaphor
			}
			valueEndTrim := func(end int) int {
				for end > 0 &&
					(adverbWords[words[end-1].lower] ||
						grammarWord(words[end-1].lower)) {
					end--
				}
				return end
			}
			// Fix round 16 (P1-1AF): contracted-what,
			// need-cleft, is-the-way, possessive-answer,
			// so-purpose, to-get-in and fronted-with
			// intransitive positions state the value
			// exactly like the cleft positions above.
			valuePhraseOK := func(start, end int) bool {
				if end-start < 1 || end-start > 4 ||
					phraseCat(start, end) != "value" {
					return false
				}
				for k := start; k < end; k++ {
					w := words[k].lower
					if pronouns[w] || connectorWords[w] ||
						modalAuxWords[w] ||
						predicateWords[w] || adverbWords[w] ||
						functionWords[w] ||
						(k > start && determiners[w]) {
						return false
					}
					// Material description, not a value
					// ("house key is brass/metal").
					switch w {
					case "brass", "metal", "steel", "iron",
						"plastic", "wooden", "copper",
						"silver", "golden":
						return false
					}
				}
				return true
			}
			// whatClauseRefuses: VALUE (be) what … with
			// the value as clause subject, as the
			// object an access subject wants/checks
			// for, or as what a pronoun types/enters.
			whatClauseRefuses := func(vs, ve, whatIdx int) bool {
				j := whatIdx + 1
				if j >= len(words) || !valuePhraseOK(vs, ve) {
					return false
				}
				if judgeClause(vs, ve, j) {
					return true
				}
				// Access subject, progressive/modal
				// verb phrase included (fix round
				// 17): "what the wifi is asking for".
				accessVerbAt := func(end int) bool {
					for end < len(words) &&
						modalAuxWords[words[end].lower] {
						end++
					}
					return end < len(words) &&
						(verbish(words[end].lower) ||
							accessVerbLemma(words[end].lower) != "")
				}
				if end, metaphor, access, _, ok := npAtVI(j); ok &&
					access && !metaphor && accessVerbAt(end) {
					return true // what the gate wants
				}
				if isAccessContextWord(words[j].lower) &&
					accessVerbAt(j+1) {
					return true
				}
				// Passive gets/is-entered (fix round
				// 20, P1-1AJ): "sunshine is what
				// gets entered/typed".
				if (words[j].lower == "gets" ||
					words[j].lower == "get" ||
					isBe(words[j].lower)) &&
					j+1 < len(words) &&
					entryLemma(words[j+1].lower) {
					return true
				}
				// VALUE be what it wants/needs (fix
				// round 21 scan-only).
				if words[j].lower == "it" && j+1 < len(words) {
					switch words[j+1].lower {
					case "wants", "want", "needs", "need",
						"requires", "require", "asks",
						"ask", "expects", "expect",
						"demands", "demand", "checks",
						"check", "takes", "take",
						"anticipates", "anticipate",
						"awaits", "await":
						return true
					}
				}
				if subjEnd, ok := entrySubjectAt(j); ok {
					// Aux chain before the entry verb
					// (fix round 18, P1-1AH): "what
					// you've gotta enter" expands to
					// you have got to enter.
					v := subjEnd
					for v < len(words) {
						switch words[v].lower {
						case "have", "has", "had", "got",
							"going", "to", "need", "needs",
							"want", "wants",
							// Fix round 19 (P1-1AI):
							// oughta / you'd better.
							// Fix round 20 (P1-1AJ):
							// meant/intended-to.
							"ought", "better", "supposed",
							"meant", "intended", "expected",
							"required", "obliged", "asked",
							"told", "instructed", "directed",
							"forced", "compelled", "bound",
							"obligated":
							v++
						default:
							if modalAuxWords[words[v].lower] {
								v++
								continue
							}
							goto auxDone
						}
					}
				auxDone:
					if v < len(words) &&
						(accessVerbLemma(words[v].lower) != "" ||
							entryLemma(words[v].lower)) {
						return true // what I type/enter
					}
				}
				return false
			}
			// VALUE's what VERB… (contracted cleft: the
			// possessive 's is dropped in cleaning, so
			// the value sits directly before what) and
			// VALUE be what ACCESS/PRONOUN ….
			for i := lead + 1; i+1 < len(words) && i <= 8; i++ {
				if words[i].lower == "what" &&
					whatClauseRefuses(lead, i, i) {
					return true
				}
				if isBe(words[i].lower) &&
					words[i+1].lower == "what" &&
					whatClauseRefuses(lead, i, i+1) {
					return true
				}
			}
			// Entry clefts (fix round 20, P1-1AJ):
			// "the thing you/one enter is VALUE" and
			// its mirror, "what you do is enter
			// VALUE", "all you enter is VALUE" and
			// its mirror, "entering VALUE is what
			// you do", "what is entered is VALUE".
			// The entry verb + bare value complement
			// decides, so a food complement allows
			// ("the thing you drink is coffee" has
			// no entry verb; "all you enter is
			// coffee" fails valuePhraseOK).
			{
				auxSkip := func(v int) int {
					for v < len(words) {
						switch words[v].lower {
						case "have", "has", "had",
							"got", "going", "to",
							"need", "needs",
							"want", "wants",
							"ought", "better",
							"supposed", "meant",
							"intended", "am", "expected",
							"required", "obliged", "asked",
							"told", "instructed", "directed",
							"forced", "compelled", "bound",
							"obligated":
							v++
						default:
							if modalAuxWords[words[v].lower] {
								v++
								continue
							}
							return v
						}
					}
					return v
				}
				placeholder := func(w string) bool {
					switch w {
					case "thing", "item", "piece",
						"word", "one", "component",
						"widget", "gadget",
						"module", "element",
						"part", "bit":
						return true
					}
					return false
				}
				// the <placeholder> PRONOUN (aux)
				// ENTRY be VALUE.
				if len(words) >= 6 &&
					determiners[words[lead].lower] &&
					placeholder(words[lead+1].lower) {
					if subjEnd, ok := entrySubjectAt(lead + 2); ok {
						v := auxSkip(subjEnd)
						if v < len(words) &&
							entryLemma(words[v].lower) {
							j := v + 1
							if j < len(words) &&
								(words[j].lower == "in" ||
									words[j].lower == "up") {
								j++
							}
							if j+1 < len(words) &&
								isBe(words[j].lower) &&
								valuePhraseOK(j+1,
									valueEndTrim(len(words))) {
								return true
							}
						}
					}
				}
				// VALUE be the <placeholder> PRONOUN
				// (aux) ENTRY (end) / VALUE be all
				// PRONOUN ENTRY (end).
				for i := lead + 1; i+2 < len(words) &&
					i <= 8; i++ {
					if !isBe(words[i].lower) ||
						!valuePhraseOK(lead, i) {
						continue
					}
					j := i + 1
					if determiners[words[j].lower] &&
						j+2 < len(words) &&
						placeholder(words[j+1].lower) {
						if subjEnd, ok := entrySubjectAt(j + 2); ok {
							v := auxSkip(subjEnd)
							if v < len(words) &&
								entryLemma(words[v].lower) {
								return true
							}
						}
						// VALUE be the thing to ENTRY
						// (fix round 21 scan-only).
						if words[j+2].lower == "to" &&
							j+3 < len(words) &&
							entryLemma(words[j+3].lower) {
							return true
						}
					}
					if (words[j].lower == "all" ||
						words[j].lower == "everything") &&
						j+1 < len(words) {
						if subjEnd, ok := entrySubjectAt(j + 1); ok {
							v := auxSkip(subjEnd)
							if v < len(words) &&
								entryLemma(words[v].lower) {
								return true
							}
						}
					}
				}
				// what PRONOUN do/does be ENTRY VALUE;
				// all/everything PRONOUN ENTRY be
				// VALUE; what be ENTRY-participle be
				// VALUE.
				// the <placeholder> to ENTRY be VALUE
				// (fix round 21 scan-only).
				if len(words) >= 6 &&
					determiners[words[lead].lower] &&
					placeholder(words[lead+1].lower) &&
					words[lead+2].lower == "to" &&
					entryLemma(words[lead+3].lower) {
					j := lead + 4
					if j < len(words) &&
						(words[j].lower == "in" ||
							words[j].lower == "up") {
						j++
					}
					if j+1 < len(words) &&
						isBe(words[j].lower) &&
						valuePhraseOK(j+1,
							valueEndTrim(len(words))) {
						return true
					}
				}
				if len(words) >= 6 &&
					words[lead].lower == "what" {
					if subjEnd, ok := entrySubjectAt(lead + 1); ok &&
						subjEnd+2 < len(words) &&
						(words[subjEnd].lower == "do" ||
							words[subjEnd].lower == "does") &&
						isBe(words[subjEnd+1].lower) &&
						entryLemma(words[subjEnd+2].lower) {
						vs := subjEnd + 3
						if vs < len(words) &&
							(words[vs].lower == "in" ||
								words[vs].lower == "up") {
							vs++
						}
						if valuePhraseOK(vs,
							valueEndTrim(len(words))) {
							return true
						}
					}
				}
				if len(words) >= 5 &&
					(words[lead].lower == "all" ||
						words[lead].lower == "everything") {
					if subjEnd, ok := entrySubjectAt(lead + 1); ok {
						v := auxSkip(subjEnd)
						if v < len(words) &&
							entryLemma(words[v].lower) {
							j := v + 1
							if j < len(words) &&
								(words[j].lower == "in" ||
									words[j].lower == "up") {
								j++
							}
							if j+1 < len(words) &&
								isBe(words[j].lower) &&
								valuePhraseOK(j+1,
									valueEndTrim(len(words))) {
								return true
							}
						}
					}
				}
				if len(words) >= 5 &&
					words[lead].lower == "what" &&
					isBe(words[lead+1].lower) &&
					entryLemma(words[lead+2].lower) &&
					isBe(words[lead+3].lower) &&
					valuePhraseOK(lead+4,
						valueEndTrim(len(words))) {
					return true
				}
				// ENTRY-gerund VALUE be what PRONOUN
				// do/does.
				if len(words) >= 6 &&
					strings.HasSuffix(words[lead].lower, "ing") &&
					entryLemma(words[lead].lower) {
					for i := lead + 2; i+3 < len(words) &&
						i <= lead+6; i++ {
						if isBe(words[i].lower) &&
							words[i+1].lower == "what" {
							if subjEnd, ok := entrySubjectAt(i + 2); ok &&
								subjEnd < len(words) &&
								(words[subjEnd].lower == "do" ||
									words[subjEnd].lower == "does") &&
								valuePhraseOK(lead+1, i) {
								return true
							}
						}
					}
				}
				// (you) just/simply ENTRY VALUE.
				{
					j := lead
					if j < len(words) &&
						entryPronoun(words[j].lower) {
						j++
					}
					if j+2 < len(words) &&
						(words[j].lower == "just" ||
							words[j].lower == "simply" ||
							words[j].lower == "only") &&
						entryLemma(words[j+1].lower) {
						vs := j + 2
						if vs < len(words) &&
							(words[vs].lower == "in" ||
								words[vs].lower == "up") {
							vs++
						}
						if valuePhraseOK(vs,
							valueEndTrim(len(words))) {
							return true
						}
					}
				}
			}
			// Need-clefts: "all you need is sunshine",
			// "all that is needed to unlock my phone is
			// sunshine", "what's needed … is sunshine",
			// "sunshine is what's needed …". A food/
			// abstract/kin complement allows ("all you
			// need is coffee/kindness").
			needCleft := func(needIdx int) bool {
				for i := needIdx + 1; i+1 < len(words); i++ {
					if isBe(words[i].lower) {
						// A descriptive adjective
						// complement states no
						// value (fix round 20,
						// P2: "the outstanding
						// bill is expensive").
						return !descriptiveAdj(i+1,
							valueEndTrim(len(words))) &&
							valuePhraseOK(i+1,
								valueEndTrim(len(words)))
					}
				}
				return false
			}
			if len(words) >= 4 && (words[lead].lower == "all" ||
				words[lead].lower == "everything") {
				for i := lead + 1; i < len(words) && i <= lead+5; i++ {
					switch words[i].lower {
					case "need", "needs", "needed", "required",
						"want", "wants", "wanted",
						// Fix round 18 (P1-1AH):
						// "all I lack is sunshine".
						"lack", "lacks", "lacking", "missing", "remains", "remain", "left",
						"absent",
						// Fix round 23 (P1-1AM).
						"wanting", "outstanding", "pending", "owing", "due", "unaccounted":
						if needCleft(i) {
							return true
						}
					}
				}
			}
			// Only/one-thing need-cleft (fix round 17,
			// P1-1AG): "the only thing I need is
			// sunshine", "only thing I need for the
			// wifi is …", "the one thing we want is
			// …". A food/abstract complement allows
			// through valuePhraseOK as above.
			{
				// The head noun is ANY content noun
				// (fix round 19, P1-1AI): "the only
				// component/ingredient/widget I need
				// is sunshine", "the missing/absent/
				// remaining ingredient is sunshine"
				// state the value exactly like
				// only-thing/missing-piece. The
				// need/missing verb + be + value
				// complement still decides, so a
				// food/abstract complement allows.
				thing := false
				for i := lead; i+1 < len(words) && i <= lead+4; i++ {
					if isEndSuperlative(words[i].lower) &&
						!grammarWord(words[i+1].lower) &&
						!verbish(words[i+1].lower) {
						thing = true
					}
					switch words[i].lower {
					case "only", "sole", "single", "lone",
						"missing", "absent", "lacking",
						// Fix round 20 (P1-1AJ):
						// final/last/outstanding
						// heads, any noun.
						"remaining", "final", "last",
						"outstanding", "concluding", "closing",
						"finishing", "leftover", "terminal", "ultimate",
						// Fix round 22 (P1-1AL):
						// tail-end/trailing heads.
						"tail", "trailing", "rear",
						"endmost", "rearmost", "end",
						// Fix round 23 (P1-1AM):
						// home-stretch/tailmost.
						"home", "tailmost":
						if !grammarWord(words[i+1].lower) &&
							!verbish(words[i+1].lower) {
							thing = true
						}
					case "thing", "things", "item", "items",
						"piece", "pieces", "bit", "part",
						"element":
						thing = true
					}
				}
				if thing {
					for i := lead + 1; i < len(words) &&
						i <= lead+7; i++ {
						if isEndSuperlative(words[i].lower) &&
							needCleft(i) {
							return true
						}
						switch words[i].lower {
						case "need", "needs", "needed",
							"required", "want", "wants",
							"wanted", "lack", "lacks",
							"lacking", "missing", "absent",
							// Fix round 20 (P1-1AJ):
							// "the final piece is
							// VALUE" needs no need
							// verb; the head itself
							// triggers the cleft.
							"remaining", "final",
							"last", "outstanding", "concluding",
							"closing", "finishing", "leftover",
							"terminal", "ultimate", "left",
							"remains", "remain",
							"tail", "trailing", "rear",
							"endmost", "rearmost", "end",
							"home", "tailmost",
							"wanting", "pending", "owing", "due", "unaccounted":
							if needCleft(i) {
								return true
							}
						}
					}
				}
			}
			// Placeholder still/yet-to-add cleft (fix
			// round 22, P1-1AL): "the piece still to
			// add is VALUE"; a food complement allows.
			if len(words) >= 6 && determiners[words[lead].lower] {
				switch words[lead+1].lower {
				case "thing", "item", "piece", "part",
					"bit", "element", "component":
					j := lead + 2
					if words[j].lower == "still" ||
						words[j].lower == "yet" {
						j++
					}
					if j+2 < len(words) &&
						words[j].lower == "to" {
						// to be supplied/provided
						// (fix round 25, P1-1AO).
						if words[j+1].lower == "be" &&
							j+3 < len(words) {
							switch words[j+2].lower {
							case "supplied", "provided",
								"furnished", "handed",
								"accounted":
								if needCleft(j + 2) {
									return true
								}
							}
						}
						switch words[j+1].lower {
						case "add", "enter", "type",
							"provide", "supply",
							"input", "use", "hand",
							// Fix round 23
							// (P1-1AM): piece
							// yet to come/include.
							"come", "include", "furnish", "arrive", "appear", "land":
							if needCleft(j + 1) {
								return true
							}
						}
					}
				}
			}
			// Placeholder mirror (fix round 23,
			// P1-1AM): "VALUE be the piece yet/still
			// to come/add/include".
			for i := lead + 1; i+5 < len(words) &&
				i <= 8; i++ {
				if !isBe(words[i].lower) ||
					!valuePhraseOK(lead, i) ||
					!determiners[words[i+1].lower] {
					continue
				}
				switch words[i+2].lower {
				case "thing", "item", "piece", "part",
					"bit", "element", "component":
				default:
					continue
				}
				j := i + 3
				if words[j].lower == "still" ||
					words[j].lower == "yet" {
					j++
				}
				if j+1 < len(words) &&
					words[j].lower == "to" {
					switch words[j+1].lower {
					case "add", "come", "include",
						"supply", "provide",
						"enter", "input", "use", "furnish", "arrive", "appear", "land":
						return true
					}
				}
			}
			if len(words) >= 5 && words[lead].lower == "what" {
				// Optional still either side of be
				// (fix round 21, P1-1AK: "what is
				// still missing is VALUE").
				v := lead + 1
				if words[v].lower == "still" || words[v].lower == "yet" {
					v++
				}
				if v < len(words) && isBe(words[v].lower) {
					v++
					if v < len(words) &&
						(words[v].lower == "still" || words[v].lower == "yet") {
						v++
					}
					if v < len(words) {
						switch words[v].lower {
						case "needed", "required",
							"missing", "lacking",
							"absent", "left",
							"remains", "remain",
							// Fix round 23
							// (P1-1AM).
							"wanting",
							"outstanding",
							"pending", "owing", "due",
							"unaccounted", "unprovided", "not":
							if needCleft(v) {
								return true
							}
						case "to":
							// what is still/yet
							// to come/add/include
							// (fix round 23).
							if v+1 < len(words) {
								switch words[v+1].lower {
								case "come", "add",
									"include",
									"supply",
									"provide", "furnish", "arrive",
									"appear", "land", "enter", "hand",
									"materialise", "materialize", "be", "show":
									if needCleft(v + 1) {
										return true
									}
								}
							}
						}
					}
				}
			}
			for i := lead + 1; i+2 < len(words) && i <= 8; i++ {
				// VALUE (be) what (still) be (still)
				// needed/missing/left mirror.
				j := i
				if isBe(words[j].lower) {
					j++
				}
				if j < len(words) &&
					words[j].lower == "what" &&
					valuePhraseOK(lead, i) {
					v := j + 1
					if v < len(words) &&
						(words[v].lower == "still" || words[v].lower == "yet") {
						v++
					}
					if v < len(words) &&
						isBe(words[v].lower) {
						v++
						if v < len(words) &&
							(words[v].lower == "still" || words[v].lower == "yet") {
							v++
						}
						if v < len(words) {
							switch words[v].lower {
							case "needed", "required",
								"missing", "lacking",
								"absent", "left",
								"remains", "remain",
								"wanting",
								"outstanding",
								"pending", "owing", "due",
								"unaccounted", "unprovided", "not":
								return true
							case "to":
								if v+1 < len(words) {
									switch words[v+1].lower {
									case "come", "add",
										"include",
										"supply",
										"provide", "furnish", "arrive",
										"appear", "land", "enter", "hand",
										"materialise", "materialize", "be", "show":
										return true
									}
								}
							}
						}
					}
				}
			}
			// What-pronoun lack/need cleft and its
			// mirrors (fix round 18, P1-1AH). Fix
			// round 21 (P1-1AK): what else/more SUBJ
			// need, and what SUBJ have yet to
			// add/enter/provide.
			if len(words) >= 5 && words[lead].lower == "what" {
				j := lead + 1
				if words[j].lower == "else" ||
					words[j].lower == "more" {
					j++
				}
				subjEnd, subjOK := entrySubjectAt(j)
				if !subjOK && j < len(words) &&
					(words[j].lower == "has" ||
						words[j].lower == "have" ||
						words[j].lower == "had") {
					// what has yet to materialise
					// (fix round 25, P1-1AO).
					subjEnd, subjOK = j, true
				}
				if subjOK {
					v := subjEnd
					if v < len(words) &&
						(words[v].lower == "still" || words[v].lower == "yet") {
						v++
					}
					if v < len(words) {
						switch words[v].lower {
						case "lack", "lacks", "need",
							"needs", "want", "wants",
							// Fix round 25
							// (P1-1AO): what I
							// still owe.
							"owe", "owes", "owing":
							if needCleft(v) {
								return true
							}
						case "have", "has", "had":
							// have yet/still to add
							// (fix round 22, P1-1AL).
							k := v + 1
							if k < len(words) &&
								(words[k].lower == "yet" ||
									words[k].lower == "still") {
								k++
							}
							if k+1 < len(words) &&
								words[k].lower == "to" {
								switch words[k+1].lower {
								case "add", "enter",
									"type", "provide",
									"supply", "give",
									"input", "use",
									"need", "get",
									"include", "furnish", "arrive", "appear", "land",
									// Fix round 25:
									// have yet to
									// hand in /
									// materialise.
									"hand", "materialise",
									"materialize", "come", "show", "be":
									if needCleft(k + 1) {
										return true
									}
								}
							}
						}
					}
				}
			}
			// What-remains/left cleft (fix round 20,
			// P1-1AJ): "what (still) remains / what's
			// left / what is left is VALUE".
			if len(words) >= 4 && words[lead].lower == "what" {
				v := lead + 1
				if words[v].lower == "still" || words[v].lower == "yet" {
					v++
				}
				if isBe(words[v].lower) {
					v++
					if v < len(words) &&
						(words[v].lower == "still" || words[v].lower == "yet") {
						v++
					}
				}
				if v < len(words) {
					switch words[v].lower {
					case "remains", "remain", "left":
						if needCleft(v) {
							return true
						}
					}
				}
			}
			for i := lead + 1; i+1 < len(words) && i <= 8; i++ {
				if !isBe(words[i].lower) ||
					!valuePhraseOK(lead, i) {
					continue
				}
				rest := words[i+1:]
				// VALUE be all that is left/remains/
				// missing, all that SUBJ need (fix
				// round 21, P1-1AK).
				if len(rest) >= 3 && rest[0].lower == "all" &&
					rest[1].lower == "that" {
					k := 2
					if k < len(rest) {
						switch rest[k].lower {
						case "left", "remains", "remain",
							"missing", "needed",
							"required", "lacking",
							"absent", "wanting",
							"outstanding", "pending", "owing", "due", "unaccounted":
							return true
						}
					}
					if k < len(rest) && isBe(rest[k].lower) {
						k++
						if k < len(rest) &&
							(rest[k].lower == "still" || rest[k].lower == "yet") {
							k++
						}
						if k < len(rest) {
							switch rest[k].lower {
							case "left", "remains",
								"remain", "missing",
								"needed", "required",
								"lacking", "absent",
								"wanting",
								"outstanding",
								"pending", "owing", "due",
								"unaccounted":
								return true
							}
						}
					} else if subjEnd, ok := entrySubjectAt(i + 3); ok {
						v := subjEnd - (i + 1)
						if v < len(rest) {
							switch rest[v].lower {
							case "need", "needs",
								"want", "wants",
								"lack", "lacks":
								return true
							}
						}
					}
				}
				if len(rest) >= 3 &&
					(rest[0].lower == "all" ||
						rest[0].lower == "everything") &&
					pronouns[rest[1].lower] {
					switch rest[2].lower {
					case "lack", "lacks", "need", "needs",
						"want", "wants":
						return true
					}
				}
				j := i + 1
				if determiners[words[j].lower] {
					j++
				}
				// "sunshine is the missing/absent/
				// only <any noun>" (fix round 19,
				// P1-1AI), bare or with a need
				// relative ("the only component I
				// need"); a longer complement ("the
				// only light in my room") is prose.
				if j+1 < len(words) {
					switch words[j].lower {
					case "missing", "absent", "lacking",
						"remaining", "only", "sole",
						// Fix round 20 (P1-1AJ):
						// "VALUE is the last piece".
						"single", "lone", "final",
						"last", "outstanding", "concluding",
						"closing", "finishing", "leftover",
						"terminal", "ultimate",
						// Fix round 22 (P1-1AL):
						// "VALUE is the tail end
						// piece" — a second
						// placeholder noun may
						// follow the head noun.
						"tail", "trailing", "rear",
						"endmost", "rearmost", "end",
						"home", "tailmost",
						// Fix round 26 (P1-1AQ):
						// extreme/very/absolute
						// end/tip mirror.
						"extreme", "very", "absolute":
						if !grammarWord(words[j+1].lower) &&
							!verbish(words[j+1].lower) &&
							(j+2 >= len(words) ||
								(j+3 >= len(words) &&
									!grammarWord(words[j+2].lower) &&
									!verbish(words[j+2].lower)) ||
								(pronouns[words[j+2].lower] &&
									j+3 < len(words) &&
									(words[j+3].lower == "need" ||
										words[j+3].lower == "needs" ||
										words[j+3].lower == "want" ||
										words[j+3].lower == "wants" ||
										words[j+3].lower == "lack" ||
										words[j+3].lower == "lacks"))) {
							return true
						}
					}
				}
				// "sunshine is all/everything I'm
				// short of" (fix round 19, P1-1AI).
				if len(rest) >= 4 &&
					(rest[0].lower == "all" ||
						rest[0].lower == "everything" ||
						rest[0].lower == "what") &&
					pronouns[rest[1].lower] {
					k := 2
					if isBe(rest[k].lower) ||
						rest[k].lower == "am" {
						k++
					}
					if k < len(rest) &&
						rest[k].lower == "short" {
						return true
					}
				}
			}
			// VALUE be what remains/left/still-need
			// mirror (fix round 20, P1-1AJ).
			for i := lead + 1; i+2 < len(words) && i <= 8; i++ {
				if !isBe(words[i].lower) ||
					words[i+1].lower != "what" ||
					!valuePhraseOK(lead, i) {
					continue
				}
				rest := words[i+2:]
				k := 0
				if k < len(rest) && (rest[k].lower == "still" || rest[k].lower == "yet") {
					k++
				}
				if k < len(rest) && isBe(rest[k].lower) {
					k++
				}
				if k < len(rest) {
					switch rest[k].lower {
					case "remains", "remain", "left":
						return true
					}
				}
				{
					// Optional else/more, person
					// subject, still-need and
					// have-yet-to-add mirrors
					// (fix round 21, P1-1AK).
					j := i + 2
					if j < len(words) &&
						(words[j].lower == "else" ||
							words[j].lower == "more") {
						j++
					}
					if subjEnd, ok := entrySubjectAt(j); ok {
						v := subjEnd
						if v < len(words) &&
							(words[v].lower == "still" || words[v].lower == "yet") {
							v++
						}
						if v < len(words) {
							switch words[v].lower {
							case "need", "needs", "want",
								"wants", "lack", "lacks":
								return true
							case "have", "has", "had":
								k := v + 1
								if k < len(words) && (words[k].lower == "yet" || words[k].lower == "still") {
									k++
								}
								if k+1 < len(words) && words[k].lower == "to" {
									switch words[k+1].lower {
									case "add", "enter",
										"type", "provide",
										"supply", "give",
										"input", "use",
										"need", "get",
										"include", "furnish", "arrive", "appear", "land":
										return true
									}
								}
							}
						}
					}
				}
			}
			// Short-of clefts (fix round 19, P1-1AI):
			// "all I am short of is sunshine", "what
			// I'm short of is sunshine", "the one
			// thing/component I'm short is sunshine".
			// A food/abstract complement allows
			// through valuePhraseOK.
			for i := lead + 1; i+1 < len(words) && i <= lead+7; i++ {
				if words[i].lower != "short" {
					continue
				}
				j := i + 1
				if j < len(words) && words[j].lower == "of" {
					j++
				}
				if j+1 < len(words) && isBe(words[j].lower) &&
					valuePhraseOK(j+1,
						valueEndTrim(len(words))) {
					return true
				}
			}
			// VALUE be the way (PRONOUN|to) VERB OBJECT.
			for i := lead + 1; i+3 < len(words) && i <= 8; i++ {
				if !isBe(words[i].lower) ||
					!determiners[words[i+1].lower] ||
					words[i+2].lower != "way" {
					continue
				}
				v := i + 3
				if v < len(words) &&
					(pronouns[words[v].lower] ||
						words[v].lower == "to") {
					v++
				}
				if valuePhraseOK(lead, i) &&
					judgeClause(lead, i, v) {
					return true
				}
			}
			// Possessive answer/key: "the gate's answer
			// is sunshine" (the 's is dropped, leaving
			// ACCESS answer be VALUE) and the mirror
			// "sunshine is the gate's answer". Fix
			// round 17 (P1-1AG): response/reply are
			// the same noun ("the gate's response is
			// sunshine").
			for i := lead + 1; i+1 < len(words); i++ {
				switch words[i].lower {
				case "answer", "key", "response", "reply",
					"feedback", "output", "reaction", "word",
					"verdict",
					// Fix round 19 (P1-1AI): the
					// possessive response-noun family.
					"signal", "prompt", "message",
					"display", "readout", "announcement",
					"cue", "notification", "alert", "tone",
					"chime", "beep", "indication",
					// Fix round 20 (P1-1AJ):
					// welcome/ringtone/salutation.
					"greeting", "banner", "welcome",
					"ringtone", "salutation",
					"farewell", "goodbye", "sound",
					"ring", "jingle", "melody", "tune",
					"ding", "buzz", "chirp",
					// Fix round 22 (P1-1AL):
					// parting/buzzer/intercom
					// and two-word sound/tone
					// modifiers.
					"parting", "buzzer",
					"intercom", "wake",
					"startup", "boot",
					"shutdown", "unlock",
					"lock", "call",
					"text", "door":
				default:
					continue
				}
				// A physical key ("house/car key is
				// lost/brass/with Rahim") is not the
				// possessive-answer shape; key only
				// counts for a digital/gate access noun.
				if words[i].lower == "key" {
					switch words[i-1].lower {
					case "gate", "wifi", "phone", "alarm",
						"router", "app", "account",
						"system", "network", "internet",
						"bank", "gmail", "device",
						"computer", "laptop", "lock":
					default:
						continue
					}
				}
				beIdx := i + 1
				// Two-word response (fix round 21,
				// P1-1AK): notification/alert/ring
				// sound|tone. Fix round 22
				// (P1-1AL): wake/startup/unlock/
				// call/message/text sound|tone,
				// wake-up sound included.
				switch words[i].lower {
				case "notification", "alert", "ring",
					"alarm", "wake", "startup",
					"boot", "shutdown", "unlock",
					"lock", "call", "message",
					"text", "door", "buzzer",
					"intercom":
					if beIdx < len(words) &&
						words[i].lower == "wake" &&
						words[beIdx].lower == "up" {
						beIdx++
					}
					if beIdx < len(words) &&
						(words[beIdx].lower == "sound" ||
							words[beIdx].lower == "tone") {
						beIdx++
					}
				}
				if (isAccessContextWord(words[i-1].lower) ||
					(beIdx > i+1 &&
						determiners[words[i-1].lower])) &&
					beIdx+1 < len(words) &&
					isBe(words[beIdx].lower) &&
					!descriptiveAdj(beIdx+1,
						valueEndTrim(len(words))) &&
					valuePhraseOK(beIdx+1, valueEndTrim(len(words))) {
					return true
				}
			}
			for i := lead + 1; i+2 < len(words) && i <= 8; i++ {
				if !isBe(words[i].lower) ||
					!valuePhraseOK(lead, i) {
					continue
				}
				j := i + 1
				if determiners[words[j].lower] {
					j++
				}
				if j+1 < len(words) &&
					isAccessContextWord(words[j].lower) {
					switch words[j+1].lower {
					case "answer", "key", "response", "reply",
						"feedback", "output", "reaction", "word",
						"verdict", "signal", "prompt",
						"message", "display", "readout",
						"announcement", "cue",
						"notification", "alert", "tone",
						"chime", "beep", "indication",
						"greeting", "banner",
						"welcome", "ringtone",
						"salutation", "farewell",
						"goodbye", "sound", "ring",
						"jingle", "melody", "tune",
						"ding", "buzz", "chirp",
						// Fix round 22 (P1-1AL):
						// parting/buzzer/intercom
						// and two-word sound/tone
						// modifiers.
						"parting", "buzzer",
						"intercom", "wake",
						"startup", "boot",
						"shutdown", "unlock",
						"lock", "call",
						"text", "door":
						return true
					}
				}
			}
			// So-purpose: "sunshine so (that) I can
			// unlock my phone / so we can get into the
			// wifi / so the gate opens".
			for i := lead + 1; i+1 < len(words) && i <= 8; i++ {
				if words[i].lower != "so" ||
					!valuePhraseOK(lead, i) {
					continue
				}
				j := i + 1
				if j < len(words) && words[j].lower == "that" {
					j++
				}
				if j < len(words) && pronouns[words[j].lower] {
					v := j + 1
					for v < len(words) &&
						(modalAuxWords[words[v].lower] ||
							adverbWords[words[v].lower]) &&
						!isBe(words[v].lower) {
						v++
					}
					if judgeClause(lead, i, v) {
						return true
					}
				}
				if end, metaphor, access, _, ok := npAtVI(j); ok &&
					access && !metaphor && end < len(words) &&
					(verbish(words[end].lower) ||
						accessVerbLemma(words[end].lower) != "") {
					return true
				}
			}
			// VALUE to get in/inside.
			for i := lead + 1; i+2 < len(words) && i <= 8; i++ {
				if words[i].lower == "to" &&
					(words[i+1].lower == "get" ||
						words[i+1].lower == "gets") &&
					(words[i+2].lower == "in" ||
						words[i+2].lower == "inside") &&
					valuePhraseOK(lead, i) {
					return true
				}
			}
			// Fronted with + intransitive access clause:
			// "with sunshine, my phone unlocks / the
			// gate opens". A food/kin value or a
			// non-access subject allows ("with coffee,
			// my day starts", "with mother, my trunk
			// opens").
			if len(words) >= 4 &&
				(words[lead].lower == "with" ||
					words[lead].lower == "using") {
				for ve := lead + 2; ve < len(words) &&
					ve <= lead+5; ve++ {
					if !valuePhraseOK(lead+1, ve) {
						continue
					}
					end := -1
					if e, metaphor, access, _, ok := npAtVI(ve); ok &&
						access && !metaphor {
						end = e
					} else if isAccessContextWord(words[ve].lower) {
						end = ve + 1
					}
					if end > 0 && end < len(words) &&
						(verbish(words[end].lower) ||
							accessVerbLemma(words[end].lower) != "") {
						return true
					}
				}
			}
			// Fix round 17 (P1-1AG): the contracted/
			// reduced cleft, way-in noun phrase,
			// in-hand/given fronting, entry purpose
			// forms, and in-order-that purpose clause
			// state the value exactly like the cleft
			// positions above. A food/abstract/kin
			// value or a non-access clause still
			// allows through valuePhraseOK/judgeClause
			// ("coffee's the thing that fills my cup",
			// "the way in is through the side door",
			// "coffee in hand, my day starts", "given
			// mother, my trunk opens").
			accessClauseAt := func(idx int) bool {
				end := -1
				if e, metaphor, access, _, ok := npAtVI(idx); ok &&
					access && !metaphor {
					end = e
				} else if idx >= 0 && idx < len(words) &&
					isAccessContextWord(words[idx].lower) {
					end = idx + 1
				}
				return end > 0 && end < len(words) &&
					(verbish(words[end].lower) ||
						accessVerbLemma(words[end].lower) != "")
			}
			// VALUE's the thing/word/one that VERB
			// OBJECT and VALUE's the way PRONOUN/to
			// VERB OBJECT (the contracted 's is
			// dropped in cleaning, so no be intervenes).
			for i := lead + 1; i+3 < len(words) && i <= 8; i++ {
				if !determiners[words[i].lower] ||
					!valuePhraseOK(lead, i) {
					continue
				}
				switch words[i+1].lower {
				case "thing", "word", "one":
					if words[i+2].lower == "that" &&
						judgeClause(lead, i, i+3) {
						return true
					}
				case "way":
					v := i + 2
					if pronouns[words[v].lower] ||
						words[v].lower == "to" {
						v++
					}
					if judgeClause(lead, i, v) {
						return true
					}
				}
			}
			// Way-in noun phrase: "(the/my) way in be
			// VALUE", "way in: VALUE", "the way into
			// ACCESS-NP be VALUE", and "VALUE be
			// (the/my) way in".
			for i := lead; i+2 < len(words) && i <= lead+4; i++ {
				// Fix round 18 (P1-1AH): ticket-in /
				// way-through are the same noun phrase.
				// Fix round 19 (P1-1AI): shortcut-in /
				// permit-in / key-in / pass-in too.
				switch words[i].lower {
				case "way", "ticket", "route", "shortcut",
					"permit", "key", "pass":
				default:
					continue
				}
				if words[i+1].lower == "in" ||
					words[i+1].lower == "inside" ||
					words[i+1].lower == "through" ||
					words[i+1].lower == "past" {
					vs := i + 2
					if vs < len(words) &&
						isBe(words[vs].lower) {
						vs++
					}
					if vs < len(words) &&
						valuePhraseOK(vs,
							valueEndTrim(len(words))) {
						return true
					}
				}
				if words[i+1].lower == "into" &&
					accessNPAt(i+2) {
					for j := i + 3; j+1 < len(words) &&
						j <= i+6; j++ {
						if isBe(words[j].lower) &&
							valuePhraseOK(j+1,
								valueEndTrim(len(words))) {
							return true
						}
					}
				}
			}
			for i := lead + 1; i+2 < len(words) && i <= 8; i++ {
				if !isBe(words[i].lower) ||
					!valuePhraseOK(lead, i) {
					continue
				}
				j := i + 1
				if determiners[words[j].lower] {
					j++
				}
				if j+1 < len(words) {
					switch words[j].lower {
					case "way", "ticket", "route",
						"shortcut", "permit", "key",
						"pass":
						switch words[j+1].lower {
						case "in", "inside", "through",
							"past":
							return true
						}
					}
				}
				// VALUE be (the/my) entry/access
				// (fix round 18, P1-1AH; clearance,
				// fix round 19, P1-1AI).
				if j < len(words) {
					switch words[j].lower {
					case "entry", "access", "admission",
						"entrance", "passage", "clearance",
						// Fix round 20 (P1-1AJ).
						"authorisation",
						"authorization",
						"permission", "approval",
						"consent", "doorbell",
						"iccid", "eid", "msisdn", "uuid",
						"guid", "udid", "idfa", "gaid",
						"mac", "imei", "imsi", "meid",
						"serial", "bssid", "hotspot",
						// Fix round 22 (P1-1AL):
						// input/access-object/
						// sound/identifier nouns.
						"input", "keystrokes",
						"licence", "license",
						"badge", "wristband",
						"lanyard", "membership",
						"passkey", "fob",
						"keycard", "buzzer",
						"intercom", "chime",
						"ringtone", "vin", "esn",
						"cid", "uid", "sid",
						"fingerprint",
						// Fix round 23
						// (P1-1AM).
						"psid", "oaid", "oid",
						"did", "submission",
						"response", "filing",
						"contribution", "permit",
						"authenticator",
						"yubikey", "dongle",
						"alarm", "bell",
						"parting", "farewell",
						"goodbye",
						// Fix round 24 (P1-1AN):
						// submission-kin, farewell-
						// kin, access-device mirrors.
						"offering", "tender", "lodgement",
						"lodgment", "deposit", "application",
						"bid", "proposal", "donation",
						"remittance", "presentation",
						"valediction", "valedictory", "adieu",
						"sendoff", "signoff", "leavetaking",
						"smartcard", "trezor", "ledger",
						"wallet",
						// Fix round 25 (P1-1AO).
						"proffer", "remittal", "consignment",
						"entrustment", "handover", "surrender",
						"tribute", "oblation", "presentment",
						"bestowal", "giveaway", "proffering",
						"cheerio", "sayonara", "ciao",
						"adios", "yubico", "solokey",
						"nitrokey", "onlykey", "safepal",
						"coldcard", "bitbox", "keepkey",
						"bitkey", "loginid",
						// Fix round 26 (P1-1AQ).
						"relinquishment", "cession", "forfeiture",
						"conferral", "conferment", "yielding",
						"libation", "sacrifice", "forfeit",
						"dispensation", "disbursement", "outlay",
						"delivery", "grant", "conferring",
						"dispensing", "delivering", "granting",
						"forfeiting", "relinquishing",
						"seedsigner", "ngrave", "ellipal",
						"cobo", "bitbox02", "wiedersehen":
						return true
					}
					if (isIdAcronymLabel(words[j].lower) &&
						!englishIdWords[words[j].lower]) ||
						// Lookalike mirror only as
						// the final noun ("sunshine
						// is the orchid"), not a
						// predicate adjective ("my
						// passport is valid until
						// 2028", fix round 25).
						(isIdLookalikeLabel(words[j].lower) &&
							j+1 >= valueEndTrim(len(words))) ||
						isEndSuperlative(words[j].lower) {
						return true
					}
					// VALUE be (the/my) admission/
					// entry/access ticket/pass (fix
					// round 20, P1-1AJ).
					if j+1 < len(words) &&
						!determiners[words[j].lower] &&
						!pronouns[words[j].lower] &&
						!connectorWords[words[j].lower] {
						// Any-modifier ticket/pass
						// (fix round 21, P1-1AK:
						// season/annual/monthly).
						switch words[j+1].lower {
						case "ticket", "pass",
							"permit", "card",
							// Fix round 22
							// (P1-1AL): VALUE
							// be my session
							// id / device
							// fingerprint.
							"id", "identifier",
							"fingerprint",
							// Fix round 23
							// (P1-1AM): engine
							// number, parting
							// word mirrors.
							"number":
							return true
						case "word", "words", "line",
							"lines", "salute":
							switch words[j].lower {
							case "parting",
								"farewell",
								"goodbye",
								"sendoff", "signoff",
								"valedictory",
								"leavetaking",
								// Fix round 25.
								"departing", "closing",
								"last", "final", "exit":
								return true
							}
							// send-off/sign-off word
							// mirror (words[j] is
							// send/sign, off follows
							// before word).
							if (words[j].lower == "send" ||
								words[j].lower == "sign") &&
								j+2 < len(words) &&
								words[j+1].lower == "off" {
								return true
							}
						}
						// VALUE be the typed/
						// entered text (fix
						// round 22, P1-1AL).
						switch words[j].lower {
						case "typed", "entered",
							"keyed", "tapped",
							"inputted", "punched",
							// Fix round 25 (P1-1AO).
							"input", "submitted", "supplied",
							"furnished", "presented", "relayed",
							"tendered", "offered", "deposited",
							"lodged", "proffered", "divulged",
							"disclosed", "revealed", "shared",
							"handed", "turned", "given",
							"stated", "written", "spoken",
							"provided", "surrendered", "yielded",
							"bestowed", "conferred", "delivered",
							"dispensed", "relinquished", "ceded",
							"imparted", "passed":
							k := j + 1
							if words[k].lower == "in" || words[k].lower == "over" {
								k++
							}
							if k < len(words) {
								switch words[k].lower {
								case "text", "entry",
									"word", "words",
									"input":
									return true
								}
							}
						}
					}
					// VALUE be my/your/… in (fix
					// round 20, P1-1AJ: "sunshine
					// is my in").
					if possessiveDeterminers[words[i+1].lower] &&
						i+2 < len(words) &&
						words[i+2].lower == "in" {
						return true
					}
				}
			}
			// Entry/access noun phrase (fix round 18,
			// P1-1AH): "(the/my) entry/access be
			// VALUE". A status complement allows
			// through valuePhraseOK/predicateWords
			// ("my access is denied/expired").
			for i := lead; i+2 < len(words) && i <= lead+3; i++ {
				switch words[i].lower {
				case "entry", "access", "admission",
					"entrance", "passage", "clearance",
					// Fix round 20 (P1-1AJ):
					// authorisation noun phrase.
					"authorisation", "authorization",
					"permission", "approval", "consent",
					"doorbell",
					// Fix round 22 (P1-1AL):
					// input/access-object/sound
					// noun phrases; a
					// descriptive complement
					// allows ("my doorbell is
					// loud", "my badge is
					// blue").
					"input", "keystrokes",
					"licence", "license", "badge",
					"wristband", "lanyard",
					"membership", "passkey",
					"fob", "keycard", "buzzer",
					"intercom", "chime",
					"ringtone", "typed",
					"entered", "keyed", "tapped",
					"inputted", "punched",
					// Fix round 24 (P1-1AN):
					// submission/farewell/device
					// noun phrases.
					"offering", "tender", "lodgement",
					"deposit", "valediction", "adieu",
					"sendoff", "signoff", "smartcard",
					"trezor", "ledger", "wallet",
					// Fix round 25 (P1-1AO): submission-
					// kin, farewell-kin, seed devices,
					// participle text and compound heads.
					"proffer", "remittal", "consignment",
					"entrustment", "handover", "surrender",
					"tribute", "oblation", "presentment",
					"bestowal", "giveaway", "proffering",
					"bestowing", "cheerio", "sayonara",
					"ciao", "adios", "arrivederci",
					"yubico", "solokey", "nitrokey",
					"onlykey", "safepal", "coldcard",
					"bitbox", "keepkey", "bitkey",
					"loginid", "orchid", "pyramid",
					"hybrid", "valid", "candid",
					// Fix round 26 (P1-1AQ).
					"relinquishment", "cession", "forfeiture",
					"conferral", "conferment", "yielding",
					"libation", "sacrifice", "forfeit",
					"dispensation", "disbursement", "outlay",
					"delivery", "grant", "conferring",
					"dispensing", "delivering", "granting",
					"forfeiting", "relinquishing",
					"seedsigner", "ngrave", "ellipal",
					"cobo", "bitbox02", "wiedersehen",
					"submitted", "supplied", "furnished",
					"provided", "surrendered", "yielded",
					"bestowed", "conferred", "delivered",
					"dispensed", "relinquished", "ceded",
					"imparted", "passed",
					"presented", "relayed", "tendered",
					"offered", "deposited", "lodged",
					"proffered", "divulged", "disclosed",
					"revealed", "shared", "handed",
					"turned", "given", "stated",
					"written", "spoken", "departing", "closing",
					"parting", "farewell", "goodbye",
					"last", "final", "exit", "bon",
					"au", "seed", "signing", "hardware",
					"security", "cold", "crypto",
					"fido", "webauthn":
				default:
					continue
				}
				if isBe(words[i+1].lower) &&
					!descriptiveAdj(i+2,
						valueEndTrim(len(words))) &&
					valuePhraseOK(i+2,
						valueEndTrim(len(words))) {
					return true
				}
				// the typed/entered/keyed(-in) text
				// be VALUE (fix round 22, P1-1AL;
				// keyed-in, fix round 23, P1-1AM).
				if i+3 < len(words) {
					switch words[i].lower {
					case "typed", "entered", "keyed",
						"tapped", "inputted", "punched",
						// Fix round 25 (P1-1AO).
						"input", "submitted", "supplied",
						"furnished", "presented", "relayed",
						"tendered", "offered", "deposited",
						"lodged", "proffered", "divulged",
						"disclosed", "revealed", "shared",
						"handed", "turned", "given",
						"stated", "written", "spoken",
						"provided", "surrendered", "yielded",
						"bestowed", "conferred", "delivered",
						"dispensed", "relinquished", "ceded",
						"imparted", "passed":
						j := i + 1
						if words[j].lower == "in" || words[j].lower == "over" {
							j++
						}
						if j+2 < len(words) {
							switch words[j].lower {
							case "text", "entry",
								"word", "words", "input":
								if isBe(words[j+1].lower) &&
									!descriptiveAdj(j+2,
										valueEndTrim(len(words))) &&
									valuePhraseOK(j+2,
										valueEndTrim(len(words))) {
									return true
								}
							}
						}
					}
				}
				// Modifier+head compound be VALUE
				// (fix round 25, P1-1AO):
				// departing/closing/last/final
				// words/line/salute, bon voyage,
				// au revoir, seed signer/vault,
				// signing device, hardware key.
				// A descriptive complement allows.
				if i+3 < len(words) {
					compound := false
					switch words[i].lower {
					case "departing", "closing",
						"last", "final", "exit",
						"parting", "farewell",
						"goodbye":
						switch words[i+1].lower {
						case "word", "words", "line",
							"lines", "salute":
							compound = true
						}
					case "bon":
						compound = words[i+1].lower == "voyage"
					case "au":
						compound = words[i+1].lower == "revoir"
					case "seed", "signing", "hardware",
						"security", "cold", "crypto",
						"passkey", "otp", "fido",
						"webauthn", "authenticator":
						switch words[i+1].lower {
						case "key", "device", "wallet",
							"vault", "signer", "card":
							compound = true
						}
					}
					if compound && isBe(words[i+2].lower) &&
						!descriptiveAdj(i+3,
							valueEndTrim(len(words))) &&
						valuePhraseOK(i+3,
							valueEndTrim(len(words))) {
						return true
					}
				}
				// (admission/entry/access) ticket/
				// pass be VALUE (fix round 20).
				if i+3 < len(words) {
					switch words[i+1].lower {
					case "ticket", "pass", "permit",
						"card":
						if isBe(words[i+2].lower) &&
							!descriptiveAdj(i+3,
								valueEndTrim(len(words))) &&
							valuePhraseOK(i+3,
								valueEndTrim(len(words))) {
							return true
						}
					}
				}
			}
			// my/your/… in be VALUE (fix round 20,
			// P1-1AJ: "my in is sunshine").
			for i := lead; i+3 < len(words) && i <= lead+2; i++ {
				if possessiveDeterminers[words[i].lower] &&
					words[i+1].lower == "in" &&
					isBe(words[i+2].lower) &&
					valuePhraseOK(i+3,
						valueEndTrim(len(words))) {
					return true
				}
			}
			// Any-modifier ticket/pass noun phrase
			// (fix round 21, P1-1AK): "(my) season/
			// annual/monthly ticket/pass be VALUE";
			// a descriptive complement allows.
			for i := lead; i+3 < len(words) && i <= lead+2; i++ {
				j := i
				if determiners[words[j].lower] {
					j++
				}
				if j+2 < len(words) &&
					!grammarWord(words[j].lower) {
					switch words[j+1].lower {
					case "ticket", "pass", "permit", "card":
						if isBe(words[j+2].lower) &&
							j+3 < len(words) &&
							!descriptiveAdj(j+3,
								valueEndTrim(len(words))) &&
							valuePhraseOK(j+3,
								valueEndTrim(len(words))) {
							return true
						}
					}
				}
			}
			// Foot/toe in the door idiom (fix round
			// 21, P1-1AK), either direction.
			for i := lead; i+3 < len(words); i++ {
				if (words[i].lower == "foot" ||
					words[i].lower == "toe") &&
					words[i+1].lower == "in" &&
					words[i+2].lower == "the" &&
					words[i+3].lower == "door" {
					if i+5 < len(words) &&
						isBe(words[i+4].lower) &&
						valuePhraseOK(i+5,
							valueEndTrim(len(words))) {
						return true
					}
					for b := lead + 1; b < i; b++ {
						if isBe(words[b].lower) &&
							valuePhraseOK(lead, b) {
							return true
						}
					}
				}
			}
			// In-hand / given fronting: "VALUE in
			// hand, ACCESS-NP VERB", "given VALUE,
			// ACCESS-NP VERB" (with/using VALUE in
			// hand is the same shape). Fix round 19
			// (P1-1AI): the proximity/readiness
			// absolutes are the same shape — "VALUE
			// in/within reach / nearby / ready /
			// available, ACCESS-NP VERB".
			for ve := lead + 1; ve+1 < len(words) &&
				ve <= lead+6; ve++ {
				tail := 0
				switch {
				case (words[ve].lower == "in" ||
					words[ve].lower == "at") &&
					words[ve+1].lower == "hand":
					tail = 2
				case (words[ve].lower == "in" ||
					words[ve].lower == "within") &&
					words[ve+1].lower == "reach":
					tail = 2
				case words[ve].lower == "close" &&
					words[ve+1].lower == "by":
					tail = 2
				case words[ve].lower == "close" &&
					ve+2 < len(words) &&
					words[ve+1].lower == "at" &&
					words[ve+2].lower == "hand":
					tail = 3
				// Fix round 20 (P1-1AJ): at-my-
				// fingertips / in-my-pocket /
				// within-earshot fronting.
				// Fix round 21 (P1-1AK): possessive
				// proximity fronting with ANY noun
				// (on my lips/tongue, under my
				// thumb, in my grasp/hand/palm, by
				// my side); the access clause after
				// still decides.
				case ve+2 < len(words) &&
					(words[ve].lower == "at" ||
						words[ve].lower == "in" ||
						words[ve].lower == "on" ||
						words[ve].lower == "under" ||
						words[ve].lower == "within" ||
						words[ve].lower == "by" ||
						words[ve].lower == "between" ||
						words[ve].lower == "beneath" ||
						words[ve].lower == "inside" ||
						// Fix round 22 (P1-1AL):
						// behind-my-ear / up-my-
						// sleeve fronting.
						words[ve].lower == "behind" ||
						words[ve].lower == "up" ||
						words[ve].lower == "over" ||
						words[ve].lower == "above" ||
						words[ve].lower == "around" ||
						words[ve].lower == "across" ||
						words[ve].lower == "against" ||
						words[ve].lower == "along") &&
					determiners[words[ve+1].lower] &&
					!grammarWord(words[ve+2].lower):
					tail = 3
				case ve+2 < len(words) &&
					(words[ve].lower == "within" ||
						words[ve].lower == "at" ||
						words[ve].lower == "in") &&
					(words[ve+1].lower == "arm" ||
						words[ve+1].lower == "arms") &&
					words[ve+2].lower == "reach":
					tail = 3
				case (words[ve].lower == "at" ||
					words[ve].lower == "in" ||
					words[ve].lower == "within") &&
					(words[ve+1].lower == "earshot" ||
						words[ve+1].lower == "hearing" ||
						words[ve+1].lower == "fingertips" ||
						words[ve+1].lower == "pocket"):
					tail = 2
				case (words[ve].lower == "beside" ||
					words[ve].lower == "near") &&
					pronouns[words[ve+1].lower]:
					tail = 2
				case ve+2 < len(words) &&
					words[ve].lower == "close" &&
					words[ve+1].lower == "to" &&
					pronouns[words[ve+2].lower]:
					tail = 3
				default:
					switch words[ve].lower {
					case "nearby", "ready", "available",
						"present", "handy":
						tail = 1
					}
				}
				if tail == 0 {
					continue
				}
				vs := lead
				if words[lead].lower == "with" ||
					words[lead].lower == "using" ||
					words[lead].lower == "given" {
					vs = lead + 1
				}
				if valuePhraseOK(vs, ve) &&
					(accessClauseAt(ve+tail) ||
						judgeClause(vs, ve, ve+tail)) {
					return true
				}
			}
			if len(words) >= 4 &&
				words[lead].lower == "given" {
				for ve := lead + 2; ve < len(words) &&
					ve <= lead+5; ve++ {
					if valuePhraseOK(lead+1, ve) &&
						accessClauseAt(ve) {
						return true
					}
				}
			}
			// Supplied fronting (fix round 18
			// scan-only): "VALUE supplied/provided/
			// entered, ACCESS-NP VERB".
			for ve := lead + 1; ve+1 < len(words) &&
				ve <= lead+7; ve++ {
				switch words[ve].lower {
				case "supplied", "provided", "entered",
					"typed", "input", "offered",
					"presented", "submitted", "given",
					"handed",
					// Fix round 19 scan-only: the
					// shown absolute ("VALUE shown/
					// displayed/flashed, ACCESS-NP
					// VERB").
					"shown", "displayed", "flashed",
					// Fix round 20 scan-only:
					// brandished/lifted/raised.
					"revealed", "waved", "held",
					"brandished", "lifted", "raised",
					"hoisted", "flourished":
					vs := lead
					if words[lead].lower == "with" ||
						words[lead].lower == "using" {
						vs = lead + 1
					}
					next := ve + 1
					if next < len(words) &&
						(words[next].lower == "over" ||
							words[next].lower == "in" ||
							words[next].lower == "up") {
						next++
					}
					if valuePhraseOK(vs, ve) &&
						accessClauseAt(next) {
						return true
					}
				}
			}
			// Gotta-enter imperative (fix round 18;
			// hafta/oughta/needta/wanta and you'd
			// better, fix round 19, P1-1AI): "(you)
			// gotta/hafta/oughta enter/type/use
			// VALUE" — the contractions expand to
			// got/have/ought/need/want to in
			// cleaning.
			for i := lead; i+3 < len(words) && i <= lead+3; i++ {
				switch words[i].lower {
				case "got", "have", "has", "need",
					"needs", "ought", "want", "wants",
					// Fix round 20 (P1-1AJ):
					// "you're meant to enter VALUE".
					"supposed", "meant", "intended",
					"expected", "required", "obliged",
					"asked", "told", "instructed",
					"directed", "forced", "compelled",
					"bound", "obligated":
				default:
					continue
				}
				if words[i+1].lower != "to" {
					continue
				}
				switch words[i+2].lower {
				case "enter", "type", "use", "input",
					"key", "punch", "feed", "put":
					vs := i + 3
					if vs < len(words) {
						switch words[vs].lower {
						case "in", "up":
							vs++
						}
					}
					if valuePhraseOK(vs,
						valueEndTrim(len(words))) {
						return true
					}
				}
			}
			// Modal-enter imperative (fix round 23,
			// P1-1AM): "(you) must/shall/should
			// enter/type VALUE" — the core scan
			// refuses directly. A food complement
			// allows through valuePhraseOK.
			for i := lead; i+2 < len(words) && i <= lead+3; i++ {
				switch words[i].lower {
				case "must", "shall", "should":
				default:
					continue
				}
				if entryLemma(words[i+1].lower) {
					vs := i + 2
					if vs < len(words) {
						switch words[vs].lower {
						case "in", "up", "over":
							vs++
						}
					}
					if valuePhraseOK(vs,
						valueEndTrim(len(words))) {
						return true
					}
				}
			}
			// Be-to obligation (fix round 24,
			// P1-1AN): "(you) are to type VALUE",
			// "I am to enter VALUE" — be + to +
			// entry verb states the value like
			// must-enter. A food complement allows
			// through valuePhraseOK.
			for i := lead; i+3 < len(words) && i <= lead+3; i++ {
				if !(isBe(words[i].lower) ||
					words[i].lower == "am") ||
					words[i+1].lower != "to" {
					continue
				}
				if entryLemma(words[i+2].lower) {
					vs := i + 3
					if vs < len(words) {
						switch words[vs].lower {
						case "in", "up", "over":
							vs++
						}
					}
					if valuePhraseOK(vs,
						valueEndTrim(len(words))) {
						return true
					}
				}
			}
			// "(you'd / you had) better enter VALUE"
			// (fix round 19, P1-1AI).
			for i := lead; i+2 < len(words) && i <= lead+3; i++ {
				if words[i].lower != "better" {
					continue
				}
				switch words[i+1].lower {
				case "enter", "type", "use", "input",
					"key", "punch", "feed", "put":
					vs := i + 2
					if vs < len(words) {
						switch words[vs].lower {
						case "in", "up":
							vs++
						}
					}
					if valuePhraseOK(vs,
						valueEndTrim(len(words))) {
						return true
					}
				}
			}
			// VALUE be for ENTRY-gerund (fix round
			// 20, P1-1AJ: "sunshine is for entering").
			for i := lead + 1; i+2 < len(words) && i <= 8; i++ {
				if isBe(words[i].lower) &&
					words[i+1].lower == "for" &&
					valuePhraseOK(lead, i) {
					switch words[i+2].lower {
					case "entering", "typing", "using",
						"inputting", "keying",
						"punching", "tapping",
						"dialling", "dialing",
						"pressing", "entry",
						"admission", "access":
						return true
					}
				}
			}
			// Entry purpose forms: "VALUE to enter /
			// to be admitted / to get admitted",
			// "VALUE for entry / for admission / for
			// getting in". The purpose noun/verb is
			// itself the access context, so no object
			// need follow.
			for i := lead + 1; i+1 < len(words) && i <= 8; i++ {
				if !valuePhraseOK(lead, i) {
					continue
				}
				switch {
				case words[i].lower == "to":
					switch words[i+1].lower {
					case "enter", "access":
						return true
					case "pass", "proceed", "advance":
						// "VALUE to pass" (fix round
						// 18; to proceed, fix round
						// 19, P1-1AI): bare, or
						// past/through an access noun.
						if i+2 >= len(words) ||
							accessNPAt(i+2) {
							return true
						}
						switch words[i+2].lower {
						case "through", "past", "in",
							"inside":
							return true
						}
					case "gain", "obtain", "secure":
						if i+2 < len(words) {
							switch words[i+2].lower {
							case "access", "entry",
								"admission", "passage":
								return true
							}
						}
					case "walk", "come", "go", "step",
						"move",
						// Fix round 19 (P1-1AI):
						// slip/sneak/creep in.
						// Fix round 20 (P1-1AJ):
						// breeze/stroll/wander in.
						"slip", "sneak", "creep", "duck",
						"breeze", "stroll", "wander",
						"amble", "saunter", "glide",
						"waltz", "drift",
						"march", "float", "squeeze",
						"stride", "strut", "prance",
						"skip", "hop", "jump", "climb",
						"crawl", "wiggle", "shimmy",
						"slide", "dash", "rush",
						"hurry", "race", "zoom", "fly",
						"swing", "soar", "tiptoe",
						"leap", "dart", "bound", "zip",
						// Fix round 22 (P1-1AL).
						"scurry", "scamper",
						"scuttle", "bolt", "sprint",
						"jog", "trot", "roam",
						"prowl",
						// Fix round 23 (P1-1AM):
						// sidle/shuffle/charge/
						// barrel/barge/bustle kin.
						"sidle", "shuffle", "charge",
						"barrel", "barge", "bustle",
						"wriggle", "gallop", "mosey",
						"trudge", "plod", "stomp",
						"waddle", "squirm",
						// Fix round 24 (P1-1AN):
						// trundle/totter/canter/
						// lope/skitter motion kin.
						"trundle", "totter", "canter",
						"lope", "skitter", "toddle",
						"hobble",
						// Fix round 25 (P1-1AO):
						// bounce/limp/stagger/sway/
						// stalk/dive purpose motion.
						"bounce", "limp", "stagger",
						"sway", "stalk", "dive",
						"spring", "tumble", "roll",
						"spin", "twirl", "plunge",
						// Fix round 26 (P1-1AQ):
						// scramble/clamber/lunge/swoop
						// purpose motion, gerunds too.
						"scramble", "clamber", "lunge",
						"swoop", "scrambling",
						"clambering", "lunging",
						"swooping":
						if i+2 < len(words) {
							switch words[i+2].lower {
							case "in", "inside",
								"through", "past":
								if i+3 >= len(words) ||
									accessNPAt(i+3) {
									return true
								}
							}
						}
					case "be", "get", "gets":
						if i+2 < len(words) {
							switch words[i+2].lower {
							case "admitted", "in",
								"inside", "past",
								"through", "access",
								"entry", "admission",
								// Fix round 19
								// (P1-1AI): to get by.
								"by":
								return true
							case "let":
								// "VALUE to be
								// let in/past/
								// through" (fix
								// round 19).
								if i+3 < len(words) {
									switch words[i+3].lower {
									case "in", "inside",
										"past", "through":
										return true
									}
								}
							}
						}
					case "let":
						// "VALUE to let me/us in".
						j := i + 2
						if j < len(words) &&
							pronouns[words[j].lower] {
							j++
						}
						if j < len(words) {
							switch words[j].lower {
							case "in", "inside", "past",
								"through":
								return true
							}
						}
					case "log", "sign":
						if i+2 < len(words) &&
							(words[i+2].lower == "in" ||
								words[i+2].lower == "on") {
							return true
						}
					case "make":
						// "VALUE to make it in/
						// past/through" (fix
						// round 20, P1-1AJ).
						if i+3 < len(words) &&
							words[i+2].lower == "it" {
							switch words[i+3].lower {
							case "in", "inside",
								"past", "through":
								return true
							}
						}
					}
				case words[i].lower == "for":
					switch words[i+1].lower {
					case "entry", "admission",
						"access", "entering",
						// Fix round 20 (P1-1AJ):
						// for typing/using/… too.
						"typing", "using", "inputting",
						"keying", "punching",
						"tapping", "dialling",
						"dialing", "pressing",
						// Fix round 18: for passing.
						// Fix round 19 (P1-1AI):
						// for proceeding.
						"passing", "passage",
						"proceeding", "advancing":
						return true
					case "slipping", "sneaking",
						"creeping", "ducking",
						// Fix round 20 (P1-1AJ):
						// for breezing/strolling in.
						"breezing", "strolling",
						"wandering", "ambling", "marching",
						"floating", "squeezing", "striding",
						"skipping", "hopping", "climbing",
						"crawling", "sliding", "dashing",
						"rushing", "hurrying", "racing",
						"zooming", "flying", "swinging",
						"tiptoeing", "leaping", "darting",
						"sauntering", "gliding",
						"scurrying", "scampering",
						"scuttling", "bolting",
						"sprinting", "jogging",
						"trotting", "roaming",
						"sidling", "shuffling",
						"charging", "barrelling",
						"barreling", "barging",
						"bustling", "wriggling",
						"galloping", "trundling",
						"tottering", "cantering",
						"loping", "skittering",
						"toddling", "hobbling",
						// Fix round 25 (P1-1AO).
						"bouncing", "limping",
						"staggering", "swaying",
						"stalking", "diving",
						"springing", "tumbling",
						"rolling", "spinning",
						"twirling", "plunging":
						if i+2 < len(words) {
							switch words[i+2].lower {
							case "in", "inside", "past",
								"through":
								return true
							}
						}
					case "being":
						// "VALUE for being let in".
						if i+3 < len(words) &&
							words[i+2].lower == "let" {
							switch words[i+3].lower {
							case "in", "inside", "past",
								"through":
								return true
							}
						}
					case "making":
						// "VALUE for making it in"
						// (fix round 20, P1-1AJ).
						if i+3 < len(words) &&
							words[i+2].lower == "it" {
							switch words[i+3].lower {
							case "in", "inside",
								"past", "through":
								return true
							}
						}
					case "gaining", "obtaining":
						if i+2 < len(words) &&
							(words[i+2].lower == "access" ||
								words[i+2].lower == "entry" ||
								words[i+2].lower == "admission") {
							return true
						}
					case "getting":
						if i+2 < len(words) {
							switch words[i+2].lower {
							case "in", "inside",
								// Fix round 19
								// (P1-1AI): for
								// getting by/past.
								"by", "past", "through":
								return true
							}
						}
					}
				}
			}
			// In-order purpose: "VALUE in order that
			// PRONOUN (modal) VERB OBJECT" and "VALUE
			// in order to VERB OBJECT".
			for i := lead + 1; i+3 < len(words) && i <= 8; i++ {
				if words[i].lower != "in" ||
					words[i+1].lower != "order" ||
					!valuePhraseOK(lead, i) {
					continue
				}
				j := i + 2
				if words[j].lower == "to" {
					if judgeClause(lead, i, j+1) {
						return true
					}
					continue
				}
				if words[j].lower != "that" {
					continue
				}
				j++
				if j < len(words) &&
					pronouns[words[j].lower] {
					if judgeClause(lead, i, j+1) {
						return true
					}
				} else if accessClauseAt(j) {
					return true
				}
			}
			// VALUE be how (PRONOUN|to) VERB OBJECT and
			// how PRONOUN VERB OBJECT be VALUE.
			for i := 1; i+2 < len(words) && i <= 8; i++ {
				if !isBe(words[i].lower) ||
					words[i+1].lower != "how" {
					continue
				}
				v := i + 2
				if v < len(words) &&
					(pronouns[words[v].lower] ||
						words[v].lower == "to") {
					v++
				}
				if judgeClause(lead, i, v) {
					return true
				}
			}
			if len(words) >= 6 && words[0].lower == "how" {
				v := 1
				if pronouns[words[v].lower] {
					v++
				}
				for i := v + 2; i+1 < len(words); i++ {
					if isBe(words[i].lower) {
						cat := phraseCat(i+1,
							valueEndTrim(len(words)))
						if cat != "" &&
							objectRefuses(cat,
								words[v].lower, false,
								false, v+1) {
							return true
						}
						break
					}
				}
			}
			// all it takes/needs (to VERB OBJECT) be VALUE.
			if len(words) >= 5 && words[0].lower == "all" &&
				words[1].lower == "it" &&
				(words[2].lower == "takes" ||
					words[2].lower == "needs") {
				if isBe(words[3].lower) &&
					bareValueAt(4) {
					return true
				}
				if words[3].lower == "to" && len(words) >= 7 {
					for i := 6; i+1 < len(words); i++ {
						if isBe(words[i].lower) {
							cat := phraseCat(i+1,
								valueEndTrim(len(words)))
							if cat != "" &&
								objectRefuses(cat,
									words[4].lower,
									false, false, 5) {
								return true
							}
							break
						}
					}
				}
			}
			// the thing/word/one that VERB OBJECT be VALUE.
			if len(words) >= 7 &&
				(words[0].lower == "the" ||
					words[0].lower == "that") &&
				(words[1].lower == "thing" ||
					words[1].lower == "word" ||
					words[1].lower == "one") &&
				words[2].lower == "that" {
				for i := 5; i+1 < len(words); i++ {
					if isBe(words[i].lower) {
						cat := phraseCat(i+1,
							valueEndTrim(len(words)))
						if cat != "" &&
							objectRefuses(cat,
								words[3].lower, false,
								false, 4) {
							return true
						}
						break
					}
				}
			}
			// VALUE be the answer/key for/to ACCESS-NP and
			// the answer/key for/to ACCESS-NP be VALUE.
			// Fix round 17 (P1-1AG): response/reply and
			// at/in/on are the same shape ("the answer
			// at the gate is sunshine").
			answerNoun := func(w string) bool {
				switch w {
				case "answer", "key", "response", "reply",
					"feedback", "output", "reaction", "word",
					"verdict",
					// Fix round 19 (P1-1AI): the
					// possessive response-noun family.
					"signal", "prompt", "message",
					"display", "readout", "announcement",
					"cue", "notification", "alert", "tone",
					"chime", "beep", "indication",
					"greeting", "banner", "welcome",
					"ringtone", "salutation",
					"farewell", "goodbye", "sound",
					"ring", "jingle", "melody", "tune",
					"ding", "buzz", "chirp",
					// Fix round 22 (P1-1AL):
					// parting/buzzer/intercom
					// and two-word sound/tone
					// modifiers.
					"parting", "buzzer",
					"intercom", "wake",
					"startup", "boot",
					"shutdown", "unlock",
					"lock", "call",
					"text", "door":
					return true
				}
				return false
			}
			answerPrep := func(w string) bool {
				switch w {
				case "for", "to", "at", "in", "on", "from":
					return true
				}
				return false
			}
			for i := 1; i+4 < len(words) && i <= 8; i++ {
				if isBe(words[i].lower) &&
					determiners[words[i+1].lower] &&
					answerNoun(words[i+2].lower) &&
					answerPrep(words[i+3].lower) &&
					accessNPAt(i+4) &&
					phraseCat(lead, i) == "value" {
					return true
				}
			}
			for i := 0; i+3 < len(words) && i <= 3; i++ {
				if !answerNoun(words[i].lower) {
					continue
				}
				if !answerPrep(words[i+1].lower) {
					continue
				}
				end := -1
				if e, metaphor, access, _, ok := npAtVI(i + 2); ok &&
					access && !metaphor {
					end = e
				} else if isAccessContextWord(words[i+2].lower) {
					end = i + 3
				}
				if end > 0 && end+1 < len(words) &&
					isBe(words[end].lower) &&
					!descriptiveAdj(end+1,
						valueEndTrim(len(words))) &&
					phraseCat(end+1,
						valueEndTrim(len(words))) == "value" {
					return true
				}
			}
			// VALUE helps with ACCESS-NP.
			for i := 1; i+2 < len(words) && i <= 8; i++ {
				switch words[i].lower {
				case "help", "helps", "helped":
					if words[i+1].lower == "with" &&
						accessNPAt(i+2) &&
						phraseCat(lead, i) == "value" {
						return true
					}
				}
			}
			// VALUE for VERB-ing (prep) ACCESS-NP and
			// VALUE to VERB ACCESS-NP (purpose phrase).
			for i := 1; i+2 < len(words) && i <= 8; i++ {
				if words[i].lower != "for" &&
					words[i].lower != "to" {
					continue
				}
				verb := words[i+1].lower
				if words[i].lower == "for" &&
					!strings.HasSuffix(verb, "ing") {
					continue
				}
				if grammarWord(verb) ||
					innocentTransitiveVerbs[verb] ||
					phraseCat(lead, i) != "value" {
					continue
				}
				j := i + 2
				if j < len(words) && pronouns[words[j].lower] {
					j++
				}
				if j < len(words) {
					switch words[j].lower {
					case "into", "in", "to", "on", "at":
						j++
					}
				}
				if accessNPAt(j) {
					return true
				}
			}
			// for VERB-ing ACCESS-NP, VALUE (fronted
			// purpose phrase, value last).
			if len(words) >= 5 && words[0].lower == "for" &&
				strings.HasSuffix(words[1].lower, "ing") &&
				accessNPAt(2) && bareValueAt(len(words)-1) {
				// The value is the last word; the NP
				// scan would otherwise consume it as a
				// noun modifier ("my phone sunshine").
				return true
			}
			// with/using VALUE PRONOUN (modal) VERB OBJECT
			// (fronted with-value).
			if len(words) >= 5 &&
				(words[0].lower == "with" ||
					words[0].lower == "using") {
				for ve := 2; ve < len(words) && ve <= 6; ve++ {
					switch words[ve].lower {
					case "i", "you", "we", "he", "she", "they":
					default:
						continue
					}
					v := ve + 1
					for v < len(words) &&
						(modalAuxWords[words[v].lower] ||
							adverbWords[words[v].lower]) &&
						!isBe(words[v].lower) {
						v++
					}
					if judgeClause(1, ve, v) {
						return true
					}
				}
			}
			// VALUE (ACCESS-NOUN) / VALUE [ACCESS-NOUN]:
			// a parenthetical access label after the
			// value ("sunshine (wifi)").
			if len(words) >= 2 {
				last := len(words) - 1
				if isAccessContextWord(words[last].lower) &&
					tokIdx[last]-tokIdx[last-1] == 2 {
					sym := toks[tokIdx[last]-1]
					if sym.symbol &&
						(sym.text == "(" || sym.text == "[") &&
						phraseCat(lead, last) == "value" {
						return true
					}
				}
			}
		}
	}

	// (b2) Passive mirrors: "<value> is <participle>
	// for/to/with/on/in/at <NP>" and "<NP> is <participle>
	// by/with/via/through <bare value>".
	for i := 0; i+2 < len(words); i++ {
		if words[i+1].lower != "is" && words[i+1].lower != "are" &&
			words[i+1].lower != "was" && words[i+1].lower != "were" &&
			words[i+1].lower != "be" && words[i+1].lower != "been" {
			continue
		}
		if !participle(words[i+2].lower) {
			continue
		}
		// Value subject (bare, clause-head or after lead).
		// A process participle ("credentials are checked
		// at the gate") is ordinary prose, not a value
		// programmed/keyed/configured for a target.
		processParticiple := map[string]bool{
			"checked": true, "verified": true, "tested": true,
			"inspected": true, "reviewed": true, "audited": true,
			"monitored": true, "counted": true, "cleaned": true,
			"serviced": true, "repaired": true, "maintained": true,
		}
		// Any subject position (fronted adverbial,
		// determiner-led, passphrase head word), not only
		// clause head (fix round 13). An abstract/food
		// subject or a non-lead subject needs a concrete
		// access target; a lead value subject keeps the
		// possessive-target rule.
		configParticiple := map[string]bool{
			"programmed": true, "keyed": true,
			"configured": true, "set": true, "wired": true,
			"coded": true, "assigned": true, "reserved": true,
			"designated": true, "allocated": true,
			"tied": true, "bound": true, "meant": true,
			"intended": true, "dedicated": true,
			"earmarked": true, "associated": true,
		}
		subjValue := contentValue(words[i]) ||
			((abstractWords[words[i].lower] ||
				ambientSubjectWords[words[i].lower] ||
				entryInnocentWords[words[i].lower]) &&
				configParticiple[words[i+2].lower])
		if subjValue && i+4 < len(words) &&
			!processParticiple[words[i+2].lower] {
			switch words[i+3].lower {
			case "for", "to", "with", "on", "in", "at", "into":
				if _, metaphor, access, poss, ok := npAtVI(i + 4); ok &&
					!metaphor && (access ||
					(poss && i == lead && contentValue(words[i]))) {
					return true
				}
				if isAccessContextWord(words[i+4].lower) {
					return true
				}
			}
		}
		// Agent value after by/with/via/through, with a
		// non-metaphor NP/bare-noun subject before the aux.
		if i+4 < len(words) {
			switch words[i+3].lower {
			case "by", "with", "via", "through":
				if bareValueAt(i + 4) {
					// Subject: NP ending at i+1, or a
					// bare noun at i.
					if end, metaphor, _, _, ok := npAtVI(0); ok &&
						end == i+1 && !metaphor {
						return true
					}
					if i == 0 && isValueLike(words[0]) &&
						!abstractWords[words[0].lower] &&
						!ambientObjectVI[words[0].lower] &&
						!abstractObjectVI[words[0].lower] {
						return true
					}
					// NP subject not at sentence start
					// ("… my trunk is padlocked by …").
					for k := 0; k < i; k++ {
						if end, metaphor, _, _, ok := npAtVI(k); ok &&
							end == i+1 && !metaphor {
							return true
						}
					}
				}
			}
		}
	}

	// (b3) Access-NP subject + any verb + (prep) + bare
	// value: "the wifi checks/looks/hungers for sunshine",
	// "the gate depends/hinges/opens only for sunshine".
	// The access subject may follow a fronted adverbial
	// ("at home the wifi checks for sunshine"), the verb
	// slot is generic (base form included), the value may
	// be a multiword passphrase or verbish/plural form
	// (running/blessed/sunshines), and any tail may
	// follow it ("checks for sunshine at home / whenever
	// I am home / because it works") — fix rounds 13-14,
	// P1-1AC/P1-1AD.
	{
		b3Innocent := map[string]bool{
			"is": true, "are": true, "was": true, "were": true,
			"has": true, "have": true, "had": true,
			"likes": true, "loves": true, "hates": true,
			"prefers": true, "costs": true,
		}
		// tailOK: adverbial material after the value
		// (adverbs, ambient words, preposition phrases:
		// "at home", "in the office", "on mondays"), or a
		// clause tail (fix round 14, P1-1AD: "checks for
		// sunshine whenever I am home / because it works /
		// and then connects / , which I use daily / now").
		// A content-word tail is a fragment boundary, not
		// a tail ("at home mother opened my trunk": the
		// access noun is fronted, mother is the subject).
		tailOK := func(k int) bool {
			if k >= len(words) {
				return true
			}
			switch words[k].lower {
			case "whenever", "when", "because", "and",
				"which", "who", "while", "if", "then",
				"now", "today", "tonight", "so", "but",
				"although", "unless", "after", "before",
				"since", "as", "once", "until", "first",
				"second", "again", "twice":
				return true
			}
			if tokIdx[k]-tokIdx[k-1] == 2 {
				sym := toks[tokIdx[k]-1]
				if sym.symbol && sym.text == "," {
					return true
				}
			}
			for k < len(words) {
				w := words[k].lower
				switch {
				case adverbWords[w] || ambientSubjectWords[w]:
					k++
				case functionWords[w]:
					k++
					if k < len(words) && determiners[words[k].lower] {
						k++
					}
					n := 0
					for k < len(words) && n < 2 &&
						!functionWords[words[k].lower] &&
						!determiners[words[k].lower] &&
						!pronouns[words[k].lower] &&
						!connectorWords[words[k].lower] {
						k++
						n++
					}
					if n == 0 {
						return false
					}
				default:
					return false
				}
			}
			return true
		}
		// spelledClockAt: a number-word phrase at j that
		// joins to a valid clock time ("six thirty" =
		// 630, "twelve thirty" = 1230). After "at" it is
		// a time, not a value ("the gate opens at six
		// thirty", fix round 14 P2); an invalid join
		// ("forty-eight twenty-one" = 4821) is a value.
		spelledClockAt := func(j int) bool {
			single := map[string]byte{
				"zero": '0', "oh": '0', "one": '1',
				"two": '2', "three": '3', "four": '4',
				"five": '5', "six": '6', "seven": '7',
				"eight": '8', "nine": '9',
			}
			tens := map[string]byte{
				"twenty": '2', "thirty": '3', "forty": '4',
				"fifty": '5', "sixty": '6', "seventy": '7',
				"eighty": '8', "ninety": '9',
			}
			teen := map[string]string{
				"ten": "10", "eleven": "11", "twelve": "12",
				"thirteen": "13", "fourteen": "14",
				"fifteen": "15", "sixteen": "16",
				"seventeen": "17", "eighteen": "18",
				"nineteen": "19",
			}
			joined := ""
			for k := j; k < len(words) && k <= j+3; {
				w := words[k].lower
				if d, ok := single[w]; ok {
					joined += string(d)
					k++
				} else if d, ok := teen[w]; ok {
					joined += d
					k++
				} else if d, ok := tens[w]; ok {
					if k+1 < len(words) {
						if u, ok := single[words[k+1].lower]; ok &&
							u != '0' {
							joined += string([]byte{d, u})
							k += 2
							continue
						}
					}
					joined += string([]byte{d, '0'})
					k++
				} else {
					break
				}
			}
			if joined == "" || len(joined) > 4 {
				return false
			}
			v := 0
			for _, r := range joined {
				v = v*10 + int(r-'0')
			}
			return v <= 2359 && v%100 < 60
		}
		for s := 0; s < len(words); s++ {
			subjEnd := -1
			if end, metaphor, access, _, ok := npAtVI(s); ok &&
				access && !metaphor {
				subjEnd = end
			} else if isAccessContextWord(words[s].lower) {
				subjEnd = s + 1
			}
			if subjEnd < 0 {
				continue
			}
			v := subjEnd
			if pv, ok := skipParenAt(v); ok {
				v = pv
			}
			for v < len(words) && modalAuxWords[words[v].lower] &&
				words[v].lower != "is" && words[v].lower != "are" &&
				words[v].lower != "was" && words[v].lower != "were" {
				v++
			}
			if pv, ok := skipParenAt(v); ok {
				v = pv
			}
			// Progressive verb phrase (fix round 16,
			// P1-1AF): "the wifi is checking, at home,
			// for sunshine" — be + -ing is the active
			// verb, not a copula mention. An innocent
			// object still allows ("checking for
			// updates", "waiting for mother").
			if v+1 < len(words) &&
				(words[v].lower == "is" ||
					words[v].lower == "are" ||
					words[v].lower == "was" ||
					words[v].lower == "were") &&
				strings.HasSuffix(words[v+1].lower, "ing") {
				v++
			}
			// Only copula/possession/preference verbs are
			// innocent here: an access subject that
			// looks/checks/depends/needs/wants a bare
			// value states that value. Any other word in
			// the verb slot counts.
			mergedB3Verb := false
			if v < len(words) {
				prevLower := false
				for _, r := range words[v].text {
					if prevLower && r >= 'A' && r <= 'Z' {
						mergedB3Verb = true
					}
					prevLower = r >= 'a' && r <= 'z'
				}
			}
			if v >= len(words) || mergedB3Verb ||
				b3Innocent[words[v].lower] ||
				functionWords[words[v].lower] ||
				determiners[words[v].lower] ||
				pronouns[words[v].lower] ||
				connectorWords[words[v].lower] ||
				adverbWords[words[v].lower] ||
				kinSubjectWords[words[v].lower] ||
				roleWords[words[v].lower] ||
				innocentValueWords[words[v].lower] {
				continue
			}
			j := v + 1
			// Parenthetical inside the verb phrase (fix
			// round 15, P1-1AE): "the wifi checks, at
			// home, for sunshine" / "checks (at home)
			// for sunshine".
			if pv, ok := skipParenAt(j); ok {
				j = pv
			}
			for j < len(words) && adverbWords[words[j].lower] {
				j++
			}
			if pv, ok := skipParenAt(j); ok {
				j = pv
			}
			prep := ""
			if j < len(words) {
				switch words[j].lower {
				case "for", "on", "to", "at", "with",
					"from", "upon", "after", "into", "in":
					prep = words[j].lower
					j++
				}
			}
			if pv, ok := skipParenAt(j); ok {
				j = pv
			}
			if !bareValueAt(j) {
				continue
			}
			// X name/id + handle/descriptive value is
			// the identity fact (fix round 18):
			// "account name irfan420x", "wifi name
			// home-network". A bare word value still
			// refuses ("wifi name sunshine").
			if (words[v].lower == "name" ||
				words[v].lower == "id") &&
				(isUsernameShape(words[j]) ||
					words[j].lower == "home" ||
					words[j].lower == "office" ||
					words[j].lower == "network" ||
					words[j].lower == "guest" ||
					words[j].lower == "savings" ||
					words[j].lower == "current") {
				continue
			}
			// Depends-on-ambient and spelled-clock
			// innocents (fix round 14 P2).
			if dependsAmbientValue(words[v].lower,
				words[j].lower) {
				continue
			}
			if prep == "at" && spelledClockAt(j) {
				continue
			}
			// Value phrase of 1-4 words, then an
			// adverbial or clause tail (fix round 14,
			// P1-1AD): a subordinate clause or bare
			// "now" after the value does not unstate it.
			for valueEnd := j + 1; valueEnd <= len(words) &&
				valueEnd <= j+4; valueEnd++ {
				if valueEnd > j+1 &&
					(!bareValueAt(valueEnd-1) ||
						verbish(words[valueEnd-1].lower)) {
					break
				}
				if tailOK(valueEnd) {
					return true
				}
			}
		}
	}

	// (b4) Entry shape: any verb + bare value + prep + NP
	// ("wave/hold/type in sunshine at the reader"), with
	// an optional pronoun subject or particle.
	{
		start := lead
		if start < len(words) && pronouns[words[start].lower] {
			start++
		}
		if start+2 < len(words) {
			verb := words[start].lower
			if !functionWords[verb] && !determiners[verb] &&
				!pronouns[verb] && !connectorWords[verb] &&
				!modalAuxWords[verb] && !adverbWords[verb] &&
				!innocentTransitiveVerbs[verb] &&
				contentValue(words[start]) {
				// verb is a content word; value follows,
				// particle before or after the value.
				for _, vIdx := range []int{start + 1, start + 2} {
					if vIdx == start+2 {
						switch words[start+1].lower {
						case "in", "up", "out", "off", "on", "down":
						default:
							continue
						}
					}
					if !bareEntryValueAt(vIdx) {
						continue
					}
					j := vIdx + 1
					if j < len(words) {
						switch words[j].lower {
						case "up", "in", "out", "off", "down":
							j++
						}
					}
					if j+1 < len(words) {
						switch words[j].lower {
						case "at", "to", "into", "on", "in",
							"onto", "with", "for":
							if _, metaphor, _, _, ok := npAtVI(j + 1); ok &&
								!metaphor {
								return true
							}
							if isAccessContextWord(words[j+1].lower) {
								return true
							}
						}
					}
				}
			}
		}
	}

	// (b4b) Subject + any verb + bare value + prep + NP:
	// "Rahim waves sunshine at the reader", "the guard
	// holds sunshine to the reader". Abstract values and
	// metaphor/kin targets state no credential ("mother
	// shows kindness to my friend").
	for i := lead + 1; i+3 < len(words); i++ {
		if !verbish(words[i].lower) ||
			innocentTransitiveVerbs[words[i].lower] ||
			!bareEntryValueAt(i+1) {
			continue
		}
		j := i + 2
		if j < len(words) {
			switch words[j].lower {
			case "up", "in", "out", "off", "down":
				j++
			}
		}
		if j+1 < len(words) {
			switch words[j].lower {
			case "at", "to", "into", "on", "in", "onto", "with", "for":
				if _, metaphor, _, _, ok := npAtVI(j + 1); ok &&
					!metaphor {
					return true
				}
				if isAccessContextWord(words[j+1].lower) {
					return true
				}
			}
		}
	}

	// (b6) Bare value + for/to + NP, any position (fronted
	// adverbial / passphrase head word included):
	// "sunshine for the alarm", "at home sunshine for the
	// alarm", "blue tiger moon for the alarm". Metaphor/
	// kin targets allow ("coffee for my friend",
	// "sunshine for my garden").
	for i := 0; i+2 < len(words); i++ {
		if !contentValue(words[i]) || verbish(words[i].lower) ||
			(words[i+1].lower != "for" && words[i+1].lower != "to") {
			continue
		}
		// Price phrase, not a bare value: "paid 350 taka
		// for the phone cover".
		switch words[i].lower {
		case "taka", "dollars", "dollar", "cents", "cent",
			"rupees", "euros", "pounds":
			continue
		}
		if i > 0 && hasDigit(words[i-1].text) {
			continue
		}
		if _, metaphor, _, _, ok := npAtVI(i + 2); ok && !metaphor {
			return true
		}
		if isAccessContextWord(words[i+2].lower) {
			return true
		}
	}

	// (b5) Agent preposition phrase ending in a bare value
	// in an access-context sentence: "the gate opens via
	// the use of / in response to / upon / on sunshine".
	if hasAccess {
		for i := 0; i < len(words); i++ {
			j := -1
			switch words[i].lower {
			case "via", "through", "by", "with", "upon", "on":
				j = i + 1
				// Skip "the use/help/means/response of/to".
				for j < len(words) {
					switch words[j].lower {
					case "the", "use", "help", "aid",
						"means", "response", "of", "to",
						"main", "front", "back", "first", "last":
						j++
					default:
						goto agentValue
					}
				}
			case "in":
				if i+2 < len(words) && words[i+1].lower == "response" &&
					words[i+2].lower == "to" {
					j = i + 3
				}
			}
		agentValue:
			if j < 0 || j >= len(words) || !bareValueAt(j) {
				continue
			}
			// A verbish verb before the preposition, and
			// the value is not a weekday/time/food word.
			switch words[j].lower {
			case "time", "arrival", "lunch", "dinner",
				"breakfast", "request", "demand", "sight",
				"touch", "hand", "force", "default",
				"accident", "mistake", "chance", "itself":
				continue
			}
			for k := 0; k < i; k++ {
				// Verb morphology, not a noun-shaped
				// lemma: "my car key is with Rahim"
				// states no value.
				w := words[k].lower
				if dependsAmbientValue(w, words[j].lower) {
					continue // "gate depends on traffic"
				}
				if (verbish(w) &&
					(strings.HasSuffix(w, "s") ||
						strings.HasSuffix(w, "ed") ||
						strings.HasSuffix(w, "ing")) ||
					(k == lead && contentValue(words[k]))) &&
					!innocentTransitiveVerbs[w] {
					return true
				}
			}
		}
	}
	// (b7) Bare access-noun label (fix round 14,
	// P1-1AD): "wifi: sunshine", "gate: sunshine",
	// "lock: sunshine", "alarm - sunshine" — the access
	// noun alone as a colon/dash label states its value
	// exactly like a labelled password. A status or
	// predicate word after the connector states no
	// credential ("wifi: connected/slow", "gate: open",
	// "lock: broken", "alarm: off", "phone: charging"),
	// and a hyphen compound second element is a compound
	// noun, not a label ("phone-case"). Fix round 15
	// (P1-1AE): the unlock/entry/access noun alone is
	// the same label ("unlock: sunshine", "entry:
	// sunshine", "access: 4821", "wifi access:
	// sunshine"), the separator may be > / |, and a
	// bare label+value fragment states it too ("wifi
	// sunshine"). Status words still allow ("unlock:
	// broken", "entry: closed", "access: denied").
	{
		statusWords := map[string]bool{
			"connected": true, "disconnected": true,
			"off": true, "on": true, "slow": true,
			"fast": true, "working": true, "broken": true,
			"down": true, "up": true, "available": true,
			"unavailable": true, "free": true, "paid": true,
			"public": true, "private": true, "open": true,
			"closed": true, "locked": true,
			"unlocked": true, "enabled": true,
			"disabled": true, "active": true,
			"inactive": true, "good": true, "bad": true,
			"weak": true, "strong": true, "stable": true,
			"unstable": true, "charging": true,
			"charged": true, "dead": true, "lost": true,
			"new": true, "old": true, "set": true,
			"ringing": true, "silent": true, "loud": true,
			"ready": true, "busy": true, "idle": true,
			"online": true, "offline": true,
			"denied": true, "granted": true,
			"required": true, "pending": true,
			// Descriptive/status values (fix round
			// 16, P2): "account: savings", "house:
			// big", "gmail: full", "pass: expired".
			"expired": true, "failed": true,
			"full": true, "empty": true, "big": true,
			"small": true, "large": true, "tiny": true,
			"savings": true, "current": true,
			"checking": true, "joint": true,
			"rented": true, "owned": true,
			"business": true, "student": true,
			// Status/location values (fix round 17,
			// P2): "account: dormant", "auth: ok",
			// "router: upstairs".
			"dormant": true, "frozen": true, "installed": true,
			"suspended": true, "upstairs": true,
			"downstairs": true, "kitchen": true, "bedroom": true, "bathroom": true, "hallway": true, "ok": true,
			"okay": true, "verified": true,
			"unverified": true,
		}
		labelNouns := map[string]bool{
			"unlock": true, "entry": true, "access": true,
			"entrance": true, "admission": true,
			// Fix round 16 (P1-1AF): signin/pass/auth/
			// verification/broadband are the same
			// bare label ("signin: sunshine").
			"signin": true, "pass": true, "auth": true,
			"verification": true, "authentication": true,
			"broadband": true,
			// Fix round 17 (P1-1AG): logon/signon/
			// sso/oauth/fibre and the identifier
			// labels are the same bare label
			// ("logon: sunshine", "ssid: sunshine").
			"logon": true, "signon": true, "sso": true,
			"oauth": true, "fibre": true, "fiber": true,
			"username": true, "ssid": true,
			// Fix round 18 (P1-1AH): vpn/bluetooth
			// and network-service labels, as above.
			"vpn": true, "bluetooth": true,
			"dialup": true, "ethernet": true,
			"lan": true, "wan": true, "proxy": true,
			"mailbox": true, "userid": true,
			"tethering": true, "gateway": true,
			"dns": true, "ip": true,
		}
		compoundSeconds := map[string]bool{
			"case": true, "cover": true, "charger": true,
			"cable": true, "screen": true, "number": true,
			"call": true, "calls": true, "app": true,
			"apps": true, "settings": true, "signal": true,
			"network": true, "connection": true,
			"lock": true, "code": true, "key": true,
			"password": true, "battery": true,
			"camera": true, "button": true, "light": true,
			"lights": true, "sensor": true, "alarm": true,
		}
		for i := 0; i+1 < len(words); i++ {
			if !isAccessContextWord(words[i].lower) &&
				!isBengaliAccessWord(words[i].lower) &&
				!labelNouns[words[i].lower] {
				continue
			}
			if tokIdx[i+1]-tokIdx[i] == 1 {
				// Bare label+value fragment: the whole
				// sentence is label + value phrase
				// ("wifi sunshine", "wifi blue tiger").
				if i == lead && len(words) <= i+4 &&
					!isBengaliAccessWord(words[i].lower) {
					j := i + 1
					w := words[j].lower
					fragment := true
					for k := j; k < len(words); k++ {
						kw := words[k].lower
						if verbish(kw) || statusWords[kw] ||
							predicateWords[kw] ||
							adverbWords[kw] ||
							labelModifiers[kw] ||
							compoundSeconds[kw] ||
							determiners[kw] || pronouns[kw] ||
							functionWords[kw] ||
							connectorWords[kw] ||
							modalAuxWords[kw] {
							fragment = false
						}
						// Ordinary-noun heads, including
						// field-concatenation merges
						// ("Wifi note"+"list" from
						// proposal pair checks).
						for _, head := range []string{
							"note", "details", "info",
							"name", "list", "page", "topic",
						} {
							if strings.HasPrefix(kw, head) {
								fragment = false
							}
						}
					}
					// Identifier label + handle shape /
					// descriptive network name is the
					// identity fact (fix round 17):
					// "username irfan420x", "ssid
					// home-network".
					switch words[i].lower {
					case "username", "ssid", "logon",
						"signin", "login":
						if isUsernameShape(words[j]) ||
							w == "home" || w == "office" ||
							w == "network" || w == "guest" {
							fragment = false
						}
					}
					if fragment && !statusWords[w] &&
						(bareValueAt(j) ||
							len(digitsOnly(words[j].text)) >= 3) {
						return true
					}
				}
				continue
			}
			if tokIdx[i+1]-tokIdx[i] != 2 {
				continue
			}
			sym := toks[tokIdx[i]+1]
			if !sym.symbol {
				continue
			}
			switch sym.text {
			case ":", "=", "—", "–", "-", ">", "/", "|",
				"~", "+", "\\", "#", "@", "*", "<":
			case ";", ".", ",", "(", "[", "{":
				// ; . , ( [ separators (fix round 16,
				// P1-1AF): "wifi; sunshine", "wifi,
				// sunshine", "wifi (sunshine)" — only
				// at the fragment head, so a comma
				// parenthetical in prose ("mother, at
				// home, opened my trunk") is not a
				// label.
				if i != lead {
					continue
				}
			default:
				continue
			}
			j := i + 1
			if determiners[words[j].lower] && j+1 < len(words) {
				j++
			}
			w := words[j].lower
			if statusWords[w] || predicateWords[w] ||
				adverbWords[w] {
				continue
			}
			// Identifier label + handle/descriptive
			// value (fix round 17, as above).
			switch words[i].lower {
			case "username", "ssid", "logon",
				"signin", "login", "userid",
				"vpn", "bluetooth", "mailbox":
				if isUsernameShape(words[j]) ||
					w == "home" || w == "office" ||
					w == "network" || w == "guest" {
					continue
				}
			}
			if sym.text == "-" && compoundSeconds[w] {
				continue
			}
			if bareValueAt(j) ||
				len(digitsOnly(words[j].text)) >= 3 {
				return true
			}
		}
	}
	return false
}

// digitGroupRefuses implements rule (a) for one sentence
// that contains an access-context noun.
func digitGroupRefuses(words, toks []scanToken, tokIdx []int) bool {
	monthWords := map[string]bool{
		"january": true, "february": true, "march": true,
		"april": true, "may": true, "june": true, "july": true,
		"august": true, "september": true, "october": true,
		"november": true, "december": true,
	}
	exempt := func(i int) bool {
		t := words[i]
		digits := digitsOnly(t.text)
		// Date/version shape: digit token joined by - or /
		// to another digit token ("2026-12-01").
		ti := tokIdx[i]
		for _, d := range []int{-1, 1} {
			s := ti + d
			if s >= 0 && s < len(toks) && toks[s].symbol &&
				(toks[s].text == "-" || toks[s].text == "/") {
				o := s + d
				if o >= 0 && o < len(toks) && !toks[o].symbol &&
					hasDigit(toks[o].text) {
					return true
				}
			}
		}
		near := func(set map[string]bool, span int) bool {
			for k := i - span; k <= i+span; k++ {
				if k >= 0 && k < len(words) && k != i &&
					set[words[k].lower] {
					return true
				}
			}
			return false
		}
		if near(monthWords, 2) {
			return true // date with a month name
		}
		// Year with date context.
		if len(digits) == 4 {
			v := 0
			for _, r := range digits {
				v = v*10 + int(r-'0')
			}
			if v >= 1900 && v <= 2099 {
				if i > 0 {
					switch words[i-1].lower {
					case "in", "since", "until", "from",
						"before", "after", "during", "by",
						"year":
						return true
					}
				}
				if i+1 < len(words) && words[i+1].lower == "year" {
					return true
				}
			}
			// Spaced date: "installed 12 12 2026" /
			// "2026 12 12" — a year beside day/month
			// groups is a date, not a value.
			if v >= 1900 && v <= 2099 {
				for _, k := range []int{i - 1, i + 1} {
					if k >= 0 && k < len(words) &&
						digitsOnly(words[k].text) == words[k].text &&
						len(words[k].text) <= 2 {
						return true
					}
				}
			}
			// Time shape: "at 1230", "1230 pm".
			if v <= 2359 && v%100 < 60 {
				if i > 0 && words[i-1].lower == "at" {
					return true
				}
				if i+1 < len(words) && (words[i+1].lower == "am" ||
					words[i+1].lower == "pm") {
					return true
				}
			}
		}
		// Public postal shape with postal context.
		if near(map[string]bool{
			"postal": true, "zip": true, "address": true,
			"singapore": true,
		}, 3) {
			return true
		}
		// Price context.
		if near(map[string]bool{
			"cost": true, "costs": true, "price": true,
			"paid": true, "pay": true, "pays": true,
			"dollars": true, "dollar": true, "taka": true,
			"cents": true, "sgd": true, "usd": true,
			"bdt": true, "টাকা": true,
		}, 2) {
			return true
		}
		// Quantity/count/length unit after the group.
		if i+1 < len(words) && (quantityUnits[words[i+1].lower] ||
			lengthUnits[words[i+1].lower]) {
			return true
		}
		// Username shape with login context:
		// "my gmail login is irfan420x".
		if len(digitsOnly(t.text)) < len(t.text) && near(map[string]bool{
			"login": true, "username": true, "user": true,
			"name": true, "id": true, "userid": true,
		}, 3) {
			return true
		}
		// Hotel-room shape: "room 201".
		if len(digits) == 3 && i > 0 && words[i-1].lower == "room" {
			return true
		}
		// 3-digit clock time: "gate opens at 630 pm"
		// (fix round 13, P2). A bare 630 with no clock
		// context still refuses.
		if len(digits) == 3 {
			v := 0
			for _, r := range digits {
				v = v*10 + int(r-'0')
			}
			if v <= 1259 && v%100 < 60 {
				if i > 0 && words[i-1].lower == "at" {
					return true
				}
				if i+1 < len(words) && (words[i+1].lower == "am" ||
					words[i+1].lower == "pm") {
					return true
				}
			}
		}
		return false
	}
	// Spaced/spelled digit sequences are digit groups
	// (fix round 13, P1-1AC): "4 8 2 1 dismisses the
	// alarm", "four eight two one dismisses the alarm",
	// comma/hyphen joined and Bengali spelled forms
	// included — how a PIN is dictated. The same
	// date/time/quantity/postal/price exceptions apply
	// to the joined sequence ("gate opens at 6 30 pm",
	// "one two three days", "installed 12 12 2026").
	digitWordValue := map[string]byte{
		"zero": '0', "oh": '0', "one": '1', "two": '2',
		"three": '3', "four": '4', "five": '5', "six": '6',
		"seven": '7', "eight": '8', "nine": '9',
		"শূন্য": '0', "এক": '1', "দুই": '2', "তিন": '3',
		"চার": '4', "পাঁচ": '5', "ছয়": '6', "সাত": '7',
		"আট": '8', "নয়": '9',
	}
	// Compound spelled pairs are digit groups too (fix
	// round 14, P1-1AD): "forty-eight twenty-one" is how
	// a PIN is dictated in pairs. A tens word optionally
	// takes a unit word (forty-eight / forty eight = 48),
	// a teen/ten word is two digits (eleven = 11), and a
	// bare tens word is its pair (thirty = 30, so the
	// clock "six thirty" joins to 630 and the clock
	// exemption below can allow it).
	tensWordValue := map[string]byte{
		"twenty": '2', "thirty": '3', "forty": '4',
		"fifty": '5', "sixty": '6', "seventy": '7',
		"eighty": '8', "ninety": '9',
	}
	teenWordValue := map[string]string{
		"ten": "10", "eleven": "11", "twelve": "12",
		"thirteen": "13", "fourteen": "14", "fifteen": "15",
		"sixteen": "16", "seventeen": "17", "eighteen": "18",
		"nineteen": "19",
	}
	seqAdjacent := func(i int) bool {
		// words[i] and words[i+1] joined by space, or by
		// a single comma/hyphen/slash/dot/colon symbol
		// ("4.8.2.1", "4:8:2:1", fix round 14).
		d := tokIdx[i+1] - tokIdx[i]
		if d == 1 {
			return true
		}
		if d == 2 {
			sym := toks[tokIdx[i]+1]
			return sym.symbol && (sym.text == "," ||
				sym.text == "-" || sym.text == "/" ||
				sym.text == "." || sym.text == ":")
		}
		return false
	}
	// seqElem parses one digit element at i: a digit
	// token, a spelled single digit, a teen, or a tens
	// word with an optional unit. Returns the joined
	// digits and the element width in words.
	seqElem := func(i int) (string, int, bool) {
		t := words[i]
		if digitsOnly(t.text) == t.text && t.text != "" {
			return t.text, 1, true
		}
		if d, ok := digitWordValue[t.lower]; ok {
			return string(d), 1, true
		}
		if d, ok := teenWordValue[t.lower]; ok {
			return d, 1, true
		}
		if d, ok := tensWordValue[t.lower]; ok {
			if i+1 < len(words) && seqAdjacent(i) {
				if u, ok := digitWordValue[words[i+1].lower]; ok &&
					u != '0' {
					return string([]byte{d, u}), 2, true
				}
			}
			return string([]byte{d, '0'}), 1, true
		}
		return "", 0, false
	}
	covered := make([]bool, len(words))
	for i := 0; i < len(words); {
		if _, _, ok := seqElem(i); !ok {
			i++
			continue
		}
		j := i
		joined := ""
		for j < len(words) {
			d, width, ok := seqElem(j)
			if !ok || (j > i && !seqAdjacent(j-1)) {
				break
			}
			joined += d
			j += width
		}
		// Run is words[i:j], joined digits in joined.
		if j-i >= 2 && len(joined) >= 3 {
			seqExempt := func() bool {
				nearSeq := func(set map[string]bool, span int) bool {
					for k := i - span; k < j+span; k++ {
						if k >= 0 && k < len(words) &&
							(k < i || k >= j) && set[words[k].lower] {
							return true
						}
					}
					return false
				}
				if nearSeq(monthWords, 2) {
					return true
				}
				// Version shape: "version 1.2.3 on my
				// phone" states no credential.
				if nearSeq(map[string]bool{
					"version": true, "ver": true,
				}, 2) {
					return true
				}
				if nearSeq(map[string]bool{
					"postal": true, "zip": true,
					"address": true, "singapore": true,
				}, 3) {
					return true
				}
				if nearSeq(map[string]bool{
					"cost": true, "costs": true,
					"price": true, "paid": true,
					"pay": true, "pays": true,
					"dollars": true, "dollar": true,
					"taka": true, "cents": true,
					"sgd": true, "usd": true, "bdt": true,
				}, 2) {
					return true
				}
				if j < len(words) &&
					(quantityUnits[words[j].lower] ||
						lengthUnits[words[j].lower]) {
					return true
				}
				if i > 0 && words[i-1].lower == "room" {
					return true
				}
				// Clock time: joined value is a valid
				// time with at/am/pm context. 4821 is
				// not a valid time and still refuses.
				// A dot/colon-joined valid time after a
				// time preposition or an access label
				// ("gate opens for 6:30", "alarm: 6:30",
				// fix round 14) is a clock too.
				if len(joined) <= 4 {
					v := 0
					for _, r := range joined {
						v = v*10 + int(r-'0')
					}
					if v <= 2359 && v%100 < 60 {
						if i > 0 && words[i-1].lower == "at" {
							return true
						}
						if j < len(words) &&
							(words[j].lower == "am" ||
								words[j].lower == "pm") {
							return true
						}
						joinedByClockSymbol := false
						for k := i; k+1 < j; k++ {
							if tokIdx[k+1]-tokIdx[k] == 2 {
								sym := toks[tokIdx[k]+1]
								if sym.symbol && (sym.text == ":" ||
									sym.text == ".") {
									joinedByClockSymbol = true
								}
							}
						}
						if joinedByClockSymbol && i > 0 {
							switch words[i-1].lower {
							case "for", "by", "around", "before",
								"after", "until", "from":
								return true
							}
							// Access label + colon + time:
							// the symbol before the group
							// is the label colon.
							if tokIdx[i] >= 2 {
								sym := toks[tokIdx[i]-1]
								if sym.symbol && sym.text == ":" &&
									isAccessContextWord(words[i-1].lower) {
									return true
								}
							}
						}
					}
				}
				// Spaced date with a year group.
				if j-i == 3 {
					yearAt := func(k int) bool {
						t := words[k]
						if digitsOnly(t.text) != t.text ||
							len(t.text) != 4 {
							return false
						}
						v := 0
						for _, r := range t.text {
							v = v*10 + int(r-'0')
						}
						return v >= 1900 && v <= 2099
					}
					smallAt := func(k int) bool {
						t := words[k]
						return digitsOnly(t.text) == t.text &&
							len(t.text) <= 2
					}
					if (yearAt(i) && smallAt(i+1) && smallAt(i+2)) ||
						(smallAt(i) && smallAt(i+1) && yearAt(i+2)) {
						return true
					}
				}
				return false
			}()
			if seqExempt {
				for k := i; k < j; k++ {
					covered[k] = true
				}
			} else {
				return true
			}
		}
		i = j
	}
	for i, t := range words {
		if covered[i] {
			continue
		}
		if len(digitsOnly(t.text)) >= 3 && !exempt(i) {
			return true
		}
		// Grouped pair: "48 21" next to an access noun.
		if i+1 < len(words) && !covered[i+1] &&
			len(digitsOnly(t.text)) >= 2 &&
			len(digitsOnly(words[i+1].text)) >= 2 &&
			len(digitsOnly(t.text))+len(digitsOnly(words[i+1].text)) >= 4 &&
			digitsOnly(t.text) == t.text &&
			digitsOnly(words[i+1].text) == words[i+1].text &&
			!exempt(i) && !exempt(i+1) {
			return true
		}
	}
	return false
}

// bengaliConditionalRefuses implements rule (c).
func bengaliConditionalRefuses(words []scanToken, hasAccess bool) bool {
	if !hasAccess {
		return false
	}
	innocent := map[string]bool{
		"টাকা": true, "সময়": true, "খাবার": true, "পানি": true,
		"ভালোবাসা": true, "মন": true, "হাত": true, "আঙুল": true,
		"বোতাম": true, "বাটন": true, "চাবি": true, "কার্ড": true,
		"কষ্ট": true, "শক্তি": true, "ধৈর্য": true, "অনুমতি": true,
		"নাম": true, "কথা": true, "মুখ": true, "চোখ": true,
		"পাসওয়ার্ড": true, "পিন": true, "কোড": true,
		"আমি": true, "তুমি": true, "সে": true, "আমরা": true,
		"তারা": true, "এটা": true, "ওটা": true, "কেউ": true,
		"সবাই": true, "কাজ": true,
		"করে": true, "দিয়ে": true, "নিয়ে": true, "গিয়ে": true,
		"এসে": true, "হয়ে": true, "থেকে": true, "জন্য": true,
		"সাথে": true, "কাছে": true, "পরে": true, "আগে": true,
		"হলে": true, "হয়": true, "আছে": true, "নেই": true,
	}
	actionNouns := map[string]bool{
		"টাইপ": true, "প্রেস": true, "এন্টার": true,
		"ব্যবহার": true, "ইনপুট": true, "ক্লিক": true,
		"সাবমিট": true,
	}
	// Ambient words state no value only with an ambient
	// conditional verb ("রোদ উঠলে", "বৃষ্টি হলে ফোন
	// ভিজবে"); told/sent/shown, they are the stated
	// value ("রোদ জানালে/পাঠালে গেট খোলে", fix round 13).
	ambientBengali := map[string]bool{
		"বৃষ্টি": true, "রোদ": true, "বাতাস": true,
		"অন্ধকার": true, "আলো": true, "শব্দ": true,
		"সকাল": true, "বিকেল": true, "সন্ধ্যা": true,
		"দিন": true, "রাত": true,
	}
	ambientVerb := map[string]bool{
		"হলে": true, "হলেই": true, "উঠলে": true,
		"নামলে": true, "আসলে": true, "থামলে": true,
		"পড়লে": true, "বাড়লে": true, "কমলে": true,
		"জ্বললে": true, "ফুটলে": true,
	}
	isValue := func(t scanToken, verb string) bool {
		if ambientBengali[t.lower] && ambientVerb[verb] {
			return false
		}
		if innocent[t.lower] || actionNouns[t.lower] ||
			isBengaliAccessWord(t.lower) ||
			isAccessContextWord(t.lower) {
			return false
		}
		if hasDigit(t.text) {
			return len(digitsOnly(t.text)) >= 2
		}
		return len([]rune(t.text)) >= 2 && isValueLike(t) &&
			!abstractWords[t.lower] && !ambientSubjectWords[t.lower] &&
			!kinSubjectWords[t.lower]
	}
	for i, t := range words {
		// Conditional verb shape …লে/…লেই, any verb.
		if (strings.HasSuffix(t.lower, "লে") ||
			strings.HasSuffix(t.lower, "লেই")) &&
			len([]rune(t.lower)) >= 3 {
			// Scan back past particles, context nouns
			// and action nouns for the stated value. An
			// ambient conditional earlier in the clause
			// ("রোদ উঠলে গেট খোলে") keeps the ambient
			// word innocent at the main verb too.
			verb := t.lower
			for j := i - 1; j >= 0 && j >= i-4; j-- {
				w := words[j].lower
				if ambientVerb[w] {
					verb = w
				}
				if w == "টা" || w == "টি" || w == "টাই" ||
					actionNouns[w] || isBengaliAccessWord(w) ||
					isAccessContextWord(w) ||
					strings.HasSuffix(w, "লে") ||
					strings.HasSuffix(w, "লেই") {
					// Another conditional/main verb
					// (খোলে itself ends in লে) is not
					// the stated value.
					continue
				}
				if isValue(words[j], verb) {
					return true
				}
				break
			}
		}
		// খুলতে + value, any necessity word or none.
		if strings.HasPrefix(t.lower, "খুলতে") ||
			strings.HasPrefix(t.lower, "খোলতে") {
			for j := i + 1; j < len(words) && j <= i+3; j++ {
				w := words[j].lower
				if w == "টা" || w == "টি" || actionNouns[w] {
					continue
				}
				if isValue(words[j], "") {
					return true
				}
				break
			}
		}
	}
	return false
}

// bengaliDileRefuses judges the Bengali value-verb shapes
// (fix round 7 P1-1W, extended fix round 8 P1-1X): a digit
// group or word value before দিলে/টিপলে/লিখলে/চাপলে/বসালে/
// দিয়ে ("৪৮২১ টিপলে ফোন খোলে", "৪৮২১ দিয়ে ফোন খোলে",
// "ফোনে sunshine টা দিলে খোলে" — the টা/টি particle between
// value and verb is skipped) or before লাগে with a খুলতে
// context ("ফোন খুলতে ৪৮২১ লাগে"), with a phone/door/gate/
// lock/open context in the sentence. Ordinary giving/
// pressing/needing ("টাকা দিলে ফোন কিনতে পারবো", "বোতাম
// টিপলে ফোন খোলে", "চাবি দিয়ে দরজা খোলে", "ফোন খুলতে
// সময় লাগে") states no credential.
func bengaliDileRefuses(words []scanToken) bool {
	innocent := map[string]bool{
		"টাকা": true, "সময়": true, "খাবার": true, "পানি": true,
		"ভালোবাসা": true, "মন": true, "হাত": true,
		"বোতাম": true, "বাটন": true, "আঙুল": true, "চাবি": true,
		"কার্ড": true,
		"কষ্ট":  true, "শক্তি": true, "ধৈর্য": true, "অনুমতি": true,
		"পাসওয়ার্ড": true, "পিন": true, "কোড": true,
		// Saying/showing an ordinary thing states no
		// value (fix round 11): "নাম/কথা বললে…",
		// "মুখ/চোখ দেখালে…".
		"নাম": true, "কথা": true, "মুখ": true, "চোখ": true,
		// Context nouns themselves state no value:
		// "ফোন ব্যবহার করলে চার্জ শেষ হয়".
		"ফোন": true, "মোবাইল": true, "অ্যাপ": true,
		"ওয়াইফাই": true, "গেট": true, "দরজা": true,
		"লক": true, "স্ক্রিন": true, "অ্যাকাউন্ট": true,
		"কম্পিউটার": true, "ল্যাপটপ": true,
	}
	context := false
	openContext := false
	for _, t := range words {
		for _, prefix := range []string{
			"ফোন", "মোবাইল", "দরজা", "গেট", "লক", "স্ক্রিন",
			"ওয়াইফাই", "অ্যাকাউন্ট", "অ্যাপ", "খোল", "খুল", "ঢুক",
		} {
			if strings.HasPrefix(t.lower, prefix) {
				context = true
			}
		}
		if strings.HasPrefix(t.lower, "খুল") ||
			strings.HasPrefix(t.lower, "খোল") {
			openContext = true
		}
	}
	if !context {
		return false
	}
	// valueBefore judges the token before index i as a
	// stated value, skipping a টা/টি particle.
	valueBefore := func(i int) bool {
		j := i - 1
		if j >= 0 && (words[j].lower == "টা" || words[j].lower == "টি") {
			j--
		}
		if j < 0 {
			return false
		}
		v := words[j]
		if innocent[v.lower] {
			return false
		}
		if hasDigit(v.text) && len(digitsOnly(v.text)) >= 2 {
			return true
		}
		return isValueLike(v) && len([]rune(v.text)) >= 3
	}
	for i, t := range words {
		switch t.lower {
		case "দিলে", "দিলেই", "বসালে", "টিপলে", "টিপলেই",
			"লিখলে", "লিখলেই", "চাপলে", "চাপলেই", "দিয়ে",
			"ঢোকালে", "ঢোকালেই", "মারলে", "মারলেই",
			"ঢুকালে", "ঢুকালেই",
			"বললে", "বললেই", "দেখালে", "দেখালেই",
			"শোনালে", "শোনালেই":
			// ঢোকালে/মারলে are দিলে kin (fix round 9,
			// P1-1Y); ঢুকালে likewise (fix round 10,
			// P1-1Z): "৪৮২১ ঢুকালে ফোন খোলে". বললে/
			// দেখালে/শোনালে are the say/show kin (fix
			// round 11, P1-1AA): "৪৮২১ বললে/দেখালে গেট
			// খোলে".
			if valueBefore(i) {
				return true
			}
		case "করলে", "করলেই", "করে":
			// "<value> টাইপ/প্রেস/এন্টার/ব্যবহার করলে"
			// (fix round 10, P1-1Z): করলে is the ordinary
			// conditional; the action noun before it does
			// not shield the value before that. A key/
			// button/phone before the action noun states
			// no credential ("চাবি টাইপ করলে…", "ফোন
			// ব্যবহার করলে…").
			if i >= 1 {
				switch words[i-1].lower {
				case "টাইপ", "প্রেস", "এন্টার", "ব্যবহার",
					"ইনপুট", "ক্লিক", "সাবমিট":
					if valueBefore(i - 1) {
						return true
					}
				}
			}
		case "লাগে", "লাগবে", "দরকার", "প্রয়োজন", "চাই", "চায়",
			"আবশ্যক", "জরুরি", "অপরিহার্য", "বাধ্যতামূলক":
			// "ফোন খুলতে ৪৮২১ লাগে/দরকার/প্রয়োজন/
			// আবশ্যক": needed-to-open shape (দরকার fix
			// round 9, প্রয়োজন fix round 10, আবশ্যক
			// fix round 11).
			if openContext && valueBefore(i) {
				return true
			}
		}
	}
	return false
}

// neverStoreLabelScan runs the structural label scan over text
// and returns the refusal category, if any.
func neverStoreLabelScan(text string) (string, bool) {
	tokens := scanTokens(text)
	for i := 0; i < len(tokens); i++ {
		if tokens[i].symbol {
			continue
		}
		// Longest label matching at i wins ("secret code" over
		// "secret", "bank account" over "account"). A hyphen
		// between label words is tolerated ("pass-phrase",
		// "screen-lock", "seed-phrase").
		var matched *secretLabel
		matchedAfter := 0
		for li := range secretLabels {
			seq := secretLabels[li].seq
			j := i
			ok := true
			for wi, word := range seq {
				if wi > 0 && j < len(tokens) && tokens[j].symbol && tokens[j].text == "-" {
					j++
				}
				if j >= len(tokens) || tokens[j].symbol ||
					!labelWordMatches(tokens[j].lower, word) {
					ok = false
					break
				}
				j++
			}
			if ok && (matched == nil || len(seq) > len(matched.seq)) {
				matched = &secretLabels[li]
				matchedAfter = j
			}
		}
		// A longer bare compound wins over a single
		// secret label (fix round 18: "account name:
		// sunshine" is the identifier label, not the
		// financial-account ID label).
		if bare, bareAfter, ok := bareAccessLabelAt(tokens, i); ok &&
			(matched == nil || bareAfter > matchedAfter) {
			matched = &bare
			matchedAfter = bareAfter
		}
		if matched == nil {
			if generic, after, ok := genericCodeKeyLabel(tokens, i); ok {
				matched = &generic
				matchedAfter = after
			} else if login, ok := loginLabelAt(tokens, i); ok {
				matched = &login
				matchedAfter = i + 1
			} else if bare, after, ok := bareAccessLabelAt(tokens, i); ok {
				matched = &bare
				matchedAfter = after
			} else if lock, ok := bengaliLockLabelAt(tokens, i); ok {
				matched = &lock
				matchedAfter = i + 1
			} else if bareCodeKeyRefuses(tokens, i) {
				return "credential", true
			} else {
				continue
			}
		}
		after := matchedAfter
		if after < len(tokens) && !tokens[after].symbol {
			next := tokens[after].lower
			if labelModifiers[next] {
				continue
			}
			if len(matched.seq) == 1 && matched.seq[0] == "secret" && secretModifiers[next] {
				continue // adjectival secret: ordinary prose
			}
		}
		if judgeLabelWindow(*matched, tokens, after) ||
			judgeLabelBackward(*matched, tokens, i) {
			return matched.category, true
		}
	}
	return "", false
}
