// Package permissions — Discord session identity (M-E1, P2-13).
//
// Orion's per-chat machinery (session store, daily budget,
// approval context, persisted rules, per-chat agent isolation) is
// keyed by an int64 chat id, Telegram-shaped. Discord ids are
// snowflake strings, and a Discord conversation is per
// (channel, user) — two allowlisted users in one guild channel
// must not share a session, budget or rule scope. Discord turns
// therefore run under a synthetic int64 derived deterministically
// from the channel+user pair, so the SAME isolation, budget and
// approval path serves both channels with no parallel machinery.
//
// The derivation lives in permissions because the approval
// context is where the identity is consumed across packages:
// messaging mints it, the gate/prompter routes on it, and tools
// (cron) refuse work that cannot be delivered back to it — and
// tools cannot import messaging (messaging imports tools for
// WireTelegram).
//
// Reserved range: ids are -(1<<62) - x where x is 61 hash bits,
// i.e. roughly -4.6e18..-6.9e18. Telegram chat ids are positive
// (private) or negative down to about -1e13 (supergroups), so the
// ranges cannot meet in practice, and IsDiscordSessionID can
// recognise the origin from the id alone (the approval prompter
// routes Discord-origin cards to the owner on Telegram). The hash
// is FNV-1a 64 over a namespaced string: stable across restarts
// (sessions/budget/rules persist correctly), with a 61-bit space
// making an accidental collision between two Discord pairs
// negligible for an allowlist-sized user set. It is an identity
// key, not a security boundary — the allowlist check on the raw
// snowflakes is the boundary, and it runs before any id is minted.
package permissions

import "hash/fnv"

// discordIDBase is the top of the reserved Discord id range.
const discordIDBase = int64(1) << 62

func discordHashID(namespace, a, b string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(namespace))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(a))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(b))
	return -discordIDBase - int64(h.Sum64()&((1<<61)-1)) - 1
}

// DiscordSessionID returns the synthetic chat id for one Discord
// (channel, user) pair: the session/budget/rule scope of that
// user's conversation in that channel.
func DiscordSessionID(channelID, userID string) int64 {
	return discordHashID("orion:discord:session", channelID, userID)
}

// DiscordSenderID returns the synthetic sender id for one Discord
// user, in the same reserved range (a sender is never a chat, and
// never equals the Telegram owner id, so owner-only operations
// stay owner-only for Discord turns).
func DiscordSenderID(userID string) int64 {
	return discordHashID("orion:discord:sender", userID, "")
}

// IsDiscordSessionID reports whether id is a synthetic Discord
// session/sender id (see the package comment for the range).
func IsDiscordSessionID(id int64) bool {
	return id < -discordIDBase && id >= -discordIDBase-(1<<61)
}
