package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNativeFormats(t *testing.T) {
	u := readCodex(strings.NewReader("{\"id\":1}\n" + `{"id":2,"result":{"rateLimits":{"primary":{"windowDurationMins":300,"usedPercent":6,"resetsAt":1800000000}}}}`))
	if u == nil || u.Primary.UsedPercent != 6 || u.Primary.ResetsAt.Unix() != 1800000000 || u.Secondary != nil {
		t.Fatal(u)
	}
	ag := agyUsage([]byte(`{"command":{"data":{"groups":[{"name":"Gemini Models","buckets":[{"window":"weekly","remaining_fraction":0.75,"reset_time":"2026-12-20T12:00:00Z"}]}]}}}`))
	if ag == nil || ag.ExtraRateWindows[0].Window.UsedPercent != 25 || ag.ExtraRateWindows[0].Window.WindowMinutes != 10080 {
		t.Fatal(ag)
	}
}
func TestClaudeCapture(t *testing.T) {
	d := t.TempDir()
	if err := captureClaude(d, strings.NewReader(`{"session_id":"sensitive","rate_limits":{"five_hour":{"used_percentage":0,"resets_at":1800000000},"seven_day":{"used_percentage":16}}}`)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(d, "claude-status.json"))
	if err != nil || strings.Contains(string(raw), "sensitive") {
		t.Fatal("unexpected capture")
	}
	t.Setenv("PATH", d)
	entries, _, err := sources(context.Background(), d, []string{"claude", "codex"})
	if err != nil || len(entries) != 2 || entries[1].Usage != nil {
		t.Fatal(err)
	}
	u := entries[0].Usage
	if u.Primary.ResetsAt.Unix() != 1800000000 || u.Secondary.UsedPercent != 16 || time.Since(u.UpdatedAt) > time.Minute {
		t.Fatal(u)
	}
	if _, _, e := sources(context.Background(), d, []string{"unknown"}); e == nil {
		t.Fatal("accepted unknown source")
	}
}

func TestDirectRefresh(t *testing.T) {
	d := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	src := filepath.Join(d, "fake.go")
	script := `package main
import("os";"fmt";"bufio";"strings")
func main(){
 switch os.Args[1]{
 case "app-server":
 scanner:=bufio.NewScanner(os.Stdin)
 for scanner.Scan(){
 if strings.Contains(scanner.Text(),"account/rateLimits/read"){break}
 }
 fmt.Println("{\"id\":2,\"result\":{\"rateLimits\":{\"primary\":{\"usedPercent\":7,\"windowDurationMins\":300}}}}")
 case "usage":fmt.Println("{\"command\":{\"data\":{\"groups\":[{\"name\":\"Gemini Models\",\"buckets\":[{\"window\":\"5h\",\"remaining_fraction\":0.5}]}]}}}")
 case "api":fmt.Println("{\"quota_snapshots\":{\"premium_interactions\":{\"percent_remaining\":60}}}")
 }
}`
	if err := os.WriteFile(src, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(d, "codex"+ext)
	if out, err := exec.Command("go", "build", "-o", exe, src).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// Windows sandboxes can deny hard links even within a temporary directory.
	fixture, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gh", "agy"} {
		if err := os.WriteFile(filepath.Join(d, name+ext), fixture, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", d)
	if err := os.WriteFile(filepath.Join(d, "config.toml"), []byte(`sources = ["codex", "copilot", "antigravity"]`), 0600); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(d, "usage.json")
	if err := update(f, true); err != nil {
		t.Fatal(err)
	}
	entries, err := readUsage(f)
	if err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
	for _, e := range entries {
		if e.Usage == nil {
			t.Fatalf("missing usage for %s", e.Provider)
		}
	}
	if entries[0].Usage.Primary == nil || entries[1].Usage.Primary == nil || len(entries[2].Usage.ExtraRateWindows) == 0 {
		t.Fatal("missing quota windows")
	}
	if entries[0].Usage.Primary.UsedPercent != 7 || entries[1].Usage.Primary.UsedPercent != 40 || entries[2].Usage.ExtraRateWindows[0].Window.UsedPercent != 50 {
		t.Fatal(entries, err)
	}
}

func TestWindowsAgyLookup(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows install paths")
	}
	base := t.TempDir()
	t.Setenv("USERPROFILE", base)
	t.Setenv("LOCALAPPDATA", filepath.Join(base, "sandbox"))
	t.Setenv("PATH", base)
	t.Setenv("AGY_CLI_DISABLE_AUTO_UPDATE", "false")
	checkPath := func(dir string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(dir, "agy.exe")
		if err := os.WriteFile(want, nil, 0600); err != nil {
			t.Fatal(err)
		}
		cmd := agyCommand(context.Background())
		if !slices.Contains(cmd.Environ(), "AGY_CLI_DISABLE_AUTO_UPDATE=true") || slices.Contains(cmd.Environ(), "AGY_CLI_DISABLE_AUTO_UPDATE=false") || os.Getenv("AGY_CLI_DISABLE_AUTO_UPDATE") != "false" {
			t.Fatal("expected update suppression only in agy child")
		}
		if cmd.Err != nil || cmd.Path != want {
			t.Fatalf("got %q (%v), want %q", cmd.Path, cmd.Err, want)
		}
	}
	checkPath(filepath.Join(base, "AppData", "Local", "agy", "bin"))
	checkPath(filepath.Join(os.Getenv("LOCALAPPDATA"), "agy", "bin"))
	checkPath(base)
}
