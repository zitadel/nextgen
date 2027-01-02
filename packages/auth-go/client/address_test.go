package client_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth/client"
)

func TestRefusesTheSharedAddress(t *testing.T) {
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

func TestRefusesTheSpecialAddress(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"::7f00:1", "0:0:0:0:0:ffff:127.0.0.1", "64:ff9b::7f00:1", "64:ff9b:1::a00:1", "2002:7f00:1::",
		"2001:0:4136:e378::1", "2001:db8::1", "3fff::1", "fec0::1", "ff02::1", "100::1", "192.0.0.192",
		"192.0.2.1", "192.88.99.1", "198.18.0.1", "198.19.255.255", "198.51.100.1", "203.0.113.1",
		"224.0.0.1", "240.0.0.1", "255.255.255.255", "fe80::1%en0", "10.1.2.3", "169.254.169.254", "fd00::1",
	} {
		addr, err := netip.ParseAddr(text)
		if err == nil && client.Public(addr.Unmap()) {
			t.Error("public", text)
		}
	}
	if _, err := netip.ParseAddr("not an address"); err == nil {
		t.Error("parsed a name")
	}
}

func TestTakes(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"93.184.216.34", "172.32.0.1", "2606:4700::1111"} {
		if !client.Public(netip.MustParseAddr(text)) {
			t.Error("private", text)
		}
	}
}

func TestRefusesThePrivateAddressAtConnectTimeAndSendsNothing(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(server.Close)
	send := &http.Client{Transport: client.GuardedTransport(nil)}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/token", nil)
	req.Header.Set("Authorization", "Bearer secret")
	res, err := send.Do(req)
	if err == nil {
		_ = res.Body.Close()
		t.Fatal("a private address was dialed")
	}
	if hits.Load() != 0 {
		t.Fatal("a request reached the private address")
	}
}

func TestSendsTheBodyAndGivesTheAnswer(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		_, _ = io.WriteString(w, r.Method+" "+string(body))
	}))
	t.Cleanup(server.Close)
	transport := client.GuardedTransport([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/x", strings.NewReader("hello"))
	res, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	if got := res.Header.Values("Set-Cookie"); len(got) != 2 || got[0] != "a=1" || got[1] != "b=2" || string(body) != "POST hello" {
		t.Fatal(got, string(body))
	}
}

func TestGivesNoBodyWhereThereIsNoneAndFollowsNoRedirect(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			w.Header().Set("Location", "/x")
			w.WriteHeader(http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	transport := client.GuardedTransport([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	for path, want := range map[string]int{"/empty": http.StatusNoContent, "/moved": http.StatusFound} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+path, nil)
		res, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Error(path, res.StatusCode)
		}
		if path == "/empty" {
			if body, _ := io.ReadAll(res.Body); len(body) != 0 {
				t.Error("a body where there is none", string(body))
			}
		}
		_ = res.Body.Close()
	}
}

func TestAllowsTheSharedAddress(t *testing.T) {
	t.Parallel()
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
}

func TestRefuses(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"127.0.0.1", "10.1.2.3", "169.254.169.254", "::1", "fd00::1", "::ffff:7f00:1"} {
		if client.Public(netip.MustParseAddr(text)) {
			t.Error("public", text)
		}
	}
}

func TestStopsWithTheReasonOfTheSignal(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	send := &http.Client{Transport: client.GuardedTransport([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/slow", nil)
	res, err := send.Do(req)
	if err == nil {
		_ = res.Body.Close()
		t.Fatal("answered")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
