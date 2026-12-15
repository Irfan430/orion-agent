package messaging

import "github.com/irfan/orion/internal/security"

// RedactDisplayText redacts secrets and credential paths from text
// about to be shown in a Telegram card. The implementation lives
// in internal/security (card-UX fix round 1) so core's
// max-steps PartialSummary applies the identical full redaction
// instead of RedactSecrets alone; this wrapper keeps the
// messaging call sites unchanged.
func RedactDisplayText(s string) string {
	return security.RedactDisplayText(s)
}
