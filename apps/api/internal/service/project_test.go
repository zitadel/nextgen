package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/crypto"
	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func createMockedProjectService(t *testing.T) (svc service.ProjectService,
	mock *gomock.Controller,
	db *service.DB,
	serverURL string,
	schemaValidator *domain.SchemaValidator,
	masterKey *cryptomock.MockCrypter,
	pool *servicemocks.MockPool,
	transaction *servicemocks.MockTransactioner[service.AllStatements],
	statementer *servicemocks.MockStatementer[service.AllStatements],
	statements *servicemocks.MockAllStatements,
) {
	t.Helper()

	mock = gomock.NewController(t)

	pool = servicemocks.NewMockPool(mock)
	masterKey = cryptomock.NewMockCrypter(mock)

	keyService := servicemocks.NewMockKeyService(mock)
	keyService.EXPECT().GetMasterKeyCrypter(gomock.Any()).Return(masterKey, nil).AnyTimes()
	expectKeySavesThroughStatements(keyService)

	transaction = servicemocks.NewMockTransactioner[service.AllStatements](mock)
	statementer = servicemocks.NewMockStatementer[service.AllStatements](mock)
	statements = servicemocks.NewMockAllStatements(mock)

	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().
		Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return tx(ctx, statementer)
		}).
		AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

	const baseURL = "https://example.com/api/schemas"

	db = service.NewPool(pool)
	schemaValidator, err := domain.NewSchemaValidator(baseURL)
	require.NoError(t, err)

	svc = service.NewProjectService(
		db,
		baseURL,
		schemaValidator,
		keyService,
		testHasherFactory(t),
		domain.DefaultSharedHosts,
	)

	return
}

// expectKeySavesThroughStatements makes the mocked key service do what the real
// one does: write through the statements it is handed rather than opening a
// transaction of its own. That keeps the CreateEncryptionKey/CreateSigningKey
// expectations on the statements mock meaningful -- they are what proves the
// key rows go in on the caller's transaction, beside the project row they
// reference.
func expectKeySavesThroughStatements(keyService *servicemocks.MockKeyService) {
	keyService.EXPECT().
		SaveEncryptionKey(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, stmts service.AllStatements, key *domain.EncryptionKey) error {
			return stmts.CreateEncryptionKey(ctx, key)
		}).
		AnyTimes()
	keyService.EXPECT().
		SaveSigningKey(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, stmts service.AllStatements, key *domain.SigningKey) error {
			return stmts.CreateSigningKey(ctx, key)
		}).
		AnyTimes()
}

func TestProjectService_Create(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		projectName     string
		origins         []domain.Origin
		seedDefaults    bool
		linkTarget      *string
		setupMocks      func(masterKey *cryptomock.MockCrypter, statements *servicemocks.MockAllStatements)
		wantErr         error
		expectedOrigins []domain.Origin
		// expectedLinkTarget is the link target on the project that was stored.
		expectedLinkTarget *domain.LinkTarget
	}{
		{
			name:         "ok — no preview origins",
			projectName:  "test",
			origins:      nil,
			seedDefaults: true,
			setupMocks: func(masterKey *cryptomock.MockCrypter, statements *servicemocks.MockAllStatements) {
				statements.EXPECT().CreateProject(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, p *domain.Project) error {
						p.ID = "proj_generated"
						return nil
					},
				)
				masterKey.EXPECT().Encrypt(gomock.Any())
				masterKey.EXPECT().Decrypt(gomock.Any()).Return("thiskeyis32byteslongforsurerealy", nil)
				statements.EXPECT().NewManagedID(string(domain.PrefixEncryptionKey)).Return("enc_key_minted", nil)
				statements.EXPECT().CreateEncryptionKey(gomock.Any(), gomock.Any()).Times(4)
				statements.EXPECT().CreateSigningKey(gomock.Any(), gomock.Any()).Times(1)
				statements.EXPECT().CreateAuthzAssignment(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, a *domain.AuthzAssignment) error {
						assert.Equal(t, domain.AuthzPrincipalTypeSKProj, a.PrincipalType)
						assert.Equal(t, "proj_generated", a.PrincipalID)
						assert.Equal(t, "project", a.ObjectType)
						assert.Equal(t, "admin", a.Relation)
						return nil
					},
				)
				statements.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any())
				statements.EXPECT().CreateFlowDefinition(gomock.Any(), gomock.Any())
			},
			expectedOrigins: make([]domain.Origin, 0),
		},
		{
			name:        "ok — with preview origins",
			projectName: "test",
			origins: []domain.Origin{
				{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview},
				{Pattern: "https://*--acme.netlify.app", Kind: domain.OriginKindPreview},
			},
			seedDefaults: true,
			setupMocks: func(masterKey *cryptomock.MockCrypter, statements *servicemocks.MockAllStatements) {
				statements.EXPECT().CreateProject(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, p *domain.Project) error {
						p.ID = "proj_generated"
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
			},
			expectedOrigins: []domain.Origin{
				{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview},
				{Pattern: "https://*--acme.netlify.app", Kind: domain.OriginKindPreview},
			},
		},
		{
			name:         "ok — skip fallback defaults",
			projectName:  "test",
			seedDefaults: false,
			setupMocks: func(masterKey *cryptomock.MockCrypter, statements *servicemocks.MockAllStatements) {
				statements.EXPECT().CreateProject(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, p *domain.Project) error {
						p.ID = "proj_generated"
						return nil
					},
				)
				masterKey.EXPECT().Encrypt(gomock.Any())
				masterKey.EXPECT().Decrypt(gomock.Any()).Return("thiskeyis32byteslongforsurerealy", nil)
				statements.EXPECT().NewManagedID(string(domain.PrefixEncryptionKey)).Return("enc_key_minted", nil)
				statements.EXPECT().CreateEncryptionKey(gomock.Any(), gomock.Any()).Times(4)
				statements.EXPECT().CreateSigningKey(gomock.Any(), gomock.Any()).Times(1)
				statements.EXPECT().CreateAuthzAssignment(gomock.Any(), gomock.Any())
				// No schema/flow-definition seeding when seedDefaults is false.
				statements.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any()).Times(0)
				statements.EXPECT().CreateFlowDefinition(gomock.Any(), gomock.Any()).Times(0)
			},
			expectedOrigins: make([]domain.Origin, 0),
		},
		{
			name:        "ok — link target on a primary origin of the request",
			projectName: "test",
			origins:     []domain.Origin{{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary}},
			linkTarget:  new("https://app.acme.com/sign-in"),
			setupMocks: func(masterKey *cryptomock.MockCrypter, statements *servicemocks.MockAllStatements) {
				statements.EXPECT().CreateProject(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, p *domain.Project) error {
						p.ID = "proj_generated"
						return nil
					},
				)
				masterKey.EXPECT().Encrypt(gomock.Any())
				masterKey.EXPECT().Decrypt(gomock.Any()).Return("thiskeyis32byteslongforsurerealy", nil)
				statements.EXPECT().NewManagedID(string(domain.PrefixEncryptionKey)).Return("enc_key_minted", nil)
				statements.EXPECT().CreateEncryptionKey(gomock.Any(), gomock.Any()).Times(4)
				statements.EXPECT().CreateSigningKey(gomock.Any(), gomock.Any()).Times(1)
				statements.EXPECT().CreateAuthzAssignment(gomock.Any(), gomock.Any())
			},
			expectedOrigins:    []domain.Origin{{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary}},
			expectedLinkTarget: new(domain.LinkTarget("https://app.acme.com/sign-in")),
		},
		{
			name:        "link target on an origin the request does not have",
			projectName: "test",
			origins:     []domain.Origin{{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary}},
			linkTarget:  new("https://other.acme.com/sign-in"),
			setupMocks:  func(*cryptomock.MockCrypter, *servicemocks.MockAllStatements) {},
			wantErr:     domain.ErrProjectLinkTargetInvalid(),
		},
		{
			name:        "link target in a request without origins",
			projectName: "test",
			linkTarget:  new("https://app.acme.com/sign-in"),
			setupMocks:  func(*cryptomock.MockCrypter, *servicemocks.MockAllStatements) {},
			wantErr:     domain.ErrProjectLinkTargetInvalid(),
		},
		{
			name:        "link target on a preview origin",
			projectName: "test",
			origins:     []domain.Origin{{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview}},
			linkTarget:  new("https://pr-1-acme.vercel.app/sign-in"),
			setupMocks:  func(*cryptomock.MockCrypter, *servicemocks.MockAllStatements) {},
			wantErr:     domain.ErrProjectLinkTargetInvalid(),
		},
		{
			name:        "project creation error should bubble up",
			projectName: "test",
			setupMocks: func(masterKey *cryptomock.MockCrypter, statements *servicemocks.MockAllStatements) {
				statements.EXPECT().CreateProject(gomock.Any(), gomock.Any()).Return(assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
		{
			name:        "missing project name",
			projectName: "",
			setupMocks: func(*cryptomock.MockCrypter, *servicemocks.MockAllStatements) {
			},
			wantErr: domain.ErrProjectNameInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _, _, _, _, masterKey, _, _, _, statements := createMockedProjectService(t)
			tc.setupMocks(masterKey, statements)

			got, err := svc.Create(context.Background(), tc.projectName, tc.origins, tc.seedDefaults, tc.linkTarget)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			assert.NoError(t, err)
			if assert.NotNil(t, got) {
				assert.Equal(t, tc.expectedOrigins, got.Origins)
				assert.Equal(t, tc.expectedLinkTarget, got.LinkTarget)
			}
		})
	}
}

