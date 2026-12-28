package api

import (
	"context"
	"net/http"

	"github.com/ogen-go/ogen/uri"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// The API's paths say their scope: everything about one project is under
// /projects/{project_id}/..., and what names no project (the signed-in
// person's own, project create and list, search) under /platform/....

type pathProjectKey struct{}

// searchedProjectKey is the project a search names in its query
// (searchedProject), which a cell asks the platform about.
type searchedProjectKey struct{}

// withPathProject records the project a request's path names.
func withPathProject(ctx context.Context, projectID string) context.Context {
	return context.WithValue(ctx, pathProjectKey{}, projectID)
}

// WithPathProjectContext is ctx with the project a path names, for a check
// made before the request reaches the API's mount: a project's own MCP
// endpoint asks about its caller for the project its URL names.
func WithPathProjectContext(ctx context.Context, projectID string) context.Context {
	return withPathProject(ctx, projectID)
}

// PathProject is the project the request's path names. A project secret must
// be that project's, and a person's lookups by id stay in it.
func PathProject(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(pathProjectKey{}).(string)
	return id, ok && id != ""
}

// withPathProjects puts the project the path names into the request's
// context (see PathProject), after refusing the platform project's own paths
// and putting a request for one of the platform's paths on the platform
// project's path that serves it (see platformProjectPath). prefix is where
// next answers: client.PathPrefix, or "" for the root path alias.
func withPathProjects(next Router, prefix, platformProjectID string, placement ProjectPlacement) Router {
	return pathProjectRouter{Router: next, prefix: prefix, platformProjectID: platformProjectID, placement: placement}
}

type pathProjectRouter struct {
	Router
	prefix            string
	platformProjectID string
	placement         ProjectPlacement
}

func (p pathProjectRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	servePathProject(w, r, p.prefix, p.platformProjectID, p.placement, p.Router)
}

// servePathProject serves r with next, the path's project in its context: a
// /platform path on the platform project's path that serves it, the platform
// project's own project paths refused, and a project placement does not
// serve refused by its id (see projectCellRefusal).
func servePathProject(w http.ResponseWriter, r *http.Request, prefix, platformProjectID string, placement ProjectPlacement, next http.Handler) {
	// The generated router matches the escaped path with the escapes of
	// unreserved characters undone, so every path check here reads that
	// path: "/projects/%70roj_platform" is the platform project's.
	path := r.URL.EscapedPath()
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	if refusePlatformProjectPath(w, r, path, prefix, platformProjectID) ||
		refuseWithoutPlatform(w, r, path, prefix, platformProjectID) {
		return
	}
	if served, ok := platformProjectPath(path, prefix, platformProjectID); ok {
		r, path = onPath(r, served), served
	}
	if id, ok := httputil.ProjectOfPath(path, prefix); ok {
		platformPath := SideOfPath(path) == SidePlatform
		if refuseProjectCell(w, r, id, placement, platformPath) {
			return
		}
		r = r.WithContext(withPathProject(r.Context(), id))
		if platformPath && placement.Access != nil {
			// Only a secret of the project takes its access to its cell. The
			// generated server, which names the operation in the request's log
			// line and event, never sees the request.
			if router, ok := next.(Router); ok {
				if route, ok := router.FindPath(r.Method, r.URL); ok {
					r = r.WithContext(middleware.WithOperationIDContext(r.Context(), route.OperationID()))
				}
			}
			placement.Access.ServeHTTP(w, r)
			return
		}
	} else if id, ok := searchedProject(r, path, prefix); ok {
		// A search names its project in the query: it is served by the
		// project's cell, which asks the platform about a person on it. The
		// query is no path, so a secret of another project is not found,
		// as on any server, not refused as on a path. Another cell's project
		// is searched at its own path (searchProject): this path is the
		// platform's, which that cell refuses too.
		if err := projectCellRefusal(id, placement, false); err != nil {
			if place, cellID := domain.PlaceProject(id, placement.Cell); place == domain.ProjectElsewhere && placement.Misdirect {
				err = domain.ErrSearchOfAnotherCell(cellID, id)
			}
			errlog.Log(r.Context(), err)
			writeErrorResponse(r.Context(), w, errorResponse(err))
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), searchedProjectKey{}, id))
	} else if refuseSecretOfAnotherCell(w, r, path, placement) {
		return
	}
	next.ServeHTTP(w, r)
}

// WithToolPathProjects serves the MCP endpoint's in-process requests as the
// API's mount serves the network's (see PathProject): a tool is an
// operation of the API, the platform's own at their /platform paths, and a
// project tool named with the platform project, or with a project placement
// does not serve, is refused as its path is.
func WithToolPathProjects(next http.Handler, platformProjectID string, placement ProjectPlacement) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		servePathProject(w, r, client.PathPrefix, platformProjectID, placement, next)
	})
}
