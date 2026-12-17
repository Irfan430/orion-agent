package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/app"
	"github.com/irfan/orion/internal/tools"
)

// Fix2 P3: the 5th (disabling) fetch failure must say so, not
// promise a retry with backoff.
func TestWatcherFetchFailureFifthNoticeWording(t *testing.T) {
	a, gw, fake, _ := watcherTestApp(t, "unused")
	old := watcherSearch
	watcherSearch = func(ctx context.Context, trusted, trustedProxies []string, query string, count int) (string, error) {
		return "", errors.New("search backend down")
	}
	defer func() { watcherSearch = old }()
	job := watcherJob("news")
	job.ConsecutiveFailures = 4 // this failure is the 5th: disabling
	if _, err := runWatcherTurn(a, nil, gw, context.Background(), job); err == nil {
		t.Fatal("fetch failure: want job failure error")
	}
	if len(fake.sent) != 1 {
		t.Fatalf("sent = %v, want one failure notice", fake.sent)
	}
	if !strings.Contains(fake.sent[0], "failed 5 times") || !strings.Contains(fake.sent[0], "disabled") {
		t.Errorf("5th fetch-failure notice = %q, want disabling wording", fake.sent[0])
	}
	if strings.Contains(fake.sent[0], "will retry") {
		t.Errorf("5th fetch-failure notice promises retry: %q", fake.sent[0])
	}
}

// Fix2 P2: generation is re-checked immediately before
// SendMessage — a watcher updated/off while its turn ran must
// not deliver the stale reply.
func TestWatcherStaleGenerationNotSent(t *testing.T) {
	a, gw, fake, audit := watcherTestApp(t, "stale cricket alert")
	oldSearch := watcherSearch
	watcherSearch = func(ctx context.Context, trusted, trustedProxies []string, query string, count int) (string, error) {
		return "search result", nil
	}
	defer func() { watcherSearch = oldSearch }()
	oldCurrent := watcherStillCurrent
	watcherStillCurrent = func(ctx context.Context, a *app.App, job tools.CronJob) bool { return false }
	defer func() { watcherStillCurrent = oldCurrent }()
	if _, err := runWatcherTurn(a, nil, gw, context.Background(), watcherJob("news")); err != nil {
		t.Fatal(err)
	}
	if len(fake.sent) != 0 {
		t.Fatalf("sent = %v, want stale reply suppressed", fake.sent)
	}
	if actions := strings.Join(auditActions(t, audit), ","); !strings.Contains(actions, "watcher_stale_suppressed") {
		t.Errorf("audit = %s, want watcher_stale_suppressed", actions)
	}
}
