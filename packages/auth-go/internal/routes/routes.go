// Package routes serves the routes of the login, the logout and the proxy.
package routes

import (
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/wire"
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

// refuse answers a route with the code as text.
func refuse(w http.ResponseWriter, err error) {
	answer(w, status(err), err)
}

func answer(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain;charset=UTF-8")
	w.WriteHeader(code)
	_, _ = io.WriteString(w, string(failure.CodeOf(err))) //nolint:gosec // One of the fixed codes.
}

// crossSite reports a form of another site, which must not act for the user.
// Without a configured address the browser's own statement decides, else the host.
func (h *Handler) crossSite(r *http.Request) bool {
	site, origin := r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Origin")
	if site != "" && site != "same-origin" && site != "none" {
		return true
	}
	if origin == "" {
		return false
	}
	if app := h.parts.App; app != nil {
		return !strings.EqualFold(origin, app.Scheme+"://"+withoutDefaultPort(app))
	}
	host := r.Host
	if h.parts.Host != nil {
		host = h.parts.Host(r)
	}
	u, err := url.Parse(origin)
	return site == "" && (err != nil || !strings.EqualFold(u.Host, host))
}

func withoutDefaultPort(u *url.URL) string {
	port := map[string]string{"https": ":443", "http": ":80"}[u.Scheme]
	return strings.TrimSuffix(u.Host, port)
}

// resource reports whether the value can name an API.
func resource(value string) bool {
	u, err := url.Parse(value)
	return err == nil && wire.Secure(u) && strings.TrimSpace(value) == value && !strings.ContainsAny(value, "?#")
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
	// App is the configured address of the application, or nil.
	App *url.URL
	// Host is the public host of a request. Nil reads the request.
	Host func(*http.Request) string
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
	methods := map[string]map[string]http.Handler{}
	add := func(method, path string, handler http.Handler) error {
		if path == "" {
			return nil
		}
		if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "{}") || seen[method+path] || (method != "" && seen[path]) {
			return fail.ConfigInvalid("routes")
		}
		seen[method+path] = true
		// A receiver answers every method itself.
		if method == "" {
			h.mux.Handle(path, handler)
			h.patterns = append(h.patterns, "POST "+path)
			return nil
		}
		if methods[path] == nil {
			byMethod := map[string]http.Handler{}
			methods[path] = byMethod
			h.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
				if found := byMethod[r.Method]; found != nil {
					found.ServeHTTP(w, r)
					return
				}
				w.WriteHeader(http.StatusNotFound)
			})
		}
		methods[path][method] = handler
		h.patterns = append(h.patterns, method+" "+path)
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
		if err := add("POST", parts.Routes.Logout, http.HandlerFunc(h.logout)); err != nil {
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
		if err := add("", path, receiver); err != nil {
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
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var resources []identifier.ZitadelResourceURL
	if q.Has("resource") {
		// The first one counts. The browser sent it, so a wrong one is not a fault of the configuration.
		if !resource(q.Get("resource")) {
			answer(w, http.StatusBadRequest, failure.New(failure.CodeConfigInvalid))
			return
		}
		resources = []identifier.ZitadelResourceURL{identifier.ZitadelResourceURL(q.Get("resource"))}
	}
	redirect, err := h.parts.Login.Start(r.Context(), login.ZitadelLoginStartOptions{
		ReturnTo: q.Get("return_to"), Team: identifier.ZitadelTeamID(q.Get("team")),
		LoginHint: q.Get("login_hint"), Previous: r.Cookies(),
		Resources: resources,
	})
	if err != nil {
		refuse(w, err)
		return
	}
	send(w, r, redirect.Cookies, redirect.Location, http.StatusFound)
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	result, err := h.parts.Login.Finish(r)
	if err != nil {
		refuse(w, err)
		return
	}
	send(w, r, result.Cookies, result.ReturnTo, http.StatusSeeOther)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if h.crossSite(r) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
	redirect, err := h.parts.Logout.Start(r, logout.ZitadelLogoutStartOptions{
		ReturnTo: r.FormValue("return_to"), RevokeTokens: true,
	})
	if err != nil {
		refuse(w, err)
		return
	}
	send(w, r, redirect.Cookies, redirect.Location, http.StatusSeeOther)
}

func (h *Handler) logoutReturn(w http.ResponseWriter, r *http.Request) {
	redirect, err := h.parts.Logout.Finish(r)
	if err != nil {
		refuse(w, err)
		return
	}
	send(w, r, redirect.Cookies, redirect.Location, http.StatusSeeOther)
}
