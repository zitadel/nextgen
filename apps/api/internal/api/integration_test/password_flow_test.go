//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"strings"
	"testing"

	"github.com/go-faster/jx"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// TestPasswordLoginFlow exercises the example 01 (password-login) JSON
// definition end-to-end over the real /flows REST API: start flow → submit
// identifier step → submit password step → assert handoff token.
//
// The passkey flows have HTTP e2e coverage (passkey_flow_test.go,
// registration_flow_test.go); this test gives the password path the same
// shape so neither the dispatch nor the password challenge can regress
// behind the unit suite.
func TestPasswordLoginFlow(t *testing.T) {
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	const (
		userID    = "user_pwlogin01"
		userEmail = "pwlogin@example.com"
		userPass  = "correct-horse-battery-staple"
	)

	emailAttr, err := domain.NewCreateAttribute("email", userEmail, domain.AttributeUniquenessProject)
	require.NoError(t, err)

	users := harness.EnsureUserFixture(t)
	require.NoError(t, users.Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               schemaURL,
		ID:                      userID,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*emailAttr},
	}))

	hasher := harness.EnsureHasher(t)
	encodedHash, err := hasher.Hash(t.Context(), userPass)
	require.NoError(t, err)

	require.NoError(t, harness.EnsureUserFixture(t).SetPassword(t.Context(), &domain.SetUserPassword{
		ProjectID:   project.ID,
		UserID:      userID,
		EncodedHash: domaintest.Hashed(t, encodedHash),
	}))

	server := harness.EnsureTestServer(t)
	client, err := helpers.NewApiClient(server.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passwordLoginFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))

	deployPrimary(t, project.ID)
	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)

	flowID := flowHeaders.Response.ID
	require.Equal(t, "identifier", flowHeaders.Response.Step.Name)
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	// Step 1: submit identifier → password step.
	idResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email": jx.Raw(`"` + userEmail + `"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, idResp, helpers.MustMarshal(t, idResp))
	idOK := idResp.(*api.FlowResponseHeaders)
	require.Equal(t, "password", idOK.Response.Step.Name)
	zflow = mustExtractZflow(t, idOK.SetCookie)

	// Step 2: submit password → done + handoff token.
	pwResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"x-auth-methods#password": jx.Raw(`"` + userPass + `"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, pwResp, helpers.MustMarshal(t, pwResp))
	pwOK := pwResp.(*api.FlowResponseHeaders)
	require.Equal(t, "done", pwOK.Response.Step.Name)
	require.True(t, pwOK.Response.Step.Complete.Set, "expected terminal step")

	handoffToken, hasToken := pwOK.Response.HandoffToken.Get()
	require.True(t, hasToken, "expected handoff token after successful password login")
	require.NotEmpty(t, handoffToken)

	// The exchange is a service call that names no flow, yet the session and
	// the token it mints end the sign-in: they carry the flow's ID, read from
	// the attempt the exchange consumed, so one flow_id reads the whole
	// sign-in. The steps before them take it from the request's actor slot,
	// which only the server's request-event middleware plants, not this one.
	exchanged, err := client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: handoffToken},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, "the exchange was refused")

	opts := events.ListOptions(project.ID, 100)
	opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldFlowID), flowID))
	page, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), opts)
	require.NoError(t, err)
	inFlow := map[domain.EventType]bool{}
	for _, ev := range page.Items {
		inFlow[ev.EventType] = true
	}
	for _, want := range []domain.EventType{domain.EventTypeSessionEstablished, domain.EventTypeAuthTokenIssued} {
		require.True(t, inFlow[want], "%s must carry the flow's ID; the flow has %v", want, inFlow)
	}

	// The sign-in is one chain: the flow's three requests from the browser
	// and the app's exchange, a call with another credential and no cookie.
	// The flow state carries the chain from request to request, and the
	// attempt hands it to the exchange.
	require.NotEmpty(t, page.Items)
	require.NotNil(t, page.Items[0].CorrelationID, "an event of the flow names no chain")
	chain := *page.Items[0].CorrelationID
	require.Regexp(t, `^corr_[0-9a-f]{32}$`, chain)
	opts = events.ListOptions(project.ID, 100)
	opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldCorrelationID), chain))
	page, err = harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), opts)
	require.NoError(t, err)
	inChain := map[domain.EventType]bool{}
	for _, ev := range page.Items {
		inChain[ev.EventType] = true
	}
	for _, want := range []domain.EventType{
		domain.EventTypeAuthAttemptCreated,
		domain.EventTypeAuthCheckSucceeded,
		domain.EventTypeAuthAttemptHandedOff,
		domain.EventTypeSessionEstablished,
		domain.EventTypeAuthTokenIssued,
	} {
		require.True(t, inChain[want], "%s must carry the sign-in's chain; the chain has %v", want, inChain)
	}

	// A session is no carrier: what it authenticates afterwards is in no chain.
	all, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), events.ListOptions(project.ID, 100))
	require.NoError(t, err)
	for _, ev := range all.Items {
		if ev.CorrelationID != nil {
			require.Equal(t, chain, *ev.CorrelationID, "%s is in a second chain", ev.EventType)
		}
	}
}

// TestPasswordLoginFlow_UnknownEmail confirms an unknown identifier routes to
// the `user_not_found` outcome without ever attempting password verification.
func TestPasswordLoginFlow_UnknownEmail(t *testing.T) {
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	server := harness.EnsureTestServer(t)
	client, err := helpers.NewApiClient(server.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passwordLoginFlowWithNotFoundFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))

	deployPrimary(t, project.ID)
	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	idResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email": jx.Raw(`"ghost-pwlogin@example.com"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, idResp, helpers.MustMarshal(t, idResp))
	idOK := idResp.(*api.FlowResponseHeaders)
	require.Equal(t, "not_found", idOK.Response.Step.Name, "user_not_found must route to not_found terminal")
	require.True(t, idOK.Response.Step.Complete.Set, "expected terminal step")

	_, hasToken := idOK.Response.HandoffToken.Get()
	require.False(t, hasToken, "informational terminal must not issue a handoff token")
}

