//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	platformbootstrap "github.com/zitadel/nextgen/internal/bootstrap/platform"
	"github.com/zitadel/nextgen/internal/bootstrap/users"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestRootAccountSignsInToThePlatformProject seeds the platform project and a
// root account that holds an email and a password, in the steps a deployment
// does (seeder.seed in cmd/server), and signs that account in from the
// console's origin.
//
// Only configuration sets the root account's credentials (ADR 098 §2), so a
// sign-in that makes everyone add a passkey locks it out and no one else: the
// API refuses to enroll one for it. The cloud's login checks (apps/cloud/checks)
// send people they sign up themselves, who do enroll one, so they cannot see
// that.
func TestRootAccountSignsInToThePlatformProject(t *testing.T) {
	// Not parallel, on a harness of its own: like
	// TestPlatformProjectSignsInFromTheConsole it seeds the one platform
	// project and removes it before the tests that share it start.
	rootID := "user_root" + helpers.RandString(8)
	h := &helpers.Harness{DB: harness.DB, ReservedPlatformProject: true, RootUserID: rootID}
	known := map[api.FieldType]string{
		api.FieldTypeEmail:    strings.ToLower(helpers.RandString(10)) + "@example.com",
		api.FieldTypePassword: helpers.RandString(32),
	}

	h.BootstrapPlatformProject(t)
	// TestMain reports what the shared harness's server answered, not this
	// one's.
	t.Cleanup(func() {
		assert.Zero(t, h.ReportSpecConformance(0), "the server gave an answer the API's spec does not allow, listed above")
	})
	require.NoError(t, platformbootstrap.EnsureDeployed(t.Context(), helpers.BuiltinSchemaBaseURL, time.Now(),
		helpers.ConsoleOrigin, platformbootstrap.OAuth{}, h.EnsureProjectService(t), h.EnsureReleaseService(t), h.EnsureDeploymentService(t)))
	require.NoError(t, users.Import(t.Context(), h.EnsureServiceDB(t), h.EnsureHashValidator(t), "", helpers.BuiltinSchemaBases(),
		[]string{rootUserFile(t, h, rootID, known[api.FieldTypeEmail], known[api.FieldTypePassword])}))

	root, err := h.EnsureUserService(t).GetUserByID(t.Context(), service.GetUserInput{ProjectID: domain.PlatformProjectID, UserID: rootID})
	require.NoError(t, err)
	require.Equal(t, deployedUserSchema(t, h), root.SchemaURL,
		"the root account is not a user of the schema the platform project deploys, so this is not the account a deployment has")

	handoff, dead := signInToPlatform(t, h, known)
	require.NotEmpty(t, handoff, "the platform's sign-in lets no account in that holds an email and a password and nothing else. "+
		"The root account is one: only configuration gives it a credential, so it is locked out of the console. Tried:\n%s", strings.Join(dead, "\n"))
	signedIn, err := h.EnsureSessionService(t).Exchange(t.Context(),
		service.ExchangeInput{ProjectID: domain.PlatformProjectID, HandoffToken: handoff})
	require.NoError(t, err)
	require.Equal(t, &rootID, signedIn.UserID)

	// Logins that let the root account in and one that does not, whatever the
	// shipped one is like: they hold what this test calls a lockout to it.
	action := func(name string, kind domain.FlowActionKind) domain.FlowStepAction {
		return domain.FlowStepAction{Name: name, Kind: kind}
	}
	register := domain.FlowDefinitionPurposeRegister
	for _, login := range []struct {
		name string
		// first comes before the email, last after the password.
		first, last *domain.FlowDefinitionStep
		lockedOut   string
	}{
		{
			name: "a passkey, with the link to sign up before the one to the email",
			first: &domain.FlowDefinitionStep{
				Name: "welcome",
				Actions: []domain.FlowStepAction{
					action("passkey", domain.FlowActionKindPasskey),
					action("sign_up", domain.FlowActionKindNavigate),
					action("email", domain.FlowActionKindNavigate),
				},
				Transitions: map[string]domain.FlowStepTransition{
					"passkey": {Target: "done"}, "sign_up": {Purpose: &register}, "email": {Target: "identifier"},
				},
			},
		},
		{
			name: "a page with only a button to continue",
			first: &domain.FlowDefinitionStep{
				Name:        "welcome",
				Actions:     []domain.FlowStepAction{action("submit", domain.FlowActionKindSubmit)},
				Transitions: map[string]domain.FlowStepTransition{"submit": {Target: "identifier"}},
			},
		},
		{
			name: "a passkey everyone has to add",
			last: &domain.FlowDefinitionStep{
				Name:        "enroll",
				Actions:     []domain.FlowStepAction{action("passkey_register", domain.FlowActionKindPasskeyRegister)},
				Transitions: map[string]domain.FlowStepTransition{"passkey_register": {Target: "done"}},
			},
			lockedOut: "identifier > password > enroll: nothing is open to it",
		},
	} {
		t.Run(login.name, func(t *testing.T) {
			deployPlatformLogin(t, h, login.first, login.last)
			handoff, dead := signInToPlatform(t, h, known)
			if login.lockedOut != "" {
				require.Empty(t, handoff)
				require.Contains(t, strings.Join(dead, "\n"), login.lockedOut)
				return
			}
			require.NotEmpty(t, handoff, strings.Join(dead, "\n"))
		})
	}
}

