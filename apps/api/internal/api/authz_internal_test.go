package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// stubAuthzStmts is a minimal AuthzResolverStatements for gate unit tests.
// It denies every Check, without a foothold, unless the test says otherwise.
// It answers every relation, target and home alike; what the gate asks is
// pinned by the recording fake in authz_contract_internal_test.go.
type stubAuthzStmts struct {
	// granted lists the projects the principal holds a grant on: the Check
	// allows there, with a foothold, as the sk_proj admin assignment
	// CreateProject seeds allows a project secret on its own project.
	granted []string
	// allowCheck overrides CheckAuthz's answer when set.
	allowCheck *bool
	// foothold overrides the foothold when set.
	foothold *bool
	// scopes maps resource_id → project_id for GetResourceScope; missing → NoRowFoundError.
	scopes map[string]string
	// kinds maps resource_id → ResourceKind; when absent, ResourceKindUser is used.
	kinds map[string]domain.ResourceKind
	// elsewhere forces ExistsResourceScopeElsewhere for a resource_id (shared URL across foreign projects).
	elsewhere map[string]bool
	// operator answers CheckPlatformAdmin (ADR 075); false by default.
	operator bool
	// operatorRelations, when set, narrows operator to the relations listed:
	// the operator path answers for the relation asked.
	operatorRelations []string
	// operatorAsked, when set, records each CheckPlatformAdmin question.
	operatorAsked *[]domain.AuthzPlatformCheckParams
	// sessionUsers maps session_id → its user, for CheckSessionUser.
	sessionUsers map[string]string
}

func (stubAuthzStmts) IsStatements() {}

func (s stubAuthzStmts) ActiveSystemCatalogID(context.Context) (string, error) {
	return domain.SystemCatalogID, nil
}

func (s stubAuthzStmts) HasAuthzProjectFoothold(_ context.Context, projectID, _ string, _ domain.AuthzPrincipalType, _ string) (bool, error) {
	if s.foothold != nil {
		return *s.foothold, nil
	}
	return slices.Contains(s.granted, projectID), nil
}

func (s stubAuthzStmts) CheckAuthzProjects(ctx context.Context, params domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error) {
	results := make([]domain.AuthzCheckResult, len(projectIDs))
	for i, projectID := range projectIDs {
		p := params
		p.ProjectID = projectID
		p.PlatformProjectID = ""
		allowed, foothold, _, err := s.CheckAuthz(ctx, p)
		if err != nil {
			return nil, err
		}
		results[i] = domain.AuthzCheckResult{Allowed: allowed, Foothold: foothold}
	}
	return results, nil
}

func (s stubAuthzStmts) CheckAuthz(ctx context.Context, params domain.AuthzCheckParams) (bool, bool, bool, error) {
	foothold, err := s.HasAuthzProjectFoothold(ctx, params.ProjectID, params.HomeProjectID(), params.PrincipalType, params.PrincipalID)
	if err != nil {
		return false, false, false, err
	}
	allowed := slices.Contains(s.granted, params.ProjectID)
	if s.allowCheck != nil {
		allowed = *s.allowCheck
	}
	platformOp := false
	if !allowed && params.PlatformAdminEligible() {
		if s.operatorAsked != nil {
			*s.operatorAsked = append(*s.operatorAsked, params.PlatformCheckParams())
		}
		platformOp = s.operatorFor(params.PlatformCheckParams().Relation)
	}
	return allowed, foothold, platformOp, nil
}

func (s stubAuthzStmts) CheckPlatformAdmin(_ context.Context, params domain.AuthzPlatformCheckParams) (bool, error) {
	if s.operatorAsked != nil {
		*s.operatorAsked = append(*s.operatorAsked, params)
	}
	return s.operatorFor(params.Relation), nil
}

func (s stubAuthzStmts) operatorFor(relation string) bool {
	if s.operatorRelations != nil {
		return s.operator && slices.Contains(s.operatorRelations, relation)
	}
	return s.operator
}

func (s stubAuthzStmts) CheckSessionUser(_ context.Context, params domain.AuthzSessionUserParams) (bool, error) {
	user, ok := s.sessionUsers[params.SessionID]
	return ok && user == params.UserID, nil
}

func (s stubAuthzStmts) ListAuthzObjectIDs(context.Context, domain.AuthzListObjectsParams) ([]string, error) {
	return nil, nil
}

func (s stubAuthzStmts) CheckAuthzGrants(context.Context, domain.AuthzCheckParams) (domain.AuthzGrantPath, error) {
	return "", nil
}

func (s stubAuthzStmts) GetAuthzGrantSet(_ context.Context, params domain.AuthzGrantSetParams) (*domain.AuthzGrantSet, error) {
	return &domain.AuthzGrantSet{ProjectID: params.ProjectID}, nil
}

func (s stubAuthzStmts) GetResourceScope(_ context.Context, _ domain.ResourceKind, resourceID string) (*domain.ResourceScope, error) {
	if s.scopes == nil {
		return nil, new(database.NoRowFoundError)
	}
	projectID, ok := s.scopes[resourceID]
	if !ok {
		return nil, new(database.NoRowFoundError)
	}
	kind := domain.ResourceKindUser
	if s.kinds != nil {
		if k, ok := s.kinds[resourceID]; ok {
			kind = k
		}
	}
	return &domain.ResourceScope{ResourceID: resourceID, ProjectID: projectID, ResourceKind: kind}, nil
}

func (s stubAuthzStmts) GetResourceScopeInProject(_ context.Context, kind domain.ResourceKind, projectID, resourceID string) (*domain.ResourceScope, error) {
	scope, err := s.GetResourceScopeByIDInProject(context.Background(), projectID, resourceID)
	if err != nil {
		return nil, err
	}
	if scope.ResourceKind != kind {
		return nil, new(database.NoRowFoundError)
	}
	return scope, nil
}

