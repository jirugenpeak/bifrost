// Package discovery finds Bifrost's TCP endpoint with DNS-SD over mDNS.
// Records are hints. The transport must authenticate a candidate with TLS.
package discovery

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/mdns"
)

const (
	service         = "_bifrost._tcp"
	pairService     = "_bifrost-pair._tcp"
	refreshInterval = 3 * time.Second
)

var quiet = log.New(io.Discard, "", 0)

// Find only returns IPv4 endpoints advertising the paired certificate's
// fingerprint. The certificate itself is verified during the TLS handshake.
func Find(ctx context.Context, fingerprint string) ([]string, error) {
	if fingerprint == "" {
		return nil, errors.New("expected a paired fingerprint")
	}
	return find(ctx, service, fingerprint)
}

func FindPairing(ctx context.Context) ([]string, error) {
	return find(ctx, pairService, "")
}

func find(ctx context.Context, record, fingerprint string) ([]string, error) {
	networks, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	entries := make(chan *mdns.ServiceEntry, 32)
	params := mdns.DefaultParams(record)
	params.Entries = entries
	params.DisableIPv6 = true
	params.WantUnicastResponse = true
	params.Logger = quiet
	query := make(chan error, 1)
	go func() {
		query <- mdns.QueryContext(ctx, params)
		close(entries)
	}()

	var addresses []string
	for entry := range entries {
		address, ok := receiverAddress(entry.AddrV4, entry.Port, entry.InfoFields, fingerprint)
		if ok && onLocalSubnet(entry.AddrV4, networks) && len(addresses) < 8 && !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}
	}
	return addresses, <-query
}

func onLocalSubnet(ip net.IP, networks []net.Addr) bool {
	for _, address := range networks {
		if network, ok := address.(*net.IPNet); ok && network.Contains(ip) {
			return true
		}
	}
	return false
}

func receiverAddress(ip net.IP, port int, txt []string, fingerprint string) (string, bool) {
	if ip.To4() == nil || !ip.IsGlobalUnicast() || ip.IsLoopback() ||
		port < 1 || port > 65535 || (fingerprint != "" && !slices.Contains(txt, "sha256="+fingerprint)) {
		return "", false
	}
	return net.JoinHostPort(ip.String(), strconv.Itoa(port)), true
}

type endpoint struct {
	iface net.Interface
	ip    net.IP
}

// Publish refreshes the advertisement when Windows receives a new IPv4
// address. It leaves TCP service available if multicast is unavailable.
func Publish(ctx context.Context, bound *net.TCPAddr, interfaceName, fingerprint string, report func(error)) {
	publish(ctx, service, bound, interfaceName, fingerprint, report)
}

func PublishPairing(ctx context.Context, bound *net.TCPAddr, fingerprint string, report func(error)) {
	publish(ctx, pairService, bound, "", fingerprint, report)
}

func LocalPeer(ip net.IP) bool {
	networks, err := net.InterfaceAddrs()
	return err == nil && ip.To4() != nil && ip.IsGlobalUnicast() && !ip.IsLoopback() && onLocalSubnet(ip, networks)
}

func publish(ctx context.Context, record string, bound *net.TCPAddr, interfaceName, fingerprint string, report func(error)) {
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	var server *mdns.Server
	defer func() {
		if server != nil {
			server.Shutdown()
		}
	}()
	var advertised endpoint
	var lastError string
	for ctx.Err() == nil {
		current, err := lanEndpoint(bound.IP, interfaceName)
		if err != nil || server == nil || current.iface.Index != advertised.iface.Index || !current.ip.Equal(advertised.ip) {
			if server != nil {
				server.Shutdown()
				server = nil
			}
			if err == nil {
				server, err = advertise(current, bound.Port, fingerprint, record)
				advertised = current
			}
		}
		if err == nil {
			lastError = ""
		} else if err.Error() != lastError {
			report(err)
			lastError = err.Error()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func advertise(where endpoint, port int, fingerprint, record string) (*mdns.Server, error) {
	label := "bifrost-" + fingerprint[:12]
	zone, err := mdns.NewMDNSService(label, record, "local.", label+".local.", port,
		[]net.IP{where.ip}, []string{"sha256=" + fingerprint})
	if err != nil {
		return nil, err
	}
	return mdns.NewServer(&mdns.Config{Zone: zone, Iface: &where.iface, Logger: quiet})
}

func lanEndpoint(bindIP net.IP, interfaceName string) (endpoint, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return endpoint{}, err
	}
	var candidates []endpoint
	for _, iface := range interfaces {
		if iface.Flags&(net.FlagUp|net.FlagMulticast) != net.FlagUp|net.FlagMulticast ||
			iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 ||
			(interfaceName != "" && !strings.EqualFold(iface.Name, interfaceName)) {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addresses {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip.To4() == nil || !ip.IsGlobalUnicast() || ip.IsLoopback() ||
				(!bindIP.IsUnspecified() && !ip.Equal(bindIP)) {
				continue
			}
			candidates = append(candidates, endpoint{iface: iface, ip: ip})
		}
	}
	if len(candidates) == 0 {
		return endpoint{}, errors.New("waiting for an eligible IPv4 network interface")
	}
	for _, candidate := range candidates {
		if strings.EqualFold(candidate.iface.Name, "Wi-Fi") {
			return candidate, nil
		}
	}
	if interfaceName == "" && bindIP.IsUnspecified() && len(candidates) > 1 {
		return endpoint{}, errors.New("multiple IPv4 addresses are available; choose a LAN adapter with --interface")
	}
	return candidates[0], nil
}
