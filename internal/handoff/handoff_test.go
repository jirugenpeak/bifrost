package handoff

import (
	"reflect"
	"testing"

	"github.com/jirugenpeak/bifrost/internal/wire"
)

type fakePointer struct {
	at      Point
	buttons []wire.Message
	held    [2]bool
}

func (p *fakePointer) Move(at Point) error {
	p.at = at
	return nil
}

func (p *fakePointer) Button(button int, down bool) error {
	p.held[button] = down
	p.buttons = append(p.buttons, wire.Message{Kind: wire.Button, Button: button, Down: down})
	return nil
}

func (*fakePointer) Scroll(int) error { return nil }

func TestRoundTripOnEveryEdge(t *testing.T) {
	tests := []struct {
		side                        Side
		edge, outward, target, back Point
	}{
		{Right, Point{1000, 400}, Point{4, 0}, Point{2, 600}, Point{998, 400}},
		{Left, Point{0, 400}, Point{-4, 0}, Point{1198, 600}, Point{2, 400}},
		{Above, Point{500, 0}, Point{0, -4}, Point{600, 1198}, Point{500, 2}},
		{Below, Point{500, 800}, Point{0, 4}, Point{600, 2}, Point{500, 798}},
	}
	for _, tc := range tests {
		t.Run(string(tc.side), func(t *testing.T) {
			local, remote := Display{1001, 801}, Display{1201, 1201}
			pointer := &fakePointer{}
			receiver := Receiver{Display: remote, Pointer: pointer}
			source, err := NewSource(local, remote, tc.side, func(m wire.Message) bool {
				if err := receiver.Apply(m); err != nil {
					t.Fatal(err)
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
			if source.Move(tc.edge, tc.outward).Suppress {
				t.Fatal("crossed on initial edge contact")
			}
			if !source.Move(tc.edge, tc.outward).Suppress || pointer.at != tc.target {
				t.Fatalf("entry position = %v, want %v", pointer.at, tc.target)
			}
			localClicks := 0
			if !source.Button(0, true).Suppress {
				localClicks++
			}
			if !source.Button(0, false).Suppress {
				localClicks++
			}
			wantClick := []wire.Message{{Kind: wire.Button, Down: true}, {Kind: wire.Button}}
			if localClicks != 0 || !reflect.DeepEqual(pointer.buttons, wantClick) {
				t.Fatalf("clicks reached Mac %d times, Windows got %v", localClicks, pointer.buttons)
			}
			motion := source.Move(tc.edge, Point{-tc.outward.X, -tc.outward.Y})
			if motion.Warp == nil || *motion.Warp != tc.back || source.Active() {
				t.Fatalf("return = %+v, want warp to %v", motion, tc.back)
			}
			if source.Move(tc.edge, tc.outward).Suppress {
				t.Fatal("bounced straight back to peer")
			}
		})
	}
}

func TestDisconnectDuringDrag(t *testing.T) {
	pointer := &fakePointer{}
	receiver := Receiver{Display: Display{1601, 1001}, Pointer: pointer}
	source, err := NewSource(Display{1001, 801}, receiver.Display, Right, func(m wire.Message) bool {
		return receiver.Apply(m) == nil
	})
	if err != nil {
		t.Fatal(err)
	}
	edge := Point{1000, 400}
	source.Move(edge, Point{4, 0})
	source.Move(edge, Point{4, 0})
	source.Button(0, true)
	if !source.Active() || !pointer.held[0] {
		t.Fatal("expected a held remote drag")
	}
	if result := source.Move(edge, Point{-8, 0}); !result.Suppress || !source.Active() || pointer.at.X != 0 {
		t.Fatal("edge crossing interrupted the drag instead of keeping it on Windows")
	}
	recovered := source.Disconnect()
	if recovered.Warp == nil || *recovered.Warp != (Point{998, 400}) || source.Active() {
		t.Fatalf("did not recover at the Mac edge: %+v", recovered)
	}
	if err := receiver.Release(); err != nil || pointer.held[0] {
		t.Fatalf("remote release failed: %v", err)
	}
	if source.Move(edge, Point{}).Suppress {
		t.Fatal("local movement still suppressed")
	}
	if !source.Button(0, false).Suppress {
		t.Fatal("release leaked after remote press")
	}
	if source.Button(0, true).Suppress {
		t.Fatal("subsequent local click suppressed")
	}
}

func TestFullQueueRestoresLocalControl(t *testing.T) {
	messageCount := 0
	source, err := NewSource(Display{101, 81}, Display{121, 121}, Right, func(wire.Message) bool {
		messageCount++
		return messageCount == 1
	})
	if err != nil {
		t.Fatal(err)
	}
	edge := Point{100, 40}
	source.Move(edge, Point{4, 0})
	source.Move(edge, Point{4, 0})
	failedClick := source.Button(0, true)
	if !failedClick.Suppress || failedClick.Warp == nil || source.Active() || source.Connected() {
		t.Fatalf("failed click did not restore local mode safely: %+v", failedClick)
	}
}

func TestSourceCrossesOnlyThroughSelectedExposedEdge(t *testing.T) {
	var messages []wire.Message
	source, err := NewSource(Display{101, 101}, Display{151, 201}, Left, func(message wire.Message) bool {
		messages = append(messages, message)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	source.SetEntryFilter(func(point Point) bool { return point.Y >= 50 })

	outward := Point{-4, 0}
	source.Move(Point{0, 25}, outward)
	source.Move(Point{0, 25}, outward)
	source.Move(Point{-1, 75}, outward)
	source.Move(Point{0, 101}, outward)
	if motion := source.Move(Point{0, 75}, outward); motion.Suppress || len(messages) != 0 {
		t.Fatalf("blocked or out-of-bounds move initiated a crossing: %v", messages)
	}

	motion := source.Move(Point{0, 75}, outward)
	if !motion.Suppress || len(messages) != 1 || messages[0].Kind != wire.Enter || messages[0].Y != 150 {
		t.Fatalf("expected entry at 75%% of the Windows height, got %v", messages)
	}
	motion = source.Move(Point{0, 75}, Point{5, 0})
	if motion.Warp == nil || motion.Warp.Y != 75 || source.Active() {
		t.Fatalf("expected return at the same relative height, got %+v", motion)
	}
}

func TestSourceUsesArrangedOverlapInBothDirections(t *testing.T) {
	var entry wire.Message
	source, err := NewSource(Display{101, 101}, Display{151, 201}, Right, func(message wire.Message) bool {
		if message.Kind == wire.Enter {
			entry = message
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	source.SetEdgeSpans(EdgeSpan{Start: 2500, End: 7500}, EdgeSpan{Start: 5000, End: FullEdge})

	outward := Point{4, 0}
	for range 2 {
		if source.Move(Point{100, 20}, outward).Suppress {
			t.Fatal("pointer entered outside the arranged overlap")
		}
	}
	source.Move(Point{100, 50}, outward)
	if !source.Move(Point{100, 50}, outward).Suppress || entry.Y != 150 {
		t.Fatalf("unexpected entry in remote overlap: %+v", entry)
	}

	source.Move(Point{100, 50}, Point{X: -5, Y: -75})
	if !source.Active() {
		t.Fatal("pointer returned through a Windows edge segment outside the overlap")
	}
	result := source.Move(Point{100, 50}, Point{X: -5, Y: 75})
	if result.Warp == nil || result.Warp.Y != 50 || source.Active() {
		t.Fatalf("unexpected return from remote overlap: %+v", result)
	}
}
