package service_test

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto/pow"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func stubDB(t *testing.T) *service.DB {
	t.Helper()
	return stubDBWithSchemas(t, testUserSchema)
}

// stubDBWithSchemas is stubDB serving schemas as the project's user schemas.
func stubDBWithSchemas(t *testing.T, schemas ...*domain.JSONSchema) *service.DB {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	ids := &stubIDGen{}
	stmts.EXPECT().NewManagedID(gomock.Any()).DoAndReturn(func(prefix string) (string, error) {
		return ids.New(prefix)
	}).AnyTimes()
	stmts.EXPECT().InsertSession(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, sess *domain.Session) error {
		if sess.ID == "" {
			sess.ID = "sess_1" // storage assigns the id; simulate it here
		}
		return nil
	}).AnyTimes()
	stubUserSchemas(stmts, schemas...)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	return service.NewPool(pool)
}

// testUserSchema is the schema newDef's definitions name.
var testUserSchema = &domain.JSONSchema{
	ProjectID:  "proj",
	RevisionID: "https://example.com/user.json",
	ObjectType: new("human-user"),
}

// testMachineSchema is a second user schema, for definitions that name another.
var testMachineSchema = &domain.JSONSchema{
	ProjectID:  "proj",
	RevisionID: "sch_machine",
	ObjectType: new("machine-user"),
}

// stubUserSchemas answers schema reads from schemas: by id, and by objectType
// as the newest-revision list does.
func stubUserSchemas(stmts *servicemocks.MockAllStatements, schemas ...*domain.JSONSchema) {
	stmts.EXPECT().GetJSONSchemaRevision(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _, id string) (*domain.JSONSchema, error) {
			for _, schema := range schemas {
				if schema.RevisionID == id {
					return schema, nil
				}
			}
			return nil, new(database.NoRowFoundError)
		}).AnyTimes()
	stmts.EXPECT().ListUserSchemaRevisionIDs(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _, id string) ([]string, error) {
			var objectType string
			for _, schema := range schemas {
				if schema.RevisionID == id && schema.ObjectType != nil {
					objectType = *schema.ObjectType
					break
				}
			}
			if objectType == "" {
				return nil, new(database.NoRowFoundError)
			}
			var urls []string
			for _, schema := range schemas {
				if schema.ObjectType != nil && *schema.ObjectType == objectType {
					urls = append(urls, schema.RevisionID)
				}
			}
			return urls, nil
		}).AnyTimes()
	stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *database.ListOptions[domain.JSONSchemaField], _ service.JSONSchemaQueryOptions) (*database.ListResult[*domain.JSONSchema], error) {
			objectType := schemaObjectTypeFilter(opts.Filter)
			out := &database.ListResult[*domain.JSONSchema]{}
			for _, schema := range schemas {
				if schema.ObjectType != nil && *schema.ObjectType == objectType {
					out.Items = append(out.Items, schema)
				}
			}
			return out, nil
		}).AnyTimes()
}

func schemaObjectTypeFilter(filter database.Filter[domain.JSONSchemaField]) string {
	switch f := filter.(type) {
	case database.AndFilter[domain.JSONSchemaField]:
		for _, child := range f.Filters {
			if objectType := schemaObjectTypeFilter(child); objectType != "" {
				return objectType
			}
		}
	case *database.CompareFilter[domain.JSONSchemaField]:
		if len(f.Terms) == 1 && f.Terms[0].Column.Field() == domain.JSONSchemaFieldObjectType {
			return f.Terms[0].Value.(string)
		}
	}
	return ""
}

// stubListFlowDefinitions wires ListFlowDefinitions to filter the given slice
// in-memory the same way the storage layer does.
func stubListFlowDefinitions(t *testing.T, defs []*domain.FlowDefinition) *service.DB {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().ListFlowDefinitions(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *database.ListOptions[domain.FlowDefinitionField], _ service.FlowDefinitionQueryOptions) (*database.ListResult[*domain.FlowDefinition], error) {
			out := make([]*domain.FlowDefinition, 0, len(defs))
			for _, def := range defs {
				if !matchesFlowDefinitionFilter(def, opts) {
					continue
				}
				out = append(out, def)
			}
			return &database.ListResult[*domain.FlowDefinition]{Items: out}, nil
		},
	).AnyTimes()
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	return service.NewPool(pool)
}

func matchesFlowDefinitionFilter(def *domain.FlowDefinition, opts *database.ListOptions[domain.FlowDefinitionField]) bool {
	if opts == nil || opts.Filter == nil {
		return true
	}
	return filterMatches(def, opts.Filter)
}

func filterMatches(def *domain.FlowDefinition, filter database.Filter[domain.FlowDefinitionField]) bool {
	switch f := filter.(type) {
	case database.AndFilter[domain.FlowDefinitionField]:
		for _, child := range f.Filters {
			if !filterMatches(def, child) {
				return false
			}
		}
		return true
	case database.OrFilter[domain.FlowDefinitionField]:
		for _, child := range f.Filters {
			if filterMatches(def, child) {
				return true
			}
		}
		return false
	case *database.CompareFilter[domain.FlowDefinitionField]:
		if f.Op != database.OpEqual || len(f.Terms) != 1 {
			return true
		}
		term := f.Terms[0]
		switch term.Column.Field() {
		case domain.FlowDefinitionFieldProjectID:
			return def.ProjectID == term.Value.(string)
		case domain.FlowDefinitionFieldRevisionID:
			return def.RevisionID == term.Value.(string)
		default:
			return true
		}
	default:
		return true
	}
}

func newDef(name, version string, audience domain.FlowDefinitionAudience, purposes ...domain.FlowDefinitionPurpose) *domain.FlowDefinition {
	entries := make(map[domain.FlowDefinitionPurpose]string, len(purposes))
	for _, p := range purposes {
		entries[p] = "start"
	}
	return &domain.FlowDefinition{
		ProjectID:     "proj",
		RevisionID:    name + "-" + version,
		Name:          name,
		SchemaVersion: version,
		UserSchema:    *testUserSchema.ObjectType,
		Purposes:      entries,
		Audience:      audience,
	}
}

// withPinnedSchema is a release that pins one user schema, which is the
// revision a flow start serves.
func withPinnedSchema(t *testing.T, ctx context.Context, handle, revisionID string) context.Context {
	t.Helper()
	return service.WithRuntimeResolution(ctx, &service.RuntimeResolution{
		Release: &domain.Release{Pointers: []domain.ReleasePointer{{
			Kind:       domain.ReleasePointerKindSchema,
			Handle:     handle,
			RevisionID: revisionID,
		}}},
	})
}

