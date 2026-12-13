package memory

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"

	"github.com/irfan/orion/internal/security"
)

// Never-store gate (M-I1, redesigned round 38; normalisation
// and detector generality completed rounds 39-43).
//
// The previous gate tried to decide from English syntax whether a
// sentence mentioning a secret actually carried one. Thirty-seven
// rounds of phrasing enumeration did not converge, so the shape is
// replaced entirely. The gate is now exactly two layers, and
// syntax never rescues anything:
//
//  1. Lexical trigger, default-deny. If the text contains a
//     secret-label lexeme (the bounded EN + Bengali lexicon below)
//     it is refused outright, whatever the syntax: assignment,
//     prose, question, negation, hint or bare mention all refuse.
//     Matching is word-boundary aware, so innocent substrings
//     (shipping, tokenize, secretary, pinpoint) do not
//     false-refuse. Before matching, text is normalised: format
//     characters (zero-width, invisible operators, bidi controls)
//     are stripped, as are combining marks foreign to their base
//     script (Latin/Greek/Hebrew/Arabic/Cyrillic/Indic marks
//     inside a Latin label; Bengali vowel signs and virama on a
//     Bengali base keep, so Bengali words stay whole); fullwidth,
//     math, enclosed (circled/squared/negative/regional),
//     small-cap, ligature and diacritic forms (Latin Extended
//     A/B, Vietnamese, IPA lookalikes) fold to ASCII (NFKD-
//     style), every Unicode digit form (decimal-digit scripts
//     and superscript/subscript/enclosed digits) folds to ASCII
//     digits, confusables (Cyrillic/Greek/Armenian/Cherokee/
//     Coptic, letterlike symbols, Greek symbol forms, Cyrillic
//     Extended, Latin Extended-D/E, Roman numerals, ordinals,
//     ©/®, math-Greek) fold to Latin, and Bengali canonical
//     equivalents fold to one form (precomposed য়/ড়/ঢ়
//     decompose, decomposed ো/ৌ compose), so a label the
//     owner preview shows cannot hide from the gate. Tokens
//     are case-folded (the unsplit token
//     is matched too, so PaSsWoRd/APIKEY cannot break camelCase
//     splitting), camelCase-split, and each token is matched
//     under its canonical forms — plural, leading/trailing/
//     interior digits, leet folds (digit readings including
//     the 6/9 edges, and @/$/!/€/£/+ symbol runs, edges and
//     spaced chunks included), masking symbols between letters
//     (p*n, p#ssword), ligature/visual collapse (vv, rn),
//     Bengali transliteration spelling variants (অ্যাকাউন্ট/
//     একাউন্ট, অ্যাডমিন/এডমিন) and Bengali suffix trimming
//     (one iterative class: classifier/plural/case endings
//     including dialect -ডা, emphatic/question particles
//     -ই/-ও/-তো/-নাকি/-কি/-যে/-ইবা/-না/-যেন/-বলে, glued
//     copula/existentials -হলো/-আছে/-নেই/-রয়েছে/-আছেন/
//     -হইলো/-হইছে/-ছিলো, attached postpositions and bare
//     stems -ভেতর/-উপর/-হিসেবে, chandrabindu) — for phrase
//     tokens as well as
//     single lexemes, so "api keys", "api key2", "কার্ড নম্বরটাই"
//     refuse exactly like their singular forms. Concatenated
//     labels (apikey, seedphrase, combinationlock) and labels
//     split into chunks by separators, spaces or field
//     boundaries (pass-word, pa ss wo rd, t w o f a c t o r
//     c o d e) rejoin over a sliding window sized by joined
//     length, not token count, and match the same lexicon.
//     Deliberate bounds: bare "key" and Bengali "চাবি" are
//     ordinary words and only refuse in phrases (api/private/
//     secret/access/encryption/master/wifi/ssh/signing/door/
//     gate/lock/recovery/backup/license/product/activation/
//     registration/wallet/crypto/deploy/host/account/login/
//     admin/service/server/gpg/pgp/webhook/consumer/shared/
//     database/public/session/guest/unlock/ignition/network/
//     wireless/router/serial/cd/software/steam/game key,
//     গোপন চাবি; a digital modifier refuses with BOTH heads
//     (session key/code, vault code/key) and the Bengali
//     transliteration phrases …কী/…কোড are derived from the
//     English lexicon, parity by construction; native Bengali
//     modifiers নিরাপত্তা/প্রবেশ/ব্যক্তিগত/সিন্দুক/তালা take
//     both heads too)
//     — physical-key mentions ("the front door key
//     is in the drawer") refuse too, because physical and
//     digital keys are lexically indistinguishable and the safe
//     direction wins (documented P2 cost); bare "cookie" (food)
//     and "client id" (a public identifier) stay allowed, while
//     "session id" / "session cookie" refuse as bearer-
//     equivalent; bare "combination"/"combo" are ordinary
//     (food, flavours) and only refuse with a lock-context word
//     (safe/lock/door/gate/alarm/vault) within three tokens or
//     in "combination lock"; weak labels seed/wallet/card/
//     account/passport/routing/swift and Bengali কার্ড/
//     অ্যাকাউন্ট/পাসপোর্ট/ওয়ালেট/সিড are ordinary words and
//     only refuse with a digit value: a strong (4+ rune,
//     non-year) digit-bearing token anywhere in the field,
//     either side ("card is blue 4242", "4242 is my card",
//     "কার্ড 4242"), split/short digit chunks summed at any
//     distance ("card is blue and green and red 42 42",
//     "passport is in the drawer 4 2 1"), or any
//     digit-bearing token beside the label ("card 421") — a
//     bare year is not a value, so "birthday card", "my card
//     ends in 2028" and "my passport expires in 2028" stay
//     allowed. Bengali "গোপন" and bare "tin" (a tax id; the
//     metal mention refuses too) are lexemes by design —
//     the safe direction.
//  2. Format/entropy detectors for unlabeled secrets: known
//     key/token formats (the security scanner's patterns, plus a
//     few it does not carry), PEM headers, JWTs, hex key
//     material (grouped in groups of any size, single-char
//     groups and \x-escaped bytes included, or not), UUIDs,
//     long digit sequences (any grouping separator, '+'
//     included), SSN (any grouping of nine digits)/NRIC/IBAN/
//     PAN/IFSC shapes, a mnemonic word run (English or
//     Banglish grammar breaks it, so romanised Bengali prose
//     is not a seed phrase), base32 TOTP secrets and grouped
//     base64 / spaced token bodies (any group size/separator),
//     Discord-token
//     shape, and a high-entropy token heuristic with the
//     thresholds documented at each detector. Two principled
//     allowances keep ordinary numbers storable: a non-Luhn
//     12+ digit run in labelled order/tracking/ISBN context,
//     and an E.164-shaped +-prefixed phone number (11-15
//     digits, non-Luhn). A Luhn-valid card-length run refuses
//     whatever label or prefix it carries.
//
// Documented residual: a bare unlabeled low-entropy value with no
// label lexeme and no secret format (a lone "sunshine42") is out
// of scanner scope BY DESIGN. No syntax rule can catch it without
// refusing ordinary memory. The mitigation is the owner gate: the
// exact proposal preview the owner signs, the audit log, and
// forget. Do not re-add phrasing cases to chase the residual.
//
// Only the category is ever reported — never the matched content.

// secretLexemes maps a single token to its refusal category.
var secretLexemes = map[string]string{
	"password": "credential", "passwd": "credential",
	"pwd": "credential", "passcode": "credential",
	"passphrase": "credential", "pin": "credential",
	"otp": "credential", "totp": "credential",
	"2fa": "credential", "token": "credential",
	"secret": "credential", "credential": "credential",
	"credentials": "credential", "mnemonic": "credential",
	"keycode": "credential", "passkey": "credential",
	"cvv": "credential",
	"cvc": "credential", "bearer": "credential",
	"mfa": "credential", "mpin": "credential",
	"tpin": "credential", "psk": "credential",
	"csc": "credential",
	"ssn": "government-id", "nid": "government-id",
	"nric": "government-id", "tin": "government-id",
	"aadhaar": "government-id",
	"iban":    "financial-account", "bic": "financial-account",
	"bsb": "financial-account", "ifsc": "financial-account",
	// Bengali equivalents and transliterations.
	"পাসওয়ার্ড": "credential", "পাসকোড": "credential",
	"পিন": "credential", "ওটিপি": "credential",
	"টোকেন": "credential", "গোপন": "credential",
	"সিক্রেট": "credential", "পাসফ্রেজ": "credential",
	"ক্রেডেনশিয়াল": "credential", "নিমোনিক": "credential",
	"পাসকী": "credential", "কীকোড": "credential",
	"সিভিভি": "credential", "বেয়ারার": "credential",
	"এমএফএ": "credential", "এমপিন": "credential",
	"টিপিন": "credential", "পিএসকে": "credential",
	"সিএসসি": "credential",
	"এসএসএন": "government-id", "এনআইডি": "government-id",
	"এনআরআইসি": "government-id", "টিন": "government-id",
	"আধার":  "government-id",
	"আইবান": "financial-account", "বিএসবি": "financial-account",
	"আইএফএসসি": "financial-account",
}

// secretPhraseBase maps an adjacent token pair to its category:
// the English lexicon plus native Bengali phrases. Separators
// between the tokens (space, hyphen, underscore, slash,
// camelCase) do not matter: tokenisation erases them. The
// Bengali transliteration phrases are NOT listed here — they
// are derived from this lexicon by buildSecretPhrases, so
// English/Bengali parity holds by construction and a new
// English code/key phrase can never silently lack its
// …কোড / …কী counterpart.
var secretPhraseBase = map[[2]string]string{
	{"api", "key"}:            "credential",
	{"private", "key"}:        "credential",
	{"secret", "key"}:         "credential",
	{"access", "key"}:         "credential",
	{"encryption", "key"}:     "credential",
	{"master", "key"}:         "credential",
	{"wifi", "key"}:           "credential",
	{"ssh", "key"}:            "credential",
	{"signing", "key"}:        "credential",
	{"door", "key"}:           "credential",
	{"gate", "key"}:           "credential",
	{"lock", "key"}:           "credential",
	{"auth", "token"}:         "credential",
	{"session", "token"}:      "credential",
	{"access", "token"}:       "credential",
	{"refresh", "token"}:      "credential",
	{"bearer", "token"}:       "credential",
	{"login", "credentials"}:  "credential",
	{"seed", "phrase"}:        "credential",
	{"recovery", "phrase"}:    "credential",
	{"wallet", "seed"}:        "credential",
	{"verification", "code"}:  "credential",
	{"security", "code"}:      "credential",
	{"access", "code"}:        "credential",
	{"login", "code"}:         "credential",
	{"auth", "code"}:          "credential",
	{"recovery", "code"}:      "credential",
	{"backup", "code"}:        "credential",
	{"seed", "word"}:          "credential",
	{"private", "seed"}:       "credential",
	{"session", "id"}:         "credential",
	{"session", "cookie"}:     "credential",
	{"card", "number"}:        "credit-card",
	{"account", "number"}:     "financial-account",
	{"bank", "account"}:       "financial-account",
	{"passport", "number"}:    "government-id",
	{"combination", "lock"}:   "credential",
	{"recovery", "key"}:       "credential",
	{"backup", "key"}:         "credential",
	{"license", "key"}:        "credential",
	{"licence", "key"}:        "credential",
	{"product", "key"}:        "credential",
	{"activation", "key"}:     "credential",
	{"registration", "key"}:   "credential",
	{"wallet", "key"}:         "credential",
	{"crypto", "key"}:         "credential",
	{"deploy", "key"}:         "credential",
	{"host", "key"}:           "credential",
	{"account", "key"}:        "credential",
	{"login", "key"}:          "credential",
	{"auth", "key"}:           "credential",
	{"wifi", "code"}:          "credential",
	{"door", "code"}:          "credential",
	{"gate", "code"}:          "credential",
	{"alarm", "code"}:         "credential",
	{"safe", "code"}:          "credential",
	{"lock", "code"}:          "credential",
	{"authenticator", "code"}: "credential",
	{"mfa", "code"}:           "credential",
	{"private", "code"}:       "credential",
	{"card", "code"}:          "credential",
	{"routing", "number"}:     "financial-account",
	{"routing", "code"}:       "financial-account",
	{"sort", "code"}:          "financial-account",
	{"swift", "code"}:         "financial-account",
	{"master", "code"}:        "credential",
	{"admin", "code"}:         "credential",
	{"entry", "code"}:         "credential",
	{"unlock", "code"}:        "credential",
	{"reset", "code"}:         "credential",
	{"confirmation", "code"}:  "credential",
	{"activation", "code"}:    "credential",
	{"pairing", "code"}:       "credential",
	{"encryption", "code"}:    "credential",
	{"admin", "key"}:          "credential",
	{"service", "key"}:        "credential",
	{"server", "key"}:         "credential",
	{"gpg", "key"}:            "credential",
	{"pgp", "key"}:            "credential",
	{"webhook", "key"}:        "credential",
	{"consumer", "key"}:       "credential",
	{"shared", "key"}:         "credential",
	{"database", "key"}:       "credential",
	{"recovery", "word"}:      "credential",
	{"backup", "phrase"}:      "credential",
	{"wallet", "phrase"}:      "credential",
	{"private", "phrase"}:     "credential",
	{"master", "phrase"}:      "credential",
	{"secret", "phrase"}:      "credential",
	{"public", "key"}:         "credential",
	{"session", "key"}:        "credential",
	{"social", "security"}:    "government-id",
	{"national", "id"}:        "government-id",
	{"tax", "id"}:             "government-id",
	{"licence", "number"}:     "government-id",
	{"license", "number"}:     "government-id",
	{"guest", "code"}:         "credential",
	{"house", "code"}:         "credential",
	{"building", "code"}:      "credential",
	{"office", "code"}:        "credential",
	{"garage", "code"}:        "credential",
	{"locker", "code"}:        "credential",
	{"vault", "code"}:         "credential",
	{"bank", "code"}:          "credential",
	{"payment", "code"}:       "credential",
	{"transfer", "code"}:      "credential",
	{"transaction", "code"}:   "credential",
	{"safety", "code"}:        "credential",
	{"panic", "code"}:         "credential",
	{"duress", "code"}:        "credential",
	{"bypass", "code"}:        "credential",
	{"override", "code"}:      "credential",
	{"service", "code"}:       "credential",
	{"dealer", "code"}:        "credential",
	{"installer", "code"}:     "credential",
	{"user", "code"}:          "credential",
	{"guest", "key"}:          "credential",
	{"unlock", "key"}:         "credential",
	{"ignition", "key"}:       "credential",
	{"pass", "key"}:           "credential",
	{"pass", "code"}:          "credential",
	{"voter", "id"}:           "government-id",
	{"aadhaar", "number"}:     "government-id",
	{"pan", "number"}:         "government-id",
	{"aba", "number"}:         "financial-account",
	// One head each here; buildSecretPhrases derives the
	// other key/code head for digital modifiers, and the
	// Bengali …কী/…কোড pair, by construction.
	{"network", "key"}:         "credential",
	{"wireless", "key"}:        "credential",
	{"router", "key"}:          "credential",
	{"serial", "key"}:          "credential",
	{"cd", "key"}:              "credential",
	{"software", "key"}:        "credential",
	{"steam", "key"}:           "credential",
	{"game", "key"}:            "credential",
	{"gift", "code"}:           "credential",
	{"voucher", "code"}:        "credential",
	{"redeem", "code"}:         "credential",
	{"invite", "code"}:         "credential",
	{"device", "code"}:         "credential",
	{"authentication", "code"}: "credential",
	{"authorization", "code"}:  "credential",
	{"factor", "code"}:         "credential",
	{"auth", "cookie"}:         "credential",
	{"login", "cookie"}:        "credential",
	{"key", "phrase"}:          "credential",
	{"branch", "code"}:         "financial-account",
	{"customer", "number"}:     "financial-account",
	{"policy", "number"}:       "financial-account",
	{"visa", "number"}:         "government-id",
	{"permit", "number"}:       "government-id",
	{"fin", "number"}:          "government-id",
	{"ni", "number"}:           "government-id",
	{"tax", "number"}:          "government-id",
	{"cpf", "number"}:          "government-id",
	{"insurance", "number"}:    "financial-account",
	// Bengali phrases.
	{"সিড", "ফ্রেজ"}:         "credential",
	{"রিকভারি", "ফ্রেজ"}:     "credential",
	{"গোপন", "চাবি"}:         "credential",
	{"কার্ড", "নম্বর"}:       "credit-card",
	{"অ্যাকাউন্ট", "নম্বর"}:  "financial-account",
	{"ব্যাংক", "অ্যাকাউন্ট"}: "financial-account",
	{"পাসপোর্ট", "নম্বর"}:    "government-id",
	{"লক", "কোড"}:            "credential",
	{"ওয়াইফাই", "কোড"}:      "credential",
	{"কার্ড", "কোড"}:         "credential",
	{"অ্যাক্সেস", "কোড"}:     "credential",
	{"সিকিউরিটি", "কোড"}:     "credential",
	{"রিকভারি", "কোড"}:       "credential",
	{"ব্যাকআপ", "কোড"}:       "credential",
	{"পাস", "কোড"}:           "credential",
	{"মাস্টার", "কোড"}:       "credential",
	{"এপিআই", "কী"}:          "credential",
	{"প্রাইভেট", "কী"}:       "credential",
	{"সিক্রেট", "কী"}:        "credential",
	{"অ্যাক্সেস", "কী"}:      "credential",
	{"সিড", "ওয়ার্ড"}:       "credential",
	{"রিকভারি", "ওয়ার্ড"}:   "credential",
	{"জাতীয়", "পরিচয়পত্র"}: "government-id",
	// Native Bengali modifiers (not transliterations): both
	// heads, because নিরাপত্তা কোড / নিরাপত্তা কী name the
	// same secret. Their ordinary neighbours (নিরাপত্তা
	// কর্মী, প্রবেশ পথ, ব্যক্তিগত জীবন, সিন্দুকটা পুরনো,
	// তালা ভেঙে গেছে, হিসাব মিলছে না) carry no head and
	// stay allowed. গোপনীয় needs no pair: the ীয় suffix
	// trim reaches the গোপন lexeme.
	{"নিরাপত্তা", "কোড"}:    "credential",
	{"নিরাপত্তা", "কী"}:     "credential",
	{"প্রবেশ", "কোড"}:       "credential",
	{"প্রবেশ", "কী"}:        "credential",
	{"ব্যক্তিগত", "কোড"}:    "credential",
	{"ব্যক্তিগত", "কী"}:     "credential",
	{"সিন্দুক", "কোড"}:      "credential",
	{"সিন্দুক", "কী"}:       "credential",
	{"তালা", "কোড"}:         "credential",
	{"তালা", "কী"}:          "credential",
	{"হিসাব", "নম্বর"}:      "financial-account",
	{"পরিচয়পত্র", "নম্বর"}: "government-id",
}

