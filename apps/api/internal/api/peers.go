package api

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/ogen-go/ogen/uri"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/domain"
	apihttp "github.com/zitadel/nextgen/internal/httputil"
)

// PlatformServer is the owner of a request the platform serves, its
// built-in cell's projects included.
const PlatformServer = "platform"

// forwardedHeader marks a request another server of the deployment sent on:
// it is served or refused here, never sent on again.
const forwardedHeader = "X-Zitadel-Forwarded"

// OwnerOf is the server that serves r: a remote cell, or [PlatformServer].
// ok is false for a request any server takes (the probes, a create naming
// no residency). It reads the path, the residency and a project secret's
// header only, as [SideOfRequest] does; remote says which ids are cells of
// servers of their own.
func OwnerOf(r *http.Request, side Side, remote func(cell string) bool) (owner string, ok bool) {
	named := func(project string) (string, bool) {
		if cell, ok := domain.ProjectCell(project); ok && remote(cell) {
			return cell, true
		}
		return PlatformServer, true
	}
	path := r.URL.EscapedPath()
	switch side {
	case SideAny:
		return "", false
	case SidePlatform:
		return PlatformServer, true
	}
	if SideOfPath(path) != SideCell {
		project, _ := cellSecretOnPlatformPath(r, path)
		return named(project)
	}
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	if rest := strings.TrimPrefix(path, client.PathPrefix); rest == "/projects" {
		q := r.URL.Query()
		if r.Method != http.MethodPost || !q.Has("residency") {
			return "", false
		}
		if cell := q.Get("residency"); remote(cell) {
			return cell, true
		}
		return PlatformServer, true
	}
	for segment := range strings.SplitSeq(path, "/") {
		if domain.PrefixProject.Matches(segment) {
			return named(segment)
		}
	}
	return PlatformServer, true
}

// Peers are the other servers of the deployment, as one of them sees them.
//
// Prototype. Missing before it can serve: the list comes from
// NEXTGEN_CELL_PEERS, not from the platform's cells; and a request sent on
// is not signed, so the server that gets it records the address of the
// server that sent it instead of the client's.
type Peers struct {
	// Self is this server: its cell, or [PlatformServer].
	Self string
	// URL is where each of the others answers, by cell or [PlatformServer].
	URL map[string]*url.URL
	// Takes reports whether this cell still takes new projects; nil is yes.
	Takes func(context.Context) bool
}

func (p Peers) remote(cell string) bool {
	return cell != "" && cell != PlatformServer && (cell == p.Self || p.URL[cell] != nil)
}

// Forward serves the requests this server owns, or any server takes, with
// next, and sends every other one to the server that owns it: any server of
// the deployment can take any request.
func (p Peers) Forward(sideOf func(*http.Request) Side, next http.Handler) http.Handler {
	proxies := map[string]http.Handler{}
	for name, u := range p.URL {
		proxies[name] = peerProxy(name, u)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded := r.Header.Get(forwardedHeader) != ""
		owner, ok := OwnerOf(r, sideOf(r), p.remote)
		switch {
		case forwarded, internalPath(r):
			next.ServeHTTP(w, r)
			return
		case !ok && p.Takes != nil && isCreate(r) && !p.Takes(r.Context()):
			owner = PlatformServer
		case !ok:
			owner = p.Self
		}
		if proxy := proxies[owner]; owner != p.Self && proxy != nil {
			proxy.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isCreate(r *http.Request) bool {
	return r.Method == http.MethodPost && strings.TrimPrefix(r.URL.EscapedPath(), client.PathPrefix) == "/projects"
}

// internalPath reports a cell's call to the platform, which no server sends
// on for a client.
func internalPath(r *http.Request) bool {
	path := r.URL.EscapedPath()
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	return hasSegmentPrefix(path, "/_cp") || hasSegmentPrefix(path, "/_cell")
}

func peerProxy(name string, target *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		//egress:allow the deployment's own servers, operator-configured
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
			ForceAttemptHTTP2:   true,
			MaxIdleConnsPerHost: 64,
			IdleConnTimeout:     90 * time.Second,
		},
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Set(forwardedHeader, "1")
			pr.Out.Header.Set("X-Forwarded-For", apihttp.ClientIP(pr.In))
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.WarnContext(r.Context(), "the server holding the request's project did not answer", slog.String("server", name), slog.Any("err", err))
			writeErrorResponse(r.Context(), w, errorResponse(domain.ErrPlatformUnavailable()))
		},
	}
}
