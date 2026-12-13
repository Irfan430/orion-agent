package app

// M-I3: Telegram approve/deny cards for background-review
// proposals. The card is the owner's signature surface: it shows
// exactly what applying would do (kind, operation, target, body /
// rule-why-how, provenance, confidence), and nothing is applied
// until the owner taps Approve. Deny rejects. Both decisions go
// through review.Engine.Apply/Reject, which append the audit-log
// line — the card handler adds no second decision path and never
// forces an overwrite (a conflicting memory refuses the apply and
// the card stays live so the owner can deny instead).
//
// Tap rule is stricter than permission cards: OWNER ONLY (the
// proposal is about the owner's own memory/skills; there is no
// requester). A zero owner id fails closed — nobody may tap.
//
// Callback data: "rev:approve:<proposal-id>" / "rev:deny:<id>"
// (id is rev-<24 hex>, so 40 bytes — inside Telegram's 64 cap).
// The handler accepts ONLY a full id, never a prefix (the CLI's
// prefix convenience must not become a card-tap shortcut).
//
// Redaction is JOINT (M-I3 fix 1): every rendered field goes
// through memory.NeverStoreCategoryFields together, so a secret
// lexeme split across fields (Title "pass" + Body "word …")
// cannot reach Telegram. A jointly-refused card shows no field
// content and carries NO Approve button — the owner cannot
// approve content they were not shown; Deny stays, and the full
// proposal remains inspectable via `orion review list`. The
// same rule covers truncation: a card whose full text exceeds
// the cap is a too-long card with Deny only, never an Approve
// over unseen content. The post-decision edit redacts
// Title/AppliedTarget through the same joint path.
// The handler implements tools.CallbackHandler, registered by the
// cmd entrypoints on the gateway's callback router exactly like
// the model picker.

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/review"
	"github.com/irfan/orion/internal/tools"
)

// ReviewCallbackPrefix is the callback_data prefix for proposal
// cards, registered on the Telegram callback router.
const ReviewCallbackPrefix = "rev:"

// cardCapRunes bounds card text under Telegram's 4096-rune cap.
const cardCapRunes = 3900

// cardFields is every proposal field the card renders, for the
// joint never-store check. TargetSlug/KeepSlug render through
// SafeSlugLabel, but they are included raw here: a slug that
// completes a split lexeme with another field must refuse the
// whole card, not just its own label.
func cardFields(p review.Proposal) []string {
	fields := []string{
		string(p.Kind), p.Title, p.Description, p.Body, p.MemoryType,
		p.Op, p.TargetSlug, p.KeepSlug, p.Preview, p.CandidateSource,
		p.Rule, p.Why, p.How, p.SaveKind, strings.Join(p.Tools, ", "),
		p.TargetSkill, p.LifecycleAction, p.Evidence, p.SessionID,
		p.Source,
		// p.ID is excluded: it is framework-generated
		// (rev-<24 hex>) and its hex shape false-refuses every
		// pairwise splice, which would redact every card. It is
		// still per-field checked where rendered.
	}
	return fields
}

// denyOnlyKeyboard is the keyboard for a card the owner must not
// approve from (jointly redacted or too long): Deny remains —
// rejecting unseen content is always safe.
func denyOnlyKeyboard(id string) tools.InlineKeyboard {
	return tools.InlineKeyboard{Rows: [][]tools.InlineButton{{
		{Text: "❌ Deny", CallbackData: ReviewCallbackPrefix + "deny:" + id},
	}}}
}

