package mcpauth

import (
	"net/http"
	"net/netip"
	"net/url"
)

// The guards of the client are tested through these names, without a network.
func GuardedTransport(allowed []netip.Prefix) *http.Transport { return guardedTransport(allowed) }

func Covers(server, address *url.URL) bool { return (&transport{server: server}).covers(address) }
