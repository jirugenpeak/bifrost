package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"sync/atomic"
	"time"

	"github.com/jirugenpeak/bifrost/internal/discovery"
	"github.com/jirugenpeak/bifrost/internal/handoff"
	"github.com/jirugenpeak/bifrost/internal/platform"
	"github.com/jirugenpeak/bifrost/internal/wire"
)

type receiverSession struct {
	peer      *wire.Peer
	display   handoff.Display
	keyboard  bool
	clipboard bool
}

var (
	errReceiverLost       = errors.New("Windows receiver disconnected")
	errUnstableConnection = fmt.Errorf("%w before sharing stabilized", errReceiverLost)
)

const minimumStableSession = 3 * time.Second

func dialReceiver(ctx context.Context, address string, config *tls.Config) (receiverSession, error) {
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 2 * time.Second}, Config: config}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return receiverSession{}, err
	}
	peer := wire.NewPeer(conn)
	hello, err := peer.Receive()
	if err != nil {
		peer.Close()
		return receiverSession{}, fmt.Errorf("receiver greeting: %w", err)
	}
	display := handoff.Display{Width: hello.Width, Height: hello.Height}
	if hello.Kind != wire.Hello || hello.Version != wire.Version || !display.Valid() {
		peer.Close()
		return receiverSession{}, errors.New("invalid receiver greeting")
	}
	return receiverSession{peer: peer, display: display, keyboard: hello.Keyboard, clipboard: hello.ClipboardSync}, nil
}

// source keeps the authenticated session alive while asking for approval.
// No event tap is installed until approval. The caller may continue watching
// after a declined or expired invitation.
func source(ctx context.Context, receiver receiverSession, display platform.Monitor, side handoff.Side, keyboard, macShortcuts bool, approve func() (bool, error)) (declined bool, result error) {
	defer receiver.peer.Close()
	if keyboard && !receiver.keyboard {
		return false, errors.New("Windows has not enabled keyboard sharing; update Bifrost and start receive --keyboard")
	}
	outbox := wire.NewOutbox()
	controller, err := handoff.NewSource(display.Display, receiver.display, side, outbox.Offer)
	if err != nil {
		return false, err
	}
	arranging, hasArrangement := ctx.Value(arrangementKey{}).(arrangementSession)
	if hasArrangement {
		controller.SetEdgeSpans(arranging.Layout.Local, arranging.Layout.Remote)
	}
	if keyboard {
		controller.EnableKeyboard()
		if macShortcuts {
			controller.EnableMacShortcuts()
		}
	}
	session, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	var clipboardState atomic.Pointer[clipboardSync]
	go func() {
		defer stop()
		done <- receiver.peer.Run(session, outbox, func(message wire.Message) error {
			if message.Kind == wire.ClipboardText {
				return clipboardState.Load().receive(session, message)
			}
			return fmt.Errorf("unexpected receiver message %q", message.Kind)
		})
	}()
	defer func() {
		stop()
		streamErr := <-done
		if errors.Is(result, errReceiverLost) {
			result = fmt.Errorf("%w; local control restored: %v", result, streamErr)
		}
	}()
	if approve != nil {
		reportStatus(ctx, "Waiting for approval")
		fmt.Println("Paired Windows receiver found. Waiting for your approval on the Mac.")
		approved, err := approve()
		if err != nil {
			return false, err
		}
		if ctx.Err() != nil {
			return false, nil
		}
		if !approved {
			return true, nil
		}
		if session.Err() != nil {
			return false, errUnstableConnection
		}
	}
	if clipboardOptedIn(ctx) && receiver.clipboard {
		sync := newClipboardSync(systemClipboard, outbox.Offer, true)
		clipboardState.Store(sync)
		if !outbox.Offer(wire.Message{Kind: wire.ClipboardReady}) {
			return false, errors.New("could not enable clipboard sharing")
		}
		stopClipboard := sync.watch(session)
		defer func() {
			stop()
			stopClipboard()
		}()
	}
	fmt.Printf("Paired receiver on the %s. Escape leaves Windows and stops sharing.\n", side)
	if keyboard {
		fmt.Println("Keyboard sharing is enabled while the pointer is on Windows.")
	}
	if report, ok := ctx.Value(arrangementReporterKey{}).(func(*arrangementSession)); hasArrangement && ok {
		arranging.Remote = receiver.display
		report(&arranging)
		defer report(nil)
	}
	reportStatus(ctx, "Connected to Windows")
	started := time.Now()
	nativeErr := platform.RunSource(session, controller, display, side)
	stoppedLocally := session.Err() == nil
	if nativeErr != nil {
		return false, nativeErr
	}
	if stoppedLocally || ctx.Err() != nil {
		fmt.Println("Sharing stopped. Local control restored.")
		return false, nil
	}
	if time.Since(started) < minimumStableSession {
		return false, errUnstableConnection
	}
	return false, errReceiverLost
}

func watch(ctx context.Context, config *tls.Config, fingerprint string, display platform.Monitor, side handoff.Side, keyboard, macShortcuts bool) error {
	fmt.Println("Looking for your paired Windows receiver. Ctrl+C stops discovery.")
	reportStatus(ctx, "Looking for Windows")
	var missed int
	var declined bool
	var reportedDialFailure bool
	var reportedDiscoveryFailure bool
	for ctx.Err() == nil {
		addresses, err := discovery.Find(ctx, fingerprint)
		if err != nil && ctx.Err() == nil {
			if !reportedDiscoveryFailure {
				fmt.Fprintln(os.Stderr, "Discovery will retry:", err)
				reportedDiscoveryFailure = true
			}
		} else if err == nil {
			reportedDiscoveryFailure = false
		}
		if len(addresses) == 0 {
			missed++
			if missed >= 3 {
				declined = false
				reportedDialFailure = false
			}
		} else {
			missed = 0
		}
		if !declined {
			for _, address := range addresses {
				session, err := dialReceiver(ctx, address, config)
				if err != nil {
					if ctx.Err() == nil && !reportedDialFailure {
						fmt.Fprintln(os.Stderr, "Found a pairing advertisement but could not connect:", err)
						reportedDialFailure = true
					}
					continue
				}
				reportedDialFailure = false
				declined, err = source(ctx, session, display, side, keyboard, macShortcuts, func() (bool, error) {
					return platform.ApproveReceiver(keyboard)
				})
				if errors.Is(err, errUnstableConnection) {
					return err
				}
				if errors.Is(err, errReceiverLost) {
					fmt.Fprintln(os.Stderr, "Bifrost:", err)
					reportStatus(ctx, "Looking for Windows")
					break
				}
				if !declined || err != nil {
					return err
				}
				reportStatus(ctx, "Skipped. Waiting for Windows to reappear")
				fmt.Println("Sharing skipped. Bifrost will ask again when the receiver reappears.")
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
	return nil
}
