//go:build !darwin || !cgo

package platform

import (
	"context"
	"errors"

	"github.com/jirugenpeak/cursorbridge/internal/handoff"
)

func SourceDisplay() (handoff.Display, error) {
	return handoff.Display{}, errors.New("source requires macOS with cgo enabled")
}

func RunSource(context.Context, *handoff.Source) error {
	_, err := SourceDisplay()
	return err
}
