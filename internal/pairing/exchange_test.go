package pairing

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExchangePinsCertificatesOnlyAfterBothApprovals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		approve bool
	}{
		{name: "both approve", approve: true},
		{name: "Windows declines"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			macID := filepath.Join(dir, "mac-identity.pem")
			winID := filepath.Join(dir, "win-identity.pem")
			macCert, err := EnsureIdentity(macID)
			if err != nil {
				t.Fatal(err)
			}
			winCert, err := EnsureIdentity(winID)
			if err != nil {
				t.Fatal(err)
			}
			macPeer := filepath.Join(dir, "windows-on-mac.pem")
			winPeer := filepath.Join(dir, "mac-on-windows.pem")
			mac, win := net.Pipe()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			codes := make(chan string, 2)
			result := make(chan error, 2)
			go func() {
				result <- Exchange(ctx, mac, macID, macPeer, false, func(code string) (bool, error) {
					codes <- code
					return true, nil
				})
			}()
			go func() {
				result <- Exchange(ctx, win, winID, winPeer, true, func(code string) (bool, error) {
					codes <- code
					return tc.approve, nil
				})
			}()

			for range 2 {
				if err := <-result; (err == nil) != tc.approve {
					t.Fatalf("approval=%v, exchange error=%v", tc.approve, err)
				}
			}
			if len(codes) != 2 {
				t.Fatalf("expected a code from both computers, got %d", len(codes))
			}
			if left, right := <-codes, <-codes; len(left) != 35 || left != right {
				t.Fatal("the displayed pairing codes did not match")
			}
			for name, expected := range map[string][]byte{macPeer: winCert, winPeer: macCert} {
				got, err := os.ReadFile(name)
				if tc.approve {
					if err != nil || !bytes.Equal(got, expected) {
						t.Fatalf("peer certificate was not saved correctly: %v", err)
					}
				} else if !os.IsNotExist(err) {
					t.Fatalf("unexpected file after declined pairing: %v", err)
				}
			}
		})
	}
}
