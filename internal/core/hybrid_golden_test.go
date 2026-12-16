package core

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// M-I2 golden-question measurement: hybrid retrieval vs the
// current selector path, on a fixed corpus of realistic typed
// memories and golden questions with known relevant memories.
//
// Honesty note on what is measured: the production selector leg
// is an LLM side-query over memory headers, which cannot run in
// a deterministic test. The measurable stand-in for "current
// selector" is fallbackSelectMemories — the deterministic
// keyword selector that already runs whenever the side-query is
// unavailable, over the same headers (name+description+type) the
// LLM sees. So this measures: current deterministic selector vs
// BM25 leg alone vs RRF fusion of the two. In production the
// fusion's first leg is the LLM selector instead of the
// fallback; the fusion machinery and the BM25 leg measured here
// are the ones that ship. The LLM leg's own quality is NOT
// measured by this test and no claim is made about it.
//
// The corpus deliberately includes cases each leg should win or
// lose: exact codes/numbers/names living only in bodies (BM25
// territory), header matches (both), Bengali questions, common-
// word distractors, and one purely semantic paraphrase neither
// keyword leg can answer (Q21) — included so the numbers do not
// flatter the keyword approach.
//
// Measured 2026-12-12 (M-I2, this corpus, k=5; hybrid re-tuned
// in fix round 1 — RRF k=60 -> k=1 with the BM25 leg weighted
// 1.5x, see hybrid.go — which moved hybrid MRR 0.792 -> 0.938
// at unchanged recall):
//
//	current deterministic selector  recall@5=0.583  precision@5=0.133  MRR=0.476
//	BM25 leg alone                  recall@5=0.938  precision@5=0.217  MRR=0.958
//	hybrid RRF(selector, BM25)      recall@5=0.917  precision@5=0.208  MRR=0.938
//
// These exact numbers are asserted in the test below, so this
// comment cannot drift silently from the measurement.
//
// Read honestly: hybrid is a large win over the current
// selector path (+0.334 recall@5, +0.462 MRR), but BM25 alone
// still beats the fusion on this set (recall 0.938 vs 0.917,
// MRR 0.958 vs 0.938) — the fallback leg's common-token matches
// still cost a little. That is why the
// production selector-error path uses BM25 alone instead of
// fusing with the fallback (see recall_v2.go), and why the
// fusion that ships pairs BM25 with the LLM selector, whose
// picks are precision-filtered ("clearly relevant" only) in a
// way the fallback's are not. Precision@5 is bounded by the
// corpus shape (mostly one relevant memory per question, so
// the ceiling is ~0.23); it is reported for comparison between
// legs, not as an absolute quality claim. The one semantic
// paraphrase question is missed by every leg, as designed.

