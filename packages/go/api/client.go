package api

import (
	"fmt"
	"net/http"
	"strings"

	ht "github.com/ogen-go/ogen/http"
)

// PathPrefix is where the resource API lives on a deployment's host, the
// spec's servers URL. The health probes, the console and the IdP callbacks
// stay at the root. The server mounts the API under the same constant
// (apps/api/api/client in the zitadel/nextgen repository).
const PathPrefix = "/api/v1"

// BaseURL is the API's base URL on origin: origin without a trailing slash,
// then PathPrefix. An origin that already ends in PathPrefix is taken as the
// base URL, so the prefix is never doubled.
func BaseURL(origin string) string {
	return strings.TrimSuffix(strings.TrimRight(origin, "/"), PathPrefix) + PathPrefix
}

// New is the generated client for the API on origin, the deployment's host as
// callers know it: ZITADEL_URL, the CLI's --server, the issuer a token is
// checked against. sec supplies the credential of every request.
//
// A request whose path would hold an empty ID, such as GetUserParams without
// its ProjectID, is refused with an error before it is sent. Sent, it would
// reach no operation and come back as the operation's typed NotFound with no
// error, which a caller may read as "the resource is gone".
func New(origin string, sec SecuritySource, opts ...ClientOption) (*Client, error) {
	return NewClient(BaseURL(origin), sec, append(opts, refuseEmptyPathParams{})...)
}

// ErrEmptyPathParam is what a client made by New answers a request with when
// its path would hold an empty ID: a required ID of the params struct, such
// as ProjectID, was left out.
var ErrEmptyPathParam = fmt.Errorf("zitadel: a required ID in the request path is empty")

// refuseEmptyPathParams wraps the HTTP client last, after any WithClient, so
// the check holds whatever client sends the request.
type refuseEmptyPathParams struct{}

func (refuseEmptyPathParams) applyClient(cfg *clientConfig) {
	cfg.Client = emptyPathParamGuard{next: cfg.Client}
}

type emptyPathParamGuard struct{ next ht.Client }

func (g emptyPathParamGuard) Do(req *http.Request) (*http.Response, error) {
	path := req.URL.EscapedPath()
	if i := strings.Index(path, PathPrefix+"/"); i >= 0 {
		rest := path[i+len(PathPrefix):]
		if strings.Contains(rest, "//") || strings.HasSuffix(rest, "/") {
			return nil, fmt.Errorf("%w: %s %s; set every ID its params struct requires, such as ProjectID",
				ErrEmptyPathParam, req.Method, path)
		}
	}
	return g.next.Do(req)
}
