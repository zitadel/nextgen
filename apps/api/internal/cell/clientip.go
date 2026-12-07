package cell

import (
	"crypto/hmac"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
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
	return r
}

// requestClientIP is the caller's address as the server reads it: the first
// X-Forwarded-For hop, else the peer.
func requestClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := strings.TrimSpace(first); net.ParseIP(ip) != nil {
			return ip
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return ""
}
