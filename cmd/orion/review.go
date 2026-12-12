// orion review — background-review / self-improvement proposals
// (P2-10, internal/review).
//
// `run` reviews one CLI session transcript with the configured
// provider and stores structured PENDING proposals; it never
// applies anything. `list`, `apply` and `reject` are the owner's
// gate and are provider-free (config + stores only, like
// `orion sessions`), so deciding on a proposal never needs an API
// key and never calls a model. The loop is opt-in:
// background_review.enabled in config, default OFF — a disabled
// `run` makes no model call and says how to enable it.
//
// Trigger point: command-triggered for now. The daemon's session
// rotation (App.NewSession / NewSessionForChat, i.e. /new) is the
// documented future post-session trigger; wiring an async,
// budget-metered call into rotation is its own milestone (see the
// internal/review package doc).
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/irfan/orion/internal/app"
	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/review"
	"github.com/irfan/orion/internal/session"
)

func reviewUsage() {
	fmt.Fprintf(os.Stderr, `Usage:
  orion review run [session-id|prefix]
                            review a CLI session (default: the live one)
                            and store pending proposals; applies nothing.
                            Opt-in: set "background_review": {"enabled": true}
                            in ~/.orion/config.json first.
  orion review list [--all] list pending proposals (--all: every status)
  orion review apply [--force] <id>
                            approve a pending proposal (creates the
                            memory/feedback/skill it describes). Never
                            overwrites an existing memory/skill;
                            --force explicitly replaces an existing
                            memory (skills stay no-overwrite).
  orion review reject <id>  reject a pending proposal (creates nothing)
`)
}

func cmdReview(ctx context.Context, args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "--help", "-h":
		reviewUsage()
		return nil
	case "run":
		if len(args) > 2 {
			reviewUsage()
			return fmt.Errorf("review run: takes at most one session id")
		}
		id := ""
		if len(args) == 2 {
			id = args[1]
		}
		return cmdReviewRun(ctx, id)
	case "list":
		all := false
		for _, a := range args[1:] {
			if a == "--all" {
				all = true
			} else {
				reviewUsage()
				return fmt.Errorf("review list: unknown argument %q (try --all)", a)
			}
		}
		return cmdReviewList(all)
	case "apply", "reject":
		force := false
		var positional []string
		for _, a := range args[1:] {
			if a == "--force" && args[0] == "apply" {
				force = true
			} else {
				positional = append(positional, a)
			}
		}
		if len(positional) != 1 {
			reviewUsage()
			return fmt.Errorf("review %s: usage: orion review %s <proposal-id>", args[0], args[0])
		}
		return cmdReviewDecide(args[0], positional[0], force)
	default:
		reviewUsage()
		return fmt.Errorf("review: unknown subcommand %q (try: run, list, apply, reject)", args[0])
	}
}

// reviewEngine builds the provider-free engine slice (config,
// proposal store, typed store, skills dir). The provider is added
// by cmdReviewRun only when the loop is enabled and a session
// actually passes the gates' config check.
func reviewEngine() (*review.Engine, *config.Config, error) {
	cfg, err := config.Load("")
	if err != nil {
		return nil, nil, fmt.Errorf("review: %w", err)
	}
	store, err := review.NewStore(cfg.DataDir)
	if err != nil {
		return nil, nil, fmt.Errorf("review: %w", err)
	}
	typed, err := memory.NewTypedStore(cfg.DataDir)
	if err != nil {
		return nil, nil, fmt.Errorf("review: %w", err)
	}
	s := cfg.BackgroundReviewSettings()
	return &review.Engine{
		Settings: review.Settings{
			Enabled:     s.Enabled,
			TokenBudget: s.TokenBudget,
			MinTurns:    s.MinTurns,
		},
		Store:     store,
		Typed:     typed,
		SkillsDir: filepath.Join(cfg.DataDir, "skills"),
	}, cfg, nil
}

