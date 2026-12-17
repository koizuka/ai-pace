package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"time"
)

type namedWindow struct {
	Title  string
	Window *Window
}
type codexWindow struct {
	UsedPercent        *float64
	WindowDurationMins int
	ResetsAt           int64
}

func (w codexWindow) window() *Window {
	if w.UsedPercent == nil {
		return nil
	}
	out := &Window{UsedPercent: *w.UsedPercent, WindowMinutes: w.WindowDurationMins}
	if w.ResetsAt > 0 {
		out.ResetsAt = time.Unix(w.ResetsAt, 0).UTC()
	}
	return out
}

func readCodex(r io.Reader) *Usage {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 4<<20)
	for scanner.Scan() {
		var msg struct {
			ID     int
			Result struct {
				RateLimits struct{ Primary, Secondary codexWindow }
			}
		}
		if json.Unmarshal(scanner.Bytes(), &msg) != nil || msg.ID != 2 {
			continue
		}
		limits := msg.Result.RateLimits
		if limits.Primary.UsedPercent == nil && limits.Secondary.UsedPercent == nil {
			return nil
		}
		return &Usage{Primary: limits.Primary.window(), Secondary: limits.Secondary.window(), UpdatedAt: time.Now()}
	}
	return nil
}

func providerCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = providerAttrs()
	return cmd
}

func codexUsage(ctx context.Context) *Usage {
	cmd := providerCommand(ctx, "codex", "app-server")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	defer cmd.Wait()
	defer cmd.Process.Kill()
	_, err = io.WriteString(in, `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"ai-pace","version":"1"}}}
{"method":"initialized"}
{"id":2,"method":"account/rateLimits/read"}
`)
	if err != nil {
		return nil
	}
	return readCodex(out)
}

func agyUsage(raw []byte) *Usage {
	var result struct {
		Command struct {
			Data struct {
				Groups []struct {
					Name    string
					Buckets []struct {
						Window    string
						Remaining *float64 `json:"remaining_fraction"`
						Reset     string   `json:"reset_time"`
					}
				}
			}
		}
	}
	if json.Unmarshal(raw, &result) != nil {
		return nil
	}
	u := &Usage{UpdatedAt: time.Now()}
	for _, g := range result.Command.Data.Groups {
		name := strings.NewReplacer("Gemini Models", "Gemini", "Claude and GPT models", "Claude/GPT").Replace(g.Name)
		for _, b := range g.Buckets {
			if b.Remaining == nil || *b.Remaining < 0 || *b.Remaining > 1 {
				continue
			}
			minutes := map[string]int{"5h": 300, "weekly": 10080}[b.Window]
			if minutes == 0 {
				continue
			}
			end, _ := time.Parse(time.RFC3339, b.Reset)
			u.ExtraRateWindows = append(u.ExtraRateWindows, namedWindow{name + " " + b.Window, &Window{100 * (1 - *b.Remaining), minutes, end}})
		}
	}
	if len(u.ExtraRateWindows) == 0 {
		return nil
	}
	return u
}

type claudeWindow struct {
	Used  *float64 `json:"used_percentage"`
	Reset int64    `json:"resets_at"`
}

// Keep only quota fields. Never persist the status line input or its session metadata.
func captureClaude(dir string, r io.Reader) error {
	var data struct {
		Limits struct {
			Short claudeWindow `json:"five_hour"`
			Long  claudeWindow `json:"seven_day"`
		} `json:"rate_limits"`
	}
	if err := json.NewDecoder(io.LimitReader(r, 4<<20)).Decode(&data); err != nil {
		return errors.New("invalid Claude status line input")
	}
	window := func(w claudeWindow, mins int) *Window {
		if w.Used == nil {
			return nil
		}
		return codexWindow{w.Used, mins, w.Reset}.window()
	}
	u := Usage{Primary: window(data.Limits.Short, 300), Secondary: window(data.Limits.Long, 10080), UpdatedAt: time.Now()}
	if u.Primary != nil || u.Secondary != nil {
		save(filepath.Join(dir, "claude-status.json"), u)
		var parts []string
		for _, w := range []*Window{u.Primary, u.Secondary} {
			if w != nil {
				parts = append(parts, fmt.Sprintf("%s %.0f%%", map[int]string{300: "5h", 10080: "7d"}[w.WindowMinutes], w.UsedPercent))
			}
		}
		fmt.Println(strings.Join(parts, " · "))
	}
	return nil
}

