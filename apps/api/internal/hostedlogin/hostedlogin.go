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

const scriptPath = "/hosted-login.js"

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

// crossOrigin tells the page's own calls from those another site makes a
// browser send, as the server does for a session cookie.
var crossOrigin = http.NewCrossOriginProtection()

// Config is what the hosted login needs of the server.
type Config struct {
	// Origins are the server's own, where it answers with all it serves.
	Origins []string
	// Addresses are the server's, which a call that looks for its API on a
	// project's hostname is told.
	Addresses api.Addresses
	// Serving looks up the verified domain a request's Host names, nil for
	// none.
	Serving func(ctx context.Context, host string) (*domain.ProjectDomain, error)
	// SignedIn reports whether the request carries a live session of a person
	// of the project.
	SignedIn func(r *http.Request, projectID string) (bool, error)
	// PublishableKey is the project's browser-safe key, with which the page's
	// sign-in is exchanged for a session.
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
	mux.Handle("GET "+domain.LoginPath, own(h.login))
	mux.Handle("GET /{$}", own(h.home))
	mux.Handle("GET "+scriptPath, own(h.script))
	mux.Handle("/", own(h.elsewhere))

	// The calls the components make and the external sign-in's way back.
	project := client.PathPrefix + "/projects/{project}"
	for _, pattern := range []string{
		project + "/flows",
		project + "/flows/{flow}",
		project + "/flows/{flow}/submit",
		project + "/sessions/me",
		project + "/sessions/me/csrf",
	} {
		mux.Handle(pattern, h.ofThePage(next))
	}
	mux.Handle(project+"/sessions/exchange", h.ofThePage(http.HandlerFunc(h.exchange)))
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
	unknown := securityheaders.Middleware(own(nobodys))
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
			// A name of the local machine that no project has is the server's.
			if isLocal(r.Host) {
				next.ServeHTTP(w, r)
				return
			}
			unknown.ServeHTTP(w, r)
			return
		}
		hosted.ServeHTTP(w, arrivedOn(r, serving, serving.Origin(cfg.Addresses.Server)))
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
// what no project can have, which is an address or a name without a dot (as
// containers call each other).
func isOwn(ownHosts []string, host string) bool {
	host = nameOf(host)
	if !strings.Contains(host, ".") || slices.Contains(ownHosts, host) {
		return true
	}
	_, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil
}

// isLocal reports whether a request's Host is a name of the local machine.
func isLocal(host string) bool {
	return domain.IsLoopbackOrigin("http://" + nameOf(host))
}

// nameOf is host in lower case, without its port and a final dot.
func nameOf(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

// arrivedOn is r as a request to serving's hostname, whose origin is origin,
// and to nothing else. What a caller says in the forwarded headers of an app's
// SDK proxy counts for nothing here: read further in, it would name another
// issuer or page. The hostname is spelled as the browser spells it in an
// origin, without https's port; any other port stays, and is refused unless it
// is the origin's.
func arrivedOn(r *http.Request, serving *domain.ProjectDomain, origin string) *http.Request {
	r = r.Clone(service.WithHostedDomain(r.Context(), &service.HostedDomain{
		ProjectID: serving.ProjectID,
		Origin:    origin,
	}))
	r.Header.Del("X-Forwarded-Host")
	r.Header.Del("X-Forwarded-Prefix")
	if _, port, err := net.SplitHostPort(r.Host); err != nil || port == "443" {
		r.Host = serving.Hostname
	}
	return r
}

// ofThePage gives next the calls the page makes: those that name the project
// whose domain this is and bring no bearer. A person's token and a project's
// secret reach further than this login, and the hostname's DNS is the
// customer's: a caller that sends one here learns the API's address before
// anything reads it, today and not on the day the hostname points elsewhere.
func (h *handler) ofThePage(next http.Handler) http.Handler {
	elsewhere := h.cfg.Observe(http.HandlerFunc(h.elsewhere))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("project") != service.HostedDomainFromContext(r.Context()).ProjectID || len(r.Header.Values("Authorization")) > 0 {
			elsewhere.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// exchange turns the page's finished sign-in into a session, which takes a key
// of the project's. It is added here, as an app's SDK proxy adds its secret,
// and as there only to a call of the page itself: another site could otherwise
// have a visitor's browser exchange a sign-in of its own.
func (h *handler) exchange(w http.ResponseWriter, r *http.Request) {
	if crossOrigin.Check(r) == nil {
		key, err := h.cfg.PublishableKey(r.Context(), service.HostedDomainFromContext(r.Context()).ProjectID)
		if err != nil {
			h.cfg.Observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fail(w, r, err) })).ServeHTTP(w, r)
			return
		}
		r.Header.Set("Authorization", "Bearer "+key)
	}
	h.next.ServeHTTP(w, r)
}

// elsewhere answers what is not on a project's hostname. A program, or an agent
// that took the login's address for the server's, is told where the API is. A
// person gets the page of every wrong address.
func (h *handler) elsewhere(w http.ResponseWriter, r *http.Request) {
	projectID := service.HostedDomainFromContext(r.Context()).ProjectID
	message := "This hostname serves only the login of project " + projectID + " and takes no API credential. The API is at " + h.cfg.Addresses.API
	if h.cfg.Addresses.MCP != "" {
		message += " and the MCP endpoint at " + h.cfg.Addresses.MCP
	}
	api.NotFound(w, r, &errorpage.Link{Label: "Sign in", Href: "/"}, domain.ErrRequestWrongHost(domain.RequestWrongHostDetails{
		ProjectID: projectID,
		APIURL:    h.cfg.Addresses.API,
		MCPURL:    h.cfg.Addresses.MCP,
	}).WithMessage(message+"."))
}

// nobodys answers on a hostname that is neither the server's own nor a
// project's. The message is for who set up the DNS record or the server.
func nobodys(w http.ResponseWriter, r *http.Request) {
	api.NotFound(w, r, nil, domain.ErrRequestNotFound().WithMessage(
		"Nothing answers on this hostname: no project has verified it, and the server's own are in server.public_base and server.console_origins."))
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
		http.Redirect(w, r, domain.LoginPath, http.StatusSeeOther)
		return
	}
	h.page(w, r, "Signed in", true)
}

func (h *handler) page(w http.ResponseWriter, r *http.Request, title string, signedIn bool) {
	var body bytes.Buffer
	if err := pageTemplate.Execute(&body, struct {
		Title, Script, ProjectID string
		SignedIn                 bool
	}{title, scriptPath + "?v=" + h.scriptTag, service.HostedDomainFromContext(r.Context()).ProjectID, signedIn}); err != nil {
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