// TestPasswordRegisterFlow exercises example 02 (password-register): a single
// signup step collecting email+password with on_success: create_user. Verifies
// the user + password row land in the database and a handoff token is issued
// so the new user is auto-signed-in.
func TestPasswordRegisterFlow(t *testing.T) {
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	server := harness.EnsureTestServer(t)
	client, err := helpers.NewApiClient(server.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passwordRegisterFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))

	deployPrimary(t, project.ID)
	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeRegister,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID
	require.Equal(t, "signup", flowHeaders.Response.Step.Name)
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	const (
		newEmail = "pwregister@example.com"
		newPass  = "super-secret-password-1"
	)

	submitResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		GateProofs: currentSignupProofs(t, client, flowID, mustExtractZflow(t, flowHeaders.SetCookie)),
		Action:     "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email":                   jx.Raw(`"` + newEmail + `"`),
			"x-auth-methods#password": jx.Raw(`"` + newPass + `"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, submitResp, helpers.MustMarshal(t, submitResp))
	submitOK := submitResp.(*api.FlowResponseHeaders)
	require.Equal(t, "done", submitOK.Response.Step.Name)
	require.True(t, submitOK.Response.Step.Complete.Set, "expected terminal step")

	handoffToken, hasToken := submitOK.Response.HandoffToken.Get()
	require.True(t, hasToken, "create_user must issue handoff token on terminal")
	require.NotEmpty(t, handoffToken)

	// User row exists with the submitted email.
	users := harness.EnsureUserFixture(t)
	user, err := users.GetByAttributes(t.Context(), project.ID, []domain.Attribute{{Key: "email", Value: newEmail}})
	require.NoError(t, err, "create_user must persist exactly one user")

	// Password hash exists for that user and verifies the submitted password.
	pw, err := harness.EnsureUserFixture(t).GetPasswordByUserID(t.Context(), project.ID, user.ID)
	require.NoError(t, err)
	require.NotEmpty(t, pw.EncodedHash)
	_, err = pw.Verify(t.Context(), newPass, harness.EnsureHasherFactory(t).Default())
	require.NoError(t, err)
}

// TestPasswordRegisterFlow_DuplicateEmail confirms a second registration with
// the same email keeps the flow on the signup step with
// error.user_already_exists. The definition has no user_already_exists
// transition, so the engine renders the error before create_user runs. A
// corrected email then completes the sign-up.
// A password over the server's cap passes the flow field (it has no maximum
// yet) and is refused by the password gate. Registration shows the refusal on
// the step, next to the password field, instead of failing the request, and a
// shorter password then completes the sign-up.
func TestPasswordRegisterFlow_PasswordOverTheCap(t *testing.T) {
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	server := harness.EnsureTestServer(t)
	client, err := helpers.NewApiClient(server.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passwordRegisterFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp)

	deployPrimary(t, project.ID)
	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeRegister,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID

	submitResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, flowHeaders.SetCookie)), &api.FlowSubmitRequest{
		GateProofs: currentSignupProofs(t, client, flowID, mustExtractZflow(t, flowHeaders.SetCookie)),
		Action:     "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email":                   jx.Raw(`"pwregister-overcap@example.com"`),
			"x-auth-methods#password": jx.Raw(`"` + strings.Repeat("a", domain.MaxPasswordLength+1) + `"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.SubmitFlowStepBadRequestHeaders{}, submitResp, helpers.MustMarshal(t, submitResp))
	badResp := submitResp.(*api.SubmitFlowStepBadRequestHeaders)
	badStep := badRequestStep(t, submitResp)
	require.Equal(t, "signup", badStep.Step.Name)
	errVal, errSet := badStep.Step.Error.Get()
	require.True(t, errSet, "expected an error on the step")
	require.Equal(t, "error.x-auth-methods#password_max_length", errVal)
	_, hasToken := badStep.HandoffToken.Get()
	require.False(t, hasToken, "no handoff token on a refused password")

	// Few enough characters, but more bytes than bcrypt takes: refused on the
	// step as well, not as a failed request.
	submitResp, err = client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, badResp.SetCookie)), &api.FlowSubmitRequest{
		GateProofs: currentSignupProofs(t, client, flowID, mustExtractZflow(t, badResp.SetCookie)),
		Action:     "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email":                   jx.Raw(`"pwregister-overcap@example.com"`),
			"x-auth-methods#password": jx.Raw(`"` + strings.Repeat("ü", 37) + `"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.SubmitFlowStepBadRequestHeaders{}, submitResp, helpers.MustMarshal(t, submitResp))
	badResp = submitResp.(*api.SubmitFlowStepBadRequestHeaders)
	badStep = badRequestStep(t, submitResp)
	require.Equal(t, "signup", badStep.Step.Name)
	require.Equal(t, "error.x-auth-methods#password_max_bytes", badStep.Step.Error.Or(""))

	retryResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, badResp.SetCookie)), &api.FlowSubmitRequest{
		GateProofs: currentSignupProofs(t, client, flowID, mustExtractZflow(t, badResp.SetCookie)),
		Action:     "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email":                   jx.Raw(`"pwregister-overcap@example.com"`),
			"x-auth-methods#password": jx.Raw(`"some-strong-password"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, retryResp, helpers.MustMarshal(t, retryResp))
	_, hasToken = retryResp.(*api.FlowResponseHeaders).Response.HandoffToken.Get()
	require.True(t, hasToken, "a password within the cap completes the sign-up")
}

