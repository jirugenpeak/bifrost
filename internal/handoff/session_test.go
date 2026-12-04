package handoff

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/jirugenpeak/bifrost/internal/wire"
)

func TestConnectionClosesDuringModifiedDrag(t *testing.T) {
	mac, windows := net.Pipe()
	defer mac.Close()
	defer windows.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	point := Point{1000, 400}
	display := Display{1601, 1001}
	outbox := wire.NewOutbox()
	source, err := NewSource(Display{1001, 801}, display, Right, outbox.Offer)
	if err != nil {
		t.Fatal(err)
	}
	source.EnableKeyboard()
	keyboard := &fakeKeyboard{}
	receiver := Receiver{Display: display, Pointer: &fakePointer{}, Keyboard: keyboard}
	down := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		wire.NewPeer(windows).Run(ctx, nil, func(message wire.Message) error {
			if err := receiver.Apply(message); err != nil {
				return err
			}
			if message.Kind == wire.Button && message.Down {
				close(down)
			}
			return nil
		})
		result <- receiver.Release()
	}()
	sourceDone := make(chan struct{})
	go func() {
		defer close(sourceDone)
		wire.NewPeer(mac).Run(ctx, outbox, func(wire.Message) error { return nil })
	}()

	source.Move(point, Point{4, 0})
	source.Move(point, Point{4, 0})
	source.Key(scanCtrl, true)
	source.Button(0, true)
	select {
	case <-down:
	case <-ctx.Done():
		t.Fatal("receiver never got the press")
	}
	mac.Close()
	select {
	case <-sourceDone:
		source.Disconnect()
	case <-ctx.Done():
		t.Fatal("source never detected loss")
	}
	select {
	case err := <-result:
		if err != nil || receiver.Pointer.(*fakePointer).held[0] {
			t.Fatalf("receiver left the button held: %v", err)
		}
		if len(keyboard.events) != 2 || keyboard.events[0].Scan != scanCtrl ||
			!keyboard.events[0].Down || keyboard.events[1].Scan != scanCtrl || keyboard.events[1].Down {
			t.Fatalf("receiver did not release the modifier: %v", keyboard.events)
		}
	case <-ctx.Done():
		t.Fatal("receiver never released")
	}
	if source.Active() || source.Move(point, Point{}).Suppress {
		t.Fatal("Mac did not restore local control")
	}
}