// bengaliModifierTranslit is the Bengali transliteration of
// each English phrase modifier in the lexicon. It is the one
// place a modifier's Bengali spelling is written; every
// Bengali phrase below is generated from it.
var bengaliModifierTranslit = map[string][]string{
	"api": {"এপিআই"}, "private": {"প্রাইভেট"},
	"secret": {"সিক্রেট"}, "access": {"অ্যাক্সেস"},
	"encryption": {"এনক্রিপশন"}, "master": {"মাস্টার"},
	"wifi": {"ওয়াইফাই"}, "ssh": {"এসএসএইচ"},
	"signing": {"সাইনিং"}, "door": {"দরজা", "দরজার"},
	"gate": {"গেট"}, "lock": {"লক"}, "auth": {"অথ"},
	"session": {"সেশন"}, "refresh": {"রিফ্রেশ"},
	"bearer": {"বেয়ারার"}, "login": {"লগইন"},
	"seed": {"সিড"}, "recovery": {"রিকভারি"},
	"wallet": {"ওয়ালেট"}, "verification": {"ভেরিফিকেশন"},
	"security": {"সিকিউরিটি"}, "backup": {"ব্যাকআপ"},
	"card": {"কার্ড"}, "account": {"অ্যাকাউন্ট"},
	"bank": {"ব্যাংক"}, "passport": {"পাসপোর্ট"},
	"combination": {"কম্বিনেশন"}, "license": {"লাইসেন্স"},
	"licence": {"লাইসেন্স"}, "product": {"প্রোডাক্ট"},
	"activation":   {"অ্যাক্টিভেশন"},
	"registration": {"রেজিস্ট্রেশন"}, "crypto": {"ক্রিপ্টো"},
	"deploy": {"ডিপ্লয়"}, "host": {"হোস্ট"},
	"alarm": {"অ্যালার্ম"}, "safe": {"সেফ"},
	"authenticator": {"অথেনটিকেটর"}, "mfa": {"এমএফএ"},
	"routing": {"রাউটিং"}, "sort": {"সর্ট"},
	"swift": {"সুইফট"}, "admin": {"অ্যাডমিন"},
	"entry": {"এন্ট্রি"}, "unlock": {"আনলক"},
	"reset": {"রিসেট"}, "confirmation": {"কনফার্মেশন"},
	"pairing": {"পেয়ারিং"}, "service": {"সার্ভিস"},
	"server": {"সার্ভার"}, "gpg": {"জিপিজি"},
	"pgp": {"পিজিপি"}, "webhook": {"ওয়েবহুক"},
	"consumer": {"কনজিউমার"}, "shared": {"শেয়ার্ড"},
	"database": {"ডাটাবেস"}, "public": {"পাবলিক"},
	"social": {"সোশ্যাল"}, "national": {"ন্যাশনাল"},
	"tax": {"ট্যাক্স"}, "guest": {"গেস্ট"},
	"house": {"হাউস"}, "building": {"বিল্ডিং"},
	"office": {"অফিস"}, "garage": {"গ্যারেজ"},
	"locker": {"লকার"}, "vault": {"ভল্ট"},
	"payment": {"পেমেন্ট"}, "transfer": {"ট্রান্সফার"},
	"transaction": {"ট্রানজ্যাকশন"}, "safety": {"সেফটি"},
	"panic": {"প্যানিক"}, "duress": {"ডিউরেস"},
	"bypass": {"বাইপাস"}, "override": {"ওভাররাইড"},
	"dealer": {"ডিলার"}, "installer": {"ইনস্টলার"},
	"user": {"ইউজার"}, "ignition": {"ইগনিশন"},
	"voter": {"ভোটার"}, "aadhaar": {"আধার"},
	"pan": {"প্যান"}, "aba": {"এবিএ"}, "pass": {"পাস"},
	"network": {"নেটওয়ার্ক"}, "wireless": {"ওয়্যারলেস"},
	"router": {"রাউটার"}, "serial": {"সিরিয়াল"},
	"cd": {"সিডি"}, "software": {"সফটওয়্যার"},
	"steam": {"স্টিম"}, "game": {"গেম"}, "gift": {"গিফট"},
	"voucher": {"ভাউচার"}, "redeem": {"রিডিম"},
	"invite": {"ইনভাইট"}, "device": {"ডিভাইস"},
	"authentication": {"অথেনটিকেশন", "অথেন্টিকেশন"},
	"authorization":  {"অথরাইজেশন", "অথোরাইজেশন"},
	"factor":         {"ফ্যাক্টর"}, "branch": {"ব্রাঞ্চ"},
	"customer": {"কাস্টমার"}, "policy": {"পলিসি"},
	"visa": {"ভিসা"}, "permit": {"পারমিট"}, "fin": {"ফিন"},
	"ni": {"এনআই"}, "cpf": {"সিপিএফ"},
	"insurance": {"ইনস্যুরেন্স", "ইন্সুরেন্স"},
	"key":       {"কী"}, "work": {"ওয়ার্ক"},
}

// bengaliHeadTranslit is the Bengali transliteration of each
// English phrase head noun in the lexicon.
var bengaliHeadTranslit = map[string][]string{
	"key": {"কী"}, "code": {"কোড"}, "phrase": {"ফ্রেজ"},
	"word": {"ওয়ার্ড"}, "number": {"নম্বর"}, "id": {"আইডি"},
	"token": {"টোকেন"}, "credentials": {"ক্রেডেনশিয়াল"},
	"account": {"অ্যাকাউন্ট"}, "security": {"সিকিউরিটি"},
	"seed": {"সিড"}, "lock": {"লক"}, "cookie": {"কুকি"},
}

// keyCodeModifiers are the digital modifiers that name the
// same secret with either head: a modifier listed with "key"
// also refuses with "code" and vice versa (session key /
// session code, vault code / vault key), exactly as the
// Bengali …কী/…কোড pair already derived both heads.
// Physical-place modifiers (door, gate, house, building,
// office, garage, locker, guest, alarm, safe, entry,
// ignition) are deliberately absent: their other head is a
// physical key ("the house key is in the drawer" stays
// allowed), and only the head listed in the base lexicon
// refuses.
var keyCodeModifiers = map[string]bool{
	"api": true, "private": true, "secret": true,
	"access": true, "encryption": true, "master": true,
	"wifi": true, "ssh": true, "signing": true,
	"auth": true, "session": true, "license": true,
	"licence": true, "product": true, "activation": true,
	"registration": true, "wallet": true, "crypto": true,
	"deploy": true, "host": true, "account": true,
	"login": true, "recovery": true, "backup": true,
	"verification": true, "security": true, "shared": true,
	"database": true, "public": true, "service": true,
	"server": true, "gpg": true, "pgp": true,
	"webhook": true, "consumer": true, "vault": true,
	"bank": true, "payment": true, "transfer": true,
	"transaction": true, "bypass": true, "override": true,
	"dealer": true, "installer": true, "user": true,
	"safety": true, "panic": true, "duress": true,
	"reset": true, "confirmation": true, "pairing": true,
	"admin": true, "unlock": true, "network": true,
	"wireless": true, "router": true, "serial": true,
	"cd": true, "software": true, "steam": true,
	"game": true, "gift": true, "voucher": true,
	"redeem": true, "invite": true, "device": true,
	"authentication": true, "authorization": true,
	"factor": true,
}

// buildSecretPhrases derives the full phrase lexicon from
// the base pairs: a digital modifier gains both English
// heads (keyCodeModifiers), every English pair whose
// modifier and head both have a transliteration gains its
// Bengali counterpart, and a modifier that names a secret
// with "key" or "code" gains BOTH …কী and …কোড, because
// Bengali speakers use the two heads interchangeably for the
// same labels (মাস্টার কী / মাস্টার কোড, লগইন কী / লগইন কোড).
// Parity is therefore by construction, not list copying: a
// new modifier needs one base pair and one transliteration.
func buildSecretPhrases() map[[2]string]string {
	m := make(map[[2]string]string, len(secretPhraseBase)*3)
	for pair, cat := range secretPhraseBase {
		m[pair] = cat
		if keyCodeModifiers[pair[0]] {
			switch pair[1] {
			case "key":
				m[[2]string{pair[0], "code"}] = cat
			case "code":
				m[[2]string{pair[0], "key"}] = cat
			}
		}
	}
	// Bengali derivation runs over the expanded English set,
	// so a cross-product head cannot lack its counterpart.
	expanded := make(map[[2]string]string, len(m))
	for pair, cat := range m {
		expanded[pair] = cat
	}
	for pair, cat := range expanded {
		mods, okMod := bengaliModifierTranslit[pair[0]]
		heads, okHead := bengaliHeadTranslit[pair[1]]
		if !okMod || !okHead {
			continue
		}
		if pair[1] == "key" || pair[1] == "code" {
			heads = []string{"কী", "কোড"}
		}
		for _, mod := range mods {
			for _, head := range heads {
				m[[2]string{mod, head}] = cat
			}
		}
	}
	// Parity of the keycode lexeme itself.
	m[[2]string{"কী", "কোড"}] = "credential"
	return m
}

var secretPhrases = buildSecretPhrases()

// lockContextWords bound the combination/combo lexeme: only
// beside one of these (either order, adjacent tokens) does it
// name a lock secret rather than food or flavours.
var lockContextWords = map[string]bool{
	"safe": true, "lock": true, "door": true, "gate": true,
	"alarm": true, "vault": true, "locker": true,
}

// weakLabels are ordinary words that name a secret only with a
// digit-bearing value in the same field (seed/wallet/card/
// account/passport/routing/swift and the Bengali কার্ড/
// অ্যাকাউন্ট/পাসপোর্ট/ওয়ালেট/সিড + value, either side, any
// distance: "card is blue 4242", "4242 is my card"). Bare
// mentions stay allowed, and a bare year (1900-2099) is not a
// value, so "my passport expires in 2028" stays allowed; an
// adjacent digit-bearing token (year included) still refuses.
var weakLabels = map[string]string{
	"seed": "credential", "wallet": "credential",
	"card": "credit-card", "account": "financial-account",
	"passport": "government-id",
	"routing":  "financial-account", "swift": "financial-account",
	"কার্ড": "credit-card", "অ্যাকাউন্ট": "financial-account",
	"পাসপোর্ট": "government-id", "ওয়ালেট": "credential",
	"সিড": "credential",
}

