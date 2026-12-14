package main

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestProviderConsoleFlags(t *testing.T) {
	cmd := providerCommand(t.Context(), "cmd.exe", "/c", "echo ok")
	attrs := cmd.SysProcAttr
	if attrs == nil || !attrs.HideWindow || attrs.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("unexpected console attributes: %+v", attrs)
	}
	if out, err := cmd.Output(); err != nil || string(out) != "ok\r\n" {
		t.Fatalf("hidden command output = %q, error = %v", out, err)
	}
}
