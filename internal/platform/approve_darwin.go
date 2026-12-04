//go:build cgo

package platform

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

static int approvePairing(const char *message) {
    CFStringRef text = CFStringCreateWithCString(NULL, message, kCFStringEncodingUTF8);
    if (text == NULL) return -1;
    CFOptionFlags response = kCFUserNotificationCancelResponse;
    SInt32 status = CFUserNotificationDisplayAlert(
        45, kCFUserNotificationNoteAlertLevel, NULL, NULL, NULL,
        CFSTR("Pair Bifrost"), text, CFSTR("Decline"), CFSTR("Approve Pairing"), NULL, &response
    );
    CFRelease(text);
    if (status != 0) return -1;
    return (response & 0x3) == kCFUserNotificationAlternateResponse;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func ApprovePairing(code string) (bool, error) {
	message := C.CString("Approve only if this entire code matches the one shown in Bifrost on Windows.\n\n" + code)
	defer C.free(unsafe.Pointer(message))
	response := C.approvePairing(message)
	if response < 0 {
		return false, errors.New("could not show the Bifrost pairing approval")
	}
	return response != 0, nil
}