// pinnedDefs is a release that pins each definition under its name.
func pinnedDefs(t *testing.T, defs ...*domain.FlowDefinition) context.Context {
	t.Helper()
	pointers := make([]domain.ReleasePointer, 0, len(defs))
	for _, def := range defs {
		pointers = append(pointers, domain.ReleasePointer{
			Kind:       domain.ReleasePointerKindFlowDefinition,
			Handle:     def.Name,
			RevisionID: def.RevisionID,
		})
	}
	return service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{
		Release: &domain.Release{Pointers: pointers},
	})
}

func TestResolve_NoReleaseIsNotDeployed(t *testing.T) {
	repo := stubListFlowDefinitions(t, []*domain.FlowDefinition{
		newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin),
	})

	_, err := service.NewFlowService(repo, nil, domain.BuiltinSchemaBases{}, nil, nil, nil).Resolve(t.Context(), service.ResolveFlowRequest{
		ProjectID: "proj",
		Purpose:   domain.FlowDefinitionPurposeLogin,
		Name:      new("login"),
	})
	assert.ErrorIs(t, err, domain.ErrReleaseNotDeployed(nil))
}

// A newer revision of the same name is not a candidate. The release names the one that serves.
func TestResolve_ResolveByName_ServesThePinnedRevision(t *testing.T) {
	older := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	older.RevisionID = "flowdef_older"
	older.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	newer.RevisionID = "flowdef_newer"
	newer.CreatedAt = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	repo := stubGetFlowDefinition(t, older, newer)
	got, err := service.NewFlowService(repo, nil, domain.BuiltinSchemaBases{}, nil, nil, nil).Resolve(pinnedDefs(t, older), service.ResolveFlowRequest{
		ProjectID: "proj",
		Purpose:   domain.FlowDefinitionPurposeLogin,
		Name:      new("login"),
	})
	require.NoError(t, err)
	assert.Same(t, older, got)
}

func TestResolve_ResolveByName_NotFound(t *testing.T) {
	repo := stubGetFlowDefinition(t)
	ctx := service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{
		Release: &domain.Release{Pointers: []domain.ReleasePointer{{
			Kind:       domain.ReleasePointerKindFlowDefinition,
			Handle:     "missing",
			RevisionID: "flowdef_missing",
		}}},
	})

	_, err := service.NewFlowService(repo, nil, domain.BuiltinSchemaBases{}, nil, nil, nil).Resolve(ctx, service.ResolveFlowRequest{
		ProjectID: "proj",
		Purpose:   domain.FlowDefinitionPurposeLogin,
		Name:      new("missing"),
	})
	assert.ErrorIs(t, err, domain.ErrFlowDefinitionNotFound())
}

func TestResolve_ResolveByAudience_NoPinsIsNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	pool.EXPECT().Statements().Return(servicemocks.NewMockAllStatements(ctrl)).AnyTimes()

	_, err := service.NewFlowService(service.NewPool(pool), nil, domain.BuiltinSchemaBases{}, nil, nil, nil).Resolve(pinnedDefs(t), service.ResolveFlowRequest{
		ProjectID: "proj",
		Purpose:   domain.FlowDefinitionPurposeLogin,
	})
	assert.ErrorIs(t, err, domain.ErrFlowDefinitionNotFound())
	assert.ErrorContains(t, err, "the deployed release pins none")
}

func TestResolve_ResolveByName_NoPinsSaysTheReleasePinsNone(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	pool.EXPECT().Statements().Return(servicemocks.NewMockAllStatements(ctrl)).AnyTimes()

	_, err := service.NewFlowService(service.NewPool(pool), nil, domain.BuiltinSchemaBases{}, nil, nil, nil).Resolve(pinnedDefs(t), service.ResolveFlowRequest{
		ProjectID: "proj",
		Purpose:   domain.FlowDefinitionPurposeLogin,
		Name:      new("login"),
	})
	assert.ErrorIs(t, err, domain.ErrFlowDefinitionNotFound())
	assert.ErrorContains(t, err, "the deployed release pins none")
}

func TestResolve_ResolveByAudience_RepoErrorPropagates(t *testing.T) {
	sentinel := errors.New("boom")
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().ListFlowDefinitions(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, sentinel)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	repo := service.NewPool(pool)

	_, err := service.NewFlowService(repo, nil, domain.BuiltinSchemaBases{}, nil, nil, nil).Resolve(pinnedDefs(t, newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)), service.ResolveFlowRequest{
		ProjectID: "proj",
		Purpose:   domain.FlowDefinitionPurposeLogin,
	})
	assert.ErrorIs(t, err, sentinel)
}

// The service hands the request's purpose, version and hint to the flow
// engine: only the revision matching all three is picked.
func TestResolve_PassesTheRequestsCriteriaToTheEngine(t *testing.T) {
	login := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	byApp := newDef("by-app", "1.0.0", domain.FlowDefinitionAudience{AppIDs: []string{"app-1"}}, domain.FlowDefinitionPurposeLogin)
	byAppV2 := newDef("by-app-v2", "2.0.0", domain.FlowDefinitionAudience{AppIDs: []string{"app-1"}}, domain.FlowDefinitionPurposeLogin)
	byAppRegister := newDef("by-app-register", "1.0.0", domain.FlowDefinitionAudience{AppIDs: []string{"app-1"}}, domain.FlowDefinitionPurposeRegister)
	all := []*domain.FlowDefinition{login, byApp, byAppV2, byAppRegister}
	svc := service.NewFlowService(stubListFlowDefinitions(t, all), nil, domain.BuiltinSchemaBases{}, nil, nil, nil)

	got, err := svc.Resolve(pinnedDefs(t, all...), service.ResolveFlowRequest{
		ProjectID:     "proj",
		Purpose:       domain.FlowDefinitionPurposeLogin,
		SchemaVersion: new("1.0.0"),
		Hint:          flowengine.EntryHint{AppID: new("app-1")},
	})
	require.NoError(t, err)
	assert.Same(t, byApp, got)
}

// fakeStateMachine captures inputs and returns pre-loaded results.
type fakeStateMachine struct {
	startResult flowengine.StepResult
	startErr    error
	// answerResult is what AnswerWithoutSignIn ends the flow with, when
	// answered is set.
	answerResult  flowengine.StepResult
	answered      bool
	processResult flowengine.StepResult
	processErr    error
	renderResult  flowengine.StepResult
	renderErr     error

	gotStartCtx    context.Context
	gotStartInput  flowengine.StartInput
	gotAnswerInput *flowengine.StartInput
	gotSubmitInput flowengine.SubmitInput
	gotProcessDef  *domain.FlowDefinition
	gotRenderState *flowengine.State
}