// ReviewProposalCard renders one pending proposal as card text +
// keyboard. Text is plain (SendMessageWithKeyboard sends no
// parse mode) and bounded under Telegram's 4096-rune cap.
// Redaction is joint over all rendered fields (see file header):
// a refused or over-cap card carries Deny only.
func ReviewProposalCard(p review.Proposal) (string, tools.InlineKeyboard) {
	if !reviewProposalIDPattern.MatchString(p.ID) {
		// Nonstandard (hand-edited) ID (M-I3 fix 2, P2): the ID
		// is excluded from the joint redaction set because a
		// framework rev-<24 hex> id false-refuses every splice —
		// but a hand-edited ID ("pass") spliced with Body
		// ("word …") would carry a split secret lexeme to
		// Telegram, in the text and in the Deny callback data.
		// Refuse card content entirely: no field, no ID fragment,
		// no buttons (a nonstandard ID cannot parse as a callback
		// anyway); decide via `orion review list`.
		return "🧠 Memory/skill proposal — nothing is applied until you tap Approve.\n\n" +
				"[redacted: this proposal has a nonstandard id, so its content is withheld from Telegram " +
				"and it cannot be decided from a card. Inspect it with `orion review list` and decide there.]",
			tools.InlineKeyboard{}
	}
	if category, refused := memory.NeverStoreCategoryFields(cardFields(p)...); refused {
		text := "🧠 Memory/skill proposal — nothing is applied until you tap Approve.\n\n" +
			"[redacted: this proposal's fields jointly match the never-store list (" + category + "); " +
			"the content is withheld from Telegram, so it cannot be approved from this card. " +
			"Inspect it with `orion review list` and decide there, or tap Deny.]\n" +
			"Confidence " + fmt.Sprintf("%.2f", p.Confidence) + " · " + safeCardField(p.ID)
		return text, denyOnlyKeyboard(p.ID)
	}
	var b strings.Builder
	b.WriteString("🧠 Memory/skill proposal — nothing is applied until you tap Approve.\n\n")
	fmt.Fprintf(&b, "%s: %s\n", safeCardField(string(p.Kind)), safeCardField(p.Title))
	if p.Description != "" {
		fmt.Fprintf(&b, "%s\n", safeCardField(p.Description))
	}
	targetLabel := memory.SafeSlugLabel(p.Title, p.TargetSlug)
	switch {
	case p.Kind == review.KindMemory && p.Op == review.ProposalOpUpdate:
		fmt.Fprintf(&b, "Applying REWRITES memory %q (previous version kept as history).\n", targetLabel)
	case p.Kind == review.KindMemory && p.Op == review.ProposalOpDelete:
		fmt.Fprintf(&b, "Applying DELETES memory %q permanently.\n", targetLabel)
	case p.Kind == review.KindMemory:
		fmt.Fprintf(&b, "Applying adds a new %s memory %q.\n", safeCardField(p.MemoryType), memory.SafeSlugLabel(p.Title, memory.Slugify(p.Title)))
	case p.Kind == review.KindFeedback:
		b.WriteString("Applying saves this as standing guidance (feedback memory).\n")
	case p.Kind == review.KindSkill:
		b.WriteString("Applying installs this as a new skill file.\n")
	case p.Kind == review.KindSkillLifecycle && p.LifecycleAction == review.LifecyclePrune:
		fmt.Fprintf(&b, "Applying archives (prunes) skill %q; the previous version is kept.\n", safeCardField(p.TargetSkill))
	case p.Kind == review.KindSkillLifecycle:
		fmt.Fprintf(&b, "Applying rewrites skill %q; the previous version is archived.\n", safeCardField(p.TargetSkill))
	}
	switch p.Kind {
	case review.KindFeedback:
		fmt.Fprintf(&b, "\nRule: %s\nWhy: %s\nHow: %s\n",
			safeCardField(p.Rule), safeCardField(p.Why), safeCardField(p.How))
	default:
		if strings.TrimSpace(p.Body) != "" {
			fmt.Fprintf(&b, "\n%s\n", safeCardField(p.Body))
		}
	}
	if p.Preview != "" {
		fmt.Fprintf(&b, "\nCurrent content it replaces/removes:\n%s\n", safeCardField(p.Preview))
	}
	if len(p.Tools) > 0 {
		fmt.Fprintf(&b, "\nTools: %s\n", safeCardField(strings.Join(p.Tools, ", ")))
	}
	// Provenance: where this came from, in one honest line.
	switch p.Source {
	case review.ProposalSourceMistakeLedger:
		fmt.Fprintf(&b, "\nSource: mistake ledger — same finding in %d distinct sessions (deterministic, no model).", p.OccurrenceCount)
	case review.ProposalSourceMemoryPipeline:
		b.WriteString("\nSource: memory pipeline (deterministic, no model).")
	case review.ProposalSourceSkillLifecycle:
		b.WriteString("\nSource: skill lifecycle stats (deterministic, no model).")
		if p.Evidence != "" {
			fmt.Fprintf(&b, " %s", safeCardField(p.Evidence))
		}
	default:
		fmt.Fprintf(&b, "\nSource: background review of session %s.", safeCardField(p.SessionID))
	}
	fmt.Fprintf(&b, "\nConfidence %.2f · %s", p.Confidence, safeCardField(p.ID))
	text := b.String()
	if r := []rune(text); len(r) > cardCapRunes {
		// Too long to show whole: the owner must not approve
		// unseen content from a truncated card (M-I3 fix 1,
		// P2-8 — decided: refuse approve-from-card, Deny stays).
		head := string(r[:cardCapRunes])
		text = head + "\n[…too long for a card — the full text does not fit, so this cannot be approved here. " +
			"Read it with `orion review list` and decide there, or tap Deny.]"
		if r := []rune(text); len(r) > 4096 {
			text = string(r[:4096])
		}
		return text, denyOnlyKeyboard(p.ID)
	}
	kb := tools.InlineKeyboard{Rows: [][]tools.InlineButton{{
		{Text: "✅ Approve", CallbackData: ReviewCallbackPrefix + "approve:" + p.ID},
		{Text: "❌ Deny", CallbackData: ReviewCallbackPrefix + "deny:" + p.ID},
	}}}
	return text, kb
}

