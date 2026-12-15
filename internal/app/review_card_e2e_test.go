package app

// M-I3 exit proof (fake Telegram Bot API, approval_callback_e2e
// pattern): proposal card delivered to the owner chat -> owner
// taps Approve in a real-shaped callback_query update -> proposal
// applied + audit-logged, card edited. And: Deny tap -> rejected,
// nothing applied. Live owner proof stays parked behind the
// background_review enable decision.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/messaging"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/review"
)

type reviewFakeBot struct {
	mu      sync.Mutex
	sent    []map[string]any
	answers []map[string]any
	edits   []map[string]any
	tapData string
	tapSent bool
}

func (f *reviewFakeBot) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	writeOK := func(result string) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"ok":true,"result":%s}`, result)
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/sendMessage"):
		var raw map[string]any
		_ = json.Unmarshal(body, &raw)
		f.mu.Lock()
		f.sent = append(f.sent, raw)
		f.mu.Unlock()
		writeOK(`{"message_id":257}`)
	case strings.HasSuffix(r.URL.Path, "/answerCallbackQuery"):
		var raw map[string]any
		_ = json.Unmarshal(body, &raw)
		f.mu.Lock()
		f.answers = append(f.answers, raw)
		f.mu.Unlock()
		writeOK(`true`)
	case strings.HasSuffix(r.URL.Path, "/editMessageText"):
		var raw map[string]any
		_ = json.Unmarshal(body, &raw)
		f.mu.Lock()
		f.edits = append(f.edits, raw)
		f.mu.Unlock()
		writeOK(`{"message_id":257}`)
	case strings.HasSuffix(r.URL.Path, "/getUpdates"):
		f.mu.Lock()
		data, sent := f.tapData, f.tapSent
		if data != "" && !sent {
			f.tapSent = true
		}
		f.mu.Unlock()
		if data == "" || sent {
			time.Sleep(5 * time.Millisecond)
			writeOK(`[]`)
			return
		}
		// Real-shaped callback_query update, as Telegram sends it.
		writeOK(fmt.Sprintf(`[{"update_id":9001,"callback_query":{"id":"cbq1","from":{"id":%d,"is_bot":false,"first_name":"Irfan","username":"irfan","language_code":"en"},"message":{"message_id":257,"from":{"id":123456,"is_bot":true,"first_name":"Orion","username":"orion_bot"},"chat":{"id":%d,"first_name":"Irfan","type":"private"},"date":1763030100,"text":"proposal"},"chat_instance":"-1234567890","data":%q}}]`,
			cardOwnerID, cardOwnerID, data))
	default:
		writeOK(`true`)
	}
}

// cardButtonData extracts a button's callback_data from the card
// the bot actually sent (never reconstructed by the test).
func (f *reviewFakeBot) cardButtonData(t *testing.T, label string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for _, s := range f.sent {
			markup, _ := s["reply_markup"].(map[string]any)
			rows, _ := markup["inline_keyboard"].([]any)
			for _, row := range rows {
				buttons, _ := row.([]any)
				for _, b := range buttons {
					btn, _ := b.(map[string]any)
					if text, _ := btn["text"].(string); strings.Contains(text, label) {
						data, _ := btn["callback_data"].(string)
						f.mu.Unlock()
						return data
					}
				}
			}
		}
		f.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %q button on any sent card", label)
	return ""
}

func (f *reviewFakeBot) releaseTap(data string) {
	f.mu.Lock()
	f.tapData = data
	f.mu.Unlock()
}

func runReviewCardE2E(t *testing.T, button string) (*App, review.Proposal, string, *reviewFakeBot) {
	t.Helper()
	a, _, dir := reviewTestApp(t, true)
	p := seedProposal(t, a)
	fake := &reviewFakeBot{}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	t.Cleanup(srv.Close)
	gw, err := messaging.NewTelegramGateway("TESTTOKEN",
		messaging.WithBaseURL(srv.URL),
		messaging.WithAllowedChats(cardOwnerID))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	wired, err := WireReviewCards(ctx, a, gw, cardOwnerID)
	if err != nil || !wired {
		t.Fatalf("WireReviewCards = %v, %v; want wired", wired, err)
	}
	if err := gw.InstallCallbackRouter(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = gw.PollStream(ctx, func(_ context.Context, _ int64, _ string, _ []model.ImageContent, _ func(core.ProgressEvent)) (string, *core.TurnStats, error) {
			return "", nil, nil
		})
	}()
	// StartReviewLoop's delivery sweep sends the pending card;
	// take the button data from the sent card itself.
	data := fake.cardButtonData(t, button)
	fake.releaseTap(data)
	return a, p, dir, fake
}

func waitProposalStatus(t *testing.T, a *App, id string, want review.Status) review.Proposal {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		p, err := a.mistakeRecorder.store.Get(id)
		if err == nil && p.Status == want {
			return p
		}
		time.Sleep(10 * time.Millisecond)
	}
	p, _ := a.mistakeRecorder.store.Get(id)
	t.Fatalf("proposal %s status = %s, want %s", id, p.Status, want)
	return p
}

// waitAuditLog polls the review audit log until it contains
// needle. Engine.Apply/Reject persist the decided status
// (Store.Update) BEFORE appending the audit line (AppendLog), so
// waitProposalStatus can return while the handler goroutine has
// not appended yet — a single-shot read races that window and
// flakes under load. The line must still appear; only the
// waiting is condition-based.
func waitAuditLog(t *testing.T, dir, needle string) {
	t.Helper()
	path := filepath.Join(dir, "review", "review-log.jsonl")
	deadline := time.Now().Add(10 * time.Second)
	var logData []byte
	var err error
	for time.Now().Before(deadline) {
		logData, err = os.ReadFile(path)
		if err == nil && strings.Contains(string(logData), needle) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("audit log missing %s line: %v\n%s", needle, err, logData)
}

func TestReviewCardE2EApproveApplies(t *testing.T) {
	a, p, dir, fake := runReviewCardE2E(t, "Approve")
	decided := waitProposalStatus(t, a, p.ID, review.StatusApplied)
	if decided.AppliedTarget == "" {
		t.Fatalf("applied proposal has no target: %+v", decided)
	}
	if _, found, err := a.typedStore.Load("Prefers spaces"); err != nil || !found {
		t.Fatalf("memory not applied (found=%v err=%v)", found, err)
	}
	waitAuditLog(t, dir, `"event":"apply"`)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		fake.mu.Lock()
		edits, answers := len(fake.edits), len(fake.answers)
		fake.mu.Unlock()
		if edits >= 1 && answers >= 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("card edit/answer not observed: edits=%d answers=%d", len(fake.edits), len(fake.answers))
}

func TestReviewCardE2EDenyAppliesNothing(t *testing.T) {
	a, p, dir, _ := runReviewCardE2E(t, "Deny")
	waitProposalStatus(t, a, p.ID, review.StatusRejected)
	if _, found, _ := a.typedStore.Load("Prefers spaces"); found {
		t.Fatal("deny applied the memory; want nothing created")
	}
	waitAuditLog(t, dir, `"event":"reject"`)
}
