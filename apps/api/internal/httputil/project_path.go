package httputil

import "strings"

// ProjectOfPath is the project a request path names: the id after
// /projects/ in the project's own record (/projects/{project_id}) or in a
// path below it. prefix is where the API answers (client.PathPrefix, or ""
// for the root path alias). An escaped path is read as it was sent, so an id
// is one segment.
func ProjectOfPath(path, prefix string) (string, bool) {
	rest, ok := strings.CutPrefix(path, prefix+"/projects/")
	if !ok {
		return "", false
	}
	id, _, _ := strings.Cut(rest, "/")
	// /projects/query lists projects: it names none. Below it, "query" is
	// an id like any other (a project that does not exist), so a path such
	// as /projects/query/users/{id} is held to it and finds nothing.
	if id == "" || rest == "query" {
		return "", false
	}
	return id, true
}
