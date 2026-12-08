package api

import (
	"net/http"
	"net/url"
	"slices"

	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	api "github.com/zitadel/nextgen/internal/api/generated"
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
	// PlatformProjectID is the platform project, which serves the platform's
	// own account paths (/platform/users and the like).
	PlatformProjectID string
}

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
	return Servers{API: prefixed, Probes: probes}, nil
}

// MountAPI mounts servers on mux, each behind chain. The API answers under
// client.PathPrefix, and at the bare prefix too, so that a request for it
// gets the API's not-found answer rather than the mux's redirect. The OpenAPI
// document this binary embeds answers at openapibundled.Path behind observe
// only (request ID, logging, recover — no CSRF or session). The probes answer
// at their root paths. Every other path no mount on mux claims (the
// console's, the OAuth server's and the IdP callbacks' win) gets the API's
// not-found answer: the API has no root paths. Until 1.0.0 the API takes the
// deprecated `targets: ["primary"]` on createDeployment.
func MountAPI(mux *http.ServeMux, chain, observe func(http.Handler) http.Handler, servers Servers) {
	// Exact path ahead of the prefix catch-all; observe only so tools need
	// no CSRF or session cookie.
	mux.Handle(openapibundled.Path, observe(openAPIDocumentHandler()))
	prefixed := chain(withPathProjects(withLegacyPrimaryTargets(servers.API), servers.PlatformProjectID))
	mux.Handle(client.PathPrefix+"/", prefixed)
	mux.Handle(client.PathPrefix, prefixed)
	probes := chain(servers.Probes)
	for _, path := range probePaths {
		mux.Handle(path, probes)
	}
	mux.Handle("/", prefixed)
}
