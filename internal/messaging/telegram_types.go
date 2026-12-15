package messaging

import (
	"context"
)

// TGUser is a Telegram user.
type TGUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// TGChat is a Telegram chat.
type TGChat struct {
	ID int64 `json:"id"`
}

// TGPhotoSize is one size variant of a photo attached to a message.
// Telegram sends the same image in several sizes; the largest is
// last. Only FileID matters to Orion — the largest size is
// downloaded (see downloadPhoto) when the chat's model supports
// vision. Width/Height are kept so tests and logs can tell a photo
// from any other attachment.
type TGPhotoSize struct {
	FileID   string `json:"file_id"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	FileSize int    `json:"file_size,omitempty"`
}

// TGSticker is a sticker attached to a message (F-A18-9). Only
// FileID matters to Orion — the sticker bytes are never fetched:
// a sticker is answered with an honest cannot-process reply, never
// downloaded (stickers are not photo input).
type TGSticker struct {
	FileID string `json:"file_id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// TGVoice is a voice note attached to a message (F-A18-9). With
// speech_to_text enabled the bytes are downloaded (capped, see
// MaxVoiceBytes) and transcribed; otherwise they are never
// fetched and the note gets the honest cannot-process reply.
type TGVoice struct {
	FileID   string `json:"file_id"`
	Duration int    `json:"duration"`
	MimeType string `json:"mime_type,omitempty"`
	FileSize int64  `json:"file_size,omitempty"`
}

// TGVideo is a video attached to a message (F-A18-9). Orion has
// no video support; the bytes are never fetched.
type TGVideo struct {
	FileID   string `json:"file_id"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Duration int    `json:"duration"`
}

// TGDocument is a file attached to a message (F-A18-9). Plain-
// text documents (.md/.txt/.json/.csv/.log, capped — see
// document.go) are downloaded and extracted into the turn;
// other types get an honest unsupported-type reply and their
// bytes are never fetched. FileSize is Telegram's own size
// metadata, checked before any download.
type TGDocument struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	FileSize int64  `json:"file_size,omitempty"`
}

// TGLocation is a location attached to a message: the owner's
// explicit share (request-location keyboard or attachment menu).
// PollStream stores it as the chat's consented origin with
// expiry (telegram_location.go) — it is consent, not content.
type TGLocation struct {
	Longitude float64 `json:"longitude"`
	Latitude  float64 `json:"latitude"`
}

// TGAnimation is an animation (GIF or H.264/MPEG-4 AVC video
// without sound) attached to a message (F-A19-1). Orion cannot
// see it; the bytes are never fetched.
type TGAnimation struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Duration int    `json:"duration"`
}

// TGAudio is an audio file attached to a message (F-A19-1).
// With speech_to_text enabled it is transcribed like a voice
// note; otherwise the bytes are never fetched.
type TGAudio struct {
	FileID    string `json:"file_id"`
	Duration  int    `json:"duration"`
	Performer string `json:"performer,omitempty"`
	Title     string `json:"title,omitempty"`
	MimeType  string `json:"mime_type,omitempty"`
	FileSize  int64  `json:"file_size,omitempty"`
}

// TGVideoNote is a round video message attached to a message
// (F-A19-1). Orion cannot see or hear it; the bytes are never
// fetched.
type TGVideoNote struct {
	FileID   string `json:"file_id"`
	Length   int    `json:"length"`
	Duration int    `json:"duration"`
}

// TGContact is a contact shared in a message (F-A19-1). Orion
// cannot read the contact card.
type TGContact struct {
	PhoneNumber string `json:"phone_number"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name,omitempty"`
	UserID      int64  `json:"user_id,omitempty"`
}

// TGPoll is a poll attached to a message (F-A19-1). Orion cannot
// see the question, options or votes.
type TGPoll struct {
	ID              string `json:"id"`
	Question        string `json:"question"`
	TotalVoterCount int    `json:"total_voter_count"`
	IsClosed        bool   `json:"is_closed"`
}

// TGVenue is a venue shared in a message: stored like a location
// share, with its title as the origin label.
type TGVenue struct {
	Location TGLocation `json:"location"`
	Title    string     `json:"title"`
	Address  string     `json:"address"`
}

// TGDice is a dice roll attached to a message (F-A19-1). Orion
// cannot see the result.
type TGDice struct {
	Emoji string `json:"emoji"`
	Value int    `json:"value"`
}

// TGGame is a game attached to a message (F-A19-1). Orion cannot
// play or see it.
type TGGame struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// TGMessage is a Telegram message.
type TGMessage struct {
	MessageID int64   `json:"message_id"`
	Chat      TGChat  `json:"chat"`
	Text      string  `json:"text"`
	From      *TGUser `json:"from,omitempty"`
	// ReplyToMessage is the message this one replies to (Telegram
	// reply-chain), when the owner used Reply. S2 reads its id to
	// tell a follow-up about the running turn (steer) from a new
	// task (queue).
	ReplyToMessage *TGReplyMessage `json:"reply_to_message,omitempty"`
	// Photo holds the size variants of an attached photo, if any
	// (F-A17-9). A photo message carries its caption in "caption",
	// not "text", so Text is empty for a photo even with a caption
	// — HasPhoto is the only reliable photo test. Caption is kept
	// (vision fix): it is the user's question about the photo.
	// The largest size (last element) is the one downloaded when
	// the chat's model supports vision.
	Photo []TGPhotoSize `json:"photo,omitempty"`
	// Caption is the caption of a photo message, if any. It is
	// empty for a plain-text message and for a caption-less photo.
	Caption string `json:"caption,omitempty"`
	// Sticker, Voice, Video, Document, Location, Animation, Audio,
	// VideoNote, Contact, Poll, Venue, Dice and Game hold a
	// non-photo attachment, if any (F-A18-9, F-A19-1). Like a photo,
	// the bytes are never fetched — see MediaKind and
	// cannotProcessMediaMessage. A message carries at most one
	// of these in practice; MediaKind reports the first in a
	// fixed order when several are somehow present.
	Sticker   *TGSticker   `json:"sticker,omitempty"`
	Voice     *TGVoice     `json:"voice,omitempty"`
	Video     *TGVideo     `json:"video,omitempty"`
	Document  *TGDocument  `json:"document,omitempty"`
	Location  *TGLocation  `json:"location,omitempty"`
	Animation *TGAnimation `json:"animation,omitempty"`
	Audio     *TGAudio     `json:"audio,omitempty"`
	VideoNote *TGVideoNote `json:"video_note,omitempty"`
	Contact   *TGContact   `json:"contact,omitempty"`
	Poll      *TGPoll      `json:"poll,omitempty"`
	Venue     *TGVenue     `json:"venue,omitempty"`
	Dice      *TGDice      `json:"dice,omitempty"`
	Game      *TGGame      `json:"game,omitempty"`
}

// HasPhoto reports whether the message carries a photo attachment.
func (m *TGMessage) HasPhoto() bool {
	return m != nil && len(m.Photo) > 0
}

// MediaKind returns the kind of non-photo media attached to the
// message ("sticker", "voice", "video", "document", "location",
// "animation", "audio", "video_note", "contact", "poll", "venue",
// "dice" or "game"), or "" when the message carries no non-photo
// media (F-A18-9, F-A19-1). A photo is not media here — HasPhoto
// covers it.
func (m *TGMessage) MediaKind() string {
	if m == nil {
		return ""
	}
	switch {
	case m.Sticker != nil:
		return "sticker"
	case m.Voice != nil:
		return "voice"
	case m.Video != nil:
		return "video"
	case m.Document != nil:
		return "document"
	case m.Location != nil:
		return "location"
	case m.Animation != nil:
		return "animation"
	case m.Audio != nil:
		return "audio"
	case m.VideoNote != nil:
		return "video_note"
	case m.Contact != nil:
		return "contact"
	case m.Poll != nil:
		return "poll"
	case m.Venue != nil:
		return "venue"
	case m.Dice != nil:
		return "dice"
	case m.Game != nil:
		return "game"
	default:
		return ""
	}
}

// HasMedia reports whether the message carries non-photo media.
func (m *TGMessage) HasMedia() bool {
	return m.MediaKind() != ""
}

// cannotProcessMediaMessage is the honest reply sent when a
// non-photo media message arrives (F-A18-9): Orion cannot see,
// hear, watch, read or map the attachment, so it must say so —
// and ask for words — instead of silently dropping the message
// or running a turn on an attachment the model never received.
// kind is one of MediaKind's values; anything else gets the
// generic form.
func cannotProcessMediaMessage(kind string) string {
	switch kind {
	case "sticker":
		return "😀 I can't process stickers yet — Orion can't interpret sticker images, so please describe what you meant in words and I'll help from that."
	case "voice":
		return "🎙️ ভয়েস নোটটা এখন শুনতে পারছি না — I can't process voice notes right now, কারণ voice transcription (speech_to_text) বন্ধ আছে। কথাটা লিখে পাঠান, তাহলে সাহায্য করতে পারব।"
	case "video":
		return "🎬 I can't process videos yet — Orion has no video support, so I can't watch video clips sent here. Please describe what you need in words and I'll help from that."
	case "document":
		// Documents normally route to handleDocument (extract or
		// honest unsupported-type reply); this is only the
		// fallback form.
		return "📄 I can't process that document type yet — Orion reads .md, .txt, .json, .csv and .log files (up to 2 MiB). Please send one of those, or paste the text and I'll help from that."
	case "location":
		// Fallback only: PollStream stores shares as consented
		// origins (telegram_location.go) and never routes them here.
		return "📍 লোকেশনটা নিতে পারলাম না — আবার শেয়ার করুন, অথবা এলাকার নাম লিখুন।"
	case "animation":
		return "🎞️ I can't process animations yet — Orion can't see GIFs or video clips sent here, so please describe what's in it in words and I'll help from that."
	case "audio":
		return "🎵 অডিও ফাইলটা এখন শুনতে পারছি না — I can't process audio files right now, কারণ voice transcription (speech_to_text) বন্ধ আছে। অডিওতে যা আছে তা লিখে পাঠান, তাহলে সাহায্য করতে পারব।"
	case "video_note":
		return "🎥 I can't process video messages yet — Orion can't see or hear round video messages, so please describe what's in it in words and I'll help from that."
	case "contact":
		return "👤 I can't process shared contacts yet — Orion can't read contact cards, so please type the name and number in words and I'll help from that."
	case "poll":
		return "📊 I can't process polls yet — Orion can't see the question, options or votes, so please type the question and options in words and I'll help from that."
	case "venue":
		// Fallback only, like "location" above.
		return "📍 জায়গাটা নিতে পারলাম না — আবার শেয়ার করুন, অথবা নামটা লিখুন।"
	case "dice":
		return "🎲 I can't process dice rolls yet — Orion can't see the result, so please type the result in words and I'll help from that."
	case "game":
		return "🎮 I can't process games yet — Orion can't play or see games sent here, so please describe what you need in words and I'll help from that."
	default:
		return "I can't process that kind of message yet — please send it in words and I'll help from that."
	}
}

// CannotSeeImagesMessage is the honest reply sent when a photo
// arrives but the chat's provider/model cannot see images
// (F-A17-9), and when a provider rejects image input (F-A17-10).
// It is in Bengali — the user's language — and it names the fix:
// DeepSeek's deepseek-flash has vision, so switching the model
// enables it. It never claims the photo was seen, and never asks
// the user to re-send what the bot cannot process.
const CannotSeeImagesMessage = "📷 আমি এই ছবিটি দেখতে পারছি না — এই চ্যাটের মডেলের ভিশন সাপোর্ট নেই। মডেলটি DeepSeek `deepseek-flash`-এ বদলালে আমি ছবি দেখতে পারব। আপাতত ছবিটি কথায় বর্ণনা করলে আমি সেখান থেকে সাহায্য করতে পারব।"

// PhotoTooLargeMessage is the honest reply when a photo exceeds
// MaxPhotoBytes: the bot refuses the download instead of sending a
// multi-megabyte base64 blob to the provider.
const PhotoTooLargeMessage = "📷 ছবিটি অনেক বড় — আমি ১০ MiB পর্যন্ত ছবি নিতে পারি। ছোট করে পাঠালে দেখতে পারব।"

// PhotoDownloadFailedMessage is the honest reply when a photo
// could not be downloaded from Telegram (network error, expired
// file_id, ...): the bot says so instead of running a turn on a
// caption about an image it never received.
const PhotoDownloadFailedMessage = "📷 ছবিটি ডাউনলোড করা যায়নি, তাই দেখতে পারছি না। আবার পাঠিয়ে দেখুন, অথবা ছবিটি কথায় বর্ণনা করুন।"

// PhotoDefaultPrompt is the user text for a photo sent with no
// caption: the model is asked to describe the image.
const PhotoDefaultPrompt = "এই ছবিটা বর্ণনা করো।"

// MaxPhotoBytes caps a downloaded Telegram photo (vision fix).
// Telegram photos are small (a 1280px photo is typically well
// under a few MiB) and DeepSeek allows 32 MiB per image, but the
// request body caps at 48 MiB and base64 inflates bytes by ~33%,
// so 10 MiB keeps a photo turn comfortably inside the request
// budget even with history attached.
const MaxPhotoBytes = 10 << 20

// TGCallbackQuery is a Telegram callback query: a tap on an inline
// keyboard button. Message is the message the button belongs to
// (nil for buttons on messages the bot can no longer see); Data is
// the button's callback_data, which the bot defined when it sent
// the keyboard.
type TGCallbackQuery struct {
	ID      string     `json:"id"`
	From    *TGUser    `json:"from"`
	Message *TGMessage `json:"message,omitempty"`
	Data    string     `json:"data"`
}

// Update is a single Telegram update.
type Update struct {
	UpdateID      int64            `json:"update_id"`
	Message       *TGMessage       `json:"message,omitempty"`
	CallbackQuery *TGCallbackQuery `json:"callback_query,omitempty"`
}

// InlineKeyboardButton is one button in an inline keyboard. Only
// Text and CallbackData are used: tapping the button delivers a
// callback query carrying CallbackData.
type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data"`
}

