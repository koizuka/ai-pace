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
