package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store persists proposals and the append-only review log under
// <dataDir>/review/. Files are 0600 in a 0700 directory, written
// atomically (temp + fsync + rename), matching the typed-memory
// store's discipline: a crash never leaves a torn proposal.
//
// The mutex is in-process only: two concurrent `orion review apply`
// processes can both pass the pending check (memory: double-save of
// identical content, or one --force overwriting the other; skill:
// the hard-link lets exactly one win). Acceptable for a single-owner
// CLI gate; a cross-process lock is future work if a daemon trigger
// ever applies concurrently.
type Store struct {
	mu           sync.Mutex
	dir          string // <dataDir>/review
	proposalsDir string
	logPath      string
	now          func() time.Time
}

// NewStore opens (creating if needed) the review store rooted at
// dataDir.
func NewStore(dataDir string) (*Store, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("review: data directory must not be empty")
	}
	dir := filepath.Join(dataDir, "review")
	proposalsDir := filepath.Join(dir, "proposals")
	for _, d := range []string{dir, proposalsDir} {
		_, statErr := os.Stat(d)
		created := errors.Is(statErr, os.ErrNotExist)
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, fmt.Errorf("review: create %q: %w", d, err)
		}
		if created {
			if err := os.Chmod(d, 0o700); err != nil {
				return nil, fmt.Errorf("review: chmod %q: %w", d, err)
			}
		}
	}
	return &Store{
		dir:          dir,
		proposalsDir: proposalsDir,
		logPath:      filepath.Join(dir, "review-log.jsonl"),
		now:          time.Now,
	}, nil
}

// ErrProposalNotFound is returned by Get when no proposal matches
// the id/prefix. It is distinct from a corrupt/unreadable store:
// callers (the mistake ledger) may treat a deleted proposal as
// owner intent, but must keep suppression state on any other error.
var ErrProposalNotFound = errors.New("review: proposal not found")

// Dir returns the review directory.
func (s *Store) Dir() string { return s.dir }

// Add stores p as a new pending proposal, assigning its dedup hash
// and id. If a proposal with the same dedup hash already exists —
// in ANY status, so a rejected suggestion is not re-proposed
// forever — Add returns it with deduped=true and writes nothing.
func (s *Store) Add(p Proposal) (stored Proposal, deduped bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.DedupHash = dedupHashFor(p)
	// 24 hex chars (96 bits): the old 12-char id made a collision
	// between different substances plausible at pipeline volume,
	// and Add would silently overwrite the earlier proposal file.
	p.ID = "rev-" + p.DedupHash[:24]
	existing, err := s.listLocked()
	if err != nil {
		return Proposal{}, false, err
	}
	for _, e := range existing {
		if e.DedupHash == p.DedupHash {
			return e, true, nil
		}
		if e.ID == p.ID {
			return Proposal{}, false, fmt.Errorf("review: proposal id %s already exists with different substance; refusing to overwrite it", p.ID)
		}
	}
	// Bookkeeping is ours, never the proposer's: a model-set
	// applied_target/decided_at/created_at must not survive into
	// the stored record (a backdated created_at would also skew
	// list order).
	p.Status = StatusPending
	p.AppliedTarget = ""
	p.DecidedAt = time.Time{}
	p.CreatedAt = s.now().UTC()
	if err := s.writeLocked(p); err != nil {
		return Proposal{}, false, err
	}
	return p, false, nil
}

// Get loads one proposal by id or unique id prefix (the CLI shows
// full ids, but a prefix is enough to type).
func (s *Store) Get(idOrPrefix string) (Proposal, error) {
	// An empty prefix is a prefix of every id: with exactly one
	// proposal, apply "" would silently apply it.
	if strings.TrimSpace(idOrPrefix) == "" {
		return Proposal{}, fmt.Errorf("review: empty proposal id (try: orion review list --all)")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.listLocked()
	if err != nil {
		return Proposal{}, err
	}
	var matches []Proposal
	for _, p := range all {
		if p.ID == idOrPrefix {
			return p, nil
		}
		if strings.HasPrefix(p.ID, idOrPrefix) {
			matches = append(matches, p)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return Proposal{}, fmt.Errorf("%w: %q (try: orion review list --all)", ErrProposalNotFound, idOrPrefix)
	default:
		return Proposal{}, fmt.Errorf("review: proposal prefix %q is ambiguous (%d matches); use the full id", idOrPrefix, len(matches))
	}
}

// List returns proposals in creation order, filtered by status when
// status is non-empty.
func (s *Store) List(status Status) ([]Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.listLocked()
	if err != nil {
		return nil, err
	}
	if status == "" {
		return all, nil
	}
	var out []Proposal
	for _, p := range all {
		if p.Status == status {
			out = append(out, p)
		}
	}
	return out, nil
}

// Update rewrites one proposal (status transitions). The id and
// dedup hash are immutable.
func (s *Store) Update(p Proposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeLocked(p)
}

// AppendLog appends one entry to the append-only review log and
// fsyncs it: the log is the audit trail, so a recorded outcome
// must survive a crash.
func (s *Store) AppendLog(e LogEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.Time.IsZero() {
		e.Time = s.now().UTC()
	}
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("review: marshal log entry: %w", err)
	}
	f, err := os.OpenFile(s.logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("review: open review log: %w", err)
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		return fmt.Errorf("review: append review log: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("review: sync review log: %w", err)
	}
	return f.Close()
}

func (s *Store) listLocked() ([]Proposal, error) {
	entries, err := os.ReadDir(s.proposalsDir)
	if err != nil {
		return nil, fmt.Errorf("review: read proposals dir: %w", err)
	}
	var out []Proposal
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.proposalsDir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("review: read proposal %q: %w", entry.Name(), err)
		}
		var p Proposal
		if err := json.Unmarshal(data, &p); err != nil {
			return nil, fmt.Errorf("review: proposal %q is corrupt: %w", entry.Name(), err)
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (s *Store) writeLocked(p Proposal) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("review: marshal proposal: %w", err)
	}
	data = append(data, '\n')
	final := filepath.Join(s.proposalsDir, p.ID+".json")
	tmp, err := os.CreateTemp(s.proposalsDir, ".tmp-*.json")
	if err != nil {
		return fmt.Errorf("review: create temp proposal: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("review: chmod temp proposal: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("review: write proposal: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("review: sync proposal: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("review: close proposal: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		return fmt.Errorf("review: rename proposal: %w", err)
	}
	return syncDir(s.proposalsDir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("review: open dir for sync: %w", err)
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		return fmt.Errorf("review: sync dir: %w", err)
	}
	return nil
}
