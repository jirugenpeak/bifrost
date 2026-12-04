//go:build (!darwin || !cgo) && !windows

package main

import (
	"context"
	"errors"
)

var systemClipboard = clipboardAccess{
	sequence: func() uint64 { return 0 },
	read:     func(context.Context) ([]byte, error) { return nil, nil },
	write:    func(context.Context, []byte) error { return errors.New("clipboard sync requires desktop controls") },
}
