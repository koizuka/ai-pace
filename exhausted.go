package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type exhaustion struct {
	Reset, At time.Time
	Minutes   int
}
type history map[string]exhaustion

func loadHistory(path string, now time.Time) history {
	h := history{}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			if json.Unmarshal(raw, &h) != nil || h == nil {
				return history{}
			}
		}
	}
	for k, v := range h {
		if !v.Reset.After(now) {
			delete(h, k)
		}
	}
	return h
}

// Return the time the marker should represent and the duration since the window opened.
func (h history) marker(key string, w *Window, now, sample, billed time.Time) (time.Time, string) {
	if w.UsedPercent < 100 {
		delete(h, key)
		return now, ""
	}
	if w.WindowMinutes <= 0 || !w.ResetsAt.After(now) {
		return now, ""
	}
	start := w.ResetsAt.Add(-time.Duration(w.WindowMinutes) * time.Minute)
	if start.After(now) {
		return now, ""
	}
	valid := func(t time.Time) bool { return !t.Before(start) && !t.After(now) }
	at := sample
	if !valid(at) {
		at = now
	}
	if prev, ok := h[key]; ok && prev.Reset.Equal(w.ResetsAt) && prev.Minutes == w.WindowMinutes && valid(prev.At) {
		at = prev.At
	}
	if valid(billed) {
		at = billed
	}
	h[key] = exhaustion{w.ResetsAt, at, w.WindowMinutes}
	d := at.Sub(start)
	var label string
	switch {
	case d >= 24*time.Hour:
		label = fmt.Sprintf("%dd%02dh", int(d.Hours())/24, int(d.Hours())%24)
	case d >= time.Hour:
		label = fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		label = fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		label = "<1m"
	}
	return at, " used up in " + label
}
