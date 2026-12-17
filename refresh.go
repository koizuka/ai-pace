package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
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
	if err = lockRefresh(lock, wait); err != nil {
		return err
	}
	// The lock file's mtime records when the last refresh started, even if it fails.
	started := time.Now()
	_ = os.Chtimes(lock.Name(), started, started)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	dir := filepath.Dir(file)
	var cfg Config
	if _, e := toml.DecodeFile(filepath.Join(dir, "config.toml"), &cfg); e != nil && !os.IsNotExist(e) {
		return e
	}
	previous, _ := readUsage(file)
	pending := len(cfg.Sources)
	entries, _, err := collect(ctx, dir, cfg.Sources, func(batch []Entry, data []byte) {
		pending--
		updateClaudePeriods(file, batch, data, time.Now())
		if pending > 0 && len(previous) > 0 {
			if merged, changed := overlay(previous, batch); changed {
				previous = merged
				save(file, previous)
			}
		}
	})
	if err != nil {
		return err
	}

	save(file, entries)
	return nil
}

// Keep pending rows in place until the ordered final snapshot is ready.
// Replace all rows for a provider together, including multi-account results.
func overlay(old, batch []Entry) ([]Entry, bool) {
	ready := map[string][]Entry{}
	for _, p := range batch {
		if p.Usage != nil {
			ready[p.Provider] = append(ready[p.Provider], p)
		}
	}
	if len(ready) == 0 {
		return old, false
	}
	out := make([]Entry, 0, len(old))
	for _, p := range old {
		if rows, ok := ready[p.Provider]; ok {
			out = append(out, rows...)
			ready[p.Provider] = nil
		} else {
			out = append(out, p)
		}
	}
	for _, p := range batch {
		out = append(out, ready[p.Provider]...)
		ready[p.Provider] = nil
	}
	return out, true
}

func startWorker() (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "--update-cache-only")
	cmd.SysProcAttr = workerAttrs()
	return cmd, cmd.Start()
}

func background(timeout time.Duration) string {
	cmd, err := startWorker()
	if err != nil {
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
		fmt.Fprintln(os.Stderr, "Fetching usage…")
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
	if status == "cache, updating" {
		if latest, e := readUsage(file); e == nil {
			old = latest
		}
	}
	if status == "fresh" {
		old, err = readUsage(file)
		check(err)
	}
	return old, status
}

// Return the cache without waiting, for frequent callers such as status lines.
// Start a detached refresh only when the last one began at least maxAge ago.
func quickUsage(dir string, maxAge time.Duration, now time.Time) ([]Entry, string) {
	file := filepath.Join(dir, "usage.json")
	lock := file + ".lock"
	status := "cache"
	if info, err := os.Stat(lock); err != nil || now.Sub(info.ModTime()) >= maxAge {
		// Claim the slot before the worker takes the lock, so status lines that
		// run in the meantime do not start a second refresh after this one.
		if f, err := os.OpenFile(lock, os.O_CREATE|os.O_WRONLY, 0600); err == nil {
			f.Close()
		}
		_ = os.Chtimes(lock, now, now)
		status = "cache, updating"
		if _, err := startWorker(); err != nil {
			status = "cache, refresh failed"
		}
	}
	entries, err := readUsage(file)
	if err != nil {
		check(fmt.Errorf("no saved usage yet; try again after the background refresh or run ai-pace -refresh: %w", err))
	}
	return entries, status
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
