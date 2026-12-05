package platform

import (
	"testing"
	"unsafe"

	"github.com/jirugenpeak/bifrost/internal/handoff"
)

func TestAbsoluteMouseMoveMapsVirtualDesktopPixels(t *testing.T) {
	origin := handoff.Point{X: -1920, Y: -200}
	size := handoff.Display{Width: 3840, Height: 1280}
	for _, point := range []handoff.Point{origin, {X: 0, Y: 0}, {X: 1919, Y: 1079}} {
		event, err := absoluteMouseMove(point, origin, size)
		if err != nil {
			t.Fatal(err)
		}
		got := handoff.Point{X: origin.X + int(event.x)*size.Width/65536, Y: origin.Y + int(event.y)*size.Height/65536}
		if got != point || event.flags != mouseMove|virtualDesktop|absoluteMove {
			t.Fatalf("absolute move for %+v mapped to %+v with flags %x", point, got, event.flags)
		}
	}
	if _, err := absoluteMouseMove(handoff.Point{X: 1920, Y: 0}, origin, size); err == nil {
		t.Fatal("accepted a point outside the virtual desktop")
	}
}

func TestInputLayoutOnWindows(t *testing.T) {
	record := input{}
	if unsafe.Sizeof(uintptr(0)) == 8 && (unsafe.Sizeof(record) != 40 || unsafe.Offsetof(record.mouse) != 8) {
		t.Fatalf("Win64 INPUT size or alignment is wrong")
	}
}

func TestKeyboardRecordUsesScanCodeAndExtendedRelease(t *testing.T) {
	if unsafe.Sizeof(keyboardInput{}) > unsafe.Sizeof(mouseInput{}) {
		t.Fatal("keyboard record does not fit in the INPUT union")
	}
	letter := keyboardEvent(0x1e, true)
	if letter.scan != 0x1e || letter.virtualKey != 0 || letter.flags != keyScanCode {
		t.Fatalf("unexpected letter input: %+v", letter)
	}
	release := keyboardEvent(0xe01d, false)
	if release.scan != 0x1d || release.flags != keyScanCode|keyExtended|keyUp {
		t.Fatalf("unexpected extended key release: %+v", release)
	}
}
