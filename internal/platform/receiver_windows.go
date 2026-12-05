package platform

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	sendInput        = user32.NewProc("SendInput")
	setCursorPos     = user32.NewProc("SetCursorPos")
	setDPIContext    = user32.NewProc("SetProcessDpiAwarenessContext")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
)

const (
	leftDown       = 0x0002
	leftUp         = 0x0004
	rightDown      = 0x0008
	rightUp        = 0x0010
	wheel          = 0x0800
	mouseMove      = 0x0001
	virtualDesktop = 0x4000
	absoluteMove   = 0x8000

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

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

type winPointer struct{ windowsMonitor }

var prepareDPI = sync.OnceValue(prepareReceiver)

func PrepareReceiver() error { return prepareDPI() }

func prepareReceiver() error {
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

func ReceiverPointer(id string) (handoff.Display, handoff.Pointer, error) {
	monitors, err := windowsMonitors()
	if err != nil {
		return handoff.Display{}, nil, err
	}
	for _, monitor := range monitors {
		if monitor.matches(id) {
			return monitor.Display, winPointer{monitor}, nil
		}
	}
	return handoff.Display{}, nil, fmt.Errorf("display %q is unavailable; run bifrost displays to list active displays", id)
}

func (p winPointer) CheckDisplay() error {
	if current, ok := readMonitor(p.handle); !ok || current != p.Monitor {
		return fmt.Errorf("Windows display %q changed; select an active display and reconnect", p.ID)
	}
	return nil
}

func (p winPointer) Move(point handoff.Point) error {
	if err := p.CheckDisplay(); err != nil {
		return err
	}
	target := p.desktopPoint(point)
	ok, _, err := setCursorPos.Call(uintptr(int32(target.X)), uintptr(int32(target.Y)))
	if ok != 0 {
		return nil
	}
	origin := handoff.Point{X: systemMetric(smXVirtualScreen), Y: systemMetric(smYVirtualScreen)}
	size := handoff.Display{Width: systemMetric(smCXVirtualScreen), Height: systemMetric(smCYVirtualScreen)}
	event, fallback := absoluteMouseMove(target, origin, size)
	if fallback == nil {
		fallback = inject(event)
	}
	if fallback == nil {
		return nil
	}
	return fmt.Errorf("move cursor: %w", errors.Join(inputError("SetCursorPos", err), fallback))
}

func systemMetric(index uintptr) int {
	value, _, _ := getSystemMetrics.Call(index)
	return int(int32(value))
}

func absoluteMouseMove(target, origin handoff.Point, size handoff.Display) (mouseInput, error) {
	x, y := target.X-origin.X, target.Y-origin.Y
	if x < 0 || x >= size.Width || y < 0 || y >= size.Height {
		return mouseInput{}, errors.New("cursor target is outside the Windows virtual desktop")
	}
	// Aim at the center of the target pixel in the 16-bit coordinate grid.
	normalize := func(offset, length int) int32 {
		return int32((2*int64(offset) + 1) * 65536 / (2 * int64(length)))
	}
	return mouseInput{x: normalize(x, size.Width), y: normalize(y, size.Height), flags: mouseMove | virtualDesktop | absoluteMove}, nil
}

func inputError(operation string, err error) error {
	if err == nil || errors.Is(err, syscall.Errno(0)) {
		return fmt.Errorf("%s failed without a Windows error code", operation)
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func (p winPointer) Button(button int, down bool) error {
	flags := [2][2]uint32{{leftUp, leftDown}, {rightUp, rightDown}}
	state := 0
	if down {
		if err := p.CheckDisplay(); err != nil {
			return err
		}
		state = 1
	}
	return inject(mouseInput{flags: flags[button][state]})
}

func (p winPointer) Scroll(steps int) error {
	if err := p.CheckDisplay(); err != nil {
		return err
	}
	// Use three quarters of a Windows wheel notch (120) for each remote step.
	const wheelDelta = 90
	return inject(mouseInput{flags: wheel, data: uint32(int32(steps * wheelDelta))})
}

func (p winPointer) Key(scan uint16, down bool) error {
	if down {
		if err := p.CheckDisplay(); err != nil {
			return err
		}
	}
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
		return inputError(fmt.Sprintf("SendInput inserted %d of 1 events", result), err)
	}
	return nil
}
