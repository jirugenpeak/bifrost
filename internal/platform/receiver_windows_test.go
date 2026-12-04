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
