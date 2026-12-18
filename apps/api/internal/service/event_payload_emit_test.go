package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/api/middleware"
	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	domainmock "github.com/zitadel/nextgen/internal/domain/mock"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

func TestProjectCreate_EventPayloadIncludesOrigins(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	masterKey := cryptomock.NewMockCrypter(ctrl)
	keyService := servicemocks.NewMockKeyService(ctrl)
	keyService.EXPECT().GetMasterKeyCrypter(gomock.Any()).Return(masterKey, nil).AnyTimes()
	expectKeySavesThroughStatements(keyService)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return tx(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()

	var events []*domain.Event
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			events = append(events, ev)
			return nil
		},
	).AnyTimes()

	statements.EXPECT().CreateProject(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, p *domain.Project) error {
			p.ID = "proj_origins"
			return nil
		},
	)
	masterKey.EXPECT().Encrypt(gomock.Any())
	masterKey.EXPECT().Decrypt(gomock.Any()).Return("thiskeyis32byteslongforsurerealy", nil)
	statements.EXPECT().NewManagedID(string(domain.PrefixEncryptionKey)).Return("enc_key_minted", nil)
	statements.EXPECT().CreateEncryptionKey(gomock.Any(), gomock.Any()).Times(4)
	statements.EXPECT().CreateSigningKey(gomock.Any(), gomock.Any()).Times(1)
	statements.EXPECT().CreateAuthzAssignment(gomock.Any(), gomock.Any())
	statements.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any())
	statements.EXPECT().CreateFlowDefinition(gomock.Any(), gomock.Any())

	const baseURL = "https://example.com/api/schemas"
	schemaValidator, err := domain.NewSchemaValidator(baseURL)
	require.NoError(t, err)
	svc := service.NewProjectService(service.NewPool(pool), baseURL, schemaValidator, keyService, testHasherFactory(t), domain.DefaultSharedHosts)

	ctx := middleware.WithRequestIDContext(t.Context(), "req_create")
	got, err := svc.Create(ctx, "Acme", []domain.Origin{{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview}}, true)
	require.NoError(t, err)
	require.NotNil(t, got)

	require.NotEmpty(t, events, "expected Path B events from Create")
	for _, ev := range events {
		require.NotNil(t, ev.RequestID, "event %s missing request_id", ev.EventType)
		assert.Equal(t, "req_create", *ev.RequestID, "event %s", ev.EventType)
	}

	var created *domain.Event
	for _, ev := range events {
		if ev.EventType == domain.EventTypeProjectCreated {
			created = ev
			break
		}
	}
	require.NotNil(t, created, "expected project.created event")
	var payload domain.ProjectPayload
	require.NoError(t, json.Unmarshal(created.Payload, &payload))
	assert.Equal(t, "Acme", payload.Name)
	assert.Equal(t, []domain.Origin{{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview}}, payload.Origins)
}

func TestProjectUpdate_EventPayloadNameDelta(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	masterKey := cryptomock.NewMockCrypter(ctrl)
	keyService := servicemocks.NewMockKeyService(ctrl)
	keyService.EXPECT().GetMasterKeyCrypter(gomock.Any()).Return(masterKey, nil).AnyTimes()
	expectKeySavesThroughStatements(keyService)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return tx(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()

	var gotEvent *domain.Event
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			gotEvent = ev
			return nil
		},
	)
	statements.EXPECT().UpdateProject(gomock.Any(), gomock.Any()).Return(nil)
	statements.EXPECT().GetProject(gomock.Any(), "proj_1", service.ProjectQueryOptions{OwningTeam: true}).
		Return(&domain.Project{ID: "proj_1"}, nil)

	const baseURL = "https://example.com/api/schemas"
	schemaValidator, err := domain.NewSchemaValidator(baseURL)
	require.NoError(t, err)
	svc := service.NewProjectService(service.NewPool(pool), baseURL, schemaValidator, keyService, testHasherFactory(t), domain.DefaultSharedHosts)

	_, err = svc.Update(t.Context(), service.UpdateProjectRequest{ID: "proj_1", Name: new("renamed")})
	require.NoError(t, err)
	require.NotNil(t, gotEvent)
	assert.Equal(t, domain.EventTypeProjectUpdated, gotEvent.EventType)
	var payload domain.ProjectPayload
	require.NoError(t, json.Unmarshal(gotEvent.Payload, &payload))
	assert.Equal(t, "renamed", payload.Name)
	assert.Nil(t, payload.Origins)
	assert.Nil(t, payload.PasswordHashAlgorithm, "a rename says nothing about hashing")
}

