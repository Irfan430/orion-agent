package main

// Per-chat isolation S3 (F-08): notice dedup day is the budget
// zone day, not the UTC day.

import (
	"testing"
	"time"

	"github.com/irfan/orion/internal/tools"
)

func TestBudgetNoticeDedupAcrossSGTMidnight(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	job := func(lastRun string) tools.CronJob {
		return tools.CronJob{
			ID:         "job1",
			LastResult: "budget-exceeded: daily token budget reached; next run 2026-12-18T00:00:00+08:00 (Asia/Singapore)",
			LastRun:    lastRun,
		}
	}
	// Notice sent 23:59 SGT Dec 17; firing 00:01 SGT Dec 18 is the
	// same UTC day but a new budget day: NOT deduped.
	if budgetNoticeAlreadySentToday(job("2026-12-17T23:59:00+08:00"),
		time.Date(2026, 12, 18, 0, 1, 0, 0, sgt), sgt) {
		t.Error("across SGT midnight: want not deduped (new budget day)")
	}
	// A second firing later that SGT day IS deduped.
	if !budgetNoticeAlreadySentToday(job("2026-12-18T00:01:00+08:00"),
		time.Date(2026, 12, 18, 9, 0, 0, 0, sgt), sgt) {
		t.Error("same SGT day: want deduped")
	}
	// 08:00 SGT (UTC midnight) inside one SGT day does not re-arm.
	if !budgetNoticeAlreadySentToday(job("2026-12-18T07:59:00+08:00"),
		time.Date(2026, 12, 18, 8, 1, 0, 0, sgt), sgt) {
		t.Error("across UTC midnight inside one SGT day: want still deduped")
	}
	// Nil loc is legacy UTC-day dedup.
	if !budgetNoticeAlreadySentToday(job("2026-12-17T09:00:00Z"),
		time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC), nil) {
		t.Error("nil loc same UTC day: want deduped")
	}
}
