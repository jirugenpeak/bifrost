package handoff

import (
	"fmt"

	"github.com/jirugenpeak/bifrost/internal/wire"
)

type Side string

const (
	Right Side = "right"
	Left  Side = "left"
	Above Side = "above"
	Below Side = "below"
)

// EdgeSpan measures the connected portion of an edge in ten-thousandths.
type EdgeSpan struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

const FullEdge = 10000

func (s EdgeSpan) Valid() bool { return s.Start >= 0 && s.Start < s.End && s.End <= FullEdge }

func (s EdgeSpan) pixels(size int) (int, int) {
	return scale(s.Start, FullEdge+1, size), scale(s.End, FullEdge+1, size)
}

func mapEdge(offset, fromSize, toSize int, from, to EdgeSpan) int {
	start, end := from.pixels(fromSize)
	targetStart, targetEnd := to.pixels(toSize)
	if start == end {
		return (targetStart + targetEnd) / 2
	}
	return targetStart + scale(offset-start, end-start+1, targetEnd-targetStart+1)
}

type Point struct{ X, Y int }
type Display struct{ Width, Height int }

func (d Display) Valid() bool {
	return d.Width >= 2 && d.Width <= 32768 && d.Height >= 2 && d.Height <= 32768
}

func (d Display) contains(p Point) bool {
	return p.X >= 0 && p.X < d.Width && p.Y >= 0 && p.Y < d.Height
}

type Motion struct {
	Suppress bool
	Warp     *Point
}

// Source is driven by the Mac event loop. Offer must never block and reports
// whether the ordered queue accepted the message.
type Source struct {
	local, remote                 Display
	side                          Side
	localSpan, remoteSpan         EdgeSpan
	offer                         func(wire.Message) bool
	entryAllowed                  func(Point) bool
	connected, active, needsInset bool
	pressed, suppressRelease      uint8
	keys                          map[uint16]struct{}
	shortcuts                     *macShortcuts
	position, parked              Point
	atEntryEdge                   bool
}

func NewSource(local, remote Display, side Side, offer func(wire.Message) bool) (*Source, error) {
	if !local.Valid() || !remote.Valid() {
		return nil, fmt.Errorf("invalid display dimensions")
	}
	switch side {
	case Right, Left, Above, Below:
	default:
		return nil, fmt.Errorf("invalid placement %q", side)
	}
	whole := EdgeSpan{End: FullEdge}
	return &Source{local: local, remote: remote, side: side, localSpan: whole, remoteSpan: whole, offer: offer, connected: true}, nil
}

// SetEdgeSpans sets the linked segments before driving the source.
func (s *Source) SetEdgeSpans(local, remote EdgeSpan) {
	s.localSpan, s.remoteSpan = local, remote
}

func (s *Source) onSpan(p Point, display Display, span EdgeSpan) bool {
	offset, size := p.Y, display.Height
	if s.side == Above || s.side == Below {
		offset, size = p.X, display.Width
	}
	start, end := span.pixels(size)
	return offset >= start && offset <= end
}

// SetEntryFilter reserves edge segments that lead to another local display.
func (s *Source) SetEntryFilter(filter func(Point) bool) { s.entryAllowed = filter }

func (s *Source) Active() bool    { return s.active }
func (s *Source) Connected() bool { return s.connected }

func (s *Source) EnableKeyboard()       { s.keys = make(map[uint16]struct{}) }
func (s *Source) KeyboardEnabled() bool { return s.keys != nil }

func (s *Source) EnableMacShortcuts() { s.shortcuts = newMacShortcuts() }

func (s *Source) gestureHeld() bool {
	return s.pressed != 0 || len(s.keys) != 0
}

func (s *Source) Key(scan uint16, down bool) Motion {
	if !s.KeyboardEnabled() || scan == 0 {
		return Motion{}
	}
	_, wasDown := s.keys[scan]
	if down {
		s.keys[scan] = struct{}{}
	} else {
		delete(s.keys, scan)
	}
	if !s.active {
		return Motion{}
	}
	if s.shortcuts != nil && (down || wasDown) {
		if !s.shortcuts.forward(s, scan, down) {
			return s.Disconnect()
		}
		return Motion{Suppress: true}
	}
	if (down || wasDown) && !s.sendKey(scan, down) {
		return s.Disconnect()
	}
	return Motion{Suppress: true}
}

func (s *Source) sendKey(scan uint16, down bool) bool {
	return s.offer(wire.Message{Kind: wire.Key, Scan: scan, Down: down})
}

func scale(position, fromSize, toSize int) int {
	position = min(max(position, 0), fromSize-1)
	return (position*(toSize-1) + (fromSize-1)/2) / (fromSize - 1)
}

func (s *Source) edgeDistance(p Point) int {
	switch s.side {
	case Right:
		return s.local.Width - 1 - p.X
	case Left:
		return p.X
	case Above:
		return p.Y
	default:
		return s.local.Height - 1 - p.Y
	}
}