// Changing how a project hashes passwords is a security decision, so the audit
// trail has to say which method it moved to -- and, when a project stops
// choosing, that it moved back to the deployment's.
func TestProjectUpdated_PayloadCarriesPasswordHashAlgorithm(t *testing.T) {
	t.Parallel()

	newService := func(t *testing.T, gotEvent **domain.Event) service.ProjectService {
		t.Helper()
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		keyService := servicemocks.NewMockKeyService(ctrl)
		statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
		statements := servicemocks.NewMockAllStatements(ctrl)
		pool.EXPECT().Statements().Return(statements).AnyTimes()
		pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
				return tx(ctx, statementer)
			},
		).AnyTimes()
		statementer.EXPECT().Statements().Return(statements).AnyTimes()
		statements.EXPECT().SetProjectPasswordHashPolicy(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		statements.EXPECT().GetProject(gomock.Any(), "proj_1", service.ProjectQueryOptions{OwningTeam: true}).
			Return(&domain.Project{ID: "proj_1", Name: "kept"}, nil)
		statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, ev *domain.Event) error {
				*gotEvent = ev
				return nil
			},
		)

		const baseURL = "https://example.com/api/schemas"
		schemaValidator, err := domain.NewSchemaValidator(baseURL)
		require.NoError(t, err)
		return service.NewProjectService(service.NewPool(pool), baseURL, schemaValidator, keyService, testHasherFactory(t), domain.DefaultSharedHosts)
	}

	payloadOf := func(t *testing.T, event *domain.Event) domain.ProjectPayload {
		t.Helper()
		require.NotNil(t, event)
		var payload domain.ProjectPayload
		require.NoError(t, json.Unmarshal(event.Payload, &payload))
		return payload
	}

	t.Run("names the method a project moved to", func(t *testing.T) {
		t.Parallel()

		var gotEvent *domain.Event
		svc := newService(t, &gotEvent)
		policy, err := domain.NewPasswordHashPolicy("bcrypt", map[string]any{"cost": 12})
		require.NoError(t, err)

		_, err = svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_1",
			PasswordHashPolicy: &policy,
		})
		require.NoError(t, err)

		payload := payloadOf(t, gotEvent)
		require.NotNil(t, payload.PasswordHashAlgorithm)
		assert.Equal(t, "bcrypt", *payload.PasswordHashAlgorithm)
		assert.Empty(t, payload.Name, "the delta carries only what the request named")
	})

	t.Run("records a project handing hashing back to the deployment", func(t *testing.T) {
		t.Parallel()

		var gotEvent *domain.Event
		svc := newService(t, &gotEvent)
		var cleared *domain.PasswordHashPolicy

		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_1",
			PasswordHashPolicy: &cleared,
		})
		require.NoError(t, err)

		payload := payloadOf(t, gotEvent)
		require.NotNil(t, payload.PasswordHashAlgorithm, "clearing is a change, not a silence")
		assert.Empty(t, *payload.PasswordHashAlgorithm)
	})
}

