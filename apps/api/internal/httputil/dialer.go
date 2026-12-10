package httputil

import (
	"context"
	"net"
	"syscall"
	"time"
)

// DialFunc opens a TCP connection the way net.Dialer.DialContext does.
type DialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// NewDialer returns the hardened egress path for a protocol that is not HTTP,
// such as SMTP to a host a platform user names (ADR 061): the hostname is
// checked against the policy before any connection, and the address actually
// connected to, after name resolution, at dial time. Proxies are not used,
// for the reason [newTransport] gives. The client's Timeout, when set, bounds
// the dial.
func (c ClientConfig) NewDialer() (DialFunc, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	policy, err := NewPolicy(c.DenyList, c.AllowList)
	if err != nil {
		return nil, err
	}
	timeout := 30 * time.Second
	if c.Timeout > 0 {
		timeout = c.Timeout
	}
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	if policy.Enforces() {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil {
				return &net.DNSError{Err: "invalid IP address", Name: host}
			}
			return policy.Check([]net.IP{ip}, host)
		}
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if policy.Enforces() {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if err := policy.CheckAddress(host); err != nil {
				return nil, err
			}
		}
		return dialer.DialContext(ctx, network, address)
	}, nil
}
