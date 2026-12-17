package main

import (
	"math"
	"time"
)

// The JSON report is a stable interface for scripts. Add fields; do not rename them.
type jsonReport struct {
	Status      string         `json:"status"`
	GeneratedAt time.Time      `json:"generated_at"`
	Providers   []jsonProvider `json:"providers"`
}
type jsonProvider struct {
	Provider  string       `json:"provider"`
	Name      string       `json:"name"`
	Available bool         `json:"available"`
	UpdatedAt *time.Time   `json:"updated_at,omitempty"`
	Windows   []jsonWindow `json:"windows"`
}
type jsonWindow struct {
	Balance         *float64   `json:"balance,omitempty"`
	CreditExpiry    string     `json:"credit_expiry,omitempty"`
	Title           string     `json:"title"`
	UsedPercent     *float64   `json:"used_percent,omitempty"`
	WindowMinutes   int        `json:"window_minutes,omitempty"`
	ResetsAt        *time.Time `json:"resets_at,omitempty"`
	ResetsInMinutes *int       `json:"resets_in_minutes,omitempty"`
	ElapsedPercent  *float64   `json:"elapsed_percent,omitempty"`
	AheadOfPace     *bool      `json:"ahead_of_pace,omitempty"`
	WaitMinutes     *int       `json:"wait_minutes,omitempty"`
	WaitForReset    bool       `json:"wait_for_reset,omitempty"`
	ExhaustedAt     *time.Time `json:"exhausted_at,omitempty"`
	Spent           *float64   `json:"spent,omitempty"`
	Limit           *float64   `json:"limit,omitempty"`
	Currency        string     `json:"currency,omitempty"`
}

func report(entries []Entry, rows []quotaRow, status string, now time.Time) jsonReport {
	out := jsonReport{Status: status, GeneratedAt: now.UTC().Truncate(time.Second), Providers: []jsonProvider{}}
	for i, e := range entries {
		p := jsonProvider{Provider: e.Provider, Name: displayName(e.Provider), Available: e.Usage != nil, Windows: []jsonWindow{}}
		if e.Usage != nil && !e.Usage.UpdatedAt.IsZero() {
			p.UpdatedAt = utc(e.Usage.UpdatedAt)
		}
		for _, r := range rows {
			if r.Entry == i && (r.Window != nil || r.Money != nil) {
				p.Windows = append(p.Windows, windowJSON(r, now))
			}
		}
		out.Providers = append(out.Providers, p)
	}
	return out
}

func windowJSON(r quotaRow, now time.Time) jsonWindow {
	j := jsonWindow{Title: r.Title, Balance: r.Balance, CreditExpiry: r.CreditExpiry}
	if m := r.Money; m != nil {
		j.Spent, j.Limit, j.Currency = m.Spent, m.Limit, m.Currency
	}
	w := r.Window
	if w == nil {
		return j
	}
	j.UsedPercent = round(w.UsedPercent)
	j.WindowMinutes = w.WindowMinutes
	if !w.ResetsAt.IsZero() {
		j.ResetsAt = utc(w.ResetsAt)
		minutes := max(0, int(math.Ceil(w.ResetsAt.Sub(now).Minutes())))
		j.ResetsInMinutes = &minutes
	}
	// Report the current elapsed share even when the text marker is frozen at exhaustion.
	if pace := elapsed(now, w.ResetsAt, w.WindowMinutes); pace >= 0 && pace <= 1 {
		j.ElapsedPercent = round(100 * pace)
		ahead := w.UsedPercent > 100*pace
		j.AheadOfPace = &ahead
		if minutes, ok := pauseWait(w, now, pace); ok {
			if minutes < 0 {
				j.WaitForReset = true
			} else {
				j.WaitMinutes = &minutes
			}
		}
	}
	if r.Frozen {
		j.ExhaustedAt = utc(r.ExhaustedAt)
	}
	return j
}

func round(v float64) *float64 {
	v = math.Round(v*10) / 10
	return &v
}

func utc(t time.Time) *time.Time {
	t = t.UTC().Truncate(time.Second)
	return &t
}
