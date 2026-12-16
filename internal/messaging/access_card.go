// Package messaging — the Telegram /access card (owner order
// 2026-12-16): /access shows the current shared access mode with
// Default / Full buttons; one tap switches. Owner-only: a
// non-owner never sees the buttons and a non-owner tap is refused
// before anything is persisted. Switching persists access_mode to
// config, then uses the existing daemon restart mechanism (drain
// + supervisor/re-exec, the /restart path) because the tools
// registry reads the mode at build time — no live half-apply, no
// kill hack. Atlas reviews/promotes; Nova owns the mode itself.
package messaging

import (
	"context"
	"fmt"
	"strings"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/tools"
)

const accessCardCallbackPrefix = "acc:"

// AccessCardDeps is the app-side surface the card needs.
type AccessCardDeps struct {
	// Current returns the live access mode.
	Current func() accessmode.Mode
	// Set persists the mode to config (access_mode).
	Set func(mode accessmode.Mode) error
	// Restart triggers the existing safe daemon restart.
	Restart func()
}

// AccessCard is the /access button card. Stateless.
type AccessCard struct {
	deps    AccessCardDeps
	ownerID int64
}

func NewAccessCard(deps AccessCardDeps, ownerID int64) *AccessCard {
	return &AccessCard{deps: deps, ownerID: ownerID}
}

func (c *AccessCard) CallbackPrefix() string { return accessCardCallbackPrefix }

func (c *AccessCard) isOwner(senderID, chatID int64) bool {
	return c != nil && c.ownerID != 0 && (senderID == c.ownerID || chatID == c.ownerID)
}

func accessCardText(current accessmode.Mode) string {
	mark := func(m accessmode.Mode) string {
		if current.Normalize() == m {
			return " ●"
		}
		return ""
	}
	return fmt.Sprintf("🔐 Access mode: %s\n\n🛡 Default%s — strong security, sensitive paths blocked/gated.\n🔓 Full%s — main user of the whole laptop; critical actions still ask.\n\nTap to switch. Orion restarts to apply.", current.Normalize(), mark(accessmode.Default), mark(accessmode.Full))
}

func accessCardKeyboard() tools.InlineKeyboard {
	return tools.InlineKeyboard{Rows: [][]tools.InlineButton{{
		{Text: "🛡 Default", CallbackData: accessCardCallbackPrefix + "default"},
		{Text: "🔓 Full", CallbackData: accessCardCallbackPrefix + "full"},
	}}}
}

// Show sends the card to chatID. Non-owners get a plain refusal,
// never the buttons.
func (c *AccessCard) Show(ctx context.Context, gw tools.CallbackGateway, chatID, senderID int64) error {
	if c == nil || gw == nil {
		return fmt.Errorf("messaging: access card: not wired")
	}
	if !c.isOwner(senderID, chatID) {
		_, err := gw.SendText(ctx, chatID, "🔐 /access is owner-only.")
		return err
	}
	if c.deps.Current == nil {
		return fmt.Errorf("messaging: access card: Current is not wired")
	}
	_, err := gw.SendKeyboard(ctx, chatID, accessCardText(c.deps.Current()), accessCardKeyboard())
	return err
}

// HandleCallback resolves one tap: owner-only, persist, restart.
func (c *AccessCard) HandleCallback(ctx context.Context, gw tools.CallbackGateway, q tools.CallbackQuery) error {
	if c == nil || gw == nil {
		return fmt.Errorf("messaging: access card: not wired")
	}
	if !c.isOwner(q.SenderID(), q.MessageChatID()) {
		return gw.AnswerCallback(ctx, q.CallbackID(), "Owner-only.")
	}
	mode, err := accessmode.Parse(strings.TrimPrefix(q.CallbackData(), accessCardCallbackPrefix))
	if err != nil || !strings.HasPrefix(q.CallbackData(), accessCardCallbackPrefix) {
		return gw.AnswerCallback(ctx, q.CallbackID(), "Unknown button.")
	}
	if c.deps.Current != nil && c.deps.Current().Normalize() == mode {
		return gw.AnswerCallback(ctx, q.CallbackID(), "Already "+mode.String()+".")
	}
	if c.deps.Set == nil {
		return gw.AnswerCallback(ctx, q.CallbackID(), "Access switch is not wired.")
	}
	if err := c.deps.Set(mode); err != nil {
		return gw.AnswerCallback(ctx, q.CallbackID(), "Could not save: "+err.Error())
	}
	if q.HasMessage() {
		_ = gw.EditTextRemoveKeyboard(ctx, q.MessageChatID(), q.MessageID(),
			"🔐 Access mode: <b>"+mode.String()+"</b> saved. Restarting Orion to apply…")
	}
	if err := gw.AnswerCallback(ctx, q.CallbackID(), "Access mode: "+mode.String()); err != nil {
		return err
	}
	if c.deps.Restart != nil {
		c.deps.Restart()
	}
	return nil
}

// SetAccessCardFor installs the /access fast-path hook (before the
// per-chat turn lock, so the card answers mid-turn). Nil = the
// command falls through to the registry handler.
func (g *TelegramGateway) SetAccessCardFor(fn func(ctx context.Context, chatID, senderID int64) error) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.accessCardHook = fn
}

func (g *TelegramGateway) accessCardFor() func(ctx context.Context, chatID, senderID int64) error {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.accessCardHook
}