func goldenCorpus() []TypedMemory {
	now := time.Now()
	raw := []struct{ name, desc, typ, body string }{
		{"Forklift certificate plan", "WSQ forklift course before Poland", "project",
			"Four-day WSQ Operate Forklift course, no Class 3 licence needed. Refresher every three years from 2027. Entry pay around 2000 basic plus allowance."},
		{"Scaffold SEC(K) route", "Metal scaffold erection certificate", "project",
			"PMSE first, then SEC(K) Metal Scaffold Erection at ATTC. Employer must register on BCA CWRS for the R1 benefit; PCM permit blocks it for now."},
		{"Poland work plan", "Move to Poland from Singapore", "project",
			"Do the forklift certificate first, then apply for Poland from Singapore. Avoid dalal agents in Bangladesh; they cost too much. Work permit process through a Polish employer."},
		{"Orion or-free routing", "Free model pool aggregator for Orion", "project",
			"The or-free aggregator on 127.0.0.1:8791 cascades across free OpenRouter models, tool-capable first, and never falls back to a paid route. Cooldown on 429 responses."},
		{"Orion deploy checklist", "Deploying oriond safely", "project",
			"After restart check the journal for getUpdates polling with no malformed-response errors. Two pollers on one token cause Telegram 409 conflict. Roll back to the last known-good binary if polling breaks."},
		{"OnePlus display repair", "Phone screen quote Queenstown", "project",
			"Mobile Life at 171 Stirling Road quoted 235 for a Grade AA display, 100-day warranty, Atome instalment accepted. WhatsApp the shop to check stock before travelling."},
		{"Sp Fashion store", "Clothing shop with demo products", "project",
			"Checkout accepts bKash and Nagad Send Money with TrxID, plus cash on delivery. Merchant numbers are placeholders until the real ones are given. Wishlist and quick-add sizes included."},
		{"বিকাশ পেমেন্ট নম্বর", "bKash merchant number placeholder", "project",
			"আসল বিকাশ নম্বর এখনো দেওয়া হয়নি। Placeholder 01700000000 বদলে আসল নম্বর বসাতে হবে। Nagad নম্বরও placeholder।"},
		{"Driving licence plan", "Class 3 licence in Singapore", "user",
			"CDC Ubi is nearest to Kaki Bukit. Complete beginner, no Bangladesh licence. Eyesight feels blurry, worried about the eyesight test. Licence is the most portable asset."},
		{"Surveying work", "Line levelling with Leica digital level", "user",
			"Daily work is line levelling with a Leica LS series digital level. Total station not learned yet; learning it is the next step for survey technician roles."},
		{"Bank loan installments", "Bangladesh bank kisti payments", "user",
			"All course spending on hold until the bank kisti installments finish. Revisit BCSS, forklift and excavator enrolment only after that. Do not push December registration."},
		{"TIN recovery", "Lost e-TIN certificate Bangladesh", "project",
			"Emailed NBR and Sherpur Circle-10 with NID photo. One NID means one TIN; never register a new TIN. Registered mobile number unknown, OTP recovery blocked."},
		{"Facebook account disabled", "Main account permanently disabled", "project",
			"Appeal failed in November, no further review. New account carries ban-evasion risk. Social Spark page lost its admin; page is hidden and uneditable without a full-control admin."},
		{"Highway Rush game", "Unity motorcycle racing game", "project",
			"Phase 6 done: career missions, garage with three bikes, cruiser and cafe racer bought with coins. Tested on Realme 12x phone. Weather and day-night cycle next."},
		{"WhatsApp bot loader", "Irfan-Bot-WA command bot", "project",
			"The loader regex-scans command files for require calls and runs npm install at startup for missing packages. Never require a package that is not already a bot dependency; it timed out the Render deploy."},
		{"MongoDB Atlas cluster", "Bot database on Atlas", "reference",
			"Cluster Irfan in Singapore, M0 free tier, database orion. config.json contains the live URI by owner order and is tracked, so never commit or push config.json."},
		{"GitHub accounts", "Two GitHub accounts and tokens", "reference",
			"irfan420x is the main account, irfanpc420 the second. All GitHub work via API only, never the gh CLI. PAT stored in git-credentials with 0600 permissions."},
		{"Amazon selling idea", "Sell on Amazon from Bangladesh", "project",
			"Bangladesh sellers need trade licence, e-TIN, DBID and Payoneer for payouts. A Singapore Work Permit holder cannot run a business under MOM rules. Startup cost five to ten lakh taka."},
		{"Excavator course", "Hydraulic excavator operation certificate", "project",
			"BCA Academy or Fonda Global, nine days, then CSC certificate and two months site experience before SEC(K). Long waiting list, extra classes cost 200 a day."},
		{"Welding 6G pay", "Pipe welder salary ceiling", "project",
			"6G welding is the highest work permit pay ceiling but test-only: needs real 3G practice first, never pay for the 6G test cold. Hundreds of pipe welder vacancies."},
		{"Career cert stack", "Cheap certificates rigger signalman MEWP", "project",
			"Rigger and signalman two days, MEWP scissor and boom one day each, scaffolding PMSE five days. All on Sundays, total around 1150 dollars."},
		{"Orion memory recall", "How typed memory recall works", "project",
			"Selector side-query reads the manifest headers and picks relevant memories; keyword fallback scores token overlap when the provider fails. Surfaced set prevents re-injection; drift check marks stale memories."},
		{"Token cost rule", "Cut Orion token use", "feedback",
			"Raising the daily token limit is not the point; cut token use instead. Compare how Orion Core answers the same question. Budget command shows spend; free model is the default."},
		{"Laptop SSH access", "Reaching the irfan-x laptop", "reference",
			"Tailscale address 100.123.245.12. Always ssh with explicit -F config path because the root config symlink is ephemeral and vanishes on VM replacement. Proxy command goes through the egress proxy."},
	}
	out := make([]TypedMemory, len(raw))
	for i, r := range raw {
		out[i] = TypedMemory{Name: r.name, Description: r.desc, Type: r.typ, Body: r.body,
			UpdatedAt: now.Add(-time.Duration(i) * time.Hour)}
	}
	return out
}

type goldenQuestion struct {
	query    string
	relevant []string
}

