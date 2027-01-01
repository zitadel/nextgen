package api

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// The platform has its own paths (api/cmd/gen_platform_paths): /platform for
// its record and /platform/<resource> for each of its users (the signed-in
// person at /platform/users/me), teams, sessions, sign-ins, identity providers
// and the rest that is available on the platform (x-zitadel-availability). The platform is none of the projects, so no client names its project.
// It is still a project inside the server, so each path is served by the
// platform project's operation: the router puts the request on that path
// before it routes, and the operation runs as it would for the project.

// platformRoute is one platform path and the project path that serves it,
// below /projects/{project_id} ("" for the project's own record).
// ProjectOnly are that path's methods the platform has no operation for:
// deleting a project never reaches the platform project.
type platformRoute struct {
	Platform, Project string
	ProjectOnly       []string
}

// platformProjectPath is the platform project's path that serves method on
// path, an escaped request path under prefix (client.PathPrefix, or "" for
// the root path alias), when path is one of the platform's paths that a
// project path serves (see platformRouteRest).
func platformProjectPath(method, path, prefix, platformProjectID string) (string, bool) {
	if platformProjectID == "" {
		return "", false
	}
	rest, ok := platformRouteRest(method, path, prefix)
	if !ok {
		return "", false
	}
	return prefix + "/projects/" + platformProjectID + rest, true
}

// platformRouteRest is what path, an escaped request path under prefix,
// names below /platform when it is one of the platform's paths that a
// project path serves for method. The /platform paths written by hand
// (platformOwnPaths) are their own, and would win over a twin's template
// that matched them.
func platformRouteRest(method, path, prefix string) (string, bool) {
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
		if httputil.TemplateMatches(r.Platform, segs) && !slices.Contains(r.ProjectOnly, method) {
			return strings.TrimPrefix(rest, "/platform"), true
		}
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
	return platformPath("", path, client.PathPrefix, platformProjectID)
}

// platformPath is [PlatformPath] for a request with method, which the
// platform's path may not have; "" asks for the path alone.
func platformPath(method, path, prefix, platformProjectID string) (string, bool) {
	rest, ok := platformProjectRest(path, prefix, platformProjectID)
	if !ok {
		return "", false
	}
	segs := strings.Split(rest, "/")
	for _, r := range platformRoutes {
		if !httputil.TemplateMatches(r.Project, segs) || slices.Contains(r.ProjectOnly, method) {
			continue
		}
		return prefix + "/platform" + rest, true
	}
	return "", false
}

// refusePlatformProjectPath answers a request whose path, escaped and
// normalized, names the platform project by its project path with
// req.not_found: the platform is none of the projects, so every path below
// /projects/{platform} is refused, naming the /platform path to use where
// there is one. Operations available on projects only (a claim, role
// assignments, members, invitations, deleting the project) have none.
func refusePlatformProjectPath(w http.ResponseWriter, r *http.Request, path, prefix, platformProjectID string) bool {
	if _, ok := platformProjectRest(path, prefix, platformProjectID); !ok {
		return false
	}
	message := "The platform is not a project path: its operations are under " + prefix + "/platform."
	if use, ok := platformPath(r.Method, path, prefix, platformProjectID); ok {
		message = "The platform is not a project path: use " + use + "."
	}
	notFound := domain.ErrRequestNotFound().WithMessage(message)
	errlog.Log(r.Context(), notFound)
	writeErrorResponse(r.Context(), w, errorResponse(notFound))
	return true
}

// refuseWithoutPlatform answers one of the platform's paths that a project
// path serves with req.not_found when the server has no platform project:
// nothing serves it, and its generated operation must not run.
func refuseWithoutPlatform(w http.ResponseWriter, r *http.Request, path, prefix, platformProjectID string) bool {
	if platformProjectID != "" {
		return false
	}
	if _, ok := platformRouteRest(r.Method, path, prefix); !ok {
		return false
	}
	notFound := domain.ErrRequestNotFound().WithMessage("This server has no platform project.")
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
