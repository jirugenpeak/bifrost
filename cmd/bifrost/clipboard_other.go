//go:build (!darwin || !cgo) && !windows

package main

import (
	"context"
	"errors"
)

var errNoClipboard = errors.New("clipboard sharing requires the macOS or Windows desktop controls")

func readClipboardText(context.Context) ([]byte, error) { return nil, errNoClipboard }
func writeClipboardText(context.Context, []byte) error  { return errNoClipboard }