// deployedUserSchema is the id of the user schema the platform project's live
// release serves.
func deployedUserSchema(t *testing.T, h *helpers.Harness) string {
	t.Helper()
	ctx := service.WithAuthzListUnrestricted(t.Context())
	live, err := h.EnsureDeploymentService(t).List(ctx, service.ListDeploymentsInput{ProjectID: domain.PlatformProjectID, Live: true})
	require.NoError(t, err)
	require.Len(t, live.Items, 1)
	release, err := h.EnsureReleaseService(t).Get(ctx, domain.PlatformProjectID, live.Items[0].ReleaseID)
	require.NoError(t, err)
	pins := release.Pins(domain.ReleasePointerKindSchema)
	require.Len(t, pins, 1, "the platform project deploys one user schema")
	for _, pin := range pins {
		return pin.RevisionID
	}
	return ""
}

// deployPlatformLogin deploys a login by email and password to the platform
// project, with the step first before the email and last after the password,
// where they are given.
func deployPlatformLogin(t *testing.T, h *helpers.Harness, first, last *domain.FlowDefinitionStep) {
	t.Helper()
	const password = "x-auth-methods#password"
	login, afterPassword := "identifier", "done"
	show, createUser := domain.FlowStepCompleteShow, domain.FlowOnSuccessCreateUser
	var steps []domain.FlowDefinitionStep
	if first != nil {
		login, steps = first.Name, append(steps, *first)
	}
	if last != nil {
		afterPassword, steps = last.Name, append(steps, *last)
	}
	form := func(name string, field domain.Field, next string, onSuccess *domain.FlowOnSuccess) domain.FlowDefinitionStep {
		return domain.FlowDefinitionStep{
			Name: name, Fields: []domain.Field{field}, OnSuccess: onSuccess,
			Actions:     []domain.FlowStepAction{{Name: "submit", Kind: domain.FlowActionKindSubmit, Primary: true}},
			Transitions: map[string]domain.FlowStepTransition{"submit": {Target: next}},
		}
	}
	steps = append(steps,
		form("identifier", "email", "password", nil),
		form("password", password, afterPassword, nil),
		form("register", "email", "register-password", nil),
		form("register-password", password, "done", &createUser),
		domain.FlowDefinitionStep{Name: "done", Complete: &show},
	)
	built, err := h.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID: domain.PlatformProjectID,
		FlowDefinitions: []service.BuildFlowDefinition{{Request: service.FlowDefinitionRequest{
			ProjectID: domain.PlatformProjectID, Name: "login", SchemaVersion: "1.0.0", UserSchema: "human-user",
			Purposes: map[string]string{"login": login, "register": "register"}, Steps: steps,
		}}},
	})
	require.NoError(t, err)
	_, err = h.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: domain.PlatformProjectID, ReleaseID: built.Release.ID,
		To: domain.DeployToPrimary(), Reason: domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
}

// rootUserFile writes the bootstrap user document of a root account that holds
// an email and a password, and returns its path.
func rootUserFile(t *testing.T, h *helpers.Harness, id, email, password string) string {
	t.Helper()
	hash, err := h.EnsureHasher(t).Hash(t.Context(), password)
	require.NoError(t, err)
	doc, err := json.Marshal(map[string]any{
		"header": map[string]any{
			"project_id": domain.PlatformProjectID,
			"schema_url": apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
			"id":         id,
		},
		"attributes": map[string]any{
			"username": email, "email": email,
			"zitadel.source": "cli", "zitadel.default_user": true,
		},
		"authenticators": map[string]any{"password": map[string]any{"encoded_hash": hash, "change_required": false}},
	})
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "root.json")
	require.NoError(t, os.WriteFile(path, doc, 0o600))
	return path
}

