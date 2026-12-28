package api

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

// Router is a generated server as MountAPI mounts it: it serves a request,
// and it tells which operation a request names.
type Router interface {
	http.Handler
	FindPath(method string, u *url.URL) (api.Route, bool)
}

// Servers are the mounts of the resource API (ADR 077): one handler,
// served by a generated server per mount.
type Servers struct {
	// API answers every operation under client.PathPrefix.
	API Router
	// Probes answers the health probes at the root, which stays their home
	// for good.
	Probes Router
	// Root answers every operation at its root path until 1.0.0, and marks
	// its spans and metrics with RootPathAttribute.
	Root Router
	// PlatformProjectID is the platform project, which serves the platform's
	// own paths (/platform/users and the like). Its project paths are
	// refused.
	PlatformProjectID string
	// Placement says which projects the project paths serve: those of the
	// server's cell (domain.DefaultCellID unless set), and how a project of
	// another cell is answered (ADR 103 §8, §11).
	Placement ProjectPlacement
	// Proofs reads the DPoP proof beside a token ([dpop.Middleware]), nil
	// where the server takes no token bound to a key. It passes such a token
	// on as a bearer token and leaves it to the handler to ask which key it
	// is bound to, so it goes in front of the handlers that do, and of no
	// other: see [Servers.WithProofs].
	Proofs func(http.Handler) http.Handler
}

// WithProofs puts Proofs in front of next, which asks [dpop.CheckBinding]
// about every token it takes.
func (s Servers) WithProofs(next http.Handler) http.Handler {
	if s.Proofs == nil {
		return next
	}
	return s.Proofs(next)
}

// RootPathAttribute marks the spans and metrics of an operation a request
// reached at its root path, through the alias that answers there until 1.0.0
// (ADR 077 §4). GA removes the alias once the traffic it marks has died down.
var RootPathAttribute = attribute.Bool("zitadel.api.root_path", true)

// probePaths are the paths of the health probes, where orchestrators look for
// them.
var probePaths = []string{"/livez", "/readyz"}

// NewServers builds the API's servers over one handler and security
// handler, each with opts and what makes it its mount.
func NewServers(h api.Handler, sec api.SecurityHandler, opts ...api.ServerOption) (Servers, error) {
	build := func(mount ...api.ServerOption) (Router, error) {
		server, err := api.NewServer(h, sec, append(slices.Clip(opts), mount...)...)
		if err != nil {
			return nil, err
		}
		return server, nil
	}
	prefixed, err := build(api.WithPathPrefix(client.PathPrefix))
	if err != nil {
		return Servers{}, err
	}
	probes, err := build()
	if err != nil {
		return Servers{}, err
	}
	root, err := build(api.WithAttributes(RootPathAttribute))
	if err != nil {
		return Servers{}, err
	}
	return Servers{API: prefixed, Probes: probes, Root: root, Placement: ProjectPlacement{Cell: domain.DefaultCellID}}, nil
}

// MountAPI mounts servers on mux, each behind chain, and the operations
// behind servers.Proofs too. The API answers under
// client.PathPrefix, and at the bare prefix too, so that a request for it
// gets the API's not-found answer rather than the mux's redirect. The OpenAPI
// document this binary embeds answers at openapibundled.Path behind observe
// only (request ID, logging, recover — no CSRF or session). The probes answer
// at their root paths, and the root alias takes every other path: mounts
// registered on mux for paths of their own, the console's and the IdP
// callbacks', win over it. Until 1.0.0 both the API and the root alias take
// the deprecated `targets: ["primary"]` on createDeployment.
func MountAPI(mux httputil.Mux, chain, observe func(http.Handler) http.Handler, servers Servers) {
	// Exact path ahead of the prefix catch-all; observe only so tools need
	// no CSRF or session cookie.
	mux.Handle(openapibundled.Path, observe(openAPIDocumentHandler()))
	prefixed := servers.WithProofs(chain(withPathProjects(withLegacyPrimaryTargets(servers.API), client.PathPrefix, servers.PlatformProjectID, servers.Placement)))
	mux.Handle(client.PathPrefix+"/", prefixed)
	mux.Handle(client.PathPrefix, prefixed)
	probes := chain(servers.Probes)
	for _, path := range probePaths {
		mux.Handle(path, probes)
	}
	mux.Handle("/", servers.WithProofs(chain(withRootPathDeprecation(withPathProjects(withLegacyPrimaryTargets(servers.Root), "", servers.PlatformProjectID, servers.Placement)))))
}

// rootPathDeprecatedSince is the day the API moved under client.PathPrefix,
// the date the Deprecation header names.
//
// TODO(ADR 077): the date of the release that ships the prefix; this one
// holds its place.
var rootPathDeprecatedSince = time.Date(2026, time.October, 25, 0, 0, 0, 0, time.UTC)

// rootPathDeprecationDocs is the page the Link of a deprecated response
// points at: the API reference's section on the base URL.
const rootPathDeprecationDocs = client.DocsOrigin + "/docs/reference/api#base-url"

var (
	// A structured-field date: @ and the seconds since the epoch (RFC 9745 §2).
	rootPathDeprecation     = "@" + strconv.FormatInt(rootPathDeprecatedSince.Unix(), 10)
	rootPathDeprecationLink = "<" + rootPathDeprecationDocs + `>; rel="deprecation"; type="text/html"`
)

// withRootPathDeprecation marks the response root gives an operation as
// deprecated (ADR 077 §4, RFC 9745): a Deprecation header with the day the
// API moved, and a Link to the docs on the base URL. No Sunset until GA has a
// date. A request that names no operation, a path the API lacks or a method
// its path does not take, gets neither: it is no API path that moved. The
// probes never reach root here: MountAPI mounts them on their own.
func withRootPathDeprecation(root Router) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := root.FindPath(r.Method, r.URL); ok {
			w.Header().Set("Deprecation", rootPathDeprecation)
			w.Header().Add("Link", rootPathDeprecationLink)
		}
		root.ServeHTTP(w, r)
	})
}
