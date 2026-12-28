package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFrozenMarker(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end, minutes := month(start)
	w := &Window{100, minutes, end}
	sample := start.Add(10 * 24 * time.Hour)
	now := sample.Add(time.Hour)
	h := history{}
	key := "copilot/primary"
	zero := time.Time{}
	at, _ := h.marker(key, w, now, sample, zero)
	if !at.Equal(sample) {
		t.Fatal(at)
	}
	file := filepath.Join(t.TempDir(), "history.json")
	save(file, h)
	h = loadHistory(file, now)
	at, _ = h.marker(key, w, now, now, zero)
	if !at.Equal(sample) {
		t.Fatal("moved", at)
	}
	billed := start.Add(8 * 24 * time.Hour)
	at, hint := h.marker(key, w, now, now, billed)
	if !at.Equal(billed) || !strings.Contains(hint, "used up in 8d00h") {
		t.Fatal(at, hint)
	}
	if !strings.Contains(drawBar(100, .25, 22, true, true, false), "93m┃") {
		t.Fatal("missing yellow")
	}
	w.UsedPercent = 1
	at, hint = h.marker(key, w, now, now, zero)
	if !at.Equal(now) || hint != "" || len(h) != 0 {
		t.Fatal("not reset")
	}
	w.UsedPercent = 100
	h.marker(key, w, now, now, zero)
	w.ResetsAt = end.AddDate(0, 1, 0)
	at, _ = h.marker(key, w, end.Add(time.Hour), end.Add(time.Hour), billed)
	if !at.Equal(end.Add(time.Hour)) {
		t.Fatal("carried into next period")
	}
}