func TestProjectService_Get(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	project := &domain.Project{
		ID:        "proj_aaa",
		Name:      "project aaa",
		CreatedAt: now,
		UpdatedAt: now,
		Origins:   []domain.Origin{{Pattern: "https://myapp.example.com", Kind: domain.OriginKindPreview}},
	}

	tests := []struct {
		name      string
		id        string
		setupStmt func(*servicemocks.MockAllStatements)
		wantErr   error
		want      *domain.Project
	}{
		{
			name: "ok",
			id:   "proj_aaa",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{}).Return(project, nil)
			},
			want: project,
		},
		{
			name: "not found",
			id:   "proj_aaa",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{}).Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: database.NewNoRowFoundError(nil),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
			tc.setupStmt(statements)

			got, err := svc.Get(context.Background(), tc.id, service.ProjectQueryOptions{})
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestProjectService_Update(t *testing.T) {
	t.Parallel()

	createdAt := time.Now().UTC().Truncate(time.Second)
	updatedAt := createdAt.Add(time.Second)

	tests := []struct {
		name        string
		id          string
		projectName string
		setupStmt   func(*servicemocks.MockAllStatements)
		wantErr     error
		check       func(t *testing.T, got *domain.Project)
	}{
		{
			name:        "ok",
			id:          "proj_aaa",
			projectName: "updated project name",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				// The update reads the whole project back, owning team included.
				s.EXPECT().UpdateProject(gomock.Any(), gomock.Any()).Return(nil)
				s.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{OwningTeam: true}).
					Return(&domain.Project{
						ID:           "proj_aaa",
						Name:         "updated project name",
						CreatedAt:    createdAt,
						UpdatedAt:    updatedAt,
						OwningTeamID: "team_owner",
					}, nil)
			},
			check: func(t *testing.T, got *domain.Project) {
				assert.Equal(t, "proj_aaa", got.ID)
				assert.Equal(t, "updated project name", got.Name)
				assert.Equal(t, createdAt, got.CreatedAt)
				assert.Equal(t, updatedAt, got.UpdatedAt)
				assert.Equal(t, "team_owner", got.OwningTeamID)
			},
		},
		{
			name:        "missing project id",
			id:          "",
			projectName: "updated project name",
			setupStmt:   func(*servicemocks.MockAllStatements) {},
			wantErr:     domain.ErrProjectMissingID(),
		},
		{
			name:        "project name is trimmed",
			id:          "proj_aaa",
			projectName: "  updated project name  ",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				// The update reads the whole project back, owning team included.
				s.EXPECT().UpdateProject(gomock.Any(), gomock.Any()).Return(nil)
				s.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{OwningTeam: true}).
					Return(&domain.Project{ID: "proj_aaa", Name: "updated project name"}, nil)
			},
			check: func(t *testing.T, got *domain.Project) {
				assert.Equal(t, "updated project name", got.Name)
			},
		},
		{
			name:        "missing project name",
			id:          "proj_aaa",
			projectName: "",
			setupStmt:   func(*servicemocks.MockAllStatements) {},
			wantErr:     domain.ErrProjectNameInvalid(),
		},
		{
			name:        "whitespace-only project name",
			id:          "proj_aaa",
			projectName: "   ",
			setupStmt:   func(*servicemocks.MockAllStatements) {},
			wantErr:     domain.ErrProjectNameInvalid(),
		},
		{
			name:        "not found",
			id:          "proj_missing",
			projectName: "updated project name",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UpdateProject(gomock.Any(), gomock.Any()).
					Return(database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrProjectNotFound(),
		},
		{
			name:        "update error",
			id:          "proj_aaa",
			projectName: "updated project name",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UpdateProject(gomock.Any(), gomock.Any()).Return(assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
			tc.setupStmt(statements)

			got, err := svc.Update(context.Background(), service.UpdateProjectRequest{
				ID:   tc.id,
				Name: &tc.projectName,
			})
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			if tc.check != nil {
				tc.check(t, got)
			}
		})
	}
}

