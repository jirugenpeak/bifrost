package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/jirugenpeak/bifrost/internal/discovery"
	"github.com/jirugenpeak/bifrost/internal/handoff"
	"github.com/jirugenpeak/bifrost/internal/pairing"
	"github.com/jirugenpeak/bifrost/internal/platform"
	"github.com/jirugenpeak/bifrost/internal/wire"
)

const usage = `Usage:
  bifrost app                         (setup window and desktop controls)
  bifrost identity --out PUBLIC.pem
  bifrost fingerprint PUBLIC.pem
  bifrost receive                     (Windows, advertises over mDNS)
  bifrost source                      (Mac, discovers paired Windows on the left)
  bifrost controls                    (menu bar or tray, keyboard enabled)
  bifrost pair                        (approve a new pairing on both computers)
  bifrost displays                    (list local display IDs)
  bifrost probe                      (macOS)
  bifrost probe --x PIXEL --y PIXEL  (Windows)

Peer certificates default to mac-public.pem and win-public.pem next to identity.pem.
Use receive --listen IP:PORT or source --connect IP:PORT for manual addressing.
Pass --keyboard to both receive and source to share supported keys.
Desktop controls enable keyboard sharing by default.
Pass --display ID to select one local display on either laptop.
Placement is relative to the Mac. Use --side right, above, or below to change it.`

var defaultCommand string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	args := os.Args[1:]
	if len(args) == 0 && defaultCommand != "" {
		args = []string{defaultCommand}
		if file, err := openDesktopLog(); err == nil {
			defer file.Close()
			os.Stderr = file
			log.SetOutput(file)
		}
	}
	if err := run(ctx, args); err != nil {
		fmt.Fprintln(os.Stderr, "Bifrost:", err)
		os.Exit(1)
	}
}

func openDesktopLog() (*os.File, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cache, "Bifrost", "Logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, "desktop.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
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
			return errors.New("usage: bifrost fingerprint PUBLIC.pem")
		}
		cert, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		return printFingerprint(cert)
	case "receive", "source":
		return connect(ctx, args[0], args[1:])
	case "controls":
		return controls(ctx, args[1:])
	case "app":
		return desktopApp(ctx, args[1:])
	case "pair":
		return pairCommand(ctx, args[1:])
	case "displays":
		return listDisplays(args[1:])
	case "probe":
		return probe(ctx, args[1:])
	default:
		return fmt.Errorf("unknown command %q; run bifrost --help", args[0])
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
		return errors.New("usage: bifrost identity --out PUBLIC.pem")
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
	return connectWithFlags(ctx, command, command, args, false)
}