func (f *fakeStateMachine) AnswerWithoutSignIn(_ context.Context, in flowengine.StartInput) (flowengine.StepResult, bool, error) {
	f.gotAnswerInput = &in
	return f.answerResult, f.answered, nil
}

func (f *fakeStateMachine) Start(ctx context.Context, in flowengine.StartInput) (flowengine.StepResult, error) {
	f.gotStartCtx = ctx
	f.gotStartInput = in
	result := namesDefinition(f.startResult, in.Definition.RevisionID)
	if result.State != nil {
		// As the engine does, the state records what the flow started with.
		result.State.ID, result.State.DeploymentID, result.State.ReleaseID = in.ID, in.DeploymentID, in.ReleaseID
	}
	return result, f.startErr
}

func (f *fakeStateMachine) Process(ctx context.Context, defs flowengine.Definitions, state *flowengine.State, in flowengine.SubmitInput) (flowengine.StepResult, error) {
	def, err := flowengine.ActiveDefinition(ctx, defs, state)
	if err != nil {
		return flowengine.StepResult{}, err
	}
	f.gotProcessDef = def
	f.gotSubmitInput = in
	return namesDefinition(f.processResult, state.DefinitionID), f.processErr
}

func (f *fakeStateMachine) Render(ctx context.Context, defs flowengine.Definitions, state *flowengine.State) (flowengine.StepResult, error) {
	if _, err := flowengine.ActiveDefinition(ctx, defs, state); err != nil {
		return flowengine.StepResult{}, err
	}
	f.gotRenderState = state
	return namesDefinition(f.renderResult, state.DefinitionID), f.renderErr
}

// namesDefinition has a canned result's state name the definition the flow
// runs on, as the engine's results do.
func namesDefinition(result flowengine.StepResult, definitionID string) flowengine.StepResult {
	if result.State != nil && result.State.DefinitionID == "" {
		result.State.DefinitionID = definitionID
	}
	return result
}

// stubIDGen returns deterministic prefix_N ids.
type stubIDGen struct {
	calls int
}

func (s *stubIDGen) New(prefix string) (string, error) {
	s.calls++
	return prefix + "_" + strconv.Itoa(s.calls), nil
}

// stubGetFlowDefinition answers GetFlowDefinitionRevision from defs and nothing else.
// A name lookup that lists instead of loading the pin fails the test.
func stubGetFlowDefinition(t *testing.T, defs ...*domain.FlowDefinition) *service.DB {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().GetFlowDefinitionRevision(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, projectID, id string) (*domain.FlowDefinition, error) {
			for _, def := range defs {
				if def.ProjectID == projectID && def.RevisionID == id {
					return def, nil
				}
			}
			return nil, database.NewNoRowFoundError(nil)
		},
	).AnyTimes()
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	return service.NewPool(pool)
}

// stubSubmitDB serves the one read a submission makes: the definition, once.
func stubSubmitDB(t *testing.T, def *domain.FlowDefinition) *service.DB {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().GetFlowDefinitionRevision(gomock.Any(), def.ProjectID, def.RevisionID).Return(def, nil).Times(1)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	return service.NewPool(pool)
}

func TestFlowService_Start_MintsFlowAndSessionIDs(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)

	state := &flowengine.State{ProjectID: def.ProjectID}
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "start"}}}

	svc := service.NewFlowService(stubDB(t), sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	res, err := svc.Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
	})
	require.NoError(t, err)
	require.NotNil(t, res.State)
	assert.NotEmpty(t, res.State.ID, "flow id was not minted")
	assert.NotEmpty(t, sm.gotStartInput.Session.ID, "session id was not minted")
	assert.Equal(t, testUserSchema.RevisionID, sm.gotStartInput.UserSchemaURL, "the objectType resolves to the revision")
}

// A flow keeps the deployment and release its start resolved to.
func TestFlowService_Start_PassesTheResolvedDeploymentAndRelease(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: &flowengine.State{ProjectID: def.ProjectID}, Step: &flowengine.Step{Name: "start"}}}
	ctx := service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{
		Deployment: &domain.Deployment{ID: "dep_1"},
		Release: &domain.Release{ID: "rel_1", Pointers: []domain.ReleasePointer{{
			Kind:       domain.ReleasePointerKindSchema,
			Handle:     "human-user",
			RevisionID: testUserSchema.RevisionID,
		}}},
	})

	_, err := service.NewFlowService(stubDB(t), sm, domain.BuiltinSchemaBases{}, nil, nil, nil).Start(ctx, service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
	})
	require.NoError(t, err)
	assert.Equal(t, "dep_1", sm.gotStartInput.DeploymentID)
	assert.Equal(t, "rel_1", sm.gotStartInput.ReleaseID)
}

