// Package hostedlogin serves a project's login on the project's own hostname
// (ADR 104): the page itself, and in front of the server's mux the rule that
// nothing but the login answers there.
package hostedlogin

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/oidc/v3/pkg/oidc"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errorpage"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/securityheaders"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	loginPath  = "/login"
	scriptPath = "/hosted-login.js"
)

//go:embed page.html
var pageHTML string

var pageTemplate = template.Must(template.New("page").Parse(pageHTML))

// policy is the page's Content-Security-Policy. The components insert their
// own styles, and a project's logo may be any https URL (logo_url).
var policy = securityheaders.Policy(
	"default-src 'none'",
	strings.Join(append([]string{"script-src 'self'"}, securityheaders.InlineScriptHashes(pageHTML)...), " "),
	"style-src 'self' 'unsafe-inline'",
	"img-src 'self' data: https:",
	"font-src 'self' data:",
	"connect-src 'self'",
	"base-uri 'none'",
	"form-action 'self'",
	"frame-ancestors 'none'",
	"report-uri "+securityheaders.ReportPath,
)

// Config is what the hosted login needs of the server.
type Config struct {
	// Origins are the server's own, where it answers with all it serves.
	Origins []string
	// Serving looks up the verified domain a request's Host names, nil for
	// none.
	Serving func(ctx context.Context, host string) (*domain.ProjectDomain, error)
	// SignedIn reports whether the request carries a live session of a person
	// of the project.
	SignedIn func(r *http.Request, projectID string) (bool, error)
	// PublishableKey is the project's browser-safe key, which the page
	// carries as an app's page does.
	PublishableKey func(ctx context.Context, projectID string) (string, error)
	// Script is the login's components as one script.
	Script []byte
	// Observe gives a handler the request ID, the access log and panic
	// recovery.
	Observe func(http.Handler) http.Handler
}

type handler struct {
	cfg       Config
	scriptTag string
	next      http.Handler
}

// New puts the hosted login in front of next, the server's own mux. A request
// whose Host is a project's verified domain gets that project's login and the
// calls the login makes, and nothing else the server serves. A request to the
// server's own address goes to next as it came. Any other hostname is one that
// no project has proved, or no longer has: nothing answers there, or the
// console and the API would, on a name that a customer points at this server.
//
// Only Host decides, never X-Forwarded-Host, which any caller can send: a
// proxy in front of the server has to pass Host on.
func New(cfg Config, next http.Handler) http.Handler {
	sum := sha256.Sum256(cfg.Script)
	h := &handler{cfg: cfg, scriptTag: hex.EncodeToString(sum[:8]), next: next}

	own := func(handler http.HandlerFunc) http.Handler { return cfg.Observe(handler) }
	mux := http.NewServeMux()
	mux.Handle("GET "+loginPath, own(h.login))
	mux.Handle("GET /{$}", own(h.home))
	mux.Handle("GET "+scriptPath, own(h.script))
	mux.Handle("/", own(api.OgenNotFound(nil)))

	// The calls the components make and the external sign-in's way back.
	project := client.PathPrefix + "/projects/{project}"
	for _, pattern := range []string{
		project + "/flows",
		project + "/flows/{flow}",
		project + "/flows/{flow}/submit",
		project + "/sessions/exchange",
		project + "/sessions/me",
		project + "/sessions/me/csrf",
	} {
		mux.HandleFunc(pattern, h.ofThisProject)
	}
	mux.Handle(api.IDPCallbackPattern, next)
	mux.Handle(api.IDPCallbackUpstreamPattern, next)
	mux.Handle(securityheaders.ReportPath, next)

	// The project's authorization server. No other answers on the hostname, so
	// the addresses there leave the project out and the issuer is the hostname
	// itself.
	mux.HandleFunc(oidc.AuthorizationServerMetadataEndpoint, h.passedOnTo(oidc.AuthorizationServerMetadataEndpoint+oauth.Prefix+"/", ""))
	for _, endpoint := range oauth.EndpointPaths() {
		mux.HandleFunc(oauth.Prefix+endpoint, h.passedOnTo(oauth.Prefix+"/", endpoint))
	}

	ownHosts := hostsOf(cfg.Origins)
	hosted := securityheaders.Middleware(middleware.WithMuxRoute(mux, "/"))
	unknown := securityheaders.Middleware(own(api.OgenNotFound(nil)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A probe asks about the server, whatever name it reached it by, and
		// has to answer while the database does not.
		if api.IsProbePath(r.URL.Path) || isOwn(ownHosts, r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		serving, err := cfg.Serving(r.Context(), r.Host)
		if err != nil {
			// It may be a customer's hostname.
			securityheaders.Middleware(own(func(w http.ResponseWriter, r *http.Request) {
				fail(w, r, err)
			})).ServeHTTP(w, r)
			return
		}
		if serving == nil {
			unknown.ServeHTTP(w, r)
			return
		}
		hosted.ServeHTTP(w, arrivedOn(r, serving))
	})
}

func hostsOf(origins []string) []string {
	var hosts []string
	for _, origin := range origins {
		if u, err := url.Parse(origin); err == nil {
			hosts = append(hosts, u.Hostname())
		}
	}
	return hosts
}

// isOwn reports whether a request's Host is the server's: one of ownHosts, or
// what no project can have, which is an address, a name without a dot (as
// containers call each other) or one of the local machine.
func isOwn(ownHosts []string, host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || slices.Contains(ownHosts, host) {
		return true
	}
	_, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil
}

// arrivedOn is r as a request to serving's hostname and to nothing else. What
// a caller says in the forwarded headers of an app's SDK proxy counts for
// nothing here: read further in, it would name another issuer or page. The
// hostname is spelled as the browser spells it in an origin, without https's
// port; any other port stays, and is refused as an origin.
func arrivedOn(r *http.Request, serving *domain.ProjectDomain) *http.Request {
	r = r.Clone(service.WithHostedDomain(r.Context(), &service.HostedDomain{
		ProjectID: serving.ProjectID,
		Hostname:  serving.Hostname,
	}))
	r.Header.Del("X-Forwarded-Host")
	r.Header.Del("X-Forwarded-Prefix")
	if _, port, err := net.SplitHostPort(r.Host); err != nil || port == "443" {
		r.Host = serving.Hostname
	}
	return r
}

// ofThisProject passes a call on when it names the project whose domain this
// is. Another project's login has its own hostname.
func (h *handler) ofThisProject(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("project") != service.HostedDomainFromContext(r.Context()).ProjectID {
		h.cfg.Observe(api.OgenNotFound(nil)).ServeHTTP(w, r)
		return
	}
	h.next.ServeHTTP(w, r)
}

// passedOnTo passes a call on to where the server serves it for any project,
// which is before, the project's ID and after.
func (h *handler) passedOnTo(before, after string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = before + service.HostedDomainFromContext(r.Context()).ProjectID + after
		r.URL.RawPath = ""
		h.next.ServeHTTP(w, r)
	}
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) { h.page(w, r, "Sign in", false) }

