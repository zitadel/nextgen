package cell

import "strings"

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
	segs := strings.Split(strings.Trim(rest, "/"), "/")
	for _, op := range controlPlaneOperations {
		if op.Method == method && templateMatches(op.Path, segs) {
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
	segs := strings.Split(strings.Trim(rest, "/"), "/")
	for _, op := range readOnlyWrites {
		if op.Method == method && templateMatches(op.Path, segs) {
			return true
		}
	}
	return false
}

// templateMatches reports whether segs fill template, a `{name}` taking any
// one non-empty segment.
func templateMatches(template string, segs []string) bool {
	want := strings.Split(strings.Trim(template, "/"), "/")
	if len(want) != len(segs) {
		return false
	}
	for i, w := range want {
		if strings.HasPrefix(w, "{") && strings.HasSuffix(w, "}") {
			if segs[i] == "" {
				return false
			}
			continue
		}
		if w != segs[i] {
			return false
		}
	}
	return true
}