// A flow is a carrier: the engine stores in its sealed state the chain every
// later request of the flow joins. A flow created for an authorization request takes that
// request's chain, so the sign-in an OAuth client asked for is one chain from
// the authorization endpoint on; any other flow starts its own.
func TestFlowService_Start_StoresTheChainInTheState(t *testing.T) {
	const (
		bindingNonce = "nonce-of-this-browser"
		issuerOrigin = "https://login.example.com"
	)
	// openRequest is a request the flow may answer: no code yet, not expired,
	// bound to the browser that holds bindingNonce and sent to issuerOrigin.
	openRequest := func(change func(*domain.AuthRequest)) *domain.AuthRequest {
		request := &domain.AuthRequest{
			ID:            "authreq_1",
			ClientID:      "client_1",
			RedirectURI:   "https://reports.acme.example/callback",
			CorrelationID: "chain_authorize",
			Issuer:        issuerOrigin + "/oauth/proj_1",
			BindingHash:   domain.HashSecret(bindingNonce),
			ExpiresAt:     time.Now().Add(time.Minute),
		}
		if change != nil {
			change(request)
		}
		return request
	}
	startWith := func(t *testing.T, authRequest *domain.AuthRequest, authRequestID *string, binding, origin string) (flowengine.StartInput, context.Context, error) {
		t.Helper()
		def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
		sm := &fakeStateMachine{startResult: flowengine.StepResult{
			State: &flowengine.State{ProjectID: def.ProjectID}, Step: &flowengine.Step{Name: "start"},
		}}
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().NewManagedID(gomock.Any()).Return("flow_1", nil).AnyTimes()
		stmts.EXPECT().InsertSession(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
		stubUserSchemas(stmts, testUserSchema)
		if authRequestID != nil {
			read := stmts.EXPECT().GetAuthRequest(gomock.Any(), def.ProjectID, *authRequestID)
			if authRequest == nil {
				read.Return(nil, database.NewNoRowFoundError(nil))
			} else {
				read.Return(authRequest, nil)
			}
		}
		pool.EXPECT().Statements().Return(stmts).AnyTimes()
		svc := service.NewFlowService(service.NewPool(pool), sm, domain.BuiltinSchemaBases{}, nil, requestClients{
			"client_1": {ApplicationID: "app_1", Name: "Acme Reports", FirstParty: true},
		}, nil)

		ctx := withPinnedSchema(t, audit.WithActorSlot(t.Context()), "human-user", testUserSchema.RevisionID)
		startReq := service.StartFlowRequest{Definition: def, Purpose: domain.FlowDefinitionPurposeLogin}
		if authRequestID != nil {
			admitted, err := svc.AdmitAuthRequest(ctx, service.AdmitAuthRequestInput{
				ProjectID: def.ProjectID,
				ID:        *authRequestID,
				Binding:   binding,
				Origin:    origin,
			})
			if err != nil {
				return flowengine.StartInput{}, nil, err
			}
			startReq.AuthRequest = admitted
		}
		_, err := svc.Start(ctx, startReq)
		return sm.gotStartInput, sm.gotStartCtx, err
	}
	start := func(t *testing.T, authRequest *domain.AuthRequest, authRequestID *string) (flowengine.StartInput, context.Context) {
		t.Helper()
		in, startCtx, err := startWith(t, authRequest, authRequestID, bindingNonce, issuerOrigin)
		require.NoError(t, err)
		return in, startCtx
	}

	t.Run("a flow of its own starts a chain", func(t *testing.T) {
		in, startCtx := start(t, nil, nil)
		assert.Regexp(t, `^corr_[0-9a-f]{32}$`, in.CorrelationID)
		assert.Equal(t, in.CorrelationID, middleware.CorrelationFromContext(startCtx).Chain(),
			"the attempt the state machine creates is in the flow's chain")
	})
	t.Run("a flow for an authorization request joins its chain", func(t *testing.T) {
		id := "authreq_1"
		in, startCtx := start(t, openRequest(nil), &id)
		assert.Equal(t, "chain_authorize", in.CorrelationID)
		assert.Equal(t, "chain_authorize", middleware.CorrelationFromContext(startCtx).Chain())
		require.NotNil(t, in.AuthRequest)
		assert.Equal(t, id, in.AuthRequest.ID)
	})
	t.Run("a flow for an authorization request names the client that sent it", func(t *testing.T) {
		id := "authreq_1"
		in, _ := start(t, openRequest(nil), &id)
		require.NotNil(t, in.AuthRequest)
		assert.Equal(t, flowengine.RequestingClient{
			ID:            "client_1",
			ApplicationID: "app_1",
			Name:          "Acme Reports",
			RedirectHost:  "reports.acme.example",
			FirstParty:    true,
		}, in.AuthRequest.Client)
	})

	// The handle is no capability (ADR 081 §8): a flow starts for a request
	// only while the request is open, from the browser that holds its binding
	// cookie, on the issuer's own origin. Every refusal reads the same, so a
	// caller learns nothing about a request it does not hold.
	id := "authreq_1"
	for name, tc := range map[string]struct {
		request *domain.AuthRequest
		binding string
		origin  string
	}{
		"a request the project does not hold":  {binding: bindingNonce, origin: issuerOrigin},
		"a browser without the binding cookie": {request: openRequest(nil), origin: issuerOrigin},
		"another browser's binding cookie":     {request: openRequest(nil), binding: "another-nonce", origin: issuerOrigin},
		"a request that stores no binding": {
			request: openRequest(func(r *domain.AuthRequest) { r.BindingHash = "" }), origin: issuerOrigin,
		},
		"a request that expired": {
			request: openRequest(func(r *domain.AuthRequest) { r.ExpiresAt = time.Now().Add(-time.Second) }),
			binding: bindingNonce, origin: issuerOrigin,
		},
		"a request that already has its code": {
			request: openRequest(func(r *domain.AuthRequest) { r.CodeHash = domain.HashOf("code") }),
			binding: bindingNonce, origin: issuerOrigin,
		},
		"a request whose client is gone": {
			request: openRequest(func(r *domain.AuthRequest) { r.ClientID = "client_gone" }),
			binding: bindingNonce, origin: issuerOrigin,
		},
		"a page on another origin":      {request: openRequest(nil), binding: bindingNonce, origin: "https://evil.example.com"},
		"a caller that names no origin": {request: openRequest(nil), binding: bindingNonce},
	} {
		t.Run(name+" starts no flow", func(t *testing.T) {
			_, _, err := startWith(t, tc.request, &id, tc.binding, tc.origin)
			require.ErrorIs(t, err, domain.ErrFlowAuthRequestInvalid())
		})
	}
}

// requestClients is a client directory that holds the clients it names.
type requestClients map[string]*service.RequestClient

func (c requestClients) RequestClient(_ context.Context, _, _, clientID string) (*service.RequestClient, error) {
	if client, ok := c[clientID]; ok {
		return client, nil
	}
	return nil, domain.ErrApplicationClientNotFound()
}

// A flow for an authorization request is answered by the browser's session
// when that session may: it is active, signed in to an active user, who
// proved a credential within the request's max_age (ADR 081 §8), and who is
// of the definition's user schema, and its checks meet the release's
// authentication policy (ADR 097 §4.1). Anything else leaves the person to sign
// in. prompt=select_account and prompt=create ask for a page, so the session
// is not read.
func TestFlowService_Start_TheBrowsersSessionAnswers(t *testing.T) {
	const userID = "user_alice"
	browser := &service.BrowserSession{ID: "sess_live", UserID: userID}
	signedInAgo := func(ago time.Duration) *domain.Session {
		password := &domain.AuthFactorPassword{}
		password.SetLastVerifiedAt(time.Now().Add(-ago))
		return &domain.Session{ID: "sess_live", UserID: new(userID), Factors: []domain.AuthFactor{password}}
	}
	mfaEnforced := userCreatePolicy{config: map[string]any{"mfa_enforced": true}}
	tests := []struct {
		name       string
		purpose    domain.FlowDefinitionPurpose
		prompt     []string
		maxAge     *time.Duration
		session    *domain.Session
		sessionErr error
		// userActive is nil when the user is not read.
		userActive *bool
		// userSchemaURL is the user's schema, the definition's when empty.
		userSchemaURL string
		// clientUnassured is a client any program could present.
		clientUnassured bool
		// policy resolves the release's authentication policy, none when nil.
		policy   service.PolicyResolver
		wantLive bool
		wantErr  bool
		wantNone bool
	}{
		{name: "a live session", session: signedInAgo(time.Hour), userActive: new(true), wantLive: true},
		{name: "within max_age", maxAge: new(time.Hour), session: signedInAgo(time.Minute), userActive: new(true), wantLive: true},
		{name: "past max_age", maxAge: new(time.Minute), session: signedInAgo(time.Hour)},
		{name: "prompt=login", prompt: []string{domain.AuthRequestPromptLogin}, maxAge: new(time.Duration(0)), session: signedInAgo(time.Second)},
		// A clock ahead of this one stamped the last sign-in.
		{name: "prompt=login after a sign-in stamped ahead", prompt: []string{domain.AuthRequestPromptLogin}, maxAge: new(time.Duration(0)), session: signedInAgo(-time.Minute)},
		{name: "prompt=none", prompt: []string{domain.AuthRequestPromptNone}, session: signedInAgo(time.Hour), userActive: new(true), wantLive: true, wantNone: true},
		{name: "a password under mfa_enforced", policy: mfaEnforced, session: signedInAgo(time.Hour), userActive: new(true)},
		{name: "prompt=none for a password under mfa_enforced", prompt: []string{domain.AuthRequestPromptNone}, policy: mfaEnforced, session: signedInAgo(time.Hour), userActive: new(true), wantNone: true},
		{name: "a passkey with user verification under mfa_enforced", policy: mfaEnforced, session: &domain.Session{ID: "sess_live", UserID: new(userID), Factors: []domain.AuthFactor{&domain.AuthFactorPasskey{UserVerified: true}}}, userActive: new(true), wantLive: true},
		{name: "a policy that cannot be read", policy: failingPolicy{}, session: signedInAgo(time.Hour), userActive: new(true), wantErr: true},
		{name: "a session gone", sessionErr: domain.ErrSessionNotFound()},
		{name: "a session of another user", session: &domain.Session{ID: "sess_live", UserID: new("user_bob"), Factors: signedInAgo(time.Hour).Factors}},
		{name: "a user no longer active", session: signedInAgo(time.Hour), userActive: new(false)},
		{name: "a user of another user schema", session: signedInAgo(time.Hour), userActive: new(true), userSchemaURL: "urn:zitadel:schema:partner-user:1"},
		{name: "prompt=select_account", prompt: []string{domain.AuthRequestPromptSelectAccount}},
		{name: "prompt=create", prompt: []string{domain.AuthRequestPromptCreate}},
		{name: "a page that registers", purpose: domain.FlowDefinitionPurposeRegister},
		{name: "a page that asks for a fresh proof", purpose: domain.FlowDefinitionPurposeReauth},
		{name: "a client any program could present", clientUnassured: true},
		{name: "prompt=none for a client any program could present", prompt: []string{domain.AuthRequestPromptNone}, clientUnassured: true, wantNone: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The zero purpose is login.
			def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, tt.purpose)
			sm := &fakeStateMachine{startResult: flowengine.StepResult{State: &flowengine.State{ProjectID: def.ProjectID}, Step: &flowengine.Step{}}}
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().NewManagedID(gomock.Any()).Return("flow_1", nil).AnyTimes()
			stmts.EXPECT().InsertSession(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
			stubUserSchemas(stmts, testUserSchema)
			if tt.session != nil || tt.sessionErr != nil {
				stmts.EXPECT().GetSessionByID(gomock.Any(), def.ProjectID, "sess_live").Return(tt.session, tt.sessionErr)
			}
			if tt.userActive != nil {
				read := stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any())
				if *tt.userActive {
					read.Return(&domain.User{ID: userID, SchemaURL: cmp.Or(tt.userSchemaURL, testUserSchema.RevisionID)}, nil)
				} else {
					read.Return(nil, database.NewNoRowFoundError(nil))
				}
			}
			pool.EXPECT().Statements().Return(stmts).AnyTimes()
			requirements, err := service.NewAuthenticationPolicy(service.NewPolicyGates(mustPolicyEngine(t), cmp.Or(tt.policy, service.PolicyResolver(service.NoPolicyResolver{})), nil), domain.OperationAuthAttemptHandOff)
			require.NoError(t, err)

			_, err = service.NewFlowService(service.NewPool(pool), sm, domain.BuiltinSchemaBases{}, nil, nil, requirements).Start(
				withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
					Definition: def,
					Purpose:    tt.purpose,
					AuthRequest: &service.AdmittedAuthRequest{
						AuthRequest:           &domain.AuthRequest{ID: "authreq_1", ProjectID: def.ProjectID, Prompt: tt.prompt, MaxAge: tt.maxAge},
						ClientIdentityAssured: !tt.clientUnassured,
					},
					BrowserSession: browser,
				})

			if tt.wantErr {
				require.ErrorIs(t, err, domain.ErrInternal(nil))
				return
			}
			require.NoError(t, err)
			ref := sm.gotStartInput.AuthRequest
			require.NotNil(t, ref)
			assert.Equal(t, tt.wantNone, ref.None)
			if tt.wantLive {
				assert.Equal(t, &flowengine.LiveSession{ID: "sess_live", UserID: userID}, ref.LiveSession)
			} else {
				assert.Nil(t, ref.LiveSession)
			}
		})
	}
}

