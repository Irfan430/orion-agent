package messaging

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// Merge-reconcile pin (card-UX onto main 7f21919): main's S2
// busy-input work notes the activity card's message id on the
// busy state (a reply to the card counts as a follow-up about
// the running turn); card-UX replaced the synchronous syncCard
// with the async cardSyncer. Both intents must survive: every
// card message id the syncer produces — initial creation AND
// the fresh fallback card after an edit failure — is reported
// through the onMessageID hook.
func TestCardReconcileSyncerReportsCardMessageIDs(t *testing.T) {
	var mu sync.Mutex
	var noted []int64
	nextID := int64(100)
	editFails := false
	s := newCardSyncer(
		func(text string) (int64, error) {
			mu.Lock()
			defer mu.Unlock()
			nextID++
			return nextID, nil
		},
		func(msgID int64, text string) error {
			mu.Lock()
			defer mu.Unlock()
			if editFails {
				return errors.New("message deleted")
			}
			return nil
		},
		time.Millisecond,
	)
	s.setOnMessageID(func(id int64) {
		mu.Lock()
		defer mu.Unlock()
		noted = append(noted, id)
	})
	args := mustJSONArgsForTest("command", "echo hi")
	s.Add(started("shell_exec", args))
	s.Close()
	s.Flush() // creates card 101
	mu.Lock()
	editFails = true
	mu.Unlock()
	// A second syncer exercises the fallback path: create 102,
	// edit fails, fresh fallback card 103.
	s2 := newCardSyncer(
		func(text string) (int64, error) {
			mu.Lock()
			defer mu.Unlock()
			nextID++
			return nextID, nil
		},
		func(msgID int64, text string) error {
			return errors.New("message deleted")
		},
		time.Millisecond,
	)
	s2.setOnMessageID(func(id int64) {
		mu.Lock()
		defer mu.Unlock()
		noted = append(noted, id)
	})
	s2.Add(started("shell_exec", args))
	// Wait for creation, then force the edit-failure fallback via
	// a changed render + final flush.
	deadline := time.Now().Add(2 * time.Second)
	for !s2.Created() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !s2.Created() {
		t.Fatal("second card never created")
	}
	s2.Add(started("read_file", mustJSONArgsForTest("path", "x.txt")))
	s2.Close()
	s2.Flush()

	mu.Lock()
	defer mu.Unlock()
	want := []int64{101, 102, 103}
	if len(noted) != len(want) {
		t.Fatalf("noted ids = %v, want %v", noted, want)
	}
	for i := range want {
		if noted[i] != want[i] {
			t.Fatalf("noted ids = %v, want %v", noted, want)
		}
	}
}
