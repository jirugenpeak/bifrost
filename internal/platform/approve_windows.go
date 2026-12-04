package platform

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var messageBox = user32.NewProc("MessageBoxW")

func ApprovePairing(code string) (bool, error) {
	text, err := windows.UTF16PtrFromString("Approve only if this entire code matches the one shown in Bifrost on the Mac.\n\n" + code)
	if err != nil {
		return false, err
	}
	title, err := windows.UTF16PtrFromString("Pair Bifrost")
	if err != nil {
		return false, err
	}
	const options = 0x4 | 0x20 | 0x100 | 0x10000 // Yes/No, question icon, default No, foreground
	response, _, err := messageBox.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), options)
	runtime.KeepAlive(text)
	runtime.KeepAlive(title)
	if response == 0 {
		return false, fmt.Errorf("show Bifrost pairing approval: %w", err)
	}
	return response == 6, nil // IDYES
}
