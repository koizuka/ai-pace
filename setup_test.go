package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSetupGuide(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	cfg, _ := settings(dir, time.Now(), -1, -1)
	file := filepath.Join(dir, "config.toml")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("read created a config")
	}
	data := []byte(sourceTemplate + "[display]\nwidth=22\n")
	guide := setupGuide(dir, "windows")
	for _, s := range []string{file, "notepad", sourcesExample, sourcesURL, " -refresh"} {
		if !strings.Contains(guide, s) {
			t.Fatal(guide)
		}
	}
	if strings.Contains(strings.ToLower(guide+string(data)), "codexbar") {
		t.Fatal(guide)
	}
	if !needsSetup(cfg, "windows") || !needsSetup(cfg, "darwin") {
		t.Fatal("missing setup guidance")
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(data), "# "+sourcesExample, sourcesExample, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, _ = settings(dir, time.Now(), -1, -1)
	if len(cfg.Sources) != 4 || needsSetup(cfg, "windows") {
		t.Fatal(cfg)
	}
}
