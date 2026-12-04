//go:build !darwin || !cgo

package platform

import (
	"context"
	"errors"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

func SourceDisplay() (handoff.Display, error) {
	return handoff.Display{}, errors.New("source requires macOS with cgo enabled")
}

func ApproveReceiver(bool) (bool, error) {
	_, err := SourceDisplay()
	return false, err
}

func RunSource(context.Context, *handoff.Source) error {
	_, err := SourceDisplay()
	return err
}
