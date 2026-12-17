package main

// M-J3 watcher runner glue: fake Telegram server, fake search,
// scripted provider. No real network, no live bot.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/app"
	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/messaging"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/security"
	"github.com/irfan/orion/internal/tools"
)

type watcherFakeTG struct {
	mu   sync.Mutex
	sent []string
}

func (f *watcherFakeTG) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	if strings.HasSuffix(r.URL.Path, "/sendMessage") {
		var req struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(body, &req)
		f.mu.Lock()
		f.sent = append(f.sent, req.Text)
		f.mu.Unlock()
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":1}}`)
		return
	}
	fmt.Fprint(w, `{"ok":true,"result":true}`)
}

type watcherProvider struct{ reply string }

func (p *watcherProvider) Name() string { return "ollama" }
func (p *watcherProvider) Chat(_ context.Context, _ model.ChatRequest) (*model.ChatResponse, error) {
	return &model.ChatResponse{
		Message:      model.Message{Role: "assistant", Content: p.reply},
		FinishReason: "stop",
		Usage:        model.Usage{PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120},
	}, nil
}
func (p *watcherProvider) Stream(ctx context.Context, req model.ChatRequest, fn func(string) error) (*model.ChatResponse, error) {
	resp, err := p.Chat(ctx, req)
	if err == nil && resp.Message.Content != "" {
		_ = fn(resp.Message.Content)
	}
	return resp, err
}

func watcherTestApp(t *testing.T, reply string) (*app.App, *messaging.TelegramGateway, *watcherFakeTG, *security.AuditLog) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir
	cfg.MaxSteps = 3
	cfg.TimeoutSeconds = 30
	mem, err := memory.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := tools.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	prov := &watcherProvider{reply: reply}
	agent, err := core.NewAgent(cfg, prov, reg, mem)
	if err != nil {
		t.Fatal(err)
	}
	audit, err := security.NewAuditLog(filepath.Join(dir, "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{Config: cfg, Provider: prov, Tools: reg, Memory: mem, Agent: agent, Audit: audit}
	t.Cleanup(func() { _ = a.Close() })
	fake := &watcherFakeTG{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	gw, err := messaging.NewTelegramGateway("123456:AAAAAAAAAAAAAAAAAAAA",
		messaging.WithBaseURL(srv.URL), messaging.WithAllowedChats(77))
	if err != nil {
		t.Fatal(err)
	}
	return a, gw, fake, audit
}

func watcherJob(preset string) tools.CronJob {
	return tools.CronJob{
		ID: "cron_watch1", ChatID: 77, Requester: 77, Expression: "0 */6 * * *",
		Prompt: "watcher", NextRun: "2026-12-13T12:00:00Z",
		Watcher: &tools.WatcherState{
			Preset: preset, Topic: "cricket", QuietStart: "23:00", QuietEnd: "07:00",
			MaxTokensPerDay: 20000, MaxTokensPerRun: 5000,
		},
	}
}

func auditActions(t *testing.T, audit *security.AuditLog) []string {
	t.Helper()
	entries, err := audit.Entries()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Action)
	}
	return out
}

func TestWatcherTurnSendsChangeAndAudits(t *testing.T) {
	a, gw, fake, audit := watcherTestApp(t, "বাংলাদেশ জিতেছে!")
	old := watcherSearch
	watcherSearch = func(ctx context.Context, trusted, trustedProxies []string, query string, count int) (string, error) {
		return "search result: Bangladesh won", nil
	}
	defer func() { watcherSearch = old }()
	reply, err := runWatcherTurn(a, nil, gw, context.Background(), watcherJob("news"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "জিতেছে") || len(fake.sent) != 1 || !strings.Contains(fake.sent[0], "news watcher") {
		t.Fatalf("reply=%q sent=%v", reply, fake.sent)
	}
	actions := strings.Join(auditActions(t, audit), ",")
	if !strings.Contains(actions, "watcher_fetch") || !strings.Contains(actions, "watcher_sent") {
		t.Errorf("audit actions = %s, want fetch+sent", actions)
	}
}

func TestWatcherTurnNoChangeSuppresses(t *testing.T) {
	a, gw, fake, audit := watcherTestApp(t, "NO_CHANGE")
	old := watcherSearch
	watcherSearch = func(ctx context.Context, trusted, trustedProxies []string, query string, count int) (string, error) {
		return "same old result", nil
	}
	defer func() { watcherSearch = old }()
	if _, err := runWatcherTurn(a, nil, gw, context.Background(), watcherJob("news")); err != nil {
		t.Fatal(err)
	}
	if len(fake.sent) != 0 {
		t.Fatalf("sent = %v, want no proactive message on NO_CHANGE", fake.sent)
	}
	if actions := strings.Join(auditActions(t, audit), ","); !strings.Contains(actions, "watcher_suppressed_no_change") {
		t.Errorf("audit actions = %s", actions)
	}
}

func TestWatcherTurnBudgetExhaustedSpendsNothing(t *testing.T) {
	a, gw, fake, audit := watcherTestApp(t, "should not run")
	searchCalls := 0
	old := watcherSearch
	watcherSearch = func(ctx context.Context, trusted, trustedProxies []string, query string, count int) (string, error) {
		searchCalls++
		return "x", nil
	}
	defer func() { watcherSearch = old }()
	job := watcherJob("news")
	job.Watcher.TokensDay = time.Now().UTC().Format("2006-01-02")
	job.Watcher.TokensUsedToday = 20000
	_, err := runWatcherTurn(a, nil, gw, context.Background(), job)
	if !errors.Is(err, tools.ErrBudgetExceeded) {
		t.Fatalf("err = %v, want ErrBudgetExceeded", err)
	}
	if searchCalls != 0 {
		t.Error("budget-exhausted watcher fetched; want no spend at all")
	}
	if len(fake.sent) != 1 || !strings.Contains(fake.sent[0], "paused for today") {
		t.Errorf("sent = %v, want one honest budget notice", fake.sent)
	}
	if actions := strings.Join(auditActions(t, audit), ","); !strings.Contains(actions, "watcher_budget_skip") {
		t.Errorf("audit actions = %s", actions)
	}
}

func TestWatcherTurnFetchFailureHonestAndDeduped(t *testing.T) {
	a, gw, fake, audit := watcherTestApp(t, "should not run")
	old := watcherSearch
	watcherSearch = func(ctx context.Context, trusted, trustedProxies []string, query string, count int) (string, error) {
		return "", errors.New("search backend is blocking automated requests")
	}
	defer func() { watcherSearch = old }()
	job := watcherJob("news")
	if _, err := runWatcherTurn(a, nil, gw, context.Background(), job); err == nil {
		t.Fatal("fetch failure: want error for backoff accounting")
	}
	if len(fake.sent) != 1 || !strings.Contains(fake.sent[0], "could not fetch") {
		t.Fatalf("sent = %v, want one honest failure notice", fake.sent)
	}
	// Second consecutive failure: no second notice (no spam).
	job.ConsecutiveFailures = 1
	if _, err := runWatcherTurn(a, nil, gw, context.Background(), job); err == nil {
		t.Fatal("fetch failure: want error")
	}
	if len(fake.sent) != 1 {
		t.Errorf("sent = %v, want still 1 (failure notices deduped)", fake.sent)
	}
	if actions := strings.Join(auditActions(t, audit), ","); !strings.Contains(actions, "watcher_fetch_failed") {
		t.Errorf("audit actions = %s", actions)
	}
}