func TestPasswordRegisterFlow_DuplicateEmail(t *testing.T) {
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	// Pre-seed a user with the email we'll try to register.
	const conflictEmail = "pwregister-conflict@example.com"
	emailAttr, err := domain.NewCreateAttribute("email", conflictEmail, domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               schemaURL,
		ID:                      "pwregister-conflict-seed",
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*emailAttr},
	}))

	server := harness.EnsureTestServer(t)
	client, err := helpers.NewApiClient(server.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passwordRegisterFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp)

	deployPrimary(t, project.ID)
	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeRegister,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	submitResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		GateProofs: currentSignupProofs(t, client, flowID, mustExtractZflow(t, flowHeaders.SetCookie)),
		Action:     "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email":                   jx.Raw(`"` + conflictEmail + `"`),
			"x-auth-methods#password": jx.Raw(`"some-strong-password"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	// Without a user_already_exists transition the engine surfaces the error
	// on the same step and the HTTP layer maps it to 400.
	require.IsType(t, &api.SubmitFlowStepBadRequestHeaders{}, submitResp, helpers.MustMarshal(t, submitResp))
	badResp := submitResp.(*api.SubmitFlowStepBadRequestHeaders)
	badStep := badRequestStep(t, submitResp)
	require.Equal(t, "signup", badStep.Step.Name, "duplicate email must keep flow on signup step")
	errVal, errSet := badStep.Step.Error.Get()
	require.True(t, errSet, "expected an error on the step")
	require.Equal(t, flowengine.StepErrorUserAlreadyExists, errVal)
	require.False(t, badStep.Step.Complete.Set, "expected non-terminal step")
	_, hasToken := badStep.HandoffToken.Get()
	require.False(t, hasToken, "no handoff token on rejected registration")

	// A corrected email continues the sign-up on the new attempt.
	retryResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, badResp.SetCookie)), &api.FlowSubmitRequest{
		GateProofs: currentSignupProofs(t, client, flowID, mustExtractZflow(t, badResp.SetCookie)),
		Action:     "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email":                   jx.Raw(`"pwregister-fresh@example.com"`),
			"x-auth-methods#password": jx.Raw(`"some-strong-password"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, retryResp, helpers.MustMarshal(t, retryResp))
	retryOK := retryResp.(*api.FlowResponseHeaders)
	require.Equal(t, "done", retryOK.Response.Step.Name)
	require.True(t, retryOK.Response.Step.Complete.Set, "expected terminal step")
}

