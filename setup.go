package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const sourcesURL = "https://github.com/koizuka/ai-pace#sources"
const sourcesExample = `sources = ["codex", "claude-cli", "copilot", "antigravity"]`

const sourceTemplate = `# Uncomment the next line and keep only the sources you use.
# ` + sourcesExample + `
# Keep sources above [display]. Sign in to the corresponding CLIs first.
# ` + sourcesURL + `

`

func setupGuide(dir, goos string) string {
	path := filepath.Join(dir, "config.toml")
	edit := "Open " + path
	run := "ai-pace -refresh"
	if goos == "windows" {
		run = `.\ai-pace.exe -refresh`
		if exe, err := os.Executable(); err == nil && strings.EqualFold(filepath.Ext(exe), ".exe") {
			run = "& '" + strings.ReplaceAll(exe, "'", "''") + "' -refresh"
		}
		edit = "notepad '" + strings.ReplaceAll(path, "'", "''") + "'"
	}
	return fmt.Sprintf(`Run ai-pace setup to detect local CLIs, or configure sources manually.

1. Edit your configuration
   %s
2. Add this line above [display]. Keep only the services you use.
   %s
3. Save the file and run
   %s

Source requirements and examples
%s`, edit, sourcesExample, run, sourcesURL)
}

func needsSetup(cfg Config, goos string) bool {
	if len(cfg.Sources) > 0 {
		return false
	}
	if goos == "windows" {
		return true
	}
	_, err := exec.LookPath("codexbar")
	return err != nil
}