func TestProjectUpdated_PayloadCarriesInvitationLoginURL(t *testing.T) {
	t.Parallel()

	newService := func(t *testing.T, gotEvent **domain.Event, loginURL string) service.ProjectService {
		t.Helper()
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		keyService := servicemocks.NewMockKeyService(ctrl)
		statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
		statements := servicemocks.NewMockAllStatements(ctrl)
		pool.EXPECT().Statements().Return(statements).AnyTimes()
		pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
				return tx(ctx, statementer)
			},
		).AnyTimes()
		statementer.EXPECT().Statements().Return(statements).AnyTimes()
		if loginURL != "" {
			statements.EXPECT().GetProjectByID(gomock.Any(), "proj_1").Return(&domain.Project{
				ID: "proj_1",
				Origins: []domain.Origin{{
					Pattern: "https://app.example.com",
					Kind:    domain.OriginKindPrimary,
				}},
			}, nil)
		}
		statements.EXPECT().SetProjectInvitationLoginURL(gomock.Any(), "proj_1", loginURL).Return(nil)
		statements.EXPECT().GetProject(gomock.Any(), "proj_1", service.ProjectQueryOptions{OwningTeam: true}).
			Return(&domain.Project{ID: "proj_1", Name: "kept"}, nil)
		statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, ev *domain.Event) error {
				*gotEvent = ev
				return nil
			},
		)

		const baseURL = "https://example.com/api/schemas"
		schemaValidator, err := domain.NewSchemaValidator(baseURL)
		require.NoError(t, err)
		return service.NewProjectService(service.NewPool(pool), baseURL, schemaValidator, keyService, testHasherFactory(t), domain.DefaultSharedHosts)
	}

	payloadOf := func(t *testing.T, event *domain.Event) domain.ProjectPayload {
		t.Helper()
		require.NotNil(t, event)
		var payload domain.ProjectPayload
		require.NoError(t, json.Unmarshal(event.Payload, &payload))
		return payload
	}

	t.Run("records setting the login URL", func(t *testing.T) {
		t.Parallel()

		var gotEvent *domain.Event
		svc := newService(t, &gotEvent, "https://app.example.com/login")
		url := "https://app.example.com/login"

		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_1",
			InvitationLoginURL: &url,
		})
		require.NoError(t, err)

		payload := payloadOf(t, gotEvent)
		require.NotNil(t, payload.InvitationLoginURL)
		assert.Equal(t, url, *payload.InvitationLoginURL)
		assert.Empty(t, payload.Name, "the delta carries only what the request named")
	})

	t.Run("records clearing the login URL", func(t *testing.T) {
		t.Parallel()

		var gotEvent *domain.Event
		svc := newService(t, &gotEvent, "")
		cleared := ""

		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_1",
			InvitationLoginURL: &cleared,
		})
		require.NoError(t, err)

		payload := payloadOf(t, gotEvent)
		require.NotNil(t, payload.InvitationLoginURL, "clearing is a change, not a silence")
		assert.Empty(t, *payload.InvitationLoginURL)
	})
}

func TestAuthAttempt_CheckPayloadIncludesAttemptID(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	f := newPasskeyFixture(t)
	attempt, assertion := f.challengeAttempt(t, "ch-1")

	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool := servicemocks.NewMockPool(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()

	var gotEvent *domain.Event
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			gotEvent = ev
			return nil
		},
	)
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)
	stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), "proj", "att-1", gomock.Any(), "ch-1", gomock.Any()).Return(nil)
	expectListUserPasskeys(stmts, []*domain.UserPasskey{f.passkey})
	stmts.EXPECT().UpdateUserPasskey(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

	svc := service.NewAuthAttemptService(service.NewPool(pool), nil, nil, nil, nil, nil, nil, nil)
	_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
		ProjectID:   "proj",
		AttemptID:   "att-1",
		ChallengeID: "ch-1",
		Proof:       service.PasskeyProof{AssertionResponse: assertion},
	})
	require.NoError(t, err)
	require.NotNil(t, gotEvent)
	assert.Equal(t, domain.EventTypeAuthCheckSucceeded, gotEvent.EventType)
	var payload domain.AuthCheckPayload
	require.NoError(t, json.Unmarshal(gotEvent.Payload, &payload))
	assert.Equal(t, "ch-1", payload.CheckID)
	assert.Equal(t, "att-1", payload.AuthAttemptID)
}

func TestAuthAttempt_HandoffEmptyPayloadKeepsSessionColumn(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	sessionID := "sess_1"
	attempt := &domain.AuthAttempt{
		ProjectID:      "proj",
		ID:             "att-1",
		SessionID:      &sessionID,
		RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		Checks:         []domain.AuthCheck{&domain.AuthFactorPassword{}},
	}

	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool := servicemocks.NewMockPool(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()

	var gotEvent *domain.Event
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			gotEvent = ev
			return nil
		},
	)
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, nil)
	stmts.EXPECT().HandoffAuthAttempt(gomock.Any(), gomock.Any()).Return(nil)

	svc := service.NewAuthAttemptService(service.NewPool(pool), nil, nil, nil, nil, nil, nil, nil)
	_, err := svc.Handoff(t.Context(), service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})
	require.NoError(t, err)
	require.NotNil(t, gotEvent)
	assert.Equal(t, domain.EventTypeAuthAttemptHandedOff, gotEvent.EventType)
	assert.JSONEq(t, `{}`, string(gotEvent.Payload))
	require.NotNil(t, gotEvent.SessionID)
	assert.Equal(t, sessionID, *gotEvent.SessionID)
}

