package api

import (
	"net/http"
	"net/url"
	"strings"

	ht "github.com/ogen-go/ogen/http"
)

// PlatformProjectID is the project the platform is inside the server: the
// people who use Zitadel, their teams and sessions, and the console's sign-in.
// The API addresses it at /platform, never as a project, and this client has
// no methods of its own for it: call a project operation with
// PlatformProjectID and PlatformClient sends it to the platform's path.
//
//	client.QueryUsers(ctx, req, api.QueryUsersParams{ProjectID: api.PlatformProjectID})
//
// is POST /api/v1/platform/users/query. New installs it; a client built with
// WithClient of its own wraps that in PlatformClient.
const PlatformProjectID = "proj_platform"

// PlatformClient sends a request for the platform project's path
// (PathPrefix/projects/PlatformProjectID/...) to the platform's own
// (PathPrefix/platform/...), and every other request as it is, with next.
func PlatformClient(next ht.Client) ht.Client {
	return platformClient{next: next}
}

type platformClient struct{ next ht.Client }

func (c platformClient) Do(r *http.Request) (*http.Response, error) {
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
	project := PathPrefix + "/projects/" + PlatformProjectID
	i := strings.Index(path, project)
	if i < 0 {
		return "", false
	}
	rest := path[i+len(project):]
	if rest != "" && !strings.HasPrefix(rest, "/") {
		return "", false
	}
	return path[:i] + PathPrefix + "/platform" + rest, true
}