// A passkey domain no page of the project is under would be a mistake, so the
// write that would store it rolls back.
func TestProjectService_UpdatePasskeyDomain(t *testing.T) {
	t.Parallel()

	project := &domain.Project{ID: "proj_aaa", Origins: []domain.Origin{{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary}}}
	expectWrite := func(statements *servicemocks.MockAllStatements, passkeyDomain string) {
		statements.EXPECT().SetProjectPasskeyDomain(gomock.Any(), "proj_aaa", passkeyDomain).Return(nil)
		statements.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{OwningTeam: true}).Return(project, nil)
	}

	t.Run("sets one the project has a page under", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		expectWrite(statements, "acme.com")
		statements.EXPECT().ListProjectDomains(gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.ProjectDomain]{}, nil)
		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{ID: "proj_aaa", PasskeyDomain: new("ACME.com")})
		require.NoError(t, err)
	})

	t.Run("refuses any other in the transaction", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		expectWrite(statements, "acme.org")
		statements.EXPECT().ListProjectDomains(gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.ProjectDomain]{}, nil)
		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{ID: "proj_aaa", PasskeyDomain: new("acme.org")})
		assert.ErrorIs(t, err, domain.ErrProjectPasskeyDomainInvalid())
	})

	t.Run("clears it without a check", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		expectWrite(statements, "")
		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{ID: "proj_aaa", PasskeyDomain: new("")})
		require.NoError(t, err)
	})
}

// The statements mock is strict here, with no blanket InsertEvent: a refused
// link target must write no row and emit no event.
func TestProjectService_UpdateLinkTarget(t *testing.T) {
	t.Parallel()

	locked := &domain.Project{ID: "proj_aaa", Origins: []domain.Origin{
		{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary},
		{Pattern: "https://preview.acme.com", Kind: domain.OriginKindPreview},
	}}
	stored := new(domain.LinkTarget("https://app.acme.com/sign-in"))
	var removed *domain.LinkTarget
	readBack := service.ProjectQueryOptions{OwningTeam: true}

	tests := []struct {
		name       string
		linkTarget *string
		setupStmt  func(*servicemocks.MockAllStatements)
		wantErr    error
		// wantEvent is the link_target of the project.updated payload.
		wantEvent string
	}{
		{
			name:       "stores the checked link target, not the input",
			linkTarget: new("HTTPS://App.Acme.com/sign-in"),
			setupStmt: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(
					s.EXPECT().LockAndGetProject(gomock.Any(), "proj_aaa").Return(locked, nil),
					s.EXPECT().SetProjectLinkTarget(gomock.Any(), "proj_aaa", stored).Return(nil),
					s.EXPECT().GetProject(gomock.Any(), "proj_aaa", readBack).
						Return(&domain.Project{ID: "proj_aaa", LinkTarget: stored}, nil),
				)
			},
			wantEvent: "https://app.acme.com/sign-in",
		},
		{
			name: "null removes the link target without reading the origins",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().SetProjectLinkTarget(gomock.Any(), "proj_aaa", removed).Return(nil)
				s.EXPECT().GetProject(gomock.Any(), "proj_aaa", readBack).
					Return(&domain.Project{ID: "proj_aaa"}, nil)
			},
			wantEvent: "",
		},
		{
			name:       "an origin that is not a primary origin is refused",
			linkTarget: new("https://preview.acme.com/sign-in"),
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().LockAndGetProject(gomock.Any(), "proj_aaa").Return(locked, nil)
			},
			wantErr: domain.ErrProjectLinkTargetInvalid(),
		},
		{
			name:       "unknown project",
			linkTarget: new("https://app.acme.com/sign-in"),
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().LockAndGetProject(gomock.Any(), "proj_aaa").Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrProjectNotFound(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			statements := servicemocks.NewMockAllStatements(ctrl)
			pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
					return tx(ctx, statementer)
				},
			)
			statementer.EXPECT().Statements().Return(statements).AnyTimes()
			tc.setupStmt(statements)
			var event *domain.Event
			if tc.wantErr == nil {
				statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, ev *domain.Event) error {
						event = ev
						return nil
					},
				)
			}
			svc := service.NewProjectService(service.NewPool(pool), "", nil, servicemocks.NewMockKeyService(ctrl), testHasherFactory(t), domain.DefaultSharedHosts)

			got, err := svc.Update(t.Context(), service.UpdateProjectRequest{ID: "proj_aaa", LinkTarget: &tc.linkTarget})
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.linkTarget == nil {
				assert.Nil(t, got.LinkTarget)
			} else {
				assert.Equal(t, stored, got.LinkTarget)
			}

			require.NotNil(t, event)
			var payload domain.ProjectPayload
			require.NoError(t, json.Unmarshal(event.Payload, &payload))
			require.NotNil(t, payload.LinkTarget, "a removal is a change too")
			assert.Equal(t, tc.wantEvent, *payload.LinkTarget)
			assert.Empty(t, payload.Name, "the delta holds only what the request changed")
		})
	}

	// Refused before the transaction: no statement is expected.
	t.Run("the platform project is refused", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, _ := createMockedProjectService(t)

		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{ID: domain.PlatformProjectID, LinkTarget: new(new("https://app.acme.com/sign-in"))})
		require.ErrorIs(t, err, domain.ErrProjectLinkTargetInvalid())
	})
}

