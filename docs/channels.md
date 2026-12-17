# 💬 Channels

> Discord channel and sending files over Telegram.
> Back to [README](../README.md).

## Discord channel (opt-in, off by default)

Telegram is Orion's primary channel. Discord is an additional,
allowlisted surface on the **same** turn pipeline — same slash
commands, per-session isolation, daily budget, approval gate and
reply redaction — served by `oriond` only, and only when
`discord.enabled` is true. There is still no WhatsApp/Baileys
support.

Safety shape:

- Only `discord.allowed_user_ids` may drive the agent; an empty
  allowlist means nobody, and config load refuses to enable
  Discord with one (or without a token). `allowed_channel_ids`,
  when non-empty, further restricts which channels are answered.
- Bot authors and the bot itself are always ignored. Guild
  messages require an @mention of the bot; DMs do not.
- Each (channel, user) pair is its own session with its own
  budget and approval-rule scope.
- Approval cards for Discord-origin gated tools appear on the
  **owner's Telegram chat** — the Discord user cannot approve
  their own gated tool calls, and with no Telegram owner they
  are denied.
- Replies are redacted, split at Discord's 2000-character limit,
  and sent with mention parsing disabled (model output can never
  ping @everyone). File delivery (`MEDIA:`), `cron_schedule`,
  plan-mode cards and `ask_user_question` cards are
  Telegram-only in v1 and refuse honestly on Discord instead of
  failing silently.

Owner enablement (one-time, in the Discord Developer Portal):

1. Create an application, add a Bot, and copy its token into
   `discord.token` in `~/.orion/config.json` (0600; never commit
   it, `orion config show` masks it).
2. Under Bot → Privileged Gateway Intents, enable **Message
   Content Intent** (Orion requests only GUILD_MESSAGES,
   DIRECT_MESSAGES and MESSAGE_CONTENT). Without it, guild
   message content arrives empty.
3. Invite the bot with the `bot` scope and View Channel / Send
   Messages permissions, e.g.
   `https://discord.com/oauth2/authorize?client_id=<app-id>&scope=bot&permissions=68608`.
4. Enable Developer Mode in Discord (Settings → Advanced), then
   right-click your user → Copy User ID into
   `discord.allowed_user_ids` (ids are strings — JSON numbers
   lose snowflake precision). Optionally copy channel ids into
   `allowed_channel_ids`.
5. Set `"enabled": true` and restart `oriond`. The log prints
   `discord: connected as <bot>`; DM the bot, or @mention it in
   a guild channel.

## Sending files (Telegram)

When the user asks for a file, or the agent created one they should
have, the agent sends it with a `MEDIA:` line on its own line in its
reply, with the absolute path and no spaces — for example
`MEDIA:/home/irfan/Downloads/report.csv`. The gateway uploads the
file to the chat (photo, video, audio, voice, or document by
extension; unknown extensions go as a document), strips the tag from
the visible reply, and appends a per-file delivery report (`📎 Sent
…` / `⛔ Could not send …`) after the footer. Only explicit `MEDIA:`
tags send: a path merely mentioned in prose is never sent, and the
CLI (`orion run`) leaves tags as visible text.

- **Access-mode confinement.** In default access, files may be
  sent only from the file-tool roots (working directory + temp
  directory; the daemon's working directory is home, so
  Downloads/Documents work) and never from the tier-1 paths
  below. In full access Orion is the main user: files may be
  sent from anywhere on the laptop, tier-1 included. Set
  `media_allow_dirs` in `config.json` to restrict sending to
  specific directories (an explicit list restricts in both
  modes, never appends). A refused file gets a visible note
  saying plainly what is needed — never sent, never silent.
- **Denylist.** Default mode denies the 14 tier-1 entries
  (`~/.orion`, `~/.ssh`, `~/.gnupg`, `~/.aws`, `~/.kube`,
  `~/.docker`, `~/.azure`, `~/.orion-keys`, `~/.config/gcloud`,
  `~/.config/gh`, `~/.netrc`, `~/.npmrc`, `~/.pypirc`,
  `~/.git-credentials`), shared with the file tools. Both modes
  deny `/etc`, `/proc`, `/sys`, `/dev` and credential/key
  filenames (`*.env`, `*.pem`, `*.key`, `id_*`, `*credentials*`)
  — not from an allowlisted dir, and not through a symlink that
  points at them (paths are resolved before the check). The
  refusal note names the path and says it is never sendable; it
  never hints at what the file contains.
- **Limits.** At most 5 files per reply (`media_max_files`,
  clamped 1–20) and 50 MiB per file (`media_max_bytes`, clamped
  to 50 MiB, the Bot API limit). Over-limit files are refused
  with a visible note. One file's failure never blocks the others
  or the text reply.
- **Kill-switch.** `"media": { "enabled": false }` disables
  extraction entirely: tags stay as visible text and no file is
  sent.