func (s *Source) outward(delta Point) bool {
	switch s.side {
	case Right:
		return delta.X > 0
	case Left:
		return delta.X < 0
	case Above:
		return delta.Y < 0
	default:
		return delta.Y > 0
	}
}

func (s *Source) entry(p Point) Point {
	x := mapEdge(p.X, s.local.Width, s.remote.Width, s.localSpan, s.remoteSpan)
	y := mapEdge(p.Y, s.local.Height, s.remote.Height, s.localSpan, s.remoteSpan)
	switch s.side {
	case Right:
		return Point{min(2, s.remote.Width-1), y}
	case Left:
		return Point{max(0, s.remote.Width-3), y}
	case Above:
		return Point{x, max(0, s.remote.Height-3)}
	default:
		return Point{x, min(2, s.remote.Height-1)}
	}
}

func (s *Source) crossesBack(p Point) bool {
	switch s.side {
	case Right:
		return p.X < 0
	case Left:
		return p.X >= s.remote.Width
	case Above:
		return p.Y >= s.remote.Height
	default:
		return p.Y < 0
	}
}

func (s *Source) returnPoint() Point {
	x := mapEdge(s.position.X, s.remote.Width, s.local.Width, s.remoteSpan, s.localSpan)
	y := mapEdge(s.position.Y, s.remote.Height, s.local.Height, s.remoteSpan, s.localSpan)
	switch s.side {
	case Right:
		return Point{max(0, s.local.Width-3), y}
	case Left:
		return Point{min(2, s.local.Width-1), y}
	case Above:
		return Point{x, min(2, s.local.Height-1)}
	default:
		return Point{x, max(0, s.local.Height-3)}
	}
}

func (s *Source) Move(p, delta Point) Motion {
	if !s.connected {
		return Motion{}
	}
	if !s.active {
		if !s.local.contains(p) {
			s.atEntryEdge = false
			return Motion{}
		}
		distance := s.edgeDistance(p)
		if distance >= 8 {
			s.needsInset = false
		}
		wasAtEdge := s.atEntryEdge
		s.atEntryEdge = distance <= 1 && s.onSpan(p, s.local, s.localSpan) && (s.entryAllowed == nil || s.entryAllowed(p))
		if !s.atEntryEdge || s.needsInset || !wasAtEdge || !s.outward(delta) || s.gestureHeld() {
			return Motion{}
		}
		target := s.entry(p)
		if !s.offer(wire.Message{Kind: wire.Enter, X: target.X, Y: target.Y, Keyboard: s.KeyboardEnabled()}) {
			return s.Disconnect()
		}
		s.active = true
		s.position, s.parked = target, p
		return Motion{Suppress: true, Warp: &s.parked}
	}

	target := Point{s.position.X + delta.X, s.position.Y + delta.Y}
	s.position = Point{
		min(max(target.X, 0), s.remote.Width-1),
		min(max(target.Y, 0), s.remote.Height-1),
	}
	if !s.gestureHeld() && s.crossesBack(target) && s.onSpan(s.position, s.remote, s.remoteSpan) {
		return s.returnHome()
	}
	if !s.offer(wire.Message{Kind: wire.Move, X: s.position.X, Y: s.position.Y}) {
		return s.Disconnect()
	}
	if s.parked != p {
		return Motion{Suppress: true, Warp: &s.parked}
	}
	return Motion{Suppress: true}
}

func (s *Source) Button(button int, down bool) Motion {
	bit := uint8(1 << button)
	if down {
		s.pressed |= bit
	} else {
		s.pressed &^= bit
		if s.suppressRelease&bit != 0 {
			s.suppressRelease &^= bit
			return Motion{Suppress: true}
		}
	}
	if !s.active {
		return Motion{}
	}
	if down && s.shortcuts != nil && !s.shortcuts.flushCommands(s) {
		return s.Disconnect()
	}
	if button < 2 && !s.offer(wire.Message{Kind: wire.Button, Button: button, Down: down}) {
		return s.Disconnect()
	}
	return Motion{Suppress: true}
}

func (s *Source) Scroll(verticalSteps int) Motion {
	if !s.active {
		return Motion{}
	}
	steps := min(max(verticalSteps, -120), 120)
	if steps != 0 && !s.offer(wire.Message{Kind: wire.Wheel, Steps: steps}) {
		return s.Disconnect()
	}
	return Motion{Suppress: true}
}

func (s *Source) returnHome() Motion {
	if !s.active {
		return Motion{}
	}
	if !s.offer(wire.Message{Kind: wire.Leave}) {
		return s.Disconnect()
	}
	return s.recover()
}

func (s *Source) Disconnect() Motion {
	s.connected = false
	return s.recover()
}

func (s *Source) recover() Motion {
	if !s.active {
		return Motion{}
	}
	target := s.returnPoint()
	s.active, s.needsInset, s.atEntryEdge = false, true, false
	s.suppressRelease |= s.pressed
	return Motion{Suppress: true, Warp: &target}
}
