package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/errlog"
)

func TestRunErrorsTailAndFilter(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if err := runErrors(nil, dir, &out); err != nil || !strings.Contains(out.String(), "no errors") {
		t.Fatalf("empty: %v %q", err, out.String())
	}
	l, err := errlog.Open(dir, errlog.Options{DedupeWindow: -1})
	if err != nil {
		t.Fatal(err)
	}
	l.Log("error", "mcp", "server failed to start")
	l.Log("warn", "budget", "fallback used")
	l.Close()
	out.Reset()
	if err := runErrors([]string{"--level", "error"}, dir, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "mcp") || strings.Contains(out.String(), "fallback") {
		t.Fatalf("level filter: %q", out.String())
	}
	if err := runErrors([]string{"--bogus"}, dir, &out); err == nil {
		t.Fatal("unknown flag accepted")
	}
	if err := runErrors([]string{"--tail", "0"}, dir, &out); err == nil {
		t.Fatal("tail 0 accepted")
	}
}