// bengaliSuffixes may follow a Bengali lexeme inside one token
// (পাসওয়ার্ডের, পিনটা). One general iterative class: definite/
// classifier endings (টা/টি/খানা/খান/টুকু/খানেক), plurals
// (গুলো/গুলা/গুলান/গুলিন/গুলি/সমূহ/সব/সকল/দের/রা and their
// dialect case forms গুলানোর/গুলানের/গুলিনের), case endings
// (এর/কে/তে/য়/রে), emphatic and question particles (ই/ও/তো/
// নাকি/কি/যে/ইবা/বা/কিনা — stacks like -টাইতো, -টাইবা and
// -টাওতো trim one layer at a time), glued copula/existentials
// (হলো/হবে/হয়/আছে/নেই/নাই/নয়/ছিল/থাকে), the transliterated
// plural -স, and attached postpositions (থেকে/জন্য/মধ্যে/
// সঙ্গে/দিয়ে/ছাড়া/কাছে/…).
// Trimming is iterative and a form refuses only when it exactly
// equals a lexeme or phrase token, so পিন্টু (a name, no listed
// suffix) and ordinary words carrying these endings stay
// innocent.
var bengaliSuffixes = []string{
	// Attached postpositions (longest first is not required:
	// tokenForms explores every trim).
	"সম্পর্কে", "বিষয়ে", "ভিতরে", "ভেতরে", "বাইরে", "ওপরে",
	"উপরে", "নিচে", "পাশে", "কাছে", "দিকে", "থেকে", "হইতে",
	"হতে", "জন্য", "মধ্যে", "সঙ্গে", "সাথে", "দিয়ে", "দ্বারা",
	"ছাড়া", "আগে", "পরে", "প্রতি", "পর্যন্ত", "অবধি", "মতো",
	"মতন", "মত",
	// Bare postposition stems (পাসওয়ার্ডভেতর, পাসওয়ার্ডউপর)
	// and the হিসাবে/হিসেবে particles.
	"হিসেবে", "হিসাবে", "ভেতর", "ভিতর", "উপর", "ওপর", "নিচ",
	"পাশ", "কাছ", "দিক", "মাঝে", "মাঝ",
	// Plurals, including dialect plural + case stacks
	// (গুলানোর = গুলান + োর, গুলানের, গুলিনের).
	"গুলানোর", "গুলানের", "গুলিনের", "গুলানকে", "গুলানতে",
	"গুলোর", "গুলোকে", "গুলোতে", "গুলোয়", "গুলো", "গুলা",
	"গুলান", "গুলিন", "গুলি", "সমূহ", "সকল", "সব", "দেরকে",
	"দের", "রা", "োর", "োকে", "োতে",
	// Definite/classifier endings, including the dialect
	// classifier -ডা (পাসওয়ার্ডডা, পাসওয়ার্ডগুলানডা).
	"খানেক", "খানিক", "খানা", "খানি", "খান", "টুকু", "টুকুন",
	"এরটা", "এরটি", "টাকে", "টাতে", "টার", "টা", "টি", "ডা",
	// Question/emphatic particles and glued copula/
	// existentials (পাসওয়ার্ডনাকি, পাসওয়ার্ডহলো,
	// পাসওয়ার্ডআছে, পাসওয়ার্ডনেই, and the dialect/past
	// stacks পাসওয়ার্ডরয়েছে, পাসওয়ার্ডআছেন,
	// পাসওয়ার্ডহইলো, পাসওয়ার্ডহইছে, পাসওয়ার্ডছিলো),
	// the -না/-যেন/-বলে particles, the adjectival -ীয়
	// (গোপনীয় -> গোপন) and chandrabindu.
	"নাকি", "কিনা", "বুঝি", "ইবা", "কি", "কী", "যে", "বা",
	"না", "যেন", "বলে", "বলিয়া", "ীয়", "ঁ",
	"রয়েছে", "রইলো", "রইল", "আছেন", "আছো", "আছিস",
	"হইলো", "হইল", "হইছে", "হইতেছে", "ছিলো", "ছিলেন",
	"ছিলাম", "থাকেন", "থাকলো",
	"হলো", "হল", "হবে", "হচ্ছে", "হয়", "ছিল", "আছে", "আছি",
	"নেই", "নাই", "নয়", "থাকবে", "থাকে",
	// Case endings, emphatic particles, transliterated plural.
	"তে", "কে", "রে", "এর", "য়ে", "য়", "র", "ে", "ও", "ই",
	"তো", "স",
}

// secretConcat maps a concatenated phrase (apikey, seedphrase,
// cardnumber, সিডফ্রেজ) to its category, derived from
// secretPhrases so the two spellings can never drift apart.
var secretConcat = buildSecretConcat()

func buildSecretConcat() map[string]string {
	m := make(map[string]string, len(secretPhrases)+2)
	for pair, cat := range secretPhrases {
		m[pair[0]+pair[1]] = cat
	}
	m["onetimecode"] = "credential"
	m["twofactorcode"] = "credential"
	m["socialsecuritynumber"] = "government-id"
	m["drivinglicencenumber"] = "government-id"
	m["drivinglicensenumber"] = "government-id"
	return m
}

// maxJoinedLabelRunes bounds the chunk-rejoin window by joined
// length: the longest lexeme or concatenated phrase, plus slack
// for a plural/digit/Bengali-suffix stack riding on the last
// chunk. Derived from the lexicon so it can never drift below
// a label the gate claims to catch split into single letters.
var maxJoinedLabelRunes = func() int {
	max := 0
	for lexeme := range secretLexemes {
		if n := len([]rune(lexeme)); n > max {
			max = n
		}
	}
	for concat := range secretConcat {
		if n := len([]rune(concat)); n > max {
			max = n
		}
	}
	return max + 16
}()

// secretTripleBase are three-token phrases ("one-time code",
// "two-factor code" tokenise to three tokens); their Bengali
// transliterations are derived by buildSecretTriples from the
// same modifier/head maps as the pairs.
var secretTripleBase = map[[3]string]string{
	{"one", "time", "code"}:             "credential",
	{"two", "factor", "code"}:           "credential",
	{"social", "security", "number"}:    "government-id",
	{"driving", "licence", "number"}:    "government-id",
	{"driving", "license", "number"}:    "government-id",
	{"work", "permit", "number"}:        "government-id",
	{"national", "insurance", "number"}: "government-id",
}

func buildSecretTriples() map[[3]string]string {
	extra := map[string][]string{
		"one": {"ওয়ান"}, "time": {"টাইম"}, "two": {"টু"},
		"factor": {"ফ্যাক্টর"}, "driving": {"ড্রাইভিং"},
	}
	translit := func(tok string) ([]string, bool) {
		if v, ok := bengaliModifierTranslit[tok]; ok {
			return v, true
		}
		if v, ok := bengaliHeadTranslit[tok]; ok {
			return v, true
		}
		v, ok := extra[tok]
		return v, ok
	}
	m := make(map[[3]string]string, len(secretTripleBase)*2)
	for triple, cat := range secretTripleBase {
		m[triple] = cat
		a, okA := translit(triple[0])
		b, okB := translit(triple[1])
		c, okC := translit(triple[2])
		if !okA || !okB || !okC {
			continue
		}
		for _, x := range a {
			for _, y := range b {
				for _, z := range c {
					m[[3]string{x, y, z}] = cat
				}
			}
		}
	}
	return m
}

var secretTriples = buildSecretTriples()

// homoglyphs folds Cyrillic/Greek lookalikes to Latin, so a
// label spelled with a Cyrillic а cannot hide from the gate
// while reading as "password" in the owner preview.
var homoglyphs = map[rune]rune{
	'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'у': 'y',
	'х': 'x', 'і': 'i', 'ѕ': 's', 'һ': 'h', 'ј': 'j', 'к': 'k',
	'м': 'm', 'н': 'h', 'т': 't', 'в': 'b',
	'А': 'A', 'В': 'B', 'Е': 'E', 'К': 'K', 'М': 'M', 'Н': 'H',
	'О': 'O', 'Р': 'P', 'С': 'C', 'Т': 'T', 'Х': 'X', 'І': 'I',
	'Ѕ': 'S', 'Ј': 'J',
	'α': 'a', 'ε': 'e', 'ι': 'i', 'κ': 'k', 'ν': 'v', 'ο': 'o',
	'ρ': 'p', 'τ': 't', 'υ': 'u', 'χ': 'x', 'ω': 'w',
	// Remaining Greek letters by shape: σ reads as o in
	// passwσrd, π as n, η as n, λ as l, μ as u, φ/θ as o.
	'β': 'b', 'γ': 'y', 'δ': 'd', 'ζ': 'z', 'η': 'n',
	'θ': 'o', 'λ': 'l', 'μ': 'u', 'ξ': 'x', 'π': 'n',
	'σ': 'o', 'ς': 'c', 'φ': 'o', 'ψ': 'y',
	'Α': 'A', 'Β': 'B', 'Ε': 'E', 'Η': 'H', 'Ι': 'I', 'Κ': 'K',
	'Μ': 'M', 'Ν': 'N', 'Ο': 'O', 'Ρ': 'P', 'Τ': 'T', 'Χ': 'X',
	'Ζ': 'Z', 'Γ': 'r', 'Δ': 'D', 'Θ': 'O', 'Λ': 'A',
	'Ξ': 'E', 'Π': 'n', 'Σ': 'E', 'Φ': 'O', 'Ψ': 'Y',
	'Ω': 'O',
	'ɑ': 'a',
	// Cyrillic shape-lookalikes beyond the identical glyphs.
	'г': 'r', 'п': 'n', 'ш': 'w', 'ь': 'b', 'э': 'e',
	'Г': 'R', 'П': 'N', 'Ш': 'W', 'Э': 'E',
}

// latinExtABase / latinExtAddBase give the ASCII base letter of
// each precomposed Latin letter in U+0100-U+017F and
// U+1E00-U+1E9F ('?' = no single-letter fold), so pässword,
// passwörd and kindred diacritic spellings fold to the label the
// owner preview reads.
const latinExtABase = "AaAaAaCcCcCcCcDdDdEeEeEeEeEeGgGgGgGgHhHhIiIiIiIiIi??JjKkkLlLlLlLlLlNnNnNnnNnOoOoOo??RrRrRrSsSsSsSsTtTtTtUuUuUuUuUuUuWwYyYZzZzZzs"
const latinExtAddBase = "AaBbBbBbCcDdDdDdDdDdEeEeEeEeEeFfGgHhHhHhHhHhIiIiKkKkKkLlLlLlLlMmMmMmNnNnNnNnOoOoOoOoPpPpRrRrRrRrSsSsSsSsSsTtTtTtTtUuUuUuUuUuVvVvWwWwWwWwWwXxXxYyZzZzZzhtwyas????"

// latinExtBBase / latinVietBase are the same idea for Latin
// Extended-B (U+0180-U+024F: horn letters ơ/ư, caron and
// double-grave vowels, …) and the Vietnamese block
// (U+1EA0-U+1EF9: pấssword, sẹcret, passwớrd), generated from
// the Unicode decomposition of each precomposed letter.
// Non-decomposing lookalikes in those ranges (stroke letters
// ɇ/ɍ, ƞ, IPA ɐ/ɛ/ɔ/ə/ɵ) live in confusableFold.
const latinExtBBase = "????????????????????????????????Oo?????????????Uu????????????????????????????AaIiOoUuUuUuUuUu?AaAa????GgKkOoOo??j???Gg??NnAa????AaAaEeEeIiIiOoOoRrRrUuUuSsTt??Hh??????AaEeOoOoOoOoYy????????????????????????????"
const latinVietBase = "AaAaAaAaAaAaAaAaAaAaAaAaEeEeEeEeEeEeEeEeIiIiOoOoOoOoOoOoOoOoOoOoOoOoUuUuUuUuUuUuUuYyYyYyYy"

// copticBase / latinExtEBase / mathGreekBase are the same
// idea for the Coptic block (U+2C80-U+2CBF: seⲥret, pⲓn,
// ⲁpi key, mⲁster, passwⲟrd), Latin Extended-E modifier
// letters (U+AB30-U+AB6B: seꬴret, pꬺn, pꬰssword) and the
// mathematical Greek blocks (U+1D6A8-U+1D7C9, five styles
// of 58: p𝛂ssword). Each entry is the Latin letter the
// glyph reads as in the owner preview ('?' = no fold).
const copticBase = "AaBbRrDdEeSsZzHnOoIiKkLlMmNnExOoNpPpCcTtYyOoXxYyOwAaOoEeKkNnNnOw"
const latinExtEBase = "aaeecfgllliiioooeeeoorrrrrrrrsuuuuuxxxxxxxy?hllueeeoaozsrwtt"
const mathGreekBase = "ABrDEZHOIKAMNEOnPOETYOXYOvabydeznoikluvxonpcotuoxywdeokopn"

