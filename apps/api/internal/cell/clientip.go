package cell

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/httputil"
)

// ClientIPHeader carries the caller's address across a relay. A relay goes
// out through the public edge again, which sets X-Forwarded-For to the
// relaying function's address; the receiver takes this header instead, when
// its signature (keyed for the receiver, bound to the address and a time)
// holds.
const ClientIPHeader = "X-Zitadel-Client-IP"

// HostHeader carries, signed, the host a caller asked when a request is
// relayed: past the edge the request has another host (the lead's, a
// deployment's), and the receiver gives the caller's back to Origin checks,
// cookies and redirects.
const HostHeader = "X-Zitadel-Cell-Host"

// platformForwardedHeader marks a request a function sent toward the control
// plane through the edge: one that comes back to a function that would send
// it on again found no control plane at the lead, and stops.
const platformForwardedHeader = "X-Zitadel-Platform-Forwarded"

// signClientIP is the ClientIPHeader value for ip, for target ("cp" for the
// control plane). Only a server holding the hop secret signs one.
func (c Config) signClientIP(target, ip string, now time.Time) string {
	if len(c.Secret) == 0 || ip == "" {
		return ""
	}
	return signStamp(c.hopKey(target), "client-ip:"+target+".", " ", now, "", ip)
}

// trustClientIP makes a relayed caller's address the request's
// X-Forwarded-For when its ClientIPHeader holds for self, and drops the
// header either way.
func (c Config) trustClientIP(r *http.Request, self string, now time.Time) *http.Request {
	v := r.Header.Get(ClientIPHeader)
	if v == "" {
		return r
	}
	r = r.Clone(r.Context())
	r.Header.Del(ClientIPHeader)
	f, ok := verifyStamp(c.hopKey(self), "client-ip:"+self+".", " ", now, "", v, 1)
	if !ok || net.ParseIP(f[0]) == nil {
		return r
	}
	r.Header.Set("X-Forwarded-For", f[0])
	return r.WithContext(httputil.WithVerifiedClientIP(r.Context(), f[0]))
}

// signRelayed is the RelayedHeader value for a relay to target. Without the
// hop secret it is a bare marker no receiver believes.
func (c Config) signRelayed(target string, now time.Time) string {
	key := c.hopKey(target)
	if len(key) == 0 {
		return "1"
	}
	return signStamp(key, "relayed:"+target+".", " ", now, "")
}

// relayedTo says r carries a RelayedHeader signed for self: a server holding
// the hop secret relayed it. Any caller can send the header; one that does
// not verify leaves r routed as it entered.
func (c Config) relayedTo(r *http.Request, self string, now time.Time) bool {
	_, ok := verifyStamp(c.hopKey(self), "relayed:"+self+".", " ", now, "", r.Header.Get(RelayedHeader), 0)
	return ok
}

// signHost is the HostHeader value for host, for target.
func (c Config) signHost(target, host string, now time.Time) string {
	if len(c.Secret) == 0 || host == "" || strings.ContainsAny(host, " /\\") {
		return ""
	}
	return signStamp(c.hopKey(target), "host:"+target+".", " ", now, "", host)
}

// trustedHost is the host a request's HostHeader holds for target.
func (c Config) trustedHost(r *http.Request, target string, now time.Time) (string, bool) {
	f, ok := verifyStamp(c.hopKey(target), "host:"+target+".", " ", now, "", r.Header.Get(HostHeader), 1)
	if !ok || f[0] == "" {
		return "", false
	}
	return f[0], true
}
