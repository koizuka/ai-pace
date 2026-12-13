package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Window struct {
	UsedPercent   float64
	WindowMinutes int
	ResetsAt      time.Time
}
type Usage struct {
	ExtraStart time.Time
	ExtraUSD   *float64
	Details    []struct {
		Rows []struct {
			ID         string
			UsageValue *float64
		}
	} `json:",omitempty"`

	Primary, Secondary, Tertiary *Window
	UpdatedAt                    time.Time
	ExtraRateWindows             []struct {
		Title  string
		Window *Window
	}
	ProviderCost *struct {
		Used, Limit  float64
		CurrencyCode string
		ResetsAt     time.Time
	}
}
type Entry struct {
	Provider string
	Usage    *Usage
}
type Budget struct {
	Month        string
	Spent, Limit *float64
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ai-pace:", err)
		os.Exit(1)
	}
}
func save(path string, v any) {
	b, e := json.Marshal(v)
	check(e)
	writeFile(path, b)
}
func writeFile(path string, b []byte) {
	f, e := os.CreateTemp(filepath.Dir(path), "tmp")
	check(e)
	_, e = f.Write(b)
	check(e)
	check(f.Close())
	check(os.Rename(f.Name(), path))
}
func bar(percent, pace float64, width int, color bool) string {
	hasPace := pace >= 0 && pace <= 1
	if !hasPace {
		width++ // Use the marker column for the bar itself.
	}
	n := int(math.Round(min(100, max(0, percent)) * float64(width) / 100))
	s := strings.Repeat("█", n) + strings.Repeat("░", width-n)
	if hasPace {
		i := int(math.Round(pace * float64(width)))
		r := []rune(s)
		left, right := string(r[:i]), string(r[i:])
		if color {
			c := "32"
			if percent > pace*100 {
				c = "31"
			}
			return "\033[" + c + "m" + left + "\033[0;1;97m┃\033[0m\033[" + c + "m" + right + "\033[0m"
		}
		return left + "┃" + right
	}
	return s
}
func elapsed(now, end time.Time, minutes int) float64 {
	if minutes <= 0 || end.IsZero() {
		return -1
	}
	return 1 - end.Sub(now).Minutes()/float64(minutes)
}
func remaining(d time.Duration) string {
	if d <= 0 {
		return "expired"
	}
	m := int(math.Ceil(d.Minutes()))
	if m >= 1440 {
		return fmt.Sprintf("%dd%02dh", m/1440, m/60%24)
	}
	return fmt.Sprintf("%dh%02dm", m/60, m%60)
}
func month(now time.Time) (time.Time, int) {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	return end, int(end.Sub(start).Minutes())
}
func render(entries []Entry, b Budget, now time.Time, width int, color bool) {
	end, mins := month(now)
	for _, p := range entries {
		name := map[string]string{"codex": "Codex", "claude": "Claude", "antigravity": "Antigravity", "copilot": "Copilot"}[p.Provider]
		if name == "" {
			name = p.Provider
		}
		row := func(title string, w *Window, note string) {
			if w == nil {
				return
			}
			if title == "" {
				title = map[int]string{300: "5h", 10080: "7d"}[w.WindowMinutes]
				if title == "" {
					title = "Quota"
				}
			}
			if note == "" && !w.ResetsAt.IsZero() {
				note = remaining(w.ResetsAt.Sub(now))
			}
			pace := elapsed(now, w.ResetsAt, w.WindowMinutes)
			fmt.Printf("%-11s %-14s %s %4.0f%% %s\n", name, title, bar(w.UsedPercent, pace, width, color), w.UsedPercent, note)
			name = ""
		}
		u := p.Usage
		if u == nil {
			fmt.Printf("%-11s unavailable\n", name)
			continue
		}
		if p.Provider == "copilot" && u.Primary != nil && u.Primary.ResetsAt.Equal(end) {
			u.Primary.WindowMinutes = mins
			row("Monthly", u.Primary, "")
		} else if p.Provider != "antigravity" || len(u.ExtraRateWindows) == 0 {
			row("", u.Primary, "")
			row("", u.Secondary, "")
		}
		row("Third", u.Tertiary, "")
		for _, x := range u.ExtraRateWindows {
			if p.Provider == "antigravity" && strings.HasPrefix(x.Title, "Claude/GPT ") && x.Window != nil && x.Window.UsedPercent == 0 {
				continue
			}
			title := strings.NewReplacer("5-hour", "5h", "weekly", "7d", " only", "").Replace(x.Title)
			row(title, x.Window, "")
		}
		if p.Provider == "copilot" {
			b := b
			label := "Extra (manual)"
			duration := 0
			if u.ExtraUSD != nil && u.Primary != nil && u.Primary.ResetsAt.Equal(end) {
				b.Spent = u.ExtraUSD
				label = "Extra"
				if !u.ExtraStart.Before(end.AddDate(0, -1, 0)) && !u.ExtraStart.After(now) {
					duration = int(math.Ceil(end.Sub(u.ExtraStart).Minutes()))
				}

			}
			if b.Spent != nil && *b.Spent == 0 {
				continue
			}
			if b.Spent != nil && b.Limit != nil && *b.Limit > 0 {
				row(label, &Window{100 * *b.Spent / *b.Limit, duration, end}, fmt.Sprintf("$%.2f/$%.2f", *b.Spent, *b.Limit))
			} else {
				money := func(v *float64) string {
					if v == nil {
						return "?"
					}
					return fmt.Sprintf("$%.2f", *v)
				}
				fmt.Printf("%-11s %-14s %s/%s  (-spent USD -budget USD)\n", name, label, money(b.Spent), money(b.Limit))
			}
		} else if c := u.ProviderCost; c != nil && c.Limit > 0 {
			row("Extra", &Window{100 * c.Used / c.Limit, 0, c.ResetsAt}, fmt.Sprintf("%.2f/%.2f %s", c.Used, c.Limit, c.CurrencyCode))
		}
	}
}
func main() {
	cached := flag.Bool("cached", false, "use saved data without network access")
	refresh := flag.Bool("refresh", false, "fetch CodexBar data now")
	input := flag.String("input", "", "read CodexBar JSON file instead of cache")
	width := flag.Int("width", 22, "bar width (5-80)")
	spent := flag.Float64("spent", -1, "save current UTC month's Copilot extra spend in USD")
	limit := flag.Float64("budget", -1, "save monthly Copilot budget in USD")
	plain := flag.Bool("plain", false, "disable color")
	flag.Parse()
	if flag.NArg() != 0 || *width < 5 || *width > 80 {
		flag.Usage()
		os.Exit(2)
	}
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "spent" || f.Name == "budget" {
			v := *spent
			if f.Name == "budget" {
				v = *limit
			}
			if v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
				check(fmt.Errorf("invalid USD amount"))
			}
		}
	})
	home, e := os.UserHomeDir()
	check(e)
	dir := filepath.Join(home, ".config", "ai-pace")
	check(os.MkdirAll(dir, 0700))
	now := time.Now()
	cfg, b := settings(dir, now, *limit, *spent)
	selected := cfg.Display.Width
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "width" {
			selected = *width
		}
	})
	var raw []byte
	cache := filepath.Join(dir, "usage.json")
	var entries []Entry
	if *input != "" {
		raw, e = os.ReadFile(*input)
		check(e)
		check(json.Unmarshal(raw, &entries))
	} else {
		info, err := os.Stat(cache)
		if !*cached && (err != nil || *refresh || time.Since(info.ModTime()) > 5*time.Minute) {
			fmt.Fprintln(os.Stderr, "Fetching CodexBar usage…")
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
			defer cancel()
			raw, e = exec.CommandContext(ctx, "codexbar", "usage", "--json").Output()
			if json.Unmarshal(raw, &entries) == nil && len(entries) > 0 {
				if e != nil {
					fmt.Fprintln(os.Stderr, "Partial CodexBar result")
				}
				for _, p := range entries {
					if p.Usage == nil {
						continue
					}
					if p.Provider == "copilot" {
						fetchExtra(p.Usage)
					}
					p.Usage.Details = nil
				}
				save(cache, entries)
			} else if err == nil {
				fmt.Fprintln(os.Stderr, "Refresh failed; using stale cache")
			} else {
				check(fmt.Errorf("no CodexBar data (%v)", e))
			}
		}
		raw, e = os.ReadFile(cache)
		check(e)
		check(json.Unmarshal(raw, &entries))
	}
	if ids := cfg.Display.Providers; len(ids) > 0 {
		entries = slices.DeleteFunc(entries, func(p Entry) bool { return !slices.Contains(ids, p.Provider) })
	}
	if len(entries) == 0 {
		check(fmt.Errorf("no enabled providers"))
	}
	now = time.Now()
	var oldest time.Time
	for _, p := range entries {
		if p.Usage != nil && (oldest.IsZero() || p.Usage.UpdatedAt.Before(oldest)) {
			oldest = p.Usage.UpdatedAt
		}
	}
	if !oldest.IsZero() {
		fmt.Printf("AI usage   oldest sample %s   ┃ elapsed   %% used\n", oldest.Local().Format("01/02 15:04"))
	}
	st, _ := os.Stdout.Stat()
	render(entries, b, now, selected, !*plain && os.Getenv("NO_COLOR") == "" && st.Mode()&os.ModeCharDevice != 0)
}
