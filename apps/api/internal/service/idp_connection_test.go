package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const idpProjectID = "proj_idp"

func googleConnection(issuer, displayName string) []byte {
	return []byte(`{"slug":"google","protocol":"oidc","display_name":"` + displayName + `",` +
		`"oidc":{"issuer":"` + issuer + `","client_id":"id","client_secret":"${{ GOOGLE_SECRET }}","scopes":["openid"]}}`)
}

// withTemplate adds "template":"google" to a connection document.
func withTemplate(document []byte) []byte {
	return append([]byte(`{"template":"google",`), document[1:]...)
}

// idpConnectionFixture splits reads from writes: the service reads through the
// pool and writes through the transaction, so an expectation set on the wrong
// mock fails the test. That is how these tests prove the write and its event
// share one transaction.
type idpConnectionFixture struct {
	svc    service.IDPConnectionService
	pool   *servicemocks.MockAllStatements
	tx     *servicemocks.MockAllStatements
	events *[]*domain.Event
}

func newIDPConnectionFixture(t *testing.T) idpConnectionFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	poolStmts := servicemocks.NewMockAllStatements(ctrl)
	txStmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(poolStmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(txStmts).AnyTimes()

	events := new([]*domain.Event)
	txStmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			*events = append(*events, ev)
			return nil
		},
	).AnyTimes()

	validator, err := domain.NewSchemaValidator("https://example.com/api/schemas")
	require.NoError(t, err)
	return idpConnectionFixture{
		svc:    service.NewIDPConnectionService(service.NewPool(pool), validator),
		pool:   poolStmts,
		tx:     txStmts,
		events: events,
	}
}

// expectLockedRead expects revise to lock the connection row before it reads
// the newest revision inside the transaction, and serves current from that read.
func (f idpConnectionFixture) expectLockedRead(current *domain.IDPConnection) {
	gomock.InOrder(
		f.tx.EXPECT().LockIDPConnection(gomock.Any(), current.ProjectID, current.ID).Return(nil),
		f.tx.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(current, nil),
	)
}

func storedGoogleConnection() *domain.IDPConnection {
	return &domain.IDPConnection{
		ProjectID:  idpProjectID,
		ID:         "idp_1",
		Slug:       "google",
		RevisionID: "idprev_1",
		Document:   googleConnection("https://accounts.google.com", "Google"),
		CreatedAt:  time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
	}
}

