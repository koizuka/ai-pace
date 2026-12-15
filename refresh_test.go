package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	exe := filepath.Join(d, "ai-pace"+suffix)
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	fake := filepath.Join(d, "codexbar"+suffix)
	src := filepath.Join(d, "fixture.go")
	if err := os.WriteFile(src, []byte(`package main
import ("os";"time")
func main(){
 if os.Getenv("WAIT_FOR_RELEASE")=="1" {
 for i:=0;i<500;i++{
 if _,err:=os.Stat(os.Getenv("RELEASE_FILE"));err==nil{break}
 time.Sleep(20*time.Millisecond)
 }
 }
 os.Stdout.WriteString(os.Getenv("FIXTURE_JSON"))
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", fake, src).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Setenv("HOME", d)
	t.Setenv("USERPROFILE", d)
	t.Setenv("PATH", d)
	dir := filepath.Join(d, ".config", "ai-pace")
	if runtime.GOOS == "windows" {
		// Even with a codexbar fixture on PATH, Windows must request direct sources.
		out, err := exec.Command(exe).CombinedOutput()
		if err == nil || !strings.Contains(string(out), sourcesURL) || strings.Contains(strings.ToLower(string(out)), "codexbar") {
			t.Fatalf("%v %s", err, out)
		}
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(`sources=["codexbar"]`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []string{"11", "23"} {
		t.Setenv("FIXTURE_JSON", `[{"provider":"test","usage":{"primary":{"usedPercent":`+value+`}}}]`)
		out, err := exec.Command(exe).CombinedOutput()
		if err != nil || !strings.Contains(string(out), value+"%") || !strings.Contains(string(out), "[fresh]") {
			t.Fatalf("%v %s", err, out)
		}
	}
	// A second source must publish while CodexBar is still blocked.
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(`sources=["codexbar","claude"]`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := captureClaude(dir, strings.NewReader(`{"rate_limits":{"five_hour":{"used_percentage":37}}}`)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--source", "claude"}, {"-source", "claude", "-refresh"}} {
		out, err := exec.Command(exe, args...).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "37%") || strings.Contains(string(out), "23%") {
			t.Fatalf("%v %s", err, out)
		}
	}
	bad, badErr := exec.Command(exe, "--source", "missing").CombinedOutput()
	if badErr == nil || !strings.Contains(string(bad), "unknown source") || strings.Count(string(bad), "ai-pace:") != 1 {
		t.Fatalf("worker error not relayed: %v %s", badErr, bad)
	}
	out0, err0 := exec.Command(exe, "-cached").CombinedOutput()
	if err0 != nil || !strings.Contains(string(out0), "23%") || strings.Contains(string(out0), "37%") {
		t.Fatalf("cache changed: %v %s", err0, out0)
	}
	release := filepath.Join(d, "release")
	t.Setenv("RELEASE_FILE", release)
	t.Setenv("WAIT_FOR_RELEASE", "1")
	t.Setenv("FIXTURE_JSON", `[{"provider":"test","usage":{"primary":{"usedPercent":51}}}]`)
	result := make(chan error, 1)
	go func() { result <- update(filepath.Join(dir, "usage.json"), true) }()
	out, err := exec.Command(exe, "-cached").CombinedOutput()
	deadline := time.Now().Add(5 * time.Second)
	for err == nil && !strings.Contains(string(out), "37%") && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		out, err = exec.Command(exe, "-cached").CombinedOutput()
	}
	if e := os.WriteFile(release, nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e := <-result; e != nil {
		t.Fatal(e)
	}
	if err != nil || !strings.Contains(string(out), "37%") || !strings.Contains(string(out), "23%") {
		t.Fatalf("partial snapshot: %v %s", err, out)
	}
	final, e := readUsage(filepath.Join(dir, "usage.json"))
	if e != nil || len(final) != 2 || final[0].Usage.Primary.UsedPercent != 51 || final[1].Provider != "claude" {
		t.Fatal(final, e)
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
			testRestore(snapshot(dst), prev, now)
			if !dst.ResetsAt.Equal(tc.want) || dst.UsedPercent != 27 {
				t.Fatal(dst)
			}
		})
	}
	dst := &Window{WindowMinutes: 300}
	prev := snapshot(&Window{12, 300, future})
	testRestore(snapshot(dst), append(prev, prev...), now)
	other := snapshot(dst)
	other[0].Provider = "codex"
	testRestore(other, prev, now)
	if !dst.ResetsAt.IsZero() {
		t.Fatal("cross-account or cross-provider reset")
	}
}

func testRestore(current, previous []Entry, now time.Time) {
	var p periods
	p.observe(previous, now)
	p.observe(current, now)
}
func TestPersistentPeriods(t *testing.T) {
	now := time.Now()
	file := filepath.Join(t.TempDir(), "usage.json")
	sample := func(percent float64, reset time.Time) *Window {
		w := &Window{percent, 300, reset}
		updateClaudePeriods(file, []Entry{{Provider: "claude", Usage: &Usage{Primary: w}}}, nil, now)
		return w
	}
	end := now.Add(time.Hour)
	sample(13, end)
	updateClaudePeriods(file, []Entry{{Provider: "claude", Usage: &Usage{}}}, nil, now)
	if !sample(12, time.Time{}).ResetsAt.Equal(end) {
		t.Fatal("lost deadline after partial refresh")
	}
	if !sample(0, time.Time{}).ResetsAt.IsZero() || !sample(1, time.Time{}).ResetsAt.IsZero() {
		t.Fatal("reused reset after drop")
	}
	if !sample(2, now.Add(2*time.Hour)).ResetsAt.Equal(now.Add(2 * time.Hour)) {
		t.Fatal("ignored new reset")
	}
}
func TestPlanChange(t *testing.T) {
	var p periods
	p.identify([]byte(`[{"provider":"claude","usage":{"loginMethod":"pro"}}]`))
	p.Windows = map[string]Window{"primary": {}}
	p.identify([]byte(`[{"provider":"claude","usage":{"loginMethod":"max"}}]`))
	if len(p.Windows) != 0 {
		t.Fatal("kept previous plan")
	}
}

func TestLockContention(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	open := func() *os.File {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	a, b := open(), open()
	if err := lockRefresh(a, true); err != nil {
		t.Fatal(err)
	}
	if err := lockRefresh(b, false); !errors.Is(err, lockBusy) {
		t.Fatal(err)
	}
	a.Close()
	if err := lockRefresh(b, true); err != nil {
		t.Fatal(err)
	}
}

func TestPartialRefresh(t *testing.T) {
	old := []Entry{{Provider: "claude", Usage: &Usage{Primary: &Window{UsedPercent: 5}}}, {Provider: "codex", Usage: &Usage{}}}
	fast := Entry{Provider: "claude", Usage: &Usage{Primary: &Window{UsedPercent: 21}}}
	next, changed := overlay(old, []Entry{fast})
	if !changed || len(next) != 2 || next[0] != fast || next[1] != old[1] {
		t.Fatal(next)
	}
	if _, changed = overlay(next, []Entry{{Provider: "codex"}}); changed {
		t.Fatal("failed source published")
	}
}
