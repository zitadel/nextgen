package client

import (
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// The guards of the client are tested through these names, without a network.
func GuardedTransport(allowed []netip.Prefix) *http.Transport { return guardedTransport(allowed) }

// SetTransport replaces the network of a client.
func SetTransport(c *ZitadelMCPClient, t http.RoundTripper) { c.http.Transport = t }

// Public is public for tests.
func Public(ip netip.Addr) bool { return public(ip) }

func Covers(server, address *url.URL) bool { return (&transport{server: server}).covers(address) }

// PutOwned writes a record of an owner, as the client does.
func (s *ZitadelMemoryTokenStore) PutOwned(owner, key string, value []byte, life time.Duration) {
	s.insert(owner, key, value, life)
}