// A PATCH names a set of fields; what it does not name it must not touch. The
// hashing policy adds a third state to that -- absent, set, and set to nothing
// -- because "go back to the deployment default" is an instruction an admin has
// to be able to give.
func TestProjectService_UpdatePasswordHashPolicy(t *testing.T) {
	t.Parallel()

	policy := func(t *testing.T, algorithm string, params map[string]any) *domain.PasswordHashPolicy {
		t.Helper()
		p, err := domain.NewPasswordHashPolicy(algorithm, params)
		require.NoError(t, err)
		return p
	}

	t.Run("sets a policy without renaming", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		want := policy(t, "bcrypt", map[string]any{"cost": 12})

		statements.EXPECT().SetProjectPasswordHashPolicy(gomock.Any(), "proj_aaa", want).Return(nil)
		// No UpdateProject: the caller named no name, so nothing renames. The
		// row is read instead, so the answer carries the project as it stands.
		statements.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{OwningTeam: true}).
			Return(&domain.Project{ID: "proj_aaa", Name: "kept", PasswordHashPolicy: want}, nil)

		got, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_aaa",
			PasswordHashPolicy: &want,
		})
		require.NoError(t, err)
		assert.Equal(t, "kept", got.Name)
		assert.Equal(t, want, got.PasswordHashPolicy)
	})

	t.Run("clears a policy on explicit null", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		var cleared *domain.PasswordHashPolicy

		statements.EXPECT().SetProjectPasswordHashPolicy(gomock.Any(), "proj_aaa", nil).Return(nil)
		statements.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{OwningTeam: true}).
			Return(&domain.Project{ID: "proj_aaa", Name: "kept"}, nil)

		got, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_aaa",
			PasswordHashPolicy: &cleared,
		})
		require.NoError(t, err)
		assert.Nil(t, got.PasswordHashPolicy)
	})

	t.Run("renames and sets a policy in one write", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		want := policy(t, "bcrypt", map[string]any{"cost": 12})

		gomock.InOrder(
			statements.EXPECT().SetProjectPasswordHashPolicy(gomock.Any(), "proj_aaa", want).Return(nil),
			// The rename runs second; the read back is how the policy just
			// written reaches the response.
			statements.EXPECT().UpdateProject(gomock.Any(), gomock.Any()).Return(nil),
			statements.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{OwningTeam: true}).
				Return(&domain.Project{ID: "proj_aaa", Name: "renamed", PasswordHashPolicy: want}, nil),
		)

		got, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_aaa",
			Name:               new("renamed"),
			PasswordHashPolicy: &want,
		})
		require.NoError(t, err)
		assert.Equal(t, "renamed", got.Name)
		assert.Equal(t, want, got.PasswordHashPolicy)
	})

	t.Run("leaves the policy alone when the body does not mention it", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		// No SetProjectPasswordHashPolicy: a rename must not clear a policy.
		statements.EXPECT().UpdateProject(gomock.Any(), gomock.Any()).Return(nil)
		statements.EXPECT().GetProject(gomock.Any(), "proj_aaa", service.ProjectQueryOptions{OwningTeam: true}).
			Return(&domain.Project{ID: "proj_aaa", Name: "renamed"}, nil)

		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:   "proj_aaa",
			Name: new("renamed"),
		})
		require.NoError(t, err)
	})

	// A body naming nothing at all is still the bad request it was when the
	// name was the only patchable field; the new field widens what counts as
	// naming something, it does not make an empty body meaningful.
	t.Run("an empty body is still a bad request", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, _ := createMockedProjectService(t)

		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{ID: "proj_aaa"})
		require.ErrorIs(t, err, domain.ErrProjectNameInvalid())
	})

	// The deployment's limits are the bar, and nothing is written when the
	// method does not clear it -- including the rename that came with it.
	t.Run("refuses a method outside the deployment's limits", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, _ := createMockedProjectService(t)
		tooCheap := policy(t, "bcrypt", map[string]any{"cost": 4})

		got, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_aaa",
			Name:               new("renamed"),
			PasswordHashPolicy: &tooCheap,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrProjectPasswordHashInvalid())
		assert.Nil(t, got)
	})

	t.Run("refuses a method the deployment cannot verify", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, _ := createMockedProjectService(t)
		// testHasherFactory registers bcrypt and argon2 verifiers only, so a
		// scrypt hash could never be read back.
		unverifiable := policy(t, "scrypt", map[string]any{"cost": 15})

		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_aaa",
			PasswordHashPolicy: &unverifiable,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrProjectPasswordHashInvalid())
	})

	t.Run("reports a project that is not there", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		want := policy(t, "bcrypt", map[string]any{"cost": 12})
		statements.EXPECT().SetProjectPasswordHashPolicy(gomock.Any(), "proj_missing", want).
			Return(database.NewNoRowFoundError(nil))

		_, err := svc.Update(t.Context(), service.UpdateProjectRequest{
			ID:                 "proj_missing",
			PasswordHashPolicy: &want,
		})
		require.ErrorIs(t, err, domain.ErrProjectNotFound())
	})
}

