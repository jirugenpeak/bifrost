//go:build cgo

package platform

/*
#cgo LDFLAGS: -framework ApplicationServices -framework CoreFoundation
#include "mac.h"
*/
import "C"

import (
	"context"
	"errors"
	"runtime"

	"github.com/jirugenpeak/bifrost/internal/handoff"
	"github.com/jirugenpeak/bifrost/internal/keymap"
)

var currentSource *macSource

type macSource struct {
	controller *handoff.Source
	origin     handoff.Point
	escapeHeld bool
}

func keyboardFlag(enabled bool) C.int {
	if enabled {
		return 1
	}
	return 0
}

func ApproveReceiver(keyboard bool) (bool, error) {
	answer := C.cb_approve_receiver(keyboardFlag(keyboard))
	if answer < 0 {
		return false, errors.New("could not show the macOS sharing prompt; use --connect for a manual session")
	}
	return answer == 1, nil
}

func SourceDisplay() (handoff.Display, error) {
	if C.AXIsProcessTrusted() == 0 {
		return handoff.Display{}, errors.New("grant Bifrost Accessibility access in System Settings, then relaunch it")
	}
	screen := C.CGDisplayBounds(C.CGMainDisplayID())
	return handoff.Display{Width: int(screen.size.width), Height: int(screen.size.height)}, nil
}

func RunSource(ctx context.Context, source *handoff.Source) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	screen := C.CGDisplayBounds(C.CGMainDisplayID())
	session := macSource{
		controller: source,
		origin:     handoff.Point{X: int(screen.origin.x), Y: int(screen.origin.y)},
	}
	currentSource = &session
	defer func() { currentSource = nil }()
	if C.cb_start(keyboardFlag(source.KeyboardEnabled())) == 0 {
		return errors.New("could not create the macOS event tap; check Accessibility and Input Monitoring")
	}
	defer C.cb_stop()
	defer func() { session.apply(source.Disconnect()) }()

	if source.KeyboardEnabled() {
		for code := uint16(0); code < 128; code++ {
			scan := keymap.WindowsScan(code)
			if scan != 0 && bool(C.CGEventSourceKeyState(C.kCGEventSourceStateHIDSystemState, C.CGKeyCode(code))) {
				source.Key(scan, true)
			}
		}
	}
	for ctx.Err() == nil && source.Connected() {
		C.cb_tick()
	}
	if ctx.Err() == nil && !session.escapeHeld {
		return errors.New("input tap disabled or send queue full; local control restored")
	}
	return nil
}

func (s *macSource) apply(result handoff.Motion) C.int {
	if p := result.Warp; p != nil {
		C.cb_warp(C.int(p.X+s.origin.X), C.int(p.Y+s.origin.Y))
	}
	if result.Suppress {
		return 1
	}
	return 0
}

//export cbHandle
func cbHandle(kind, a, b, c, d C.int) C.int {
	s := currentSource
	if s == nil {
		return 0
	}
	switch kind {
	case C.CB_MOVE:
		p := handoff.Point{X: int(a) - s.origin.X, Y: int(b) - s.origin.Y}
		delta := handoff.Point{X: int(c), Y: int(d)}
		return s.apply(s.controller.Move(p, delta))
	case C.CB_BUTTON:
		return s.apply(s.controller.Button(int(a), b != 0))
	case C.CB_SCROLL:
		return s.apply(s.controller.Scroll(int(a)))
	case C.CB_KEY:
		return s.apply(s.controller.Key(keymap.WindowsScan(uint16(a)), b != 0))
	case C.CB_ESCAPE:
		if a != 0 && (s.controller.Active() || s.escapeHeld) {
			s.escapeHeld = true
			s.apply(s.controller.Disconnect())
			return 1
		}
		if a == 0 && s.escapeHeld {
			s.escapeHeld = false
			return 1
		}
	case C.CB_DISABLED:
		s.apply(s.controller.Disconnect())
	}
	return 0
}