// confusableFold folds lookalikes NFKD does not decompose:
// small caps, superscript/subscript letters, letterlike symbols
// and cross-script confusables (ſ, ı, Armenian ո).
var confusableFold = map[rune]string{
	'ſ': "s", 'ı': "i", 'ɑ': "a",
	'ꞯ': "q", 'ꜰ': "f", 'ꜱ': "s",
	'ᴀ': "A", 'ʙ': "B", 'ᴄ': "C", 'ᴅ': "D", 'ᴇ': "E",
	'ɢ': "G", 'ʜ': "H", 'ɪ': "I", 'ᴊ': "J", 'ᴋ': "K",
	'ʟ': "L", 'ᴍ': "M", 'ɴ': "N", 'ᴏ': "O", 'ᴘ': "P",
	'ʀ': "R", 'ᴛ': "T", 'ᴜ': "U", 'ᴠ': "V", 'ᴡ': "W",
	'ʏ': "Y", 'ᴢ': "Z",
	'ᵃ': "a", 'ᵇ': "b", 'ᶜ': "c", 'ᵈ': "d", 'ᵉ': "e",
	'ᶠ': "f", 'ᵍ': "g", 'ʰ': "h", 'ⁱ': "i", 'ʲ': "j",
	'ᵏ': "k", 'ˡ': "l", 'ᵐ': "m", 'ⁿ': "n", 'ᵒ': "o",
	'ᵖ': "p", 'ʳ': "r", 'ˢ': "s", 'ᵗ': "t", 'ᵘ': "u",
	'ᵛ': "v", 'ʷ': "w", 'ˣ': "x", 'ʸ': "y", 'ᶻ': "z",
	'ₐ': "a", 'ₑ': "e", 'ₕ': "h", 'ᵢ': "i", 'ⱼ': "j",
	'ₖ': "k", 'ₗ': "l", 'ₘ': "m", 'ₙ': "n", 'ₒ': "o",
	'ₚ': "p", 'ᵣ': "r", 'ₛ': "s", 'ₜ': "t", 'ᵤ': "u",
	'ᵥ': "v", 'ₓ': "x",
	'ℂ': "C", 'ℍ': "H", 'ℕ': "N", 'ℙ': "P", 'ℚ': "Q",
	'ℝ': "R", 'ℤ': "Z", 'ℬ': "B", 'ℰ': "E", 'ℱ': "F",
	'ℳ': "M", 'ℋ': "H", 'ℐ': "I", 'ℒ': "L", 'ℛ': "R",
	'ℯ': "e", 'ℊ': "g", 'ℴ': "o", 'ℭ': "C", 'ℌ': "H",
	'ℑ': "I", 'ℜ': "R", 'ℨ': "Z",
	'Æ': "AE", 'æ': "ae", 'Œ': "OE", 'œ': "oe",
	'Ĳ': "IJ", 'ĳ': "ij", 'ß': "ss", 'ẞ': "SS",
	'Þ': "TH", 'þ': "th", 'Ð': "D", 'ð': "d",
	// Latin Extended-B / IPA lookalikes that do not decompose:
	// stroke and hook letters, turned letters, schwa/open
	// vowels — each reads as its base letter in the preview.
	'ƀ': "b", 'Ɓ': "B", 'Ƃ': "B", 'ƃ': "b", 'Ƅ': "b",
	'ƅ': "b", 'Ɔ': "C", 'Ƈ': "C", 'ƈ': "c", 'Ɖ': "D",
	'Ɗ': "D", 'Ƌ': "D", 'ƌ': "d", 'ƍ': "d", 'Ǝ': "E",
	'Ə': "E", 'Ɛ': "E", 'Ƒ': "F", 'ƒ': "f", 'Ɠ': "G",
	'Ɣ': "y", 'ƕ': "h", 'Ɩ': "I", 'Ɨ': "I", 'Ƙ': "K",
	'ƙ': "k", 'ƚ': "l", 'ƛ': "l", 'Ɯ': "M", 'Ɲ': "N",
	'ƞ': "n", 'Ɵ': "O", 'Ƥ': "P", 'ƥ': "p", 'Ʀ': "r",
	'Ƨ': "S", 'ƨ': "s", 'Ʃ': "S", 'ƪ': "s", 'ƫ': "t",
	'Ƭ': "T", 'ƭ': "t", 'Ʈ': "T", 'Ʊ': "U", 'Ʋ': "V",
	'Ƴ': "Y", 'ƴ': "y", 'Ƶ': "Z", 'ƶ': "z", 'Ʒ': "Z",
	'Ƹ': "z", 'ƹ': "z", 'ƺ': "z", 'ƻ': "z", 'Ƽ': "t",
	'ƽ': "t", 'ƾ': "t", 'ƿ': "p", 'Ǆ': "D", 'ǅ': "D",
	'ǆ': "d", 'Ǉ': "L", 'ǈ': "L", 'ǉ': "l", 'Ǌ': "N",
	'ǋ': "N", 'ǌ': "n", 'Ǣ': "AE", 'ǣ': "ae", 'Ǥ': "G",
	'ǥ': "g", 'Ǯ': "Z", 'ǯ': "z", 'Ǳ': "D", 'ǲ': "D",
	'ǳ': "d", 'Ƕ': "H", 'Ƿ': "P", 'Ǽ': "AE", 'ǽ': "ae",
	'Ǿ': "O", 'ǿ': "o", 'Ȝ': "Y", 'ȝ': "y", 'Ƞ': "N",
	'ȡ': "d", 'Ȣ': "OU", 'ȣ': "ou", 'Ȥ': "Z", 'ȥ': "z",
	'ȴ': "l", 'ȵ': "n", 'ȶ': "t", 'ȷ': "j", 'ȸ': "db",
	'ȹ': "qp", 'Ⱥ': "A", 'Ȼ': "C", 'ȼ': "c", 'Ƚ': "L",
	'Ⱦ': "T", 'ȿ': "s", 'ɀ': "z", 'Ɂ': "q", 'ɂ': "q",
	'Ƀ': "B", 'Ʉ': "U", 'Ʌ': "V", 'Ɇ': "E", 'ɇ': "e",
	'Ɉ': "J", 'ɉ': "j", 'Ɋ': "Q", 'ɋ': "q", 'Ɍ': "R",
	'ɍ': "r", 'Ɏ': "Y", 'ɏ': "y",
	'ɐ': "a", 'ɒ': "a", 'ɓ': "b", 'ɔ': "o", 'ɕ': "c",
	'ɖ': "d", 'ɗ': "d", 'ɘ': "e", 'ə': "e", 'ɚ': "e",
	'ɛ': "e", 'ɜ': "e", 'ɝ': "e", 'ɞ': "e", 'ɟ': "j",
	'ɠ': "g", 'ɡ': "g", 'ɣ': "y", 'ɤ': "o",
	'ɥ': "h", 'ɦ': "h", 'ɨ': "i", 'ɩ': "i", 'ɫ': "l",
	'ɬ': "l", 'ɭ': "l", 'ɮ': "l", 'ɯ': "m", 'ɰ': "m",
	'ɱ': "m", 'ɲ': "n", 'ɳ': "n", 'ɵ': "o", 'ɶ': "oe",
	'ɷ': "o", 'ɸ': "o", 'ɹ': "r", 'ɺ': "r", 'ɻ': "r",
	'ɼ': "r", 'ɽ': "r", 'ɾ': "r", 'ʂ': "s",
	'ʃ': "s", 'ʇ': "t", 'ʈ': "t", 'ʉ': "u", 'ʊ': "u",
	'ʋ': "v", 'ʌ': "a", 'ʍ': "w", 'ʎ': "y",
	'ʐ': "z", 'ʑ': "z", 'ʒ': "z", 'ʛ': "G",
	'ʝ': "j", 'ʞ': "k", 'ʠ': "q",
	// Latin Extended-C lookalikes.
	'Ⱡ': "L", 'ⱡ': "l", 'Ɫ': "L", 'Ᵽ': "P", 'Ɽ': "R",
	'ⱥ': "a", 'ⱦ': "t", 'Ⱨ': "H", 'ⱨ': "h", 'Ⱪ': "K",
	'ⱪ': "k", 'Ⱬ': "Z", 'ⱬ': "z", 'Ɑ': "A", 'Ɱ': "M",
	'Ɐ': "A", 'Ɒ': "a", 'ⱱ': "v", 'Ⱳ': "W", 'ⱳ': "w",
	'ⱴ': "v", 'ⱸ': "e", 'ⱺ': "o", 'Ȿ': "s", 'Ɀ': "z",
	// Circled/registered signs and letterlike symbols that
	// read as one letter in a label (se©ret, passwo®d,
	// s℮cret, saℲe code).
	'©': "c", '®': "r", '℮': "e", 'Ⅎ': "F",
	'℀': "ac", '℁': "as", '℅': "co", '℆': "cu",
	'℟': "R", '℣': "v", '℧': "o",
	// Latin Extended-D stroke/loop/flourish letters fold to
	// their base letter (ꝑassword, passwꝋrd).
	'Ꝁ': "K", 'ꝁ': "k", 'Ꝃ': "K", 'ꝃ': "k", 'Ꝅ': "K",
	'ꝅ': "k", 'Ꝇ': "L", 'ꝇ': "l", 'Ꝉ': "L", 'ꝉ': "l",
	'Ꝋ': "O", 'ꝋ': "o", 'Ꝍ': "O", 'ꝍ': "o", 'Ꝏ': "O",
	'ꝏ': "o", 'Ꝑ': "P", 'ꝑ': "p", 'Ꝓ': "P", 'ꝓ': "p",
	'Ꝕ': "P", 'ꝕ': "p", 'Ꝗ': "Q", 'ꝗ': "q", 'Ꝙ': "Q",
	'ꝙ': "q", 'Ꝛ': "R", 'ꝛ': "r", 'Ꝝ': "R", 'ꝝ': "r",
	'Ꝟ': "V", 'ꝟ': "v", 'Ꝡ': "V", 'ꝡ': "v", 'Ꝣ': "Z",
	'ꝣ': "z", 'Ꝥ': "T", 'ꝥ': "t", 'Ꝧ': "T", 'ꝧ': "t",
	'Ꝩ': "V", 'ꝩ': "v", 'Ꝫ': "E", 'ꝫ': "e", 'Ꝭ': "I",
	'ꝭ': "i", 'Ꝯ': "C", 'ꝯ': "c", 'ꝰ': "u", 'ꝱ': "d",
	'ꝲ': "l", 'ꝳ': "m", 'ꝴ': "n", 'ꝵ': "r", 'ꝶ': "r",
	'ꝷ': "t", 'ꝸ': "u", 'Ꝺ': "D", 'ꝺ': "d", 'Ꝼ': "F",
	'ꝼ': "f", 'Ᵹ': "G", 'Ꝿ': "G", 'ꝿ': "g",
	'Ꜣ': "A", 'ꜣ': "a", 'Ꜥ': "A", 'ꜥ': "a", 'Ꜧ': "H",
	'ꜧ': "h", 'Ꜩ': "T", 'ꜩ': "t", 'Ꜫ': "T", 'ꜫ': "t",
	'Ꜭ': "C", 'ꜭ': "c", 'Ꜯ': "C", 'ꜯ': "c",
	// Letterlike symbols and ligatures.
	'℘': "P", 'ℓ': "l", 'ℇ': "e", '℗': "P",
	'K': "K", 'Å': "A", '℔': "lb", '№': "No",
	'ﬀ': "ff", 'ﬁ': "fi", 'ﬂ': "fl", 'ﬃ': "ffi",
	'ﬄ': "ffl", 'ﬅ': "st", 'ﬆ': "st",
	// Cross-script confusables: Armenian and Cherokee glyphs
	// that read as Latin letters in the preview (պassword,
	// մaster code). The Armenian alphabet folds by shape.
	'ա': "a", 'բ': "b", 'գ': "q", 'դ': "d", 'ե': "e",
	'զ': "z", 'է': "e", 'ը': "n", 'թ': "t", 'ժ': "z",
	'ի': "i", 'լ': "l", 'խ': "x", 'ծ': "c", 'կ': "k",
	'հ': "h", 'ձ': "j", 'ղ': "n", 'ճ': "c", 'մ': "m",
	'յ': "y", 'ն': "n", 'շ': "s", 'ո': "o", 'չ': "c",
	'պ': "p", 'ջ': "j", 'ռ': "r", 'ս': "u", 'վ': "v",
	'տ': "t", 'ր': "r", 'ց': "g", 'ւ': "w", 'փ': "p",
	'ք': "q", 'օ': "o", 'ֆ': "f",
	'Ա': "A", 'Բ': "B", 'Գ': "Q", 'Դ': "D", 'Ե': "E",
	'Զ': "Z", 'Է': "E", 'Ը': "E", 'Թ': "T", 'Ժ': "Z",
	'Ի': "I", 'Լ': "L", 'Խ': "X", 'Ծ': "C", 'Կ': "K",
	'Հ': "H", 'Ձ': "J", 'Ղ': "G", 'Ճ': "C", 'Մ': "M",
	'Յ': "Y", 'Ն': "N", 'Շ': "S", 'Ո': "O", 'Չ': "C",
	'Պ': "P", 'Ջ': "J", 'Ռ': "R", 'Ս': "S", 'Վ': "V",
	'Տ': "T", 'Ր': "R", 'Ց': "C", 'Ւ': "Y", 'Փ': "P",
	'Ք': "Q", 'Օ': "O", 'Ֆ': "F",
	// Cherokee syllabary glyphs that read as Latin letters
	// (Ꭺ = A, Ꮪ = S, Ꮛ = E, Ꮲ = P, …), capital and small.
	'Ꭰ': "D", 'Ꭱ': "R", 'Ꭲ': "I", 'Ꭳ': "O", 'Ꭹ': "Y",
	'Ꭺ': "A", 'Ꭻ': "J", 'Ꭼ': "E", 'Ꭿ': "H", 'Ꮂ': "R",
	'Ꮃ': "W", 'Ꮄ': "S", 'Ꮆ': "G", 'Ꮇ': "M", 'Ꮛ': "E",
	'Ꮝ': "S", 'Ꮢ': "R", 'Ꮤ': "T", 'Ꮥ': "S", 'Ꮩ': "V",
	'Ꮪ': "S", 'Ꮯ': "G", 'Ꮲ': "P", 'Ꮳ': "G",
	'ꭰ': "d", 'ꭱ': "r", 'ꭲ': "i", 'ꭳ': "o", 'ꭹ': "y",
	'ꭺ': "a", 'ꭻ': "j", 'ꭼ': "e", 'ꭿ': "h", 'ꮂ': "r",
	'ꮃ': "w", 'ꮄ': "s", 'ꮆ': "g", 'ꮇ': "m", 'ꮋ': "e",
	'ꮝ': "s", 'ꮢ': "r", 'ꮤ': "t", 'ꮥ': "s", 'ꮩ': "v",
	'ꮪ': "s", 'ꮟ': "g",
	// Letterlike symbols beyond the double-struck/script set
	// above: ℹ reads as i, ℎ/ℏ as h, turned/double-struck
	// italic letters as their base letters.
	'ℹ': "i", 'ℎ': "h", 'ℏ': "h", '℩': "i", '℺': "Q",
	'ℼ': "n", 'ℽ': "y", 'ℾ': "Y", 'ℿ': "n", 'Ω': "O",
	'℃': "C", '℉': "F", '℞': "Rx",
	'℠': "SM", '℡': "TEL", '™': "TM", '℥': "oz",
	'⅁': "G", '⅂': "L", '⅃': "L", '⅄': "Y", 'ⅅ': "D",
	'ⅆ': "d", 'ⅇ': "e", 'ⅈ': "i", 'ⅉ': "j", 'ⅎ': "f",
	// Greek symbol/archaic forms: lunate sigma ϲ/Ϲ reads as
	// c/C, rho symbol ϱ/ϼ as p, kappa symbol ϰ as k, lunate
	// epsilon ϵ/϶ as e, yot ϳ as j, digamma Ϝ/ϝ as F/f.
	'ϐ': "b", 'ϑ': "o", 'ϒ': "Y", 'ϕ': "o", 'ϖ': "n",
	'Ϝ': "F", 'ϝ': "f", 'ϰ': "k", 'ϱ': "p", 'ϲ': "c",
	'ϳ': "j", 'ϴ': "O", 'ϵ': "e", '϶': "e", 'Ϲ': "C",
	'Ϻ': "M", 'ϻ': "m", 'ϼ': "p", 'Ͻ': "C", 'Ͼ': "C",
	'Ͽ': "C",
	// Cyrillic Extended lookalikes: Komi de Ԁ/ԁ reads as D/d,
	// reversed ze, el/pe/en with hooks and descenders, qa/we.
	'Ԁ': "D", 'ԁ': "d", 'Ԃ': "D", 'ԃ': "d", 'Ԑ': "E",
	'ԑ': "e", 'Ԓ': "L", 'ԓ': "l", 'Ԛ': "Q", 'ԛ': "q",
	'Ԝ': "W", 'ԝ': "w", 'Ԥ': "P", 'ԥ': "p", 'Ԩ': "H",
	'ԩ': "h", 'Ԯ': "L", 'ԯ': "l",
	'ᲀ': "v", 'ᲁ': "d", 'ᲂ': "o", 'ᲃ': "c", 'ᲄ': "t",
	'ᲅ': "t", 'ᲇ': "e", 'ᲈ': "a",
	// Latin Extended-D: insular/bar/stroke/hook letters fold
	// to their base letter (ꞅ = s, ꞓ = c, Ꞃ = R, …).
	'Ꞁ': "L", 'ꞁ': "l", 'Ꞃ': "R", 'ꞃ': "r", 'Ꞅ': "S",
	'ꞅ': "s", 'Ꞇ': "T", 'ꞇ': "t", 'Ɥ': "H", 'ꞎ': "l",
	'Ꞑ': "N", 'ꞑ': "n", 'Ꞓ': "C", 'ꞓ': "c", 'ꞔ': "c",
	'ꞕ': "h", 'Ꞗ': "B", 'ꞗ': "b", 'Ꞙ': "F", 'ꞙ': "f",
	'Ꞛ': "AE", 'ꞛ': "ae", 'Ꞝ': "OE", 'ꞝ': "oe",
	'Ꞟ': "UE", 'ꞟ': "ue", 'Ꞡ': "G", 'ꞡ': "g", 'Ꞣ': "K",
	'ꞣ': "k", 'Ꞥ': "N", 'ꞥ': "n", 'Ꞧ': "R", 'ꞧ': "r",
	'Ꞩ': "S", 'ꞩ': "s", 'Ɦ': "H", 'Ɜ': "e", 'Ɡ': "G",
	'Ɬ': "L", 'Ɪ': "I", 'Ʞ': "K", 'Ʇ': "T", 'Ʝ': "J",
	'Ꭓ': "X", 'Ꞵ': "B", 'ꞵ': "b", 'Ꞷ': "O", 'ꞷ': "o",
	'Ꞹ': "U", 'ꞹ': "u", 'Ꞻ': "A", 'ꞻ': "a", 'Ꞽ': "I",
	'ꞽ': "i", 'Ꞿ': "U", 'ꞿ': "u",
}