func (s stubAuthzStmts) GetResourceScopeByIDInProject(_ context.Context, projectID, resourceID string) (*domain.ResourceScope, error) {
	scope, err := s.GetResourceScope(context.Background(), "", resourceID)
	if err != nil {
		return nil, err
	}
	if scope.ProjectID != projectID {
		return nil, new(database.NoRowFoundError)
	}
	return scope, nil
}

func (s stubAuthzStmts) LookupResourceScopeInProject(ctx context.Context, _ domain.ResourceKind, projectID, resourceID string) (*domain.ResourceScope, error) {
	return s.GetResourceScopeByIDInProject(ctx, projectID, resourceID)
}

func (s stubAuthzStmts) ExistsResourceScopeElsewhere(_ context.Context, kind domain.ResourceKind, resourceID, excludeProjectID string) (bool, error) {
	if s.elsewhere != nil {
		if v, ok := s.elsewhere[resourceID]; ok {
			return v, nil
		}
	}
	scope, err := s.GetResourceScope(context.Background(), "", resourceID)
	if err != nil {
		if errors.Is(err, new(database.NoRowFoundError)) {
			return false, nil
		}
		return false, err
	}
	if kind != "" && scope.ResourceKind != kind {
		return false, nil
	}
	return scope.ProjectID != excludeProjectID, nil
}

func (stubAuthzStmts) UpsertResourceScope(context.Context, *domain.ResourceScope) error { return nil }

func (stubAuthzStmts) DeleteResourceScope(context.Context, domain.ResourceKind, string, string) error {
	return nil
}

func TestProjectRelation(t *testing.T) {
	if got := projectRelation(opRead); got != "viewer" {
		t.Fatalf("opRead → %q, want viewer", got)
	}
	if got := projectRelation(opWrite); got != "editor" {
		t.Fatalf("opWrite → %q, want editor", got)
	}
	if got := projectRelation(opDelete); got != "admin" {
		t.Fatalf("opDelete → %q, want admin", got)
	}
}

func TestHasOperatorProjectWrite(t *testing.T) {
	tests := []struct {
		name    string
		granted []string
		want    bool
	}{
		{"project secret", []string{"project.write", "project.read"}, true},
		{"write alone", []string{"project.write"}, true},
		{"preview", []string{"project.read"}, false},
		{"empty", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasOperatorProjectWrite(tt.granted); got != tt.want {
				t.Fatalf("hasOperatorProjectWrite(%v) = %v, want %v", tt.granted, got, tt.want)
			}
		})
	}
}

func TestRequireExpandScope(t *testing.T) {
	withScopes := func(scopes ...string) context.Context {
		return WithScopeContext(context.Background(), ScopeContext{
			ProjectID:     "proj_a",
			Scope:         scopes,
			PrincipalType: domain.AuthzPrincipalTypeSKProj,
			PrincipalID:   "proj_a",
		})
	}

	gates := []struct {
		name  string
		fn    func(context.Context) error
		scope string
		code  string
	}{
		{"membership", requireMembershipRead, "team_membership.read", domain.ErrUserPermissionDenied().Code},
		{"team.read users expand", requireTeamRead, "team.read", domain.ErrUserPermissionDenied().Code},
		{"team.read grant principal", func(ctx context.Context) error {
			return requireExpandScope(ctx, "team.read", domain.ErrTeamPermissionDenied, "expanding a grant principal requires team.read")
		}, "team.read", domain.ErrTeamPermissionDenied().Code},
	}

	for _, g := range gates {
		t.Run(g.name, func(t *testing.T) {
			cases := []struct {
				name    string
				ctx     context.Context
				wantErr bool
			}{
				{"granular scope", withScopes(g.scope), false},
				{"operator secret", withScopes("project.write", "project.read"), false},
				{"preview secret", withScopes("project.read"), true},
				{"no credential", context.Background(), true},
			}
			for _, tt := range cases {
				t.Run(tt.name, func(t *testing.T) {
					err := g.fn(tt.ctx)
					if (err != nil) != tt.wantErr {
						t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
					}
					if err == nil {
						return
					}
					var de domain.Error
					if !errors.As(err, &de) {
						t.Fatalf("error is not a domain.Error: %v", err)
					}
					if de.Code != g.code {
						t.Fatalf("code %q, want %q", de.Code, g.code)
					}
					if !strings.Contains(de.Message, g.scope) {
						t.Fatalf("message %q does not name %q", de.Message, g.scope)
					}
				})
			}
		})
	}

	t.Run("membership scope does not grant team read", func(t *testing.T) {
		if err := requireTeamRead(withScopes("user.read", "team_membership.read")); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("team read does not grant user read", func(t *testing.T) {
		err := requireExpandScope(withScopes("team.read"), "user.read", domain.ErrUserPermissionDenied, "expanding a grant principal requires user.read")
		if err == nil {
			t.Fatal("expected error")
		}
		var de domain.Error
		if !errors.As(err, &de) {
			t.Fatalf("error is not a domain.Error: %v", err)
		}
		if de.Code != domain.ErrUserPermissionDenied().Code {
			t.Fatalf("code %q, want %q", de.Code, domain.ErrUserPermissionDenied().Code)
		}
	})
	t.Run("user read does not grant team read", func(t *testing.T) {
		err := requireExpandScope(withScopes("user.read"), "team.read", domain.ErrTeamPermissionDenied, "expanding a grant principal requires team.read")
		if err == nil {
			t.Fatal("expected error")
		}
		var de domain.Error
		if !errors.As(err, &de) {
			t.Fatalf("error is not a domain.Error: %v", err)
		}
		if de.Code != domain.ErrTeamPermissionDenied().Code {
			t.Fatalf("code %q, want %q", de.Code, domain.ErrTeamPermissionDenied().Code)
		}
	})
	// The shared ceiling stays scope-only: a session that mints no scopes is
	// refused here. QueryUsers lets a session skip it (#1300 §4) at its own
	// call sites, so no other endpoint inherits that by accepting the cookie.
	t.Run("session user does not skip the shared expand ceilings", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID:     "proj_platform",
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		})
		if hasGranularOrOperator(ctx, "user.read") || hasGranularOrOperator(ctx, "team.read") {
			t.Fatal("empty-scope user must not satisfy hasGranularOrOperator")
		}
		if err := requireMembershipRead(ctx); err == nil {
			t.Fatal("the shared ceiling must still need team_membership.read")
		}
		if err := requireTeamRead(ctx); err == nil {
			t.Fatal("the shared ceiling must still need team.read")
		}
	})
}

