package client_test

import (
	"context"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/client"
)

func TestOnlyPublicAddressesAreDialed(t *testing.T) {
	t.Parallel()
	for i, address := range []netip.Addr{
		netip.MustParseAddr("0.0.0.0"),
		netip.MustParseAddr("0.1.2.3"),
		netip.MustParseAddr("10.0.0.1"),
		netip.MustParseAddr("100.64.0.1"),
		netip.MustParseAddr("100.100.100.200"),
		netip.MustParseAddr("127.0.0.1"),
		netip.MustParseAddr("169.254.169.254"),
		netip.MustParseAddr("172.16.0.1"),
		netip.MustParseAddr("192.0.0.192"),
		netip.MustParseAddr("192.0.2.1"),
		netip.MustParseAddr("192.88.99.1"),
		netip.MustParseAddr("192.168.1.1"),
		netip.MustParseAddr("198.18.0.1"),
		netip.MustParseAddr("198.19.255.1"),
		netip.MustParseAddr("198.51.100.1"),
		netip.MustParseAddr("203.0.113.1"),
		netip.MustParseAddr("224.0.0.1"),
		netip.MustParseAddr("240.0.0.1"),
		netip.MustParseAddr("255.255.255.255"),
		netip.MustParseAddr("::"),
		netip.MustParseAddr("::1"),
		netip.MustParseAddr("::127.0.0.1"),
		netip.MustParseAddr("::ffff:127.0.0.1"),
		netip.MustParseAddr("64:ff9b::a9fe:a9fe"),
		netip.MustParseAddr("64:ff9b:1::a00:1"),
		netip.MustParseAddr("100::1"),
		netip.MustParseAddr("2001::1"),
		netip.MustParseAddr("2001:db8::1"),
		netip.MustParseAddr("2002:7f00:1::"),
		netip.MustParseAddr("3fff::1"),
		netip.MustParseAddr("fc00::1"),
		netip.MustParseAddr("fd00::1"),
		netip.MustParseAddr("fe80::1"),
		netip.MustParseAddr("fec0::1"),
		netip.MustParseAddr("ff02::1"),
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if client.Public(address.Unmap()) {
				t.Error("public", address)
			}
		})
	}
	for i, address := range []netip.Addr{
		netip.MustParseAddr("1.1.1.1"),
		netip.MustParseAddr("8.8.8.8"),
		netip.MustParseAddr("100.128.0.1"),
		netip.MustParseAddr("193.0.0.1"),
		netip.MustParseAddr("2001:4860:4860::8888"),
		netip.MustParseAddr("2606:4700:4700::1111"),
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if !client.Public(address) {
				t.Error("private", address)
			}
		})
	}
	dial := client.GuardedTransport(nil).DialContext
	for _, address := range []string{
		"127.0.0.1:9", "[::1]:9", "169.254.169.254:80", "10.0.0.1:80", "100.100.100.200:80", "0.0.0.0:9",
		"[::ffff:127.0.0.1]:9", "[64:ff9b::a9fe:a9fe]:80", "[64:ff9b:1::a00:1]:80", "[2002:7f00:1::]:80",
		"[::127.0.0.1]:80", "198.18.0.1:80", "198.19.255.1:80", "192.0.0.192:80", "240.0.0.1:80", "[2001::1]:80",
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		connection, err := dial(ctx, "tcp", address)
		cancel()
		if connection != nil {
			_ = connection.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "not public") {
			t.Error(address, err)
		}
	}
}
