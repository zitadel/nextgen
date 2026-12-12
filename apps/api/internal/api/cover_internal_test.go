package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// coverFixture is a gate fixture whose gate allows, with a target user in
// contractTarget, the platform project, who holds targetRole on
// proj_elsewhere, and a caller who holds callerRole there ("" for nothing).
func coverFixture(t *testing.T, targetRole, callerRole string) *gateFixture {
	t.Helper()
	f := newGateFixture(t, true, true)
	f.handler.platformProjectID = contractTarget
	f.stmts.rsi["user_target"] = domain.ResourceScope{ResourceID: "user_target", ResourceKind: domain.ResourceKindUser, ProjectID: contractTarget}
	mock := f.stmts.MockAllStatements.EXPECT()
	mock.ListAuthorizedProjects(gomock.Any(), contractTarget, "user_target", gomock.Any()).
		Return(&database.ListResult[*domain.Project]{Items: []*domain.Project{{ID: "proj_elsewhere"}}}, nil).AnyTimes()
	holds := func(role, wanted string) bool {
		return slices.Contains(domain.ProjectRolesAtLeast(wanted), role)
	}
	mock.CheckAuthzProjects(gomock.Any(), gomock.Any(), []string{"proj_elsewhere"}).
		DoAndReturn(func(_ context.Context, params domain.AuthzCheckParams, _ []string) ([]domain.AuthzCheckResult, error) {
			role := callerRole
			if params.PrincipalID == "user_target" {
				role = targetRole
			}
			return []domain.AuthzCheckResult{{Allowed: role != "" && holds(role, params.Relation), Foothold: true}}, nil
		}).AnyTimes()
	return f
}

func assertCoverRefused(t *testing.T, err error, code, reason string) {
	t.Helper()
	assertDomainCode(t, err, code)
	var de domain.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, domain.AuthzRefusalDetails{Reason: reason}, de.Details)
}

// TestCredentialTierOperationsRunTheCoverCheck holds ADR 094 §4 for every
// credential-tier operation, whichever credential calls it: once its admin
// gate allows, a user of the platform project who holds a role the caller
// does not is refused before any service is reached.
func TestCredentialTierOperationsRunTheCoverCheck(t *testing.T) {
	t.Parallel()
	for _, op := range credentialTierOperations {
		row := soleGateRow(t, op)
		for _, p := range gatePrincipals {
			t.Run(op+"/"+p.name+"/the target holds more", func(t *testing.T) {
				t.Parallel()
				f := coverFixture(t, admin, editor)
				// The path names the platform project, where the user lives.
				call := gateCall{project: contractTarget, id: "user_target"}
				f.stmts.rsi["user_target"] = domain.ResourceScope{ResourceID: "user_target", ResourceKind: domain.ResourceKindUser, ProjectID: contractTarget}
				if p.scope.PrincipalType != domain.AuthzPrincipalTypeUser {
					call.project = p.scope.ProjectID
					// A project secret looks the user up in its own project,
					// here a platform project that mints one.
					f.handler.platformProjectID = p.scope.ProjectID
					f.stmts.rsi["user_target"] = domain.ResourceScope{ResourceID: "user_target", ResourceKind: domain.ResourceKindUser, ProjectID: p.scope.ProjectID}
					f.stmts.MockAllStatements.EXPECT().ListAuthorizedProjects(gomock.Any(), p.scope.ProjectID, "user_target", gomock.Any()).
						Return(&database.ListResult[*domain.Project]{Items: []*domain.Project{{ID: "proj_elsewhere"}}}, nil).AnyTimes()
				}
				err := callOperation(t, f.handler, op, buildArgs(t, row, call), p.scope, nil)
				assertCoverRefused(t, err, userCodes.denied, domain.AuthzRefusalTargetHoldsMore)
				f.assertNoFakeReached(t)
				checks := f.stmts.recordedChecks()
				require.NotEmpty(t, checks)
				assert.Equal(t, admin, checks[0].Relation, "the gate asks admin")
			})
		}
	}
}