func connectWithFlags(ctx context.Context, command, name string, args []string, desktop bool) error {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	peer := flags.String("peer", "", "verified public certificate (defaults to the saved peer)")
	path := flags.String("identity", "", "path of the local private identity file")
	keyboard := flags.Bool("keyboard", desktop, "enable keyboard sharing with the paired laptop")
	displayID := flags.String("display", "primary", "local display ID from bifrost displays")
	var address, side, interfaceName *string
	var noDiscovery, macShortcuts *bool
	if command == "receive" {
		address = flags.String("listen", "0.0.0.0:47474", "local Windows IP address and port")
		interfaceName = flags.String("interface", "", "network adapter to advertise on (prefers Wi-Fi)")
		noDiscovery = flags.Bool("no-discovery", false, "disable mDNS advertising")
	} else {
		address = flags.String("connect", "", "optional Windows IP address and port")
		side = flags.String("side", "left", "placement of Windows relative to Mac")
		macShortcuts = flags.Bool("mac-shortcuts", desktop, "map Command+A/C/V/X/L to Windows Ctrl+A/C/V/X/L")
	}
	var clipboard bool
	if desktop {
		flags.BoolVar(&clipboard, "clipboard", false, "automatically sync copied plain text with the paired laptop")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments; see bifrost --help")
	}
	if macShortcuts != nil && !*keyboard {
		explicitShortcuts := false
		flags.Visit(func(option *flag.Flag) {
			if option.Name == "mac-shortcuts" {
				explicitShortcuts = true
			}
		})
		if explicitShortcuts && *macShortcuts {
			return errors.New("--mac-shortcuts requires --keyboard")
		}
		*macShortcuts = false
	}
	if *address != "" {
		host, port, err := net.SplitHostPort(*address)
		if err != nil || host == "" || port == "" {
			return errors.New("provide a valid address and port")
		}
	}
	if *path == "" {
		defaultPath, err := pairing.DefaultIdentity()
		if err != nil {
			return err
		}
		*path = defaultPath
	}
	if clipboard {
		ctx = context.WithValue(ctx, clipboardOptInKey{}, true)
	}
	isReceiver := command == "receive"
	if *peer == "" {
		name := "win-public.pem"
		if isReceiver {
			name = "mac-public.pem"
		}
		*peer = filepath.Join(filepath.Dir(*path), name)
	}
	config, err := pairing.TLSConfig(*path, *peer, isReceiver)
	if err != nil {
		return err
	}
	if isReceiver {
		return receive(ctx, *address, *interfaceName, *displayID, !*noDiscovery, *keyboard, config)
	}
	placement := handoff.Side(*side)
	layout := wholeArrangement(*displayID, placement)
	layoutPath := filepath.Join(filepath.Dir(*path), "layout.json")
	var explicitPlacement bool
	flags.Visit(func(option *flag.Flag) {
		if option.Name == "display" || option.Name == "side" {
			explicitPlacement = true
		}
	})
	usingSaved := false
	if desktop && !explicitPlacement {
		saved, err := readArrangement(layoutPath)
		if err == nil {
			layout, usingSaved = saved, true
		} else if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "Bifrost arranger:", err)
		}
	}
	display, err := platform.SourceDisplay(layout.Display)
	if errors.Is(err, platform.ErrDisplayUnavailable) && usingSaved {
		fmt.Fprintln(os.Stderr, "Bifrost arranger: saved Mac display unavailable; using the primary display")
		layout = wholeArrangement("primary", placement)
		display, err = platform.SourceDisplay(layout.Display)
	}
	if err != nil {
		return err
	}
	layout.Display = display.ID
	placement = layout.Side
	if desktop {
		ctx = context.WithValue(ctx, arrangementKey{}, arrangementSession{Path: layoutPath, Layout: layout})
	}
	if *address != "" {
		reportStatus(ctx, "Connecting to Windows")
		session, err := dialReceiver(ctx, *address, config)
		if err != nil {
			return err
		}
		_, err = source(ctx, session, display, placement, *keyboard, *macShortcuts, nil)
		return err
	}
	public, err := os.ReadFile(*peer)
	if err != nil {
		return err
	}
	fingerprint, err := pairing.Fingerprint(public)
	if err != nil {
		return err
	}
	return watch(ctx, config, fingerprint, display, placement, *keyboard, *macShortcuts)
}

func receive(ctx context.Context, address, interfaceName, displayID string, advertise, keyboard bool, config *tls.Config) error {
	if err := platform.PrepareReceiver(); err != nil {
		return err
	}
	if _, _, err := platform.ReceiverPointer(displayID); err != nil {
		return err
	}
	listener, err := tls.Listen("tcp", address, config)
	if err != nil {
		return err
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	fmt.Println("Waiting for the paired Mac at", listener.Addr())
	if advertise {
		published := make(chan struct{})
		defer func() {
			cancel()
			<-published
		}()
		fingerprint := fmt.Sprintf("%x", sha256.Sum256(config.Certificates[0].Certificate[0]))
		bound := listener.Addr().(*net.TCPAddr)
		go func() {
			defer close(published)
			discovery.Publish(ctx, bound, interfaceName, fingerprint, func(err error) {
				fmt.Fprintln(os.Stderr, "Discovery:", err)
			})
		}()
	}
	for {
		reportStatus(ctx, "Waiting for Mac")
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := serve(ctx, conn.(*tls.Conn), displayID, keyboard); err != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "Session ended:", err)
		}
	}
}

