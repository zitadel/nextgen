// Package wire sends the outgoing calls of the library: with a time limit, no
// redirects, a size limit on the answer, and stable error codes.
package wire

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.zitadel.com/auth/failure"
)

// MaxBody is the size limit of every body that the library does not trust.
const MaxBody = 1 << 20

// Response is an answer that was read completely.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Do sends the request. A network failure and a status of 500 or more give
// server_unavailable.
func Do(ctx context.Context, client *http.Client, timeout time.Duration, req *http.Request) (Response, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.Jar = nil
	res, err := c.Do(req.WithContext(ctx))
	if err != nil {
		return Response{}, failure.New(failure.CodeServerUnavailable, failure.Cause(err))
	}
	defer func() { _ = res.Body.Close() }()
	body, err := Read(res.Body)
	if err != nil {
		return Response{}, failure.New(failure.CodeServerUnavailable, failure.Cause(err))
	}
	if res.StatusCode >= http.StatusInternalServerError || res.StatusCode == http.StatusTooManyRequests {
		return Response{}, failure.New(failure.CodeServerUnavailable,
			failure.Cause(fmt.Errorf("status %d", res.StatusCode)))
	}
	return Response{Status: res.StatusCode, Header: res.Header, Body: body}, nil
}

// Read reads at most MaxBody bytes and fails on more.
func Read(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, MaxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MaxBody {
		return nil, fmt.Errorf("body is larger than %d bytes", MaxBody)
	}
	return body, nil
}

// Refused builds server_refused from an OAuth error answer.
func Refused(r Response) *failure.ZitadelAuthError {
	var answer struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
		ConsentURL  string `json:"consent_url"`
		Cause       string `json:"cause"`
	}
	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType == "application/json" {
		_ = json.Unmarshal(r.Body, &answer)
	}
	refused := failure.New(failure.CodeServerRefused, failure.Server(answer.Error, answer.Description),
		failure.Cause(fmt.Errorf("status %d", r.Status)))
	if answer.Error == "consent_required" {
		if u, err := url.Parse(answer.ConsentURL); err == nil && answer.ConsentURL != "" {
			refused.ConsentURL = u
		}
		refused.ConsentCause = answer.Cause
	}
	return refused
}

// JSON decodes a successful answer into v, or returns server_refused.
func JSON(r Response, v any) error {
	if r.Status != http.StatusOK && r.Status != http.StatusCreated {
		return Refused(r)
	}
	if err := json.Unmarshal(r.Body, v); err != nil {
		return failure.New(failure.CodeServerRefused, failure.Cause(err))
	}
	return nil
}

// Secure reports whether the address uses https, or http on a loopback host.
func Secure(u *url.URL) bool {
	if u == nil || u.Host == "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	// An address is configuration, so plain http goes to these three hosts only.
	host := u.Hostname()
	return u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}

// Loopback reports whether the host name is the own machine.
func Loopback(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