// foldCompat is the NFKD-style compatibility fold for one rune:
// fullwidth, math alphanumeric, enclosed, Latin-1 and precomposed
// Latin letters fold to ASCII. It reports false when the rune
// has no fold.
func foldCompat(r rune) (string, bool) {
	switch {
	case r >= '\uff01' && r <= '\uff5e': // fullwidth
		return string(r - 0xfee0), true
	case r >= 0x1d400 && r <= 0x1d6a3: // math alphanumeric blocks of 52
		off := (r - 0x1d400) % 52
		if off < 26 {
			return string('A' + off), true
		}
		return string('a' + off - 26), true
	case r >= 0x24b6 && r <= 0x24cf: // circled capitals
		return string('A' + r - 0x24b6), true
	case r >= 0x24d0 && r <= 0x24e9: // circled small
		return string('a' + r - 0x24d0), true
	case r >= 0x249c && r <= 0x24b5: // parenthesised small
		return string('a' + r - 0x249c), true
	case r >= 0x1f130 && r <= 0x1f149: // squared capitals
		return string('A' + r - 0x1f130), true
	case r >= 0x1f150 && r <= 0x1f169: // negative circled capitals
		return string('A' + r - 0x1f150), true
	case r >= 0x1f170 && r <= 0x1f189: // negative squared capitals
		return string('A' + r - 0x1f170), true
	case r >= 0x1f1e6 && r <= 0x1f1ff: // regional indicators
		return string('A' + r - 0x1f1e6), true
	// Non-Nd digit forms fold to ASCII digits, so a card
	// number in superscript/subscript/enclosed digits is the
	// digit run it reads as: circled, parenthesised,
	// digit-full-stop, double-circled and dingbat digits
	// (1-9, then the 10-20 forms), superscript/subscript.
	case r >= 0x2460 && r <= 0x2468: // circled 1-9
		return string('1' + r - 0x2460), true
	case r >= 0x2469 && r <= 0x2473: // circled 10-20
		return fmt.Sprint(r - 0x2469 + 10), true
	case r >= 0x2474 && r <= 0x247c: // parenthesised 1-9
		return string('1' + r - 0x2474), true
	case r >= 0x247d && r <= 0x2487: // parenthesised 10-20
		return fmt.Sprint(r - 0x247d + 10), true
	case r >= 0x2488 && r <= 0x2490: // digit full stop 1-9
		return string('1' + r - 0x2488), true
	case r >= 0x2491 && r <= 0x249b: // digit full stop 10-20
		return fmt.Sprint(r - 0x2491 + 10), true
	case r >= 0x24f5 && r <= 0x24fd: // double circled 1-9
		return string('1' + r - 0x24f5), true
	case r == 0x24ea || r == 0x24ff: // circled / negative circled zero
		return "0", true
	case r >= 0x2776 && r <= 0x277e: // dingbat negative circled 1-9
		return string('1' + r - 0x2776), true
	case r >= 0x2780 && r <= 0x2788: // dingbat circled sans 1-9
		return string('1' + r - 0x2780), true
	case r >= 0x278a && r <= 0x2792: // dingbat negative circled sans 1-9
		return string('1' + r - 0x278a), true
	case r == 0x2070: // superscript zero
		return "0", true
	case r >= 0x2074 && r <= 0x2079: // superscript 4-9
		return string('4' + r - 0x2074), true
	case r == 0x00b9 || r == 0x00b2 || r == 0x00b3: // superscript 1/2/3
		return map[rune]string{0x00b9: "1", 0x00b2: "2", 0x00b3: "3"}[r], true
	case r >= 0x2080 && r <= 0x2089: // subscript 0-9
		return string('0' + r - 0x2080), true
	case r >= 0x1f100 && r <= 0x1f10a: // digit full stop/comma 0-9
		if r <= 0x1f101 {
			return "0", true
		}
		return string('1' + r - 0x1f102), true
	case r >= 0x100 && r <= 0x17f:
		if b := latinExtABase[r-0x100]; b != '?' {
			return string(b), true
		}
	case r >= 0x180 && r <= 0x24f:
		if b := latinExtBBase[r-0x180]; b != '?' {
			return string(b), true
		}
	case r >= 0x1e00 && r <= 0x1e9f:
		if b := latinExtAddBase[r-0x1e00]; b != '?' {
			return string(b), true
		}
	case r >= 0x1ea0 && r <= 0x1ef9:
		if b := latinVietBase[r-0x1ea0]; b != '?' {
			return string(b), true
		}
	case r >= 0x2c80 && r <= 0x2cbf: // Coptic
		return string(copticBase[r-0x2c80]), true
	case r >= 0xab30 && r <= 0xab6b: // Latin Extended-E modifiers
		if b := latinExtEBase[r-0xab30]; b != '?' {
			return string(b), true
		}
	case r >= 0x1d6a8 && r <= 0x1d7c9: // math Greek, 5 styles of 58
		return string(mathGreekBase[(r-0x1d6a8)%58]), true
	// Roman numerals fold to the letters they are drawn
	// with (pⅠn, seⅽret, ⅼogin code, master ⅽode), and
	// the ordinal indicators to a/o (pªssword, passwºrd).
	case r >= 0x2160 && r <= 0x216f:
		return []string{"I", "II", "III", "IV", "V", "VI",
			"VII", "VIII", "IX", "X", "XI", "XII", "L", "C",
			"D", "M"}[r-0x2160], true
	case r >= 0x2170 && r <= 0x217f:
		return []string{"i", "ii", "iii", "iv", "v", "vi",
			"vii", "viii", "ix", "x", "xi", "xii", "l", "c",
			"d", "m"}[r-0x2170], true
	case r == 0x00aa:
		return "a", true
	case r == 0x00ba:
		return "o", true
	case r >= 0xc0 && r <= 0xff: // Latin-1 letters
		switch {
		case r <= 0xc5:
			return "A", true
		case r == 0xc7:
			return "C", true
		case r >= 0xc8 && r <= 0xcb:
			return "E", true
		case r >= 0xcc && r <= 0xcf:
			return "I", true
		case r == 0xd1:
			return "N", true
		case r >= 0xd2 && r <= 0xd6, r == 0xd8:
			return "O", true
		case r >= 0xd9 && r <= 0xdc:
			return "U", true
		case r == 0xdd:
			return "Y", true
		case r >= 0xe0 && r <= 0xe5:
			return "a", true
		case r == 0xe7:
			return "c", true
		case r >= 0xe8 && r <= 0xeb:
			return "e", true
		case r >= 0xec && r <= 0xef:
			return "i", true
		case r == 0xf1:
			return "n", true
		case r >= 0xf2 && r <= 0xf6, r == 0xf8:
			return "o", true
		case r >= 0xf9 && r <= 0xfc:
			return "u", true
		case r == 0xfd, r == 0xff:
			return "y", true
		}
	}
	if f, ok := confusableFold[r]; ok {
		return f, true
	}
	return "", false
}

// isGenericCombining reports whether r is a combining mark
// from a generic combining block (passwo\u0301rd): these are
// diacritic decoration on any base and always strip. Script-
// specific marks (Bengali vowel signs/virama, Hebrew points,
// Arabic vowel marks, Devanagari nukta) are handled by
// markStripped: kept on a base of their own script, stripped
// when foreign to the base (passwo\u05b0rd, passwo\u093crd).
func isGenericCombining(r rune) bool {
	switch {
	case r >= 0x300 && r <= 0x36f,
		r >= 0x1ab0 && r <= 0x1aff,
		r >= 0x1dc0 && r <= 0x1dff,
		r >= 0x20d0 && r <= 0x20ff,
		r >= 0xfe00 && r <= 0xfe0f,
		r >= 0xfe20 && r <= 0xfe2f,
		r >= 0xe0100 && r <= 0xe01ef:
		return true
	}
	return false
}

// scriptRegion is a coarse script identity for a base or mark
// rune: Latin (including every compatibility/confusable form
// that folds to Latin), the Indic blocks one per 128-rune
// script block, and the other major script blocks. It exists
// only to decide whether a combining mark belongs to its base.
func scriptRegion(r rune) int {
	switch {
	case r < 0x250, // ASCII + Latin-1 + Latin Extended-A
		r >= 0x250 && r <= 0x2af, // IPA
		r >= 0x1d00 && r <= 0x1d7f,
		r >= 0x1e00 && r <= 0x1eff,
		r >= 0x2070 && r <= 0x209f,
		r >= 0x2100 && r <= 0x214f,
		r >= 0x2160 && r <= 0x217f, // Roman numerals fold to Latin
		r >= 0x2460 && r <= 0x24ff,
		r >= 0x2c80 && r <= 0x2cff, // Coptic folds to Latin
		r >= 0x2c60 && r <= 0x2c7f,
		r >= 0xa720 && r <= 0xa7ff,
		r >= 0xab30 && r <= 0xab6f,
		r >= 0xfb00 && r <= 0xfb06,
		r >= 0xff01 && r <= 0xff5e,
		r >= 0x1d400 && r <= 0x1d7ff,
		r >= 0x1f100 && r <= 0x1f1ff:
		return 1 // Latin
	case r >= 0x370 && r <= 0x3ff:
		return 2 // Greek
	case r >= 0x400 && r <= 0x52f, r >= 0x2de0 && r <= 0x2dff,
		r >= 0xa640 && r <= 0xa69f, r >= 0x1c80 && r <= 0x1c8f:
		return 3 // Cyrillic
	case r >= 0x530 && r <= 0x58f:
		return 4 // Armenian
	case r >= 0x590 && r <= 0x5ff:
		return 5 // Hebrew
	case r >= 0x600 && r <= 0x6ff, r >= 0x750 && r <= 0x77f,
		r >= 0x8a0 && r <= 0x8ff, r >= 0xfb50 && r <= 0xfdff,
		r >= 0xfe70 && r <= 0xfeff:
		return 6 // Arabic
	case r >= 0x900 && r <= 0xdff:
		return 100 + int(r>>7) // Indic blocks, one script each
	case r >= 0xe00 && r <= 0xe7f:
		return 7 // Thai
	case r >= 0xe80 && r <= 0xeff:
		return 8 // Lao
	case r >= 0xf00 && r <= 0xfff:
		return 9 // Tibetan
	case r >= 0x1000 && r <= 0x109f:
		return 10 // Myanmar
	case r >= 0x13a0 && r <= 0x13ff:
		return 11 // Cherokee
	case r >= 0x1780 && r <= 0x17ff:
		return 12 // Khmer
	case r >= 0x1800 && r <= 0x18af:
		return 13 // Mongolian
	}
	if _, ok := confusableFold[r]; ok {
		return 1
	}
	if _, ok := homoglyphs[r]; ok {
		return 1
	}
	return 0
}

// markStripped reports whether combining mark r is decoration
// foreign to its base rune: generic combining marks always
// strip; a script-specific mark strips unless it belongs to
// the base's script (Bengali vowel signs/virama/nukta on a
// Bengali base keep, so Bengali words stay whole; the same
// marks inserted into a Latin label strip). Latin bases take
// no marks at all — precomposed diacritics already folded.
func markStripped(r, base rune) bool {
	if isGenericCombining(r) {
		return true
	}
	baseRegion := scriptRegion(base)
	if baseRegion == 1 {
		return true
	}
	return scriptRegion(r) != baseRegion
}

// digitValue is the numeric value of a Unicode decimal digit
// (category Nd) in any script. Nd ranges in the Unicode tables
// are digit blocks starting at a script's zero (adjacent blocks
// merge, each 10 long), so the offset from the range start
// mod 10 is the value — a general fold, no script list.
func digitValue(r rune) rune {
	nd := unicode.Categories["Nd"]
	for _, rg := range nd.R16 {
		if r >= rune(rg.Lo) && r <= rune(rg.Hi) {
			return (r - rune(rg.Lo)) % 10
		}
	}
	for _, rg := range nd.R32 {
		if r >= rune(rg.Lo) && r <= rune(rg.Hi) {
			return (r - rune(rg.Lo)) % 10
		}
	}
	return 0
}

