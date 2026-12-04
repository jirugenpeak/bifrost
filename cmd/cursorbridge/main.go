package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"runtime"
	"time"

	"github.com/jirugenpeak/cursorbridge/internal/handoff"
	"github.com/jirugenpeak/cursorbridge/internal/pairing"
	"github.com/jirugenpeak/cursorbridge/internal/platform"
	"github.com/jirugenpeak/cursorbridge/internal/wire"
)

const usage = `Usage:
  cursorbridge identity --out PUBLIC.pem
  cursorbridge fingerprint PUBLIC.pem
  cursorbridge receive --listen WINDOWS_IP:47474 --peer MAC.pem
  cursorbridge source --connect WINDOWS_IP:47474 --peer WINDOWS.pem --side right
  cursorbridge probe                      (macOS)
  cursorbridge probe --x PIXEL --y PIXEL  (Windows)

The identity, receive, and source commands accept --identity PATH.
Placement is relative to the Mac: left, right, above, or below.`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "CursorBridge:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(usage)
		return nil
	}
	switch args[0] {
	case "identity":
		return identity(args[1:])
	case "fingerprint":
		if len(args) != 2 {
			return errors.New("usage: cursorbridge fingerprint PUBLIC.pem")
		}
		cert, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		return printFingerprint(cert)
	case "receive", "source":
		return connect(ctx, args[0], args[1:])
	case "probe":
		return probe(ctx, args[1:])
	default:
		return fmt.Errorf("unknown command %q; run cursorbridge --help", args[0])
	}
}

func printFingerprint(cert []byte) error {
	fingerprint, err := pairing.Fingerprint(cert)
	if err == nil {
		fmt.Println("SHA-256:", fingerprint)
	}
	return err
}

func identity(args []string) error {
	flags := flag.NewFlagSet("identity", flag.ContinueOnError)
	output := flags.String("out", "", "path for the exported public certificate")
	path := flags.String("identity", "", "path of the local private identity file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *output == "" || flags.NArg() != 0 {
		return errors.New("usage: cursorbridge identity --out PUBLIC.pem")
	}
	if *path == "" {
		defaultPath, err := pairing.DefaultIdentity()
		if err != nil {
			return err
		}
		*path = defaultPath
	}
	cert, err := pairing.EnsureIdentity(*path)
	if err != nil {
		return err
	}
	if err := pairing.WriteNew(*output, cert, 0644); err != nil {
		return fmt.Errorf("export certificate: %w", err)
	}
	return printFingerprint(cert)
}

func connect(ctx context.Context, command string, args []string) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	peer := flags.String("peer", "", "verified public certificate from the other laptop")
	path := flags.String("identity", "", "path of the local private identity file")
	var address, side *string
	if command == "receive" {
		address = flags.String("listen", "", "local Windows IP address and port")
	} else {
		address = flags.String("connect", "", "Windows IP address and port")
		side = flags.String("side", "right", "placement of Windows relative to Mac")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *address == "" || *peer == "" || flags.NArg() != 0 {
		return fmt.Errorf("address and --peer are required; see cursorbridge --help")
	}
	host, port, err := net.SplitHostPort(*address)
	if err != nil || host == "" || port == "" {
		return errors.New("provide an explicit address and port")
	}
	if *path == "" {
		defaultPath, err := pairing.DefaultIdentity()
		if err != nil {
			return err
		}
		*path = defaultPath
	}
	config, err := pairing.TLSConfig(*path, *peer, command == "receive")
	if err != nil {
		return err
	}
	if command == "receive" {
		return receive(ctx, *address, config)
	}
	return source(ctx, *address, config, handoff.Side(*side))
}

func source(ctx context.Context, address string, config *tls.Config, side handoff.Side) error {
	display, err := platform.SourceDisplay()
	if err != nil {
		return err
	}
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: config}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	peer := wire.NewPeer(conn)
	hello, err := peer.Receive()
	if err != nil {
		return fmt.Errorf("receiver greeting: %w", err)
	}
	if hello.Kind != wire.Hello || hello.Version != wire.Version {
		return errors.New("unexpected receiver protocol version")
	}
	outbox := wire.NewOutbox()
	remoteDisplay := handoff.Display{Width: hello.Width, Height: hello.Height}
	controller, err := handoff.NewSource(display, remoteDisplay, side, outbox.Offer)
	if err != nil {
		return err
	}
	session, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() {
		defer stop()
		done <- peer.Run(session, outbox, func(message wire.Message) error {
			return fmt.Errorf("unexpected receiver message %q", message.Kind)
		})
	}()
	fmt.Printf("Paired receiver on the %s. Escape or Ctrl+C stops sharing and returns to Mac.\n", side)
	nativeErr := platform.RunSource(session, controller)
	stoppedLocally := session.Err() == nil
	stop()
	streamErr := <-done
	if nativeErr != nil {
		return nativeErr
	}
	if stoppedLocally || ctx.Err() != nil {
		fmt.Println("Sharing stopped. Local control restored.")
		return nil
	}
	return fmt.Errorf("connection ended; local control restored: %w", streamErr)
}