func cmdReviewRun(ctx context.Context, idOrPrefix string) error {
	engine, cfg, err := reviewEngine()
	if err != nil {
		return err
	}
	if !engine.Settings.Enabled {
		// Still record the run (outcome=disabled, 0 tokens) so the
		// review log is a complete audit trail, then explain.
		if _, err := engine.Run(ctx, review.Session{}); err != nil {
			return err
		}
		fmt.Println("background review is disabled (opt-in). Enable it with:")
		fmt.Println(`  "background_review": {"enabled": true, "token_budget": 4000, "min_turns": 3}`)
		fmt.Println("in ~/.orion/config.json, then re-run: orion review run")
		return nil
	}
	// Resolve the session: explicit id/prefix, else the live CLI session.
	id := idOrPrefix
	if id == "" {
		current, err := session.ReadCurrent(cfg.DataDir)
		if err != nil {
			return fmt.Errorf("review run: %w", err)
		}
		if current == "" {
			return fmt.Errorf("review run: no live CLI session recorded; pass a session id (orion sessions lists them)")
		}
		id = current
	} else {
		full, err := session.ResolvePrefix(cfg.DataDir, id)
		if err != nil {
			return fmt.Errorf("review run: %w", err)
		}
		id = full
	}
	tr, err := session.Open(cfg.DataDir, id)
	if err != nil {
		return fmt.Errorf("review run: open session %s: %w", id, err)
	}
	defer tr.Close()
	records, err := tr.Records()
	if err != nil {
		return fmt.Errorf("review run: read session %s: %w", id, err)
	}
	sess := review.Session{ID: id}
	for _, r := range records {
		if r.Kind == session.KindMessage && r.Message != nil {
			sess.Turns = append(sess.Turns, review.Turn{
				Ref: r.Seq, Role: r.Message.Role, Content: r.Message.Content,
			})
		}
	}
	// Provider from config only, exactly as app.Build resolves it.
	active, err := cfg.ActiveProvider()
	if err != nil {
		return fmt.Errorf("review run: %w", err)
	}
	// As configured, free_pool included (M-H4): a review run on
	// the pool provider routes over free models like a turn does.
	provider, err := model.NewProvider(app.ModelProviderConfig(active))
	if err != nil {
		return fmt.Errorf("review run: provider %q: %w", active.Name, err)
	}
	engine.Provider = provider
	// M-H5: when side_calls routes the review task, the review
	// call runs on the cheap tier first, escalating once to
	// the main provider above on a rejected reply. A tier
	// that cannot build fails the run loudly — silently
	// reviewing at main-model prices is the surprise the
	// opt-in exists to prevent.
	if side, settings, err := app.BuildSideCallProvider(cfg); err != nil {
		return fmt.Errorf("review run: side_calls: %w", err)
	} else if side != nil {
		for _, task := range settings.Tasks {
			if task == "review" {
				engine.SideProvider = side
				engine.SideEscalate = settings.Escalate
			}
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	res, err := engine.Run(runCtx, sess)
	if err != nil {
		return err
	}
	switch res.Outcome {
	case review.OutcomeProposals:
		fmt.Printf("reviewed session %s: %d new proposal(s), %d duplicate(s), %d dropped, %d tokens used (budget %d)\n",
			id, len(res.Proposals), res.Deduped, res.Dropped, res.TokensUsed, engine.Settings.TokenBudget)
		for _, p := range res.Proposals {
			printProposal(engine, p)
		}
		fmt.Println("Nothing was applied. Approve with: orion review apply <id>   Reject with: orion review reject <id>")
	case review.OutcomeNone:
		fmt.Printf("reviewed session %s: no proposals (%d duplicate(s), %d dropped, %d tokens used)\n",
			id, res.Deduped, res.Dropped, res.TokensUsed)
	case review.OutcomeSkippedMinTurns:
		fmt.Printf("session %s skipped: fewer than %d user turns (no model call made)\n", id, engine.Settings.MinTurns)
	case review.OutcomeSkippedNoSignal:
		fmt.Printf("session %s skipped: no durable signal found by the pre-filter (no model call made)\n", id)
	case review.OutcomeSkippedBudget:
		fmt.Printf("session %s skipped: cannot fit a review prompt in the %d-token budget (no model call made)\n", id, engine.Settings.TokenBudget)
	default:
		fmt.Printf("reviewed session %s: outcome %s (%d tokens used)\n", id, res.Outcome, res.TokensUsed)
	}
	return nil
}

func cmdReviewList(all bool) error {
	engine, _, err := reviewEngine()
	if err != nil {
		return err
	}
	status := review.StatusPending
	if all {
		status = ""
	}
	proposals, err := engine.Store.List(status)
	if err != nil {
		return err
	}
	if len(proposals) == 0 {
		if all {
			fmt.Println("(no review proposals yet — run: orion review run)")
		} else {
			fmt.Println("(no pending review proposals)")
		}
		return nil
	}
	for _, p := range proposals {
		printProposal(engine, p)
	}
	return nil
}

func cmdReviewDecide(action, id string, force bool) error {
	engine, _, err := reviewEngine()
	if err != nil {
		return err
	}
	var p review.Proposal
	if action == "apply" && force {
		p, err = engine.ApplyForce(id)
	} else if action == "apply" {
		p, err = engine.Apply(id)
	} else {
		p, err = engine.Reject(id)
	}
	if err != nil {
		return err
	}
	if action == "apply" {
		fmt.Printf("applied %s (%s) -> %s\n", p.ID, p.Title, p.AppliedTarget)
	} else {
		fmt.Printf("rejected %s (%s); nothing was created\n", p.ID, p.Title)
	}
	return nil
}

// printProposal renders one proposal for the owner: identity,
// kind, confidence, provenance, and the full substance — the owner
// approves exactly what is printed here, nothing hidden. A pending
// proposal whose target already exists carries a warning line, so
// the collision is visible before apply, not discovered by it.
func printProposal(engine *review.Engine, p review.Proposal) {
	refs := make([]string, len(p.TurnRefs))
	for i, r := range p.TurnRefs {
		refs[i] = fmt.Sprintf("%d", r)
	}
	fmt.Printf("%s [%s] %s — %s (confidence %.2f, session %s, turns %s)\n",
		p.ID, p.Status, p.Kind, p.Title, p.Confidence, p.SessionID, strings.Join(refs, ","))
	if p.Source == review.ProposalSourceMistakeLedger {
		// M-D4: no model proposed this and there are no turns to
		// cite — the provenance is the distinct sessions/chats
		// the deterministic finding recurred in.
		fmt.Printf("  source: mistake ledger (deterministic, no model call), fingerprint %s, seen in %d distinct session(s): %s\n",
			p.Fingerprint, p.OccurrenceCount, strings.Join(p.Occurrences, ", "))
	}
	if p.Description != "" {
		fmt.Printf("  %s\n", p.Description)
	}
	if p.Kind == review.KindFeedback {
		fmt.Printf("  rule: %s\n  why: %s\n  how: %s\n", p.Rule, p.Why, p.How)
	} else if p.Body != "" {
		for _, line := range strings.Split(strings.TrimSpace(p.Body), "\n") {
			fmt.Printf("  %s\n", line)
		}
	}
	if len(p.Tools) > 0 {
		fmt.Printf("  tools: %s\n", strings.Join(p.Tools, ", "))
	}
	if p.AppliedTarget != "" {
		fmt.Printf("  applied -> %s\n", p.AppliedTarget)
	}
	if p.Status == review.StatusPending && engine != nil {
		switch p.Kind {
		case review.KindMemory, review.KindFeedback:
			if engine.Typed != nil {
				if existing, found, err := engine.Typed.Load(p.Title); err == nil && found {
					prov := string(existing.Provenance)
					if prov == "" {
						prov = "user (legacy)"
					}
					fmt.Printf("  WARNING: memory %q already exists (type %s, provenance %s) — apply will refuse; use apply --force only if replacing it is intended\n",
						memory.Slugify(p.Title), existing.Type, prov)
				} else if err != nil {
					fmt.Printf("  WARNING: memory %q exists but cannot be read (%v) — apply will refuse without --force\n",
						memory.Slugify(p.Title), err)
				}
			}
		case review.KindSkill:
			target := filepath.Join(engine.SkillsDir, memory.Slugify(p.Title)+".md")
			if _, err := os.Stat(target); err == nil {
				fmt.Printf("  WARNING: skill file %s already exists — apply will refuse to overwrite it\n", target)
			}
		}
	}
}
