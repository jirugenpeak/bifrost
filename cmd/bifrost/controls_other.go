//go:build (!darwin || !cgo) && !windows

package main

import (
	"context"
	"errors"
)

func controls(_ context.Context, _ []string) error {
	return errors.New("desktop controls require macOS with cgo or Windows")
}