// normalizeGateText is the normalisation layer, applied once
// before both gate layers: format characters (zero-width,
// invisible operators, bidi controls) and combining marks
// foreign to their base script are stripped, compatibility
// forms and confusables fold to ASCII/Latin, and every Unicode
// digit form (decimal-digit scripts — Bengali, Arabic-Indic,
// Gujarati, Kannada, Myanmar, math bold, fullwidth — and
// superscript/subscript/enclosed digits) folds to ASCII
// digits, so both layers see the label or format the owner
// preview shows.
func normalizeGateText(text string) string {
	runes := []rune(text)
	var b strings.Builder
	b.Grow(len(text))
	var base rune // last non-mark rune, for markStripped
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		// Bengali canonical-equivalence fold: the lexicon
		// is written with decomposed য+় and composed ো/ৌ,
		// so precomposed য়/ড়/ঢ় (U+09DF/U+09DC/U+09DD)
		// decompose to base+nukta and decomposed ে+া /
		// ে+ৗ compose to ো/ৌ. Visually identical spellings
		// (পাসওয়ার্ড, ওয়ালেট, কোড) then tokenise identically
		// whichever form the owner typed.
		switch r {
		case '\u09df':
			b.WriteString("য\u09bc")
			base = 'য'
			continue
		case '\u09dc':
			b.WriteString("ড\u09bc")
			base = 'ড'
			continue
		case '\u09dd':
			b.WriteString("ঢ\u09bc")
			base = 'ঢ'
			continue
		case 'ে':
			if i+1 < len(runes) && runes[i+1] == 'া' {
				b.WriteRune('ো')
				i++
				continue
			}
			if i+1 < len(runes) && runes[i+1] == 'ৗ' {
				b.WriteRune('ৌ')
				i++
				continue
			}
		}
		switch {
		case unicode.Is(unicode.Cf, r):
			continue
		case unicode.IsMark(r) && markStripped(r, base):
			continue
		case r == '\u3000':
			b.WriteRune(' ')
			base = ' '
			continue
		}
		if !unicode.IsMark(r) {
			base = r
		}
		if r > '9' && unicode.IsDigit(r) {
			b.WriteRune('0' + digitValue(r))
			continue
		}
		if f, ok := foldCompat(r); ok {
			b.WriteString(f)
			continue
		}
		if h, ok := homoglyphs[r]; ok {
			b.WriteRune(h)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// leetSymbolFolds map a symbol used as a letter in leet
// spelling to that letter (@=a, $=s, !=i, €=e, £=e, +=t,
// ¥=y, ¢=c, §=s, †=t, |=i). Ambiguous symbols get a second
// fold (£=i in p£n, |=l), and labelScan tries every fold, so
// s£cret and p£n both read as their label.
var leetSymbolFolds = []map[rune]rune{
	{'@': 'a', '$': 's', '!': 'i', '€': 'e', '£': 'e',
		'+': 't', '¥': 'y', '¢': 'c', '§': 's', '†': 't',
		'|': 'i', '¡': 'i'},
	{'@': 'a', '$': 's', '!': 'i', '€': 'e', '£': 'i',
		'+': 't', '¥': 'y', '¢': 'c', '§': 's', '†': 't',
		'|': 'l', '¡': 'i'},
}

// foldLeetSymbols folds leet-symbol runs to letters when they
// touch a letter, allowing spaces between the chunks (p@ssword,
// pa$$word, $ecret, @pi key, p!n, s£cret, secre+, and the
// spaced-chunk forms pa $$ word, $ ecret, @ pi key, p ! n),
// for label matching
// only — format detectors keep the original punctuation (URL
// credentials, emails, prices: "$ 100" has no letter neighbour
// and does not fold). It runs as a second label-scan pass, so
// the unfolded tokenisation (api@key -> api + key) still
// matches too.
func foldLeetSymbols(text string, leetSymbols map[rune]rune) string {
	runes := []rune(text)
	out := make([]rune, len(runes))
	copy(out, runes)
	letterNear := func(from, step int) bool {
		for k := from; k >= 0 && k < len(runes); k += step {
			if runes[k] == ' ' || runes[k] == '\t' {
				continue
			}
			return unicode.IsLetter(runes[k])
		}
		return false
	}
	for i := 0; i < len(runes); {
		if _, ok := leetSymbols[runes[i]]; !ok {
			i++
			continue
		}
		j := i
		for j < len(runes) {
			if _, ok := leetSymbols[runes[j]]; !ok {
				break
			}
			j++
		}
		if letterNear(i-1, -1) || letterNear(j, 1) {
			for k := i; k < j; k++ {
				out[k] = leetSymbols[runes[k]]
			}
		}
		i = j
	}
	return string(out)
}

// gateTokens tokenises text for lexeme matching: lowercase
// letter/digit/mark runs. With splitCamel, camelCase splits
// (apiKey -> api key); without it the unsplit token is kept, so
// alternating case (PaSsWoRd) and all-caps concatenation
// (APIKEY) still match the lexeme/concatenated-phrase sets.
func gateTokens(text string, splitCamel bool) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = nil
		}
	}
	var prev rune
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			if splitCamel && len(cur) > 0 &&
				unicode.IsLower(prev) && unicode.IsUpper(r) {
				flush()
			}
			cur = append(cur, unicode.ToLower(r))
			prev = r
		} else {
			flush()
			prev = 0
		}
	}
	flush()
	return out
}

// leetFoldVariants folds digit-for-letter substitutions
// (passw0rd, s3cret, and the digit-letter edges 9ate / 6ate
// code/key). Ambiguous digits yield every reading (6 = g/b,
// 9 = g/q, 1 = i/l, 2 = z/s, 7 = t/l), chosen per digit type
// so a token's variants stay bounded. Only applied to tokens
// containing a letter, and only as extra candidate forms —
// the original token always stays.
func leetFoldVariants(tok string) []string {
	hasLetter := false
	for _, r := range tok {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return nil
	}
	choices := map[rune]string{
		'0': "o", '1': "il", '2': "zs", '3': "e", '4': "a",
		'5': "s", '6': "gb", '7': "tl", '8': "b", '9': "gq",
	}
	var types []rune
	seen := map[rune]bool{}
	for _, r := range tok {
		if _, ok := choices[r]; ok && !seen[r] {
			seen[r] = true
			types = append(types, r)
		}
	}
	if len(types) == 0 {
		return nil
	}
	apply := func(pick map[rune]rune) string {
		return strings.Map(func(r rune) rune {
			if c, ok := pick[r]; ok {
				return c
			}
			return r
		}, tok)
	}
	base := map[rune]rune{}
	product := 1
	for _, d := range types {
		base[d] = rune(choices[d][0])
		product *= len(choices[d])
	}
	if product > 64 {
		// Bound the fan-out: the base reading plus each
		// single-type alternative.
		out := []string{apply(base)}
		for _, d := range types {
			for _, c := range choices[d][1:] {
				pick := map[rune]rune{}
				for k, v := range base {
					pick[k] = v
				}
				pick[d] = c
				out = append(out, apply(pick))
			}
		}
		return out
	}
	// Cartesian product over digit types, built as pick maps
	// encoded in strings parallel to types.
	picks := []string{""}
	for _, d := range types {
		var next []string
		for _, prefix := range picks {
			for _, c := range choices[d] {
				next = append(next, prefix+string(c))
			}
		}
		picks = next
	}
	var out []string
	for _, pickStr := range picks {
		pick := map[rune]rune{}
		for i, d := range types {
			pick[d] = []rune(pickStr)[i]
		}
		out = append(out, apply(pick))
	}
	return out
}

// tokenForms returns every canonical form of a token: itself,
// leading/trailing/interior digits trimmed (key2, pin4821,
// pass2word), plural stripped
// (keys, codes), Bengali suffixes trimmed iteratively
// (পাসওয়ার্ডগুলোর -> পাসওয়ার্ড, নম্বরটা -> নম্বর), and the leet
// fold. Forms are candidates only — a form refuses solely when
// it exactly equals a lexeme or phrase token, so access (whose
// plural strip is "acces") and পিন্টু (no listed suffix) stay
// innocent. The same forms apply to phrase tokens as to single
// lexemes: that is what closes the plural/digit/Bengali-suffix
// phrase holes.
func tokenForms(tok string) []string {
	seen := map[string]bool{tok: true}
	forms := []string{tok}
	queue := []string{tok}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		var variants []string
		if t := strings.TrimRight(cur, "0123456789"); t != cur {
			variants = append(variants, t)
		}
		if t := strings.TrimLeft(cur, "0123456789"); t != cur {
			variants = append(variants, t)
		}
		// Digit-inside-label (pass2word, api2key): dropping
		// interior digits is a candidate form; it refuses only
		// when the result exactly equals a lexeme/phrase token.
		if t := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return -1
			}
			return r
		}, cur); t != cur && t != "" {
			variants = append(variants, t)
		}
		for _, suffix := range []string{"es", "s"} {
			if strings.HasSuffix(cur, suffix) && len(cur) > len(suffix) {
				variants = append(variants, strings.TrimSuffix(cur, suffix))
			}
		}
		for _, suffix := range bengaliSuffixes {
			if strings.HasSuffix(cur, suffix) && len(cur) > len(suffix) {
				variants = append(variants, strings.TrimSuffix(cur, suffix))
			}
		}
		// Ligature collapse: a ligature glyph (ﬅ, ﬁ, ﬂ, ﬀ)
		// folds to its expansion (st, fi, fl, ff) in
		// normalisation, but in the preview it can stand in
		// for the single letter it resembles (secreﬅ reads as
		// the label). Collapsing one expansion at a time is a
		// candidate form; it refuses only on an exact lexeme.
		// Bengali transliteration spelling variants: the
		// অ্যা- and এ- spellings of the same English loan
		// (অ্যাকাউন্ট/একাউন্ট, অ্যাডমিন/এডমিন,
		// অ্যাক্সেস/এক্সেস, অ্যালার্ম/এলার্ম) fold to each
		// other as candidate forms, so one transliteration
		// table entry covers both spellings.
		if strings.HasPrefix(cur, "অ্যা") {
			variants = append(variants, "এ"+strings.TrimPrefix(cur, "অ্যা"))
		}
		if strings.HasPrefix(cur, "এ") {
			variants = append(variants, "অ্যা"+strings.TrimPrefix(cur, "এ"))
		}
		for _, pair := range [][2]string{
			{"st", "t"}, {"fi", "i"}, {"fl", "l"}, {"ff", "f"},
			// Visual collapse: vv reads as w (passvvord),
			// rn as m (rnaster code).
			{"vv", "w"}, {"rn", "m"},
		} {
			for i := 0; i+len(pair[0]) <= len(cur); i++ {
				if cur[i:i+len(pair[0])] == pair[0] {
					variants = append(variants,
						cur[:i]+pair[1]+cur[i+len(pair[0]):])
				}
			}
		}
		variants = append(variants, leetFoldVariants(cur)...)
		for _, v := range variants {
			if v != "" && !seen[v] {
				seen[v] = true
				forms = append(forms, v)
				queue = append(queue, v)
			}
		}
	}
	return forms
}

// labelScan is layer 1: any lexeme or lexeme phrase anywhere in
// the token stream refuses, whatever the syntax. It runs on the
// text as-is and on the leet-symbol fold, so both api@key (api +
// key) and $ecret (secret) match.
func labelScan(text string) (string, bool) {
	if cat, ok := labelScanOnce(text); ok {
		return cat, true
	}
	for _, fold := range leetSymbolFolds {
		if folded := foldLeetSymbols(text, fold); folded != text {
			if cat, ok := labelScanOnce(folded); ok {
				return cat, true
			}
		}
	}
	// Masking symbols between letters (p*n, p*ssword,
	// s*cret, p#ssword) stand in for a hidden letter; each
	// vowel reading is a label-scan pass, so a masked label
	// refuses like the label it reads as. Edge symbols
	// (markdown **bold**, issue #42) are not interior and
	// never fold.
	if masked := maskSymbolPositions(text); len(masked) > 0 {
		for _, vowel := range []rune{'a', 'e', 'i', 'o', 'u'} {
			runes := []rune(text)
			for _, i := range masked {
				runes[i] = vowel
			}
			if cat, ok := labelScanOnce(string(runes)); ok {
				return cat, true
			}
		}
	}
	return "", false
}

// maskSymbolPositions returns the rune indices of masking
// symbols (*, #, •, ×) with a letter immediately on both
// sides — the interior position a masked label hides a
// letter in.
func maskSymbolPositions(text string) []int {
	runes := []rune(text)
	var out []int
	for i, r := range runes {
		if r != '*' && r != '#' && r != '•' && r != '×' {
			continue
		}
		if i > 0 && i+1 < len(runes) &&
			unicode.IsLetter(runes[i-1]) && unicode.IsLetter(runes[i+1]) {
			out = append(out, i)
		}
	}
	return out
}

func labelScanOnce(text string) (string, bool) {
	// Unsplit tokens: alternating case, all-caps and plain
	// concatenation (PaSsWoRd, APIKEY, apikey, seedphrase).
	for _, tok := range gateTokens(text, false) {
		for _, form := range tokenForms(tok) {
			if cat, ok := secretLexemes[form]; ok {
				return cat, true
			}
			if cat, ok := secretConcat[form]; ok {
				return cat, true
			}
		}
	}
	toks := gateTokens(text, true)
	forms := make([][]string, len(toks))
	for i, tok := range toks {
		forms[i] = tokenForms(tok)
	}
	// Weak label + digit value anywhere in the field: if any
	// token is a strong digit-bearing value, any weak label in
	// the same token stream refuses, either side, any distance
	// ("passport no A1234567", "card is blue 4242", "4242 is my
	// card"). Split/short values count by their summed digit
	// chunks at any distance too ("card is blue and green and
	// red 42 42", "passport is in the drawer 4 2 1", "card is
	// blue green red 421"): three or more pure-digit chunk
	// digits in the field, bare years excluded, is a value.
	// A bare year in prose stays allowed ("my card ends in
	// 2028"). Field sets join/splice before scanning, so the
	// pair may also sit across fields.
	hasValue := false
	digitChunks := 0
	for _, tok := range toks {
		if strongDigitValue(tok) {
			hasValue = true
		}
		if isPureDigits(tok) && !bareYear(tok) {
			digitChunks += len(tok)
		}
	}
	if digitChunks >= 3 {
		hasValue = true
	}
	if hasValue {
		for i := range toks {
			for _, form := range forms[i] {
				if cat, weak := weakLabels[form]; weak {
					return cat, true
				}
			}
		}
	}
	for i := range toks {
		for _, form := range forms[i] {
			if cat, ok := secretLexemes[form]; ok {
				return cat, true
			}
			if cat, ok := secretConcat[form]; ok {
				return cat, true
			}
		}
		if i+1 < len(toks) {
			for _, a := range forms[i] {
				for _, b := range forms[i+1] {
					if cat, ok := secretPhrases[[2]string{a, b}]; ok {
						return cat, true
					}
				}
			}
		}
		if i+2 < len(toks) {
			for _, a := range forms[i] {
				for _, b := range forms[i+1] {
					for _, c := range forms[i+2] {
						if cat, ok := secretTriples[[3]string{a, b, c}]; ok {
							return cat, true
						}
					}
				}
			}
		}
		// Weak label + digit value beside it, any grouping or
		// length: a digit-bearing token within three tokens
		// either side refuses, whether it is a short value
		// (card 421, card ending 421), the first chunk of a
		// split value (card 42 42 42 42), or glued to the
		// label (card421). The one exemption is a bare year
		// in prose position — not adjacent to the label —
		// so "my card ends in 2028" and "passport expires
		// 2028" stay allowed; an adjacent year (card 2028)
		// still reads as a value and refuses.
		for _, form := range forms[i] {
			cat, weak := weakLabels[form]
			if !weak {
				continue
			}
			if hasDigit(toks[i]) {
				return cat, true
			}
			for k := i - 3; k <= i+3; k++ {
				if k == i || k < 0 || k >= len(toks) {
					continue
				}
				if !hasDigit(toks[k]) {
					continue
				}
				dist := k - i
				if dist < 0 {
					dist = -dist
				}
				if dist > 1 && bareYear(toks[k]) {
					continue
				}
				return cat, true
			}
		}
		// combination/combo with a lock-context word within
		// three tokens ("combination for the safe", "safe
		// combination"); food/flavour uses carry no lock word.
		if hasForm(forms[i], "combination", "combo") {
			for k := i - 3; k <= i+3; k++ {
				if k == i || k < 0 || k >= len(toks) {
					continue
				}
				if hasAnyForm(forms[k], lockContextWords) {
					return "credential", true
				}
			}
		}
	}
	// Sliding-window chunk rejoin: a label split into chunks by
	// separators, spaces or field boundaries (pass-word, pa ss
	// wo rd, p a s s word, t w o f a c t o r c o d e) rejoins
	// over any window and matches the same lexicon. The window
	// is sized by joined length, not token count — the longest
	// lexeme/concatenated phrase plus slack for a plural or
	// Bengali suffix stack on the last chunk — so an 11+-single
	// label rejoins exactly like a two-chunk one. The joined
	// form must exactly equal a lexeme or concatenated phrase,
	// so ordinary adjacent words pass unless they spell a label.
	for i := range toks {
		joined := ""
		for j := i; j < len(toks); j++ {
			joined += toks[j]
			if len([]rune(joined)) > maxJoinedLabelRunes {
				break
			}
			if j == i || len([]rune(joined)) < 3 {
				continue
			}
			for _, form := range tokenForms(joined) {
				if cat, ok := secretLexemes[form]; ok {
					return cat, true
				}
				if cat, ok := secretConcat[form]; ok {
					return cat, true
				}
			}
		}
	}
	return "", false
}

