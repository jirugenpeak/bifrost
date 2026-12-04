//go:build (darwin && cgo) || windows

package main

import (
	"context"
	"errors"

	"golang.design/x/clipboard"
)

func readClipboardText(ctx context.Context) ([]byte, error) {
	if err := clipboard.Init(); err != nil {
		return nil, err
	}
	sensitive, err := clipboard.Sensitive(ctx)
	if err != nil {
		return nil, err
	}
	if sensitive {
		return nil, errors.New("clipboard is marked sensitive")
	}
	text, err := clipboard.Read(ctx, clipboard.FmtText)
	if err != nil {
		return nil, err
	}
	sensitive, err = clipboard.Sensitive(ctx)
	if err != nil {
		return nil, err
	}
	if sensitive {
		return nil, errors.New("clipboard is marked sensitive")
	}
	return text, nil
}

func writeClipboardText(ctx context.Context, text []byte) error {
	if err := clipboard.Init(); err != nil {
		return err
	}
	_, err := clipboard.Write(ctx, clipboard.FmtText, text)
	return err
}
