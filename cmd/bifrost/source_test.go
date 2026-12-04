package main

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/jirugenpeak/bifrost/internal/handoff"
	"github.com/jirugenpeak/bifrost/internal/platform"
	"github.com/jirugenpeak/bifrost/internal/wire"
)

func TestDeclinedInvitationKeepsPointerLocal(t *testing.T) {
	local, remote := net.Pipe()
	defer local.Close()
	defer remote.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	activity := make(chan wire.Message, 1)
	go func() {
		defer close(activity)
		peer := wire.NewPeer(remote)
		if err := peer.Send(wire.Message{Kind: wire.Beat}); err != nil {
			return
		}
		if message, err := peer.Receive(); err == nil {
			activity <- message
		}
	}()
	display := handoff.Display{Width: 1920, Height: 1080}
	session := receiverSession{peer: wire.NewPeer(local), display: display}
	declined, err := source(ctx, session, platform.Monitor{Display: display}, handoff.Left, false, false, func() (bool, error) {
		select {
		case message := <-activity:
			if message.Kind != wire.Beat {
				return false, fmt.Errorf("unexpected pre-approval message: %q", message.Kind)
			}
			return false, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	})
	if err != nil || !declined {
		t.Fatalf("the invitation should be declined without forwarding input: %v", err)
	}
}
