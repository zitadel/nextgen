package cell

import (
	"context"
	"errors"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

// A cell answers its platform people's grant questions itself, with the
// control plane's own Check code over its copy of the control plane's
// database (PlatformRemote). The questions keep the shape below so the
// Check stays one contract wherever it runs.

// CheckQuestion is a grant question about a platform person, shaped like an
// OpenFGA Check (a principal, a relation, an object, and the context a Check
// of ours needs besides), so a project's own authz API can ask in the same
// shape later.
type CheckQuestion struct {
	// Kind is "check", "batch_check" (the tuple across ProjectIDs, the
	// object being each project), "platform_operator" or "grant_scopes"
	// (where the user holds the relation on objects of the type in the
	// project: OpenFGA's ListObjects, answered as scopes, so the cell lists
	// its own resources by them).
	Kind     string        `json:"kind"`
	TupleKey CheckTupleKey `json:"tuple_key"`
	Context  CheckContext  `json:"context"`
	// ProjectIDs are a batch_check's projects.
	ProjectIDs []string `json:"project_ids,omitempty"`
}

// CheckTupleKey is who, what and on which object: "<type>:<id>" each, as
// OpenFGA spells them ("user:usr_1", "project#viewer" is relation "viewer"
// on "project:proj_1").
type CheckTupleKey struct {
	User     string `json:"user"`
	Relation string `json:"relation"`
	Object   string `json:"object"`
}

// CheckContext is what a Check of ours needs besides the tuple.
type CheckContext struct {
	// ProjectID is the project the object is in.
	ProjectID string `json:"project_id,omitempty"`
	// ProjectWide says the object is the project itself (a create, a list, a
	// project operation), not a resource found by id.
	ProjectWide       bool   `json:"project_wide,omitempty"`
	HomeProjectID     string `json:"home_project_id,omitempty"`
	ResourceTeamID    string `json:"resource_team_id,omitempty"`
	ConstraintTeamID  string `json:"constraint_team_id,omitempty"`
	PlatformProjectID string `json:"platform_project_id,omitempty"`
}

// Params is the question as the resolver's storage asks it (no catalog: the
// answerer uses the control plane's active one).
func (q CheckQuestion) Params() (domain.AuthzCheckParams, error) {
	pt, pid, ok := strings.Cut(q.TupleKey.User, ":")
	if !ok || pt == "" || pid == "" {
		return domain.AuthzCheckParams{}, errors.New("tuple_key.user is <type>:<id>")
	}
	ot, oid, ok := strings.Cut(q.TupleKey.Object, ":")
	if !ok || ot == "" {
		return domain.AuthzCheckParams{}, errors.New("tuple_key.object is <type>:<id>")
	}
	p := domain.AuthzCheckParams{
		ProjectID: q.Context.ProjectID, PrincipalHomeProjectID: q.Context.HomeProjectID,
		PrincipalType: domain.AuthzPrincipalType(pt), PrincipalID: pid,
		ObjectType: ot, Relation: q.TupleKey.Relation,
		ResourceTeamID: q.Context.ResourceTeamID, ConstraintTeamID: q.Context.ConstraintTeamID,
		PlatformProjectID: q.Context.PlatformProjectID,
	}
	if !q.Context.ProjectWide {
		p.ResourceID = oid
	}
	return p, nil
}

// CheckAnswer is the answer to a CheckQuestion.
type CheckAnswer struct {
	Allowed  bool                      `json:"allowed"`
	Foothold bool                      `json:"foothold"`
	Results  []domain.AuthzCheckResult `json:"results,omitempty"`
	// Scopes answer "grant_scopes".
	Scopes *domain.AuthzGrantScopes `json:"scopes,omitempty"`
}

// Answerer answers a CheckQuestion with the control plane's grants, read
// from one of its databases (the server wires the resolver's statements in;
// this package holds no database of grants).
type Answerer func(ctx context.Context, q CheckQuestion) (CheckAnswer, error)

func question(kind string, p domain.AuthzCheckParams) CheckQuestion {
	object := p.ObjectType + ":" + p.ResourceID
	if p.ResourceID == "" {
		object = p.ObjectType + ":" + p.ProjectID
	}
	return CheckQuestion{
		Kind:     kind,
		TupleKey: CheckTupleKey{User: string(p.PrincipalType) + ":" + p.PrincipalID, Relation: p.Relation, Object: object},
		Context: CheckContext{
			ProjectID: p.ProjectID, ProjectWide: p.ResourceID == "", HomeProjectID: p.PrincipalHomeProjectID,
			ResourceTeamID: p.ResourceTeamID, ConstraintTeamID: p.ConstraintTeamID, PlatformProjectID: p.PlatformProjectID,
		},
	}
}