func TestProjectService_Delete(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		id        string
		setupStmt func(*servicemocks.MockAllStatements)
		wantErr   error
	}{
		{
			name: "ok",
			id:   "proj_aaa",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().ListAuthzAssignmentsOnOtherProjects(gomock.Any(), "proj_aaa").Return(nil, nil)
				s.EXPECT().MarkProjectDeleted(gomock.Any(), "proj_aaa").Return(true, nil)
				s.EXPECT().DeleteAuthzAssignmentsOfProject(gomock.Any(), "proj_aaa").Return(nil)
				s.EXPECT().DeleteDomainsOfProject(gomock.Any(), "proj_aaa").Return(nil)
			},
		},
		{
			name: "unknown id skips emit",
			id:   "proj_aaa",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().ListAuthzAssignmentsOnOtherProjects(gomock.Any(), "proj_aaa").Return(nil, nil)
				s.EXPECT().MarkProjectDeleted(gomock.Any(), "proj_aaa").Return(false, nil)
				// InsertEvent must not be required.
			},
			wantErr: domain.ErrProjectNotFound(),
		},
		{
			name:      "the platform project is never deleted",
			id:        domain.PlatformProjectID,
			setupStmt: func(*servicemocks.MockAllStatements) {},
			wantErr:   domain.ErrInternal(nil),
		},
		{
			name: "a team that owns another project keeps it",
			id:   "proj_aaa",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().ListAuthzAssignmentsOnOtherProjects(gomock.Any(), "proj_aaa").
					Return([]*domain.AuthzAssignment{domain.NewClaimTeamAssignment("proj_bbb", "team_a")}, nil)
			},
			wantErr: domain.ErrProjectTeamOwnsProject(nil),
		},
		{
			name: "a role revoked meanwhile is skipped",
			id:   "proj_aaa",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().ListAuthzAssignmentsOnOtherProjects(gomock.Any(), "proj_aaa").
					Return([]*domain.AuthzAssignment{{ProjectID: "proj_bbb", ID: "asgn_1", ObjectType: "project", Relation: "editor"}}, nil)
				s.EXPECT().MarkProjectDeleted(gomock.Any(), "proj_aaa").Return(true, nil)
				s.EXPECT().DeleteAuthzAssignmentsOfProject(gomock.Any(), "proj_aaa").Return(nil)
				s.EXPECT().DeleteDomainsOfProject(gomock.Any(), "proj_aaa").Return(nil)
				s.EXPECT().RevokeAuthzAssignment(gomock.Any(), "proj_bbb", "asgn_1").Return(database.NewNoRowFoundError(nil))
			},
		},
		{
			name: "delete failed",
			id:   "proj_aaa",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().ListAuthzAssignmentsOnOtherProjects(gomock.Any(), "proj_aaa").Return(nil, nil)
				s.EXPECT().MarkProjectDeleted(gomock.Any(), "proj_aaa").Return(false, assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
		{
			name:      "missing project id",
			id:        "",
			setupStmt: func(*servicemocks.MockAllStatements) {},
			wantErr:   domain.ErrProjectMissingID(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
			tc.setupStmt(statements)

			err := svc.Delete(context.Background(), tc.id)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestProjectService_List(t *testing.T) {
	t.Parallel()

	createdAt := time.Now().UTC().Truncate(time.Second)

	tests := []struct {
		name         string
		req          service.ListProjectsRequest
		result       *database.ListResult[*domain.Project]
		statementErr error
		wantErr      error
		checkOpts    func(t *testing.T, opts *database.ListOptions[domain.ProjectField])
		checkResp    func(t *testing.T, resp *service.ListProjectsResponse)
	}{
		{
			name: "defaults",
			req:  service.ListProjectsRequest{ProjectID: "proj_a"},
			result: &database.ListResult[*domain.Project]{
				Items:      []*domain.Project{{ID: "proj_a"}, {ID: "proj_b"}},
				NextCursor: []byte("next"),
			},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
				assert.Nil(t, opts.Pagination.Cursor)
				assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.ProjectField]{
					database.Col(domain.ProjectFieldCreatedAt),
					database.Col(domain.ProjectFieldID),
				}, opts.Pagination.OrderBy.Columns)
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.ProjectFieldID), "proj_a"),
				), opts.Filter)
			},
			checkResp: func(t *testing.T, resp *service.ListProjectsResponse) {
				assert.Len(t, resp.Projects, 2)
				assert.Equal(t, "next", resp.NextPageToken)
			},
		},
		{
			name:   "limit clamped to max",
			req:    service.ListProjectsRequest{ProjectID: "proj_a", Limit: 500},
			result: &database.ListResult[*domain.Project]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, uint32(100), opts.Pagination.Limit)
			},
		},
		{
			name:   "negative limit uses default",
			req:    service.ListProjectsRequest{ProjectID: "proj_a", Limit: -5},
			result: &database.ListResult[*domain.Project]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
			},
		},
		{
			name:   "zero limit uses default, not storage's no-limit",
			req:    service.ListProjectsRequest{ProjectID: "proj_a", Limit: 0},
			result: &database.ListResult[*domain.Project]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
			},
		},
		{
			name: "project id restricts results to that project",
			req:  service.ListProjectsRequest{ProjectID: "proj_a"},
			result: &database.ListResult[*domain.Project]{
				Items: []*domain.Project{{ID: "proj_a"}},
			},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.ProjectFieldID), "proj_a"),
				), opts.Filter)
			},
		},
		{
			name: "sort by createdAt desc",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Sorting:   &service.Sorting{Field: "created_at", Direction: "desc"},
			},
			result: &database.ListResult[*domain.Project]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, database.OrderDesc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.ProjectField]{
					database.Col(domain.ProjectFieldCreatedAt),
					database.Col(domain.ProjectFieldID),
				}, opts.Pagination.OrderBy.Columns)
			},
		},
		{
			name: "filter equals createdAt",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: createdAt.Format(time.RFC3339)}},
			},
			result: &database.ListResult[*domain.Project]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.ProjectFieldID), "proj_a"),
					database.Equal(database.Col(domain.ProjectFieldCreatedAt), createdAt),
				), opts.Filter)
			},
		},
		{
			name: "filter greater_than createdAt parses RFC3339",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "created_at", Operation: "greater_than", Value: createdAt.Format(time.RFC3339)}},
			},
			result: &database.ListResult[*domain.Project]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.ProjectFieldID), "proj_a"),
					database.GreaterThan(database.Col(domain.ProjectFieldCreatedAt), createdAt),
				), opts.Filter)
			},
		},
		{
			name: "createdAt range filter ANDs both bounds",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Filters: []service.Filter{
					{Field: "created_at", Operation: "greater_than", Value: createdAt.Format(time.RFC3339)},
					{Field: "created_at", Operation: "less_than", Value: createdAt.Add(time.Hour).Format(time.RFC3339)},
				},
			},
			result: &database.ListResult[*domain.Project]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.ProjectFieldID), "proj_a"),
					database.GreaterThan(database.Col(domain.ProjectFieldCreatedAt), createdAt),
					database.LessThan(database.Col(domain.ProjectFieldCreatedAt), createdAt.Add(time.Hour)),
				), opts.Filter)
			},
		},
		{
			name:   "page token passed through as cursor",
			req:    service.ListProjectsRequest{ProjectID: "proj_a", PageToken: "tok"},
			result: &database.ListResult[*domain.Project]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, []byte("tok"), opts.Pagination.Cursor)
			},
		},
		{
			name:         "statement error is wrapped",
			req:          service.ListProjectsRequest{ProjectID: "proj_a"},
			statementErr: assert.AnError,
			wantErr:      domain.ErrInternal(assert.AnError),
		},
		{
			name:         "invalid cursor maps to request invalid",
			req:          service.ListProjectsRequest{ProjectID: "proj_a", PageToken: "bad"},
			statementErr: database.ErrInvalidCursor(),
			wantErr:      domain.ErrRequestInvalid(),
		},
		{
			name:         "cursor order mismatch maps to request invalid",
			req:          service.ListProjectsRequest{ProjectID: "proj_a", PageToken: "bad"},
			statementErr: database.ErrCursorOrderMismatch(),
			wantErr:      domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)

			var gotOpts *database.ListOptions[domain.ProjectField]
			statements.EXPECT().ListProjects(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
					gotOpts = opts
					return tc.result, tc.statementErr
				})

			resp, err := svc.List(context.Background(), tc.req)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.checkOpts != nil {
				tc.checkOpts(t, gotOpts)
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp)
			}
		})
	}
}