// Path B auth.attempt.created runs inside stateMachine.Start. The flow id
// must already be on the actor slot so FromContext can copy flow_id.
func TestFlowService_Start_StampsFlowIDBeforeStateMachine(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	state := &flowengine.State{ProjectID: def.ProjectID}
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "start"}}}
	svc := service.NewFlowService(stubDB(t), sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	ctx := withPinnedSchema(t, audit.WithActorSlot(t.Context()), "human-user", testUserSchema.RevisionID)
	res, err := svc.Start(ctx, service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
	})
	require.NoError(t, err)

	slot, ok := audit.ActorSlotFromContext(sm.gotStartCtx)
	require.True(t, ok, "state machine Start ctx has no actor slot")
	require.NotNil(t, slot)
	flowID := middleware.CorrelationFromContext(sm.gotStartCtx).Flow()
	require.NotEmpty(t, flowID, "flow_id was not stamped before stateMachine.Start (auth.attempt.created would miss it)")
	require.NotNil(t, res.State)
	assert.Equal(t, res.State.ID, flowID, "stamped flow_id")
	assert.Equal(t, res.State.ID, sm.gotStartInput.ID, "the attempt the state machine creates records this flow")
	require.NotEmpty(t, slot.SessionID, "session_id was not stamped before stateMachine.Start")
	assert.Equal(t, *slot.SessionID, sm.gotStartInput.Session.ID, "stamped session_id")
}