func TestMapAuthzDecision(t *testing.T) {
	res := userAccess
	if err := mapAuthzDecision(resolver.DecisionAllow, res, opRead); err != nil {
		t.Fatalf("Allow: %v", err)
	}
	assertDomainCode(t, mapAuthzDecision(resolver.DecisionForbidden, res, opRead), domain.ErrUserPermissionDenied().Code)
	assertDomainCode(t, mapAuthzDecision(resolver.DecisionNotFound, res, opRead), domain.ErrUserNotFound().Code)
	assertDomainCode(t, mapAuthzDecision(resolver.DecisionNotFound, res, opWrite), domain.ErrUserInvalid().Code)

	assertDomainCode(t, mapAuthzDecisionAfterRSI(resolver.DecisionNotFound, res), domain.ErrUserNotFound().Code)
	assertDomainCode(t, mapAuthzDecisionAfterRSI(resolver.DecisionForbidden, res), domain.ErrUserPermissionDenied().Code)
}

func TestRequireProjectAccess(t *testing.T) {
	stmts := stubAuthzStmts{granted: []string{"proj_a"}}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_a",
		Scope:         []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   "proj_a",
	})
	preview := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_a",
		Scope:         []string{"project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   "proj_a",
	})

	resources := []struct {
		name string
		res  resourceAccess
		// expected error codes
		readMiss, writeMiss, denied string
	}{
		{
			name: "schema", res: schemaAccess,
			readMiss: domain.ErrJSONSchemaNotFound().Code, writeMiss: domain.ErrJSONSchemaInvalid().Code,
			denied: domain.ErrJSONSchemaPermissionDenied().Code,
		},
		{
			name: "flow definition", res: flowDefinitionAccess,
			readMiss: domain.ErrFlowDefinitionNotFound().Code, writeMiss: domain.ErrFlowDefinitionInvalid(nil, nil).Code,
			denied: domain.ErrFlowDefinitionPermissionDenied().Code,
		},
		{
			name: "user", res: userAccess,
			readMiss: domain.ErrUserNotFound().Code, writeMiss: domain.ErrUserInvalid().Code,
			denied: domain.ErrUserPermissionDenied().Code,
		},
		{
			name: "team", res: teamAccess,
			readMiss: domain.ErrTeamNotFound().Code, writeMiss: domain.ErrTeamProjectNotFound().Code,
			denied: domain.ErrTeamPermissionDenied().Code,
		},
		{
			name: "project", res: projectAccess,
			readMiss: domain.ErrProjectNotFound().Code, writeMiss: domain.ErrProjectNotFound().Code,
			denied: domain.ErrProjectPermissionDenied().Code,
		},
		{
			name: "branding", res: brandingAccess,
			readMiss: domain.ErrBrandingNotFound().Code, writeMiss: domain.ErrBrandingInvalid(nil, nil).Code,
			denied: domain.ErrBrandingPermissionDenied().Code,
		},
		{
			name: "session", res: sessionAccess,
			readMiss: domain.ErrSessionNotFound().Code, writeMiss: domain.ErrSessionNotFound().Code,
			denied: domain.ErrSessionPermissionDenied().Code,
		},
		{
			name: "events", res: eventsAccess,
			readMiss: domain.ErrEventNotFound().Code, writeMiss: domain.ErrEventNotFound().Code,
			denied: domain.ErrEventPermissionDenied().Code,
		},
		{
			name: "role assignments", res: roleAssignmentAccess,
			readMiss: domain.ErrRoleAssignmentNotFound().Code, writeMiss: domain.ErrRoleAssignmentNotFound().Code,
			denied: domain.ErrRoleAssignmentPermissionDenied().Code,
		},
		{
			name: "invitations", res: invitationAccess,
			readMiss: domain.ErrInvitationNotFound().Code, writeMiss: domain.ErrInvitationNotFound().Code,
			denied: domain.ErrInvitationPermissionDenied().Code,
		},
	}

	for _, res := range resources {
		t.Run(res.name, func(t *testing.T) {
			if err := requireProjectAccess(operator, stmts, "proj_a", res.res, opWrite); err != nil {
				t.Fatalf("own-project write with the project secret should pass: %v", err)
			}
			if err := requireProjectAccess(operator, stmts, "proj_a", res.res, opRead); err != nil {
				t.Fatalf("own-project read with the project secret should pass: %v", err)
			}
			if err := requireProjectAccess(operator, stmts, "proj_a", res.res, opDelete); err != nil {
				t.Fatalf("own-project delete with the project secret should pass: %v", err)
			}

			// Foreign projects: no foothold → not-found shapes (anti-oracle).
			err := requireProjectAccess(operator, stmts, "proj_b", res.res, opWrite)
			assertDomainCode(t, err, res.writeMiss)
			err = requireProjectAccess(operator, stmts, "proj_b", res.res, opRead)
			assertDomainCode(t, err, res.readMiss)

			// Preview is browser-plane: no management access, not even reads.
			err = requireProjectAccess(preview, stmts, "proj_a", res.res, opRead)
			assertDomainCode(t, err, res.denied)
			err = requireProjectAccess(preview, stmts, "proj_a", res.res, opWrite)
			assertDomainCode(t, err, res.denied)
			err = requireProjectAccess(preview, stmts, "proj_a", res.res, opDelete)
			assertDomainCode(t, err, res.denied)

			err = requireProjectAccess(context.Background(), stmts, "proj_a", res.res, opRead)
			assertDomainCode(t, err, res.readMiss)
		})
	}

	t.Run("foothold but missing permission is forbidden", func(t *testing.T) {
		deny := false
		foothold := true
		narrow := stubAuthzStmts{allowCheck: &deny, foothold: &foothold}
		err := requireProjectAccess(operator, narrow, "proj_a", userAccess, opWrite)
		assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)
	})

	t.Run("foreign-home write-ceiling with foothold is 403", func(t *testing.T) {
		deny := false
		foothold := true
		narrow := stubAuthzStmts{allowCheck: &deny, foothold: &foothold}
		foreignHome := WithScopeContext(context.Background(), ScopeContext{
			ProjectID:     "proj_platform",
			Scope:         []string{"project.write", "project.read"},
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		})
		err := requireProjectAccess(foreignHome, narrow, "proj_customer", userAccess, opWrite)
		assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)
	})
}

