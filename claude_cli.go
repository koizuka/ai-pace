package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func claudePath() (string, error) {
	path, err := exec.LookPath("claude")
	if errors.Is(err, exec.ErrNotFound) && runtime.GOOS == "windows" {
		home, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		return filepath.Join(home, ".local", "bin", "claude.exe"), nil
	}
	return path, err
}
func claudeCLI(ctx context.Context, dir string) *Usage {
	path, err := claudePath()
	if err != nil {
		return nil
	}
	cmd := providerCommand(ctx, path, "-p", "/usage", "--output-format", "json", "--no-session-persistence", "--tools", "", "--strict-mcp-config", "--setting-sources", "user")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "TZ=UTC")
	cmd.WaitDelay = time.Second
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseClaudeCLI(raw, time.Now())
}

var claudeQuota = regexp.MustCompile(`^Current (session|week \(([^()[:cntrl:]]{1,48})\)): ([0-9]+(?:\.[0-9]+)?)% used(?: · (.*))?$`)

// /usage omits the year. Only accept a deadline within the upcoming window.
func claudeReset(line string, now time.Time, mins int) time.Time {
	_, stamp, ok := strings.Cut(line, "resets ")
	if !ok || !strings.HasSuffix(stamp, " (UTC)") {
		return time.Time{}
	}
	stamp = strings.TrimSuffix(stamp, " (UTC)")
	stamp = strings.Replace(stamp, " at ", ", ", 1)
	for _, layout := range []string{"Jan 2, 3:04pm 2006", "Jan 2, 3pm 2006"} {
		for _, year := range []int{now.UTC().Year(), now.UTC().Year() + 1} {
			end, err := time.Parse(layout, stamp+" "+strconv.Itoa(year))
			if err == nil && end.After(now) && end.Sub(now) <= time.Duration(mins)*time.Minute+time.Minute {
				return end
			}
		}
	}
	return time.Time{}
}

func parseClaudeCLI(raw []byte, now time.Time) *Usage {
	var data struct {
		Local  string `json:"local_command"`
		Error  bool   `json:"is_error"`
		Result string
	}
	if json.Unmarshal(raw, &data) != nil || data.Error || data.Local != "usage" {
		return nil
	}
	u := &Usage{UpdatedAt: now}
	for line := range strings.SplitSeq(data.Result, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "What's contributing") {
			break
		}
		m := claudeQuota.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		percent, err := strconv.ParseFloat(m[3], 64)
		if err != nil || percent > 100 {
			continue
		}
		w := &Window{UsedPercent: percent, WindowMinutes: 10080}
		switch m[2] {
		case "":
			w.WindowMinutes = 300
			u.Primary = w
		case "all models":
			u.Secondary = w
		default:
			u.ExtraRateWindows = append(u.ExtraRateWindows, namedWindow{m[2] + " 7d", w})
		}
		w.ResetsAt = claudeReset(m[4], now, w.WindowMinutes)
	}
	if u.Primary == nil && u.Secondary == nil {
		return nil
	}
	return u
}