// TestPlatformProjectUsersAreOperatorsOnly holds ADR 094 §4 on the reserved
// platform project: another user there is a customer account, so writing
// their credentials, identifiers or deletion is an operator's alone, an
// admin of the platform project's included. A user's own account stays theirs.
func TestPlatformProjectUsersAreOperatorsOnly(t *testing.T) {
	t.Parallel()
	platformAdmin := ScopeContext{
		ProjectID:         domain.PlatformProjectID,
		PrincipalType:     domain.AuthzPrincipalTypeUser,
		PrincipalID:       "user_platform_admin",
		PlatformProjectID: domain.PlatformProjectID,
	}
	ctx := func(t *testing.T, scope ScopeContext) context.Context {
		return WithScopeContext(t.Context(), scope)
	}

	t.Run("an admin who is no operator is refused where an operator is named", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = domain.PlatformProjectID
		f.handler.WithPlatformOperatorsNamed(true)
		err := f.handler.requireUserCover(ctx(t, platformAdmin), userAccess, domain.PlatformProjectID, "user_customer")
		assertCoverRefused(t, err, userCodes.denied, domain.AuthzRefusalOperatorsOnly)
		require.Len(t, f.stmts.operators, 1, "the operator question is asked")
	})

	t.Run("where the configuration names no operator, the admin stands in under the cover check", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = domain.PlatformProjectID
		f.handler.WithPlatformOperatorsNamed(false)
		f.stmts.MockAllStatements.EXPECT().ListAuthorizedProjects(gomock.Any(), domain.PlatformProjectID, "user_customer", gomock.Any()).
			Return(&database.ListResult[*domain.Project]{}, nil)
		require.NoError(t, f.handler.requireUserCover(ctx(t, platformAdmin), userAccess, domain.PlatformProjectID, "user_customer"),
			"a customer who holds nothing is covered by the stand-in")
	})

	// Only cmd/server tells the handler today. A handler built without it,
	// as a future constructor might be, must not widen access.
	t.Run("a handler the configuration never told gives the admin no stand-in", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = domain.PlatformProjectID
		err := f.handler.requireUserCover(ctx(t, platformAdmin), userAccess, domain.PlatformProjectID, "user_customer")
		assertCoverRefused(t, err, userCodes.denied, domain.AuthzRefusalOperatorsOnly)
	})

	t.Run("a user's own account is theirs", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = domain.PlatformProjectID
		require.NoError(t, f.handler.requireUserCover(ctx(t, platformAdmin), userAccess, domain.PlatformProjectID, platformAdmin.PrincipalID))
		assert.Empty(t, f.stmts.operators)
	})
}

// TestLifecycleOwnerIsAnOperatorsOnThePlatformProject holds that creating a
// user a team owns the lifecycle of (ADR 024) is an operator's on the
// platform project, as deactivating that team is, and the home project's
// anywhere else.
func TestLifecycleOwnerIsAnOperatorsOnThePlatformProject(t *testing.T) {
	t.Parallel()
	platformAdmin := ScopeContext{
		ProjectID:         domain.PlatformProjectID,
		PrincipalType:     domain.AuthzPrincipalTypeUser,
		PrincipalID:       "user_platform_admin",
		PlatformProjectID: domain.PlatformProjectID,
	}

	t.Run("an admin who is no operator is refused", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = domain.PlatformProjectID
		err := f.handler.requireLifecycleOwner(WithScopeContext(t.Context(), platformAdmin), domain.PlatformProjectID)
		assertCoverRefused(t, err, userCodes.denied, domain.AuthzRefusalOperatorsOnly)
		require.Len(t, f.stmts.operators, 1, "the operator question is asked")
	})

	// No stand-in (ADR 094 §7): where the configuration names no operator the
	// admin is refused all the same, and told how to name one.
	t.Run("an admin does not stand in where no operator is named", func(t *testing.T) {
		t.Parallel()
		for named, says := range map[bool]bool{true: false, false: true} {
			f := newGateFixture(t, true)
			f.handler.platformProjectID = domain.PlatformProjectID
			f.handler.WithPlatformOperatorsNamed(named)
			err := f.handler.requireLifecycleOwner(WithScopeContext(t.Context(), platformAdmin), domain.PlatformProjectID)
			assertCoverRefused(t, err, userCodes.denied, domain.AuthzRefusalOperatorsOnly)
			var de domain.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, says, strings.Contains(de.Message, "platform.operators"), "operators named: %v", named)
		}
	})

	t.Run("an operator creates one", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = domain.PlatformProjectID
		f.stmts.operator = true
		require.NoError(t, f.handler.requireLifecycleOwner(WithScopeContext(t.Context(), platformAdmin), domain.PlatformProjectID))
	})

	t.Run("a caller that is no person is refused", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = domain.PlatformProjectID
		err := f.handler.requireLifecycleOwner(t.Context(), domain.PlatformProjectID)
		require.ErrorIs(t, err, userAccess.denied())
	})

	t.Run("another project's team is its project's to manage", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = domain.PlatformProjectID
		require.NoError(t, f.handler.requireLifecycleOwner(WithScopeContext(t.Context(), platformAdmin), "proj_customer"))
		assert.Empty(t, f.stmts.operators, "nor is the operator question asked")
	})
}

