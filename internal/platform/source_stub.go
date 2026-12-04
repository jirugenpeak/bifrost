//go:build !darwin || !cgo

package platform

import (
	"context"
	"errors"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

var errNoSource = errors.New("source requires macOS with cgo enabled")

func sourceMonitors() ([]Monitor, error) { return nil, errNoSource }

func SourceDisplay(string) (Monitor, error) { return Monitor{}, errNoSource }

func ApproveReceiver(bool) (bool, error) {
	return false, errNoSource
}

func RunSource(context.Context, *handoff.Source, Monitor, handoff.Side) error {
	return errNoSource
}
