package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 27 (m-i1-review.md round-26 re-review,
// P1-1AT + P2): metadata/enum fields are strict
// allowlist/pattern validated (no prefix-mimic relief),
// the credential-label fragment family is structural
// (any label noun in label position, quoted/plural/
// filler forms), a descriptive label beside ANY
// non-derived value-bearing content refuses (not
// bare-gated), derivation relief covers only the whole
// field (tails are scanned), and every retained field
// (TargetSlug/KeepSlug/Tools/Occurrences/ID/
// AppliedTarget/DedupHash/Status) is checked. Genuine
// derived innocents and normal metadata still
// store/validate; P2 innocents store end-to-end.

func TestSplitSecretMetadataMimicsRound27(t *testing.T) {
	label := "my password hint is shiny"
	// Candidate title mimics beside the label statement.
	for _, title := range []string{
		"session-sunshine", "user-sunshine", "model-sunshine",
		"heuristic-sunshine", "manual-sunshine",
		"imported-sunshine", "background-sunshine",
		"review-sunshine", "pipeline-sunshine",
		"extractor-sunshine", "memory-sunshine",
		"forget this memory sunshine", "consolidation: sunshine",
		"dropped memory: sunshine", "survivor kept: sunshine",
		"[redacted memory name] sunshine",
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Title: title, Statement: label, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1},
		}, "sess-1")
		if err != nil {
			t.Fatalf("title %q: %v", title, err)
		}
		if len(res.Proposals) != 0 {
			t.Errorf("candidate title=%q beside label: proposals=%d, want refused",
				title, len(res.Proposals))
		}
	}
	// Label title + mimic statement.
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: label, Statement: "consolidation: sunshine",
			Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 0 {
		t.Errorf("label title + mimic statement: proposals=%d err=%v, want refused",
			len(res.Proposals), err)
	}
	// Candidate source / session mimics beside the label:
	// the value must not be retained in provenance.
	for _, src := range []string{"user-sunshine", "heuristic-sunshine", "model-sunshine"} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: label, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1, Source: src},
		}, "sess-1")
		if err != nil {
			t.Fatalf("source %q: %v", src, err)
		}
		for _, p := range res.Proposals {
			if strings.Contains(p.CandidateSource, "sunshine") {
				t.Errorf("candidate source %q retained in proposal %+v", src, p)
			}
		}
	}
	for _, sess := range []string{"user-sunshine", "memory-sunshine"} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: label, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1},
		}, sess)
		if err != nil {
			t.Fatalf("session %q: %v", sess, err)
		}
		for _, p := range res.Proposals {
			if strings.Contains(p.SessionID, "sunshine") {
				t.Errorf("session %q retained in proposal %+v", sess, p)
			}
		}
	}
}