// safeCardField redacts a never-store-shaped field by category.
// Per-field defence in depth under the joint card check.
func safeCardField(s string) string {
	if category, refused := memory.NeverStoreCategory(s); refused {
		return "[redacted: field matches the never-store list (" + category + "); withheld]"
	}
	return s
}

// decidedCardText renders the post-decision card edit. Title and
// AppliedTarget go through the SAME joint redaction as the card
// body (M-I3 fix 1, P2-2): the edit must not leak what the card
// withheld.
func decidedCardText(decision string, p review.Proposal) string {
	if _, refused := memory.NeverStoreCategoryFields(p.Title, p.AppliedTarget); refused {
		if decision == "approve" {
			return "✅ Approved and applied: [redacted: title/target match the never-store list; withheld]"
		}
		return "❌ Denied: [redacted: title matches the never-store list; withheld] — nothing was applied."
	}
	if decision == "approve" {
		return fmt.Sprintf("✅ Approved and applied: %s (%s)", p.Title, p.AppliedTarget)
	}
	return fmt.Sprintf("❌ Denied: %s — nothing was applied.", p.Title)
}

// reviewCardHandler resolves proposal-card taps.
type reviewCardHandler struct {
	app     *App
	ownerID int64
}

// ReviewCardHandler returns the callback handler for proposal
// cards. ownerID is the only sender whose tap decides; 0 fails
// closed. Register it only when ReviewEnabled (cmd wiring).
func (a *App) ReviewCardHandler(ownerID int64) tools.CallbackHandler {
	return &reviewCardHandler{app: a, ownerID: ownerID}
}

func (h *reviewCardHandler) CallbackPrefix() string { return ReviewCallbackPrefix }

// HandleCallback resolves one card tap. Every path answers the
// callback (spinner cleared); only an owner approve/deny on a
// still-pending proposal changes anything, and the card is then
// edited in place with its keyboard removed so it cannot be
// tapped twice.
func (h *reviewCardHandler) HandleCallback(ctx context.Context, gw tools.CallbackGateway, q tools.CallbackQuery) error {
	if h == nil || h.app == nil || gw == nil {
		return fmt.Errorf("app: review card handler not wired")
	}
	decision, id, ok := parseReviewCallback(q.CallbackData())
	if !ok {
		return gw.AnswerCallback(ctx, q.CallbackID(), "Unknown button.")
	}
	if h.ownerID == 0 || q.SenderID() != h.ownerID {
		h.app.logReview("review: card tap refused for sender %d (owner-only)", q.SenderID())
		h.app.auditReview(review.LogEntry{
			Event: "card-tap-refused", ProposalID: id,
			Detail: fmt.Sprintf("sender %d (owner-only)", q.SenderID()),
		})
		return gw.AnswerCallback(ctx, q.CallbackID(), "Only the owner can decide this proposal.")
	}
	if !h.app.ReviewEnabled() {
		return gw.AnswerCallback(ctx, q.CallbackID(), "Background review is not enabled.")
	}
	eng := h.app.reviewEngine()
	var decided review.Proposal
	var err error
	if decision == "approve" {
		decided, err = eng.Apply(id)
	} else {
		decided, err = eng.Reject(id)
	}
	if err != nil {
		// Already decided (double-tap, or decided via CLI) is
		// distinguished from a real apply failure: the first
		// gets an honest toast + card cleanup, the second
		// keeps the card live so Deny remains possible.
		if current, gerr := h.app.ReviewProposalByID(id); gerr == nil && current.Status != review.StatusPending {
			// Never echo a hand-edited ID/Status verbatim to
			// Telegram (M-I3 fix 2, P3): only a framework id and
			// a known status render; anything else is generic.
			status := "decided"
			switch current.Status {
			case review.StatusApplied, review.StatusRejected:
				status = string(current.Status)
			}
			text := "This proposal was already " + status + "."
			if reviewProposalIDPattern.MatchString(current.ID) {
				text = fmt.Sprintf("Proposal %s was already %s.", current.ID, status)
			}
			h.editCard(ctx, gw, q, text)
			return gw.AnswerCallback(ctx, q.CallbackID(), "Already "+status+".")
		}
		h.app.logReview("review: card %s for %s failed: %v", decision, id, err)
		return gw.AnswerCallback(ctx, q.CallbackID(), truncateCardToast(safeCardField(err.Error())))
	}
	if decision == "approve" {
		h.editCard(ctx, gw, q, decidedCardText(decision, decided))
		return gw.AnswerCallback(ctx, q.CallbackID(), "Applied.")
	}
	h.editCard(ctx, gw, q, decidedCardText(decision, decided))
	return gw.AnswerCallback(ctx, q.CallbackID(), "Denied.")
}

