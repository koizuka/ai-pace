package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

const updateRepo = "https://github.com/koizuka/ai-pace.git"

func updateOptions(args []string, out io.Writer) (string, bool, error) {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() {
		fmt.Fprintln(out, "Usage: ai-pace update [--check] [--pr NUMBER]")
		fs.PrintDefaults()
	}
	checkOnly := fs.Bool("check", false, "show installed and remote revisions without installing")
	ref := "refs/heads/main"
	fs.Func("pr", "build a trusted pull request head instead of main", func(value string) error {
		n, err := strconv.ParseUint(value, 10, 32)
		if err != nil || n == 0 {
			return errors.New("expected a positive pull request number")
		}
		ref = fmt.Sprintf("refs/pull/%d/head", n)
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return "", false, err
	}
	if fs.NArg() != 0 {
		return "", false, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return ref, *checkOnly, nil
}
func runUpdate(args []string) error {
	ref, checkOnly, err := updateOptions(args, os.Stdout)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	current := "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, v := range info.Settings {
			if v.Key == "vcs.revision" {
				current = v.Value
			}
		}
	}
	return updateBinary(updateRepo, ref, current, exe, checkOnly)
}

func updateBinary(repo, ref, current, exe string, checkOnly bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	tmp, err := os.MkdirTemp("", "ai-pace-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cmd := func(name string, args ...string) *exec.Cmd {
		c := exec.CommandContext(ctx, name, args...)
		c.Dir = tmp
		c.Stderr = os.Stderr
		c.Env = append(c.Environ(), "GOWORK=off", "GIT_TERMINAL_PROMPT=0")
		return c
	}
	remote, err := cmd("git", "ls-remote", "--exit-code", repo, ref).Output()
	if err != nil {
		return fmt.Errorf("cannot resolve %s: %w", ref, err)
	}
	latest, name, ok := strings.Cut(strings.TrimSpace(string(remote)), "\t")
	if _, err := hex.DecodeString(latest); !ok || err != nil || len(latest) != 40 || name != ref {
		return errors.New("invalid Git revision")
	}
	fmt.Printf("Installed: %s\n%s: %s\n", current, ref, latest)
	if current == latest {
		fmt.Println("Already up to date.")
		return nil
	}
	if checkOnly {
		return nil
	}
	if err := cmd("git", "init", "-q").Run(); err != nil {
		return err
	}
	if err := cmd("git", "fetch", "-q", "--depth=1", "--no-tags", repo, ref).Run(); err != nil {
		return err
	}
	head, err := cmd("git", "rev-parse", "FETCH_HEAD").Output()
	if err != nil || strings.TrimSpace(string(head)) != latest {
		return errors.New("remote revision changed during update; retry")
	}
	if err := cmd("git", "checkout", "-q", "--detach", latest).Run(); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(tmp, "selfupdate.go")); err != nil {
		return errors.New("target lacks self-update support; rebase onto current main first")
	}
	stage, err := os.MkdirTemp(filepath.Dir(exe), ".ai-pace-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	next := filepath.Join(stage, filepath.Base(exe))
	if err := cmd("go", "build", "-buildvcs=true", "-mod=readonly", "-o", next, ".").Run(); err != nil {
		return err
	}
	if err := replaceBinary(next, exe); err != nil {
		return err
	}
	fmt.Println("Updated", exe)
	return nil
}

func replaceBinary(next, exe string) error {
	if runtime.GOOS == "windows" {
		// Windows cannot replace a running executable directly. Retain one backup.
		backup := exe + ".previous"
		if err := os.Rename(exe, backup); err != nil {
			return err
		}
		if err := os.Rename(next, exe); err != nil {
			if rollback := os.Rename(backup, exe); rollback != nil {
				return fmt.Errorf("%w; restore %s manually: %v", err, backup, rollback)
			}
			return err
		}
	} else if err := os.Rename(next, exe); err != nil {
		return err
	}

	return nil
}
