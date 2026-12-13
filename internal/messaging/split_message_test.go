package messaging

import (
	"strings"
	"testing"
)

// M-J5 reply ordering/readability: a long reply split across
// Telegram messages must break at a paragraph/word boundary near
// the 4096-rune cap, not mid-word, while chunks stay in order,
// reassemble byte-for-byte, and never exceed the cap. The
// whole-message and streamed paths share splitMessage, so both
// deliver the same chunks in the same order.
func TestSplitMessageBreaksAtBoundary(t *testing.T) {
	para := strings.Repeat("বাংলা বাক্য এখানে। ", 220) // ~4180 runes with spaces
	text := para + "\n\n" + strings.Repeat("শেষ অংশ। ", 100)
	chunks := splitMessage(text)
	if len(chunks) < 2 {
		t.Fatalf("chunks = %d, want a split", len(chunks))
	}
	if strings.Join(chunks, "") != text {
		t.Fatal("chunks do not reassemble to the original text")
	}
	for i, c := range chunks {
		if n := len([]rune(c)); n > MaxMessageLength {
			t.Errorf("chunk %d = %d runes, over the %d cap", i, n, MaxMessageLength)
		}
	}
	// First chunk ends at a boundary (newline or space), never
	// mid-word at exactly the cap when a boundary is near.
	first := []rune(chunks[0])
	if last := first[len(first)-1]; last != '\n' && last != ' ' {
		t.Errorf("first chunk ends with %q, want a paragraph/word boundary", last)
	}
}

func TestSplitMessagePrefersParagraphBreak(t *testing.T) {
	// A paragraph break inside the search window beats a later
	// space: the split lands between paragraphs.
	head := strings.Repeat("a", MaxMessageLength-100)
	text := head + "\n\n" + strings.Repeat("word ", 60)
	chunks := splitMessage(text)
	if len(chunks) != 2 {
		t.Fatalf("chunks = %d, want 2", len(chunks))
	}
	if !strings.HasSuffix(chunks[0], "\n\n") {
		t.Errorf("first chunk ends %q, want the paragraph break", chunks[0][len(chunks[0])-10:])
	}
	if strings.Join(chunks, "") != text {
		t.Fatal("chunks do not reassemble")
	}
}

func TestSplitMessageHardCutWithoutBoundary(t *testing.T) {
	// No boundary near the cap (one huge token): hard cut at the
	// cap exactly as before, order and reassembly preserved.
	text := strings.Repeat("a", 5000)
	chunks := splitMessage(text)
	if len(chunks) != 2 || len([]rune(chunks[0])) != MaxMessageLength || len([]rune(chunks[1])) != 904 {
		t.Fatalf("chunks = %d lens %d/%d, want 4096/904", len(chunks), len([]rune(chunks[0])), len([]rune(chunks[1])))
	}
	if strings.Join(chunks, "") != text {
		t.Fatal("chunks do not reassemble")
	}
}
