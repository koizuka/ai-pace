package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"time"

	"golang.org/x/term"
)

type Window struct {
	UsedPercent   float64
	WindowMinutes int
	ResetsAt      time.Time
}
type providerCost struct {
	Used, Limit  float64
	CurrencyCode string
	ResetsAt     time.Time
	Balance      *float64 `json:",omitempty"`
	CreditExpiry string   `json:",omitempty"`
}
type Usage struct {
	ExtraStart time.Time
	ExtraUSD   *float64
	Details    []struct {
		Rows []struct {
			ID         string
			UsageValue *float64
			Label      string
			Value      json.RawMessage
		}
	} `json:",omitempty"`

	Primary, Secondary, Tertiary *Window
	UpdatedAt                    time.Time
	ExtraRateWindows             []namedWindow
	ProviderCost                 *providerCost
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
	return drawBar(percent, pace, width, color, false, false)
}

// Short windows (5h) get a thin line and longer ones a solid block, so the two
// are distinguishable at a glance even without color, which already means pace.
func shortWindow(w *Window) bool {
	return w.WindowMinutes > 0 && w.WindowMinutes < 1440
}
func drawBar(percent, pace float64, width int, color, frozen, thin bool) string {
	used, unused := "█", "░"
	if thin {
		used, unused = "━", "┄"
	}
	hasPace := pace >= 0 && pace <= 1
	if !hasPace {
		width++ // Use the marker column for the bar itself.
	}
	n := int(math.Round(min(100, max(0, percent)) * float64(width) / 100))
	s := strings.Repeat(used, n) + strings.Repeat(unused, width-n)
	if hasPace {
		i := int(math.Round(pace * float64(width)))
		r := []rune(s)
		left, right := string(r[:i]), string(r[i:])
		if color {
			c := "32"
			if percent > pace*100 {
				c = "31"
			}
			marker := "97"
			if frozen {
				marker = "93"
			}
			return "\033[" + c + "m" + left + "\033[0;1;" + marker + "m┃\033[0m\033[" + c + "m" + right + "\033[0m"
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

// Return the minutes to pause until usage is back on pace, or -1 when only a reset helps.
func pauseWait(w *Window, now time.Time, pace float64) (int, bool) {
	if pace < 0 || pace > 1 || w.UsedPercent <= pace*100 {
		return 0, false
	}
	if w.UsedPercent >= 100 {
		return -1, true
	}
	// Work backwards from reset to avoid rounding the elapsed fraction twice.
	duration := time.Duration(w.WindowMinutes) * time.Minute
	unused := time.Duration(math.Round(float64(duration) * (100 - w.UsedPercent) / 100))
	delay := w.ResetsAt.Sub(now) - unused
	if delay <= 0 {
		return 0, false
	}
	return int(math.Ceil(delay.Minutes())), true
}
func pauseHint(w *Window, now time.Time, pace float64) string {
	minutes, ok := pauseWait(w, now, pace)
	if !ok {
		return ""
	}
	if minutes < 0 {
		return "  wait reset"
	}
	if minutes < 120 {
		return fmt.Sprintf("  wait %dm", minutes)
	}
	return fmt.Sprintf("  wait %dh%02dm", minutes/60, minutes%60)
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

// A displayed quota row. Window is nil for an unavailable provider and for an
// incomplete manual budget, which has Money but no percentage.
type quotaRow struct {
	Entry        int
	Provider     string
	Name, Title  string
	Window       *Window
	Note         string
	Pace         float64 // Marker position as an elapsed fraction, or -1.
	Frozen       bool
	ExhaustedAt  time.Time
	Hint         string
	Money        *money
	Balance      *float64
	CreditExpiry string
}
type money struct {
	Spent, Limit *float64
	Currency     string
}

func displayName(provider string) string {
	name := map[string]string{"codex": "Codex", "claude": "Claude", "antigravity": "Antigravity", "copilot": "Copilot", "litellm": "LiteLLM", "typesafe": "Jev"}[provider]
	if name == "" {
		return provider
	}
	return name
}

func render(rows []quotaRow, width int, color bool) {
	for i, r := range rows {
		name := r.Name
		if i > 0 && rows[i-1].Entry == r.Entry {
			name = ""
		}
		switch {
		case r.Window != nil:
			fmt.Printf("%-11s %-14s %s %4.0f%% %s\n", name, r.Title, drawBar(r.Window.UsedPercent, r.Pace, width, color, r.Frozen, shortWindow(r.Window)), r.Window.UsedPercent, r.Note+r.Hint)
		case r.Balance != nil:
			fmt.Printf("%-11s %-14s %s\n", name, r.Title, r.Note)
		case r.Money != nil:
			amount := func(v *float64) string {
				if v == nil {
					return "?"
				}
				return fmt.Sprintf("$%.2f", *v)
			}
			fmt.Printf("%-11s %-14s %s/%s  (-spent USD -budget USD)\n", name, r.Title, amount(r.Money.Spent), amount(r.Money.Limit))
		default:
			fmt.Printf("%-11s unavailable\n", name)
		}
	}
}

// Build the displayed rows. Updates exhaustion history as a side effect.
func buildRows(entries []Entry, b Budget, now time.Time, h history) []quotaRow {
	end, mins := month(now)
	var rows []quotaRow
	for entry, p := range entries {
		name := displayName(p.Provider)
		add := func(title string, w *Window, note string, m *money) {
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
			key := p.Provider + "/" + title
			var billed time.Time
			switch w {
			case p.Usage.Primary:
				key = p.Provider + "/primary"
				if p.Provider == "copilot" && title == "Monthly" {
					billed = p.Usage.ExtraStart
				}
			case p.Usage.Secondary:
				key = p.Provider + "/secondary"
			case p.Usage.Tertiary:
				key = p.Provider + "/tertiary"
			}
			at, hint := h.marker(key, w, now, p.Usage.UpdatedAt, billed)
			pace := elapsed(at, w.ResetsAt, w.WindowMinutes)
			r := quotaRow{Entry: entry, Provider: p.Provider, Name: name, Title: title, Window: w, Note: note, Pace: pace, Frozen: hint != "", Hint: hint, Money: m}
			if r.Frozen {
				r.ExhaustedAt = at
			} else {
				r.Hint = pauseHint(w, now, pace)
			}
			rows = append(rows, r)
		}
		row := func(title string, w *Window, note string) { add(title, w, note, nil) }
		u := p.Usage
		if u == nil {
			rows = append(rows, quotaRow{Entry: entry, Provider: p.Provider, Name: name, Pace: -1})
			continue
		}
		if p.Provider == "typesafe" {
			rows = append(rows, typeSafeRow(entry, u))
			continue
		}
		if p.Provider == "litellm" {
			note := ""
			if c := u.ProviderCost; c != nil {
				note = strings.TrimSuffix(fmt.Sprintf("$%.2f/$%.2f", c.Used, c.Limit), ".00")
				if !c.ResetsAt.IsZero() {
					note += " " + remaining(c.ResetsAt.Sub(now))
				}
			}
			title := "Budget"
			if u.Primary != nil && u.Primary.WindowMinutes == 1440 {
				title = "Daily"
			}
			var m *money
			if c := u.ProviderCost; c != nil {
				m = &money{&c.Used, &c.Limit, c.CurrencyCode}
			}
			add(title, u.Primary, note, m)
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
		windows := u.ExtraRateWindows
		if p.Provider == "antigravity" {
			windows = antigravityRows(windows)
		}
		for _, x := range windows {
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
			m := &money{b.Spent, b.Limit, "USD"}
			if b.Spent != nil && b.Limit != nil && *b.Limit > 0 {
				add(label, &Window{100 * *b.Spent / *b.Limit, duration, end}, strings.TrimSuffix(fmt.Sprintf("$%.2f/$%.2f", *b.Spent, *b.Limit), ".00"), m)
			} else {
				rows = append(rows, quotaRow{Entry: entry, Provider: p.Provider, Name: name, Title: label, Pace: -1, Money: m})
			}
		} else if c := u.ProviderCost; c != nil && c.Limit > 0 {
			add("Extra", &Window{100 * c.Used / c.Limit, 0, c.ResetsAt}, fmt.Sprintf("%.2f/%.2f %s", c.Used, c.Limit, c.CurrencyCode), &money{&c.Used, &c.Limit, c.CurrencyCode})
		}
	}
	return rows
}

// A hidden Windows worker cannot write directly to the parent console.
// Return data over pipes and let the parent handle terminal output and color.
func singleSource(dir, name string, foreground bool) ([]Entry, error) {
	if foreground {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
		defer cancel()
		entries, _, err := sources(ctx, dir, []string{name})
		return entries, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "--collect-source", name)
	cmd.SysProcAttr = workerAttrs()
	raw, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, errors.New(strings.TrimPrefix(strings.TrimSpace(string(exit.Stderr)), "ai-pace: "))
		}
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("invalid source worker output: %w", err)
	}
	return entries, nil
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--collect-source" {
		home, err := os.UserHomeDir()
		check(err)
		entries, err := singleSource(filepath.Join(home, ".config", "ai-pace"), os.Args[2], true)
		check(err)
		check(json.NewEncoder(os.Stdout).Encode(entries))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "setup" {
		preview := len(os.Args) == 3 && os.Args[2] == "--check"
		if !preview && len(os.Args) != 2 {
			check(errors.New("usage: ai-pace setup [--check]"))
		}
		home, err := os.UserHomeDir()
		check(err)
		dir := filepath.Join(home, ".config", "ai-pace")
		if !preview {
			check(os.MkdirAll(dir, 0700))
		}
		_, err = setupSources(dir, os.Stdin, os.Stdout, preview)
		check(err)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "update" {
		check(runUpdate(os.Args[2:]))
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--update-cache-only" {
		home, err := os.UserHomeDir()
		check(err)
		err = update(filepath.Join(home, ".config", "ai-pace", "usage.json"), false)
		if errors.Is(err, lockBusy) {
			os.Exit(3)
		}
		check(err)
		return
	}
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: ai-pace [flags] | setup [--check] | update [--check] [--pr NUMBER]")
		flag.PrintDefaults()
	}
	capture := flag.Bool("capture-claude", false, "save Claude Code status line quota fields from stdin")
	source := flag.String("source", "", "fetch one source without changing usage history or cache")
	cached := flag.Bool("cached", false, "use saved data without network access")
	refresh := flag.Bool("refresh", false, "fetch usage now")
	input := flag.String("input", "", "read CodexBar JSON file instead of cache")
	width := flag.Int("width", 22, "bar width (5-80)")
	spent := flag.Float64("spent", -1, "save current UTC month's Copilot extra spend in USD")
	limit := flag.Float64("budget", -1, "save monthly Copilot budget in USD")
	plain := flag.Bool("plain", false, "disable color")
	asJSON := flag.Bool("json", false, "print usage as JSON instead of a table")
	maxAge := flag.Duration("max-age", 0, "print saved data at once; refresh in the background if the last refresh started longer ago than this (e.g. 60s)")
	only := flag.String("providers", "", "comma-separated providers to show, overriding display.providers (e.g. litellm)")
	flag.Parse()
	if *source != "" && (*cached || *input != "" || *capture || *spent != -1 || *limit != -1 || *maxAge != 0 || *only != "") {
		check(errors.New("-source cannot be combined with -cached, -input, -capture-claude, -spent, -budget, -max-age or -providers"))
	}
	if *maxAge < 0 || *maxAge > 0 && (*cached || *refresh || *input != "") {
		check(errors.New("-max-age must be positive and cannot be combined with -cached, -refresh or -input"))
	}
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
	if *capture {
		check(captureClaude(dir, os.Stdin))
		return
	}
	_, statErr := os.Stat(filepath.Join(dir, "config.toml"))
	if os.IsNotExist(statErr) && *source == "" && *input == "" && !*cached && *limit < 0 && *spent < 0 {
		interactive := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
		if interactive || needsSetup(Config{}, runtime.GOOS) {
			saved, err := setupSources(dir, os.Stdin, os.Stderr, !interactive)
			check(err)
			if !saved {
				if interactive {
					return
				}
				os.Exit(1)
			}
		}
	}
	cfg, b := settings(dir, now, *limit, *spent)
	if *input == "" && *source == "" && needsSetup(cfg, runtime.GOOS) {
		if _, e := readUsage(filepath.Join(dir, "usage.json")); e != nil {
			fmt.Fprintln(os.Stderr, setupGuide(dir, runtime.GOOS))
			os.Exit(1)
		}
		if !*cached {
			fmt.Fprintln(os.Stderr, setupGuide(dir, runtime.GOOS))
			*cached = true
		}
	}
	selected := cfg.Display.Width
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "width" {
			selected = *width
		}
	})
	var entries []Entry
	status := "single"
	if *source != "" {
		var err error
		entries, err = singleSource(dir, *source, *refresh)
		check(err)
	} else {
		if *maxAge > 0 && !*cached {
			entries, status = quickUsage(dir, *maxAge, now)
		} else {
			entries, status = loadUsage(dir, *input, *cached, *refresh)
		}
		ids := cfg.Display.Providers
		if *only != "" {
			ids = strings.Split(*only, ",")
			for i := range ids {
				ids[i] = providerName(strings.TrimSpace(ids[i]))
			}
		}
		if len(ids) > 0 {
			entries = slices.DeleteFunc(entries, func(p Entry) bool { return !slices.Contains(ids, p.Provider) })
		}
	}
	if len(entries) == 0 {
		check(fmt.Errorf("no enabled providers"))
	}
	now = time.Now()
	historyFile := ""
	if *input == "" && *source == "" {
		historyFile = filepath.Join(dir, "exhausted.json")
	}
	h := loadHistory(historyFile, now)
	before := maps.Clone(h)
	rows := buildRows(entries, b, now, h)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		check(enc.Encode(report(entries, rows, status, now)))
	} else {
		fmt.Printf("AI usage [%s]%s   ┃ elapsed   %% used\n", status, sampleTimes(entries, status, now))
		st, _ := os.Stdout.Stat()
		render(rows, selected, !*plain && os.Getenv("NO_COLOR") == "" && st.Mode()&os.ModeCharDevice != 0)
	}
	if historyFile != "" && !maps.Equal(before, h) {
		save(historyFile, h)
	}
}

