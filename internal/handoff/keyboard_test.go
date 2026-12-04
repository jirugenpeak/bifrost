package handoff

import (
	"reflect"
	"testing"

	"github.com/jirugenpeak/bifrost/internal/wire"
)

const (
	scanA    = 0x1e
	scanCtrl = 0x1d
)

type fakeKeyboard struct {
	events []wire.Message
}

func (k *fakeKeyboard) Key(scan uint16, down bool) error {
	k.events = append(k.events, wire.Message{Kind: wire.Key, Scan: scan, Down: down})
	return nil
}

func TestKeyPressAndReleaseStayOnSameDesktop(t *testing.T) {
	display := Display{1001, 801}
	keyboard := &fakeKeyboard{}
	receiver := Receiver{Display: display, Pointer: &fakePointer{}, Keyboard: keyboard}
	source, err := NewSource(display, display, Left, func(m wire.Message) bool {
		if err := receiver.Apply(m); err != nil {
			t.Fatal(err)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	source.EnableKeyboard()
	edge := Point{0, 400}
	outward := Point{-4, 0}
	if source.Key(scanCtrl, true).Suppress {
		t.Fatal("local modifier was suppressed")
	}
	source.Move(edge, outward)
	source.Move(edge, outward)
	if source.Active() || source.Key(scanCtrl, false).Suppress {
		t.Fatal("a modifier held on the Mac crossed to Windows")
	}

	source.Move(edge, outward)
	keys := []wire.Message{
		{Kind: wire.Key, Scan: scanCtrl, Down: true},
		{Kind: wire.Key, Scan: scanA, Down: true},
		{Kind: wire.Key, Scan: scanA, Down: true},
		{Kind: wire.Key, Scan: scanA},
	}
	for _, key := range keys {
		if !source.Key(key.Scan, key.Down).Suppress {
			t.Fatal("remote key leaked to the Mac")
		}
	}
	source.Move(edge, Point{4, 0})
	if !source.Active() {
		t.Fatal("a remote modifier was still held")
	}
	keys = append(keys, wire.Message{Kind: wire.Key, Scan: scanCtrl})
	if !source.Key(scanCtrl, false).Suppress {
		t.Fatal("remote modifier release leaked to the Mac")
	}
	source.Move(edge, Point{4, 0})
	if source.Active() || !reflect.DeepEqual(keyboard.events, keys) {
		t.Fatalf("remote keyboard events = %v, want %v", keyboard.events, keys)
	}
}

func TestReceiverRejectsKeysOutsideAnOptedInCrossing(t *testing.T) {
	key := wire.Message{Kind: wire.Key, Scan: scanA, Down: true}
	keyboard := &fakeKeyboard{}
	for _, allowed := range []bool{false, true} {
		receiver := Receiver{Display: Display{1001, 801}, Pointer: &fakePointer{}, Keyboard: keyboard}
		if err := receiver.Apply(key); err == nil {
			t.Fatal("key accepted before pointer entry")
		}
		if err := receiver.Apply(wire.Message{Kind: wire.Enter, Keyboard: allowed}); err != nil {
			t.Fatal(err)
		}
		invalid := key
		invalid.Scan = 0xe0ff
		if err := receiver.Apply(invalid); err == nil {
			t.Fatal("unknown input scan code accepted")
		}
		if !allowed {
			if err := receiver.Apply(key); err == nil {
				t.Fatal("keyboard accepted during a pointer-only crossing")
			}
		}
	}
	if len(keyboard.events) != 0 {
		t.Fatal("unexpected key injection")
	}
}