// home is where a sign-in ends that no app started: it says who is signed in
// and signs them out. A cookie whose session has ended is nobody.
func (h *handler) home(w http.ResponseWriter, r *http.Request) {
	signedIn, err := h.cfg.SignedIn(r, service.HostedDomainFromContext(r.Context()).ProjectID)
	if err != nil {
		fail(w, r, err)
		return
	}
	if !signedIn {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, loginPath, http.StatusSeeOther)
		return
	}
	h.page(w, r, "Signed in", true)
}

func (h *handler) page(w http.ResponseWriter, r *http.Request, title string, signedIn bool) {
	projectID := service.HostedDomainFromContext(r.Context()).ProjectID
	key, err := h.cfg.PublishableKey(r.Context(), projectID)
	if err != nil {
		fail(w, r, err)
		return
	}
	var body bytes.Buffer
	if err := pageTemplate.Execute(&body, struct {
		Title, Script, ProjectID, PublishableKey string
		SignedIn                                 bool
	}{title, scriptPath + "?v=" + h.scriptTag, projectID, key, signedIn}); err != nil {
		fail(w, r, err)
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set(securityheaders.PolicyHeader, policy)
	_, _ = w.Write(body.Bytes())
}

// script serves the components. The page names them by their content, so a
// browser keeps what it loaded until a new server brings another build; while
// two builds are live, one asks the other for a script it does not have and
// gets the current one, which it does not keep.
func (h *handler) script(w http.ResponseWriter, r *http.Request) {
	cache := "no-cache"
	if r.URL.Query().Get("v") == h.scriptTag {
		cache = "public, max-age=31536000, immutable"
	}
	header := w.Header()
	header.Set("Content-Type", "text/javascript; charset=utf-8")
	header.Set("Cache-Control", cache)
	header.Set("ETag", `"`+h.scriptTag+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(h.cfg.Script))
}

// fail answers a request the server could not decide or serve: a page for a
// person, the API's envelope for a program.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if _, ok := errors.AsType[domain.Error](err); !ok {
		err = domain.ErrInternal(err)
	}
	if !errorpage.Wants(r) {
		api.OgenErrorHandler(0)(r.Context(), w, r, err)
		return
	}
	errlog.LogFault(r.Context(), err)
	errorpage.Write(w, r, errorpage.Page{
		Status:      http.StatusInternalServerError,
		Title:       "Sign-in is not available",
		Description: "Something went wrong on our side. Try again in a moment.",
	})
}
