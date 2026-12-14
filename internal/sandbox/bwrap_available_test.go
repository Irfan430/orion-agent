package sandbox

import (
	"errors"
	"sync"
	"testing"
)

// resetBwrapProbeForTest clears the cached bwrap-availability probe
// and installs fn as the probe, restoring both afterwards. The
// probe result is cached for the process lifetime in production
// (like Available), so tests must reset the cache to drive it.
func resetBwrapProbeForTest(t *testing.T, fn func() error) {
	t.Helper()
	oldFn := bwrapProbeFn
	oldErr := bwrapProbeErr
	bwrapProbeFn = fn
	bwrapProbeOnce = sync.Once{}
	bwrapProbeErr = nil
	t.Cleanup(func() {
		bwrapProbeFn = oldFn
		bwrapProbeOnce = sync.Once{}
		bwrapProbeErr = oldErr
	})
}

// TestBwrapAvailableProbesOnceAndCaches: BwrapAvailable runs the
// bwrap-presence probe once and caches the result for the process
// lifetime — config load consults it on every Load, so it must not
// spawn bwrap per call.
func TestBwrapAvailableProbesOnceAndCaches(t *testing.T) {
	calls := 0
	resetBwrapProbeForTest(t, func() error {
		calls++
		return nil
	})
	if !BwrapAvailable() {
		t.Fatal("BwrapAvailable with a succeeding probe = false, want true")
	}
	if !BwrapAvailable() {
		t.Fatal("second BwrapAvailable = false, want cached true")
	}
	if calls != 1 {
		t.Errorf("bwrap probe ran %d times, want exactly 1 (cached)", calls)
	}
	if err := BwrapAvailabilityError(); err != nil {
		t.Errorf("BwrapAvailabilityError after success = %v, want nil", err)
	}
}

// TestBwrapAvailableReportsProbeFailure: a failing probe (bwrap
// missing) reports unavailable
// with the reason preserved for status/warning surfaces.
func TestBwrapAvailableReportsProbeFailure(t *testing.T) {
	boom := errors.New("bwrap not found")
	resetBwrapProbeForTest(t, func() error { return boom })
	if BwrapAvailable() {
		t.Fatal("BwrapAvailable with a failing probe = true, want false")
	}
	if err := BwrapAvailabilityError(); !errors.Is(err, boom) {
		t.Errorf("BwrapAvailabilityError = %v, want it to wrap %v", err, boom)
	}
}
