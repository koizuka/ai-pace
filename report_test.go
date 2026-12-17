package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReportJSON(t *testing.T) {
	now := time.Date(2028, 2, 15, 12, 0, 0, 0, time.UTC)
	spent := 4.8
	litellm := &Usage{Primary: &Window{65, 300, now.Add(3 * time.Hour)}, UpdatedAt: now.Add(-time.Minute)}
	litellm.ProviderCost = &struct {
		Used, Limit  float64
		CurrencyCode string
		ResetsAt     time.Time
	}{32.5, 50, "USD", now.Add(3 * time.Hour)}
	entries := []Entry{
		{Provider: "litellm", Usage: litellm},
		{Provider: "codex", Usage: &Usage{Primary: &Window{100, 300, now.Add(time.Hour)}, UpdatedAt: now}},
		{Provider: "copilot", Usage: &Usage{UpdatedAt: now}},
		{Provider: "antigravity"},
	}
	rows := buildRows(entries, Budget{Spent: &spent}, now, history{})
	raw, err := json.Marshal(report(entries, rows, "cache", now))
	if err != nil {
		t.Fatal(err)
	}
	var got jsonReport
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != "cache" || len(got.Providers) != 4 {
		t.Fatalf("%s", raw)
	}
	w := got.Providers[0].Windows[0]
	if w.Title != "Budget" || *w.UsedPercent != 65 || *w.ElapsedPercent != 40 || !*w.AheadOfPace || *w.WaitMinutes != 75 || *w.ResetsInMinutes != 180 || *w.Spent != 32.5 || *w.Limit != 50 || w.Currency != "USD" {
		t.Fatalf("litellm: %s", raw)
	}
	w = got.Providers[1].Windows[0]
	if !w.WaitForReset || w.WaitMinutes != nil || w.ExhaustedAt == nil || !w.ExhaustedAt.Equal(now) || *w.ElapsedPercent != 80 {
		t.Fatalf("codex: %s", raw)
	}
	w = got.Providers[2].Windows[0]
	if w.Title != "Extra (manual)" || w.UsedPercent != nil || *w.Spent != 4.8 || w.Limit != nil {
		t.Fatalf("copilot: %s", raw)
	}
	if p := got.Providers[3]; p.Available || p.UpdatedAt != nil || p.Windows == nil || len(p.Windows) != 0 {
		t.Fatalf("antigravity: %s", raw)
	}
	if strings.Contains(string(raw), "null") {
		t.Fatalf("absent values should be omitted: %s", raw)
	}
}

func TestQuickUsageSkipsRecentRefresh(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "usage.json")
	save(file, []Entry{{Provider: "litellm", Usage: &Usage{}}})
	if err := os.WriteFile(file+".lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	entries, status := quickUsage(d, time.Minute, time.Now())
	if status != "cache" || len(entries) != 1 {
		t.Fatal(status, entries)
	}
	// A stale lock is claimed before the worker starts. The test binary rejects
	// the worker flag and exits, which leaves the cache untouched.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(file+".lock", old, old); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, status = quickUsage(d, time.Minute, now); status != "cache, updating" {
		t.Fatal(status)
	}
	if info, err := os.Stat(file + ".lock"); err != nil || now.Sub(info.ModTime()) >= time.Minute {
		t.Fatal("lock was not claimed", err)
	}
	if _, status = quickUsage(d, time.Minute, now.Add(time.Second)); status != "cache" {
		t.Fatal("second caller started another refresh:", status)
	}
}
