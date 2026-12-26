//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-faster/jx"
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
// root account that holds an email and a password, as a deployment does, and
// signs that account in from the console's origin.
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
	email := strings.ToLower(helpers.RandString(10)) + "@example.com"
	password := helpers.RandString(32)

	require.Equal(t, domain.PlatformProjectID, h.EnsurePlatformProject(t).ID)
	t.Cleanup(func() {
		_, _ = h.EnsureServiceDB(t).Statements().DeleteProjectByID(context.Background(), domain.PlatformProjectID)
	})
	require.NoError(t, platformbootstrap.EnsureDeployed(t.Context(), helpers.BuiltinSchemaBaseURL, time.Now(),
		helpers.ConsoleOrigin, platformbootstrap.OAuth{}, h.EnsureProjectService(t), h.EnsureReleaseService(t), h.EnsureDeploymentService(t)))
	require.NoError(t, users.Import(t.Context(), h.EnsureServiceDB(t), h.EnsureHashValidator(t), "", helpers.BuiltinSchemaBases(),
		[]string{rootUserFile(t, h, rootID, email, password)}))

	handoff := signInToPlatform(t, h, map[api.FieldType]string{
		api.FieldTypeEmail:    email,
		api.FieldTypePassword: password,
	})
	signedIn, err := h.EnsureSessionService(t).Exchange(t.Context(),
		service.ExchangeInput{ProjectID: domain.PlatformProjectID, HandoffToken: handoff})
	require.NoError(t, err)
	require.Equal(t, &rootID, signedIn.UserID)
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

// rootLockedOut is what a sign-in the root account cannot finish means.
const rootLockedOut = "the platform's sign-in asks for more than an email and a password, " +
	"and only configuration gives the root account a credential: it is locked out of the console"

// signInToPlatform goes through the platform project's sign-in from the
// console's origin until it is done, and returns the handoff token, for an account that holds what known
// says, by the kind of field that asks for it, and nothing else. It fills in
// what a step asks for and passes over a step that only offers more. The test
// fails where the account can go no further.
func signInToPlatform(t *testing.T, h *helpers.Harness, known map[api.FieldType]string) string {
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

	var steps []string
	for len(steps) < 10 {
		if handoff, done := answer.Response.HandoffToken.Get(); done {
			return handoff
		}
		step := answer.Response.Step
		steps = append(steps, step.Name)
		taken := strings.Join(steps, ", ")
		require.NotEqual(t, api.FlowStepPurposeRegister, step.Purpose.Value,
			"the sign-in took the root account for somebody new (steps: %s)", taken)
		require.Empty(t, step.Error.Value, "the sign-in refused the root account (steps: %s)", taken)

		fields := api.FlowSubmitRequestFields{}
		for _, field := range step.Fields {
			if value, ok := known[field.Type]; ok {
				fields[field.Name] = jx.Raw(helpers.MustMarshal(t, value))
			}
		}
		// A step whose fields the account can fill in is submitted. Of a step
		// without any, only a way past it is open: a passkey is not the
		// account's to use or to add.
		kind := api.FlowStepActionKindSubmit
		if len(step.Fields) == 0 || len(fields) < len(step.Fields) {
			kind = api.FlowStepActionKindNavigate
		}
		next := slices.IndexFunc(step.Actions, func(action api.FlowStepAction) bool { return action.Kind == kind })
		require.GreaterOrEqual(t, next, 0, "%s (steps: %s, offered: %s)", rootLockedOut, taken, helpers.MustMarshal(t, step.Actions))

		submitted, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, answer.SetCookie)),
			&api.FlowSubmitRequest{Action: step.Actions[next].Name, Fields: api.NewOptFlowSubmitRequestFields(fields)},
			api.SubmitFlowStepParams{ProjectID: platform, FlowID: answer.Response.ID, Origin: origin})
		require.NoError(t, err)
		if refused, ok := submitted.(*api.SubmitFlowStepBadRequestHeaders); ok {
			require.Fail(t, rootLockedOut, "steps: %s, answered: %s", taken, helpers.MustMarshal(t, refused.Response))
		}
		require.IsType(t, &api.FlowResponseHeaders{}, submitted, "after %s: %s", taken, helpers.MustMarshal(t, submitted))
		answer = submitted.(*api.FlowResponseHeaders)
	}
	require.Fail(t, "the sign-in does not end", "steps: %s", strings.Join(steps, ", "))
	return ""
}