func agyUsageCommand(ctx context.Context, path string) *exec.Cmd {
	cmd := providerCommand(ctx, path, "usage", "--json")
	if runtime.GOOS == "windows" {
		// The periodic agy updater can open its own console even for a hidden usage query.
		cmd.Env = append(cmd.Environ(), "AGY_CLI_DISABLE_AUTO_UPDATE=true")
	}
	return cmd
}

func agyCommand(ctx context.Context) *exec.Cmd {
	cmd := agyUsageCommand(ctx, "agy")
	if runtime.GOOS != "windows" || !errors.Is(cmd.Err, exec.ErrNotFound) {
		return cmd
	}
	// Desktop apps may inherit an older PATH or a virtualized LOCALAPPDATA.
	home, _ := os.UserHomeDir()
	for _, base := range []string{os.Getenv("LOCALAPPDATA"), filepath.Join(home, "AppData", "Local")} {
		if !filepath.IsAbs(base) {
			continue
		}
		path := filepath.Join(base, "agy", "bin", "agy.exe")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return agyUsageCommand(ctx, path)
		}
	}
	return cmd
}

func direct(ctx context.Context, name, dir string) *Usage {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	switch name {
	case "codex":
		return codexUsage(ctx)
	case "antigravity":
		raw, err := agyCommand(ctx).Output()
		if err == nil {
			return agyUsage(raw)
		}
	case "copilot":
		return directCopilot(ctx)
	case "typesafe":
		raw, _ := providerCommand(ctx, "codexbar", "usage", "--provider", "typesafe", "--json").Output()
		var entries []Entry
		if json.Unmarshal(raw, &entries) == nil {
			for _, e := range entries {
				if e.Provider == "typesafe" {
					return typeSafeUsage(e.Usage)
				}
			}
		}
	case "litellm":
		return directLiteLLM(ctx, dir)
	case "claude-cli":
		if u := claudeCLI(ctx, dir); u != nil {
			return u
		}
		fallthrough
	case "claude":
		raw, err := os.ReadFile(filepath.Join(dir, "claude-status.json"))
		var u Usage
		if err == nil && json.Unmarshal(raw, &u) == nil {
			return &u
		}
	}
	return nil
}

func providerName(source string) string {
	if source == "claude-cli" {
		return "claude"
	}
	return source
}

func sources(ctx context.Context, dir string, names []string) ([]Entry, []byte, error) {
	return collect(ctx, dir, names, nil)
}

func collect(ctx context.Context, dir string, names []string, publish func([]Entry, []byte)) ([]Entry, []byte, error) {
	if len(names) == 0 {
		if runtime.GOOS == "windows" {
			return nil, nil, errors.New(setupGuide(dir, runtime.GOOS))
		}
		names = []string{"codexbar"}
	}
	type result struct {
		entries []Entry
		data    []byte
	}
	results := make([]result, len(names))
	done := make(chan int, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		switch providerName(name) {
		case "codexbar", "codex", "antigravity", "copilot", "claude", "litellm", "typesafe":
		default:
			return nil, nil, fmt.Errorf("unknown source %q", name)
		}
		if seen[providerName(name)] {
			return nil, nil, fmt.Errorf("duplicate source %q", name)
		}
		seen[providerName(name)] = true
	}
	for i, name := range names {
		go func() {
			defer func() { done <- i }()
			if name != "codexbar" {
				results[i].entries = []Entry{{Provider: providerName(name), Usage: direct(ctx, name, dir)}}
				return
			}
			raw, _ := providerCommand(ctx, "codexbar", "usage", "--json").Output()
			var entries []Entry
			if json.Unmarshal(raw, &entries) != nil {
				return
			}
			results[i].data = raw
			for _, p := range entries {
				if seen[p.Provider] {
					continue
				}
				if p.Usage != nil {
					if p.Provider == "typesafe" {
						p.Usage = typeSafeUsage(p.Usage)
					} else if p.Provider == "copilot" {
						fetchExtra(p.Usage)
					}
					if p.Usage != nil {
						p.Usage.Details = nil
					}
				}
				results[i].entries = append(results[i].entries, p)
			}
		}()
	}
	for range names {
		i := <-done
		if publish != nil {
			r := results[i]
			publish(r.entries, r.data)
		}
	}
	var entries []Entry
	var data []byte
	valid := false
	for i, r := range results {
		if names[i] == "codexbar" && !seen["claude"] {
			data = r.data
		}
		for _, e := range r.entries {
			if e.Usage != nil {
				valid = true
			}
		}
		entries = append(entries, r.entries...)
	}
	if !valid {
		return nil, nil, fmt.Errorf("no usage available from %s: check CLI sign-in and %s\n%s", strings.Join(names, ", "), filepath.Join(dir, "config.toml"), sourcesURL)
	}
	return entries, data, nil
}