// isPureDigits reports whether a token is all ASCII digits
// (Bengali and other digit scripts already folded).
func isPureDigits(tok string) bool {
	if tok == "" {
		return false
	}
	for _, r := range tok {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// bareYear reports whether a token is exactly a year
// (1900-2099): ordinary prose beside a weak label, not a
// value, unless it sits immediately beside the label.
func bareYear(tok string) bool {
	if len(tok) != 4 || tok < "1900" || tok > "2099" {
		return false
	}
	for _, r := range tok {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// digitBearingValue reports whether a token looks like a value
// beside a weak label: at least four runes and carrying a digit
// (4242, A1234567, sunshine42). Ordinary next words and short
// numbers (room 404) do not qualify.
func digitBearingValue(tok string) bool {
	if len([]rune(tok)) < 4 {
		return false
	}
	return hasDigit(tok)
}

// strongDigitValue is the value side of the weak-label rule at
// any distance: a digit-bearing token of 4+ runes that is not a
// bare year (1900-2099). A year beside a weak label is ordinary
// prose ("my passport expires in 2028"); 4242, 12345678,
// A1234567 and sunshine42 are values wherever they sit.
func strongDigitValue(tok string) bool {
	if !digitBearingValue(tok) {
		return false
	}
	return !bareYear(tok)
}

func hasForm(forms []string, wants ...string) bool {
	for _, form := range forms {
		for _, want := range wants {
			if form == want {
				return true
			}
		}
	}
	return false
}

func hasAnyForm(forms []string, set map[string]bool) bool {
	for _, form := range forms {
		if set[form] {
			return true
		}
	}
	return false
}

// Format detectors (layer 2). Thresholds are the standard ones:
// a 32-char hex string is 128 bits of key material; a digit run
// of 12+ is card/account-like (a phone number is at most 11
// digits with country code in the owner's locales, and stays
// allowed); the entropy heuristic needs length, mixed classes
// and Shannon entropy together, so ordinary long words and
// hyphenated slugs pass.
var (
	// A PEM header alone is enough: the block that follows is
	// key material whether or not the END line came along.
	pemHeaderRe = regexp.MustCompile(`(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----|\bBEGIN (?:RSA |EC |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY\b`)
	// Formats the security scanner does not carry.
	extraFormatRe = regexp.MustCompile(
		`AIza[0-9A-Za-z_-]{35}` + // Google API key
			`|glpat-[0-9A-Za-z_-]{20,}` + // GitLab PAT
			`|npm_[0-9A-Za-z]{36}` + // npm token
			`|hf_[0-9A-Za-z]{30,}` + // Hugging Face token
			`|whsec_[0-9A-Za-z]{24,}` + // webhook signing secret
			`|AGE-SECRET-KEY-1[0-9A-Z]{58}` + // age identity
			`|ssh-(?:rsa|ed25519) [A-Za-z0-9+/=]{40,}`) // SSH public key blob
	hexKeyRe = regexp.MustCompile(`\b(?:0x)?[0-9a-fA-F]{32,}\b`)
	// Grouped hex key material (deadbeef-cafebabe-…, dead beef
	// cafe babe …, de ad be ef …, single-char groups
	// d e a d …, a PGP fingerprint, 0x-prefixed groups):
	// groups of 1+ hex digits, optionally 0x-prefixed, joined
	// by any separator run, 32+ hex digits in total (checked
	// in formatScan). A MAC address is 12 hex digits and stays
	// innocent; the IPv6 shape (eight colon groups of <=4) is
	// exempted in formatScan.
	groupedHexRe = regexp.MustCompile(`\b(?:0[xX])?[0-9a-fA-F]+(?:[^0-9A-Za-z]+(?:0[xX])?[0-9a-fA-F]+)+\b`)
	// Escaped byte strings: 16+ \xXX / \u00XX / &#xXX; escapes
	// are 128+ bits of key material in escape clothing.
	escapedBytesRe = regexp.MustCompile(`(?i)(?:\\x[0-9a-f]{2}|\\u00[0-9a-f]{2}|&#x[0-9a-f]{2};?){16,}`)
	hexGroupRe     = regexp.MustCompile(`(?:0[xX])?([0-9a-fA-F]+)`)
	// Base32 TOTP secret: 16+ chars of the base32 alphabet,
	// either case, single or grouped in groups of any size
	// (single-char groups J B S W …, groups longer than 8)
	// joined by any separator run (+ * # ~ = @ … included);
	// formatScan also requires 2+ digits and a non-English
	// chunk shape, so ordinary prose stays innocent.
	base32Re        = regexp.MustCompile(`\b[A-Za-z2-7]{16,}\b`)
	base32GroupedRe = regexp.MustCompile(`\b[A-Za-z2-7]+(?:[^0-9A-Za-z]+[A-Za-z2-7]+)+\b`)
	// Discord-token shape: base64 user id (M/N…), 6-char
	// timestamp segment, 27+ char HMAC segment.
	discordRe = regexp.MustCompile(`\b[MN][A-Za-z0-9_-]{23,}\.[A-Za-z0-9_-]{6}\.[A-Za-z0-9_-]{27,}\b`)
	uuidRe    = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	// SSN / NRIC shapes with any separator run (multi-space,
	// " - ", double hyphen, dot, slash, …).
	ssnRe = regexp.MustCompile(`\b\d{3}[^0-9A-Za-z]+\d{2}[^0-9A-Za-z]+\d{4}\b`)
	// Bare Indian PAN (ABCDE1234F) and IFSC (HDFC0001234)
	// shapes: five letters + four digits + a letter, and
	// four letters + 0 + six alphanumerics. Their labels
	// already refuse; the bare formats refuse too, like
	// SSN/NRIC/IBAN shapes.
	panRe  = regexp.MustCompile(`(?i)\b[A-Z]{5}[0-9]{4}[A-Z]\b`)
	ifscRe = regexp.MustCompile(`(?i)\b[A-Z]{4}0[A-Z0-9]{6}\b`)
	// A known token prefix whose body is spaced into chunks
	// (ghp_ abcdef ghijkl …): the prefix plus a long
	// alphanumeric body, separators erased, is the token
	// the security scanner would refuse unspaced. The body
	// length is checked in formatScan.
	spacedTokenRe = regexp.MustCompile(`(?i)\b(?:ghp|gho|ghu|ghs|ghr|github_pat|glpat|npm|hf|whsec|sk|xox[baprs])[-_][^0-9A-Za-z]*[A-Za-z0-9_-]+(?:[^0-9A-Za-z]+[A-Za-z0-9_-]+)*`)
	// Alphanumeric chunks for the grouped-base64 window.
	chunkRe = regexp.MustCompile(`[A-Za-z0-9+/=_-]+`)
	// NRIC with the digits grouped any way, single-char
	// groups included (S 1 2 3 4 5 6 7 A, S+1234567+A).
	nricRe = regexp.MustCompile(`(?i)\b[STFGM](?:[^0-9A-Za-z]*\d){7}[^0-9A-Za-z]*[A-Z]\b`)
	ibanRe = regexp.MustCompile(`(?i)\b[A-Z]{2}\d{2}(?:[ ]?[A-Z0-9]{4}){2,7}(?:[ ]?[A-Z0-9]{1,3})?\b`)
	// Digit runs with any grouping separator run, unbounded
	// (space, dash, dot, slash, colon, semicolon, pipe, star,
	// hash, '+', tab, newline, " - - ", five spaces, ".....",
	// …); letters break the run, so prose stays outside it.
	// A leading '+' is not part of the run, so the E.164
	// allowance in formatScan still sees it; an interior '+'
	// is a grouping separator (4242+4242+4242+4242). The
	// total digit count decides (see formatScan).
	digitRunRe = regexp.MustCompile(`\d[0-9]*(?:[^0-9A-Za-z]+[0-9]+)*`)
	entropyRe  = regexp.MustCompile(`[A-Za-z0-9+/=_-]{20,}`)
)

// formatScan is layer 2: secret formats with no label present.
func formatScan(text string) (string, bool) {
	if pemHeaderRe.MatchString(text) || extraFormatRe.MatchString(text) ||
		hexKeyRe.MatchString(text) || uuidRe.MatchString(text) ||
		escapedBytesRe.MatchString(text) ||
		discordRe.MatchString(text) {
		return "credential", true
	}
	for _, m := range groupedHexRe.FindAllString(text, -1) {
		var groups []string
		for _, sub := range hexGroupRe.FindAllStringSubmatch(m, -1) {
			groups = append(groups, sub[1])
		}
		hexDigits, hasLetter := 0, false
		ipv6Shaped := len(groups) == 8 && strings.Contains(m, ":")
		for _, g := range groups {
			hexDigits += len(g)
			if len(g) > 4 {
				ipv6Shaped = false
			}
			for _, r := range g {
				if r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' {
					hasLetter = true
				}
			}
		}
		if hexDigits >= 32 && hasLetter && !ipv6Shaped {
			return "credential", true
		}
	}
	for _, m := range base32Re.FindAllString(text, -1) {
		if base32Like(m) {
			return "credential", true
		}
	}
	for _, m := range base32GroupedRe.FindAllString(text, -1) {
		if groupedBase32Prose(m) {
			continue
		}
		stripped := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return r
			}
			return -1
		}, m)
		if base32Like(stripped) {
			return "credential", true
		}
	}
	if panRe.MatchString(text) || ifscRe.MatchString(text) {
		return "government-id", true
	}
	for _, m := range spacedTokenRe.FindAllString(text, -1) {
		// Body = everything alphanumeric after the prefix
		// separator; 20+ body chars is a token body, not a
		// mention ("sk- board" has no such body).
		body := m
		if i := strings.IndexAny(m, "-_"); i >= 0 {
			body = m[i+1:]
		}
		if len(digitsOnlyLetters(body)) >= 20 {
			return "credential", true
		}
	}
	if groupedBase64Like(text) {
		return "credential", true
	}
	if len(security.ScanSecrets(text)) > 0 {
		return "credential", true
	}
	if ssnRe.MatchString(text) || nricRe.MatchString(text) {
		return "government-id", true
	}
	for _, m := range ibanRe.FindAllString(text, -1) {
		if ibanValid(m) {
			return "financial-account", true
		}
	}
	for _, loc := range digitRunRe.FindAllStringIndex(text, -1) {
		digits := digitsOnly(text[loc[0]:loc[1]])
		// An SSN grouped outside 3-2-4 (1 2 3 4 5 6 7 8 9,
		// 12 34 56 789): nine digits with a grouping
		// separator is the SSN shape whatever the grouping.
		// A bare 9-digit run stays allowed (documented
		// threshold edge), as do grouped dates/times (8 or
		// fewer digits).
		if len(digits) == 9 && len(text[loc[0]:loc[1]]) > 9 {
			return "government-id", true
		}
		switch {
		case len(digits) >= 13 && len(digits) <= 19 && luhnValid(digits):
			// A Luhn-valid card-length run refuses whatever
			// label or prefix it carries.
			return "credit-card", true
		case len(digits) >= 12:
			// Card/account-like run. Dates (8 digits),
			// times and local phone numbers (<=11) stay
			// allowed. Two principled allowances: an
			// E.164-shaped +-prefixed phone number
			// (11-15 digits), and a non-Luhn run in
			// labelled order/tracking/ISBN context. A
			// mislabelled account number is the bare-
			// unlabeled-value residual class; a real
			// card is caught by Luhn above.
			if phoneShaped(text, loc[0], digits) ||
				labelledNumberContext(text, loc[0]) {
				continue
			}
			return "financial-account", true
		}
	}
	if mnemonicLike(text) {
		return "credential", true
	}
	for _, tok := range entropyRe.FindAllString(text, -1) {
		if highEntropyToken(tok) {
			return "credential", true
		}
	}
	return "", false
}

// base32Like reports whether a base32-alphabet string (16+
// chars, separators already stripped) looks like a TOTP secret:
// at least two digits, and not English-chunked. A word-shaped
// token (HELLO2WORLD3EXAMPLE) splits by its digits into chunks
// that each carry a vowel; a random base32 secret's chunks
// almost never all do (JBSWY3DPEHPK3PXP: JBSWY has no vowel).
func base32Like(s string) bool {
	if len(s) < 16 {
		return false
	}
	digits, vowels := 0, 0
	var chunks []string
	cur := ""
	flush := func() {
		if cur != "" {
			chunks = append(chunks, cur)
			cur = ""
		}
	}
	for _, r := range s {
		switch {
		case r >= '2' && r <= '7':
			digits++
			flush()
		case strings.ContainsRune("aeiouAEIOU", r):
			vowels++
			cur += string(r)
		default:
			cur += string(r)
		}
	}
	flush()
	if digits < 2 {
		return false
	}
	if len(chunks) >= 2 && vowels >= 4 {
		english := true
		for _, c := range chunks {
			if len(c) < 3 || !strings.ContainsAny(c, "aeiouAEIOU") {
				english = false
				break
			}
		}
		if english {
			return false
		}
	}
	return true
}