func TestProjectService_List_ValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		req     service.ListProjectsRequest
		wantErr error
	}{
		{
			name:    "missing project id is refused",
			req:     service.ListProjectsRequest{},
			wantErr: domain.ErrProjectMissingID(),
		},
		{
			name: "unsupported operation not implemented",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "created_at", Operation: "not_equals", Value: time.Now().UTC().Format(time.RFC3339)}},
			},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			name: "unknown field is invalid",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "name", Operation: "equals", Value: "x"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown sort direction is invalid",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Sorting:   &service.Sorting{Field: "created_at", Direction: "sideways"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string createdAt value is invalid",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unparseable createdAt value is invalid",
			req: service.ListProjectsRequest{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: "not-a-time"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// The statement must never be reached: validation fails first, so no
			// ListProjects expectation is set and gomock would flag an unexpected call.
			svc, _, _, _, _, _, _, _, _, _ := createMockedProjectService(t)

			_, err := svc.List(context.Background(), tc.req)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestProjectService_DefaultProject(t *testing.T) {
	t.Parallel()

	t.Run("resolves the first-created project when nothing is configured", func(t *testing.T) {
		t.Parallel()

		first := &domain.Project{
			ID:        "proj_first",
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
			Origins:   []domain.Origin{},
		}

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)

		statements.EXPECT().
			ListProjects(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
				// Two candidates, because the earliest row may be the platform
				// project the heuristic must skip.
				assert.EqualValues(t, 2, opts.Pagination.Limit)
				assert.Equal(t, []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldCreatedAt)}, opts.Pagination.OrderBy.Columns)
				assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
				return &database.ListResult[*domain.Project]{Items: []*domain.Project{first}}, nil
			})

		got, err := svc.DefaultProject(context.Background(), "")

		assert.NoError(t, err)
		assert.Equal(t, first, got)
	})

	// A bootstrapped deployment (CLI-managed local servers seed the platform
	// project at startup, before any user project exists) must still resolve
	// the user's own project: the platform row is infrastructure, not the
	// deployment's product.
	t.Run("skips the platform project even when it is the oldest row", func(t *testing.T) {
		t.Parallel()

		platform := &domain.Project{ID: domain.PlatformProjectID, Origins: []domain.Origin{}}
		real := &domain.Project{ID: "proj_real", Origins: []domain.Origin{}}

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)

		statements.EXPECT().
			ListProjects(gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.Project]{Items: []*domain.Project{platform, real}}, nil)

		got, err := svc.DefaultProject(context.Background(), "")

		assert.NoError(t, err)
		assert.Equal(t, real, got)
	})

	t.Run("returns nil when only the platform project exists", func(t *testing.T) {
		t.Parallel()

		platform := &domain.Project{ID: domain.PlatformProjectID, Origins: []domain.Origin{}}

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)

		statements.EXPECT().
			ListProjects(gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.Project]{Items: []*domain.Project{platform}}, nil)

		got, err := svc.DefaultProject(context.Background(), "")

		assert.NoError(t, err)
		assert.Nil(t, got)
	})

	// Explicit configuration wins unchanged, including pointing at the
	// platform project itself.
	t.Run("a configured platform project id is honored", func(t *testing.T) {
		t.Parallel()

		platform := &domain.Project{ID: domain.PlatformProjectID, Origins: []domain.Origin{}}

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)

		statements.EXPECT().GetProject(gomock.Any(), domain.PlatformProjectID, service.ProjectQueryOptions{}).Return(platform, nil)
		statements.EXPECT().ListProjects(gomock.Any(), gomock.Any()).Times(0)

		got, err := svc.DefaultProject(context.Background(), domain.PlatformProjectID)

		assert.NoError(t, err)
		assert.Equal(t, platform, got)
	})

	t.Run("returns nil while no project exists yet — the server never creates one", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)

		statements.EXPECT().
			ListProjects(gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.Project]{}, nil)
		statements.EXPECT().CreateProject(gomock.Any(), gomock.Any()).Times(0)

		got, err := svc.DefaultProject(context.Background(), "")

		assert.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("returns the configured project when it exists", func(t *testing.T) {
		t.Parallel()

		configured := &domain.Project{ID: "proj_custom", Origins: []domain.Origin{}}

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)

		statements.EXPECT().GetProject(gomock.Any(), "proj_custom", service.ProjectQueryOptions{}).Return(configured, nil)
		statements.EXPECT().ListProjects(gomock.Any(), gomock.Any()).Times(0)

		got, err := svc.DefaultProject(context.Background(), "proj_custom")

		assert.NoError(t, err)
		assert.Equal(t, configured, got)
	})

	t.Run("a configured but missing project is a configuration error", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)

		statements.EXPECT().
			GetProject(gomock.Any(), "proj_gone", service.ProjectQueryOptions{}).
			Return(nil, database.NewNoRowFoundError(errors.New("no rows")))
		statements.EXPECT().ListProjects(gomock.Any(), gomock.Any()).Times(0)

		got, err := svc.DefaultProject(context.Background(), "proj_gone")

		assert.Nil(t, got)
		var de domain.Error
		require.ErrorAs(t, err, &de)
		assert.Equal(t, domain.ErrProjectNotFound().Code, de.Code)
	})
}

