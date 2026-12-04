package pairing

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const pairingProtocol = "bifrost-pair/1"

// Exchange is used only during an explicit pairing attempt. The TLS exporter
// binds the displayed code to this specific handshake. Each user compares the
// full code out of band before either side may trust the peer certificate.
func Exchange(ctx context.Context, raw net.Conn, identityPath, peerPath string, server bool, confirm func(string) (bool, error)) error {
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	identity, err := tls.LoadX509KeyPair(identityPath, identityPath)
	if err != nil {
		return err
	}
	config := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{pairingProtocol},
		Certificates: []tls.Certificate{identity},
	}
	var conn *tls.Conn
	if server {
		config.ClientAuth = tls.RequireAnyClientCert
		conn = tls.Server(raw, config)
	} else {
		// The human comparison authenticates pairing. The separate input
		// transport always uses TLSConfig with a pinned peer certificate.
		config.InsecureSkipVerify = true
		conn = tls.Client(raw, config)
	}

	handshake, finish := context.WithTimeout(ctx, 5*time.Second)
	err = conn.HandshakeContext(handshake)
	finish()
	if err != nil {
		return fmt.Errorf("pairing handshake: %w", err)
	}
	state := conn.ConnectionState()
	if state.NegotiatedProtocol != pairingProtocol || len(state.PeerCertificates) != 1 {
		return errors.New("peer is not running Bifrost pairing")
	}
	peer := state.PeerCertificates[0]
	if bytes.Equal(peer.Raw, identity.Certificate[0]) {
		return errors.New("cannot pair the same Bifrost identity")
	}
	trust := x509.NewCertPool()
	trust.AddCert(peer)
	usage := x509.ExtKeyUsageClientAuth
	if !server {
		usage = x509.ExtKeyUsageServerAuth
	}
	if _, err := peer.Verify(x509.VerifyOptions{
		DNSName:   identityName,
		Roots:     trust,
		KeyUsages: []x509.ExtKeyUsage{usage},
	}); err != nil {
		return fmt.Errorf("invalid peer certificate: %w", err)
	}
	binding, err := state.ExportKeyingMaterial("EXPORTER-Bifrost-Pairing-v1", nil, 16)
	if err != nil {
		return err
	}
	code := hex.EncodeToString(binding)
	approved, err := confirm(code[:8] + " " + code[8:16] + " " + code[16:24] + " " + code[24:])
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !approved {
		return errors.New("pairing was declined on this computer")
	}

	if err := conn.SetDeadline(time.Now().Add(45 * time.Second)); err != nil {
		return err
	}
	sent := make(chan error, 1)
	go func() {
		_, err := conn.Write([]byte{1})
		sent <- err
	}()
	var decision [1]byte
	if _, err := io.ReadFull(conn, decision[:]); err != nil || decision[0] != 1 {
		return errors.New("the other computer did not approve pairing")
	}
	if err := <-sent; err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return WriteNew(peerPath, certificatePEM(peer.Raw), 0600)
}
