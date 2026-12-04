package handoff

import (
	"reflect"
	"testing"

	"github.com/jirugenpeak/bifrost/internal/wire"
)

func TestMacShortcutsForwardOnlyPlainMappedChords(t *testing.T) {
	const (
		copyKey     = 0x2e
		pasteKey    = 0x2f
		cutKey      = 0x2d
		locationKey = 0x26
		explorerKey = 0x12
	)
	key := func(scan uint16, down bool) wire.Message {
		return wire.Message{Kind: wire.Key, Scan: scan, Down: down}
	}
	for _, tc := range []struct {
		name        string
		input, want []wire.Message
	}{
		{
			"copy with Command released first",
			[]wire.Message{key(leftWindowsScan, true), key(copyKey, true), key(leftWindowsScan, false), key(copyKey, false)},
			[]wire.Message{key(leftControlScan, true), key(copyKey, true), key(copyKey, false), key(leftControlScan, false)},
		},
		{
			"right Command paste and cut",
			[]wire.Message{key(rightWindowsScan, true), key(pasteKey, true), key(pasteKey, true), key(pasteKey, false), key(cutKey, true), key(cutKey, false), key(rightWindowsScan, false)},
			[]wire.Message{key(leftControlScan, true), key(pasteKey, true), key(pasteKey, false), key(leftControlScan, false), key(leftControlScan, true), key(cutKey, true), key(cutKey, false), key(leftControlScan, false)},
		},
		{
			"address bar",
			[]wire.Message{key(leftWindowsScan, true), key(locationKey, true), key(locationKey, false), key(leftWindowsScan, false)},
			[]wire.Message{key(leftControlScan, true), key(locationKey, true), key(locationKey, false), key(leftControlScan, false)},
		},
		{
			"select all",
			[]wire.Message{key(leftWindowsScan, true), key(scanA, true), key(scanA, false), key(leftWindowsScan, false)},
			[]wire.Message{key(leftControlScan, true), key(scanA, true), key(scanA, false), key(leftControlScan, false)},
		},
		{
			"ordinary Windows chord",
			[]wire.Message{key(leftWindowsScan, true), key(explorerKey, true), key(explorerKey, false), key(leftWindowsScan, false)},
			[]wire.Message{key(leftWindowsScan, true), key(explorerKey, true), key(explorerKey, false), key(leftWindowsScan, false)},
		},
		{
			"standalone Windows key",
			[]wire.Message{key(leftWindowsScan, true), key(leftWindowsScan, false)},
			[]wire.Message{key(leftWindowsScan, true), key(leftWindowsScan, false)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []wire.Message
			display := Display{1001, 801}
			source, err := NewSource(display, display, Left, func(m wire.Message) bool {
				if m.Kind == wire.Key {
					got = append(got, m)
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
			source.EnableKeyboard()
			source.EnableMacShortcuts()
			source.Move(Point{0, 400}, Point{-4, 0})
			source.Move(Point{0, 400}, Point{-4, 0})
			for _, event := range tc.input {
				if !source.Key(event.Scan, event.Down).Suppress {
					t.Fatal("remote key escaped to the Mac")
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("forwarded %v, want %v", got, tc.want)
			}
		})
	}
}