func receive(ctx context.Context, address string, config *tls.Config) error {
	if err := platform.PrepareReceiver(); err != nil {
		return err
	}
	listener, err := tls.Listen("tcp", address, config)
	if err != nil {
		return err
	}
	defer listener.Close()
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	fmt.Println("Waiting for the paired Mac at", listener.Addr())
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := serve(ctx, conn.(*tls.Conn)); err != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "Session ended:", err)
		}
	}
}

func serve(ctx context.Context, conn *tls.Conn) (result error) {
	defer conn.Close()
	handshake, cancel := context.WithTimeout(ctx, 5*time.Second)
	err := conn.HandshakeContext(handshake)
	cancel()
	if err != nil {
		return err
	}
	display, pointer, err := platform.ReceiverPointer()
	if err != nil {
		return err
	}
	receiver := handoff.Receiver{Display: display, Pointer: pointer}
	defer func() { result = errors.Join(result, receiver.Release()) }()
	peer := wire.NewPeer(conn)
	if err := peer.Send(wire.Message{Kind: wire.Hello, Version: wire.Version, Width: display.Width, Height: display.Height}); err != nil {
		return err
	}
	fmt.Println("Paired Mac connected")
	return peer.Run(ctx, nil, receiver.Apply)
}

func probe(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("probe", flag.ContinueOnError)
	x := flags.Int("x", -1, "Windows target x in pixels")
	y := flags.Int("y", -1, "Windows target y in pixels")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected probe arguments")
	}
	switch runtime.GOOS {
	case "darwin":
		return probeMac(ctx)
	case "windows":
		return probeWindows(ctx, handoff.Point{X: *x, Y: *y})
	default:
		return errors.New("native probe requires macOS or Windows")
	}
}

func probeMac(ctx context.Context) error {
	display, err := platform.SourceDisplay()
	if err != nil {
		return err
	}
	entries, clicks := 0, 0
	controller, err := handoff.NewSource(display, display, handoff.Right, func(message wire.Message) bool {
		if message.Kind == wire.Enter {
			entries++
		}
		if message.Kind == wire.Button && !message.Down && message.Button == 0 {
			clicks++
		}
		return true
	})
	if err != nil {
		return err
	}
	probe, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	fmt.Println("For 20 seconds: push past the right edge, click once, push left, then try Escape on a second crossing.")
	err = platform.RunSource(probe, controller)
	fmt.Printf("Probe recorded %d entries and %d left-button releases. Local control restored.\n", entries, clicks)
	return err
}

func probeWindows(ctx context.Context, point handoff.Point) (result error) {
	if err := platform.PrepareReceiver(); err != nil {
		return err
	}
	display, pointer, err := platform.ReceiverPointer()
	if err != nil {
		return err
	}
	if point.X < 0 || point.X >= display.Width || point.Y < 0 || point.Y >= display.Height {
		return fmt.Errorf("choose --x and --y within the %d×%d primary display", display.Width, display.Height)
	}
	fmt.Printf("Clicking (%d, %d) in five seconds. Focus your test window or press Ctrl+C to cancel.\n", point.X, point.Y)
	select {
	case <-ctx.Done():
		return nil
	case <-time.After(5 * time.Second):
	}
	receiver := handoff.Receiver{Display: display, Pointer: pointer}
	defer func() { result = errors.Join(result, receiver.Release()) }()
	if err := receiver.Apply(wire.Message{Kind: wire.Enter, X: point.X, Y: point.Y}); err != nil {
		return err
	}
	if err := receiver.Apply(wire.Message{Kind: wire.Button, Down: true}); err != nil {
		return err
	}
	return receiver.Apply(wire.Message{Kind: wire.Button, Down: false})
}