func TestIDPConnectionService_CreateOrRevise(t *testing.T) {
	t.Parallel()

	t.Run("a new slug creates the connection and emits the snapshot", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
		f.tx.EXPECT().CreateIDPConnection(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, c *domain.IDPConnection) error {
				assert.Equal(t, idpProjectID, c.ProjectID)
				assert.Equal(t, "google", c.Slug)
				c.ID, c.RevisionID = "idp_new", "idprev_new"
				return nil
			},
		)

		got, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, googleConnection("https://accounts.google.com", "Google"))
		require.NoError(t, err)
		assert.True(t, got.Created)
		assert.Equal(t, "idp_new", got.Connection.ID)

		require.Len(t, *f.events, 1)
		ev := (*f.events)[0]
		assert.Equal(t, domain.EventTypeIDPCreated, ev.EventType)
		assert.Equal(t, domain.EventCategoryAdmin, ev.Category)
		assert.Equal(t, "idp_connection", *ev.EntityType)
		assert.Equal(t, "idp_new", *ev.EntityID)
		assert.JSONEq(t,
			`{"slug":"google","protocol":"oidc","display_name":"Google","revision_id":"idprev_new"}`,
			string(ev.Payload), "the payload is the allowlist only: no document, no client_secret")
	})

	t.Run("an existing slug appends a revision and emits the delta", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		stored := storedGoogleConnection()
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(stored, nil)
		f.expectLockedRead(stored)
		f.tx.EXPECT().ReviseIDPConnection(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, c *domain.IDPConnection) error {
				assert.Equal(t, stored.ID, c.ID)
				assert.Equal(t, stored.CreatedAt, c.CreatedAt)
				c.RevisionID = "idprev_2"
				return nil
			},
		)

		got, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, googleConnection("https://accounts.google.com", "Sign in with Google"))
		require.NoError(t, err)
		assert.False(t, got.Created)
		assert.Equal(t, "idp_1", got.Connection.ID)
		assert.Equal(t, "idprev_2", got.Connection.RevisionID)

		require.Len(t, *f.events, 1)
		ev := (*f.events)[0]
		assert.Equal(t, domain.EventTypeIDPUpdated, ev.EventType)
		assert.Equal(t, "idp_1", *ev.EntityID)
		assert.JSONEq(t, `{"display_name":"Sign in with Google","revision_id":"idprev_2"}`, string(ev.Payload))
	})

	// The stored revision carries a template; the next one either drops it or
	// keeps it. display_name does not change in either case.
	for name, tc := range map[string]struct {
		next []byte
		want string
	}{
		"removing the template sends an empty template": {
			next: googleConnection("https://accounts.google.com", "Google"),
			want: `{"template":"","revision_id":"idprev_2"}`,
		},
		"an unchanged template stays out of the delta": {
			next: withTemplate(googleConnection("https://accounts.google.com", "Google")),
			want: `{"revision_id":"idprev_2"}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newIDPConnectionFixture(t)
			stored := storedGoogleConnection()
			stored.Document = withTemplate(stored.Document)
			f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(stored, nil)
			f.expectLockedRead(stored)
			f.tx.EXPECT().ReviseIDPConnection(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, c *domain.IDPConnection) error {
					c.RevisionID = "idprev_2"
					return nil
				},
			)

			_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, tc.next)
			require.NoError(t, err)
			require.Len(t, *f.events, 1)
			assert.JSONEq(t, tc.want, string((*f.events)[0].Payload))
		})
	}

	// A concurrent revise landed between the slug lookup and the transaction.
	// The delta must compare against the revision read inside the transaction.
	t.Run("the delta is computed against the in-transaction revision", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		stale := storedGoogleConnection()
		stale.Document = googleConnection("https://accounts.google.com", "A")
		current := storedGoogleConnection()
		current.Document = googleConnection("https://accounts.google.com", "B")
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(stale, nil)
		f.expectLockedRead(current)
		f.tx.EXPECT().ReviseIDPConnection(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, c *domain.IDPConnection) error {
				c.RevisionID = "idprev_3"
				return nil
			},
		)

		_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, googleConnection("https://accounts.google.com", "B"))
		require.NoError(t, err)
		require.Len(t, *f.events, 1)
		assert.JSONEq(t, `{"revision_id":"idprev_3"}`, string((*f.events)[0].Payload))
	})

	t.Run("losing the create race revises the connection that won", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		gomock.InOrder(
			f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil)),
			f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(storedGoogleConnection(), nil),
		)
		f.tx.EXPECT().CreateIDPConnection(gomock.Any(), gomock.Any()).
			Return(database.NewUniqueError("idp_connections", "idp_connections_slug", nil))
		f.tx.EXPECT().ReviseIDPConnection(gomock.Any(), gomock.Any()).Return(nil)
		f.expectLockedRead(storedGoogleConnection())

		got, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, googleConnection("https://accounts.google.com", "Google"))
		require.NoError(t, err)
		assert.False(t, got.Created)
		assert.Equal(t, "idp_1", got.Connection.ID)
	})

	t.Run("a revision on the same instant is a conflict", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(storedGoogleConnection(), nil)
		f.expectLockedRead(storedGoogleConnection())
		f.tx.EXPECT().ReviseIDPConnection(gomock.Any(), gomock.Any()).
			Return(database.NewUniqueError("idp_connection_revisions", "idp_connection_revisions_created_at", nil))

		_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, googleConnection("https://accounts.google.com", "Google"))
		assert.ErrorIs(t, err, domain.ErrIDPConnectionRevisionConflict())
	})

	t.Run("a project deleted before the create is not found", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
		f.tx.EXPECT().CreateIDPConnection(gomock.Any(), gomock.Any()).
			Return(database.NewForeignKeyError("idp_connections", "fk_idp_connections_project", nil))

		_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, googleConnection("https://accounts.google.com", "Google"))
		assert.ErrorIs(t, err, domain.ErrIDPConnectionNotFound())
		assert.Empty(t, *f.events)
	})

	t.Run("a connection gone before the lock is not found", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(storedGoogleConnection(), nil)
		f.tx.EXPECT().LockIDPConnection(gomock.Any(), idpProjectID, "idp_1").Return(database.NewNoRowFoundError(nil))

		_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, googleConnection("https://accounts.google.com", "Google"))
		assert.ErrorIs(t, err, domain.ErrIDPConnectionNotFound())
		assert.Empty(t, *f.events)
	})

	t.Run("changing identity fields is rejected with every field named", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(storedGoogleConnection(), nil)
		f.expectLockedRead(storedGoogleConnection())

		next := []byte(`{"slug":"google","protocol":"oidc","display_name":"Google","subject_claim":"oid",` +
			`"oidc":{"issuer":"https://login.example.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`)
		_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, next)
		require.ErrorIs(t, err, domain.ErrIDPConnectionFieldImmutable(nil))
		var domErr domain.Error
		require.ErrorAs(t, err, &domErr)
		assert.Equal(t, map[string][]string{"fields": {"subject_claim", "oidc.issuer"}}, domErr.Details)
		assert.Empty(t, *f.events)
	})

	t.Run("an invalid document stores nothing and names the property", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)

		// protocol oidc without its oidc block
		_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, []byte(`{"slug":"google","protocol":"oidc","display_name":"Google"}`))
		require.ErrorIs(t, err, domain.ErrRequestInvalid())
		var domErr domain.Error
		require.ErrorAs(t, err, &domErr)
		details, err := json.Marshal(domErr.Details)
		require.NoError(t, err)
		assert.Contains(t, string(details), "oidc")
	})

	t.Run("a pasted client secret never reaches the log", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)

		const secret = "s3cr3t-pasted-value"
		document := `{"slug":"google","protocol":"oidc","display_name":"Google",` +
			`"oidc":{"issuer":"https://accounts.google.com","client_id":"id","client_secret":"` + secret + `","scopes":["openid"]}}`
		_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, []byte(document))
		require.ErrorIs(t, err, domain.ErrRequestInvalid())
		var domErr domain.Error
		require.ErrorAs(t, err, &domErr)

		for _, logged := range []slog.Value{domErr.LogValue(), domErr.BriefLogValue()} {
			var out bytes.Buffer
			slog.New(slog.NewJSONHandler(&out, nil)).Info("api error", slog.Any("error", logged))
			assert.NotContains(t, out.String(), secret)
			assert.Contains(t, out.String(), "/properties/oidc/properties/client_secret")
		}
		assert.Empty(t, *f.events)
	})

	// The schema accepts each document below; the engine's parse refuses it,
	// before the slug lookup, so neither a new nor an existing slug is touched.
	const oidcBlock = `"issuer":"https://accounts.google.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]`
	for name, tc := range map[string]struct {
		document string
		wantErr  domain.Error
	}{
		"a partial endpoint block names the missing endpoints": {
			document: `{"slug":"google","protocol":"oidc","display_name":"Google","oidc":{` + oidcBlock + `,` +
				`"authorization_endpoint":"https://accounts.google.com/auth","token_endpoint":"https://oauth2.googleapis.com/token"}}`,
			wantErr: domain.ErrIDPEndpointsPartial([]string{"jwks_uri", "userinfo_endpoint"}),
		},
		"a userinfo endpoint alone under id_token_mapping is partial": {
			document: `{"slug":"google","protocol":"oidc","display_name":"Google","oidc":{` + oidcBlock + `,` +
				`"id_token_mapping":true,"userinfo_endpoint":"https://openidconnect.googleapis.com/v1/userinfo"}}`,
			wantErr: domain.ErrIDPEndpointsPartial([]string{"authorization_endpoint", "jwks_uri", "token_endpoint"}),
		},
	} {
		t.Run(name+" and stores nothing", func(t *testing.T) {
			t.Parallel()
			f := newIDPConnectionFixture(t)

			_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, []byte(tc.document))
			var domErr domain.Error
			require.ErrorAs(t, err, &domErr)
			assert.Equal(t, tc.wantErr.Code, domErr.Code)
			assert.Equal(t, tc.wantErr.Details, domErr.Details)
			assert.Empty(t, *f.events)
		})
	}

	// OAuth 2.0 is gone from the schema, and with it the strategy pointer
	// that only an oauth2 block could resolve.
	for name, document := range map[string]string{
		"an oauth2 connection": `{"slug":"github","protocol":"oauth2","display_name":"GitHub","subject_claim":"id",` +
			`"oauth2":{"authorization_endpoint":"https://github.com/login/oauth/authorize",` +
			`"token_endpoint":"https://github.com/login/oauth/access_token","userinfo_endpoint":"https://api.github.com/user",` +
			`"client_id":"id","client_secret":"${{ S }}"}}`,
		"a strategy pointer": `{"slug":"google","protocol":"oidc","display_name":"Google",` +
			`"verified_claims":{"email":"$supplementary_fetch"},"oidc":{` + oidcBlock + `}}`,
	} {
		t.Run(name+" is an invalid document", func(t *testing.T) {
			t.Parallel()
			f := newIDPConnectionFixture(t)

			_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, []byte(document))
			require.ErrorIs(t, err, domain.ErrRequestInvalid())
			assert.Empty(t, *f.events)
		})
	}

	t.Run("an oidc block that names every endpoint is accepted", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
		f.tx.EXPECT().CreateIDPConnection(gomock.Any(), gomock.Any()).Return(nil)

		document := []byte(`{"slug":"corp","protocol":"oidc","display_name":"Corp",` +
			`"oidc":{"issuer":"https://sso.example.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"],` +
			`"authorization_endpoint":"https://sso.example.com/authorize","token_endpoint":"https://sso.example.com/token",` +
			`"jwks_uri":"https://sso.example.com/keys","userinfo_endpoint":"https://sso.example.com/userinfo"}}`)
		got, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, document)
		require.NoError(t, err)
		assert.True(t, got.Created)
	})
}