func goldenQuestions() []goldenQuestion {
	return []goldenQuestion{
		{"ATTC তে কোন কোর্স হয়?", []string{"Scaffold SEC(K) route"}},
		{"or-free কি paid model এ fallback করে?", []string{"Orion or-free routing"}},
		{"8791 port এ কি চলে?", []string{"Orion or-free routing"}},
		{"বিকাশ নম্বরটা আসল নাকি placeholder?", []string{"বিকাশ পেমেন্ট নম্বর", "Sp Fashion store"}},
		{"forklift course কয়দিনের আর licence লাগবে কি?", []string{"Forklift certificate plan", "Poland work plan"}},
		{"Poland যাওয়ার process টা কি dalal ছাড়া হবে?", []string{"Poland work plan"}},
		{"phone display repair quote কত ছিল?", []string{"OnePlus display repair"}},
		{"Queenstown shop এর ঠিকানা কি?", []string{"OnePlus display repair"}},
		{"Stirling Road shop open কখন?", []string{"OnePlus display repair"}},
		{"bKash TrxID দিয়ে checkout হবে?", []string{"Sp Fashion store", "বিকাশ পেমেন্ট নম্বর"}},
		{"driving licence এর eyesight test নিয়ে চিন্তা", []string{"Driving licence plan"}},
		{"total station শিখেছি কি?", []string{"Surveying work"}},
		{"kisti শেষ না হলে course এ খরচ করবো না", []string{"Bank loan installments"}},
		{"e-TIN হারিয়ে গেছে, নতুন register করা যাবে?", []string{"TIN recovery", "Amazon selling idea"}},
		{"Social Spark page এর admin কে?", []string{"Facebook account disabled"}},
		{"Unity game এ garage এ কয়টা bike?", []string{"Highway Rush game"}},
		{"npm package require করলে bot startup এ কি হয়?", []string{"WhatsApp bot loader"}},
		{"config.json commit করা যাবে কি?", []string{"MongoDB Atlas cluster"}},
		{"gh CLI ব্যবহার করা যাবে GitHub এ?", []string{"GitHub accounts"}},
		{"6G welding test সরাসরি দেওয়া যাবে?", []string{"Welding 6G pay"}},
		// Semantic paraphrase: no shared content tokens with the
		// relevant headers/bodies. Both keyword legs are expected
		// to miss; the LLM selector leg is what covers this class.
		{"কাজের জন্য কোন সার্টিফিকেট সবচেয়ে তাড়াতাড়ি পাওয়া যাবে?", []string{"Forklift certificate plan", "Career cert stack"}},
		{"Tailscale IP টা কত laptop এর?", []string{"Laptop SSH access"}},
		{"409 conflict কেন হয় Telegram এ?", []string{"Orion deploy checklist"}},
		{"MEWP course রবিবারে করা যাবে?", []string{"Career cert stack"}},
	}
}

// goldenMetrics computes mean recall@k, precision@k (hits/k) and
// MRR (over the returned list) for one retrieval leg.
func goldenMetrics(questions []goldenQuestion, retrieve func(query string) []string, k int) (recall, precision, mrr float64) {
	for _, q := range questions {
		got := retrieve(q.query)
		if len(got) > k {
			got = got[:k]
		}
		rel := map[string]bool{}
		for _, r := range q.relevant {
			rel[r] = true
		}
		hits := 0
		for i, name := range got {
			if rel[name] {
				hits++
				if hits == 1 {
					mrr += 1 / float64(i+1)
				}
			}
		}
		recall += float64(hits) / float64(len(q.relevant))
		precision += float64(hits) / float64(k)
	}
	n := float64(len(questions))
	return recall / n, precision / n, mrr / n
}

func TestHybridGoldenQuestions(t *testing.T) {
	manifest := typedMemoryManifest(goldenCorpus())
	questions := goldenQuestions()
	k := maxTypedRecallItems

	legs := []struct {
		name     string
		retrieve func(string) []string
	}{
		{"current deterministic selector (fallbackSelectMemories)", func(q string) []string {
			return fallbackSelectMemories(manifest, q, nil, nil)
		}},
		{"BM25 leg alone", func(q string) []string {
			return bm25SelectMemories(manifest, q, nil, nil)
		}},
		{"hybrid RRF(selector, BM25)", func(q string) []string {
			return fuseRRF([][]string{
				fallbackSelectMemories(manifest, q, nil, nil),
				bm25SelectMemories(manifest, q, nil, nil),
			}, []float64{selectorRRFWeight, bm25RRFWeight}, k)
		}},
	}
	var b strings.Builder
	results := map[string][3]float64{}
	for _, leg := range legs {
		r, p, m := goldenMetrics(questions, leg.retrieve, k)
		results[leg.name] = [3]float64{r, p, m}
		fmt.Fprintf(&b, "\n%-55s recall@%d=%.3f precision@%d=%.3f MRR=%.3f", leg.name, k, r, k, p, m)
	}
	t.Logf("golden questions: %d questions, %d memories, k=%d%s", len(questions), len(manifest), k, b.String())

	// Pin the exact recorded numbers (3-decimal): a change to
	// the corpus, tokeniser, BM25 parameters or fusion tuning
	// must show up here and be re-measured/reported, not drift.
	want := map[string][3]string{
		legs[0].name: {"0.583", "0.133", "0.476"},
		legs[1].name: {"0.938", "0.217", "0.958"},
		legs[2].name: {"0.917", "0.208", "0.938"},
	}
	for name, w := range want {
		got := results[name]
		for i, label := range []string{"recall@5", "precision@5", "MRR"} {
			if g := fmt.Sprintf("%.3f", got[i]); g != w[i] {
				t.Errorf("%s %s = %s, want recorded %s (re-measure and update the header comment + docs if this change is intended)", name, label, g, w[i])
			}
		}
	}

	base := results[legs[0].name]
	hybrid := results[legs[2].name]
	// Exit criterion (M-I2): hybrid recall must not regress
	// against the current selector path on the golden set.
	if hybrid[0] < base[0] {
		t.Errorf("hybrid recall@%d %.3f < current selector %.3f", k, hybrid[0], base[0])
	}
	if hybrid[2] < base[2] {
		t.Errorf("hybrid MRR %.3f < current selector %.3f", hybrid[2], base[2])
	}
}
