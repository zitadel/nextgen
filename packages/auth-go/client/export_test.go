package client

import (
	"net/http"
	"net/netip"
	"net/url"
)

// The guards of the client are tested through these names, without a network.
func GuardedTransport(allowed []netip.Prefix) *http.Transport { return guardedTransport(allowed) }

// Public is public for tests.
func Public(ip netip.Addr) bool { return public(ip) }

func Covers(server, address *url.URL) bool { return (&transport{server: server}).covers(address) }
