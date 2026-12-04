package platform

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	sendInput        = user32.NewProc("SendInput")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
	setDPIContext    = user32.NewProc("SetProcessDpiAwarenessContext")
)

const (
	move      = 0x0001
	leftDown  = 0x0002
	leftUp    = 0x0004
	rightDown = 0x0008
	rightUp   = 0x0010
	wheel     = 0x0800
	absolute  = 0x8000

	inputKeyboard = 1
	keyExtended   = 0x0001
	keyUp         = 0x0002
	keyScanCode   = 0x0008
)

type mouseInput struct {
	x, y              int32
	data, flags, time uint32
	extraInfo         uintptr
}

type keyboardInput struct {
	virtualKey, scan uint16
	flags, time      uint32
	extraInfo        uintptr
}

// The MOUSEINPUT member is the largest alternative in the Win32 INPUT union.
// Go's native alignment supplies the padding before and inside this member.
type input struct {
	kind  uint32
	mouse mouseInput
}

type winPointer struct{ display handoff.Display }

func PrepareReceiver() error {
	const perMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	if err := setDPIContext.Find(); err != nil {
		return fmt.Errorf("Windows 10 or later with Per-Monitor V2 support is required: %w", err)
	}
	result, _, err := setDPIContext.Call(perMonitorAwareV2)
	if result == 0 {
		return fmt.Errorf("set Per-Monitor V2 DPI awareness: %w", err)
	}
	return nil
}

func ReceiverPointer() (handoff.Display, handoff.Pointer, error) {
	width, _, _ := getSystemMetrics.Call(0)  // SM_CXSCREEN
	height, _, _ := getSystemMetrics.Call(1) // SM_CYSCREEN
	display := handoff.Display{Width: int(width), Height: int(height)}
	if !display.Valid() {
		return display, nil, fmt.Errorf("invalid primary display dimensions")
	}
	return display, winPointer{display}, nil
}

func normalized(position, size int) int32 {
	return int32((int64(position)*65535 + int64(size-1)/2) / int64(size-1))
}

func (p winPointer) Move(point handoff.Point) error {
	return inject(mouseInput{
		x:     normalized(point.X, p.display.Width),
		y:     normalized(point.Y, p.display.Height),
		flags: move | absolute,
	})
}

func (p winPointer) Button(button int, down bool) error {
	flags := [2][2]uint32{{leftUp, leftDown}, {rightUp, rightDown}}
	state := 0
	if down {
		state = 1
	}
	return inject(mouseInput{flags: flags[button][state]})
}

func (p winPointer) Scroll(steps int) error {
	const wheelDelta = 120
	return inject(mouseInput{flags: wheel, data: uint32(int32(steps * wheelDelta))})
}

func (p winPointer) Key(scan uint16, down bool) error {
	record := input{kind: inputKeyboard}
	// The union starts at mouse. Write KEYBDINPUT into that aligned storage.
	*(*keyboardInput)(unsafe.Pointer(&record.mouse)) = keyboardEvent(scan, down)
	return sendRecord(&record)
}

func keyboardEvent(scan uint16, down bool) keyboardInput {
	event := keyboardInput{scan: scan & 0xff, flags: keyScanCode}
	if scan>>8 == 0xe0 {
		event.flags |= keyExtended
	}
	if !down {
		event.flags |= keyUp
	}
	return event
}

func inject(mouse mouseInput) error {
	record := input{mouse: mouse}
	return sendRecord(&record)
}

func sendRecord(record *input) error {
	result, _, err := sendInput.Call(1, uintptr(unsafe.Pointer(record)), unsafe.Sizeof(*record))
	runtime.KeepAlive(record)
	if result != 1 {
		return fmt.Errorf("SendInput inserted %d of 1 events: %w", result, err)
	}
	return nil
}
