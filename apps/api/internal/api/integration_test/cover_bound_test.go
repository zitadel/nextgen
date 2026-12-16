//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// seedListedProjects creates n bare projects, each deleted when the test
// ends and each in the registry of projects, and grants each holder its role on all of them: a user listed on that
// many projects, as a customer account owning many is.
func seedListedProjects(t *testing.T, n int, holders map[string]string) []string {
	t.Helper()
	stmts := harness.EnsureServiceDB(t).Statements()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = "proj-cover-" + strings.ToLower(helpers.RandString(16))
	}
	t.Cleanup(func() {
		for _, id := range ids {
			_, _ = stmts.DeleteProjectByID(context.Background(), id)
			_, _ = stmts.DeleteProjectRegistryEntry(context.Background(), id)
		}
	})
	// One writer: the Spanner emulator runs one transaction at a time.
	for _, id := range ids {
		project := &domain.Project{ID: id, Name: "cover " + id, Origins: []domain.Origin{}}
		require.NoError(t, stmts.CreateProject(t.Context(), project))
		// The platform lists a target's projects from its registry (ADR 102
		// §2), which the project service writes with each project.
		require.NoError(t, stmts.PutProjectRegistryEntry(t.Context(), &domain.ProjectRegistryEntry{
			ProjectID: id, CellID: domain.DefaultCellID, Name: project.Name,
			Origins: []domain.Origin{}, CreatedAt: project.CreatedAt, UpdatedAt: project.UpdatedAt,
		}))
		for userID, role := range holders {
			grant := &domain.AuthzAssignment{
				ProjectID: id, CatalogID: domain.SystemCatalogID,
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: userID,
				ObjectType: "project", Relation: role,
			}
			grant.ApplyScope(domain.NewProjectAssignmentScope())
			require.NoError(t, stmts.CreatePlatformGrant(t.Context(), grant))
		}
	}
	return ids
}

// TestCoverCheckIsBounded holds the cover check's cost (ADR 094 §4): it asks
// about ten projects a statement, stops at the first project the caller does
// not cover, never walks an operator's write, and refuses a target listed on
// more than 200 projects instead of reading them all. Each case logs how long
// the write took.
func TestCoverCheckIsBounded(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	adminID := platformUser(t)
	harness.SeedProjectAdmin(t, platform.ID, adminID)
	admin := platformSessionCookie(t, adminID)
	operatorID := platformUser(t)
	grantPlatformAdmin(t, operatorID)
	operator := platformSessionCookie(t, operatorID)

	// A dry run changes nothing and answers what the write would.
	reidentify := func(t *testing.T, caller *http.Cookie, userID string) (int, string) {
		t.Helper()
		start := time.Now()
		status, body := consoleCall(t, caller, http.MethodPatch, "/platform/users/"+userID,
			`{"dry_run":true,"attributes":{"email":"bounded-`+helpers.RandString(6)+`@example.com"}}`)
		t.Logf("answered %d in %v", status, time.Since(start))
		return status, body
	}

	// The cases run one after the other: each seeds hundreds of projects.
	t.Run("a target listed on 1,200 projects is refused without the walk", func(t *testing.T) {
		wide := platformUser(t)
		seedListedProjects(t, 1200, map[string]string{wide: domain.ProjectRoleViewer})

		status, body := reidentify(t, admin, wide)
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "user.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalPlatformAdminsOnly, reason, "beyond the limit only a platform admin acts")

		status, body = reidentify(t, operator, wide)
		assert.Equal(t, http.StatusOK, status, "an operator covers every target without the walk: %s", body)
	})

	t.Run("a target on 200 projects is walked to the end", func(t *testing.T) {
		// The deepest walk: the caller holds viewer where the target does, so
		// every chunk asks admin, then editor, then viewer.
		covered := platformUser(t)
		ids := seedListedProjects(t, 200, map[string]string{covered: domain.ProjectRoleViewer, adminID: domain.ProjectRoleViewer})
		status, body := reidentify(t, admin, covered)
		assert.Equal(t, http.StatusOK, status, body)

		// The same, with the one project the caller does not cover last.
		holdsMore := platformUser(t)
		for _, id := range ids[:len(ids)-1] {
			harness.SeedProjectViewer(t, id, holdsMore)
		}
		harness.SeedProjectEditor(t, ids[len(ids)-1], holdsMore)
		status, body = reidentify(t, admin, holdsMore)
		_, reason := coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason)
	})
}
