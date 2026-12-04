package main

import (
	"context"
	"testing"

	"github.com/jirugenpeak/bifrost/internal/wire"
)

type testClipboard struct {
	generation uint64
	text       string
	marked     bool
}

func (clipboard *testClipboard) copy(text string) {
	clipboard.generation++
	clipboard.text, clipboard.marked = text, false
}

func (clipboard *testClipboard) access() clipboardAccess {
	return clipboardAccess{
		sequence: func() uint64 { return clipboard.generation },
		read: func(context.Context) ([]byte, error) {
			if clipboard.marked {
				return nil, nil
			}
			return []byte(clipboard.text), nil
		},
		write: func(_ context.Context, text []byte) error {
			clipboard.copy(string(text))
			clipboard.marked = true
			return nil
		},
	}
}

func TestClipboardSyncRoundTripWithoutEcho(t *testing.T) {
	ctx := t.Context()
	mac := &testClipboard{text: "previous Mac clipboard"}
	win := &testClipboard{text: "previous Windows clipboard"}
	var macUpdate, winUpdate wire.Message
	macSync := newClipboardSync(mac.access(), func(m wire.Message) bool { macUpdate = m; return true }, true)
	winSync := newClipboardSync(win.access(), func(m wire.Message) bool { winUpdate = m; return true }, false)
	macSync.capture(ctx)
	winSync.capture(ctx)
	if macSync.revision != 0 || winSync.revision != 0 {
		t.Fatal("existing clipboard was sent at startup")
	}
	mac.copy("new Mac copy ✓")
	macSync.capture(ctx)
	if err := winSync.receive(ctx, macUpdate); err != nil {
		t.Fatal(err)
	}
	winSync.capture(ctx)
	if win.text != "new Mac copy ✓" || winSync.revision != 1 {
		t.Fatalf("Windows did not receive the copy without echoing it: %+v", win)
	}
	win.copy("new Windows copy 🙂")
	winSync.capture(ctx)
	if err := macSync.receive(ctx, winUpdate); err != nil {
		t.Fatal(err)
	}
	macSync.capture(ctx)
	if mac.text != "new Windows copy 🙂" || macSync.revision != 2 {
		t.Fatalf("Mac did not receive the copy without echoing it: %+v", mac)
	}
}

func TestClipboardSyncConcurrentCopiesConverge(t *testing.T) {
	ctx := t.Context()
	mac, win := &testClipboard{}, &testClipboard{}
	var macUpdate, winUpdate wire.Message
	macSync := newClipboardSync(mac.access(), func(m wire.Message) bool { macUpdate = m; return true }, true)
	winSync := newClipboardSync(win.access(), func(m wire.Message) bool { winUpdate = m; return true }, false)
	mac.copy("Mac copy")
	win.copy("Windows copy")
	macSync.capture(ctx)
	winSync.capture(ctx)
	if err := winSync.receive(ctx, macUpdate); err != nil {
		t.Fatal(err)
	}
	if err := macSync.receive(ctx, winUpdate); err != nil {
		t.Fatal(err)
	}
	if mac.text != "Mac copy" || win.text != mac.text {
		t.Fatalf("clipboard updates did not converge: Mac %q, Windows %q", mac.text, win.text)
	}
}

func TestClipboardRejectsUnsolicitedAndInvalidUpdates(t *testing.T) {
	if err := (*clipboardSync)(nil).receive(t.Context(), wire.Message{Text: []byte("unsolicited")}); err == nil {
		t.Fatal("accepted text before clipboard sync was enabled")
	}
	clipboard := &testClipboard{}
	sync := newClipboardSync(clipboard.access(), func(wire.Message) bool { return true }, true)
	if err := sync.receive(t.Context(), wire.Message{ClipboardRevision: 1, Text: []byte{'x', 0, 'y'}}); err == nil {
		t.Fatal("accepted text with an embedded NUL")
	}
}

func TestClipboardSyncDiscardsChangedSnapshot(t *testing.T) {
	clipboard := &testClipboard{}
	access := clipboard.access()
	reads := 0
	access.read = func(context.Context) ([]byte, error) {
		reads++
		if reads == 1 {
			clipboard.copy("newer copy")
			return []byte("stale sample"), nil
		}
		return []byte(clipboard.text), nil
	}
	var sent []wire.Message
	sync := newClipboardSync(access, func(m wire.Message) bool { sent = append(sent, m); return true }, true)
	clipboard.copy("first copy")
	sync.capture(t.Context())
	if len(sent) != 0 {
		t.Fatal("sent a sample whose clipboard changed during the read")
	}
	sync.capture(t.Context())
	if len(sent) != 1 || string(sent[0].Text) != "newer copy" {
		t.Fatalf("expected the stable copy, got %+v", sent)
	}
}