// signInToPlatform looks for a way through the platform project's sign-in,
// from the console's origin, for an account that holds what known says, by the
// kind of field that asks for it, and nothing else. It returns the handoff
// token of the first one that gets in, or none and where each one ended.
//
// Only the next answer tells where an action leads, so where a step offers
// several, each is tried from a new sign-in.
func signInToPlatform(t *testing.T, h *helpers.Harness, known map[api.FieldType]string) (handoff string, dead []string) {
	t.Helper()
	for ways := [][]string{nil}; len(ways) > 0; {
		way := ways[0]
		handoff, end, others := walkPlatformSignIn(t, h, known, way)
		if handoff != "" {
			return handoff, dead
		}
		dead = append(dead, end)
		ways = append(others, ways[1:]...)
	}
	return "", dead
}

// walkPlatformSignIn starts a sign-in, takes the actions way names and then
// the first one open to the account at every further step. It returns the
// handoff token, or where the sign-in ended without one, and the ways it
// passed by.
func walkPlatformSignIn(t *testing.T, h *helpers.Harness, known map[api.FieldType]string, way []string) (handoff, end string, others [][]string) {
	t.Helper()
	client, err := helpers.NewApiClient(h.EnsureTestServer(t).URL)
	require.NoError(t, err)
	console, err := url.Parse(helpers.ConsoleOrigin)
	require.NoError(t, err)
	origin := api.NewOptURI(*console)
	platform := api.ProjectID(domain.PlatformProjectID)

	opened, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{Purpose: api.CreateFlowRequestPurposeLogin},
		api.CreateFlowParams{ProjectID: platform, Origin: origin})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, opened, helpers.MustMarshal(t, opened))
	answer := opened.(*api.FlowResponseHeaders)

	var steps, taken []string
	for {
		if handoff, done := answer.Response.HandoffToken.Get(); done {
			return handoff, "", nil
		}
		step := answer.Response.Step
		stop := func(why string) (string, string, [][]string) {
			return "", "- " + strings.Join(append(steps, step.Name), " > ") + ": " + why, others
		}
		fields, actions := openToAccount(t, step, known)
		switch {
		case step.Error.Value != "":
			return stop("refused with " + step.Error.Value)
		case step.Purpose.Value == api.FlowStepPurposeRegister:
			return stop("that is a sign-up")
		case slices.Contains(steps, step.Name):
			return stop("back where it was")
		case len(actions) == 0:
			offered := make([]string, len(step.Actions))
			for i, action := range step.Actions {
				offered[i] = action.Name
			}
			asked := make([]string, len(step.Fields))
			for i, field := range step.Fields {
				asked[i] = field.Name
			}
			return stop(fmt.Sprintf("nothing is open to it, asked for %q and offered %q", asked, offered))
		}
		steps = append(steps, step.Name)
		action := actions[0]
		if len(taken) < len(way) {
			action = way[len(taken)]
		} else {
			for _, other := range actions[1:] {
				others = append(others, append(slices.Clone(taken), other))
			}
		}
		taken = append(taken, action)

		submitted, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, answer.SetCookie)),
			&api.FlowSubmitRequest{Action: action, Fields: api.NewOptFlowSubmitRequestFields(fields)},
			api.SubmitFlowStepParams{ProjectID: platform, FlowID: answer.Response.ID, Origin: origin})
		require.NoError(t, err)
		if refused, ok := submitted.(*api.SubmitFlowStepBadRequestHeaders); ok {
			return stop(action + " is refused: " + helpers.MustMarshal(t, refused.Response))
		}
		require.IsType(t, &api.FlowResponseHeaders{}, submitted, "after %s: %s", strings.Join(steps, ", "), helpers.MustMarshal(t, submitted))
		answer = submitted.(*api.FlowResponseHeaders)
	}
}

// openToAccount is what the account fills in on step and the actions open to
// it, the ones that get on with the sign-in first. A step can be submitted
// when the account has all it requires, which may be nothing. A passkey is
// not the account's to use or to add, and going back gets nowhere.
func openToAccount(t *testing.T, step api.FlowStep, known map[api.FieldType]string) (api.FlowSubmitRequestFields, []string) {
	t.Helper()
	fields := api.FlowSubmitRequestFields{}
	complete := true
	for _, field := range step.Fields {
		if value, ok := known[field.Type]; ok {
			fields[field.Name] = jx.Raw(helpers.MustMarshal(t, value))
		} else if len(field.Value) > 0 {
			fields[field.Name] = field.Value
		} else if field.Required.Value {
			complete = false
		}
	}
	var submits, links []string
	for _, action := range step.Actions {
		switch action.Kind {
		case api.FlowStepActionKindSubmit:
			if complete {
				submits = append(submits, action.Name)
			}
		case api.FlowStepActionKindNavigate:
			links = append(links, action.Name)
		}
	}
	return fields, append(submits, links...)
}
