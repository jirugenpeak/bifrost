package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/jirugenpeak/bifrost/internal/discovery"
	"github.com/jirugenpeak/bifrost/internal/pairing"
	"github.com/jirugenpeak/bifrost/internal/platform"
)

func pairCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("pair", flag.ContinueOnError)
	address := flags.String("connect", "", "Windows IPv4 address and port if discovery is unavailable")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || (runtime.GOOS == "windows" && *address != "") {
		return errors.New("usage: bifrost pair [--connect WINDOWS_IP:PORT] (Mac only for --connect)")
	}
	return pairComputer(ctx, runtime.GOOS == "windows", *address, func(status string) {
		fmt.Println(status)
	})
}

func pairComputer(ctx context.Context, windows bool, address string, report func(string)) error {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		return errors.New("pairing requires the macOS or Windows desktop")
	}
	identity, err := pairing.DefaultIdentity()
	if err != nil {
		return err
	}
	peerName := "win-public.pem"
	if windows {
		peerName = "mac-public.pem"
	}
	peer := filepath.Join(filepath.Dir(identity), peerName)
	if _, err := os.Stat(peer); err == nil {
		return errors.New("a computer is already paired; first back up and remove its public certificate to pair another")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	cert, err := pairing.EnsureIdentity(identity)
	if err != nil {
		return err
	}
	attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	if windows {
		report("Pairing: waiting for Mac")
		fingerprint, err := pairing.Fingerprint(cert)
		if err != nil {
			return err
		}
		conn, err := awaitPairingMac(attempt, fingerprint)
		if err != nil {
			return err
		}
		report("Pairing: compare codes")
		return pairing.Exchange(attempt, conn, identity, peer, true, platform.ApprovePairing)
	}
	report("Pairing: looking for Windows")
	if address == "" {
		address, err = findPairingWindows(attempt)
		if err != nil {
			return err
		}
	} else if endpoint, err := netip.ParseAddrPort(address); err != nil || !discovery.LocalPeer(net.IP(endpoint.Addr().AsSlice())) {
		return errors.New("pairing requires an IPv4 address on the local network")
	}
	dialer := net.Dialer{Timeout: 4 * time.Second}
	conn, err := dialer.DialContext(attempt, "tcp4", address)
	if err != nil {
		return err
	}
	report("Pairing: compare codes")
	return pairing.Exchange(attempt, conn, identity, peer, false, platform.ApprovePairing)
}

func awaitPairingMac(ctx context.Context, fingerprint string) (net.Conn, error) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{Port: 47474})
	if err != nil {
		return nil, fmt.Errorf("open pairing listener: %w (pause other Bifrost sessions first)", err)
	}
	defer listener.Close()
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	ad, cancel := context.WithCancel(ctx)
	advertised := make(chan struct{})
	go func() {
		defer close(advertised)
		discovery.PublishPairing(ad, listener.Addr().(*net.TCPAddr), fingerprint, func(err error) {
			fmt.Fprintln(os.Stderr, "Bifrost pairing discovery:", err)
		})
	}()
	defer func() {
		cancel()
		<-advertised
	}()
	for {
		conn, err := listener.AcceptTCP()
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		if discovery.LocalPeer(conn.RemoteAddr().(*net.TCPAddr).IP) {
			return conn, nil
		}
		conn.Close()
	}
}

func findPairingWindows(ctx context.Context) (string, error) {
	for ctx.Err() == nil {
		addresses, err := discovery.FindPairing(ctx)
		if err == nil {
			switch len(addresses) {
			case 1:
				return addresses[0], nil
			case 0:
			default:
				return "", errors.New("more than one Windows receiver is pairing; close other pairing attempts or use pair --connect")
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	return "", ctx.Err()
}
