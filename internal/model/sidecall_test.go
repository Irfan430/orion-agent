// M-H5: bounded confidence-gated escalation for mechanical
// side calls. One cheap attempt, at most one escalation to the
// main model, usage from every attempt accounted.
package model

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type sideFake struct {
	name  string
	model string
	calls int
	reply string
	usage Usage
	err   error
}

func (f *sideFake) Name() string      { return f.name }
func (f *sideFake) ModelName() string { return f.model }
func (f *sideFake) Chat(_ context.Context, _ ChatRequest) (*ChatResponse, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &ChatResponse{Message: Message{Role: "assistant", Content: f.reply}, Usage: f.usage}, nil
}
func (f *sideFake) Stream(ctx context.Context, req ChatRequest, _ func(string) error) (*ChatResponse, error) {
	return f.Chat(ctx, req)
}

func TestRunSideCallEscalation(t *testing.T) {
	req := ChatRequest{Messages: []Message{{Role: "user", Content: "hi"}}}
	valid := func(c string) error {
		if !strings.HasPrefix(c, "OK") {
			return errors.New("low confidence")
		}
		return nil
	}
	u := func(n int) Usage { return Usage{PromptTokens: n, CompletionTokens: 1, TotalTokens: n + 1} }

	t.Run("cheap valid: no escalation", func(t *testing.T) {
		cheap := &sideFake{name: "cheap", model: "c", reply: "OK yes", usage: u(10)}
		main := &sideFake{name: "main", model: "m", reply: "OK main", usage: u(100)}
		res, err := RunSideCall(context.Background(), cheap, main, req, valid)
		if err != nil || res.Escalated || res.Attempts != 1 || main.calls != 0 {
			t.Fatalf("res=%+v err=%v main.calls=%d", res, err, main.calls)
		}
		if res.Response.Message.Content != "OK yes" || res.Usage.TotalTokens != 11 {
			t.Errorf("res = %+v", res)
		}
	})

	t.Run("cheap invalid: one escalation, usage summed", func(t *testing.T) {
		cheap := &sideFake{name: "cheap", model: "c", reply: "garbage", usage: u(10)}
		main := &sideFake{name: "main", model: "m", reply: "OK main", usage: u(100)}
		res, err := RunSideCall(context.Background(), cheap, main, req, valid)
		if err != nil || !res.Escalated || res.Attempts != 2 || cheap.calls != 1 || main.calls != 1 {
			t.Fatalf("res=%+v err=%v calls=%d/%d", res, err, cheap.calls, main.calls)
		}
		if res.Response.Message.Content != "OK main" || res.Usage.TotalTokens != 112 {
			t.Errorf("res = %+v usage=%+v", res, res.Usage)
		}
		if res.PrimaryErr == nil {
			t.Errorf("PrimaryErr = nil, want the cheap-tier failure recorded")
		}
	})

	t.Run("cheap provider error escalates; main result not re-validated", func(t *testing.T) {
		cheap := &sideFake{name: "cheap", model: "c", err: errors.New("boom")}
		main := &sideFake{name: "main", model: "m", reply: "prose the validator would reject", usage: u(5)}
		res, err := RunSideCall(context.Background(), cheap, main, req, valid)
		if err != nil || !res.Escalated || res.Response.Message.Content != main.reply {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})

	t.Run("no escalation provider: invalid is an error with usage", func(t *testing.T) {
		cheap := &sideFake{name: "cheap", model: "c", reply: "garbage", usage: u(10)}
		res, err := RunSideCall(context.Background(), cheap, nil, req, valid)
		if err == nil || res.Attempts != 1 || res.Usage.TotalTokens != 11 {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})

	t.Run("both fail: bounded at two attempts, cheap usage kept", func(t *testing.T) {
		cheap := &sideFake{name: "cheap", model: "c", reply: "garbage", usage: u(10)}
		main := &sideFake{name: "main", model: "m", err: errors.New("main down")}
		res, err := RunSideCall(context.Background(), cheap, main, req, valid)
		if err == nil || res.Attempts != 2 || res.Usage.TotalTokens != 11 {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})

	t.Run("cancelled context never escalates", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		cheap := &sideFake{name: "cheap", model: "c", err: context.Canceled}
		main := &sideFake{name: "main", model: "m", reply: "OK"}
		res, err := RunSideCall(ctx, cheap, main, req, valid)
		if err == nil || main.calls != 0 || res.Attempts != 1 {
			t.Fatalf("res=%+v err=%v main.calls=%d", res, err, main.calls)
		}
	})

	t.Run("nil validator: single call exactly as before", func(t *testing.T) {
		main := &sideFake{name: "main", model: "m", reply: "anything", usage: u(3)}
		res, err := RunSideCall(context.Background(), main, nil, req, nil)
		if err != nil || res.Attempts != 1 || res.Response.Message.Content != "anything" {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})
}
