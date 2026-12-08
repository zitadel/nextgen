package api

import (
	"net/http"
	"strings"

	"github.com/zitadel/nextgen/api/client"
)

// The platform's own accounts have their own paths (api/cmd/gen_platform_paths):
// /platform/users, /platform/teams, /platform/sessions and /platform/me. The
// platform is still a project inside the server, so each is served by the
// platform project's operation: the router puts the request on that path
// before it routes, and the operation runs as it would for the project.

// platformRoute is one platform path and the project path that serves it.
type platformRoute struct{ Platform, Project string }

// platformProjectPath is the platform project's path that serves path, a
// request path under client.PathPrefix, when path is one of the platform's
// own account paths.
func platformProjectPath(path, platformProjectID string) (string, bool) {
	if platformProjectID == "" {
		return "", false
	}
	rest, ok := strings.CutPrefix(path, client.PathPrefix)
	if !ok || !strings.HasPrefix(rest, "/platform/") {
		return "", false
	}
	segs := strings.Split(strings.TrimSuffix(rest, "/"), "/")
	for _, r := range platformRoutes {
		if !templateMatches(r.Platform, segs) {
			continue
		}
		from, to := "/platform", ""
		if strings.HasPrefix(r.Platform, "/platform/me") {
			from, to = "/platform/me", "/users/me"
		}
		return client.PathPrefix + "/projects/" + platformProjectID + to + strings.TrimPrefix(rest, from), true
	}
	return "", false
}

// templateMatches reports whether segs (a path split at "/") is template's:
// a {parameter} segment matches any non-empty one.
func templateMatches(template string, segs []string) bool {
	tsegs := strings.Split(template, "/")
	if len(tsegs) != len(segs) {
		return false
	}
	for i, t := range tsegs {
		if strings.HasPrefix(t, "{") {
			if segs[i] == "" {
				return false
			}
			continue
		}
		if t != segs[i] {
			return false
		}
	}
	return true
}

// onPlatformProjectPath puts a request for one of the platform's own account
// paths on the platform project's path that serves it.
func onPlatformProjectPath(r *http.Request, platformProjectID string) *http.Request {
	p, ok := platformProjectPath(r.URL.Path, platformProjectID)
	if !ok {
		return r
	}
	r2 := r.Clone(r.Context())
	r2.URL.Path = p
	r2.URL.RawPath = ""
	r2.RequestURI = r2.URL.RequestURI()
	return r2
}