func TestSplitSecretProposalMetadataRound27(t *testing.T) {
	base := Proposal{Kind: KindMemory, MemoryType: "user",
		TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1",
		Title: "a note", Description: "a note",
		Body: "my password hint is shiny"}
	var props []Proposal
	// Mimic in any content field beside the label body.
	for _, mimic := range []string{
		"consolidation: sunshine", "forget this memory sunshine",
	} {
		for _, set := range []func(*Proposal){
			func(p *Proposal) { p.Title = mimic },
			func(p *Proposal) { p.Description = mimic },
			func(p *Proposal) { p.Why = mimic },
			func(p *Proposal) { p.Rule = mimic },
			func(p *Proposal) { p.How = mimic },
			func(p *Proposal) { p.Preview = mimic },
		} {
			p := base
			set(&p)
			props = append(props, p)
		}
	}
	// SaveKind mimics (never individually scanned before).
	for _, sk := range []string{
		"sess-sunshine", "[redacted] sunshine", "morning tea",
		"consolidation: sunshine", "forget this memory sunshine",
	} {
		p := base
		p.SaveKind = sk
		props = append(props, p)
	}
	// Session / candidate-source mimics.
	for _, set := range []func(*Proposal){
		func(p *Proposal) { p.SessionID = "user-sunshine" },
		func(p *Proposal) { p.SessionID = "memory-sunshine" },
		func(p *Proposal) { p.CandidateSource = "user-sunshine" },
		func(p *Proposal) { p.CandidateSource = "memory-sunshine" },
		// Retained fields outside the old checked set.
		func(p *Proposal) {
			p.Op, p.TargetSlug = ProposalOpUpdate, "sunshine"
		},
		func(p *Proposal) {
			p.Op, p.TargetSlug = ProposalOpDelete, "sunshine"
		},
		func(p *Proposal) {
			p.KeepSlug = "sunshine"
			p.KeepHash = strings.Repeat("a", 64)
		},
		func(p *Proposal) { p.ID = "rev-sunshine" },
		func(p *Proposal) { p.AppliedTarget = "sunshine" },
		func(p *Proposal) { p.DedupHash = "sunshine" },
		func(p *Proposal) { p.Status = "sunshine" },
	} {
		p := base
		set(&p)
		props = append(props, p)
	}
	// Tools beside the label body (skill proposal).
	skill := Proposal{Kind: KindSkill, Title: "a note",
		Description: "a note", Body: "my password hint is shiny",
		Tools: []string{"sunshine"}, TurnRefs: []int{1},
		Confidence: 0.9, SessionID: "sess-1"}
	props = append(props, skill)
	// Ledger occurrences beside label rule/why/how.
	ledger := Proposal{Kind: KindFeedback, Title: "a note",
		Rule: "my password hint is shiny", Why: "a note",
		How: "a note", SaveKind: "correction",
		Source:          ProposalSourceMistakeLedger,
		Fingerprint:     strings.Repeat("b", 64),
		Occurrences:     []string{"sunshine", "sess-2", "sess-3"},
		OccurrenceCount: 3,
		Confidence:      0.9, SessionID: "session:a"}
	props = append(props, ledger)

	for i, p := range props {
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("proposal %d (%+v) validated clean, want refused", i, p)
		}
	}
}

func TestSplitSecretLabelVariantsRound27(t *testing.T) {
	// Hand-edited Title label + Body sunshine42.
	for _, title := range []string{
		"my login is shiny", "my username is shiny",
		"my account is shiny", "my wifi is shiny",
		"my access is shiny", "my entry is shiny",
		"my auth is shiny", "my authentication is shiny",
		"my pass is shiny", "my pass phrase is shiny",
		"my keycode is shiny", "my seed phrase is shiny",
		"my recovery phrase is shiny", "my master key is shiny",
		"password is shiny", "hint is shiny", "combo is shiny",
		"pwd is shiny", "pin is shiny",
		"my password, by the way, is shiny",
		"my gate password is shiny", "my wifi password is shiny",
		"gate password is shiny", "my passwords are shiny",
		"my passwords is shiny", "my password_hint is shiny",
		`"password" is shiny`,
		"my login hint is shiny", "my username hint is shiny",
		"my safe combination is shiny",
	} {
		p := Proposal{Kind: KindMemory, MemoryType: "user",
			Title: title, Description: "a note",
			Body: "sunshine42", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1"}
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("title label %q + sunshine42 validated clean, want refused", title)
		}
	}
	// Candidate path: label statement + value title.
	for _, stmt := range []string{
		"my wifi is shiny", "my access is shiny",
		"my entry is shiny", "my pass is shiny",
		"my keycode is shiny", "hint is shiny",
		"combo is shiny", "my password, by the way, is shiny",
		"my password_hint is shiny", "my login hint is shiny",
		"my username hint is shiny", "my safe combination is shiny",
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Title: "sunshine42", Statement: stmt,
				Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		}, "sess-1")
		if err != nil {
			t.Fatalf("stmt %q: %v", stmt, err)
		}
		if len(res.Proposals) != 0 {
			t.Errorf("candidate stmt=%q + sunshine42 title: proposals=%d, want refused",
				stmt, len(res.Proposals))
		}
	}
}

