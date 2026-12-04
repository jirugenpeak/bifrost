package platform

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

// Monitor describes an independently addressable display in desktop coordinates.
type Monitor struct {
	ID      string
	Display handoff.Display
	Origin  handoff.Point
	Primary bool
}

func Monitors() ([]Monitor, error) {
	if runtime.GOOS == "windows" {
		return receiverMonitors()
	}
	return sourceMonitors()
}

var ErrDisplayUnavailable = errors.New("display unavailable")

func selectMonitor(monitors []Monitor, id string) (Monitor, error) {
	for _, monitor := range monitors {
		if monitor.matches(id) {
			return monitor, nil
		}
	}
	return Monitor{}, fmt.Errorf("%w: %q; run bifrost displays to list active displays", ErrDisplayUnavailable, id)
}

func (m Monitor) matches(id string) bool {
	return (id == "primary" && m.Primary) || strings.EqualFold(m.ID, id)
}

func (m Monitor) desktopPoint(local handoff.Point) handoff.Point {
	return handoff.Point{X: m.Origin.X + local.X, Y: m.Origin.Y + local.Y}
}

func (m Monitor) contains(point handoff.Point) bool {
	x, y := point.X-m.Origin.X, point.Y-m.Origin.Y
	return x >= 0 && x < m.Display.Width && y >= 0 && y < m.Display.Height
}

// edgeExposed checks whether pushing through an edge would reach another
// local monitor. An offset neighbor can cover just part of the edge.
func (m Monitor) edgeExposed(point handoff.Point, side handoff.Side, monitors []Monitor) bool {
	point = m.desktopPoint(point)
	switch side {
	case handoff.Left:
		point.X = m.Origin.X - 1
	case handoff.Right:
		point.X = m.Origin.X + m.Display.Width
	case handoff.Above:
		point.Y = m.Origin.Y - 1
	case handoff.Below:
		point.Y = m.Origin.Y + m.Display.Height
	}
	for _, other := range monitors {
		if other.ID != m.ID && other.contains(point) {
			return false
		}
	}
	return true
}
