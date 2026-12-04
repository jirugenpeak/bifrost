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

type clipboardOptInKey struct{}
type clipboardStatusKey struct{}

const maxClipboardRevision = 1<<53 - 1

func clipboardOptedIn(ctx context.Context) bool {
	enabled, _ := ctx.Value(clipboardOptInKey{}).(bool)
	return enabled
}

type clipboardAccess struct {
	sequence func() uint64
	read     func(context.Context) ([]byte, error)
	write    func(context.Context, []byte) error
}

type clipboardSync struct {
	mu       sync.Mutex
	local    clipboardAccess
	offer    func(wire.Message) bool
	isMac    bool
	seen     uint64
	revision uint64
	fromMac  bool
}

func newClipboardSync(local clipboardAccess, offer func(wire.Message) bool, isMac bool) *clipboardSync {
	return &clipboardSync{local: local, offer: offer, isMac: isMac, seen: local.sequence()}
}

func (c *clipboardSync) watch(ctx context.Context) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	report, _ := ctx.Value(clipboardStatusKey{}).(func(bool))
	go func() {
		defer close(done)
		if report != nil {
			report(true)
			defer report(false)
		}
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.mu.Lock()
				c.capture(ctx)
				c.mu.Unlock()
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// capture runs with mu held. Compare generations around the read so the format
// and privacy checks cannot be applied to text from a different copy.
func (c *clipboardSync) capture(ctx context.Context) {
	sequence := c.local.sequence()
	if ctx.Err() != nil || sequence == c.seen {
		return
	}
	read, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	text, err := c.local.read(read)
	if err != nil || ctx.Err() != nil || sequence != c.local.sequence() {
		return
	}
	if wire.ValidateClipboardText(text) != nil || c.revision == maxClipboardRevision {
		c.seen = sequence
		return
	}
	revision := c.revision + 1
	if c.offer(wire.Message{Kind: wire.ClipboardText, Text: text, ClipboardRevision: revision}) {
		c.seen, c.revision, c.fromMac = sequence, revision, c.isMac
	}
}

func (c *clipboardSync) receive(ctx context.Context, message wire.Message) error {
	if c == nil {
		return errors.New("received clipboard text before sync was enabled")
	}
	if err := wire.ValidateClipboardText(message.Text); err != nil {
		return err
	}
	revision := message.ClipboardRevision
	if revision == 0 || revision > maxClipboardRevision {
		return errors.New("invalid clipboard revision")
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	// Include a copy the user made just before the update arrived. If both
	// laptops copy at the same revision, the Mac's copy wins on both devices.
	c.capture(ctx)
	if ctx.Err() != nil {
		return nil
	}
	peerIsMac := !c.isMac
	if revision < c.revision || (revision == c.revision && (!peerIsMac || c.fromMac)) {
		return nil
	}
	write, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	if err := c.local.write(write, message.Text); err != nil {
		if ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "Bifrost clipboard:", err)
		}
		return nil
	}
	c.revision, c.fromMac = revision, peerIsMac
	return nil
}
