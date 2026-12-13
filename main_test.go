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
