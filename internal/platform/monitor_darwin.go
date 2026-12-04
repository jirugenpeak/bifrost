//go:build cgo

package platform

/*
#include <ApplicationServices/ApplicationServices.h>
*/
import "C"

import (
	"errors"
	"strconv"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

func sourceMonitors() ([]Monitor, error) {
	var count C.uint32_t
	if C.CGGetActiveDisplayList(0, nil, &count) != C.kCGErrorSuccess || count == 0 {
		return nil, errors.New("could not list active macOS displays")
	}
	ids := make([]C.CGDirectDisplayID, int(count))
	if C.CGGetActiveDisplayList(count, &ids[0], &count) != C.kCGErrorSuccess {
		return nil, errors.New("could not read active macOS displays")
	}
	primary := C.CGMainDisplayID()
	monitors := make([]Monitor, 0, int(count))
	for _, id := range ids[:int(count)] {
		if id != primary && C.CGDisplayIsInMirrorSet(id) != 0 {
			continue
		}
		screen := C.CGDisplayBounds(id)
		display := handoff.Display{Width: int(screen.size.width), Height: int(screen.size.height)}
		if !display.Valid() {
			continue
		}
		monitors = append(monitors, Monitor{
			ID:      strconv.FormatUint(uint64(id), 10),
			Display: display,
			Origin:  handoff.Point{X: int(screen.origin.x), Y: int(screen.origin.y)},
			Primary: id == primary,
		})
	}
	return monitors, nil
}