func serve(ctx context.Context, conn *tls.Conn, displayID string, keyboard bool) (result error) {
	defer conn.Close()
	handshake, cancel := context.WithTimeout(ctx, 5*time.Second)
	err := conn.HandshakeContext(handshake)
	cancel()
	if err != nil {
		return err
	}
	display, pointer, err := platform.ReceiverPointer(displayID)
	if err != nil {
		return err
	}
	receiver := handoff.Receiver{Display: display, Pointer: pointer}
	if keyboard {
		var ok bool
		receiver.Keyboard, ok = pointer.(handoff.Keyboard)
		if !ok {
			return errors.New("the Windows input adapter does not support keyboard sharing")
		}
	}
	defer func() { result = errors.Join(result, receiver.Release()) }()
	peer := wire.NewPeer(conn)
	clipboard := clipboardOptedIn(ctx)
	if err := peer.Send(wire.Message{Kind: wire.Hello, Version: wire.Version, Width: display.Width, Height: display.Height, Keyboard: keyboard, ClipboardSync: clipboard}); err != nil {
		return err
	}
	fmt.Println("Paired Mac connected")
	reportStatus(ctx, "Connected to Mac")
	session, stop := context.WithCancel(ctx)
	defer stop()
	if monitor, ok := pointer.(interface{ CheckDisplay() error }); ok {
		go watchReceiverDisplay(session, monitor.CheckDisplay, stop)
	}
	var clipboardState *clipboardSync
	stopClipboard := func() {}
	defer func() {
		stop()
		stopClipboard()
	}()
	var outbox *wire.Outbox
	if clipboard {
		outbox = wire.NewOutbox()
	}
	return peer.Run(session, outbox, func(message wire.Message) error {
		switch message.Kind {
		case wire.ClipboardReady:
			if !clipboard || clipboardState != nil {
				return errors.New("unexpected clipboard opt-in")
			}
			clipboardState = newClipboardSync(systemClipboard, outbox.Offer, false)
			stopClipboard = clipboardState.watch(session)
			return nil
		case wire.ClipboardText:
			return clipboardState.receive(session, message)
		default:
			return receiver.Apply(message)
		}
	})
}

func watchReceiverDisplay(ctx context.Context, check func() error, stop context.CancelFunc) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := check(); err != nil {
				fmt.Fprintln(os.Stderr, "Bifrost:", err)
				stop()
				return
			}
		}
	}
}

func listDisplays(args []string) error {
	if len(args) != 0 {
		return errors.New("usage: bifrost displays")
	}
	monitors, err := platform.Monitors()
	if err != nil {
		return err
	}
	for _, monitor := range monitors {
		primary := ""
		if monitor.Primary {
			primary = " (primary)"
		}
		fmt.Printf("%s%s  %d×%d  origin (%d, %d)\n", monitor.ID, primary,
			monitor.Display.Width, monitor.Display.Height, monitor.Origin.X, monitor.Origin.Y)
	}
	return nil
}

func probe(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("probe", flag.ContinueOnError)
	displayID := flags.String("display", "primary", "local display ID from bifrost displays")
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
		return probeMac(ctx, *displayID)
	case "windows":
		return probeWindows(ctx, *displayID, handoff.Point{X: *x, Y: *y})
	default:
		return errors.New("native probe requires macOS or Windows")
	}
}

func probeMac(ctx context.Context, displayID string) error {
	display, err := platform.SourceDisplay(displayID)
	if err != nil {
		return err
	}
	entries, clicks := 0, 0
	controller, err := handoff.NewSource(display.Display, display.Display, handoff.Left, func(message wire.Message) bool {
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
	fmt.Println("For 20 seconds: push past the left edge, click once, push right, then try Escape on a second crossing.")
	err = platform.RunSource(probe, controller, display, handoff.Left)
	fmt.Printf("Probe recorded %d entries and %d left-button releases. Local control restored.\n", entries, clicks)
	return err
}

func probeWindows(ctx context.Context, displayID string, point handoff.Point) (result error) {
	if err := platform.PrepareReceiver(); err != nil {
		return err
	}
	display, pointer, err := platform.ReceiverPointer(displayID)
	if err != nil {
		return err
	}
	if point.X < 0 || point.X >= display.Width || point.Y < 0 || point.Y >= display.Height {
		return fmt.Errorf("choose --x and --y within the %d×%d selected display", display.Width, display.Height)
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
