package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCacheFallback(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "usage.json")
	save(file, []Entry{{Provider: "test", Usage: &Usage{}}})
	t.Setenv("PATH", d)
	_, status := loadUsage(d, "", true, false)
	if status != "cache" {
		t.Fatal(status)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	_, status = loadUsage(d, "", true, false)
	if status != "cache" {
		t.Fatal(status)
	}
	saved, status := loadUsage(d, "", false, true)
	if !strings.Contains(status, "failed") || saved[0].Provider != "test" {
		t.Fatal(status)
	}
}

func TestRefreshRecentCache(t *testing.T) {
	d := t.TempDir()
	exe := filepath.Join(d, "ai-pace")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Setenv("HOME", d)
	t.Setenv("PATH", d)
	fake := filepath.Join(d, "codexbar")
	for _, value := range []string{"11", "23"} {
		script := `#!/bin/sh
echo '[{"provider":"test","usage":{"primary":{"usedPercent":` + value + `}}}]'
`
		if err := os.WriteFile(fake, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(exe).CombinedOutput()
		if err != nil || !strings.Contains(string(out), value+"%") || !strings.Contains(string(out), "[fresh]") {
			t.Fatalf("%v %s", err, out)
		}
	}
}

func TestRestoreClaudeResets(t *testing.T) {
	now := time.Now()
	future := now.Add(time.Hour)
	snapshot := func(w *Window) []Entry { return []Entry{{Provider: "claude", Usage: &Usage{Primary: w}}} }
	for _, tc := range []struct {
		name            string
		old, live, want time.Time
		minutes         int
	}{
		{"missing", future, time.Time{}, future, 300},
		{"expired", now, time.Time{}, time.Time{}, 300},
		{"different duration", future, time.Time{}, time.Time{}, 10080},
		{"new reset", future, now.Add(2 * time.Hour), now.Add(2 * time.Hour), 300},
		{"outside window", now.Add(6 * time.Hour), time.Time{}, time.Time{}, 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dst := &Window{27, 300, tc.live}
			prev := snapshot(&Window{12, tc.minutes, tc.old})
			restoreClaudeResets(snapshot(dst), prev, now)
			if !dst.ResetsAt.Equal(tc.want) || dst.UsedPercent != 27 {
				t.Fatal(dst)
			}
		})
	}
	dst := &Window{WindowMinutes: 300}
	prev := snapshot(&Window{12, 300, future})
	restoreClaudeResets(snapshot(dst), append(prev, prev...), now)
	other := snapshot(dst)
	other[0].Provider = "codex"
	restoreClaudeResets(other, prev, now)
	if !dst.ResetsAt.IsZero() {
		t.Fatal("cross-account or cross-provider reset")
	}
}
