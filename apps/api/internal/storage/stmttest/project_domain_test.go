//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func createProjectDomain(t *testing.T, stmts service.AllStatements, projectID, hostname string) *domain.ProjectDomain {
	t.Helper()
	projectDomain := &domain.ProjectDomain{
		ProjectID:         projectID,
		Hostname:          hostname,
		VerificationToken: domain.NewDomainVerificationToken(),
	}
	require.NoError(t, stmts.CreateProjectDomain(t.Context(), projectDomain))
	return projectDomain
}

// uniqueHostname is a hostname no other test verifies: a verified one is
// unique in the whole database.
func uniqueHostname(t *testing.T) string {
	t.Helper()
	suffix := uniqueSuffix(t)
	return strings.ToLower(suffix[strings.LastIndex(suffix, "-")+1:]) + ".example.com"
}

func TestProjectDomainStatements_CreateGetDelete(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		created := createProjectDomain(t, d.stmts, projectID, uniqueHostname(t))
		assert.True(t, domain.PrefixProjectDomain.Matches(created.ID), "id %q is not dom_-prefixed", created.ID)
		assert.False(t, created.CreatedAt.IsZero())

		got, err := d.stmts.GetProjectDomain(t.Context(), projectID, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created.Hostname, got.Hostname)
		assert.Equal(t, created.VerificationToken, got.VerificationToken)
		assert.True(t, created.CreatedAt.Equal(got.CreatedAt))
		assert.Nil(t, got.VerifiedAt)

		err = d.stmts.CreateProjectDomain(t.Context(), &domain.ProjectDomain{
			ProjectID: projectID, Hostname: created.Hostname, VerificationToken: "other",
		})
		assertUnique(t, err, "a project has a hostname once")

		// A name the deployment gave has nothing to prove, and stays one.
		given := &domain.ProjectDomain{ProjectID: projectID, Hostname: uniqueHostname(t)}
		require.NoError(t, d.stmts.CreateProjectDomain(t.Context(), given))
		got, err = d.stmts.GetProjectDomain(t.Context(), projectID, given.ID)
		require.NoError(t, err)
		assert.True(t, got.Given())

		// Another project reaches none of it.
		other := ensureProject(t, d.stmts)
		_, err = d.stmts.GetProjectDomain(t.Context(), other, created.ID)
		assertNoRow(t, err)
		_, err = d.stmts.DeleteProjectDomain(t.Context(), other, created.ID)
		assertNoRow(t, err)
		_, _, err = d.stmts.VerifyProjectDomain(t.Context(), other, created.ID, time.Now())
		assertNoRow(t, err)

		removed, err := d.stmts.DeleteProjectDomain(t.Context(), projectID, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created.Hostname, removed.Hostname)
		_, err = d.stmts.DeleteProjectDomain(t.Context(), projectID, created.ID)
		assertNoRow(t, err)
	})
}

// Two projects may hold one hostname while it is pending, and one has it once
// verified, until that project removes it.
func TestProjectDomainStatements_VerifiedHostnameHasOneProject(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		hostname := uniqueHostname(t)
		firstProject, secondProject := ensureProject(t, d.stmts), ensureProject(t, d.stmts)
		first := createProjectDomain(t, d.stmts, firstProject, hostname)
		second := createProjectDomain(t, d.stmts, secondProject, hostname)
		now := time.Now().UTC().Truncate(time.Microsecond)

		_, err := d.stmts.GetVerifiedProjectDomain(t.Context(), hostname)
		assertNoRow(t, err)

		got, verified, err := d.stmts.VerifyProjectDomain(t.Context(), firstProject, first.ID, now)
		require.NoError(t, err)
		assert.True(t, verified)
		require.NotNil(t, got.VerifiedAt)
		assert.True(t, now.Equal(*got.VerifiedAt))

		got, verified, err = d.stmts.VerifyProjectDomain(t.Context(), firstProject, first.ID, now.Add(time.Hour))
		require.NoError(t, err)
		assert.False(t, verified, "it was verified before")
		assert.True(t, now.Equal(*got.VerifiedAt), "a second verification keeps the time of the first")

		_, _, err = d.stmts.VerifyProjectDomain(t.Context(), secondProject, second.ID, now)
		assertUnique(t, err, "a verified hostname has one project")

		serving, err := d.stmts.GetVerifiedProjectDomain(t.Context(), hostname)
		require.NoError(t, err)
		assert.Equal(t, got, serving, "the pending one of the other project does not serve it")

		_, err = d.stmts.DeleteProjectDomain(t.Context(), firstProject, first.ID)
		require.NoError(t, err)
		_, verified, err = d.stmts.VerifyProjectDomain(t.Context(), secondProject, second.ID, now)
		require.NoError(t, err)
		assert.True(t, verified, "a removed domain frees its hostname")

		// So does a deleted project, which keeps none of its domains.
		pending := createProjectDomain(t, d.stmts, secondProject, uniqueHostname(t))
		require.NoError(t, d.stmts.DeleteDomainsOfProject(t.Context(), secondProject))
		_, err = d.stmts.GetProjectDomain(t.Context(), secondProject, pending.ID)
		assertNoRow(t, err)
		third := createProjectDomain(t, d.stmts, firstProject, hostname)
		_, verified, err = d.stmts.VerifyProjectDomain(t.Context(), firstProject, third.ID, now)
		require.NoError(t, err)
		assert.True(t, verified)
	})
}

func assertUnique(t *testing.T, err error, message string) {
	t.Helper()
	_, ok := errors.AsType[*database.UniqueError](err)
	assert.True(t, ok, "%s: %v", message, err)
}

func assertNoRow(t *testing.T, err error) {
	t.Helper()
	_, ok := errors.AsType[*database.NoRowFoundError](err)
	assert.True(t, ok, "want no row: %v", err)
}
