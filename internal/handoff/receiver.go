package handoff

import (
	"errors"
	"fmt"

	"github.com/jirugenpeak/bifrost/internal/keymap"
	"github.com/jirugenpeak/bifrost/internal/wire"
)

type Pointer interface {
	Move(Point) error
	Button(button int, down bool) error
	Scroll(steps int) error
}

type Keyboard interface {
	Key(scan uint16, down bool) error
}

type Receiver struct {
	Display    Display
	Pointer    Pointer
	Keyboard   Keyboard
	active     bool
	keysActive bool
	held       [2]bool
	keys       map[uint16]struct{}
}

func (r *Receiver) Apply(m wire.Message) error {
	if m.Kind == wire.Enter {
		if r.active {
			return errors.New("pointer already active")
		}
		if m.Keyboard && r.Keyboard == nil {
			return errors.New("keyboard sharing is disabled")
		}
		if err := r.move(m); err != nil {
			return err
		}
		r.active = true
		r.keysActive = m.Keyboard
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
	case wire.Key:
		return r.applyKey(m)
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

func (r *Receiver) applyKey(m wire.Message) error {
	if !r.keysActive {
		return errors.New("keyboard sharing is disabled")
	}
	if !keymap.Supported(m.Scan) {
		return errors.New("unsupported keyboard scan code")
	}
	if _, held := r.keys[m.Scan]; !m.Down && !held {
		return nil
	}
	if err := r.Keyboard.Key(m.Scan, m.Down); err != nil {
		return err
	}
	if m.Down {
		if r.keys == nil {
			r.keys = make(map[uint16]struct{})
		}
		r.keys[m.Scan] = struct{}{}
	} else {
		delete(r.keys, m.Scan)
	}
	return nil
}

func (r *Receiver) move(m wire.Message) error {
	point := Point{m.X, m.Y}
	if !r.Display.contains(point) {
		return errors.New("pointer position outside selected display")
	}
	return r.Pointer.Move(point)
}

// Release runs after the session ends, even when a read or injection fails.
func (r *Receiver) Release() error {
	r.active = false
	r.keysActive = false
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
	for scan := range r.keys {
		err := r.Keyboard.Key(scan, false)
		if err == nil {
			delete(r.keys, scan)
		}
		result = errors.Join(result, err)
	}
	return result
}