func TestCreateUserAction_EventPayloadAttributeKeys(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)

	schemaURL := "https://example.test/schema.json"
	schemaJSON := []byte(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id": "https://example.test/schema.json",
		"type": "object",
		"properties": {
			"email": {"type": "string", "format": "email", "x-unique": "project", "x-audit": true},
			"givenName": {"type": "string"}
		}
	}`)
	schemaStore.EXPECT().
		GetJSONSchemaByID(gomock.Any(), "proj_1", schemaURL).
		Return(&domain.JSONSchema{ProjectID: "proj_1", URL: schemaURL, Schema: schemaJSON}, nil)

	action := service.NewCreateUserAction(service.CreateUserInput{
		ProjectID: "proj_1",
		SchemaURL: schemaURL,
		Attributes: map[string]any{
			"email":     "alice@example.com",
			"givenName": "Alice",
		},
	}, schemaStore)
	require.NoError(t, action.Prepare(t.Context()))
	action.CreateUser.ID = "user_1"

	var gotEvent *domain.Event
	stmts.EXPECT().CreateUser(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, u *domain.CreateUser) error {
			u.ID = "user_1"
			return nil
		},
	)
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			gotEvent = ev
			return nil
		},
	)

	require.NoError(t, action.Apply(t.Context(), stmts))
	require.NotNil(t, gotEvent)
	assert.Equal(t, domain.EventTypeUserCreated, gotEvent.EventType)
	assert.Equal(t, "user_1", *gotEvent.EntityID)

	var payload domain.UserCreatedPayload
	require.NoError(t, json.Unmarshal(gotEvent.Payload, &payload))
	assert.Equal(t, schemaURL, payload.SchemaID)
	assert.Equal(t, []string{"email", "givenName"}, payload.AttributeKeys)
	require.NotNil(t, payload.Attributes)
	assert.Equal(t, "alice@example.com", payload.Attributes["email"])
	_, hasGiven := payload.Attributes["givenName"]
	assert.False(t, hasGiven, "non-x-audit values must be omitted")
	assert.NotContains(t, string(gotEvent.Payload), `"user_id"`)
}

// A user created into a team is a member of it from the start, and the
// membership is recorded after the user.
func TestCreateUserAction_RecordsTheTeamMembership(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)

	schemaURL := "https://example.test/schema.json"
	schemaStore.EXPECT().
		GetJSONSchemaByID(gomock.Any(), "proj_1", schemaURL).
		Return(&domain.JSONSchema{ProjectID: "proj_1", URL: schemaURL, Schema: []byte(`{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"type": "object",
			"properties": {"givenName": {"type": "string"}}
		}`)}, nil)
	action := service.NewCreateUserAction(service.CreateUserInput{
		ProjectID:  "proj_1",
		TeamID:     new("team_1"),
		SchemaURL:  schemaURL,
		Attributes: map[string]any{"givenName": "Alice"},
	}, schemaStore)
	require.NoError(t, action.Prepare(t.Context()))

	stmts.EXPECT().LockActiveTeam(gomock.Any(), "proj_1", "team_1").Return(nil)
	stmts.EXPECT().CreateUser(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, u *domain.CreateUser) error {
		u.ID = "user_1"
		return nil
	})
	var events []*domain.Event
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		events = append(events, ev)
		return nil
	}).Times(2)

	require.NoError(t, action.Apply(t.Context(), stmts))
	require.Len(t, events, 2)
	assert.Equal(t, domain.EventTypeUserCreated, events[0].EventType)
	joined := events[1]
	assert.Equal(t, domain.EventTypeTeamMembershipUpdated, joined.EventType)
	assert.Equal(t, "team_1", *joined.EntityID)
	assert.Equal(t, "user_1", *joined.UserID)
	assert.JSONEq(t, `{"user_id":"user_1","team_id":"team_1","status":"active"}`, string(joined.Payload))
}

func TestPatchUserAction_EventPayloadAttributeKeys(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	schemaURL := "https://example.test/schema.json"
	schemaJSON := []byte(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id": "https://example.test/schema.json",
		"type": "object",
		"properties": {
			"email": {"type": "string", "format": "email", "x-unique": "project", "x-audit": true},
			"givenName": {"type": "string"}
		}
	}`)
	stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&domain.User{
			ProjectID:  "proj_1",
			ID:         "user_1",
			SchemaURL:  schemaURL,
			Attributes: domain.Attributes{{Key: "givenName", Value: "Alice"}},
		}, nil)
	stmts.EXPECT().GetUserUniqueAttributeScopes(gomock.Any(), "proj_1", "user_1").
		Return(map[domain.AttributeKey]string{}, nil)
	schemaStore.EXPECT().
		GetJSONSchemaByID(gomock.Any(), "proj_1", schemaURL).
		Return(&domain.JSONSchema{ProjectID: "proj_1", URL: schemaURL, Schema: schemaJSON}, nil)

	action := service.NewPatchUserAction(service.PatchUserInput{
		ProjectID: "proj_1",
		UserID:    "user_1",
		Attributes: map[string]any{
			"email":     "alice@example.com",
			"givenName": "Alice",
		},
	}, service.NewPool(pool), schemaStore)
	require.NoError(t, action.Prepare(t.Context()))

	var gotEvent *domain.Event
	stmts.EXPECT().PatchUser(gomock.Any(), gomock.Any()).Return(nil)
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			gotEvent = ev
			return nil
		},
	)

	require.NoError(t, action.Apply(t.Context(), stmts))
	require.NotNil(t, gotEvent)
	assert.Equal(t, domain.EventTypeUserUpdated, gotEvent.EventType)
	assert.Equal(t, "user_1", *gotEvent.EntityID)

	var payload domain.UserUpdatedPayload
	require.NoError(t, json.Unmarshal(gotEvent.Payload, &payload))
	assert.Empty(t, payload.SchemaID, "the user stayed on their schema")
	assert.Equal(t, []string{"email", "givenName"}, payload.AttributeKeys)
	require.NotNil(t, payload.Attributes)
	assert.Equal(t, "alice@example.com", payload.Attributes["email"])
	_, hasGiven := payload.Attributes["givenName"]
	assert.False(t, hasGiven, "non-x-audit values must be omitted")
	assert.NotContains(t, string(gotEvent.Payload), `"user_id"`)
}

