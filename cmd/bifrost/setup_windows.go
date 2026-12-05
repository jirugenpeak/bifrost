package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

//go:embed setup_windows.ps1
var setupWindowsScript string

func windowsPowerShell() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}

func openFirewallSetup() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if strings.EqualFold(filepath.Base(dir), "bin") {
		dir = filepath.Dir(dir)
	}
	script := filepath.Join(dir, "scripts", "install-windows-firewall.ps1")
	if _, err := os.Stat(script); err != nil {
		return err
	}
	verb := windows.StringToUTF16Ptr("runas")
	program := windows.StringToUTF16Ptr(windowsPowerShell())
	args := windows.StringToUTF16Ptr(`-NoProfile -File "` + script + `" -Discovery`)
	return windows.ShellExecute(0, verb, program, args, nil, 1)
}

func showSetupWindow(ctx context.Context, title, status string, actions []string) (string, error) {
	data, err := json.Marshal(struct {
		Title   string
		Status  string
		Actions []string
	}{title, status, actions})
	if err != nil {
		return "", err
	}
	encoded := utf16.Encode([]rune(setupWindowsScript))
	script := make([]byte, 2*len(encoded))
	for i, word := range encoded {
		binary.LittleEndian.PutUint16(script[2*i:], word)
	}
	cmd := exec.CommandContext(ctx, windowsPowerShell(), "-NoProfile", "-NonInteractive", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(script))
	cmd.Env = append(os.Environ(), "BIFROST_WINDOW_DATA="+base64.StdEncoding.EncodeToString(data))
	// Suppress the PowerShell console without setting SW_HIDE for the form.
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	output, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok {
		return "", fmt.Errorf("Windows setup window: %w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return strings.TrimSpace(string(output)), err
}
