package pairing

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

const identityName = "cursorbridge"

func DefaultIdentity() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "CursorBridge", "identity.pem"), nil
}

func EnsureIdentity(path string) ([]byte, error) {
	certificate, err := tls.LoadX509KeyPair(path, path)
	if err == nil {
		return certificatePEM(certificate.Certificate[0]), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	template := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: identityName},
		DNSNames:     []string{identityName},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(5, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, public, private)
	if err != nil {
		return nil, err
	}
	key, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return nil, err
	}
	cert := certificatePEM(der)
	identity := append(cert, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})...)
	if err := WriteNew(path, identity, 0600); err != nil {
		return nil, err
	}
	return cert, nil
}

func WriteNew(path string, contents []byte, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(contents)
	err = errors.Join(writeErr, file.Close())
	if err != nil {
		os.Remove(path)
	}
	return err
}

func certificatePEM(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func parsePublic(contents []byte) (*x509.Certificate, error) {
	block, rest := pem.Decode(contents)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("expected one public certificate in PEM format")
	}
	return x509.ParseCertificate(block.Bytes)
}

func Fingerprint(contents []byte) (string, error) {
	certificate, err := parsePublic(contents)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(certificate.Raw)), nil
}

func TLSConfig(identityPath, peerPath string, server bool) (*tls.Config, error) {
	identity, err := tls.LoadX509KeyPair(identityPath, identityPath)
	if err != nil {
		return nil, fmt.Errorf("load local identity: %w (run identity first)", err)
	}
	contents, err := os.ReadFile(peerPath)
	if err != nil {
		return nil, fmt.Errorf("read peer certificate: %w", err)
	}
	peer, err := parsePublic(contents)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(identity.Certificate[0], peer.Raw) {
		return nil, errors.New("peer certificate is your own")
	}
	trust := x509.NewCertPool()
	trust.AddCert(peer)
	config := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{identity},
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 || !bytes.Equal(state.PeerCertificates[0].Raw, peer.Raw) {
				return errors.New("peer certificate does not match the paired device")
			}
			return nil
		},
	}
	if server {
		config.ClientAuth = tls.RequireAndVerifyClientCert
		config.ClientCAs = trust
	} else {
		config.RootCAs = trust
		config.ServerName = identityName
	}
	return config, nil
}
