package helpers

import (
	"net/http"
	"net/url"
	"strings"

	ht "github.com/ogen-go/ogen/http"

	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// platformPaths sends a request for the harness platform project's path
// (PathPrefix/projects/<platform id>/...) to the platform's own
// (PathPrefix/platform/...), and every other request as it is, with next.
//
// The client has the platform's operations as methods of their own
// (QueryPlatformUsers beside QueryUsers, ADR 101 §3), and no client takes the
// platform's id. The harness keeps this so a test can drive the platform
// through the project operation it shares, naming the platform project as it
// names any other, and so the server's answer for a platform twin is checked
// with the same helper as the project's.
func platformPaths(next ht.Client) ht.Client {
	return platformPathsClient{next: next}
}

type platformPathsClient struct{ next ht.Client }

func (c platformPathsClient) Do(r *http.Request) (*http.Response, error) {
	if escaped, ok := platformPath(r.URL.EscapedPath()); ok {
		r = r.Clone(r.Context())
		r.URL.Path, r.URL.RawPath = escaped, ""
		if unescaped, err := url.PathUnescape(escaped); err == nil && unescaped != escaped {
			r.URL.Path, r.URL.RawPath = unescaped, escaped
		}
	}
	return c.next.Do(r)
}

// platformPath is path, an escaped request path, on the platform's own path
// when it names the platform project's. It reads the path as sent, so a
// parameter's escaped slashes are no segments of it, and the first match is
// the operation's own: the base URL comes before it.
func platformPath(path string) (string, bool) {
	project := api.PathPrefix + "/projects/" + domain.PlatformProjectID
	before, rest, ok := strings.Cut(path, project)
	if !ok {
		return "", false
	}
	if rest != "" && !strings.HasPrefix(rest, "/") {
		return "", false
	}
	return before + api.PathPrefix + "/platform" + rest, true
}
