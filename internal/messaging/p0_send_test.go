package messaging

// P0 #10: a failed FINAL reply send must never be silently
// swallowed — the user sees nothing, so the daemon log is the only
// evidence the reply was lost. The log line carries the chat id
// and the transport error, never the reply content.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
)

// failingSendFake rejects every sendMessage with a Telegram-style
// error; all other methods behave like queueFake.
type failingSendFake struct {
	*queueFake
}

func (f *failingSendFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/sendMessage") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`)
		return
	}
	f.queueFake.ServeHTTP(w, r)
}

func TestPollFinalReplySendFailureIsLogged(t *testing.T) {
	fake := &failingSendFake{queueFake: newQueueFake()}
	srv := httptest.NewServer(fake)
	defer srv.Close()

	var logMu sync.Mutex
	var logLines []string
	gw, err := NewTelegramGateway(testToken,
		WithBaseURL(srv.URL),
		WithAllowedChats(77),
		WithLogger(func(format string, args ...any) {
			logMu.Lock()
			defer logMu.Unlock()
			logLines = append(logLines, fmt.Sprintf(format, args...))
		}),
	)
	if err != nil {
		t.Fatalf("NewTelegramGateway: %v", err)
	}

	const marker = "SECRET-REPLY-CONTENT-MARKER"
	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		return marker, nil, nil
	}
	cancel, errCh := runPollStream(t, gw, handler)
	defer stopPollStream(t, cancel, errCh)

	fake.enqueue(busyMsg(1, "hi"))
	// Offset past the update proves the turn (and its final send
	// attempt) completed.
	waitFor(t, "offset past the turn", func() bool { return gw.Offset() >= 2 })

	logMu.Lock()
	defer logMu.Unlock()
	joined := strings.Join(logLines, "\n")
	if !strings.Contains(joined, "final reply") || !strings.Contains(joined, "chat 77") {
		t.Errorf("no final-reply send failure logged for chat 77; log lines:\n%s", joined)
	}
	if !strings.Contains(joined, "chat not found") {
		t.Errorf("send failure log lacks the transport error; log lines:\n%s", joined)
	}
	if strings.Contains(joined, marker) {
		t.Errorf("send failure log leaks reply content; log lines:\n%s", joined)
	}
}
