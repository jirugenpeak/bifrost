package platform

import (
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

var (
	enumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	getMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	collectMonitor      = windows.NewCallback(func(handle, _, _ uintptr, list *[]windowsMonitor) uintptr {
		if monitor, ok := readMonitor(handle); ok {
			*list = append(*list, windowsMonitor{Monitor: monitor, handle: handle})
		}
		return 1
	})
)

type windowsMonitor struct {
	Monitor
	handle uintptr
}

type monitorRect struct{ left, top, right, bottom int32 }

type monitorInfo struct {
	size   uint32
	bounds monitorRect
	work   monitorRect
	flags  uint32
	device [32]uint16
}

func readMonitor(handle uintptr) (Monitor, bool) {
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	ok, _, _ := getMonitorInfo.Call(handle, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return Monitor{}, false
	}
	bounds := info.bounds
	monitor := Monitor{
		ID:      strings.TrimPrefix(windows.UTF16ToString(info.device[:]), `\\.\`),
		Display: handoff.Display{Width: int(bounds.right) - int(bounds.left), Height: int(bounds.bottom) - int(bounds.top)},
		Origin:  handoff.Point{X: int(bounds.left), Y: int(bounds.top)},
		Primary: info.flags&1 != 0, // MONITORINFOF_PRIMARY
	}
	return monitor, monitor.ID != "" && monitor.Display.Valid()
}

func windowsMonitors() ([]windowsMonitor, error) {
	var monitors []windowsMonitor
	var pin runtime.Pinner
	pin.Pin(&monitors)
	defer pin.Unpin()
	ok, _, err := enumDisplayMonitors.Call(0, 0, collectMonitor, uintptr(unsafe.Pointer(&monitors)))
	if ok == 0 {
		return nil, fmt.Errorf("list Windows monitors: %w", err)
	}
	return monitors, nil
}

func receiverMonitors() ([]Monitor, error) {
	if err := PrepareReceiver(); err != nil {
		return nil, err
	}
	native, err := windowsMonitors()
	if err != nil {
		return nil, err
	}
	list := make([]Monitor, 0, len(native))
	for _, monitor := range native {
		list = append(list, monitor.Monitor)
	}
	return list, nil
}
