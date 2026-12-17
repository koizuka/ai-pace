package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdateOptions(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		ref   string
		check bool
	}{
		{nil, "refs/heads/main", false},
		{[]string{"--check", "--pr", "20"}, "refs/pull/20/head", true},
		{[]string{"--pr=42"}, "refs/pull/42/head", false},
	} {
		ref, check, err := updateOptions(tc.args, io.Discard)
		if err != nil || ref != tc.ref || check != tc.check {
			t.Fatal(tc, ref, check, err)
		}
	}
	for _, v := range []string{"", "0", "-1", "1/head", "abc"} {
		if _, _, err := updateOptions([]string{"--pr", v}, io.Discard); err == nil {
			t.Fatal(v)
		}
	}
}

func TestLocalSelfUpdate(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		c := exec.Command("git", args...)
		c.Dir = repo
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
	}
	git("init", "-q", "-b", "main")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/test\n\ngo 1.23\n")
	write("selfupdate.go", "package main\nfunc main(){}\n")
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
	git("update-ref", "refs/pull/20/head", "HEAD")
	exe := filepath.Join(t.TempDir(), "test.exe")
	if err := os.WriteFile(exe, []byte("original"), 0700); err != nil {
		t.Fatal(err)
	}
	assertOriginal := func() {
		if b, err := os.ReadFile(exe); err != nil || string(b) != "original" {
			t.Fatal("original changed", err)
		}
	}
	if err := updateBinary(repo, "refs/heads/main", revision{id: "old"}, exe, true); err != nil {
		t.Fatal(err)
	}
	assertOriginal()
	if err := replaceBinary(exe+".missing", exe); err == nil {
		t.Fatal("expected failed replacement")
	}
	assertOriginal()
	if err := updateBinary(repo, "refs/pull/20/head", revision{id: "old"}, exe, false); err != nil {
		t.Fatal(err)
	}
	if b, err := exec.Command(exe).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
}

func TestRevisionSummary(t *testing.T) {
	old := revision{strings.Repeat("a", 40), time.Date(2026, 12, 1, 1, 2, 3, 0, time.UTC)}
	next := revision{strings.Repeat("b", 40), old.at.Add(time.Hour)}
	var out strings.Builder
	printRevisions(&out, "refs/heads/main", old, next, "Add feature\x1b[31m")
	for _, want := range []string{old.at.Local().Format("2006-01-02 15:04:05 -0700"), next.String(), "/commits/main/", "/compare/" + old.id + "..." + next.id, "Add feature"} {
		if !strings.Contains(out.String(), want) {
			t.Fatal(out.String())
		}
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Fatal("unsafe title")
	}
	out.Reset()
	printRevisions(&out, "refs/pull/20/head", old, old, "")
	if !strings.Contains(out.String(), "/pull/20/commits") || strings.Contains(out.String(), "/compare/") {
		t.Fatal(out.String())
	}
	out.Reset()
	printRevisions(&out, "refs/heads/main", revision{id: "unknown"}, next, "")
	if !strings.HasPrefix(out.String(), "Installed revision unknown.") || strings.Contains(out.String(), "/compare/") {
		t.Fatal(out.String())
	}
}

func TestUpdateStatusFirst(t *testing.T) {
	current := revision{id: strings.Repeat("a", 40)}
	other := revision{id: strings.Repeat("b", 40)}
	for _, tc := range []struct {
		ref    string
		target revision
		status string
	}{
		{"refs/heads/main", current, "Already up to date. (main)"},
		{"refs/pull/20/head", current, "Already up to date. (PR #20)"},
		{"refs/heads/main", other, "Update available."},
		{"refs/pull/20/head", other, "Installed revision differs from PR #20."},
	} {
		var out strings.Builder
		printRevisions(&out, tc.ref, current, tc.target, "")
		if !strings.HasPrefix(out.String(), tc.status+"\n") {
			t.Fatal(out.String())
		}
		if current.id == tc.target.id && strings.Count(out.String(), current.id) != 1 {
			t.Fatal(out.String())
		}
	}
}
