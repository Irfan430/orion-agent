package model

import (
	"encoding/json"
	"os"
	"strings"
)

// Raw provider usage debug log (E). Parsed counts alone cannot
// prove a cached=0 was provider-side: a missing cache field, a
// field this client does not parse, and a reported zero all fold
// into the same parsed zero unless CacheReported separates them —
// and even then the exact wire shape (which field, what value)
// is lost. With ORION_DEBUG_USAGE=1 every provider call logs the
// RAW usage object verbatim (usage only — never message content,
// never credentials), so "cached=0" is provable from the log:
// `"prompt_cache_hit_tokens":0` arrived, or `usage=absent` did.
// Off by default; the env is read per call so it can be toggled
// for one investigation without a config change.
func debugUsageEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ORION_DEBUG_USAGE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// maxRawUsageLogBytes caps one raw usage object in the log: real
// usage objects are a few hundred bytes; anything larger is a
// malformed/hostile payload and is truncated, never dumped whole.
const maxRawUsageLogBytes = 2048

// logRawUsage writes one raw-usage debug line when enabled. A nil
// raw (the provider sent no usage object at all) logs
// usage=absent — that absence is itself the evidence that a
// cached=0 was never reported by the provider.
func logRawUsage(provider, model string, raw json.RawMessage) {
	if !debugUsageEnabled() {
		return
	}
	usage := "absent"
	if len(raw) > 0 {
		usage = string(raw)
		if len(usage) > maxRawUsageLogBytes {
			usage = usage[:maxRawUsageLogBytes] + "...(truncated)"
		}
		// One line per call: a raw object containing literal
		// newlines (pretty-printed JSON) must not forge extra
		// log lines.
		usage = strings.ReplaceAll(usage, "\n", " ")
	}
	modelLogger.Printf("raw usage provider=%s model=%q usage=%s", provider, model, usage)
}