// groupedBase32Prose reports whether a grouped base32-alphabet
// match is ordinary prose rather than a grouped secret: at
// least two groups are word-like (3+ letters, vowel ratio at
// least 0.3, digits only at an edge — "client", "sunshine42").
// A grouped secret's chunks (JBSW, Y3DP, EHPK, 3PXP, or
// single letters) are consonant clusters, not words, so
// "client id is sunshine42" stays allowed while every
// grouping of a real secret still refuses.
func groupedBase32Prose(m string) bool {
	wordLike := 0
	for _, group := range strings.FieldsFunc(m, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		letters, vowels := 0, 0
		firstLetter, lastLetter := -1, -1
		runes := []rune(group)
		for i, r := range runes {
			if unicode.IsLetter(r) {
				if firstLetter < 0 {
					firstLetter = i
				}
				lastLetter = i
				letters++
				if strings.ContainsRune("aeiouAEIOU", r) {
					vowels++
				}
			}
		}
		edgeDigits := true
		for i, r := range runes {
			if unicode.IsDigit(r) && i > firstLetter && i < lastLetter {
				edgeDigits = false
			}
		}
		if letters >= 3 && edgeDigits &&
			float64(vowels)/float64(letters) >= 0.3 {
			wordLike++
		}
	}
	return wordLike >= 2
}

// digitsOnlyLetters strips everything but ASCII letters and
// digits (the body of a spaced token, separators erased).
func digitsOnlyLetters(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' ||
			r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, s)
}

// groupedBase64Like reports whether text carries base64 key
// material split into short chunks (kX9f Q2mZ 8pL4 …): a run
// of 4+ candidate chunks — each 2-8 chars, carrying a digit
// and a letter or mixed case, never a plain lowercase word —
// whose joined length is 32+ with token entropy. Ordinary
// prose breaks the run at every word; a grouped secret's
// chunks are digit-bearing consonant clusters throughout.
func groupedBase64Like(text string) bool {
	candidate := func(chunk string) bool {
		if len(chunk) < 2 || len(chunk) > 8 {
			return false
		}
		var lower, upper, digit bool
		for _, r := range chunk {
			switch {
			case r >= 'a' && r <= 'z':
				lower = true
			case r >= 'A' && r <= 'Z':
				upper = true
			case r >= '0' && r <= '9':
				digit = true
			}
		}
		return digit && (lower || upper) || lower && upper
	}
	var run []string
	flush := func() bool {
		if len(run) < 4 {
			return false
		}
		joined := strings.Join(run, "")
		return len(joined) >= 32 && highEntropyToken(joined)
	}
	for _, chunk := range chunkRe.FindAllString(text, -1) {
		if candidate(chunk) {
			run = append(run, chunk)
			continue
		}
		if flush() {
			return true
		}
		run = nil
	}
	return flush()
}

// highEntropyToken: 20+ chars, at least three character classes
// (lower/upper/digit/symbol), Shannon entropy >= 4.3 bits/char.
// Random base64 sits near 5.5-6; English compounds and slugs sit
// well under 4.3 or lack the class mix.
func highEntropyToken(tok string) bool {
	var lower, upper, digit, symbol bool
	counts := map[rune]int{}
	for _, r := range tok {
		counts[r]++
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		default:
			symbol = true
		}
	}
	classes := 0
	for _, b := range []bool{lower, upper, digit, symbol} {
		if b {
			classes++
		}
	}
	if classes < 3 || !digit {
		return false
	}
	n := float64(len([]rune(tok)))
	entropy := 0.0
	for _, c := range counts {
		p := float64(c) / n
		entropy -= p * math.Log2(p)
	}
	return entropy >= 4.3
}

// banglishWords are romanised-Bengali function and everyday
// words. They break a mnemonic run exactly like English
// stopwords: a seed phrase is English wordlist words with no
// grammar, while Banglish prose ("ami protidin sokale ghum
// theke uthe cha khai tarpor office jai ebong sondhay basay
// fire asi") carries its grammar in these words. Without
// this shape the detector read the owner's romanised Bengali
// as a seed phrase. Words that are also English/BIP39 words
// (fire, office, train) are deliberately absent.
var banglishWords = map[string]bool{
	"ami": true, "tumi": true, "apni": true, "amra": true,
	"tomra": true, "tara": true, "amar": true, "tomar": true,
	"apnar": true, "amader": true, "tader": true, "tar": true,
	"era": true, "ora": true, "keno": true, "kivabe": true,
	"kothay": true, "kokhon": true, "konta": true, "kar": true,
	"kake": true, "nai": true, "nei": true, "ache": true,
	"chilo": true, "hobe": true, "hoy": true, "hoise": true,
	"hoto": true, "kore": true, "kori": true, "koro": true,
	"koren": true, "korbo": true, "korbe": true, "korte": true,
	"koreche": true, "theke": true, "diye": true, "jonno": true,
	"sathe": true, "moddhe": true, "upore": true, "niche": true,
	"age": true, "pore": true, "ekhon": true, "tokhon": true,
	"jokhon": true, "kintu": true, "ebong": true, "tai": true,
	"karon": true, "jodi": true, "tahole": true, "mane": true,
	"moto": true, "khub": true, "beshi": true, "kom": true,
	"ekta": true, "ekjon": true, "naki": true, "protidin": true,
	"sokale": true, "sondhay": true, "rate": true, "dupure": true,
	"bikale": true, "basay": true, "bashay": true, "ghum": true,
	"sokal": true, "sondha": true, "dupur": true, "bikal": true,
	"ajke": true, "agamikal": true, "gotokal": true, "khai": true,
	"khay": true, "khabo": true, "jai": true, "jay": true,
	"jabo": true, "asi": true, "ashe": true, "asbo": true,
	"firbo": true, "uthe": true, "uthi": true, "boshe": true,
	"dariye": true, "hete": true, "chole": true, "thake": true,
	"thaki": true, "thakbo": true, "dekhe": true, "dekhi": true,
	"shune": true, "boli": true, "bole": true, "bolbo": true,
	"chai": true, "lage": true, "lagbe": true, "pare": true,
	"pari": true, "parbo": true, "chay": true, "bhalo": true,
	"kharap": true, "boro": true, "choto": true, "notun": true,
	"purano": true, "sundor": true, "gorom": true, "thanda": true,
	"brishti": true, "pani": true, "bhat": true, "ruti": true,
	"mach": true, "mangsho": true, "bazar": true, "dokan": true,
	"rasta": true, "gari": true, "kaj": true, "kaje": true,
	"bondhu": true, "bhai": true, "chele": true, "meye": true,
	"manush": true, "gram": true, "shohor": true, "desh": true,
	"bari": true, "ghor": true, "dorja": true, "janala": true,
	"kinbo": true, "ranna": true, "korba": true, "firba": true,
	"tarataari": true, "taratari": true, "deri": true,
}

// mnemonicLike reports whether text contains a run of 12+ short
// lowercase ASCII words with no stopwords whose last-12 window
// holds at least 8 distinct words, or one word repeated at
// least 8 times — the shapes of a BIP39 seed phrase (its word
// list is ASCII), including the canonical repeated-word test
// vectors (abandon x11 + about, zoo x11 + wrong;
// distinct-in-window 2). A checksum-valid phrase with moderate
// repetition (3-7 distinct, no dominant word) is the bounded
// residual: exact BIP39 checksum validation would need the
// embedded 2048-word list. Ordinary prose breaks the run with
// stopwords and longer words; a bare list of 12+ short nouns
// refuses too, the safe direction for seed material
// (documented P2 cost). Tokenisation keeps combining marks
// with their word and only ASCII words count, so ordinary
// Bengali prose — whose vowel signs and virama are marks, not
// word breaks — never fragments into a mnemonic run.
func mnemonicLike(text string) bool {
	var run []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsMark(r)
	}) {
		ascii := true
		for _, r := range w {
			if r < 'a' || r > 'z' {
				ascii = false
				break
			}
		}
		if !ascii || len(w) < 3 || len(w) > 8 || stopwords[w] ||
			banglishWords[w] {
			run = nil
			continue
		}
		run = append(run, w)
		if len(run) >= 12 {
			counts := map[string]int{}
			dominant := 0
			for _, x := range run[len(run)-12:] {
				counts[x]++
				if counts[x] > dominant {
					dominant = counts[x]
				}
			}
			if len(counts) >= 8 || dominant >= 8 {
				return true
			}
		}
	}
	return false
}

// phoneShaped reports whether the digit run at byte offset
// start is an E.164-shaped international phone number: a '+'
// immediately before it (allowing one space), 11-15 digits,
// first digit non-zero. Luhn-valid card-length runs are refused
// before this is consulted.
func phoneShaped(text string, start int, digits string) bool {
	if len(digits) < 11 || len(digits) > 15 || digits[0] == '0' {
		return false
	}
	before := strings.TrimRight(text[:start], " ")
	return strings.HasSuffix(before, "+")
}

// labelledNumberContext reports whether the text just before a
// digit run labels it an order/tracking/ISBN number — ordinary
// commerce identifiers that are routinely 12+ digits. Bounded
// to the preceding ~48 runes. The label may be glued to
// neighbouring field text by the pairwise splice ("Fact 1" +
// "order number …" tokenises 1order; "Fact" + "order …"
// tokenises factorder), so a token also counts when it is the
// label with digits trimmed, or carries the label as a prefix
// or suffix with at least two glued runes (border, remainder
// one rune, does not count).
func labelledNumberContext(text string, start int) bool {
	before := []rune(text[:start])
	if len(before) > 48 {
		before = before[len(before)-48:]
	}
	labels := []string{"order", "tracking", "isbn", "shipment",
		"parcel", "waybill", "awb"}
	for _, tok := range gateTokens(string(before), true) {
		trimmed := strings.Trim(tok, "0123456789")
		for _, label := range labels {
			if trimmed == label {
				return true
			}
			if strings.HasPrefix(tok, label) &&
				len([]rune(tok))-len(label) >= 2 {
				return true
			}
			if strings.HasSuffix(tok, label) &&
				len([]rune(tok))-len(label) >= 2 {
				return true
			}
		}
	}
	return false
}

func digitsOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// ibanValid is the IBAN mod-97 check, so ordinary words with a
// country-code prefix are not refused.
func ibanValid(s string) bool {
	s = strings.ReplaceAll(strings.ToUpper(s), " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	rearranged := s[4:] + s[:4]
	rem := 0
	for _, r := range rearranged {
		switch {
		case r >= '0' && r <= '9':
			rem = (rem*10 + int(r-'0')) % 97
		case r >= 'A' && r <= 'Z':
			v := int(r-'A') + 10
			rem = (rem*10 + v/10) % 97
			rem = (rem*10 + v%10) % 97
		default:
			return false
		}
	}
	return rem == 1
}

// luhnValid is the card-number checksum.
func luhnValid(digits string) bool {
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

// NeverStoreCategory reports whether text matches the never-store
// gate (label lexeme present, or a secret format) and if so the
// category only. The matched content is never returned, logged
// or stored: a refusal is auditable by category and count.
func NeverStoreCategory(text string) (category string, refused bool) {
	// Normalise first (zero-width strip, fullwidth/digit-script
	// and homoglyph folding) so both layers see the label or
	// format the owner preview shows.
	text = normalizeGateText(text)
	if category, refused := labelScan(text); refused {
		return category, true
	}
	return formatScan(text)
}

// NeverStoreCategoryFields is the gate over a candidate/proposal
// field set: every field alone, all fields joined, and every
// ordered pairwise splice (a+b with no separator). A label in one
// field refuses whatever the other fields hold; a lexeme or
// format split across a field boundary is caught by the splice.
func NeverStoreCategoryFields(fields ...string) (category string, refused bool) {
	for _, f := range fields {
		if category, refused := NeverStoreCategory(f); refused {
			return category, true
		}
	}
	if category, refused := NeverStoreCategory(strings.Join(fields, "\n")); refused {
		return category, true
	}
	for i, a := range fields {
		for j, b := range fields {
			if i == j || a == "" || b == "" {
				continue
			}
			if category, refused := NeverStoreCategory(a + b); refused {
				return category, true
			}
		}
	}
	return "", false
}

// displayCategory renders a category for owner-facing redaction
// notes without using a label lexeme, so the note itself never
// trips the gate when the proposal carrying it is validated.
func displayCategory(category string) string {
	switch category {
	case "credential":
		return "authentication material"
	case "credit-card":
		return "payment card"
	case "financial-account":
		return "financial account"
	case "government-id":
		return "government id"
	default:
		return category
	}
}

// RedactedPreview renders existing memory content for an owner
// proposal preview without ever copying a secret into the
// proposal: clean content is shown (truncated with a marker),
// secret-bearing content is replaced by a category-only
// redaction note. The owner still sees which memory, its type
// and that content is withheld.
func RedactedPreview(m TypedMemory) string {
	joined := m.Name + "\n" + m.Description + "\n" + m.Body
	if category, refused := NeverStoreCategory(joined); refused {
		// No slug here: when the name itself is the secret, its
		// slug is the secret with hyphens. Type and category are
		// enough for the owner to know what applying acts on;
		// the proposal id addresses the decision. The wording
		// avoids label lexemes and long mnemonic-shaped runs,
		// so the note itself passes the gate.
		return fmt.Sprintf("[redacted: type %s; the current content matches the never-store list (%s) and is withheld from this proposal; applying acts on this memory without copying it]",
			m.Type, displayCategory(category))
	}
	preview := "type: " + string(m.Type) + "\ndescription: " + m.Description + "\n" + strings.TrimSpace(m.Body)
	if r := []rune(preview); len(r) > 1500 {
		preview = string(r[:1500]) + "\n[…truncated in preview; full current content is in the memory file]"
	}
	return preview
}

// SafeSlugLabel renders a memory slug for proposal text, audit
// logs and CLI warnings without embedding a secret-shaped name
// or slug: when either matches the never-store gate the label is
// redacted. Addressing still uses the real slug in structured
// fields; only human/log rendering goes through here.
func SafeSlugLabel(name, slug string) string {
	if _, refused := NeverStoreCategory(name); refused {
		return "[redacted slug]"
	}
	if _, refused := NeverStoreCategory(slug); refused {
		return "[redacted slug]"
	}
	return slug
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}
