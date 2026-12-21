//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
)

// ensurePlatformProjectRow gives the database the reserved platform project,
// removing it after the test when the test made it.
func ensurePlatformProjectRow(t *testing.T, stmts service.AllStatements) {
	t.Helper()
	_, err := stmts.GetProjectByID(t.Context(), domain.PlatformProjectID)
	if err == nil {
		return
	}
	require.ErrorIs(t, err, new(database.NoRowFoundError))
	require.NoError(t, stmts.CreateProject(t.Context(), newTestProject(domain.PlatformProjectID)))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), domain.PlatformProjectID) })
}

// TestCreateAuthzAssignment_RefusesAPlatformPrincipalOnAProject holds the
// storage half of ADR 103 §4: a role a user or team of the platform holds on
// a customer project is written only through the platform's access store
// (CreatePlatformGrant). CreateAuthzAssignment refuses it, so code a cell
// runs can not write one by going around service.PlatformAccess.
func TestCreateAuthzAssignment_RefusesAPlatformPrincipalOnAProject(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		ensurePlatformProjectRow(t, d.stmts)
		customer := ensureProject(t, d.stmts)

		platformUser := "user_plat_" + uniqueSuffix(t)
		require.NoError(t, d.stmts.UpsertResourceScope(t.Context(), domain.NewUserResourceScope(domain.PlatformProjectID, platformUser)))
		t.Cleanup(func() {
			_ = d.stmts.DeleteResourceScope(context.Background(), domain.ResourceKindUser, domain.PlatformProjectID, platformUser)
		})
		platformTeam := "team_plat_" + uniqueSuffix(t)
		require.NoError(t, d.stmts.UpsertResourceScope(t.Context(), domain.NewResourceScope(domain.ResourceKindTeam, domain.PlatformProjectID, platformTeam)))
		t.Cleanup(func() {
			_ = d.stmts.DeleteResourceScope(context.Background(), domain.ResourceKindTeam, domain.PlatformProjectID, platformTeam)
		})

		userRole := func(userID string) *domain.AuthzAssignment {
			return newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, userID, "project", "viewer", domain.NewProjectAssignmentScope())
		}

		t.Run("a platform user's role is refused", func(t *testing.T) {
			err := d.stmts.CreateAuthzAssignment(t.Context(), userRole(platformUser))
			require.Error(t, err)
			assert.True(t, errors.Is(err, authz.ErrPlatformGrantOutsidePlatformAccess), "got %v", err)
			_, err = d.stmts.GetActiveOwningTeamGrant(t.Context(), customer)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "nothing was written")
		})

		t.Run("a platform team's holding role is refused", func(t *testing.T) {
			err := d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, platformTeam))
			assert.True(t, errors.Is(err, authz.ErrPlatformGrantOutsidePlatformAccess), "got %v", err)
		})

		t.Run("the platform's access store writes both", func(t *testing.T) {
			require.NoError(t, d.stmts.CreatePlatformGrant(t.Context(), userRole(platformUser)))
			holding := domain.NewClaimTeamAssignment(customer, platformTeam)
			require.NoError(t, d.stmts.CreatePlatformGrant(t.Context(), holding))
			got, err := d.stmts.GetActiveOwningTeamGrant(t.Context(), customer)
			require.NoError(t, err)
			assert.Equal(t, platformTeam, got.PrincipalID)
			require.NoError(t, d.stmts.RevokePlatformGrant(t.Context(), customer, holding.ID))
		})

		t.Run("a project's own user is written as before", func(t *testing.T) {
			ownUser := "user_own_" + uniqueSuffix(t)
			require.NoError(t, d.stmts.UpsertResourceScope(t.Context(), domain.NewUserResourceScope(customer, ownUser)))
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), userRole(ownUser)))
		})
	})
}