func TestSetPasswordAction_UsesPasswordRowID(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	hasher := cryptomock.NewMockPasswordHasher(ctrl)
	hasher.EXPECT().Hash(gomock.Any(), "s3cret").Return("hash", nil)

	action := service.NewSetUserPasswordAction(service.SetPasswordInput{
		ProjectID: "proj_1",
		UserID:    "user_1",
		Password:  "s3cret",
	}, service.FixedProjectHasherResolver{Hasher: hasher}, noPolicyGate(t))
	require.NoError(t, action.Prepare(t.Context()))

	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, pw *domain.SetUserPassword) error {
			pw.ID = "upw_minted01"
			return nil
		},
	)
	var gotEvent *domain.Event
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			gotEvent = ev
			return nil
		},
	)

	require.NoError(t, action.Apply(t.Context(), stmts))
	require.NotNil(t, gotEvent)
	assert.Equal(t, domain.EventTypeAuthFactorPasswordSet, gotEvent.EventType)
	require.NotNil(t, gotEvent.EntityID)
	assert.Equal(t, "upw_minted01", *gotEvent.EntityID)
	var payload domain.AuthFactorPayload
	require.NoError(t, json.Unmarshal(gotEvent.Payload, &payload))
	assert.Equal(t, "user_1", payload.UserID)
	assert.Equal(t, "upw_minted01", payload.FactorID)
}