// testHasherFactory is the deployment hashing configuration the project tests
// run against: bcrypt at cost 10, bounded to 10..16, so a project asking for
// cost 12 is accepted and one asking for cost 4 is not.
func testHasherFactory(t *testing.T) *crypto.HasherFactory {
	t.Helper()
	cfg := crypto.HashConfig{
		Verifiers: []crypto.HashName{crypto.HashNameBcrypt, crypto.HashNameArgon2},
		Hasher: crypto.HasherConfig{
			Algorithm: crypto.HashNameBcrypt,
			Params:    map[string]any{"cost": 10},
		},
		Limits: crypto.HashLimitsConfig{
			Bcrypt: crypto.BcryptLimitsConfig{MinCost: 10, MaxCost: 16},
			Argon2: crypto.Argon2LimitsConfig{
				MinTime: 1, MaxTime: 8,
				MinMemory: 32 * 1024, MaxMemory: 256 * 1024,
				MinThreads: 1, MaxThreads: 8,
			},
		},
	}
	factory, err := cfg.NewHasherFactory()
	require.NoError(t, err)
	return factory
}

func TestProjectService_ListAuthorized(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		req          service.ListAuthorizedProjectsRequest
		result       *database.ListResult[*domain.Project]
		statementErr error
		wantErr      error
		noCall       bool
		checkCall    func(t *testing.T, home, user string, opts *database.ListOptions[domain.ProjectField])
		checkResp    func(t *testing.T, resp *service.ListProjectsResponse)
	}{
		{
			name: "defaults order by id ascending",
			req:  service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a"},
			result: &database.ListResult[*domain.Project]{
				Items:      []*domain.Project{{ID: "proj_a"}, {ID: "proj_b"}},
				NextCursor: []byte("next"),
			},
			checkCall: func(t *testing.T, home, user string, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, "proj_platform", home)
				assert.Equal(t, "user_a", user)
				assert.Nil(t, opts.Filter, "no search: every project the user can act on")
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
				assert.Empty(t, opts.Pagination.Cursor)
				assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.ProjectField]{
					database.Col(domain.ProjectFieldID),
				}, opts.Pagination.OrderBy.Columns)
			},
			checkResp: func(t *testing.T, resp *service.ListProjectsResponse) {
				assert.Len(t, resp.Projects, 2)
				assert.Equal(t, "next", resp.NextPageToken)
			},
		},
		{
			name:   "limit clamped to max",
			req:    service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a", Limit: 500},
			result: &database.ListResult[*domain.Project]{},
			checkCall: func(t *testing.T, _, _ string, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, uint32(100), opts.Pagination.Limit)
			},
		},
		{
			name:   "page token is passed through as the cursor",
			req:    service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a", PageToken: "tok"},
			result: &database.ListResult[*domain.Project]{},
			checkCall: func(t *testing.T, _, _ string, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, []byte("tok"), opts.Pagination.Cursor)
			},
		},
		{
			// The search is a filter on the same statement, so storage applies it
			// together with the grants rather than to a page of them.
			name:   "name search narrows the grant query",
			req:    service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a", NameContains: "Acme", PageToken: "tok"},
			result: &database.ListResult[*domain.Project]{},
			checkCall: func(t *testing.T, _, _ string, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, database.StringContainsFold(database.Col(domain.ProjectFieldName), "Acme"), opts.Filter)
				assert.Equal(t, []byte("tok"), opts.Pagination.Cursor)
			},
		},
		{
			// Ids carry no creation order on every dialect (ADR 047), so newest
			// first sorts on created_at, with id only to break ties.
			name:   "order desc sorts by creation time, newest first",
			req:    service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a", Order: "desc", PageToken: "tok"},
			result: &database.ListResult[*domain.Project]{},
			checkCall: func(t *testing.T, _, _ string, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, database.OrderDesc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.ProjectField]{
					database.Col(domain.ProjectFieldCreatedAt),
					database.Col(domain.ProjectFieldID),
				}, opts.Pagination.OrderBy.Columns)
				assert.Equal(t, []byte("tok"), opts.Pagination.Cursor)
			},
		},
		{
			name:   "order asc sorts by creation time, oldest first",
			req:    service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a", Order: "asc"},
			result: &database.ListResult[*domain.Project]{},
			checkCall: func(t *testing.T, _, _ string, opts *database.ListOptions[domain.ProjectField]) {
				assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.ProjectField]{
					database.Col(domain.ProjectFieldCreatedAt),
					database.Col(domain.ProjectFieldID),
				}, opts.Pagination.OrderBy.Columns)
			},
		},
		{
			name:    "unknown order is refused before storage",
			req:     service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a", Order: "sideways"},
			wantErr: domain.ErrRequestInvalid(),
			noCall:  true,
		},
		{
			name:         "invalid cursor maps to request invalid",
			req:          service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a", PageToken: "bad"},
			statementErr: database.ErrInvalidCursor(),
			wantErr:      domain.ErrRequestInvalid(),
		},
		{
			// A token names the order it was issued under; storage refuses it
			// under another, and the caller hears a bad request, not a 500.
			name:         "a token from another order maps to request invalid",
			req:          service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a", Order: "desc", PageToken: "by-id"},
			statementErr: database.ErrCursorOrderMismatch(),
			wantErr:      domain.ErrRequestInvalid(),
		},
		{
			name:         "statement error is wrapped",
			req:          service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a"},
			statementErr: assert.AnError,
			wantErr:      domain.ErrInternal(assert.AnError),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
			expectActiveSessionUser(statements)

			var gotHome, gotUser string
			var gotOpts *database.ListOptions[domain.ProjectField]
			times := 1
			if tc.noCall {
				times = 0
			}
			statements.EXPECT().ListAuthorizedProjects(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, home, user string, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
					gotHome, gotUser, gotOpts = home, user, opts
					return tc.result, tc.statementErr
				}).Times(times)

			resp, err := svc.ListAuthorized(context.Background(), tc.req)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.checkCall != nil {
				tc.checkCall(t, gotHome, gotUser, gotOpts)
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp)
			}
		})
	}
}

