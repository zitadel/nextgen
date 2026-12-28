// Package proxy serves the web components of the hosted login on the origin of
// the application, under the reserved path, and passes the calls to ZITADEL.
package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/session"
)

// Path is the reserved path of the web components.
const Path = "/__nextgen"

// WellKnownPath is where RFC 8414 puts the metadata of the OAuth issuers that
// are served under Path. It is outside Path.
const WellKnownPath = "/.well-known/oauth-authorization-server" + Path + "/oauth/"

// maxBody is the largest request that is passed on.
const maxBody = 1 << 20

const serverCookie = "zitadel_session"

// bare is a cookie name without the __Host- prefix.
func bare(name string) string { return strings.TrimPrefix(name, "__Host-") }

// isSessionCookie reports whether a name is a session cookie of the server or
// of any application.
func isSessionCookie(name string) bool {
	return bare(name) == serverCookie || strings.HasPrefix(bare(name), serverCookie+"_")
}

// ZitadelProxyHeaders decides which headers and cookies pass.
type ZitadelProxyHeaders struct {
	// AppCookie is the name of the session cookie of the application.
	AppCookie string
	// SharedCookie is the value of the cookie of the server that goes up, only
	// with the session probe of a browser without a cookie of the application.
	SharedCookie string
	// App is the public address of the application.
	App *url.URL
	// LoginPath is the login page of the application.
	LoginPath string
	// Peer is the address that the request came from.
	Peer string
	// Trusted keeps the X-Forwarded-For of the request.
	Trusted bool
}

// Request removes what must not reach ZITADEL, renames the session cookie and
// says how the request reached the application. The Authorization of the caller
// passes.
func (h ZitadelProxyHeaders) Request(in http.Header) http.Header {
	out := in.Clone()
	for _, name := range []string{"Proxy-Authorization", "Accept-Encoding", "Cookie", "Forwarded"} {
		out.Del(name)
	}
	for name := range out {
		if lower := strings.ToLower(name); strings.HasPrefix(lower, "x-zitadel-") && lower != "x-zitadel-csrf" ||
			strings.HasPrefix(lower, "x-forwarded-") {
			delete(out, name)
		}
	}
	var cookies []string
	own := h.SharedCookie
	for _, c := range (&http.Request{Header: in}).Cookies() {
		switch {
		case c.Name == h.AppCookie:
			own = c.Value
		// Only the cookies of ZITADEL go up: those of the application stay with it.
		case strings.HasPrefix(bare(c.Name), "_z"):
			cookies = append(cookies, c.Name+"="+c.Value)
		}
	}
	if own != "" {
		cookies = append(cookies, "__Host-"+serverCookie+"="+own)
	}
	if len(cookies) > 0 {
		out.Set("Cookie", strings.Join(cookies, "; "))
	}
	out.Set("X-Forwarded-Prefix", Path)
	out.Set("X-Forwarded-Host", h.App.Host)
	out.Set("X-Forwarded-Proto", h.App.Scheme)
	if h.LoginPath != "" {
		// The server accepts a path only, without a query.
		login, _, _ := strings.Cut(h.LoginPath, "?")
		login, _, _ = strings.Cut(login, "#")
		out.Set("X-Zitadel-Login-Path", login)
	}
	if h.Peer != "" {
		chain := h.Peer
		if before := strings.Join(in.Values("X-Forwarded-For"), ", "); h.Trusted && before != "" {
			chain = before + ", " + h.Peer
		}
		out.Set("X-Forwarded-For", chain)
	}
	return out
}

// location moves a redirect onto the application: only the path, the query and
// the fragment of the answer survive, as in the SDKs of the monorepo. A relative
// address resolves against the path of the request.
func location(value string, request *url.URL) (string, bool) {
	u, err := url.Parse(value)
	if err != nil || value == "" || strings.ContainsAny(value, "\\\r\n") || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	target := (&url.URL{Path: request.Path}).ResolveReference(u)
	out := url.URL{Path: "/" + strings.TrimLeft(target.Path, "/"), RawQuery: target.RawQuery, Fragment: target.Fragment}
	return out.String(), true
}

// Response removes encodings, moves redirects onto the application and renames
// the session cookie of the server to the one of the application. An answer that
// writes a session cookie is kept by no cache.
func (h ZitadelProxyHeaders) Response(header http.Header, request *url.URL) {
	cookies := (&http.Response{Header: header}).Cookies()
	header.Del("Set-Cookie")
	header.Del("Content-Encoding")
	for _, c := range cookies {
		session := isSessionCookie(c.Name)
		if bare(c.Name) == serverCookie {
			c.Name, c.Path, c.Domain = h.AppCookie, "/", ""
			c.HttpOnly, c.SameSite, c.Secure = true, http.SameSiteLaxMode, strings.HasPrefix(h.AppCookie, "__Host-")
		} else if session {
			continue
		}
		header.Add("Set-Cookie", c.String())
		if session {
			header.Set("Cache-Control", "private, no-store")
		}
	}
	if value := header.Get("Location"); value != "" {
		header.Del("Location")
		if kept, ok := location(value, request); ok {
			header.Set("Location", kept)
		}
	}
}

