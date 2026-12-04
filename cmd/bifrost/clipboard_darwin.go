//go:build cgo

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/NSPasteboard.h>

static uint64_t clipboardSequence(void) {
    @autoreleasepool {
        return (uint64_t)[[NSPasteboard generalPasteboard] changeCount];
    }
}
*/
import "C"

func clipboardSequence() uint64 {
	return uint64(C.clipboardSequence())
}