// A platform admin can act on every project (ADR 075 §6): ListEveryProject
// pages all of them, in the same order and with the same cursor as the grant
// query, and never asks the grant query.
func TestProjectService_ListEveryProject(t *testing.T) {
	t.Parallel()

	svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
	expectActiveSessionUser(statements)
	statements.EXPECT().ListAuthorizedProjects(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
	statements.EXPECT().ListProjects(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
			assert.Nil(t, opts.Filter, "every project: no filter")
			assert.Equal(t, []byte("tok"), opts.Pagination.Cursor)
			assert.Equal(t, uint32(20), opts.Pagination.Limit)
			assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
			assert.Equal(t, []database.Column[domain.ProjectField]{
				database.Col(domain.ProjectFieldID),
			}, opts.Pagination.OrderBy.Columns)
			return &database.ListResult[*domain.Project]{
				Items:      []*domain.Project{{ID: "proj_a"}, {ID: "proj_b"}},
				NextCursor: []byte("next"),
			}, nil
		})

	resp, err := svc.ListEveryProject(context.Background(), service.ListAuthorizedProjectsRequest{
		HomeProjectID: "proj_platform",
		UserID:        "user_a",
		PageToken:     "tok",
	})
	require.NoError(t, err)
	assert.Len(t, resp.Projects, 2)
	assert.Equal(t, "next", resp.NextPageToken)
}

// An operator's listing takes the order the grant query takes, so the console
// reads newest first whichever of the two answers.
func TestProjectService_ListEveryProjectNewestFirst(t *testing.T) {
	t.Parallel()

	svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
	expectActiveSessionUser(statements)
	statements.EXPECT().ListAuthorizedProjects(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
	statements.EXPECT().ListProjects(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
			assert.Equal(t, database.OrderDesc, opts.Pagination.OrderBy.Direction)
			assert.Equal(t, []database.Column[domain.ProjectField]{
				database.Col(domain.ProjectFieldCreatedAt),
				database.Col(domain.ProjectFieldID),
			}, opts.Pagination.OrderBy.Columns)
			return &database.ListResult[*domain.Project]{Items: []*domain.Project{{ID: "proj_a"}}}, nil
		})

	resp, err := svc.ListEveryProject(context.Background(), service.ListAuthorizedProjectsRequest{
		HomeProjectID: "proj_platform",
		UserID:        "user_a",
		Order:         "desc",
	})
	require.NoError(t, err)
	assert.Len(t, resp.Projects, 1)
}

// An operator searches like anyone (ADR 075 §6): the name filter that narrows
// the grant query narrows the listing of every project the same way.
func TestProjectService_ListEveryProjectByName(t *testing.T) {
	t.Parallel()

	svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
	expectActiveSessionUser(statements)
	statements.EXPECT().ListAuthorizedProjects(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
	statements.EXPECT().ListProjects(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
			assert.Equal(t, database.StringContainsFold(database.Col(domain.ProjectFieldName), "acme"), opts.Filter)
			assert.Equal(t, []database.Column[domain.ProjectField]{
				database.Col(domain.ProjectFieldID),
			}, opts.Pagination.OrderBy.Columns)
			return &database.ListResult[*domain.Project]{Items: []*domain.Project{{ID: "proj_a"}}}, nil
		})

	resp, err := svc.ListEveryProject(context.Background(), service.ListAuthorizedProjectsRequest{
		HomeProjectID: "proj_platform",
		UserID:        "user_a",
		NameContains:  "acme",
	})
	require.NoError(t, err)
	assert.Len(t, resp.Projects, 1)
}

// An empty user or home project must never reach storage: the predicate would
// bind empty strings and the query stops being an authorization question.
func TestProjectService_ListAuthorizedFailsClosed(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		req  service.ListAuthorizedProjectsRequest
	}{
		{"no user", service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform"}},
		{"no home project", service.ListAuthorizedProjectsRequest{UserID: "user_a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
			statements.EXPECT().ListAuthorizedProjects(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

			resp, err := svc.ListAuthorized(context.Background(), tc.req)
			assert.Nil(t, resp)
			require.ErrorIs(t, err, domain.ErrSessionTokenInvalid())
		})
	}
}

// expectActiveSessionUser stubs the home-project read that vets the session user.
func expectActiveSessionUser(s *servicemocks.MockAllStatements) {
	s.EXPECT().UserActive(gomock.Any(), "proj_platform", "user_a").Return(true, nil)
}

// Deactivating a user does not revoke its live sessions (#553), so the session
// user is re-read on every call and a user that is gone or no longer active is
// refused before any grant is read.
func TestProjectService_ListAuthorizedRequiresActiveUser(t *testing.T) {
	t.Parallel()

	req := service.ListAuthorizedProjectsRequest{HomeProjectID: "proj_platform", UserID: "user_a"}

	t.Run("active user reaches the grant query", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().UserActive(gomock.Any(), "proj_platform", "user_a").Return(true, nil)
		statements.EXPECT().ListAuthorizedProjects(gomock.Any(), "proj_platform", "user_a", gomock.Any()).
			Return(&database.ListResult[*domain.Project]{Items: []*domain.Project{{ID: "proj_a"}}}, nil)

		resp, err := svc.ListAuthorized(context.Background(), req)
		require.NoError(t, err)
		require.Len(t, resp.Projects, 1)
	})

	t.Run("skips UserActive when caller already verified liveness", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().ListAuthorizedProjects(gomock.Any(), "proj_platform", "user_a", gomock.Any()).
			Return(&database.ListResult[*domain.Project]{Items: []*domain.Project{{ID: "proj_a"}}}, nil)

		verified := req
		verified.UserActiveVerified = true
		resp, err := svc.ListAuthorized(context.Background(), verified)
		require.NoError(t, err)
		require.Len(t, resp.Projects, 1)
	})

	// A deactivated user answers false from UserActive.
	t.Run("user that is not active is refused before any grant is read", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().UserActive(gomock.Any(), "proj_platform", "user_a").Return(false, nil)
		statements.EXPECT().ListAuthorizedProjects(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		resp, err := svc.ListAuthorized(context.Background(), req)
		assert.Nil(t, resp)
		require.ErrorIs(t, err, domain.ErrSessionTokenInvalid())
	})

	t.Run("storage error on the user read is internal", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().UserActive(gomock.Any(), "proj_platform", "user_a").Return(false, assert.AnError)
		statements.EXPECT().ListAuthorizedProjects(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		resp, err := svc.ListAuthorized(context.Background(), req)
		assert.Nil(t, resp)
		require.ErrorIs(t, err, domain.ErrInternal(assert.AnError))
		assert.NotErrorIs(t, err, domain.ErrSessionTokenInvalid(),
			"a database outage must not read as a rejected session")
	})
}