// call is what the answer needs to know about its request.
type call struct {
	request *http.Request
	headers ZitadelProxyHeaders
	path    string
}

type callKey struct{}

// ZitadelProxyOption changes a hosted proxy.
type ZitadelProxyOption func(*ZitadelHostedProxy)

// WithLoginPath sets the login page that ZITADEL is told. The default is /login.
func WithLoginPath(path string) ZitadelProxyOption {
	return func(p *ZitadelHostedProxy) { p.loginPath = path }
}

// WithClientAddress reads the address that a request came from, such as from a
// header of a platform. Without it, or when it returns an empty string, the
// address of the connection is used.
func WithClientAddress(address func(*http.Request) string) ZitadelProxyOption {
	return func(p *ZitadelHostedProxy) { p.clientAddress = address }
}

// ZitadelHostedProxy is the handler of the reserved path and of WellKnownPath.
type ZitadelHostedProxy struct {
	hosted        bridge.HostedSession
	app           *url.URL
	loginPath     string
	clientAddress func(*http.Request) string
	proxy         *httputil.ReverseProxy
}

// NewHostedProxy needs the hosted session, the address of ZITADEL and the
// transport. A nil app reads the address of the application from each request.
func NewHostedProxy(hosted *session.ZitadelHostedSession, server, app *url.URL, transport http.RoundTripper, opts ...ZitadelProxyOption) (*ZitadelHostedProxy, error) {
	switch {
	case hosted == nil:
		return nil, fail.ConfigInvalid("sessionSource")
	case server == nil || !wire.Secure(server):
		return nil, fail.ConfigInvalid("issuer")
	case app != nil && app.Host == "":
		return nil, fail.ConfigInvalid("redirectUrl")
	}
	p := &ZitadelHostedProxy{hosted: bridge.Hosted(hosted), app: app, loginPath: config.DefaultLoginPath}
	for _, o := range opts {
		o(p)
	}
	p.proxy = &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(r *httputil.ProxyRequest) {
			c := p.call(r.In)
			r.Out.URL.Path, r.Out.URL.RawPath = c.path, ""
			r.SetURL(server)
			r.Out = r.Out.WithContext(context.WithValue(r.Out.Context(), callKey{}, c))
			r.Out.Header = c.headers.Request(headersOf(r))
			// Only the exchange of a login that the application itself makes
			// carries the secret of the project.
			if r.Out.Header.Get("Authorization") == "" && p.needsSecret(r.In, c) {
				r.Out.Header.Set("Authorization", "Bearer "+p.hosted.ProjectSecret().Reveal())
			}
		},
		ModifyResponse: p.answer,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			problem := failure.ZitadelProblem{Status: http.StatusBadGateway, Title: "ZITADEL is not reachable"}
			problem.Write(w)
		},
	}
	return p, nil
}

// headersOf are the headers to send, with the X-Forwarded-For of the request,
// which ReverseProxy removes before Rewrite.
func headersOf(r *httputil.ProxyRequest) http.Header {
	header := r.Out.Header.Clone()
	if chain := r.In.Header.Values("X-Forwarded-For"); len(chain) > 0 {
		header["X-Forwarded-For"] = chain
	}
	return header
}

func (p *ZitadelHostedProxy) call(r *http.Request) call {
	path := r.URL.Path
	if issuer, ok := strings.CutPrefix(path, WellKnownPath); ok {
		path = "/.well-known/oauth-authorization-server/oauth/" + issuer
	} else {
		path = strings.TrimPrefix(path, Path)
	}
	app := p.app
	if app == nil {
		scheme, host := p.hosted.Origin(r)
		app = &url.URL{Scheme: scheme, Host: host}
	}
	own, shared := p.hosted.Cookies(r)
	peer := p.peer(r)
	c := call{request: r, path: path, headers: ZitadelProxyHeaders{
		AppCookie: own, App: app, LoginPath: p.loginPath, Peer: peer, Trusted: p.hosted.TrustsForwardedHeaders(),
	}}
	if _, err := r.Cookie(own); err != nil && r.Method == http.MethodGet && p.isSession(path, "/sessions/me") {
		if found, err := r.Cookie(shared); err == nil {
			c.headers.SharedCookie = found.Value
		}
	}
	return c
}

