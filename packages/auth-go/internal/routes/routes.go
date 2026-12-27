// Package routes serves the routes of the login, the logout and the proxy.
package routes

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/proxy"
)

// SetSessionCookies writes the cookies of a session, which no cache may keep.
func SetSessionCookies(w http.ResponseWriter, cookies []*http.Cookie) {
	for _, c := range cookies {
		http.SetCookie(w, c)
	}
	if len(cookies) > 0 {
		w.Header().Set("Cache-Control", "private, no-store")
	}
}

// Fail answers with a problem document.
func Fail(w http.ResponseWriter, status int, err error) {
	code := failure.CodeOf(err)
	problem := failure.ZitadelProblem{Status: status, Title: http.StatusText(status)}
	if code != "" {
		problem.Extensions = map[string]any{"code": string(code)}
	}
	problem.Write(w)
}

func status(err error) int {
	switch code := failure.CodeOf(err); code {
	case "":
		return http.StatusInternalServerError
	case failure.CodeLoginRequired:
		return http.StatusUnauthorized
	default:
		return code.HTTPStatus()
	}
}

// Paths are the paths that the route handler serves. An empty path is
// not served.
type Paths struct {
	Login    string
	Callback string
	// Logout takes a POST from the application itself.
	Logout       string
	LogoutReturn string
}

// Parts are all helpers of a route handler.
type Parts struct {
	Routes Paths
	Login  *login.ZitadelLogin
	Logout *logout.ZitadelLogout
	// Receivers are the handlers of logout messages, by path.
	Receivers map[string]logout.ZitadelLogoutReceiver
	// Proxy serves the reserved path of the web components, and proxy.WellKnownPath.
	ProxyPath string
	Proxy     http.Handler
}

// Handler serves the login, callback, logout and proxy routes.
type Handler struct {
	mux   *http.ServeMux
	parts Parts
	// patterns are the served routes, as "METHOD path", for framework packages.
	patterns []string
}

// New needs the parts.
func New(parts Parts) (*Handler, error) {
	h := &Handler{mux: http.NewServeMux(), parts: parts}
	seen := map[string]bool{}
	add := func(method, path string, handler http.Handler) error {
		if path == "" {
			return nil
		}
		if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "{}") || seen[method+path] {
			return fail.ConfigInvalid("routes")
		}
		seen[method+path] = true
		h.mux.Handle(strings.TrimSpace(method+" "+path), handler)
		h.patterns = append(h.patterns, strings.TrimSpace(method+" "+path))
		return nil
	}
	if parts.Login != nil {
		if err := add("GET", parts.Routes.Login, http.HandlerFunc(h.login)); err != nil {
			return nil, err
		}
		if err := add("GET", parts.Routes.Callback, http.HandlerFunc(h.callback)); err != nil {
			return nil, err
		}
	}
	if parts.Logout != nil {
		sameOrigin := http.NewCrossOriginProtection()
		if err := add("POST", parts.Routes.Logout, sameOrigin.Handler(http.HandlerFunc(h.logout))); err != nil {
			return nil, err
		}
		if err := add("GET", parts.Routes.LogoutReturn, http.HandlerFunc(h.logoutReturn)); err != nil {
			return nil, err
		}
	}
	for path, receiver := range parts.Receivers {
		if receiver == nil {
			return nil, fail.ConfigInvalid("logoutReceivers")
		}
		if err := add("POST", path, receiver); err != nil {
			return nil, err
		}
	}
	if parts.Proxy != nil {
		for _, path := range []string{parts.ProxyPath + "/", proxy.WellKnownPath} {
			h.mux.Handle(path, parts.Proxy)
			h.patterns = append(h.patterns, path)
		}
	}
	return h, nil
}

// Patterns lists the served routes. A route without a method serves every path
// below it.
func (h *Handler) Patterns() []string { return slices.Clone(h.patterns) }

// ServeHTTP serves the routes.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func send(w http.ResponseWriter, r *http.Request, cookies []*http.Cookie, to *url.URL, code int) {
	w.Header().Set("Cache-Control", "no-store")
	SetSessionCookies(w, cookies)
	http.Redirect(w, r, to.String(), code)
}

// resources are the APIs that the address of the login names. The login server
// decides which of them it grants.
func resources(values []string) []identifier.ZitadelResourceURL {
	var out []identifier.ZitadelResourceURL
	for _, value := range values {
		out = append(out, identifier.ZitadelResourceURL(value))
	}
	return out
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect, err := h.parts.Login.Start(r.Context(), login.ZitadelLoginStartOptions{
		ReturnTo: q.Get("return_to"), Team: identifier.ZitadelTeamID(q.Get("team")),
		LoginHint: q.Get("login_hint"), Previous: r.Cookies(),
		Resources: resources(q["resource"]),
	})
	if err != nil {
		Fail(w, status(err), err)
		return
	}
	send(w, r, redirect.Cookies, redirect.Location, http.StatusFound)
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	result, err := h.parts.Login.Finish(r)
	if err != nil {
		Fail(w, status(err), err)
		return
	}
	send(w, r, result.Cookies, result.ReturnTo, http.StatusSeeOther)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
	redirect, err := h.parts.Logout.Start(r, logout.ZitadelLogoutStartOptions{
		ReturnTo: r.FormValue("return_to"), RevokeTokens: true,
	})
	if err != nil {
		Fail(w, status(err), err)
		return
	}
	send(w, r, redirect.Cookies, redirect.Location, http.StatusSeeOther)
}

func (h *Handler) logoutReturn(w http.ResponseWriter, r *http.Request) {
	redirect, err := h.parts.Logout.Finish(r)
	if err != nil {
		Fail(w, status(err), err)
		return
	}
	send(w, r, redirect.Cookies, redirect.Location, http.StatusSeeOther)
}