func TestRequireProjectAccess_UserPrincipalCrossProject(t *testing.T) {
	human := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_platform",
		Scope:         nil,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   "user_alice",
	})

	t.Run("foothold on foreign project allows write", func(t *testing.T) {
		allow := true
		foothold := true
		stmts := stubAuthzStmts{allowCheck: &allow, foothold: &foothold}
		if err := requireProjectAccess(human, stmts, "proj_customer", roleAssignmentAccess, opWrite); err != nil {
			t.Fatalf("user with foothold should pass without project.write: %v", err)
		}
	})

	t.Run("no foothold is not found", func(t *testing.T) {
		deny := false
		foothold := false
		stmts := stubAuthzStmts{allowCheck: &deny, foothold: &foothold}
		err := requireProjectAccess(human, stmts, "proj_customer", roleAssignmentAccess, opWrite)
		assertDomainCode(t, err, domain.ErrRoleAssignmentNotFound().Code)
	})

	t.Run("foothold without permission is forbidden", func(t *testing.T) {
		deny := false
		foothold := true
		stmts := stubAuthzStmts{allowCheck: &deny, foothold: &foothold}
		err := requireProjectAccess(human, stmts, "proj_customer", roleAssignmentAccess, opDelete)
		assertDomainCode(t, err, domain.ErrRoleAssignmentPermissionDenied().Code)
		var de domain.Error
		if !errors.As(err, &de) {
			t.Fatalf("error is not a domain.Error: %v", err)
		}
		if de.Message != "insufficient permissions to manage role assignments" {
			t.Fatalf("role assignment denial copy = %q, want credential-neutral message", de.Message)
		}
	})

	t.Run("missing home project fails closed", func(t *testing.T) {
		orphan := WithScopeContext(context.Background(), ScopeContext{
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		})
		err := requireProjectAccess(orphan, stubAuthzStmts{}, "proj_customer", roleAssignmentAccess, opWrite)
		assertDomainCode(t, err, domain.ErrRoleAssignmentNotFound().Code)
	})
}

func TestCredentialCeiling(t *testing.T) {
	t.Run("user principal skips secret ceiling", func(t *testing.T) {
		err := credentialCeiling(ScopeContext{
			ProjectID:     "proj_platform",
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		}, "proj_customer")
		if err != nil {
			t.Fatalf("unexpected: %v", err)
		}
	})

	t.Run("empty home fails closed", func(t *testing.T) {
		err := credentialCeiling(ScopeContext{
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		}, "proj_customer")
		if !errors.Is(err, errAuthzNoScope) {
			t.Fatalf("got %v, want no scope", err)
		}
		err = credentialCeiling(ScopeContext{
			Scope:         []string{"project.write", "project.read"},
			PrincipalType: domain.AuthzPrincipalTypeSKProj,
			PrincipalID:   "proj_a",
		}, "proj_a")
		if !errors.Is(err, errAuthzNoScope) {
			t.Fatalf("got %v, want no scope", err)
		}
	})

	t.Run("project secret still needs write on own project", func(t *testing.T) {
		err := credentialCeiling(ScopeContext{
			ProjectID:     "proj_a",
			Scope:         []string{"project.read"},
			PrincipalType: domain.AuthzPrincipalTypeSKProj,
			PrincipalID:   "proj_a",
		}, "proj_a")
		if !errors.Is(err, errAuthzPreviewDenied) {
			t.Fatalf("got %v, want preview denied", err)
		}
	})

	t.Run("write-bearing secret with home is allowed on own and foreign targets", func(t *testing.T) {
		scope := ScopeContext{
			ProjectID:     "proj_a",
			Scope:         []string{"project.write", "project.read"},
			PrincipalType: domain.AuthzPrincipalTypeSKProj,
			PrincipalID:   "proj_a",
		}
		if err := credentialCeiling(scope, "proj_a"); err != nil {
			t.Fatalf("own project: %v", err)
		}
		if err := credentialCeiling(scope, "proj_b"); err != nil {
			t.Fatalf("foreign project: %v", err)
		}
	})

	t.Run("preview on a foreign project is anti-oracle", func(t *testing.T) {
		err := credentialCeiling(ScopeContext{
			ProjectID:     "proj_a",
			Scope:         []string{"project.read"},
			PrincipalType: domain.AuthzPrincipalTypeSKProj,
			PrincipalID:   "proj_a",
		}, "proj_b")
		if !errors.Is(err, errAuthzNoScope) {
			t.Fatalf("got %v, want no scope", err)
		}
	})
}

