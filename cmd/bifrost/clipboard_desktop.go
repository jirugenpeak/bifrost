//go:build (darwin && cgo) || windows

package main

import (
	"context"
	"errors"

	"golang.design/x/clipboard"
)

// Tag a write alongside the text so a native change it triggers is never sent
// back. Normal copy operations from other apps replace the tag.
var bifrostClipboardFormat = clipboard.Register("application/x-bifrost-remote-copy")

var systemClipboard = clipboardAccess{
	sequence: clipboardSequence,
	read:     readClipboardText,
	write:    writeClipboardText,
}

func readClipboardText(ctx context.Context) ([]byte, error) {
	if err := clipboard.Init(); err != nil {
		return nil, err
	}
	sensitive, err := clipboard.Sensitive(ctx)
	if err != nil || sensitive {
		return nil, err
	}
	if _, err := clipboard.Read(ctx, bifrostClipboardFormat); !errors.Is(err, clipboard.ErrNoData) {
		return nil, err
	}
	text, err := clipboard.Read(ctx, clipboard.FmtText)
	if errors.Is(err, clipboard.ErrNoData) {
		return nil, nil
	}
	return text, err
}

func writeClipboardText(ctx context.Context, text []byte) error {
	if err := clipboard.Init(); err != nil {
		return err
	}
	_, err := clipboard.WriteAll(ctx,
		clipboard.Item{Format: clipboard.FmtText, Bytes: text},
		clipboard.Item{Format: bifrostClipboardFormat, Bytes: []byte{1}},
	)
	return err
}