// InlineKeyboardMarkup is Telegram's reply_markup for inline
// keyboards: rows of buttons.
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

// KeyboardButton is one button in a reply keyboard.
// RequestLocation makes Telegram show its native share-location
// consent sheet on tap and deliver a location message — the only
// way Orion ever receives the owner's coordinates.
type KeyboardButton struct {
	Text            string `json:"text"`
	RequestLocation bool   `json:"request_location,omitempty"`
}

// ReplyKeyboardMarkup is Telegram's reply_markup for reply
// keyboards (the custom keyboard under the message box), as
// opposed to inline keyboards attached to a message.
type ReplyKeyboardMarkup struct {
	Keyboard        [][]KeyboardButton `json:"keyboard"`
	ResizeKeyboard  bool               `json:"resize_keyboard,omitempty"`
	OneTimeKeyboard bool               `json:"one_time_keyboard,omitempty"`
}

// ReplyKeyboardRemove removes a reply keyboard previously sent.
type ReplyKeyboardRemove struct {
	RemoveKeyboard bool `json:"remove_keyboard"`
}

// CallbackHandler handles a callback query (an inline-keyboard tap).
// It is invoked by PollStream outside any per-chat lock — a tap
// must be able to resolve a pending approval while the turn that
// requested it is still blocked waiting for the answer, and the
// per-chat lock is held by that turn. A handler error is logged, it
// never kills polling.
type CallbackHandler func(ctx context.Context, q TGCallbackQuery) error

// TGReplyMessage is the reply target reference of a message (S2:
// only the id is needed).
type TGReplyMessage struct {
	MessageID int64 `json:"message_id"`
}

// ReplyToID returns the id of the message this one replies to, or 0
// when it is not a reply.
func (m *TGMessage) ReplyToID() int64 {
	if m == nil || m.ReplyToMessage == nil {
		return 0
	}
	return m.ReplyToMessage.MessageID
}