// assertionConnection is an identity assertion connection that maps its
// issuer's people into teams.
func assertionConnection(teams ...string) []byte {
	mapped := make([]string, len(teams))
	for i, team := range teams {
		mapped[i] = `{"team":"` + team + `"}`
	}
	return []byte(`{"slug":"claude","protocol":"identity_assertion","display_name":"Claude",` +
		`"identity_assertion":{"issuer":"https://assertions.example/issuers/org-1"},"teams":[` + strings.Join(mapped, ",") + `]}`)
}

// An identity assertion connection is the platform project's alone, and maps
// only into active teams of its project (ADR 082, amendment of 2026-12-04).
func TestIDPConnectionService_IdentityAssertion(t *testing.T) {
	t.Parallel()
	team := func(id string) any {
		return database.And(
			database.Equal(database.Col(domain.TeamFieldProjectID), domain.PlatformProjectID),
			database.Equal(database.Col(domain.TeamFieldID), id),
		)
	}
	code := func(t *testing.T, err error) string {
		t.Helper()
		refused, ok := errors.AsType[domain.Error](err)
		require.True(t, ok, "%v", err)
		return refused.Code
	}

	t.Run("is created on the platform project for its active teams", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		for _, id := range []string{"team_staff", "team_support"} {
			f.pool.EXPECT().GetTeam(gomock.Any(), team(id)).
				Return(&domain.Team{ProjectID: domain.PlatformProjectID, ID: id, Status: domain.TeamStatusActive}, nil)
		}
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
		f.tx.EXPECT().CreateIDPConnection(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, c *domain.IDPConnection) error {
				c.ID, c.RevisionID = "idp_new", "idprev_new"
				return nil
			},
		)

		got, err := f.svc.CreateOrRevise(t.Context(), domain.PlatformProjectID, assertionConnection("team_staff", "team_support"))
		require.NoError(t, err)
		assert.True(t, got.Created)
		require.Len(t, *f.events, 1)
		assert.JSONEq(t,
			`{"slug":"claude","protocol":"identity_assertion","display_name":"Claude","revision_id":"idprev_new"}`,
			string((*f.events)[0].Payload))
	})

	t.Run("is refused on any other project", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		_, err := f.svc.CreateOrRevise(t.Context(), idpProjectID, assertionConnection("team_staff"))
		assert.Equal(t, domain.ErrIDPProtocolUnavailable("").Code, code(t, err))
	})

	t.Run("is refused for a team the project does not have", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetTeam(gomock.Any(), team("team_staff")).Return(nil, database.NewNoRowFoundError(nil))
		_, err := f.svc.CreateOrRevise(t.Context(), domain.PlatformProjectID, assertionConnection("team_staff"))
		assert.Equal(t, domain.ErrIDPTeamNotFound("").Code, code(t, err))
	})

	t.Run("is refused for a team that is not active", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetTeam(gomock.Any(), team("team_staff")).
			Return(&domain.Team{ProjectID: domain.PlatformProjectID, ID: "team_staff", Status: domain.TeamStatusDeactivated}, nil)
		_, err := f.svc.CreateOrRevise(t.Context(), domain.PlatformProjectID, assertionConnection("team_staff"))
		assert.Equal(t, domain.ErrIDPTeamNotFound("").Code, code(t, err))
	})

	t.Run("is refused with a mapping the schema or the engine does not take", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		_, err := f.svc.CreateOrRevise(t.Context(), domain.PlatformProjectID, assertionConnection())
		assert.Equal(t, domain.ErrRequestInvalid().Code, code(t, err), "the schema asks for one team at least")
		_, err = f.svc.CreateOrRevise(t.Context(), domain.PlatformProjectID, assertionConnection("team_staff", "team_staff"))
		assert.Equal(t, domain.ErrIDPTeamsInvalid().Code, code(t, err))
	})

	t.Run("its teams are refused on a sign-in connection", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		document := googleConnection("https://accounts.google.com", "Google")
		document = append(document[:len(document)-1], []byte(`,"teams":[{"team":"team_staff"}]}`)...)
		_, err := f.svc.CreateOrRevise(t.Context(), domain.PlatformProjectID, document)
		assert.Equal(t, domain.ErrIDPFieldNotForProtocol("").Code, code(t, err))
	})
}

