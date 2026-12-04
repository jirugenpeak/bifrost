package platform

import (
	"testing"
	"unsafe"
)

func TestInputLayoutOnWindows(t *testing.T) {
	record := input{}
	if unsafe.Sizeof(uintptr(0)) == 8 && (unsafe.Sizeof(record) != 40 || unsafe.Offsetof(record.mouse) != 8) {
		t.Fatalf("Win64 INPUT size or alignment is wrong")
	}
}

func TestAbsoluteCoordinateEndpoints(t *testing.T) {
	if normalized(0, 1920) != 0 || normalized(1919, 1920) != 65535 {
		t.Fatal("primary display endpoints did not map to Win32 absolute coordinates")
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