func TestRequireProjectListAccess(t *testing.T) {
	stmts := stubAuthzStmts{granted: []string{"proj_a"}}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})
	preview := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})

	ctx, projectWide, err := requireProjectListAccess(operator, stmts, "proj_a", userAccess, domain.ResourceKindUser)
	if err != nil {
		t.Fatalf("project-wide Allow should proceed: %v", err)
	}
	if !projectWide {
		t.Fatal("Allow must report a project-wide read")
	}
	if !service.AuthzListSkipOncePending(ctx) {
		t.Fatal("Allow must stamp a one-shot EXISTS skip")
	}
	if service.AuthzListUnrestricted(ctx) {
		t.Fatal("Allow must not mark the whole request unrestricted")
	}
	if _, ok := service.AuthzListFilterFromContext(ctx); ok {
		t.Fatal("Allow must not attach EXISTS")
	}

	deny := false
	foothold := true
	narrow := stubAuthzStmts{allowCheck: &deny, foothold: &foothold}
	ctx, projectWide, err = requireProjectListAccess(operator, narrow, "proj_a", userAccess, domain.ResourceKindUser)
	if err != nil {
		t.Fatalf("Forbidden with foothold should proceed for partial-view lists: %v", err)
	}
	if projectWide {
		t.Fatal("Forbidden must not report a project-wide read")
	}
	if service.AuthzListUnrestricted(ctx) {
		t.Fatal("Forbidden must not mark the list unrestricted")
	}
	filter, ok := service.AuthzListFilterFromContext(ctx)
	if !ok {
		t.Fatal("Forbidden must attach the EXISTS list filter")
	}
	if filter.ResourceKind != domain.ResourceKindUser {
		t.Fatalf("filter kind = %q, want user", filter.ResourceKind)
	}
	if filter.ConstraintTeamID != "" {
		t.Fatalf("sk_proj filter ConstraintTeamID = %q, want empty", filter.ConstraintTeamID)
	}
	if filter.PrincipalHomeProjectID != "proj_a" {
		t.Fatalf("PrincipalHomeProjectID = %q, want credential home proj_a", filter.PrincipalHomeProjectID)
	}

	t.Run("foreign-home list filter keeps credential home", func(t *testing.T) {
		deny := false
		foothold := true
		narrow := stubAuthzStmts{allowCheck: &deny, foothold: &foothold}
		foreignHome := WithScopeContext(context.Background(), ScopeContext{
			ProjectID:     "proj_platform",
			Scope:         []string{"project.write", "project.read"},
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		})
		ctx, projectWide, err := requireProjectListAccess(foreignHome, narrow, "proj_customer", userAccess, domain.ResourceKindUser)
		if err != nil {
			t.Fatalf("foreign-home Forbidden with foothold should proceed for partial-view lists: %v", err)
		}
		if projectWide {
			t.Fatal("foreign-home Forbidden must not report a project-wide read")
		}
		filter, ok := service.AuthzListFilterFromContext(ctx)
		if !ok {
			t.Fatal("foreign-home Forbidden must attach the EXISTS list filter")
		}
		if filter.ProjectID != "proj_customer" {
			t.Fatalf("filter ProjectID = %q, want proj_customer", filter.ProjectID)
		}
		if filter.PrincipalHomeProjectID != "proj_platform" {
			t.Fatalf("PrincipalHomeProjectID = %q, want credential home proj_platform", filter.PrincipalHomeProjectID)
		}
	})

	_, _, err = requireProjectListAccess(operator, stmts, "proj_b", userAccess, domain.ResourceKindUser)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	_, _, err = requireProjectListAccess(preview, stmts, "proj_a", userAccess, domain.ResourceKindUser)
	assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)

	_, _, err = requireProjectListAccess(context.Background(), stmts, "proj_a", userAccess, domain.ResourceKindUser)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)
}