func TestFlowService_Start_PassesTheLoginHintThrough(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: &flowengine.State{ProjectID: def.ProjectID}, Step: &flowengine.Step{}}}

	_, err := service.NewFlowService(stubDB(t), sm, domain.BuiltinSchemaBases{}, nil, nil, nil).Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
		LoginHint:  "alice@example.com",
	})
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", sm.gotStartInput.LoginHint)
}

func TestFlowService_Start_PassesRedirectURIThrough(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	state := &flowengine.State{ProjectID: def.ProjectID}
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: state, Step: &flowengine.Step{}}}

	svc := service.NewFlowService(stubDB(t), sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	redirect := "https://rp.example.com/cb"
	_, err := svc.Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
		Definition:  def,
		Purpose:     domain.FlowDefinitionPurposeLogin,
		RedirectURI: &redirect,
	})
	require.NoError(t, err)
	assert.Equal(t, &redirect, sm.gotStartInput.RedirectURI)
}

func TestFlowService_Start_PreservesProvidedSessionID(t *testing.T) {
	def := newDef("reauth", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeReauth)
	state := &flowengine.State{ProjectID: def.ProjectID}
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: state, Step: &flowengine.Step{}}}

	// No InsertSession is wired: supplying a session must reuse it, so any
	// call to InsertSession fails the test (proving no new session is created and the
	// existing session's user agent is left untouched).
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().NewManagedID(gomock.Any()).Return("flow_1", nil).AnyTimes()
	stubUserSchemas(stmts, testUserSchema)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	svc := service.NewFlowService(service.NewPool(pool), sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	sessionID := "sess_explicit"
	_, err := svc.Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeReauth,
		SessionID:  &sessionID,
		UserAgent:  &domain.UserAgent{IP: "203.0.113.9"}, // must not trigger a create
	})
	require.NoError(t, err)
	assert.Equal(t, sessionID, sm.gotStartInput.Session.ID)
}

func TestFlowService_Start_PersistsSession(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	state := &flowengine.State{ProjectID: def.ProjectID}
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: state, Step: &flowengine.Step{}}}

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().NewManagedID(gomock.Any()).Return("flow_1", nil).AnyTimes()
	stubUserSchemas(stmts, testUserSchema)
	stmts.EXPECT().InsertSession(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, sess *domain.Session) error {
		// With no supplied session, Start persists one for the flow's project.
		// The anonymous/building nature of a new session is domain.NewSession's
		// contract, covered by the domain and stmttest suites.
		assert.Equal(t, def.ProjectID, sess.ProjectID)
		sess.ID = "sess_created"
		return nil
	}).Times(1)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	svc := service.NewFlowService(service.NewPool(pool), sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	_, err := svc.Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
	})
	require.NoError(t, err)
	assert.Equal(t, "sess_created", sm.gotStartInput.Session.ID, "want the persisted session id")
}

func TestFlowService_Start_RecordsUserAgent(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	state := &flowengine.State{ProjectID: def.ProjectID}
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: state, Step: &flowengine.Step{}}}

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().NewManagedID(gomock.Any()).Return("flow_1", nil).AnyTimes()
	stubUserSchemas(stmts, testUserSchema)
	stmts.EXPECT().InsertSession(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, sess *domain.Session) error {
		// The request's user agent is recorded on the session the flow creates.
		require.NotNil(t, sess.UserAgent)
		assert.Equal(t, "203.0.113.9", sess.UserAgent.IP)
		sess.ID = "sess_created"
		return nil
	}).Times(1)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	svc := service.NewFlowService(service.NewPool(pool), sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	_, err := svc.Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
		UserAgent:  &domain.UserAgent{IP: "203.0.113.9", Info: map[string]any{"user_agent": "agent/1"}},
	})
	require.NoError(t, err)
}

func TestFlowService_Start_RejectsEmptySessionID(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	sm := &fakeStateMachine{}

	svc := service.NewFlowService(stubDB(t), sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	empty := ""
	_, err := svc.Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
		SessionID:  &empty,
	})
	assert.ErrorIs(t, err, domain.ErrRequestInvalid())
}

func TestFlowService_Start_PropagatesStateMachineError(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	sm := &fakeStateMachine{startErr: errors.New("boom")}

	svc := service.NewFlowService(stubDB(t), sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	_, err := svc.Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
	})
	assert.EqualError(t, err, "boom")
}

