package pairing

import (
	"crypto/tls"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func testIdentity(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	private, public := filepath.Join(dir, "identity.pem"), filepath.Join(dir, "public.pem")
	cert, err := EnsureIdentity(private)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteNew(public, cert, 0644); err != nil {
		t.Fatal(err)
	}
	return private, public
}

func TestMutualTLSVerifiesBothPeers(t *testing.T) {
	mac, macCert := testIdentity(t)
	win, winCert := testIdentity(t)
	_, unknownCert := testIdentity(t)
	for _, tc := range []struct {
		name, trustedMac, trustedWin string
		success                      bool
	}{
		{"paired", macCert, winCert, true},
		{"wrong Mac", unknownCert, winCert, false},
		{"wrong Windows", macCert, unknownCert, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clientConfig, err := TLSConfig(mac, tc.trustedWin, false)
			if err != nil {
				t.Fatal(err)
			}
			serverConfig, err := TLSConfig(win, tc.trustedMac, true)
			if err != nil {
				t.Fatal(err)
			}
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			deadline := time.Now().Add(2 * time.Second)
			a.SetDeadline(deadline)
			b.SetDeadline(deadline)
			server := tls.Server(b, serverConfig)
			client := tls.Client(a, clientConfig)
			serverResult := make(chan error, 1)
			go func() { serverResult <- server.Handshake() }()
			clientErr, serverErr := client.Handshake(), <-serverResult
			if paired := clientErr == nil && serverErr == nil; paired != tc.success {
				t.Fatalf("client: %v, server: %v", clientErr, serverErr)
			}
		})
	}
}
