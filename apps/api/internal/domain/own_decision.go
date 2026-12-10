package domain

// A decision about one of Zitadel's own operations that lets someone in or
// locks someone out (docs/design/api/agent-authority.md §4) names no
// application: its action is the operation's operationId and its API the
// identifier the caller's token was issued for. Its context holds these
// keys, and never the request's body, which may carry a secret.
const (
	// OwnDecisionProject is the project the operation acts on, empty for an
	// operation of the caller's own account.
	OwnDecisionProject = "project_id"
	// OwnDecisionMethod and OwnDecisionPath are the request's method and
	// path, which name what it acts on.
	OwnDecisionMethod = "method"
	OwnDecisionPath   = "path"
	// OwnDecisionRequest is the SHA-256 of the request's method, path, query
	// and body, base64url: the call a granted approval lets through, once.
	OwnDecisionRequest = "request_sha256"
)

// OwnDecisionApprovals is how many people approve one of Zitadel's own
// operations out of the box: one, who may be the person the agent acts for.
const OwnDecisionApprovals = 1

// Own reports whether the decision is about one of Zitadel's own
// operations rather than an action of an API a project declares.
func (d *Decision) Own() bool {
	return d.ApplicationID == ""
}

// OwnDecisionProjectID is the project an own decision's operation acts on,
// empty when it acts on the caller's own account.
func (d *Decision) OwnDecisionProjectID() string {
	projectID, _ := d.Context[OwnDecisionProject].(string)
	return projectID
}
