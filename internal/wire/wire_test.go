package wire

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"reflect"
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
		if got := q.take(); !reflect.DeepEqual(got, want) {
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

func TestClipboardFramePreservesUTF8AndFollowingInput(t *testing.T) {
	local, remote := net.Pipe()
	defer local.Close()
	defer remote.Close()
	writer, reader := NewPeer(local), NewPeer(remote)
	prefix := []byte("αβ\n🙂\t")
	text := append(bytes.Repeat([]byte{'x'}, MaxClipboardBytes-len(prefix)), prefix...)
	done := make(chan error, 1)
	go func() {
		err := writer.Send(Message{Kind: ClipboardText, Text: text})
		if err == nil {
			err = writer.Send(Message{Kind: Move, X: 21, Y: 54})
		}
		done <- err
	}()
	message, err := reader.Receive()
	if err != nil || message.Kind != ClipboardText || !bytes.Equal(message.Text, text) {
		t.Fatalf("clipboard round trip failed: kind %q, length %d, error %v", message.Kind, len(message.Text), err)
	}
	if err := ValidateClipboardText(message.Text); err != nil {
		t.Fatal(err)
	}
	message, err = reader.Receive()
	if err != nil || message.Kind != Move || message.X != 21 || message.Y != 54 {
		t.Fatalf("subsequent input did not arrive: %+v, %v", message, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestValidateClipboardRejectsUnsupportedText(t *testing.T) {
	for _, text := range [][]byte{nil, {'a', 0, 'b'}, {0xff}, bytes.Repeat([]byte{'x'}, MaxClipboardBytes+1)} {
		if err := ValidateClipboardText(text); err == nil {
			t.Fatalf("accepted invalid clipboard text of length %d", len(text))
		}
	}
}
