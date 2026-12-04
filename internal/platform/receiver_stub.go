//go:build !windows

package platform

import (
	"errors"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

func PrepareReceiver() error {
	return errors.New("receiver requires Windows")
}

func receiverMonitors() ([]Monitor, error) { return nil, PrepareReceiver() }

func ReceiverPointer(string) (handoff.Display, handoff.Pointer, error) {
	return handoff.Display{}, nil, PrepareReceiver()
}