// A password set ends the person's personal access tokens in its own
// transaction and says how many in one auth.token.revoked (ADR 095 §3), in
// the project whose people hold them and nowhere else. A user being created
// holds none, so their first password asks nothing.
func TestSetPasswordAction_EndsPersonalAccessTokens(t *testing.T) {
	t.Parallel()
	const tokenProject = "proj_platform"
	prepared := func(t *testing.T, ctrl *gomock.Controller, input service.SetPasswordInput) *service.SetPasswordUserAction {
		t.Helper()
		hasher := cryptomock.NewMockPasswordHasher(ctrl)
		hasher.EXPECT().Hash(gomock.Any(), input.Password).Return("hash", nil)
		action := service.NewSetUserPasswordAction(input, service.FixedProjectHasherResolver{Hasher: hasher}, noPolicyGate(t))
		action.EndPersonalAccessTokensIn(tokenProject)
		require.NoError(t, action.Prepare(t.Context()))
		return action
	}
	recorded := func(stmts *servicemocks.MockAllStatements, times int) *[]*domain.Event {
		events := &[]*domain.Event{}
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			*events = append(*events, ev)
			return nil
		}).Times(times)
		return events
	}

	t.Run("it records how many ended, before the password set", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		action := prepared(t, ctrl, service.SetPasswordInput{ProjectID: tokenProject, UserID: "user_1", Password: "s3cret"})
		stmts := servicemocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).Return(nil)
		stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), tokenProject, "user_1", gomock.Any()).Return(int64(3), nil)
		events := recorded(stmts, 2)

		require.NoError(t, action.Apply(t.Context(), stmts))
		require.Len(t, *events, 2)
		revoked := (*events)[0]
		assert.Equal(t, domain.EventTypeAuthTokenRevoked, revoked.EventType)
		require.NotNil(t, revoked.UserID)
		assert.Equal(t, "user_1", *revoked.UserID)
		assert.Nil(t, revoked.EntityID, "one event stands for all of them")
		assert.JSONEq(t, `{"reason":"password_set","type":"personal_access_token","count":3}`, string(revoked.Payload))
		assert.Equal(t, domain.EventTypeAuthFactorPasswordSet, (*events)[1].EventType)
	})

	t.Run("ending none records only the password set", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		action := prepared(t, ctrl, service.SetPasswordInput{ProjectID: tokenProject, UserID: "user_1", Password: "s3cret"})
		stmts := servicemocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).Return(nil)
		stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), tokenProject, "user_1", gomock.Any()).Return(int64(0), nil)
		events := recorded(stmts, 1)

		require.NoError(t, action.Apply(t.Context(), stmts))
		assert.Equal(t, domain.EventTypeAuthFactorPasswordSet, (*events)[0].EventType)
	})

	t.Run("a failure to end them fails the password set", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		action := prepared(t, ctrl, service.SetPasswordInput{ProjectID: tokenProject, UserID: "user_1", Password: "s3cret"})
		stmts := servicemocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).Return(nil)
		stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), tokenProject, "user_1", gomock.Any()).Return(int64(0), errors.New("database is gone"))

		err := action.Apply(t.Context(), stmts)
		require.Error(t, err)
		assert.True(t, domain.IsServerFault(err), "the transaction rolls back: no new password with the old tokens")
	})

	t.Run("a failure to record that they ended fails the password set", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		action := prepared(t, ctrl, service.SetPasswordInput{ProjectID: tokenProject, UserID: "user_1", Password: "s3cret"})
		stmts := servicemocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).Return(nil)
		stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), tokenProject, "user_1", gomock.Any()).Return(int64(2), nil)
		// The revoke event is the first and only insert: the password set's
		// own event is never reached.
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(errors.New("events are gone"))

		require.Error(t, action.Apply(t.Context(), stmts), "tokens never end without the event that says so")
	})

	t.Run("a new user's first password ends nothing", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		action := prepared(t, ctrl, service.SetPasswordInput{ProjectID: tokenProject, UserID: "user_1", Password: "s3cret", NewUser: true})
		stmts := servicemocks.NewMockAllStatements(ctrl) // no EXPECT for the delete: it must not run
		stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).Return(nil)
		events := recorded(stmts, 1)

		require.NoError(t, action.Apply(t.Context(), stmts))
		assert.Equal(t, domain.EventTypeAuthFactorPasswordSet, (*events)[0].EventType)
	})

	t.Run("a password set in any other project runs no delete", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		action := prepared(t, ctrl, service.SetPasswordInput{ProjectID: "proj_customer", UserID: "user_1", Password: "s3cret"})
		stmts := servicemocks.NewMockAllStatements(ctrl) // no EXPECT for the delete: it must not run
		stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).Return(nil)
		recorded(stmts, 1)

		require.NoError(t, action.Apply(t.Context(), stmts))
	})
}

