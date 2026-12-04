package main

import (
	"context"
	"testing"
)

func TestClipboardRejectsUnsolicitedUpdates(t *testing.T) {
	if err := receiveClipboard(t.Context(), false, []byte("unsolicited")); err == nil {
		t.Fatal("received text before clipboard sharing was enabled")
	}
	ctx := context.WithValue(t.Context(), clipboardOptInKey{}, true)
	if err := receiveClipboard(ctx, false, []byte("still unsolicited")); err == nil {
		t.Fatal("accepted text before the paired session agreed to share")
	}
}

func TestClipboardRejectsInvalidPayloadAfterOptIn(t *testing.T) {
	if err := receiveClipboard(t.Context(), true, []byte{'x', 0, 'y'}); err == nil {
		t.Fatal("accepted text with an embedded NUL")
	}
}