func TestIDPConnectionService_Reads(t *testing.T) {
	t.Parallel()

	t.Run("an unknown connection is not found", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))

		_, err := f.svc.Get(t.Context(), idpProjectID, "idp_missing")
		assert.ErrorIs(t, err, domain.ErrIDPConnectionNotFound())
	})

	t.Run("an unknown revision is not found", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnectionRevision(gomock.Any(), idpProjectID, "idprev_missing").Return(nil, database.NewNoRowFoundError(nil))

		_, err := f.svc.GetRevision(t.Context(), idpProjectID, "idprev_missing")
		assert.ErrorIs(t, err, domain.ErrIDPConnectionNotFound())
	})

	// The revisions statement answers an unknown connection with an empty page,
	// so the service has to look the connection up first to answer 404.
	t.Run("the revisions of an unknown connection are not found", func(t *testing.T) {
		t.Parallel()
		f := newIDPConnectionFixture(t)
		f.pool.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))

		_, err := f.svc.ListRevisions(t.Context(), service.ListIDPConnectionRevisionsInput{ProjectID: idpProjectID, ID: "idp_missing"})
		assert.ErrorIs(t, err, domain.ErrIDPConnectionNotFound())
	})
}

func TestIDPConnectionService_ListFilters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   service.ListIDPConnectionsInput
		wantErr error
	}{
		{
			name:  "slug equals and created_at range are accepted",
			input: service.ListIDPConnectionsInput{Filters: []service.Filter{{Field: "slug", Operation: "equals", Value: "google"}, {Field: "created_at", Operation: "greater_than", Value: "2026-01-01T00:00:00Z"}}, Sorting: &service.Sorting{Field: "slug", Direction: "desc"}},
		},
		{
			name:    "not_equals on slug is not implemented",
			input:   service.ListIDPConnectionsInput{Filters: []service.Filter{{Field: "slug", Operation: "not_equals", Value: "google"}}},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			name:    "a range on slug is invalid",
			input:   service.ListIDPConnectionsInput{Filters: []service.Filter{{Field: "slug", Operation: "less_than", Value: "google"}}},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name:    "an unknown sort field is invalid",
			input:   service.ListIDPConnectionsInput{Sorting: &service.Sorting{Field: "display_name", Direction: "asc"}},
			wantErr: domain.ErrRequestInvalid(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newIDPConnectionFixture(t)
			if tt.wantErr == nil {
				f.pool.EXPECT().ListIDPConnections(gomock.Any(), gomock.Any()).
					Return(&database.ListResult[*domain.IDPConnection]{}, nil)
			}
			tt.input.ProjectID = idpProjectID
			_, err := f.svc.List(t.Context(), tt.input)
			if tt.wantErr == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestResolveExistingIDP_HistoricalMatchReuses(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	svc := service.NewIDPConnectionServiceForTest(nil, nil)

	stale := &domain.IDPConnection{
		ProjectID:  idpProjectID,
		ID:         "idp_1",
		Slug:       "google",
		RevisionID: "idprev_1",
		Document:   googleConnection("https://accounts.google.com", "A"),
		CreatedAt:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	want := googleConnection("https://accounts.google.com", "B")
	matched := *stale
	matched.Document = want
	matched.RevisionID = "idprev_2"

	stmts.EXPECT().ListIDPConnectionRevisions(gomock.Any(), idpProjectID, "idp_1", gomock.Any()).
		Return(&database.ListResult[*domain.IDPConnection]{Items: []*domain.IDPConnection{&matched, stale}}, nil)

	got, err := service.ResolveExistingIDP(svc, t.Context(), stmts, stale, want)
	require.NoError(t, err)
	assert.Equal(t, "idprev_2", got.Connection.RevisionID)
}

func TestResolveExistingIDP_PostLockEqualitySkipsRevise(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	svc := service.NewIDPConnectionServiceForTest(nil, nil)

	stale := &domain.IDPConnection{
		ProjectID:  idpProjectID,
		ID:         "idp_1",
		Slug:       "google",
		RevisionID: "idprev_1",
		Document:   googleConnection("https://accounts.google.com", "A"),
	}
	want := googleConnection("https://accounts.google.com", "B")
	locked := *stale
	locked.Document = want
	locked.RevisionID = "idprev_2"

	stmts.EXPECT().ListIDPConnectionRevisions(gomock.Any(), idpProjectID, "idp_1", gomock.Any()).
		Return(&database.ListResult[*domain.IDPConnection]{Items: []*domain.IDPConnection{stale}}, nil)
	gomock.InOrder(
		stmts.EXPECT().LockIDPConnection(gomock.Any(), idpProjectID, "idp_1").Return(nil),
		stmts.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(&locked, nil),
	)

	got, err := service.ResolveExistingIDP(svc, t.Context(), stmts, stale, want)
	require.NoError(t, err)
	assert.Equal(t, "idprev_2", got.Connection.RevisionID)
}

func TestResolveOrCreate_SlugTakenReentersResolve(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	svc := service.NewIDPConnectionServiceForTest(nil, nil)

	doc := googleConnection("https://accounts.google.com", "Google")
	winner := &domain.IDPConnection{
		ProjectID:  idpProjectID,
		ID:         "idp_1",
		Slug:       "google",
		RevisionID: "idprev_1",
		Document:   doc,
	}

	gomock.InOrder(
		stmts.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil)),
		stmts.EXPECT().CreateIDPConnection(gomock.Any(), gomock.Any()).
			Return(database.NewUniqueError("idp_connections", "idp_connections_slug", nil)),
		stmts.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(winner, nil),
	)

	got, err := service.ResolveOrCreateIDP(svc, t.Context(), stmts, idpProjectID, "google", doc)
	require.NoError(t, err)
	assert.Equal(t, "idp_1", got.Connection.ID)
	assert.False(t, got.Created)
}
