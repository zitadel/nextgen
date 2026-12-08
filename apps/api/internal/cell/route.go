package cell

import (
	"net/http"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

const (
	// ssoProxyPrefix is httputil.ProxyPrefix, under which the server also
	// mounts the provider callback.
	ssoProxyPrefix = "/__nextgen"
)

// publicRoute is the project a request that carries no cell secret names
// for its home cell to answer as it came: the routes a browser or an SDK
// proxy calls without a credential, or with the project's own end-user
// cookie, so nothing else can route them:
//
//   - /oauth/{project}/... (every endpoint and the OpenID discovery document)
//   - /.well-known/<doc>[/<proxy prefix>]/oauth/{project} (RFC 8414 form)
//   - /idp/{slug}/callback?state=<project>.<random> (and under /__nextgen)
//   - /api/v1/projects/{project}/{sessions,flows,auth_attempts,users/me}/...
func publicRoute(r *http.Request) string {
	path := r.URL.Path
	if rest, ok := strings.CutPrefix(path, "/oauth/"); ok {
		id, _, _ := strings.Cut(rest, "/")
		return validProject(id)
	}
	if rest, ok := strings.CutPrefix(path, "/.well-known/"); ok {
		if i := strings.LastIndex(rest, "/oauth/"); i >= 0 {
			id, _, _ := strings.Cut(rest[i+len("/oauth/"):], "/")
			return validProject(id)
		}
		return ""
	}
	// A sign-in provider's redirect back: the path names only the
	// connection, but the state the flow handed the provider starts with
	// the project (domain.SSOStateProjectID). It is only a routing hint: the
	// home cell still matches the whole state.
	if strings.HasPrefix(path, "/idp/") || strings.HasPrefix(path, ssoProxyPrefix+"/idp/") {
		if strings.HasSuffix(path, "/callback") {
			return validProject(domain.SSOStateProjectID(r.URL.Query().Get("state")))
		}
		return ""
	}
	// A project path that a browser or an SDK proxy calls as it is (its end
	// user's session, flows and own account): relayed as it came, never on a
	// hop, so the home cell sees the end user's own cookie.
	if tail, ok := strings.CutPrefix(path, apiPrefix+"/projects/"); ok {
		id, sub, _ := strings.Cut(tail, "/")
		if endUserPath(sub) {
			return validProject(id)
		}
	}
	return ""
}

// endUserPath is a path below /projects/{id} that a project's end user calls
// with the project's own cookie, or without a credential.
func endUserPath(sub string) bool {
	res, below, _ := strings.Cut(sub, "/")
	switch res {
	case "sessions", "flows", "auth_attempts":
		return true
	case "users":
		return below == "me" || strings.HasPrefix(below, "me/")
	}
	return false
}

func validProject(id string) string {
	if domain.ValidCellSecretProject(id) {
		return id
	}
	return ""
}