func TestFlowService_Submit_RefetchesDefinitionAndCallsProcess(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	repo := stubSubmitDB(t, def)
	processedState := &flowengine.State{ID: "flow_1"}
	sm := &fakeStateMachine{processResult: flowengine.StepResult{State: processedState, Step: &flowengine.Step{Name: "next"}}}

	svc := service.NewFlowService(repo, sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	state := &flowengine.State{
		ID:            "flow_1",
		ProjectID:     def.ProjectID,
		DefinitionID:  def.RevisionID,
		AuthAttemptID: "att_1",
	}
	_, err := svc.Submit(t.Context(), service.SubmitFlowRequest{
		State:  state,
		Action: "submit",
	})
	require.NoError(t, err)
	require.NotNil(t, sm.gotProcessDef, "Process was not called with refetched definition")
	assert.Equal(t, def.RevisionID, sm.gotProcessDef.RevisionID, "Process was not called with refetched definition")
	assert.Equal(t, "submit", sm.gotSubmitInput.Action)
}

func TestFlowService_Submit_PropagatesHandoffToken(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	repo := stubSubmitDB(t, def)
	expiresAt := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	sm := &fakeStateMachine{processResult: flowengine.StepResult{
		State:                 &flowengine.State{ID: "flow_1"},
		Step:                  &flowengine.Step{Name: "done"},
		HandoffToken:          "ht_abc",
		HandoffTokenExpiresAt: expiresAt,
	}}

	svc := service.NewFlowService(repo, sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	res, err := svc.Submit(t.Context(), service.SubmitFlowRequest{
		State: &flowengine.State{
			ID:            "flow_1",
			ProjectID:     def.ProjectID,
			DefinitionID:  def.RevisionID,
			AuthAttemptID: "att_1",
		},
		Action: "submit",
	})
	require.NoError(t, err)
	assert.Equal(t, "ht_abc", res.HandoffToken)
	assert.True(t, res.HandoffTokenExpiresAt.Equal(expiresAt), "HandoffTokenExpiresAt = %v, want %v", res.HandoffTokenExpiresAt, expiresAt)
}

func TestFlowService_Submit_PropagatesSSOReturnAndBindingNonce(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	repo := stubSubmitDB(t, def)
	sm := &fakeStateMachine{processResult: flowengine.StepResult{
		State:           &flowengine.State{ID: "flow_1"},
		Step:            &flowengine.Step{Name: flowengine.StepNameSSORedirect},
		SSOBindingNonce: "nonce-1",
	}}
	ssoReturn := &domain.FlowSSOReturn{RedirectURI: "https://login.example.test/__nextgen/idp/google/callback", ReturnTarget: "https://login.example.test/login"}

	svc := service.NewFlowService(repo, sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	res, err := svc.Submit(t.Context(), service.SubmitFlowRequest{
		State: &flowengine.State{
			ID:            "flow_1",
			ProjectID:     def.ProjectID,
			DefinitionID:  def.RevisionID,
			AuthAttemptID: "att_1",
		},
		Action:        domain.FlowActionSSO,
		SSOProviderID: new("google"),
		SSOReturn:     ssoReturn,
	})
	require.NoError(t, err)
	assert.Equal(t, &flowengine.SSOProviderRef{ID: "google"}, sm.gotSubmitInput.SSOProvider)
	assert.Equal(t, ssoReturn, sm.gotSubmitInput.SSOReturn)
	assert.Equal(t, "nonce-1", res.SSOBindingNonce)
}

func TestFlowService_GetStep_CallsRender(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	repo := stubGetFlowDefinition(t, def)
	state := &flowengine.State{
		ID:           "flow_1",
		ProjectID:    def.ProjectID,
		DefinitionID: def.RevisionID,
	}
	sm := &fakeStateMachine{renderResult: flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "identify"}}}

	svc := service.NewFlowService(repo, sm, domain.BuiltinSchemaBases{}, nil, nil, nil)

	res, err := svc.GetStep(t.Context(), service.GetFlowStepRequest{State: state})
	require.NoError(t, err)
	assert.Same(t, state, sm.gotRenderState, "Render was called with the wrong state")
	require.NotNil(t, res.Step)
	assert.Equal(t, "identify", res.Step.Name)
}

func TestFlowService_GetStep_PropagatesHandoffToken(t *testing.T) {
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	repo := stubGetFlowDefinition(t, def)
	state := &flowengine.State{
		ID:           "flow_1",
		ProjectID:    def.ProjectID,
		DefinitionID: def.RevisionID,
	}
	expiresAt := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	sm := &fakeStateMachine{renderResult: flowengine.StepResult{
		State:                 state,
		Step:                  &flowengine.Step{Name: "done"},
		HandoffToken:          "ht_abc",
		HandoffTokenExpiresAt: expiresAt,
	}}

	res, err := service.NewFlowService(repo, sm, domain.BuiltinSchemaBases{}, nil, nil, nil).GetStep(t.Context(), service.GetFlowStepRequest{State: state})
	require.NoError(t, err)
	assert.Equal(t, "ht_abc", res.HandoffToken)
	assert.True(t, res.HandoffTokenExpiresAt.Equal(expiresAt))
}

// A definition may name its user schema by a built-in schema's `$id` under a
// base the project was not seeded under: start pins the row the project
// stores under the other base, the way flow-definition create resolves it.
func TestFlowService_Start_ResolvesBuiltinSchemaUnderAnotherBase(t *testing.T) {
	bases := domain.NewBuiltinSchemaBases("https://schemas.test/builtin/v1", "https://schemas.test/builtin/v0")
	stored := &domain.JSONSchema{
		ProjectID:  "proj",
		RevisionID: "https://schemas.test/builtin/v1/default-human-user.json",
		ObjectType: new("human-user"),
	}
	def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
	def.UserSchema = "https://schemas.test/builtin/v0/default-human-user.json"
	state := &flowengine.State{ProjectID: def.ProjectID}
	sm := &fakeStateMachine{startResult: flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "start"}}}

	_, err := service.NewFlowService(stubDBWithSchemas(t, stored), sm, bases, nil, nil, nil).Start(withPinnedSchema(t, t.Context(), "human-user", stored.RevisionID), service.StartFlowRequest{
		Definition: def,
		Purpose:    domain.FlowDefinitionPurposeLogin,
	})
	require.NoError(t, err)
	assert.Equal(t, stored.RevisionID, sm.gotStartInput.UserSchemaURL)
}

// countingSignupProtection counts the challenges a render asks the guard for.
type countingSignupProtection struct {
	stubSignupProtection
	issued int
}

func (c *countingSignupProtection) Challenge(context.Context, *flowengine.State) (*pow.PublicChallenge, error) {
	c.issued++
	return &pow.PublicChallenge{ChallengeID: "ch_pow"}, nil
}

// A render of a step that announces the sign-up gate prepares its puzzle; one
// that does not asks for none.
func TestFlowService_GetStep_PreparesThePuzzleOfAGatedStep(t *testing.T) {
	for _, gated := range []bool{true, false} {
		def := newDef("register", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeRegister)
		state := &flowengine.State{ID: "flow-1", ProjectID: def.ProjectID, DefinitionID: def.RevisionID, AuthAttemptID: "att-1"}
		sm := &fakeStateMachine{renderResult: flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "start", SignupRequired: gated}}}
		protection := &countingSignupProtection{}

		res, err := service.NewFlowService(stubGetFlowDefinition(t, def), sm, domain.BuiltinSchemaBases{}, protection, nil, nil).
			GetStep(t.Context(), service.GetFlowStepRequest{State: state})
		require.NoError(t, err)
		if gated {
			assert.Equal(t, 1, protection.issued)
			require.NotNil(t, res.Step.SignupChallenge)
		} else {
			assert.Zero(t, protection.issued)
			assert.Nil(t, res.Step.SignupChallenge)
		}
	}
}

