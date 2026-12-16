package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func discoveryFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("PATH", dir)
	for _, name := range []string{"codex", "gh"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestDiscoveryRequiresConsent(t *testing.T) {
	dir := discoveryFixture(t)
	file := filepath.Join(dir, "config.toml")
	for _, reply := range []string{"", "\n", "n\n", "1\n", "1\nn\n", "y\n"} {
		var out bytes.Buffer
		saved, err := setupSources(dir, strings.NewReader(reply), &out, reply == "y\n")
		if saved || err != nil || !strings.Contains(out.String(), "+ copilot") {
			t.Fatal(saved, err, out.String())
		}
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("unexpected config")
		}
	}
	var out bytes.Buffer
	saved, err := setupSources(dir, strings.NewReader("1\ny\n"), &out, false)
	if !saved || err != nil {
		t.Fatal(err, out.String())
	}
	cfg, _ := settings(dir, time.Now(), -1, -1)
	if len(cfg.Sources) != 1 || cfg.Sources[0] != "codex" {
		t.Fatal(cfg)
	}
}

func TestSetupKeepsUndetectableSources(t *testing.T) {
	dir := discoveryFixture(t)
	file := filepath.Join(dir, "config.toml")
	raw := `sources = ["codex", "litellm"]
[litellm]
base_url = "https://gateway.example.com"
token_env = "EXAMPLE_KEY"
`
	for _, reply := range []string{"y\n", "2\ny\n"} {
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		saved, err := setupSources(dir, strings.NewReader(reply), &out, false)
		if err != nil || !saved {
			t.Fatal(reply, saved, err, out.String())
		}
		cfg, _ := settings(dir, time.Now(), -1, -1)
		want := []string{"copilot", "litellm"}
		if reply == "y\n" {
			want = []string{"codex", "litellm", "copilot"}
		}
		if !slices.Equal(cfg.Sources, want) {
			t.Fatalf("reply %q: sources %v, want %v", reply, cfg.Sources, want)
		}
	}
}

func TestRescan(t *testing.T) {
	dir := discoveryFixture(t)
	file := filepath.Join(dir, "config.toml")
	raw := `# keep my settings
sources = ["antigravity", "codex"] # active
[display]
width=28
providers=["codex"]
[copilot]
monthly_budget_usd=20
`
	if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	for _, reply := range []string{"n\n", "y\n"} {
		var out bytes.Buffer
		saved, err := setupSources(dir, strings.NewReader(reply), &out, false)
		if err != nil || saved != (reply == "y\n") || !strings.Contains(out.String(), "- antigravity") || !strings.Contains(out.String(), "+ copilot") {
			t.Fatal(err, out.String())
		}
		want := raw
		if saved {
			want = strings.Replace(raw, `["antigravity", "codex"]`, `["codex", "copilot"]`, 1)
		}
		got, err := os.ReadFile(file)
		if err != nil || string(got) != want {
			t.Fatal(err, string(got))
		}
	}
}
