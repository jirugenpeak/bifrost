//go:build cgo

package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func openFirewallSetup() error { return errors.New("firewall setup is only available on Windows") }

func showSetupWindow(ctx context.Context, title, status string, actions []string) (string, error) {
	const script = `on run argv
	set choices to items 3 thru -1 of argv
	set picked to choose from list choices with title (item 1 of argv) with prompt (item 2 of argv) OK button name "Open" cancel button name "Hide"
	if picked is false then return ""
	return item 1 of picked
end run`
	args := append([]string{"-e", script, title, status}, actions...)
	output, err := exec.CommandContext(ctx, "/usr/bin/osascript", args...).Output()
	if exit, ok := err.(*exec.ExitError); ok {
		return "", fmt.Errorf("macOS setup window: %w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return strings.TrimSpace(string(output)), err
}
