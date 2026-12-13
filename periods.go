package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Keep the last known deadline per window independently of partial usage snapshots.
type periods struct {
	Account, Plan string
	Windows       map[string]Window
}

func (p *periods) observe(entries []Entry, now time.Time) {
	u := singleClaude(entries)
	if u == nil {
		return
	}
	if p.Windows == nil {
		p.Windows = make(map[string]Window)
	}
	for k, w := range p.Windows {
		if !w.ResetsAt.After(now) {
			delete(p.Windows, k)
		}
	}
	track := func(key string, w *Window) {
		if w == nil {
			return
		}
		prior, ok := p.Windows[key]
		delete(p.Windows, key)
		if w.ResetsAt.IsZero() && ok {
			// Different CodexBar sources can disagree by one percentage point.
			if prior.UsedPercent-w.UsedPercent > 1 {
				return
			}
			if w.WindowMinutes == 0 {
				w.WindowMinutes = prior.WindowMinutes
			}
			if w.WindowMinutes != prior.WindowMinutes || prior.ResetsAt.Sub(now).Minutes() > float64(w.WindowMinutes) {
				return
			}
			w.ResetsAt = prior.ResetsAt
		}
		if !w.ResetsAt.After(now) || w.WindowMinutes <= 0 {
			return
		}
		p.Windows[key] = *w
	}
	track("primary", u.Primary)
	track("secondary", u.Secondary)
	track("tertiary", u.Tertiary)
	for _, x := range u.ExtraRateWindows {
		if x.Title != "" {
			track("extra:"+x.Title, x.Window)
		}
	}
}

// Only fingerprints of available identity fields are written to disk.
func (p *periods) identify(data []byte) {
	var rows []struct {
		Provider string
		Usage    struct {
			AccountEmail, LoginMethod string
			Identity                  struct{ AccountEmail, LoginMethod string }
		}
	}
	if json.Unmarshal(data, &rows) != nil {
		return
	}
	for _, r := range rows {
		if r.Provider != "claude" {
			continue
		}
		record := func(saved *string, values ...string) {
			for _, v := range values {
				v = strings.ToLower(strings.TrimSpace(v))
				if v == "" {
					continue
				}
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(v)))
				if *saved != "" && *saved != hash {
					p.Windows = nil
				}
				*saved = hash
				break
			}
		}
		record(&p.Account, r.Usage.AccountEmail, r.Usage.Identity.AccountEmail)
		record(&p.Plan, r.Usage.LoginMethod, r.Usage.Identity.LoginMethod)
	}
}

func updateClaudePeriods(file string, entries []Entry, data []byte, now time.Time) {
	if singleClaude(entries) == nil {
		return
	}
	path := filepath.Join(filepath.Dir(file), "claude-periods.json")
	var p periods
	if raw, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(raw, &p) != nil {
			p = periods{}
		}
	} else if os.IsNotExist(err) {
		if old, e := readUsage(file); e == nil {
			p.observe(old, now)
		}
	}
	p.identify(data)
	p.observe(entries, now)
	save(path, p)
}