// passwordLoginFlowDefinition mirrors examples/01-password-login.
func passwordLoginFlowDefinition(userSchemaURL string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "password-login",
		UserSchema: userSchemaURL,
		Purposes:   api.FlowDefinitionPurposes{"login": "identifier"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("password")},
				}),
			},
			{
				Name:   "password",
				Fields: []string{"x-auth-methods#password"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}

// passwordRegisterFlowDefinition mirrors examples/02-password-register.
func passwordRegisterFlowDefinition(userSchemaURL string) api.FlowDefinition {
	createUser := api.FlowDefinitionStepOnSuccessCreateUser
	return api.FlowDefinition{
		Name:       "password-register",
		UserSchema: userSchemaURL,
		Purposes:   api.FlowDefinitionPurposes{"register": "signup"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:      "signup",
				Fields:    []string{"email", "x-auth-methods#password"},
				OnSuccess: api.NewOptFlowDefinitionStepOnSuccess(createUser),
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}

// passwordLoginFlowWithNotFoundFlowDefinition adds a user_not_found outcome
// pointing to a `not_found` terminal so the unknown-email path is observable.
func passwordLoginFlowWithNotFoundFlowDefinition(userSchemaURL string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "password-login-with-not-found",
		UserSchema: userSchemaURL,
		Purposes:   api.FlowDefinitionPurposes{"login": "identifier"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit":         api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("password")},
					"user_not_found": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("not_found")},
				}),
			},
			{
				Name:   "password",
				Fields: []string{"x-auth-methods#password"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
			{
				Name:     "not_found",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}