func TestFlowService_SignupIssuanceCannotDiscardTransition(t *testing.T) {
	def := newDef("register", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeRegister)
	def.Steps = []domain.FlowDefinitionStep{{Name: "start", OnSuccess: new(domain.FlowOnSuccessCreateUser)}}
	state := &flowengine.State{ProjectID: def.ProjectID, DefinitionID: def.RevisionID, AuthAttemptID: "attempt"}
	result := flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "start", SignupRequired: true}}
	sm := &fakeStateMachine{startResult: result, processResult: result, renderResult: result}
	protection := stubSignupProtection{err: domain.ErrFlowRateLimited()}
	svc := service.NewFlowService(stubDB(t), sm, domain.BuiltinSchemaBases{}, protection, nil, nil)
	started, err := svc.Start(withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{Definition: def, Purpose: domain.FlowDefinitionPurposeRegister})
	require.NoError(t, err)
	require.True(t, started.Step.SignupRequired)
	require.Nil(t, started.Step.SignupChallenge)
	svc = service.NewFlowService(stubSubmitDB(t, def), sm, domain.BuiltinSchemaBases{}, protection, nil, nil)
	submitted, err := svc.Submit(t.Context(), service.SubmitFlowRequest{State: state, Action: "submit"})
	require.NoError(t, err)
	require.Same(t, state, submitted.State)
	require.True(t, submitted.Step.SignupRequired)
	// A GET that advances parked SSO state must also preserve its new cookie.
	sm.renderResult.Reseal = true
	svc = service.NewFlowService(stubGetFlowDefinition(t, def), sm, domain.BuiltinSchemaBases{}, protection, nil, nil)
	rendered, err := svc.GetStep(t.Context(), service.GetFlowStepRequest{State: state})
	require.NoError(t, err)
	require.True(t, rendered.Reseal)
	sm.renderResult.Reseal = false
	// Issuance is a separate retryable read, after the advanced cookie is returned.
	svc = service.NewFlowService(stubGetFlowDefinition(t, def), sm, domain.BuiltinSchemaBases{}, protection, nil, nil)
	_, err = svc.GetStep(t.Context(), service.GetFlowStepRequest{State: state})
	require.ErrorIs(t, err, domain.ErrFlowRateLimited())
}

// A request no definition serves starts no flow: one that says prompt=none
// goes to the engine for its refusal, with the project and the client, and
// creates no session; any other is a caller's mistake.
func TestFlowService_Start_RefusesWithoutADefinition(t *testing.T) {
	client := flowengine.RequestingClient{ID: "client_1", Name: "Acme Reports"}
	for name, prompt := range map[string][]string{"prompt=none": {domain.AuthRequestPromptNone}, "a request that allows a page": nil} {
		t.Run(name, func(t *testing.T) {
			refusal := "https://client.example.test/callback?error=login_required"
			sm := &fakeStateMachine{answered: true, answerResult: flowengine.StepResult{State: &flowengine.State{ProjectID: "proj", RedirectURI: &refusal}, Step: &flowengine.Step{}}}
			// No statement is run: a call would fail on the mock.
			pool := servicemocks.NewMockPool(gomock.NewController(t))

			result, err := service.NewFlowService(service.NewPool(pool), sm, domain.BuiltinSchemaBases{}, nil, nil, nil).Start(t.Context(), service.StartFlowRequest{
				Purpose: domain.FlowDefinitionPurposeLogin,
				AuthRequest: &service.AdmittedAuthRequest{
					AuthRequest: &domain.AuthRequest{ID: "authreq_1", ProjectID: "proj", Prompt: prompt},
					Client:      client,
				},
			})

			if prompt == nil {
				require.Error(t, err)
				assert.Nil(t, sm.gotAnswerInput, "the engine is not asked")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, &refusal, result.State.RedirectURI)
			require.NotNil(t, sm.gotAnswerInput)
			assert.Nil(t, sm.gotAnswerInput.Definition)
			assert.Equal(t, &flowengine.AuthRequestRef{ID: "authreq_1", ProjectID: "proj", Client: client, None: true}, sm.gotAnswerInput.AuthRequest)
			assert.Nil(t, sm.gotStartInput.AuthRequest, "no flow starts")
		})
	}
}

// A flow that ends as it starts runs against no session of its own, so a
// client that renews silently leaves no anonymous session behind. One that
// signs the person in gets one, as every flow does.
func TestFlowService_Start_CreatesASessionOnlyForASignIn(t *testing.T) {
	answer := "https://client.example.test/callback?code=c"
	for name, answered := range map[string]bool{"answered as it starts": true, "signed in": false} {
		t.Run(name, func(t *testing.T) {
			def := newDef("login", "1.0.0", domain.FlowDefinitionAudience{}, domain.FlowDefinitionPurposeLogin)
			sm := &fakeStateMachine{
				answered:     answered,
				answerResult: flowengine.StepResult{State: &flowengine.State{ProjectID: def.ProjectID, RedirectURI: &answer}, Step: &flowengine.Step{}},
				startResult:  flowengine.StepResult{State: &flowengine.State{ProjectID: def.ProjectID}, Step: &flowengine.Step{}},
			}
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().NewManagedID(gomock.Any()).Return("flow_1", nil).AnyTimes()
			// Storage mints the session's id.
			created := stmts.EXPECT().InsertSession(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, session *domain.Session) error {
				session.ID = "sess_anonymous"
				return nil
			})
			if answered {
				created.Times(0)
			}
			stubUserSchemas(stmts, testUserSchema)
			pool.EXPECT().Statements().Return(stmts).AnyTimes()

			result, err := service.NewFlowService(service.NewPool(pool), sm, domain.BuiltinSchemaBases{}, nil, nil, nil).Start(
				withPinnedSchema(t, t.Context(), "human-user", testUserSchema.RevisionID), service.StartFlowRequest{
					Definition:  def,
					Purpose:     domain.FlowDefinitionPurposeLogin,
					AuthRequest: &service.AdmittedAuthRequest{AuthRequest: &domain.AuthRequest{ID: "authreq_1", ProjectID: def.ProjectID, Prompt: []string{domain.AuthRequestPromptNone}}},
				})

			require.NoError(t, err)
			require.NotNil(t, sm.gotAnswerInput, "the engine is asked first")
			assert.Empty(t, sm.gotAnswerInput.Session.ID, "before any session exists")
			if answered {
				assert.Equal(t, &answer, result.State.RedirectURI)
				assert.Nil(t, sm.gotStartInput.Definition, "the flow is not started")
				return
			}
			assert.Equal(t, "sess_anonymous", sm.gotStartInput.Session.ID, "the sign-in runs against a new session")
		})
	}
}
