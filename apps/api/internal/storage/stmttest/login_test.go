//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func ensureLoginProject(t *testing.T, stmts service.AllStatements) string {
	t.Helper()
	projectID := "proj-login-" + uniqueSuffix(t)
	require.NoError(t, stmts.CreateProject(t.Context(), newTestProject(projectID)))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), projectID) })
	return projectID
}

func sampleLoginBody(flowRevision string) domain.LoginBody {
	return domain.LoginBody{
		Targets:     domain.LoginTargets{Primary: true},
		Flows:       []domain.LoginFlow{{Name: "login", RevisionID: flowRevision}},
		Connections: []string{"google"},
		Policies: []domain.LoginPolicy{{
			Operation: "auth.factor.password.set",
			Config:    json.RawMessage(`{"min_length":12}`),
		}},
	}
}

func TestLoginStatements_CreateReviseAndRead(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureLoginProject(t, d.stmts)

		login := &domain.Login{ProjectID: projectID, Slug: "web", Body: sampleLoginBody("fd_1")}
		require.NoError(t, d.stmts.CreateLogin(ctx, login))
		require.NotEmpty(t, login.ID)
		require.NotEmpty(t, login.RevisionID)
		first := login.RevisionID

		got, err := d.stmts.GetLogin(ctx, projectID, "web")
		require.NoError(t, err)
		assert.Equal(t, login.ID, got.ID)
		assert.Equal(t, first, got.RevisionID)
		assert.Equal(t, sampleLoginBody("fd_1").Flows, got.Body.Flows)
		assert.JSONEq(t, `{"min_length":12}`, string(got.Body.Policies[0].Config))

		require.NoError(t, d.stmts.LockLogin(ctx, projectID, login.ID))
		revised := &domain.Login{ProjectID: projectID, ID: login.ID, Slug: "web", Body: sampleLoginBody("fd_2")}
		require.NoError(t, d.stmts.ReviseLogin(ctx, revised))
		require.NotEqual(t, first, revised.RevisionID)

		newest, err := d.stmts.GetLogin(ctx, projectID, "web")
		require.NoError(t, err)
		assert.Equal(t, revised.RevisionID, newest.RevisionID, "the newest revision is the login")
		assert.Equal(t, "fd_2", newest.Body.Flows[0].RevisionID)

		old, err := d.stmts.GetLoginRevision(ctx, projectID, first)
		require.NoError(t, err)
		assert.Equal(t, "fd_1", old.Body.Flows[0].RevisionID, "an older revision stays readable")

		revisions, err := d.stmts.ListLoginRevisions(ctx, projectID, login.ID, 10)
		require.NoError(t, err)
		require.Len(t, revisions, 2)
		assert.Equal(t, revised.RevisionID, revisions[0].RevisionID, "newest first")
		assert.Equal(t, first, revisions[1].RevisionID)

		limited, err := d.stmts.ListLoginRevisions(ctx, projectID, login.ID, 1)
		require.NoError(t, err)
		assert.Len(t, limited, 1)

		other := &domain.Login{ProjectID: projectID, Slug: "app", Body: sampleLoginBody("fd_3")}
		require.NoError(t, d.stmts.CreateLogin(ctx, other))
		logins, err := d.stmts.ListLogins(ctx, projectID)
		require.NoError(t, err)
		require.Len(t, logins, 2)
		assert.Equal(t, "app", logins[0].Slug, "ordered by slug")
		assert.Equal(t, revised.RevisionID, logins[1].RevisionID, "each at its newest revision")
	})
}

func TestLoginStatements_Refusals(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureLoginProject(t, d.stmts)

		require.NoError(t, d.stmts.CreateLogin(ctx, &domain.Login{ProjectID: projectID, Slug: "web", Body: sampleLoginBody("fd_1")}))
		err := d.stmts.CreateLogin(ctx, &domain.Login{ProjectID: projectID, Slug: "web", Body: sampleLoginBody("fd_1")})
		var unique *database.UniqueError
		assert.True(t, errors.As(err, &unique), "a slug is unique in its project: %v", err)

		_, err = d.stmts.GetLogin(ctx, projectID, "missing")
		var noRow *database.NoRowFoundError
		assert.True(t, errors.As(err, &noRow), "%v", err)
		_, err = d.stmts.GetLoginRevision(ctx, projectID, "lgnrev_missing")
		assert.True(t, errors.As(err, &noRow), "%v", err)

		err = d.stmts.ReviseLogin(ctx, &domain.Login{ProjectID: projectID, ID: "lgn_missing", Slug: "x", Body: sampleLoginBody("fd_1")})
		assert.True(t, errors.As(err, &noRow), "revising a login that does not exist: %v", err)

		empty, err := d.stmts.ListLogins(ctx, "proj-login-none-"+uniqueSuffix(t))
		require.NoError(t, err)
		assert.Empty(t, empty)
	})
}
