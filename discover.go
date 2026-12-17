package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Discovery never runs a provider or reads credentials.
func discover(dir string, current []string) []string {
	found := []string{}
	has := func(tool string) bool { _, err := exec.LookPath(tool); return err == nil }
	regular := func(path string) bool { st, err := os.Stat(path); return err == nil && st.Mode().IsRegular() }
	if has("codex") {
		found = append(found, "codex")
	}
	path, err := claudePath()
	cli := err == nil && regular(path)
	snapshot := regular(filepath.Join(dir, "claude-status.json"))
	if snapshot && (!cli || slices.Contains(current, "claude")) {
		found = append(found, "claude")
	} else if cli {
		found = append(found, "claude-cli")
	}
	if agyCommand(context.Background()).Err == nil {
		found = append(found, "antigravity")
	}
	if has("gh") {
		found = append(found, "copilot")
	}
	// Avoid adding a second, aggregate source to an existing direct setup.
	if runtime.GOOS != "windows" && has("codexbar") && (len(found) == 0 || slices.Contains(current, "codexbar") || len(current) == 0) {
		found = append(found, "codexbar")
	}
	return found
}

// Sources that cannot be detected locally stay selected for as long as they are configured.
var undetectable = []string{"litellm", "typesafe"}

func proposal(current, found []string) []string {
	var next []string
	for _, s := range current {
		if slices.Contains(found, s) || slices.Contains(undetectable, s) {
			next = append(next, s)
		}
	}
	for _, s := range found {
		if s == "codexbar" && len(found) > 1 && !slices.Contains(current, s) {
			continue
		}
		if !slices.Contains(next, s) {
			next = append(next, s)
		}
	}
	return next
}

func sourceLine(list []string) string {
	parts := make([]string, len(list))
	for i, s := range list {
		parts[i] = strconv.Quote(s)
	}
	return "sources = [" + strings.Join(parts, ", ") + "]"
}

var sourcesField = regexp.MustCompile(`(?m)^[ \t]*sources[ \t]*=[ \t]*\[[^\]]*\]`)

func rewriteSources(raw []byte, cfg Config, next []string) ([]byte, error) {
	cfg.Sources = next
	if raw == nil {
		var buf bytes.Buffer
		if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	line := sourceLine(next)
	var updated []byte
	if loc := sourcesField.FindIndex(raw); loc != nil {
		updated = append([]byte{}, raw[:loc[0]]...)
		updated = append(updated, line...)
		updated = append(updated, raw[loc[1]:]...)
	} else {
		updated = append([]byte(line+"\n"), bytes.TrimPrefix(raw, []byte(sourceTemplate))...)
	}
	var checked Config
	checked.Display.Width = 22
	checked.Display.Providers = []string{}
	meta, err := toml.Decode(string(updated), &checked)
	if err != nil || len(meta.Undecoded()) != 0 || !reflect.DeepEqual(cfg, checked) {
		return nil, errors.New("cannot safely edit sources; edit config.toml manually")
	}
	return updated, nil
}

func setupSources(dir string, in io.Reader, out io.Writer, preview bool) (bool, error) {
	file := filepath.Join(dir, "config.toml")
	raw, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	cfg, b := settings(dir, time.Now(), -1, -1)
	current := cfg.Sources
	found := discover(dir, current)
	next := proposal(current, found)
	fmt.Fprintf(out, "Config: %s\nDetected locally (subscriptions and sign-in not checked)\n", file)
	if len(found) == 0 {
		for _, s := range current {
			fmt.Fprintln(out, "  Not detected:", s)
		}
		fmt.Fprintln(out, "No supported CLI or Claude snapshot found. No changes made.")
		fmt.Fprintln(out, setupGuide(dir, runtime.GOOS))
		return false, nil
	}
	labels := map[string]string{"codex": "Codex CLI", "claude-cli": "Claude Code", "claude": "Claude status line snapshot", "antigravity": "Antigravity CLI", "copilot": "GitHub CLI (gh), possible Copilot access", "codexbar": "CodexBar"}
	for i, s := range found {
		fmt.Fprintf(out, "  %d  %s\n", i+1, labels[s])
	}
	fmt.Fprintln(out, sourcesURL)
	if len(cfg.Display.Providers) > 0 {
		fmt.Fprintf(out, "Display filter unchanged: %v\n", cfg.Display.Providers)
	}
	reader := bufio.NewReader(in)
	for {
		fmt.Fprintln(out, sourceLine(next))
		for _, s := range next {
			if !slices.Contains(current, s) {
				fmt.Fprintln(out, "  +", s)
			}
		}
		for _, s := range current {
			if !slices.Contains(next, s) {
				fmt.Fprintln(out, "  -", s)
			}
		}
		if slices.Equal(next, current) {
			fmt.Fprintln(out, "No source changes.")
			if preview || len(found) < 2 {
				return false, nil
			}
		} else if preview {
			fmt.Fprintln(out, "Preview only. Run ai-pace setup to choose and save sources.")
			return false, nil
		}
		if slices.Equal(next, current) {
			fmt.Fprint(out, "Enter source numbers to change the selection, or press Enter to keep it: ")
		} else {
			fmt.Fprint(out, "Save these sources? [y/N] or enter source numbers: ")
		}
		answer, e := reader.ReadString('\n')
		if e != nil {
			return false, nil
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		switch answer {
		case "y", "yes":
			if slices.Equal(next, current) {
				return false, nil
			}
			updated, e := rewriteSources(raw, cfg, next)
			if e != nil {
				return false, e
			}
			latest, e := os.ReadFile(file)
			if (e != nil && !os.IsNotExist(e)) || !reflect.DeepEqual(raw, latest) {
				return false, errors.New("config changed during setup; run ai-pace setup again")
			}
			if raw == nil && b.Spent != nil {
				b.Limit = nil
				save(filepath.Join(dir, "manual.json"), b)
			}
			writeFile(file, updated)
			fmt.Fprintln(out, "Saved. Run ai-pace -refresh to fetch usage.")
			return true, nil
		case "", "n", "no":
			fmt.Fprintln(out, "No changes made.")
			return false, nil
		default:
			var picked []string
			for _, token := range strings.Split(answer, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(token))
				if err != nil || n < 1 || n > len(found) || slices.Contains(picked, found[n-1]) {
					picked = nil
					break
				}
				picked = append(picked, found[n-1])
			}
			if len(picked) == 0 {
				fmt.Fprintln(out, "Invalid selection. No changes made.")
				return false, nil
			}
			for _, s := range current {
				if slices.Contains(undetectable, s) && !slices.Contains(picked, s) {
					picked = append(picked, s)
				}
			}
			next = picked
		}
	}
}
