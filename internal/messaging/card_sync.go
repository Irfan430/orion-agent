package messaging

// Async terminal-card synchronisation (card-UX fix round 1, P2-4).
//
// The card used to sync synchronously inside emit: the parent
// goroutine and every subagent child calling the progress sink
// performed Telegram network I/O while holding cardMu (and the
// sink's RWMutex read lock), so one slow Bot API call stalled the
// child, the parent turn, closeSink and the final reply for the
// full HTTP timeout (~35s).
//
// cardSyncer owns the card state and is the ONLY goroutine that
// talks to Telegram about the card. Add/Request only mutate state
// under a brief mutex and wake the worker (non-blocking,
// coalesced); network I/O happens on the worker with no lock
// held. Finalisation closes ingestion (late child events drop),
// then Flush waits for one forced final sync — the only place
// that ever waits on card network I/O, immediately before the
// final reply is sent last.
//
// Failure caps: card creation is attempted at most
// maxCardCreateAttempts times (spaced by the throttle; the final
// forced flush may use a remaining attempt), an edit failure
// falls back to ONE fresh card, and a second edit failure (or a
// failed fallback send) stops card updates for the turn. No path
// retries per event unbounded.

import (
	"sync"
	"time"

	"github.com/irfan/orion/internal/core"
)

// maxCardCreateAttempts caps card-creation sends per turn.
const maxCardCreateAttempts = 3

type cardSyncer struct {
	send     func(text string) (int64, error)
	edit     func(msgID int64, text string) error
	throttle time.Duration

	mu             sync.Mutex
	onMessageID    func(int64) // called (no lock held) with each card id produced
	card           TerminalCard
	msgID          int64 // 0 until the card is created
	lastSent       string
	lastAttempt    time.Time
	createAttempts int
	fallbacks      int
	broken         bool
	closed         bool // ingestion closed: Add drops, final flush only
	flushed        bool // Flush already claimed: later Flushes just wait for done
	pending        bool
	pendingForce   bool
	flushWaiters   []chan struct{}

	wake chan struct{}
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

func newCardSyncer(send func(string) (int64, error), edit func(int64, string) error, throttle time.Duration) *cardSyncer {
	s := &cardSyncer{
		send:     send,
		edit:     edit,
		throttle: throttle,
		wake:     make(chan struct{}, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go s.run()
	return s
}

// Add folds one progress event into the card and requests a
// coalesced sync. It never blocks on the network. Events after
// Close are dropped, so a late child can never create or edit a
// card after finalisation.
func (s *cardSyncer) Add(ev core.ProgressEvent) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.card.Add(ev)
	s.pending = true
	s.mu.Unlock()
	s.signal()
}

// setOnMessageID registers the hook reported every card
// message id this syncer produces — initial creation and the
// fresh fallback card after an edit failure (S2 busy-input: a
// reply to the card counts as a follow-up about the running
// turn). Safe to call while the worker runs; the hook itself
// is invoked with no lock held.
func (s *cardSyncer) setOnMessageID(fn func(int64)) {
	s.mu.Lock()
	s.onMessageID = fn
	s.mu.Unlock()
}

// Created reports whether the card message exists.
func (s *cardSyncer) Created() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.msgID != 0
}

// Close stops ingestion. In-flight and pending syncs still run;
// Flush after Close performs the final forced sync.
func (s *cardSyncer) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

// Flush waits for a forced final sync (throttle bypassed, caps
// still honoured) and then stops the worker. Call after Close,
// immediately before the final reply. Idempotent (card-UX fix
// round 2): the first caller drives the final sync and stops
// the worker; later callers only wait for the worker to finish
// — a second Flush used to append a waiter the stopped worker
// never acked and deadlock its caller.
func (s *cardSyncer) Flush() {
	ack := make(chan struct{})
	s.mu.Lock()
	if s.flushed {
		s.mu.Unlock()
		<-s.done
		return
	}
	s.flushed = true
	s.pendingForce = true
	s.flushWaiters = append(s.flushWaiters, ack)
	s.mu.Unlock()
	s.signal()
	<-ack
	s.once.Do(func() { close(s.stop) })
	<-s.done
}

func (s *cardSyncer) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *cardSyncer) run() {
	defer close(s.done)
	for {
		select {
		case <-s.stop:
			return
		case <-s.wake:
		}
		for {
			s.mu.Lock()
			force := s.pendingForce
			pending := s.pending || force
			waiters := s.flushWaiters
			s.pending, s.pendingForce, s.flushWaiters = false, false, nil
			s.mu.Unlock()
			if !pending {
				break
			}
			s.syncOnce(force)
			for _, ack := range waiters {
				close(ack)
			}
			// A request that landed during the network call
			// loops again; a throttled skip leaves pending
			// cleared and the final Flush catches up.
			s.mu.Lock()
			more := s.pending || s.pendingForce
			s.mu.Unlock()
			if !more {
				break
			}
		}
	}
}

// syncOnce performs at most one create/edit (plus the one capped
// fallback send after an edit failure). State is snapshotted and
// committed under mu; the network calls run with no lock held —
// the worker is the only syncer, so snapshots cannot race another
// sync, only Add (which the next sync picks up).
func (s *cardSyncer) syncOnce(force bool) {
	s.mu.Lock()
	if s.broken {
		s.mu.Unlock()
		return
	}
	rendered := s.card.Render()
	if rendered == s.lastSent || (s.msgID == 0 && s.card.IsEmpty()) {
		s.mu.Unlock()
		return
	}
	if !force && !s.lastAttempt.IsZero() && time.Since(s.lastAttempt) < s.throttle {
		s.mu.Unlock()
		return // coalesce bursts; the final flush catches up
	}
	msgID := s.msgID
	if msgID == 0 && s.createAttempts >= maxCardCreateAttempts {
		s.broken = true
		s.mu.Unlock()
		return
	}
	s.lastAttempt = time.Now()
	s.mu.Unlock()

	if msgID == 0 {
		id, err := s.send(rendered)
		s.mu.Lock()
		s.createAttempts++
		if err != nil {
			if s.createAttempts >= maxCardCreateAttempts {
				s.broken = true
			}
			s.mu.Unlock()
			return
		}
		s.msgID = id
		s.lastSent = rendered
		hook := s.onMessageID
		s.mu.Unlock()
		if hook != nil {
			hook(id)
		}
		return
	}

	if err := s.edit(msgID, rendered); err == nil {
		s.mu.Lock()
		s.lastSent = rendered
		s.mu.Unlock()
		return
	}
	// Edit failed (message deleted, flood limit, ...): ONE fresh
	// fallback card per turn, then card updates stop — never a
	// flood of full cards.
	s.mu.Lock()
	if s.fallbacks >= 1 {
		s.broken = true
		s.mu.Unlock()
		return
	}
	s.fallbacks++
	s.mu.Unlock()
	id, err := s.send(rendered)
	s.mu.Lock()
	if err != nil {
		s.broken = true
		s.mu.Unlock()
		return
	}
	s.msgID = id
	s.lastSent = rendered
	hook := s.onMessageID
	s.mu.Unlock()
	if hook != nil {
		hook(id)
	}
}
