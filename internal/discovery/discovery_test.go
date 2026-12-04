package discovery

import (
	"net"
	"testing"
)

func TestReceiverAddressUsesPairedIPv4Advertisement(t *testing.T) {
	const fingerprint = "paired-device"
	for _, test := range []struct {
		name, address, advertisedFingerprint string
		port                                 int
		want                                 string
	}{
		{"paired LAN receiver", "192.168.1.14", fingerprint, 47474, "192.168.1.14:47474"},
		{"different peer hint", "192.168.1.14", "somebody-else", 47474, ""},
		{"IPv6-only endpoint", "fd00::8", fingerprint, 47474, ""},
		{"loopback endpoint", "127.0.0.1", fingerprint, 47474, ""},
		{"broadcast endpoint", "255.255.255.255", fingerprint, 47474, ""},
		{"invalid port", "192.168.1.14", fingerprint, 0, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, ok := receiverAddress(net.ParseIP(test.address), test.port, []string{"sha256=" + test.advertisedFingerprint}, fingerprint)
			if got != test.want || ok != (test.want != "") {
				t.Fatalf("got %q, %v; want endpoint %q", got, ok, test.want)
			}
		})
	}
}

func TestDiscoveryDoesNotDialAnOffLinkAddress(t *testing.T) {
	_, network, err := net.ParseCIDR("192.168.1.8/24")
	if err != nil {
		t.Fatal(err)
	}
	nets := []net.Addr{network}
	if !onLocalSubnet(net.ParseIP("192.168.1.14"), nets) ||
		onLocalSubnet(net.ParseIP("192.168.2.14"), nets) {
		t.Fatal("discovery accepted an off-link address or rejected its own subnet")
	}
}
