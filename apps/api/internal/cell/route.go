package cell

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

const (
	flowPrefix = string(domain.PrefixFlow) + "_"
	// ssoProxyPrefix is httputil.ProxyPrefix, under which the server also
	// mounts the provider callback.
	ssoProxyPrefix = "/__nextgen"
)

// MintFlowID puts the cell in front of a flow id a cell mints:
// flow_<cell>_<rest>. Flows run without a credential (the browser holds the
// flow's cookie), so the id is the only thing a later GET or submit carries
// that names the flow's cell. Off a cell the id stays as it is.
func (c Config) MintFlowID(id string) string {
	rest, ok := strings.CutPrefix(id, flowPrefix)
	if !c.IsCell() || !ok || rest == "" {
		return id
	}
	return flowPrefix + c.Self + "_" + rest
}

// FlowCell is the cell a flow id names, for ids MintFlowID made.
func FlowCell(id string) (string, bool) {
	rest, ok := strings.CutPrefix(id, flowPrefix)
	if !ok {
		return "", false
	}
	cellID, tail, ok := strings.Cut(rest, "_")
	if !ok || tail == "" || !domain.ValidCellCode(cellID) {
		return "", false
	}
	return cellID, true
}

// publicRoute is how a request that carries no cell secret names where it
// belongs: a project (its home cell comes from the placements) or a cell
// (named in a flow id). These are the routes a browser or an SDK proxy calls
// without a credential, so nothing else can route them:
//
//   - /oauth/{project}/... (every endpoint and the OpenID discovery document)
//   - /.well-known/<doc>[/<proxy prefix>]/oauth/{project} (RFC 8414 form)
//   - /api/v1/sessions/me[/...]?project_id= (the project's end-user session)
//   - POST /api/v1/flows (project_id in the body)
//   - /api/v1/flows/{flow_<cell>_...}[/submit]
//   - /idp/{slug}/callback?state=<project>.<random> (and under /__nextgen)
//   - /api/v1/projects/{project}/{sessions,flows,auth_attempts,users/me}/...
//
// Reading the body of POST /flows leaves r.Body readable again.
func publicRoute(r *http.Request) (projectID, cellID string) {
	path := r.URL.Path
	if rest, ok := strings.CutPrefix(path, "/oauth/"); ok {
		id, _, _ := strings.Cut(rest, "/")
		return validProject(id), ""
	}
	if rest, ok := strings.CutPrefix(path, "/.well-known/"); ok {
		if i := strings.LastIndex(rest, "/oauth/"); i >= 0 {
			id, _, _ := strings.Cut(rest[i+len("/oauth/"):], "/")
			return validProject(id), ""
		}
		return "", ""
	}
	// A sign-in provider's redirect back: the path names only the
	// connection, but the state the flow handed the provider starts with
	// the project (domain.SSOStateProjectID). It is only a routing hint: the
	// home cell still matches the whole state.
	if strings.HasPrefix(path, "/idp/") || strings.HasPrefix(path, ssoProxyPrefix+"/idp/") {
		if strings.HasSuffix(path, "/callback") {
			return validProject(domain.SSOStateProjectID(r.URL.Query().Get("state"))), ""
		}
		return "", ""
	}
	rest, ok := strings.CutPrefix(path, apiPrefix+"/")
	if !ok {
		return "", ""
	}
	// A scoped project path that a browser or an SDK proxy calls as it is
	// (its end user's session, flows and own account): relayed as it came,
	// never on a hop, so the home cell sees the end user's own cookie.
	if tail, ok := strings.CutPrefix(rest, "projects/"); ok {
		id, sub, _ := strings.Cut(tail, "/")
		if endUserPath(sub) {
			return validProject(id), ""
		}
		return "", ""
	}
	if rest == "sessions/me" || strings.HasPrefix(rest, "sessions/me/") {
		return validProject(r.URL.Query().Get("project_id")), ""
	}
	if rest == "flows" || rest == "flows/" {
		if r.Method == http.MethodPost {
			return validProject(bodyProject(r)), ""
		}
		return "", ""
	}
	if id, ok := strings.CutPrefix(rest, "flows/"); ok {
		id, _, _ = strings.Cut(id, "/")
		if c, ok := FlowCell(id); ok {
			return "", c
		}
	}
	return "", ""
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

// bodyProject reads project_id from a JSON body and puts the body back.
func bodyProject(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	orig := r.Body
	b, err := io.ReadAll(io.LimitReader(orig, maxBody+1))
	// What was read goes back in front of what was not, so the handler
	// reads the body it would have read.
	r.Body = readCloser{io.MultiReader(bytes.NewReader(b), orig), orig}
	if err != nil || len(b) > maxBody {
		return ""
	}
	var v struct {
		ProjectID string `json:"project_id"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	return v.ProjectID
}

type readCloser struct {
	io.Reader
	io.Closer
}
