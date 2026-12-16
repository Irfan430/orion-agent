// S9-2..S9-5 (Atlas helper) proofs.
package messaging

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

// S9-2: two messages during a detached turn queue visibly and run
// in order after it; nothing dropped, running turn unaffected.
func TestS92InboxWhileDetachedRunsInOrder(t *testing.T) {
	h := newBusyHarnessOpts(t, WithDetachAfter(100*time.Millisecond))
	h.setMode(BusyModeQueue)
	release := make(chan struct{})
	var mu sync.Mutex
	var order []string
	h.setHandler(func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		mu.Lock()
		order = append(order, text)
		mu.Unlock()
		if text == "long task" {
			<-release
		}
		return "done-" + text, nil, nil
	})
	h.fake.enqueue(busyMsg(1, "long task"))
	h.waitSent("background")
	h.fake.enqueue(busyMsg(2, "second"))
	h.fake.enqueue(busyMsg(3, "third"))
	// Queue ack visible while running.
	waitFor(t, "queue ack", func() bool {
		return h.countSentContaining("queue") > 0 || h.countSentContaining("Queued") > 0 || h.countSentContaining("queued") > 0
	})
	close(release)
	h.waitSent("done-long task")
	h.waitSent("done-second")
	h.waitSent("done-third")
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(order, ",") != "long task,second,third" {
		t.Fatalf("order = %v, want long task,second,third", order)
	}
}

// S9-3: /status answers mid-run (not behind lock), /stop cancels.
func TestS93StatusAndStopFastPath(t *testing.T) {
	h := newBusyHarnessOpts(t, WithDetachAfter(100*time.Millisecond))
	h.setMode(BusyModeQueue)
	h.setHandler(func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		emit(core.ProgressEvent{Kind: core.EventStepStarted, Step: 2})
		<-ctx.Done()
		return "", nil, ctx.Err()
	})
	h.fake.enqueue(busyMsg(1, "long task"))
	h.waitSent("background")
	h.fake.enqueue(busyMsg(2, "/status"))
	h.waitSent("Running: long task")
	h.fake.enqueue(busyMsg(3, "/stop"))
	h.waitSent("Stopped the running turn")
}

// S9-4: approval raised inside a detached turn cards the origin
// chat; deny refuses, and no auto-approve while waiting.
func TestS94ApprovalFromDetachedTurnDeny(t *testing.T) {
	h := newBusyHarnessOpts(t, WithDetachAfter(100*time.Millisecond))
	h.setMode(BusyModeQueue)
	cards := NewApprovalCards()
	gate := permissions.NewGate(permissions.NewRuleStore(""), ApprovalPrompter(h.gw, cards, "test"))
	if err := InstallApprovalCallbackHandler(h.gw, gate, 77, cards, nil, "test"); err != nil {
		t.Fatal(err)
	}
	h.setHandler(func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		actx := permissions.WithApprovalContext(ctx, chatID, 77)
		ok, _, _ := gate.Check(actx, "shell_exec", `{"command":"echo hi"}`)
		if ok {
			return "APPROVED-RAN", nil, nil
		}
		return "DENIED-SKIPPED", nil, nil
	})
	h.fake.enqueue(busyMsg(1, "gated task"))
	h.waitSent("background")
	var reqID string
	var cardMsgID int64
	waitFor(t, "approval card", func() bool {
		reqID, cardMsgID = approvalCardID(h.fake, 77)
		return reqID != ""
	})
	// Still pending (no auto-approve) before any tap.
	if _, found := gate.Pending(reqID); !found {
		t.Fatal("approval not pending before tap")
	}
	h.fake.enqueue(Update{UpdateID: 9, CallbackQuery: &TGCallbackQuery{
		ID: "cb-deny", From: &TGUser{ID: 77},
		Message: &TGMessage{MessageID: cardMsgID, Chat: TGChat{ID: 77}},
		Data:    "perm:deny:" + reqID,
	}})
	h.waitSent("DENIED-SKIPPED")
	if got := h.countSentContaining("APPROVED-RAN"); got != 0 {
		t.Fatalf("denied action ran (%d)", got)
	}
}

// S9-5: leftover jobs recover once — stored result redelivered,
// running job reported interrupted with checkpoint.
func TestS95TurnJobRecoveryOnce(t *testing.T) {
	dir := t.TempDir()
	h := newBusyHarnessOpts(t, WithInboxPersistence(dir))
	time.Sleep(150 * time.Millisecond) // startup recovery (empty) done
	h.gw.turnJobsRecovered.Store(false)
	h.gw.recordTurnJob(turnJob{UpdateID: 41, ChatID: 77, Text: "finished job", StartedAt: time.Now(), Done: true, Result: "RECOVERED-RESULT"})
	h.gw.recordTurnJob(turnJob{UpdateID: 42, ChatID: 77, Text: "running job", StartedAt: time.Now(), Step: 3, Tool: "shell_exec"})
	h.gw.recoverTurnJobs(context.Background())
	h.waitSent("RECOVERED-RESULT")
	h.waitSent("Interrupted by a restart: running job")
	h.waitSent("step 3")
	// Second recovery: nothing repeats.
	h.gw.recoverTurnJobs(context.Background())
	time.Sleep(200 * time.Millisecond)
	if got := h.countSentContaining("RECOVERED-RESULT"); got != 1 {
		t.Fatalf("recovered result sent %d times, want 1", got)
	}
	if got := h.countSentContaining("Interrupted by a restart"); got != 1 {
		t.Fatalf("interrupted report sent %d times, want 1", got)
	}
}
