package cell

import (
	"crypto/hmac"
	"net"
	"net/http"
	"strconv"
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

const clientIPTTL = 30 * time.Second

// signClientIP is the ClientIPHeader value for ip, for target ("cp" for the
// control plane). Only a server holding the hop secret signs one.
func (c Config) signClientIP(target, ip string, now time.Time) string {
	if len(c.Secret) == 0 || ip == "" {
		return ""
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	return ip + " " + ts + " " + sign(c.hopKey(target), "client-ip:"+target+"."+ip+"."+ts)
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
	parts := strings.Split(v, " ")
	if len(parts) != 3 || net.ParseIP(parts[0]) == nil {
		return r
	}
	unix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return r
	}
	if d := now.Sub(time.Unix(unix, 0)); d > clientIPTTL || d < -clientIPTTL {
		return r
	}
	key := c.hopKey(self)
	if len(key) == 0 || !hmac.Equal([]byte(parts[2]), []byte(sign(key, "client-ip:"+self+"."+parts[0]+"."+parts[1]))) {
		return r
	}
	r.Header.Set("X-Forwarded-For", parts[0])
	return r.WithContext(httputil.WithVerifiedClientIP(r.Context(), parts[0]))
}

// requestClientIP is the caller's address as the server reads it
// (httputil.ClientIP).
func requestClientIP(r *http.Request) string {
	return httputil.ClientIP(r)
}

// signRelayed is the RelayedHeader value for a relay to target: a time and
// its signature, keyed for the receiver. Without the hop secret it is a bare
// marker no receiver believes.
func (c Config) signRelayed(target string, now time.Time) string {
	key := c.hopKey(target)
	if len(key) == 0 {
		return "1"
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	return ts + " " + sign(key, "relayed:"+target+"."+ts)
}

// relayedTo says r carries a RelayedHeader signed for self within
// clientIPTTL: a server holding the hop secret relayed it. Any caller can
// send the header; one that does not verify leaves r routed as it entered.
func (c Config) relayedTo(r *http.Request, self string, now time.Time) bool {
	ts, sig, ok := strings.Cut(r.Header.Get(RelayedHeader), " ")
	if !ok {
		return false
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	if d := now.Sub(time.Unix(unix, 0)); d > clientIPTTL || d < -clientIPTTL {
		return false
	}
	key := c.hopKey(self)
	return len(key) > 0 && hmac.Equal([]byte(sig), []byte(sign(key, "relayed:"+self+"."+ts)))
}
