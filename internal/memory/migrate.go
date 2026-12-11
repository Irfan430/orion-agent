// Package memory — migration from JSON facts to typed files (Memory v2).
//
// Migration COPIES existing JSON facts into typed memory files. It
// never deletes or modifies the JSON facts: the JSON store stays
// authoritative for the Store interface, and the typed files are an
// additional layer. Migration is idempotent — re-running it does not
// duplicate files — and reports how many memories were created vs
// already present.
//
// Since M-D3 the work is done by Backfill (backfill.go), which also
// promotes session-extraction entries, splits the
// conversation-summary fact into dated sections, filters derivable
// sentences instead of gate-skipping whole values, redacts secrets,
// and dedups by slug + content hash. MigrateFacts remains the
// facts-only entry point for existing callers.
package memory

import (
	"fmt"
	"strings"
)

// MigrationResult reports what one MigrateFacts run did.
type MigrationResult struct {
	// Created is the number of typed files written by this run.
	Created int
	// AlreadyPresent is the number of facts that already had a typed
	// file (same slug + content hash) and were left untouched.
	AlreadyPresent int
	// Skipped is the number of facts that could not become a typed
	// memory (empty value, derivable-only content, malformed entry)
	// and were left in the JSON store untouched.
	Skipped int
	// Names lists the memories that were migrated (created), in
	// source order (facts key-sorted; summary sections in order).
	Names []string
}

// migrationNote is appended to every migrated body so the provenance
// is visible in the file itself.
const migrationNote = "Migrated from JSON facts."

// MigrateFacts copies every fact from the JSON store into typed
// memory files of type project, via Backfill. The JSON facts are
// only read, never written or deleted. Existing typed files win:
// hand-edited memories are never overwritten by a re-run.
//
// Provenance and gate (Audit 4 A P1-3): migrated memories are
// marked ProvenanceMigrated and are ALWAYS type project — model-
// derived text (notably the "conversation-summary" fact, which is a
// model summary) must never become feedback. Derivable sentences
// are filtered out; a fact with nothing non-derivable left is
// skipped rather than promoted into typed recall.
func (s *TypedStore) MigrateFacts(store *FileStore) (MigrationResult, error) {
	if store == nil {
		return MigrationResult{}, fmt.Errorf("memory: MigrateFacts needs a non-nil JSON store")
	}
	rep, err := s.Backfill(BackfillOptions{Facts: store})
	result := MigrationResult{
		Created:        rep.Created,
		AlreadyPresent: rep.Duplicate,
		Skipped:        rep.Skipped + rep.Malformed,
		Names:          rep.Names,
	}
	if err != nil {
		return result, err
	}
	return result, nil
}

// migrateDescription derives a recall description from a fact value:
// its first non-empty line, markdown markers stripped, truncated to
// 120 runes. The description is what recall matches on, so a bare
// key would be a poor one.
func migrateDescription(value string) string {
	for _, line := range strings.Split(strings.TrimSpace(value), "\n") {
		// A bare internal \r would survive TrimSpace and trip
		// Validate's one-line description rule; flatten it.
		line = strings.TrimSpace(strings.ReplaceAll(strings.TrimLeft(strings.TrimSpace(line), "#>-* "), "\r", " "))
		if line == "" {
			continue
		}
		if r := []rune(line); len(r) > 120 {
			return string(r[:117]) + "..."
		}
		return line
	}
	return "(migrated fact)"
}
