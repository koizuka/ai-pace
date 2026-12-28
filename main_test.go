package main

import (
	"strings"
	"testing"
	"time"
)

func TestBudget(t *testing.T) {
	now := time.Date(2028, 2, 15, 12, 0, 0, 0, time.UTC)
	end, m := month(now)
	p := elapsed(now, end, m)
	if p != .5 || m != 29*1440 {
		t.Fatal(p, m)
	}
	for _, limit := range []float64{50, 80, 100} {
		s := bar(4000/limit, p, 20, false)
		if []rune(s)[10] != '┃' || strings.Count(s, "█") != int(800/limit) {
			t.Fatal(s)
		}
	}
}
func TestEdges(t *testing.T) {
	if bar(150, 1, 5, false) != "█████┃" || bar(0, 0, 5, false) != "┃░░░░░" || strings.Contains(bar(30, -1, 5, false), "┃") {
		t.Fatal("edge")
	}
}

func TestThinBar(t *testing.T) {
	if got := drawBar(40, .6, 5, false, false, true); got != "━━┄┃┄┄" {
		t.Fatal(got)
	}
	for minutes, want := range map[int]bool{0: false, 300: true, 1440: false, 10080: false} {
		if got := shortWindow(&Window{WindowMinutes: minutes}); got != want {
			t.Errorf("%d minutes: got %v", minutes, got)
		}
	}
}

func TestBarWithoutPace(t *testing.T) {
	for _, color := range []bool{false, true} {
		for percent, want := range map[float64]string{0: "░░░░░░", 50: "███░░░", 100: "██████"} {
			if got := bar(percent, -1, 5, color); got != want {
				t.Errorf("%v%%: got %q, want %q", percent, got, want)
			}
		}
	}
}

func TestCopilotLegacy(t *testing.T) {
	credits, count, token := 377.0, 77.0, false
	q := quota{Credits: &credits, Count: &count, TokenBilling: &token}
	if got := q.dollars(377); got == nil || *got != 3.08 {
		t.Fatal(got)
	}
	if q.dollars(378) != nil {
		t.Fatal("mismatch")
	}
	token = true
	if q.dollars(377) != nil {
		t.Fatal("token billing")
	}
	q.TokenBilling = nil
	if q.dollars(377) != nil {
		t.Fatal("unknown billing")
	}
}

func TestPauseHint(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		used float64
		left time.Duration
		want string
	}{
		{65, 3 * time.Hour, "  wait 75m"},
		{65, 3*time.Hour + time.Second, "  wait 76m"},
		{40, 3 * time.Hour, ""},
		{39, 3 * time.Hour, ""},
		{40.1, 3 * time.Hour, "  wait 1m"},
		{90, 3 * time.Hour, "  wait 2h30m"},
		{100, 3 * time.Hour, "  wait reset"},
		{110, 3 * time.Hour, "  wait reset"},
		{70, 6 * time.Hour, ""},
		{85, -time.Hour, ""},
	} {
		w := Window{tc.used, 300, now.Add(tc.left)}
		if got := pauseHint(&w, now, elapsed(now, w.ResetsAt, w.WindowMinutes)); got != tc.want {
			t.Errorf("%+v got %q", tc, got)
		}
	}
}

func TestAntigravityRows(t *testing.T) {
	input := []namedWindow{{Title: "Gemini weekly"}, {Title: "Claude/GPT 7d"}, {Title: "Gemini 5h"}, {Title: "Claude/GPT 5-hour"}, {Title: "Other weekly"}}
	got := antigravityRows(input)
	want := []string{"Gemini 5h", "Gemini weekly", "Claude/GPT 5-hour", "Claude/GPT 7d", "Other weekly"}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i, title := range want {
		if got[i].Title != title {
			t.Fatalf("row %d: got %s, want %s", i, got[i].Title, title)
		}
	}
	if input[0].Title != "Gemini weekly" {
		t.Fatal("mutated cached order")
	}
}

func TestSampleTimes(t *testing.T) {
	now := time.Date(2026, 12, 19, 0, 1, 0, 0, time.FixedZone("JST", 9*3600))
	entries := []Entry{{}, {Usage: &Usage{}}}
	if got := sampleTimes(entries, "file", now); got != "" {
		t.Fatal(got)
	}
	entries = append(entries, Entry{Usage: &Usage{UpdatedAt: now.Add(-2 * time.Minute).UTC()}})
	if got := sampleTimes(entries, "cache", now); got != " · latest 2026-12-18 23:59:00 · oldest 2m0s ago" {
		t.Fatal(got)
	}
	entries = append(entries, Entry{Usage: &Usage{UpdatedAt: now.Add(-time.Second).UTC()}}, Entry{Usage: &Usage{}})
	if got := sampleTimes(entries, "cache, updating", now); got != " · latest 2026-12-19 00:00:59 (1s ago) · oldest 2m0s ago" {
		t.Fatal(got)
	}
}
