package handoff

import (
	"errors"
	"fmt"

	"github.com/jirugenpeak/cursorbridge/internal/wire"
)

type Pointer interface {
	Move(Point) error
	Button(button int, down bool) error
	Scroll(steps int) error
}

type Receiver struct {
	Display Display
	Pointer Pointer
	active  bool
	held    [2]bool
}

func (r *Receiver) Apply(m wire.Message) error {
	if m.Kind == wire.Enter {
		if r.active {
			return errors.New("pointer already active")
		}
		if err := r.move(m); err != nil {
			return err
		}
		r.active = true
		return nil
	}
	if !r.active {
		return errors.New("input before pointer entry")
	}
	switch m.Kind {
	case wire.Move:
		return r.move(m)
	case wire.Button:
		if m.Button < 0 || m.Button >= len(r.held) {
			return errors.New("invalid mouse button")
		}
		if r.held[m.Button] == m.Down {
			return nil
		}
		if err := r.Pointer.Button(m.Button, m.Down); err != nil {
			return err
		}
		r.held[m.Button] = m.Down
		return nil
	case wire.Wheel:
		if m.Steps == 0 || m.Steps < -120 || m.Steps > 120 {
			return errors.New("invalid scroll delta")
		}
		return r.Pointer.Scroll(m.Steps)
	case wire.Leave:
		return r.Release()
	default:
		return fmt.Errorf("unexpected message %q", m.Kind)
	}
}

func (r *Receiver) move(m wire.Message) error {
	point := Point{m.X, m.Y}
	if !r.Display.contains(point) {
		return errors.New("pointer position outside primary display")
	}
	return r.Pointer.Move(point)
}

// Release runs after the session ends, even when a read or injection fails.
func (r *Receiver) Release() error {
	r.active = false
	var result error
	for button, held := range r.held {
		if held {
			err := r.Pointer.Button(button, false)
			if err == nil {
				r.held[button] = false
			}
			result = errors.Join(result, err)
		}
	}
	return result
}
