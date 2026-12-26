// Package proxy serves the web components of the hosted login on the origin of
// the application, under the reserved path, and passes the calls to ZITADEL.
package proxy

import (
	"context"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/session"
)

// Path is the reserved path of the web components.
const Path = "/__nextgen"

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
	// App is the public address of the application.
	App *url.URL
}

// Request removes what must not reach ZITADEL and renames the session cookie.
func (h ZitadelProxyHeaders) Request(in http.Header) http.Header {
	out := in.Clone()
	for _, name := range []string{"Authorization", "Proxy-Authorization", "Accept-Encoding", "Cookie", "Forwarded"} {
		out.Del(name)
	}
	for name := range out {
		if lower := strings.ToLower(name); strings.HasPrefix(lower, "x-zitadel-") && lower != "x-zitadel-csrf" ||
			strings.HasPrefix(lower, "x-forwarded-") {
			delete(out, name)
		}
	}
	var cookies []string
	for _, c := range (&http.Request{Header: in}).Cookies() {
		switch {
		case c.Name == h.AppCookie:
			cookies = append(cookies, "__Host-"+serverCookie+"="+c.Value)
		case isSessionCookie(c.Name), strings.HasPrefix(bare(c.Name), "zitadel-"):
		default:
			cookies = append(cookies, c.Name+"="+c.Value)
		}
	}
	if len(cookies) > 0 {
		out.Set("Cookie", strings.Join(cookies, "; "))
	}
	out.Set("X-Forwarded-Prefix", Path)
	out.Set("X-Forwarded-Host", h.App.Host)
	out.Set("X-Forwarded-Proto", h.App.Scheme)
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
// the session cookie of the server to the one of the application.
func (h ZitadelProxyHeaders) Response(header http.Header, request *url.URL) {
	cookies := (&http.Response{Header: header}).Cookies()
	header.Del("Set-Cookie")
	header.Del("Content-Encoding")
	for _, c := range cookies {
		if bare(c.Name) == serverCookie {
			c.Name, c.Path, c.Domain = h.AppCookie, "/", ""
			c.HttpOnly, c.SameSite, c.Secure = true, http.SameSiteLaxMode, strings.HasPrefix(h.AppCookie, "__Host-")
		} else if isSessionCookie(c.Name) {
			continue
		}
		header.Add("Set-Cookie", c.String())
	}
	if value := header.Get("Location"); value != "" {
		header.Del("Location")
		if kept, ok := location(value, request); ok {
			header.Set("Location", kept)
		}
	}
}

// inbound keys the address that the browser asked for.
type inbound struct{}

// ZitadelHostedProxy is the handler of the reserved path.
type ZitadelHostedProxy struct {
	hosted  *session.ZitadelHostedSession
	headers ZitadelProxyHeaders
	proxy   *httputil.ReverseProxy
}

// NewHostedProxy needs the hosted session, the address of ZITADEL, the public
// address of the application and the transport.
func NewHostedProxy(hosted *session.ZitadelHostedSession, server, app *url.URL, transport http.RoundTripper) (*ZitadelHostedProxy, error) {
	switch {
	case hosted == nil:
		return nil, failure.ConfigInvalid("sessionSource")
	case server == nil || !wire.Secure(server):
		return nil, failure.ConfigInvalid("issuer")
	case app == nil || app.Host == "":
		return nil, failure.ConfigInvalid("redirectUrl")
	}
	p := &ZitadelHostedProxy{hosted: hosted, headers: ZitadelProxyHeaders{AppCookie: hosted.CookieName(), App: app}}
	p.proxy = &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(r *httputil.ProxyRequest) {
			rest := strings.TrimPrefix(r.In.URL.Path, Path)
			r.Out.URL.Path, r.Out.URL.RawPath = rest, ""
			r.SetURL(server)
			r.Out = r.Out.WithContext(context.WithValue(r.Out.Context(), inbound{}, r.In.URL))
			r.Out.Header = p.headers.Request(r.Out.Header)
			// Only the exchange of a login that the application itself makes
			// carries the secret of the project.
			if p.needsSecret(r.In, rest) {
				r.Out.Header.Set("Authorization", "Bearer "+hosted.ProjectSecret().Reveal())
			}
		},
		ModifyResponse: func(res *http.Response) error {
			p.headers.Response(res.Header, res.Request.Context().Value(inbound{}).(*url.URL))
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			problem := failure.ZitadelProblem{Status: http.StatusBadGateway, Title: "ZITADEL is not reachable"}
			problem.Write(w)
		},
	}
	return p, nil
}

func (p *ZitadelHostedProxy) needsSecret(r *http.Request, rest string) bool {
	project := url.PathEscape(string(p.hosted.ProjectID()))
	if r.Method != http.MethodPost || strings.TrimPrefix(rest, "/api/v1") != "/projects/"+project+"/sessions/exchange" {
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
	return err == nil && strings.EqualFold(u.Host, p.headers.App.Host)
}

// allowed limits the proxy to the API, the login providers and the OAuth paths
// of the own project.
func (p *ZitadelHostedProxy) allowed(r *http.Request) bool {
	rest, ok := strings.CutPrefix(r.URL.Path, Path)
	if !ok || path.Clean(rest) != strings.TrimSuffix(rest, "/") || strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") {
		return false
	}
	own := "/oauth/" + string(p.hosted.ProjectID())
	for _, prefix := range []string{"/api/v1/", "/idp/", own + "/", "/.well-known/oauth-authorization-server" + own} {
		if strings.HasPrefix(rest, prefix) {
			return true
		}
	}
	return false
}

// ServeHTTP passes a call of the reserved path to ZITADEL.
func (p *ZitadelHostedProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !p.allowed(r) {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	p.proxy.ServeHTTP(w, r)
}