// Keep the first-seen model order, then show short windows before weekly ones.
func antigravityRows(windows []namedWindow) []namedWindow {
	type group struct{ short, weekly []namedWindow }
	var groups []*group
	models := make(map[string]*group)
	for _, w := range windows {
		model, period := w.Title, ""
		if i := strings.LastIndexByte(w.Title, ' '); i >= 0 {
			switch w.Title[i+1:] {
			case "5h", "5-hour", "7d", "weekly":
				model, period = w.Title[:i], w.Title[i+1:]
			}
		}
		g := models[model]
		if g == nil {
			g = &group{}
			models[model] = g
			groups = append(groups, g)
		}
		if period == "weekly" || period == "7d" {
			g.weekly = append(g.weekly, w)
		} else {
			g.short = append(g.short, w)
		}
	}
	rows := make([]namedWindow, 0, len(windows))
	for _, g := range groups {
		rows = append(rows, g.short...)
		rows = append(rows, g.weekly...)
	}
	return rows
}

func sampleTimes(entries []Entry, status string, now time.Time) string {
	var oldest, newest time.Time
	for _, e := range entries {
		if e.Usage == nil || e.Usage.UpdatedAt.IsZero() {
			continue
		}
		t := e.Usage.UpdatedAt
		if oldest.IsZero() || t.Before(oldest) {
			oldest = t
		}
		if t.After(newest) {
			newest = t
		}
	}
	if newest.IsZero() {
		return ""
	}
	age := func(t time.Time) time.Duration { return max(time.Duration(0), now.Sub(t)).Truncate(time.Second) }
	result := " · latest " + newest.In(now.Location()).Format("2006-01-02 15:04:05")
	if status == "cache, updating" && newest.After(oldest) {
		result += fmt.Sprintf(" (%s ago)", age(newest))
	}
	return result + fmt.Sprintf(" · oldest %s ago", age(oldest))
}
