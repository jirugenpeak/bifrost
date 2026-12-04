package wire

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

func TestOutboxKeepsClicksBetweenMoves(t *testing.T) {
	q := NewOutbox()
	button := Message{Kind: Button, Down: true}
	for _, message := range []Message{
		{Kind: Move, X: 1}, {Kind: Move, X: 2}, button, {Kind: Move, X: 3},
	} {
		if !q.Offer(message) {
			t.Fatal("outbox unexpectedly full")
		}
	}
	for _, want := range []Message{{Kind: Move, X: 2}, button, {Kind: Move, X: 3}} {
		select {
		case <-q.ready:
		default:
			t.Fatal("missing notification")
		}
		if got := q.take(); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	if len(q.ready) != 0 {
		t.Fatal("stale notification")
	}
}

func TestSilentPeerExpiresEvenWhenItReadsOurHeartbeats(t *testing.T) {
	local, remote := net.Pipe()
	defer remote.Close()
	peer := NewPeer(local)
	go func() {
		remotePeer := NewPeer(remote)
		for {
			if _, err := remotePeer.Receive(); err != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := peer.Run(ctx, nil, func(Message) error {
		return errors.New("unexpected input")
	})
	if !errors.Is(err, os.ErrDeadlineExceeded) || ctx.Err() != nil {
		t.Fatalf("want peer timeout before context expiry, got %v", err)
	}
}