// editCard replaces the card text and removes its keyboard.
// EditTextRemoveKeyboard sends HTML, so the text is escaped —
// proposal titles are model/user text, never markup. Best-effort:
// a failed edit never un-decides the proposal.
func (h *reviewCardHandler) editCard(ctx context.Context, gw tools.CallbackGateway, q tools.CallbackQuery, text string) {
	if !q.HasMessage() {
		return
	}
	if err := gw.EditTextRemoveKeyboard(ctx, q.MessageChatID(), q.MessageID(), html.EscapeString(text)); err != nil {
		h.app.logReview("review: edit decided card: %v", err)
	}
}

// reviewProposalIDPattern is a full proposal id. Card callbacks
// must carry it whole — a prefix (accepted by the CLI) is refused
// here so a truncated/forged callback cannot decide a proposal.
var reviewProposalIDPattern = regexp.MustCompile(`^rev-[0-9a-f]{24}$`)

// parseReviewCallback parses "rev:approve:<id>" / "rev:deny:<id>".
func parseReviewCallback(data string) (decision, id string, ok bool) {
	if !strings.HasPrefix(data, ReviewCallbackPrefix) {
		return "", "", false
	}
	decision, id, found := strings.Cut(strings.TrimPrefix(data, ReviewCallbackPrefix), ":")
	if !found || id == "" {
		return "", "", false
	}
	if decision != "approve" && decision != "deny" {
		return "", "", false
	}
	if !reviewProposalIDPattern.MatchString(id) {
		return "", "", false
	}
	return decision, id, true
}

// truncateCardToast bounds an error toast to Telegram's 200-rune
// answerCallbackQuery cap.
func truncateCardToast(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:197]) + "..."
	}
	return s
}

// ReviewCardGateway is the narrow gateway surface card wiring
// needs; *messaging.TelegramGateway satisfies it.
type ReviewCardGateway interface {
	RegisterCallbackHandler(prefix string, h tools.CallbackHandler) error
	SendKeyboard(ctx context.Context, chatID int64, text string, keyboard tools.InlineKeyboard) (int64, error)
}

// WireReviewCards is the shared cmd wiring (oriond + orion): when
// background review is enabled and an owner is known, register
// the rev: tap handler, install the card-delivery notifier
// (cards go to the owner's chat), and start the nightly loop.
// Disabled or ownerless: registers nothing, starts nothing, and
// reports wired=false — proposals then wait for `orion review
// list`. A registration error is loud (duplicate prefix), like
// the model picker's.
func WireReviewCards(ctx context.Context, a *App, gw ReviewCardGateway, ownerID int64) (bool, error) {
	if a == nil || gw == nil || !a.ReviewEnabled() {
		return false, nil
	}
	if ownerID == 0 {
		a.logReview("review: background_review enabled but no owner chat configured; proposal cards disabled (decide via `orion review list`)")
		return false, nil
	}
	if err := gw.RegisterCallbackHandler(ReviewCallbackPrefix, a.ReviewCardHandler(ownerID)); err != nil {
		return false, fmt.Errorf("app: register review card handler: %w", err)
	}
	a.SetReviewNotifier(func(ctx context.Context, p review.Proposal) error {
		text, kb := ReviewProposalCard(p)
		_, err := gw.SendKeyboard(ctx, ownerID, text, kb)
		return err
	})
	a.StartReviewLoop(ctx)
	return true, nil
}