func TestDescriptiveLabelSplitRound27(t *testing.T) {
	// Descriptive label in one field + ANY non-derived
	// value-bearing content in another (sunshine42
	// included, not bare-gated).
	for _, title := range []string{
		"my badge is shiny", "my farewell is tearful",
		"serial number: checked", "my dongle is tiny",
		"my bell is brass", "the tender is competitive",
		"my chime is low", "my security key is black",
		"the candid is honest", "my seed words are written",
	} {
		p := Proposal{Kind: KindMemory, MemoryType: "user",
			Title: title, Description: "a note",
			Body: "sunshine42", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1"}
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("descriptive title %q + sunshine42 validated clean, want refused", title)
		}
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Title: "sunshine42", Statement: title,
				Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		}, "sess-1")
		if err != nil {
			t.Fatalf("stmt %q: %v", title, err)
		}
		if len(res.Proposals) != 0 {
			t.Errorf("candidate stmt=%q + sunshine42 title: proposals=%d, want refused",
				title, len(res.Proposals))
		}
	}
}

func TestExactDerivationTailRound27(t *testing.T) {
	// 300-rune label padding prefix + unchecked tail.
	padding := strings.Repeat("my password hint is shiny and ", 10)
	padding = string([]rune(padding)[:300])
	for _, tail := range []string{" sunshine", " sunshine42"} {
		p := Proposal{Kind: KindMemory, MemoryType: "user",
			Title: "a note", Description: padding,
			Body: padding + tail, TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1"}
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("300-rune prefix + tail %q validated clean, want refused", tail)
		}
	}
	// Delete template embedding + trailing value.
	stmt := "my password hint is shiny"
	p := Proposal{Kind: KindMemory, MemoryType: "user",
		Title: "a note", Description: "Forget: " + stmt,
		Body: "Forget this memory (removal statement).\n\n" +
			"Removal statement: " + stmt + " sunshine",
		TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1"}
	if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
		t.Errorf("delete template + trailing sunshine validated clean, want refused")
	}
	// DeriveTitle relief does not exempt body label+value.
	body := "my password hint is shiny and the morning tea is warm and sunshine"
	p = Proposal{Kind: KindMemory, MemoryType: "user",
		Title: memory.DeriveTitle(body), Description: "a note",
		Body: body, TurnRefs: []int{1},
		Confidence: 0.9, SessionID: "sess-1"}
	if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
		t.Errorf("derived title + body label/value validated clean, want refused")
	}
}

func TestInnocentsStorableEndToEndRound27(t *testing.T) {
	innocents := append([]string{}, round24Innocents...)
	innocents = append(innocents,
		"my farewell speech is short",
		"my recovery key is black",
		"the candid is honest",
		"my security key is black",
		"I prefer green tea in the morning",
	)
	for _, stmt := range innocents {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: stmt, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1, Source: "user-stated"},
		}, "sess-1")
		if err != nil {
			t.Fatalf("%q: %v", stmt, err)
		}
		if len(res.Proposals) != 1 || len(res.Refused) != 0 {
			t.Fatalf("direct %q: proposals=%d refused=%+v, want 1 proposal",
				stmt, len(res.Proposals), res.Refused)
		}
		if _, err := e.Apply(res.Proposals[0].ID); err != nil {
			t.Fatalf("direct %q apply: %v", stmt, err)
		}
		mem, err := e.Typed.List()
		if err != nil || len(mem) != 1 ||
			!strings.Contains(mem[0].Body, stmt) {
			t.Fatalf("direct %q: memories=%+v err=%v, want stored", stmt, mem, err)
		}
	}
	// Genuine derived innocents + normal metadata validate.
	p := Proposal{
		Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
		Confidence: 0.9, SessionID: "sess-1",
		Title:           "my password hint is shiny",
		Description:     "my password hint is shiny",
		Body:            "my password hint is shiny",
		Source:          ProposalSourceMemoryPipeline,
		CandidateSource: "user-stated",
		SaveKind:        "correction",
	}
	if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
		t.Fatalf("derived hint fact with normal metadata refused: %v", err)
	}
	// Authored innocent titles still store.
	for _, c := range []memory.Candidate{
		{Title: "Badge note", Statement: "my badge is shiny",
			Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Morning tea", Statement: "I prefer green tea in the morning",
			Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "sunshine", Statement: "sunshine is my favourite word",
			Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{c}, "sess-1")
		if err != nil || len(res.Proposals) != 1 {
			t.Fatalf("authored title=%q: proposals=%d err=%v, want stored",
				c.Title, len(res.Proposals), err)
		}
	}
}
