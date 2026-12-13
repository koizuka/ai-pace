package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func readUsage(file string) ([]Entry, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	if err = json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	for _, p := range entries {
		if p.Usage != nil {
			return entries, nil
		}
	}
	return nil, fmt.Errorf("no usage in %s", file)
}

func update(file string, wait bool) error {
	lock, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	mode := syscall.LOCK_EX
	if !wait {
		mode |= syscall.LOCK_NB
	}
	if err = syscall.Flock(int(lock.Fd()), mode); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "codexbar", "usage", "--json").Output()
	var entries []Entry
	if json.Unmarshal(data, &entries) != nil {
		return fmt.Errorf("invalid CodexBar output (%v)", err)
	}
	valid := false
	for _, p := range entries {
		if p.Usage == nil {
			continue
		}
		valid = true
		if p.Provider == "copilot" {
			fetchExtra(p.Usage)
		}
		p.Usage.Details = nil
	}
	if !valid {
		return fmt.Errorf("no CodexBar usage (%v)", err)
	}
	if previous, err := readUsage(file); err == nil {
		restoreClaudeResets(entries, previous, time.Now())
	}
	save(file, entries)
	return nil
}

func background(timeout time.Duration) string {
	exe, err := os.Executable()
	if err != nil {
		return "refresh failed"
	}
	cmd := exec.Command(exe, "--update-cache-only")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() != nil {
		return "refresh failed"
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			return "fresh"
		}
		if cmd.ProcessState.ExitCode() == 3 {
			return "updating"
		}
		return "refresh failed"
	case <-time.After(timeout):
		return "updating"
	}
}

func loadUsage(dir, input string, cached, refresh bool) ([]Entry, string) {
	if input != "" {
		entries, err := readUsage(input)
		check(err)
		return entries, "file"
	}
	file := filepath.Join(dir, "usage.json")
	old, err := readUsage(file)

	status := "cache"
	if cached {
		check(err)
	} else if refresh || err != nil {
		fmt.Fprintln(os.Stderr, "Fetching CodexBar usage…")
		if e := update(file, true); e != nil {
			if err != nil {
				check(e)
			}
			fmt.Fprintln(os.Stderr, e)
			status = "cache, refresh failed"
		} else {
			status = "fresh"
		}
	} else {
		status = background(3 * time.Second)
		if status != "fresh" {
			status = "cache, " + status
		}
	}
	if status == "fresh" {
		old, err = readUsage(file)
		check(err)
	}
	return old, status
}

// The cache has no account identifiers. Skip ambiguous multi-account snapshots.
func singleClaude(entries []Entry) *Usage {
	var match *Usage
	for _, e := range entries {
		if e.Provider != "claude" {
			continue
		}
		if match != nil || e.Usage == nil {
			return nil
		}
		match = e.Usage
	}
	return match
}

func restoreClaudeResets(current, previous []Entry, now time.Time) {
	cur, old := singleClaude(current), singleClaude(previous)
	if cur == nil || old == nil {
		return
	}
	restore := func(dst, src *Window) {
		if dst == nil || src == nil || !dst.ResetsAt.IsZero() || dst.WindowMinutes <= 0 || dst.WindowMinutes != src.WindowMinutes {
			return
		}
		if remaining := src.ResetsAt.Sub(now); remaining > 0 && remaining.Minutes() <= float64(dst.WindowMinutes) {
			dst.ResetsAt = src.ResetsAt
		}
	}
	restore(cur.Primary, old.Primary)
	restore(cur.Secondary, old.Secondary)
	restore(cur.Tertiary, old.Tertiary)
	for _, x := range cur.ExtraRateWindows {
		if x.Title == "" {
			continue
		}
		for _, prev := range old.ExtraRateWindows {
			if x.Title == prev.Title {
				restore(x.Window, prev.Window)
				break
			}
		}
	}
}