func TestRequireProjectListAccess_UserPrincipal(t *testing.T) {
	human := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_home",
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   "user_alice",
	})

	t.Run("allow stamps skip", func(t *testing.T) {
		allow := true
		foothold := true
		ctx, projectWide, err := requireProjectListAccess(human, stubAuthzStmts{allowCheck: &allow, foothold: &foothold}, "proj_home", userAccess, domain.ResourceKindUser)
		if err != nil {
			t.Fatalf("session user with Check Allow should proceed: %v", err)
		}
		if !projectWide {
			t.Fatal("Allow must report a project-wide read")
		}
		if !service.AuthzListSkipOncePending(ctx) {
			t.Fatal("Allow must stamp a one-shot EXISTS skip")
		}
		if _, ok := service.AuthzListFilterFromContext(ctx); ok {
			t.Fatal("Allow must not attach EXISTS")
		}
	})

	t.Run("foothold without permission is an empty-page filter", func(t *testing.T) {
		deny := false
		foothold := true
		ctx, projectWide, err := requireProjectListAccess(human, stubAuthzStmts{allowCheck: &deny, foothold: &foothold}, "proj_home", userAccess, domain.ResourceKindUser)
		if err != nil {
			t.Fatalf("Forbidden with foothold should proceed for partial-view lists: %v", err)
		}
		if projectWide {
			t.Fatal("Forbidden must not report a project-wide read")
		}
		filter, ok := service.AuthzListFilterFromContext(ctx)
		if !ok {
			t.Fatal("Forbidden must attach the EXISTS list filter")
		}
		if filter.ResourceKind != domain.ResourceKindUser {
			t.Fatalf("filter kind = %q, want user", filter.ResourceKind)
		}
		if filter.PrincipalHomeProjectID != "proj_home" {
			t.Fatalf("PrincipalHomeProjectID = %q, want credential home", filter.PrincipalHomeProjectID)
		}
		if service.AuthzListSkipOncePending(ctx) {
			t.Fatal("Forbidden must not stamp the project-wide skip")
		}
	})

	t.Run("no foothold is not found", func(t *testing.T) {
		deny := false
		foothold := false
		_, _, err := requireProjectListAccess(human, stubAuthzStmts{allowCheck: &deny, foothold: &foothold}, "proj_home", userAccess, domain.ResourceKindUser)
		assertDomainCode(t, err, domain.ErrUserNotFound().Code)
	})

	t.Run("missing home project fails closed", func(t *testing.T) {
		orphan := WithScopeContext(context.Background(), ScopeContext{
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_alice",
		})
		_, _, err := requireProjectListAccess(orphan, stubAuthzStmts{}, "proj_home", userAccess, domain.ResourceKindUser)
		assertDomainCode(t, err, domain.ErrUserNotFound().Code)
	})
}

func TestWithAuthzListFilterCopiesConstraintTeamID(t *testing.T) {
	stmts := stubAuthzStmts{}
	ctx := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKTeam, PrincipalID: "sk_team_1",
		TeamID: "team_eng",
	})
	ctx, err := withAuthzListFilter(ctx, resolver.New(), stmts, "proj_a", domain.ResourceKindUser, opRead)
	if err != nil {
		t.Fatalf("withAuthzListFilter: %v", err)
	}
	filter, ok := service.AuthzListFilterFromContext(ctx)
	if !ok {
		t.Fatal("expected list filter")
	}
	if filter.ConstraintTeamID != "team_eng" {
		t.Fatalf("ConstraintTeamID = %q, want team_eng", filter.ConstraintTeamID)
	}
	if filter.PrincipalHomeProjectID != "proj_a" {
		t.Fatalf("PrincipalHomeProjectID = %q, want credential home proj_a", filter.PrincipalHomeProjectID)
	}
}

func TestListUserTeamsGateShape(t *testing.T) {
	stmts := stubAuthzStmts{granted: []string{"proj_a"}}
	both := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})
	preview := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})

	// listUserTeams uses requireResourceAccess with the user miss shape.
	if err := requireProjectAccess(both, stmts, "proj_a", userAccess, opRead); err != nil {
		t.Fatalf("user read: %v", err)
	}
	assertDomainCode(t, requireProjectAccess(preview, stmts, "proj_a", userAccess, opRead), domain.ErrUserPermissionDenied().Code)
	assertDomainCode(t, requireProjectAccess(both, stmts, "proj_b", userAccess, opRead), domain.ErrUserNotFound().Code)
}

func TestRequireTeamDelete(t *testing.T) {
	stmts := stubAuthzStmts{granted: []string{"proj_a"}}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})
	preview := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})

	// Mirror Handler.requireTeamDelete wrapping (pass ErrInternal through).
	wrap := func(err error) error {
		if err == nil {
			return nil
		}
		if errors.Is(err, errResourceGone) || errors.Is(err, domain.ErrInternal(nil)) {
			return err
		}
		return domain.ErrTeamPermissionDenied().WithParent(err)
	}

	if err := wrap(requireProjectAccess(operator, stmts, "proj_a", teamAccess, opDelete)); err != nil {
		t.Fatalf("own-project delete should pass: %v", err)
	}
	assertDomainCode(t, wrap(requireProjectAccess(operator, stmts, "proj_b", teamAccess, opDelete)),
		domain.ErrTeamPermissionDenied().Code)
	assertDomainCode(t, wrap(requireProjectAccess(preview, stmts, "proj_a", teamAccess, opDelete)),
		domain.ErrTeamPermissionDenied().Code)
	assertDomainCode(t, wrap(requireProjectAccess(context.Background(), stmts, "proj_a", teamAccess, opDelete)),
		domain.ErrTeamPermissionDenied().Code)

	internal := domain.ErrInternal(errors.New("db down")).WithMessage("authz permission check failed")
	if got := wrap(internal); !errors.Is(got, domain.ErrInternal(nil)) {
		t.Fatalf("wrap(%v) = %v, want ErrInternal passthrough", internal, got)
	}
}

