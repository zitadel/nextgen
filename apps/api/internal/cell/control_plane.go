package cell

import (
	"strings"

	"github.com/zitadel/nextgen/internal/httputil"
)

// operationRoute is one operation of the API by its method and its path
// template under /api/v1 (`/projects/{project_id}/members`).
type operationRoute struct {
	Method, Path, Operation string
}

// controlPlaneServes reports whether method and rest (a path under /api/v1)
// are one of the operations the control plane serves although their path
// names a project: the project's lifecycle and access (the spec's
// x-zitadel-control-plane, control_plane_gen.go).
func controlPlaneServes(method, rest string) bool {
	segs := strings.Split("/"+strings.Trim(rest, "/"), "/")
	for _, op := range controlPlaneOperations {
		if op.Method == method && httputil.TemplateMatches(op.Path, segs) {
			return true
		}
	}
	return false
}

// readOnlyWrite reports whether method and rest (a path under /api/v1) are
// one of the operations that read although their method is not GET: a query
// that takes its filter in a body (the spec's x-zitadel-read-only,
// control_plane_gen.go).
func readOnlyWrite(method, rest string) bool {
	segs := strings.Split("/"+strings.Trim(rest, "/"), "/")
	for _, op := range readOnlyWrites {
		if op.Method == method && httputil.TemplateMatches(op.Path, segs) {
			return true
		}
	}
	return false
}
