package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/jirugenpeak/bifrost/internal/wire"
)

type clipboardMenuKey struct{}
type clipboardOptInKey struct{}

func clipboardOptedIn(ctx context.Context) bool {
	enabled, _ := ctx.Value(clipboardOptInKey{}).(bool)
	return enabled
}

type clipboardMenu struct {
	mu      sync.Mutex
	send    func() error
	setLive func(bool)
}

func (m *clipboardMenu) sendCurrent() error {
	m.mu.Lock()
	send := m.send
	m.mu.Unlock()
	if send == nil {
		return errors.New("clipboard sharing is unavailable")
	}
	return send()
}

func bindClipboard(ctx context.Context, outbox *wire.Outbox) func() {
	menu, _ := ctx.Value(clipboardMenuKey{}).(*clipboardMenu)
	if menu == nil {
		return func() {}
	}

	menu.mu.Lock()
	menu.send = func() error {
		read, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		text, err := readClipboardText(read)
		if err != nil {
			return err
		}
		if err := wire.ValidateClipboardText(text); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !outbox.Offer(wire.Message{Kind: wire.ClipboardText, Text: text}) {
			return errors.New("clipboard send queue is full")
		}
		return nil
	}
	menu.setLive(true)
	menu.mu.Unlock()
	return func() {
		menu.mu.Lock()
		defer menu.mu.Unlock()
		menu.send = nil
		menu.setLive(false)
	}
}

func receiveClipboard(ctx context.Context, enabled bool, text []byte) error {
	if !enabled {
		return errors.New("received clipboard text before sharing was enabled")
	}
	if err := wire.ValidateClipboardText(text); err != nil {
		return err
	}
	write, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if err := writeClipboardText(write, text); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "Bifrost clipboard:", err)
	}
	return nil
}
