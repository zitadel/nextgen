//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
// Only configuration sets the root account's credentials (ADR 098 §2), so
// settings that ask everyone for a passkey lock it out and no one else: a
// sign-in sets up none for it (TestAppSignIn). The cloud's login checks
// (apps/cloud/checks) send people they sign up themselves, who do add one, so
// they cannot see that.
func TestRootAccountSignsInToThePlatformProject(t *testing.T) {
	// Not parallel, on a harness of its own: like
	// TestPlatformProjectSignsInFromTheConsole it seeds the one platform
	// project and removes it before the tests that share it start.
	rootID := "user_root" + helpers.RandString(8)
	h := &helpers.Harness{DB: harness.DB, ReservedPlatformProject: true, RootUserID: rootID}
	email, password := strings.ToLower(helpers.RandString(10))+"@example.com", helpers.RandString(32)

	h.BootstrapPlatformProject(t)
	// TestMain reports what the shared harness's server answered, not this
	// one's.
	t.Cleanup(func() {
		assert.Zero(t, h.ReportSpecConformance(0), "the server gave an answer the API's spec does not allow, listed above")
	})
	require.NoError(t, platformbootstrap.EnsureDeployed(t.Context(), helpers.BuiltinSchemaBaseURL, time.Now(),
		helpers.ConsoleOrigin, platformbootstrap.OAuth{}, h.EnsureProjectService(t), h.EnsureReleaseService(t), h.EnsureDeploymentService(t)))
	require.NoError(t, users.Import(t.Context(), h.EnsureServiceDB(t), h.EnsureHashValidator(t), "", helpers.BuiltinSchemaBases(),
		[]string{rootUserFile(t, h, rootID, email, password)}))

	root, err := h.EnsureUserService(t).GetUserByID(t.Context(), service.GetUserInput{ProjectID: domain.PlatformProjectID, UserID: rootID})
	require.NoError(t, err)
	require.Equal(t, deployedUserSchema(t, h), root.SchemaURL,
		"the root account is not a user of the schema the platform project deploys, so this is not the account a deployment has")

	client, err := helpers.NewApiClient(h.EnsureTestServer(t).URL)
	require.NoError(t, err)
	res, err := client.CreateSignIn(t.Context(),
		&api.CreateSignInRequest{Identifier: api.NewOptString(email), Password: api.NewOptString(password)},
		api.CreateSignInParams{ProjectID: api.ProjectID(domain.PlatformProjectID), Origin: api.NewOptString(helpers.ConsoleOrigin)})
	require.NoError(t, err)
	const lockedOut = "the platform's sign-in does not let in an account that holds an email and a password and nothing else. " +
		"The root account is one: only configuration gives it a credential, so it is locked out of the console. It got: %s"
	require.IsType(t, &api.SignInResponseHeaders{}, res, lockedOut, helpers.MustMarshal(t, res))
	answer := res.(*api.SignInResponseHeaders).Response
	require.Equal(t, api.SignInResponseStateDone, answer.State, lockedOut, helpers.MustMarshal(t, res))
	signedIn, err := h.EnsureSessionService(t).Exchange(t.Context(),
		service.ExchangeInput{ProjectID: domain.PlatformProjectID, HandoffToken: answer.HandoffToken.Value})
	require.NoError(t, err)
	require.Equal(t, &rootID, signedIn.UserID)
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