func TestBrandingCreate_EventPayloadURLs(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()

	var gotEvent *domain.Event
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			gotEvent = ev
			return nil
		},
	)
	statements.EXPECT().CreateBranding(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, b *domain.Branding) error {
			b.ID = "brnd_1"
			return nil
		},
	)

	svc := service.NewBrandingService(service.NewPool(pool))
	_, err := svc.Create(t.Context(), service.CreateBrandingInput{
		ProjectID:      "proj_1",
		Layout:         domain.BrandingLayoutSplit,
		LiquidTemplate: "<div>{% mandatory_gates %}</div>",
		LogoURL:        "https://cdn.example.com/logo.svg",
		HeroURL:        "https://cdn.example.com/hero.png",
		Typography: domain.BrandingTypography{
			FontFamily: "Inter, sans-serif",
			FontURL:    "https://fonts.example.com/css2",
		},
	})
	require.NoError(t, err)
	require.NotNil(t, gotEvent)
	var payload domain.BrandingPayload
	require.NoError(t, json.Unmarshal(gotEvent.Payload, &payload))
	assert.Equal(t, domain.BrandingLayoutSplit, payload.Layout)
	assert.Equal(t, "https://cdn.example.com/logo.svg", payload.LogoURL)
	assert.Equal(t, "https://cdn.example.com/hero.png", payload.HeroURL)
	assert.Equal(t, "https://fonts.example.com/css2", payload.FontURL)
	assert.NotContains(t, string(gotEvent.Payload), "liquid")
}

// The seeded default human user schema declares its kind, so the audit event
// records it rather than an empty payload.
func TestProjectCreate_SchemaCreatedPayloadCarriesKind(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	masterKey := cryptomock.NewMockCrypter(ctrl)
	keyService := servicemocks.NewMockKeyService(ctrl)
	keyService.EXPECT().GetMasterKeyCrypter(gomock.Any()).Return(masterKey, nil).AnyTimes()
	expectKeySavesThroughStatements(keyService)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return tx(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()

	var events []*domain.Event
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			events = append(events, ev)
			return nil
		},
	).AnyTimes()

	statements.EXPECT().CreateProject(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, p *domain.Project) error {
			p.ID = "proj_schema_kind"
			return nil
		},
	)
	masterKey.EXPECT().Encrypt(gomock.Any())
	masterKey.EXPECT().Decrypt(gomock.Any()).Return("thiskeyis32byteslongforsurerealy", nil)
	statements.EXPECT().NewManagedID(string(domain.PrefixEncryptionKey)).Return("enc_key_minted", nil)
	statements.EXPECT().CreateEncryptionKey(gomock.Any(), gomock.Any()).Times(4)
	statements.EXPECT().CreateSigningKey(gomock.Any(), gomock.Any()).Times(1)
	statements.EXPECT().CreateAuthzAssignment(gomock.Any(), gomock.Any())
	statements.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any())
	statements.EXPECT().CreateFlowDefinition(gomock.Any(), gomock.Any())

	const baseURL = "https://example.com/api/schemas"
	schemaValidator, err := domain.NewSchemaValidator(baseURL)
	require.NoError(t, err)
	svc := service.NewProjectService(service.NewPool(pool), baseURL, schemaValidator, keyService, testHasherFactory(t), domain.DefaultSharedHosts)

	_, err = svc.Create(middleware.WithRequestIDContext(t.Context(), "req_kind"), "Acme", nil, true)
	require.NoError(t, err)

	var created *domain.Event
	for _, ev := range events {
		if ev.EventType == domain.EventTypeSchemaCreated {
			created = ev
			break
		}
	}
	require.NotNil(t, created, "expected schema.created event")

	var payload domain.SchemaCreatedPayload
	require.NoError(t, json.Unmarshal(created.Payload, &payload))
	assert.Equal(t, domain.JSONSchemaKindUserSchema.String(), payload.Kind)
	assert.Equal(t, "human-user", payload.ObjectType)
}