func TestRequireResourceAccess(t *testing.T) {
	stmts := stubAuthzStmts{granted: []string{"proj_a"}, scopes: map[string]string{"usr_a": "proj_a", "usr_b": "proj_b"}}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})
	preview := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})

	projectID, err := requireResourceAccess(operator, stmts, "", "usr_a", userAccess, opRead)
	if err != nil {
		t.Fatalf("own-project resource: %v", err)
	}
	if projectID != "proj_a" {
		t.Fatalf("projectID = %q, want proj_a", projectID)
	}

	_, err = requireResourceAccess(operator, stmts, "", "usr_missing", userAccess, opRead)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	_, err = requireResourceAccess(operator, stmts, "", "usr_missing", userAccess, opWrite)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	_, err = requireResourceAccess(operator, stmts, "", "usr_missing", userAccess, opDelete)
	if !errors.Is(err, errResourceGone) {
		t.Fatalf("operator delete RSI miss: %v, want errResourceGone", err)
	}

	_, err = requireResourceAccess(preview, stmts, "", "usr_missing", userAccess, opDelete)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	_, err = requireResourceAccess(context.Background(), stmts, "", "usr_missing", userAccess, opDelete)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	_, err = requireResourceAccess(operator, stmts, "", "usr_b", userAccess, opRead)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	// Foreign delete of a real id must not 204 — anti-oracle readMiss.
	_, err = requireResourceAccess(operator, stmts, "", "usr_b", userAccess, opDelete)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	_, err = requireResourceAccess(operator, stmts, "", "usr_b", userAccess, opWrite)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	_, err = requireResourceAccess(preview, stmts, "", "usr_a", userAccess, opRead)
	assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)

	_, err = requireResourceAccess(preview, stmts, "", "usr_a", userAccess, opDelete)
	assertDomainCode(t, err, domain.ErrUserPermissionDenied().Code)
}

// The index holds a built-in schema under the base its row is stored at, so
// a path id under another base must be looked up under each of them before
// it is a miss; the first id names the resource in that miss.
func TestRequireResourceAccessAmong(t *testing.T) {
	const stored = "https://schemas.test/builtin/v1/default-human-user.json"
	const asked = "https://schemas.test/builtin/v0/default-human-user.json"
	stmts := stubAuthzStmts{
		granted: []string{"proj_a"},
		scopes:  map[string]string{stored: "proj_a"},
		kinds:   map[string]domain.ResourceKind{stored: domain.ResourceKindSchema},
	}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})

	projectID, err := requireResourceAccessAmong(operator, stmts, "", []string{asked, stored}, schemaAccess, opRead)
	if err != nil {
		t.Fatalf("twin id: %v", err)
	}
	if projectID != "proj_a" {
		t.Fatalf("projectID = %q, want proj_a", projectID)
	}

	_, err = requireResourceAccessAmong(operator, stmts, "", []string{asked, "https://schemas.test/builtin/v2/default-human-user.json"}, schemaAccess, opRead)
	assertDomainCode(t, err, domain.ErrJSONSchemaNotFound().Code)

	// The one-id form is unchanged.
	_, err = requireResourceAccess(operator, stmts, "", asked, schemaAccess, opRead)
	assertDomainCode(t, err, domain.ErrJSONSchemaNotFound().Code)
}

// A route scoped to the project the caller names answers its not-found when
// the id lives in another project, also for a project secret, whose lookup
// stays in its own project whatever the hint says.
func TestRequireResourceAccessHonoursTheNamedProject(t *testing.T) {
	stmts := stubAuthzStmts{
		granted: []string{"proj_a"},
		scopes:  map[string]string{"pol_a": "proj_a"},
		kinds:   map[string]domain.ResourceKind{"pol_a": domain.ResourceKindPolicy},
	}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})

	projectID, err := requireResourceAccess(operator, stmts, "proj_a", "pol_a", policyAccess, opRead)
	if err != nil {
		t.Fatalf("own project: %v", err)
	}
	if projectID != "proj_a" {
		t.Fatalf("projectID = %q, want proj_a", projectID)
	}

	for _, named := range []string{"proj_b", "proj_unknown"} {
		_, err = requireResourceAccess(operator, stmts, named, "pol_a", policyAccess, opRead)
		assertDomainCode(t, err, domain.ErrPolicyNotFound().Code)
	}
}

func TestRequireResourceAccessWrongKind(t *testing.T) {
	stmts := stubAuthzStmts{
		scopes: map[string]string{"id_shared": "proj_a"},
		kinds:  map[string]domain.ResourceKind{"id_shared": domain.ResourceKindSchema},
	}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})

	_, err := requireResourceAccess(operator, stmts, "", "id_shared", userAccess, opRead)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)

	_, err = requireResourceAccess(operator, stmts, "", "id_shared", userAccess, opDelete)
	assertDomainCode(t, err, domain.ErrUserNotFound().Code)
}

func TestRequireResourceAccessDeleteSharedURLElsewhere(t *testing.T) {
	// Schema $id shared by two foreign projects: ExistsResourceScopeElsewhere is
	// true even though GetResourceScope would be ambiguous. Operator delete must
	// readMiss (never 204).
	stmts := stubAuthzStmts{
		elsewhere: map[string]bool{"https://example.com/x.json": true},
	}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID: "proj_a", Scope: []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_a",
	})

	_, err := requireResourceAccess(operator, stmts, "", "https://example.com/x.json", schemaAccess, opDelete)
	assertDomainCode(t, err, domain.ErrJSONSchemaNotFound().Code)
}

func assertDomainCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected domain error %q, got nil", wantCode)
	}
	de, ok := err.(domain.Error)
	if !ok {
		t.Fatalf("expected domain.Error, got %T: %v", err, err)
	}
	if de.Code != wantCode {
		t.Fatalf("error code = %q, want %q (%v)", de.Code, wantCode, err)
	}
}

// rowsResourceScopeStmts serves resource_scope_index lookups from a row list,
// so one id can live in several projects (a schema's `$id`).
type rowsResourceScopeStmts struct {
	stubAuthzStmts
	rows []domain.ResourceScope
}

func (s rowsResourceScopeStmts) GetResourceScope(_ context.Context, kind domain.ResourceKind, resourceID string) (*domain.ResourceScope, error) {
	var found []domain.ResourceScope
	for _, row := range s.rows {
		if row.ResourceID == resourceID && row.ResourceKind == kind {
			found = append(found, row)
		}
	}
	switch len(found) {
	case 0:
		return nil, new(database.NoRowFoundError)
	case 1:
		return &found[0], nil
	default:
		return nil, new(database.MultipleRowsFoundError)
	}
}

