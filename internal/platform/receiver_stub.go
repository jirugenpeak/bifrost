//go:build !windows

package platform

import (
	"errors"

	"github.com/jirugenpeak/cursorbridge/internal/handoff"
)

func PrepareReceiver() error {
	return errors.New("receiver requires Windows")
}

func ReceiverPointer() (handoff.Display, handoff.Pointer, error) {
	return handoff.Display{}, nil, PrepareReceiver()
}
