package tools

// Regression test (Orion Core-audit P0 #1): a single cappedWriter shared
// between a command's Stdout and Stderr must tolerate concurrent
// Write calls. os/exec happens to serialise Write when Stdout and
// Stderr are the same comparable writer (one pipe, one copy
// goroutine), but cappedWriter itself carried no synchronisation:
// any concurrent use raced on total, exceeded, and the shared
// bytes.Buffer, corrupting the truncation accounting. Run with
// -race: before the mutex fix this reports DATA RACE warnings.

import (
	"bytes"
	"sync"
	"testing"
)

func TestCappedWriterConcurrentWrites(t *testing.T) {
	const (
		writers   = 8
		writes    = 200
		chunkSize = 64
		limit     = 4096
	)
	var buf bytes.Buffer
	w := &cappedWriter{buf: &buf, limit: limit}

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(fill byte) {
			defer wg.Done()
			chunk := bytes.Repeat([]byte{fill}, chunkSize)
			<-start
			for j := 0; j < writes; j++ {
				n, err := w.Write(chunk)
				if err != nil || n != chunkSize {
					t.Errorf("Write = (%d, %v), want (%d, nil)", n, err, chunkSize)
					return
				}
			}
		}(byte('a' + i))
	}
	close(start)
	wg.Wait()

	// Capping semantics under concurrency: every byte is counted in
	// total (including discarded ones), the buffer holds exactly
	// limit bytes, and exceeded is set.
	if want := writers * writes * chunkSize; w.total != want {
		t.Fatalf("total = %d, want %d", w.total, want)
	}
	if buf.Len() != limit {
		t.Fatalf("buffered = %d bytes, want cap %d", buf.Len(), limit)
	}
	if !w.exceeded {
		t.Fatal("exceeded = false, want true after writing past the cap")
	}
}