func (s rowsResourceScopeStmts) GetResourceScopeInProject(_ context.Context, kind domain.ResourceKind, projectID, resourceID string) (*domain.ResourceScope, error) {
	for _, row := range s.rows {
		if row.ResourceID == resourceID && row.ProjectID == projectID && row.ResourceKind == kind {
			return &row, nil
		}
	}
	return nil, new(database.NoRowFoundError)
}

func (s rowsResourceScopeStmts) GetResourceScopeByIDInProject(_ context.Context, projectID, resourceID string) (*domain.ResourceScope, error) {
	for _, row := range s.rows {
		if row.ResourceID == resourceID && row.ProjectID == projectID {
			return &row, nil
		}
	}
	return nil, new(database.NoRowFoundError)
}

func (s rowsResourceScopeStmts) LookupResourceScopeInProject(_ context.Context, preferredKind domain.ResourceKind, projectID, resourceID string) (*domain.ResourceScope, error) {
	var matches []domain.ResourceScope
	for _, row := range s.rows {
		if row.ResourceID == resourceID && row.ProjectID == projectID {
			if row.ResourceKind == preferredKind {
				return &row, nil
			}
			matches = append(matches, row)
		}
	}
	switch len(matches) {
	case 0:
		return nil, new(database.NoRowFoundError)
	case 1:
		return &matches[0], nil
	default:
		return nil, new(database.MultipleRowsFoundError)
	}
}

// TestLookupResourceScopeAcrossProjects pins #1300 §3: a user principal (a
// Console session) resolves ids in any project, a secret only in its own, and
// an id that exists in several projects needs a hint or falls back to the
// session's own project.
func TestLookupResourceScopeAcrossProjects(t *testing.T) {
	t.Parallel()

	const sharedSchema = "https://example.test/schemas/default-human-user.json"
	stmts := rowsResourceScopeStmts{rows: []domain.ResourceScope{
		{ResourceID: "user_b", ResourceKind: domain.ResourceKindUser, ProjectID: "proj_b"},
		{ResourceID: sharedSchema, ResourceKind: domain.ResourceKindSchema, ProjectID: "proj_home"},
		{ResourceID: sharedSchema, ResourceKind: domain.ResourceKindSchema, ProjectID: "proj_b"},
		{ResourceID: sharedSchema, ResourceKind: domain.ResourceKindSchema, ProjectID: "proj_c"},
		{ResourceID: "user_b", ResourceKind: domain.ResourceKindSchema, ProjectID: "proj_c"},
	}}
	session := WithScopeContext(t.Context(), ScopeContext{
		ProjectID: "proj_home", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_operator",
	})
	secret := WithScopeContext(t.Context(), ScopeContext{
		ProjectID: "proj_home", PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: "proj_home",
		Scope: []string{"project.write"},
	})

	tests := []struct {
		name        string
		ctx         context.Context
		hint, id    string
		access      resourceAccess
		wantProject string
	}{
		{"session finds a unique id in another project", session, "", "user_b", userAccess, "proj_b"},
		{"secret stays in its own project", secret, "", "user_b", userAccess, ""},
		{"session resolves an ambiguous id in its own project", session, "", sharedSchema, schemaAccess, "proj_home"},
		{"session names the project of an ambiguous id", session, "proj_b", sharedSchema, schemaAccess, "proj_b"},
		{"secret resolves an ambiguous id in its own project", secret, "", sharedSchema, schemaAccess, "proj_home"},
		{"secret ignores a project hint", secret, "proj_b", sharedSchema, schemaAccess, "proj_home"},
		{"secret with a hint still cannot reach another project's id", secret, "proj_b", "user_b", userAccess, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			scope, err := lookupResourceScope(tt.ctx, stmts, tt.hint, tt.id, tt.access)
			if tt.wantProject == "" {
				if !errors.Is(err, new(database.NoRowFoundError)) {
					t.Fatalf("want NoRowFoundError, got scope %+v, err %v", scope, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("lookup: %v", err)
			}
			if scope.ProjectID != tt.wantProject {
				t.Fatalf("resolved in %q, want %q", scope.ProjectID, tt.wantProject)
			}
		})
	}

	t.Run("an ambiguous id outside the session's own project is not found", func(t *testing.T) {
		t.Parallel()
		elsewhere := rowsResourceScopeStmts{rows: stmts.rows[2:]}
		scope, err := lookupResourceScope(session, elsewhere, "", sharedSchema, schemaAccess)
		if !errors.Is(err, new(database.NoRowFoundError)) {
			t.Fatalf("want NoRowFoundError, got scope %+v, err %v", scope, err)
		}
	})
}

func TestWithAuthzResolver_MemoizesAcrossGates(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().CheckAuthz(gomock.Any(), gomock.Any()).Return(true, true, false, nil).Times(1)

	called := false
	handler := WithAuthzResolver(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		called = true
		ctx := WithScopeContext(r.Context(), ScopeContext{
			ProjectID:     "proj_1",
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_1",
		})
		if err := requireProjectAccess(ctx, stmts, "proj_1", userAccess, opRead); err != nil {
			t.Fatalf("first gate: %v", err)
		}
		if err := requireProjectAccess(ctx, stmts, "proj_1", userAccess, opRead); err != nil {
			t.Fatalf("second gate: %v", err)
		}
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/test", nil))
	if !called {
		t.Fatal("handler was not called")
	}
}
