package main

import "golang.org/x/sys/windows"

var getClipboardSequence = windows.NewLazySystemDLL("user32.dll").NewProc("GetClipboardSequenceNumber")

func clipboardSequence() uint64 {
	sequence, _, _ := getClipboardSequence.Call()
	return uint64(uint32(sequence))
}