// TestCoverCheckCountsOnlyThePlatformProject holds that a user of any other
// project is its home project's: what the user holds elsewhere was granted by
// projects that trust the home project with the user (ADR 053 §4), and on a
// deployment without a platform project anyone may grant it. Nothing is read.
func TestCoverCheckCountsOnlyThePlatformProject(t *testing.T) {
	t.Parallel()
	admin := ScopeContext{ProjectID: "proj_home", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_admin"}
	for name, platformProjectID := range map[string]string{
		"a deployment without a platform project": "",
		"a user of a workload project":            "proj_platform_pinned",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newGateFixture(t, true)
			f.handler.platformProjectID = platformProjectID
			ctx := WithScopeContext(t.Context(), admin)
			require.NoError(t, f.handler.requireUserCover(ctx, userAccess, "proj_home", "user_granted_elsewhere"))
			require.NoError(t, f.handler.requireTeamCover(ctx, teamAccess, "proj_home", "team_granted_elsewhere"))
			require.NoError(t, f.handler.requireTeamDeactivation(ctx, "proj_home", "team_granted_elsewhere"))
			assert.Empty(t, f.stmts.operators)
		})
	}
}

// TestTeamRuleHoldsWhatTheTeamConfers holds ADR 094 §7's team-grant half: a
// membership in a team of the platform project confers the team's grants on
// other projects, so adding to, removing from or deactivating the team asks
// the caller to hold at least each of them; an active member already does.
// Holding a project confers nothing on a member (ADR 099 §2), and
// deactivating a team that holds one is the service's team.owns_project.
func TestTeamRuleHoldsWhatTheTeamConfers(t *testing.T) {
	t.Parallel()
	const teamID = "team_confers"
	caller := ScopeContext{ProjectID: contractTarget, PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_caller", PlatformProjectID: contractTarget}
	editorGrant := &domain.AuthzAssignment{ProjectID: "proj_granted", ObjectType: "project", Relation: editor, PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: teamID}
	owningGrant := &domain.AuthzAssignment{ProjectID: "proj_owned", ObjectType: "project", Relation: "team", PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: teamID}

	// lifecycle answers which active users' lifecycle the team owns: none
	// unless a case sets it.
	var lifecycle *database.ListResult[*domain.User]
	var teamFixture func(t *testing.T, callerRole string, member, teamAdmin bool, grants ...*domain.AuthzAssignment) *gateFixture
	fixture := func(t *testing.T, callerRole string, member bool, grants ...*domain.AuthzAssignment) *gateFixture {
		t.Helper()
		return teamFixture(t, callerRole, member, false, grants...)
	}
	teamFixture = func(t *testing.T, callerRole string, member, teamAdmin bool, grants ...*domain.AuthzAssignment) *gateFixture {
		t.Helper()
		lifecycle := lifecycle
		// The gate's admin Check allows: the caller administers the team's project.
		f := newGateFixture(t, true, true)
		f.handler.platformProjectID = contractTarget
		f.handler.WithPlatformOperatorsNamed(true)
		f.stmts.rsi[teamID] = domain.ResourceScope{ResourceID: teamID, ResourceKind: domain.ResourceKindTeam, ProjectID: contractTarget}
		mock := f.stmts.MockAllStatements.EXPECT()
		mock.ListActiveAuthzAssignmentsByPrincipal(gomock.Any(), domain.AuthzPrincipalTypeTeam, teamID).Return(grants, nil).AnyTimes()
		if lifecycle == nil {
			lifecycle = &database.ListResult[*domain.User]{}
		}
		mock.ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).Return(lifecycle, nil).AnyTimes()
		var roles []*domain.AuthzAssignment
		if teamAdmin {
			roles = append(roles, domain.NewTeamAdminAssignment(contractTarget, teamID, caller.PrincipalID))
		}
		mock.ListAuthzAssignments(gomock.Any(), contractTarget, domain.AuthzPrincipalTypeUser, caller.PrincipalID, false).Return(roles, nil).AnyTimes()
		if member {
			mock.GetAuthzMembershipEdge(gomock.Any(), domain.NewUserTeamMembershipEdgeKey(contractTarget, teamID, caller.PrincipalID)).
				Return(domain.NewUserTeamMembershipEdge(contractTarget, teamID, caller.PrincipalID), nil).AnyTimes()
			return f
		}
		mock.GetAuthzMembershipEdge(gomock.Any(), gomock.Any()).Return(nil, new(database.NoRowFoundError)).AnyTimes()
		mock.CheckAuthzProjects(gomock.Any(), gomock.Any(), []string{"proj_granted"}).
			DoAndReturn(func(_ context.Context, params domain.AuthzCheckParams, _ []string) ([]domain.AuthzCheckResult, error) {
				allowed := callerRole != "" && slices.Contains(domain.ProjectRolesAtLeast(params.Relation), callerRole)
				return []domain.AuthzCheckResult{{Allowed: allowed, Foothold: true}}, nil
			}).AnyTimes()
		return f
	}
	ctx := func(t *testing.T) context.Context { return WithScopeContext(t.Context(), caller) }

	t.Run("a caller who holds less than a grant of the team is refused", func(t *testing.T) {
		t.Parallel()
		f := fixture(t, viewer, false, editorGrant)
		assertCoverRefused(t, f.handler.requireTeamCover(ctx(t), teamAccess, contractTarget, teamID), teamCodes.denied, domain.AuthzRefusalTargetHoldsMore)
		assertCoverRefused(t, f.handler.requireTeamDeactivation(ctx(t), contractTarget, teamID), teamCodes.denied, domain.AuthzRefusalTargetHoldsMore)
	})

	t.Run("a caller who holds as much is let through", func(t *testing.T) {
		t.Parallel()
		f := fixture(t, editor, false, editorGrant)
		require.NoError(t, f.handler.requireTeamCover(ctx(t), teamAccess, contractTarget, teamID))
		require.NoError(t, f.handler.requireTeamDeactivation(ctx(t), contractTarget, teamID))
	})

	t.Run("changing a member through the gate holds the team's grants", func(t *testing.T) {
		t.Parallel()
		_, err := fixture(t, viewer, false, editorGrant).handler.requireTeamMembershipChange(ctx(t), teamID)
		assertCoverRefused(t, err, teamCodes.denied, domain.AuthzRefusalTargetHoldsMore)

		projectID, err := fixture(t, editor, false, editorGrant).handler.requireTeamMembershipChange(ctx(t), teamID)
		require.NoError(t, err)
		assert.Equal(t, contractTarget, projectID)
	})

	t.Run("a team that holds a project is its admins' to change", func(t *testing.T) {
		t.Parallel()
		f := teamFixture(t, viewer, false, false, owningGrant)
		assertCoverRefused(t, f.handler.requireTeamCover(ctx(t), teamAccess, contractTarget, teamID), teamCodes.denied, domain.AuthzRefusalTeamAdminsOnly)
		_, err := f.handler.requireTeamMembershipChange(ctx(t), teamID)
		assertCoverRefused(t, err, teamCodes.denied, domain.AuthzRefusalTeamAdminsOnly)

		f = teamFixture(t, viewer, true, false, owningGrant)
		// A plain member holds nothing on the projects the team holds (ADR 099 §2).
		assertCoverRefused(t, f.handler.requireTeamCover(ctx(t), teamAccess, contractTarget, teamID), teamCodes.denied, domain.AuthzRefusalTeamAdminsOnly)

		f = teamFixture(t, viewer, false, true, owningGrant)
		require.NoError(t, f.handler.requireTeamCover(ctx(t), teamAccess, contractTarget, teamID),
			"holding the project confers nothing a team admin must cover")
	})

	t.Run("an active member holds what the team confers, unasked", func(t *testing.T) {
		t.Parallel()
		f := fixture(t, "", true, editorGrant)
		require.NoError(t, f.handler.requireTeamCover(ctx(t), teamAccess, contractTarget, teamID))
		assert.Empty(t, f.stmts.operators, "nor is the operator question asked")
	})

	t.Run("deactivating a team that owns a project is the service's to refuse", func(t *testing.T) {
		t.Parallel()
		f := fixture(t, "", false, editorGrant, owningGrant)
		require.NoError(t, f.handler.requireTeamDeactivation(ctx(t), contractTarget, teamID))
	})

	t.Run("deactivating a team that owns an account's lifecycle is an operator's", func(t *testing.T) {
		t.Parallel()
		f := newGateFixture(t, true)
		f.handler.platformProjectID = contractTarget
		mock := f.stmts.MockAllStatements.EXPECT()
		mock.ListActiveAuthzAssignmentsByPrincipal(gomock.Any(), domain.AuthzPrincipalTypeTeam, teamID).Return(nil, nil)
		mock.ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.User]{Items: []*domain.User{{ID: "user_owned"}}}, nil)
		assertCoverRefused(t, f.handler.requireTeamDeactivation(ctx(t), contractTarget, teamID), teamCodes.denied, domain.AuthzRefusalOperatorsOnly)
		require.Len(t, f.stmts.operators, 1, "the operator question is asked")
	})
}