// peer is the address that the request came from.
func (p *ZitadelHostedProxy) peer(r *http.Request) string {
	if p.clientAddress != nil {
		if address := p.clientAddress(r); address != "" {
			return address
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// isSession reports whether a path names an operation on the sessions of the
// project, with or without the API prefix.
func (p *ZitadelHostedProxy) isSession(path, operation string) bool {
	return strings.TrimPrefix(path, "/api/v1") == "/projects/"+url.PathEscape(string(p.hosted.ProjectID()))+operation
}

func (p *ZitadelHostedProxy) needsSecret(r *http.Request, c call) bool {
	if r.Method != http.MethodPost || !p.isSession(c.path, "/sessions/exchange") {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin"
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, c.headers.App.Host)
}

// answer rewrites the headers and keeps the cookie of the server and the one of
// the application in step: a session that only the server's cookie holds is
// copied when it is used, and retired when the application signs in or out.
func (p *ZitadelHostedProxy) answer(res *http.Response) error {
	c := res.Request.Context().Value(callKey{}).(call)
	signedIn := false
	for _, cookie := range res.Cookies() {
		signedIn = signedIn || bare(cookie.Name) == serverCookie
	}
	c.headers.Response(res.Header, c.request.URL)
	r := c.request
	_, shared := p.hosted.Cookies(r)
	found, err := r.Cookie(shared)
	if err != nil || found.Value == "" {
		return nil
	}
	add := func(cookie *http.Cookie) {
		res.Header.Add("Set-Cookie", cookie.String())
		res.Header.Set("Cache-Control", "private, no-store")
	}
	signsOut := r.Method == http.MethodDelete && p.isSession(c.path, "/sessions/me")
	signsIn := r.Method == http.MethodPost && p.isSession(c.path, "/sessions/exchange") &&
		res.StatusCode < http.StatusMultipleChoices && signedIn
	switch {
	case signsOut || signsIn:
		if p.hosted.Retire(r.Context(), found.Value, signsOut) {
			add(p.hosted.Cookie(r, shared, "", -1))
		}
	case c.headers.SharedCookie != "" && res.StatusCode == http.StatusOK && !signedIn:
		body, err := wire.Read(res.Body)
		if err != nil {
			return err
		}
		res.Body = io.NopCloser(bytes.NewReader(body))
		if copied := p.hosted.Copy(r, found.Value, res.StatusCode, body); copied != nil {
			add(copied)
		}
	}
	return nil
}

// allowed limits the proxy to the API, the login providers and the OAuth issuer
// of the own project. foreign reports a path that names another issuer.
func (p *ZitadelHostedProxy) allowed(r *http.Request) (ok, foreign bool) {
	own := "/oauth/" + string(p.hosted.ProjectID())
	clean := path.Clean(r.URL.Path) == strings.TrimSuffix(r.URL.Path, "/") &&
		!strings.Contains(r.URL.Path, `\`) &&
		!strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f")
	if rest, found := strings.CutPrefix(r.URL.Path, WellKnownPath); found {
		ok = clean && rest == string(p.hosted.ProjectID())
		return ok, !ok
	}
	rest, found := strings.CutPrefix(r.URL.Path, Path)
	if !found {
		return false, false
	}
	issuer := rest
	for _, name := range []string{"oauth-authorization-server", "openid-configuration"} {
		if cut, found := strings.CutPrefix(rest, "/.well-known/"+name); found {
			issuer = cut
		}
	}
	// An escaped form of oauth or .well-known cannot be shown to be the issuer.
	head, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(r.URL.EscapedPath(), Path), "/"), "/")
	if decoded, err := url.PathUnescape(head); err == nil && decoded != head &&
		(strings.EqualFold(decoded, "oauth") || strings.EqualFold(decoded, ".well-known")) {
		return false, true
	}
	if issuer == "/oauth" || strings.HasPrefix(issuer, "/oauth/") {
		ok = clean && (issuer == own || strings.HasPrefix(issuer, own+"/"))
		return ok, !ok
	}
	return clean && (strings.HasPrefix(rest, "/api/v1/") || strings.HasPrefix(rest, "/idp/")), false
}

// ServeHTTP passes a call of the reserved path to ZITADEL.
func (p *ZitadelHostedProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ok, foreign := p.allowed(r)
	switch {
	case foreign:
		// The answer of the server for an issuer that it does not serve.
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":"invalid_request","error_description":"no authorization server at this issuer"}`)
		return
	case !ok:
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), p.hosted.Timeout())
	defer cancel()
	r = r.WithContext(ctx)
	// Read in full first, so that no part of a larger body reaches ZITADEL.
	if r.Body != nil && r.Body != http.NoBody {
		stop := context.AfterFunc(ctx, func() { _ = http.NewResponseController(w).SetReadDeadline(time.Now()) })
		defer stop()
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, os.ErrDeadlineExceeded) {
				status = http.StatusRequestTimeout
			}
			if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
				status = http.StatusRequestEntityTooLarge
			}
			w.WriteHeader(status)
			return
		}
		stop()
		r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	}
	p.proxy.ServeHTTP(w, r)
}
