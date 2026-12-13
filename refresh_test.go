package main

import (
	"os"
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
	_, status := loadUsage(d, "", false, false)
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