// TestCoverWalkIsChunkedAndStopsEarly holds the cover check's bound (ADR 094
// §4): it asks at most ten of the target's projects a statement, asks the
// target only where the caller holds less than admin, and stops at the first
// project the caller does not cover.
func TestCoverWalkIsChunkedAndStopsEarly(t *testing.T) {
	t.Parallel()
	caller := ScopeContext{ProjectID: contractTarget, PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_caller", PlatformProjectID: contractTarget}
	var listed []*domain.Project
	for i := range 35 {
		listed = append(listed, &domain.Project{ID: fmt.Sprintf("proj_%02d", i)})
	}
	f := newGateFixture(t, true)
	f.handler.platformProjectID = contractTarget
	mock := f.stmts.MockAllStatements.EXPECT()
	mock.ListAuthorizedProjects(gomock.Any(), contractTarget, "user_target", gomock.Any()).
		Return(&database.ListResult[*domain.Project]{Items: listed}, nil)
	var asked [][]string
	var targetAsked int
	mock.CheckAuthzProjects(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, params domain.AuthzCheckParams, ids []string) ([]domain.AuthzCheckResult, error) {
			asked = append(asked, slices.Clone(ids))
			results := make([]domain.AuthzCheckResult, len(ids))
			for i, id := range ids {
				if params.PrincipalID == "user_target" {
					targetAsked++
					// The target holds viewer everywhere.
					results[i].Allowed = params.Relation == viewer
					continue
				}
				// The caller administers every project but proj_23.
				results[i].Allowed = id != "proj_23"
			}
			return results, nil
		}).AnyTimes()

	err := f.handler.requireUserCover(WithScopeContext(t.Context(), caller), userAccess, contractTarget, "user_target")
	assertCoverRefused(t, err, userCodes.denied, domain.AuthzRefusalTargetHoldsMore)
	for _, ids := range asked {
		assert.LessOrEqual(t, len(ids), coverChunk, "%v", ids)
		assert.NotContains(t, ids, "proj_30", "the walk stopped at the chunk the caller does not cover")
	}
	assert.Equal(t, 3, targetAsked, "the target is asked only about proj_23, the one project the caller holds less than admin on: at viewer, admin and editor")
}

// TestCoverBoundSaysHowToNameAnOperator holds the bound's refusal where the
// deployment names no operator: only an operator acts on a target beyond the
// bound, so the refusal says how to name one, the configuration's to do.
func TestCoverBoundSaysHowToNameAnOperator(t *testing.T) {
	t.Parallel()
	var held heldRoles
	for i := range coverLimit + 1 {
		held.hold(fmt.Sprintf("proj_%03d", i), viewer)
	}
	for named, says := range map[bool]bool{true: false, false: true} {
		f := newGateFixture(t, true)
		f.handler.WithPlatformOperatorsNamed(named)
		err := f.handler.requireCovers(t.Context(), nil, nil, ScopeContext{}, teamAccess, held)
		assertCoverRefused(t, err, teamCodes.denied, domain.AuthzRefusalOperatorsOnly)
		var de domain.Error
		require.True(t, errors.As(err, &de))
		assert.Equal(t, says, strings.Contains(de.Message, "platform.operators"), "operators named: %v", named)
	}
}
