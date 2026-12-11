package api

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// The platform has its own paths (api/cmd/gen_platform_paths): /platform for
// its record, /platform/me for the signed-in person, and /platform/<resource>
// for each of its users, teams, sessions, flows, identity providers and the
// rest. The platform is none of the projects, so no client names its project.
// It is still a project inside the server, so each path is served by the
// platform project's operation: the router puts the request on that path
// before it routes, and the operation runs as it would for the project.

// platformRoute is one platform path and the project path that serves it,
// below /projects/{project_id} ("" for the project's own record).
type platformRoute struct{ Platform, Project string }

// platformProjectPath is the platform project's path that serves path, an
// escaped request path under prefix (client.PathPrefix, or "" for the root
// path alias), when path is one of the platform's paths that a project path
// serves. The /platform paths written by hand (platformOwnPaths) are their
// own, although a twin's template matches them: /platform/invitations/lookup
// is not an invitation's id.
func platformProjectPath(path, prefix, platformProjectID string) (string, bool) {
	if platformProjectID == "" {
		return "", false
	}
	rest, ok := strings.CutPrefix(path, prefix)
	if !ok || (rest != "/platform" && !strings.HasPrefix(rest, "/platform/")) {
		return "", false
	}
	segs := strings.Split(strings.TrimSuffix(rest, "/"), "/")
	for _, own := range platformOwnPaths {
		if httputil.TemplateMatches(own, segs) {
			return "", false
		}
	}
	for _, r := range platformRoutes {
		if !httputil.TemplateMatches(r.Platform, segs) {
			continue
		}
		from, to := "/platform", ""
		if r.Platform == "/platform/me" || strings.HasPrefix(r.Platform, "/platform/me/") {
			from, to = "/platform/me", "/users/me"
		}
		return prefix + "/projects/" + platformProjectID + to + strings.TrimPrefix(rest, from), true
	}
	return "", false
}

// platformProjectRest is what path, a request path under prefix, names below
// the platform project's path (/projects/{platform}...): "" for the
// project's own record. ok is false for any other path.
func platformProjectRest(path, prefix, platformProjectID string) (string, bool) {
	if platformProjectID == "" {
		return "", false
	}
	rest, ok := strings.CutPrefix(path, prefix+"/projects/"+platformProjectID)
	if !ok || (rest != "" && rest != "/" && !strings.HasPrefix(rest, "/")) {
		return "", false
	}
	return strings.TrimSuffix(rest, "/"), true
}

// PlatformPath is the platform path for path, an escaped request path under
// client.PathPrefix, when path names the platform project by its project
// path (/projects/proj_platform/...) and the platform has a path for it:
// those have only their /platform path, and the project path is refused.
func PlatformPath(path, platformProjectID string) (string, bool) {
	return platformPath(path, client.PathPrefix, platformProjectID)
}

func platformPath(path, prefix, platformProjectID string) (string, bool) {
	rest, ok := platformProjectRest(path, prefix, platformProjectID)
	if !ok {
		return "", false
	}
	segs := strings.Split(rest, "/")
	for _, r := range platformRoutes {
		if !httputil.TemplateMatches(r.Project, segs) {
			continue
		}
		from, to := "", "/platform"
		if rest == "/users/me" || strings.HasPrefix(rest, "/users/me/") {
			from, to = "/users/me", "/platform/me"
		}
		return prefix + to + strings.TrimPrefix(rest, from), true
	}
	return "", false
}

// refusePlatformProjectPath answers a request whose path, escaped and
// normalized, names the platform project by its project path with
// req.not_found: the platform is none of the projects, so every path below
// /projects/{platform} is refused, naming the /platform path to use where
// there is one. The platform has no claim and is never deleted, so those
// have none.
func refusePlatformProjectPath(w http.ResponseWriter, r *http.Request, path, prefix, platformProjectID string) bool {
	if _, ok := platformProjectRest(path, prefix, platformProjectID); !ok {
		return false
	}
	message := "The platform is not a project path: its operations are under " + prefix + "/platform."
	if use, ok := platformPath(path, prefix, platformProjectID); ok {
		message = "The platform is not a project path: use " + use + "."
	}
	notFound := domain.ErrRequestNotFound().WithMessage(message)
	errlog.Log(r.Context(), notFound)
	writeErrorResponse(r.Context(), w, errorResponse(notFound))
	return true
}

// onPath is r on escaped, an escaped request path.
func onPath(r *http.Request, escaped string) *http.Request {
	r2 := r.Clone(r.Context())
	unescaped, err := url.PathUnescape(escaped)
	if err != nil {
		unescaped = escaped
	}
	r2.URL.Path, r2.URL.RawPath = unescaped, ""
	if escaped != unescaped {
		r2.URL.RawPath = escaped
	}
	r2.RequestURI = r2.URL.RequestURI()
	return r2
}
