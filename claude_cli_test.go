package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClaudeCLIWindows(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	raw := []byte(`{"local_command":"usage","result":"Current session: 0% used · 1h of 5h · resets Jan 1, 12:30am (UTC)\r\nCurrent week (all models): 12% used · day 6 of 7 · resets Jan 2, 3pm (UTC)\nCurrent week (Fable): 42% used · resets Jan 2, 3pm (UTC)\nCurrent week (Other): 101% used\nWhat's contributing to your usage?\nCurrent week (Fake): 5% used"}`)
	u := parseClaudeCLI(raw, now)
	if u == nil || u.Primary == nil || u.Secondary == nil || u.Primary.UsedPercent != 0 || u.Primary.ResetsAt.Sub(now) != 90*time.Minute || u.Secondary.UsedPercent != 12 || len(u.ExtraRateWindows) != 1 {
		t.Fatal(u)
	}
	x := u.ExtraRateWindows[0]
	if x.Title != "Fable 7d" || x.Window.UsedPercent != 42 || x.Window.WindowMinutes != 10080 || x.Window.ResetsAt.Sub(now) != 40*time.Hour {
		t.Fatal(x)
	}
	for _, bad := range []string{"{}", `{"result":"Current session: 50% used"}`, `{"local_command":"usage","is_error":true,"result":"Current session: 50% used"}`} {
		if parseClaudeCLI([]byte(bad), now) != nil {
			t.Fatal(bad)
		}
	}
}

func TestClaudeCLIFallback(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d)
	t.Setenv("USERPROFILE", d)
	if err := captureClaude(d, strings.NewReader(`{"rate_limits":{"five_hour":{"used_percentage":5}}}`)); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(d, "claude-status.json"))
	if err != nil {
		t.Fatal(err)
	}
	entries, _, err := sources(context.Background(), d, []string{"claude-cli"})
	if err != nil || len(entries) != 1 || entries[0].Provider != "claude" || entries[0].Usage.Primary.UsedPercent != 5 {
		t.Fatal(entries, err)
	}
	after, _ := os.ReadFile(filepath.Join(d, "claude-status.json"))
	if string(before) != string(after) {
		t.Fatal("overwrote status line snapshot")
	}
	if _, _, err := sources(context.Background(), d, []string{"claude", "claude-cli"}); err == nil {
		t.Fatal("duplicate provider")
	}
}

func TestClaudeCLIMacOSResetTimes(t *testing.T) {
	now := time.Date(2026, 12, 14, 14, 30, 0, 0, time.UTC)
	raw := []byte(`{"local_command":"usage","result":"Current session: 0% used · 2h of 5h · resets Dec 14 at 5:30pm (UTC)\nCurrent week (all models): 14% used · resets Dec 15 at 3pm (UTC)\nCurrent week (Fable): 23% used · resets Dec 15 at 3pm (UTC)"}`)
	u := parseClaudeCLI(raw, now)
	if u == nil || u.Primary == nil || u.Secondary == nil || len(u.ExtraRateWindows) != 1 {
		t.Fatalf("missing windows: %+v", u)
	}
	if got := u.Primary.ResetsAt; !got.Equal(now.Add(3 * time.Hour)) {
		t.Errorf("session reset: %v", got)
	}
	want := time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)
	for _, w := range []*Window{u.Secondary, u.ExtraRateWindows[0].Window} {
		if !w.ResetsAt.Equal(want) {
			t.Errorf("weekly reset: got %v, want %v", w.ResetsAt, want)
		}
	}
}
