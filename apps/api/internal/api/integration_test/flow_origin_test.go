//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestFlowOrigins covers which browser origins may open a flow of a project
// that lists its origins, and which may submit its steps. The server's own
// origin, from which its console previews the project's login, opens a flow
// but submits nothing to it, and neither does an opaque origin (`null`).
func TestFlowOrigins(t *testing.T) {
	t.Parallel()

	const appOrigin = "https://app.example.test"
	unauth, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	created, err := unauth.CreateProject(t.Context(), &api.CreateProjectRequest{
		Name:    helpers.ProjectName(),
		Origins: []api.ProjectOrigin{{Pattern: appOrigin, Kind: api.ProjectOriginKindPrimary}},
	})
	require.NoError(t, err)
	project, ok := created.(*api.CreateProjectResponse)
	require.True(t, ok, helpers.MustMarshal(t, created))
	harness.CleanupProject(t, project.ID)
	deployPrimary(t, string(project.ID))

	t.Run("an origin the project does not list cannot open a flow", func(t *testing.T) {
		resp, body := openFlow(t, project.ID, "https://evil.example.test")
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, string(body))
		assert.Equal(t, domain.ErrProjectOriginNotAllowed(nil).Code, errorCode(body), string(body))
	})

	t.Run("the server's own origin opens a flow but cannot submit to it", func(t *testing.T) {
		resp, body := openFlow(t, project.ID, helpers.ConsoleOrigin)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		var opened api.FlowResponse
		require.NoError(t, opened.UnmarshalJSON(body), string(body))
		zflow := flowCookie(t, resp)

		// Refused before the step runs: an error, whichever origin check
		// answers it, rather than the step.
		for _, origin := range []string{helpers.ConsoleOrigin, "null"} {
			resp, body := submitFlow(t, opened.ID, zflow, origin)
			assert.GreaterOrEqual(t, resp.StatusCode, http.StatusBadRequest, "Origin %s: %s", origin, body)
			assert.NotEmpty(t, errorCode(body), "Origin %s reached the step: %s", origin, body)
		}

		// The same submission from the project's own origin reaches the step,
		// which answers with a step rather than an error: what refused the two
		// above was their origin.
		_, body = submitFlow(t, opened.ID, zflow, appOrigin)
		var answered api.FlowResponse
		require.NoError(t, answered.UnmarshalJSON(body), string(body))
	})
}

// TestNoOriginServesTheLiveLoginConfig serves a caller with no Origin, and
// one from a console origin the project does not list, from the login config
// that is live on the project's primary origins.
func TestNoOriginServesTheLiveLoginConfig(t *testing.T) {
	t.Parallel()

	fixture := newOriginFixture(t)
	assertFlowCode(t, fixture.project, "", domain.ErrReleaseNoDefault().Code)
	assertFlowCode(t, fixture.project, helpers.ConsoleOrigin, domain.ErrReleaseNoDefault().Code)
	assertFlowCode(t, fixture.project, appOrigin, domain.ErrReleaseNotDeployed(nil).Code)

	user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  fixture.project,
		SchemaURL:  test_data.UserSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "no-default@example.com"),
	})
	require.NoError(t, err)
	password, err := fixture.client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "a-long-enough-password"}, api.SetUserPasswordParams{UserID: api.UserID(user.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SetUserPasswordErrorResponseStatusCode{}, password, helpers.MustMarshal(t, password))
	assert.Equal(t, http.StatusConflict, password.(*api.SetUserPasswordErrorResponseStatusCode).StatusCode)
	attempt, err := fixture.client.CreateAuthAttempt(t.Context(), &api.CreateAuthAttemptRequest{ProjectID: api.ProjectID(fixture.project)})
	require.NoError(t, err)
	require.IsType(t, &api.CreateAuthAttemptErrorResponseStatusCode{}, attempt, helpers.MustMarshal(t, attempt))
	assert.Equal(t, http.StatusConflict, attempt.(*api.CreateAuthAttemptErrorResponseStatusCode).StatusCode)

	fixture.applySeeded(t)

	for _, origin := range []string{"", helpers.ConsoleOrigin, appOrigin, wwwOrigin} {
		resp, body := openFlow(t, fixture.project, origin)
		require.Equal(t, http.StatusCreated, resp.StatusCode, "Origin %q: %s", origin, body)
	}
}

const (
	appOrigin     = "https://app.acme.com"
	wwwOrigin     = "https://www.acme.com"
	previewOrigin = "https://acme-git-sso-acmeinc.vercel.app"
)

// originFixture is a project that lists two primary origins and a preview
// pattern, with no login config yet.
type originFixture struct {
	project string
	client  *helpers.ApiClient
}

func newOriginFixture(t *testing.T) originFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	fixture := originFixture{project: project.ID, client: client}
	for _, origin := range []domain.Origin{
		{Pattern: appOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: wwwOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: "https://*-acmeinc.vercel.app", Kind: domain.OriginKindPreview},
	} {
		fixture.addOrigin(t, origin)
	}
	return fixture
}

func (f originFixture) addOrigin(t *testing.T, origin domain.Origin) {
	t.Helper()
	_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), f.project, origin)
	require.NoError(t, err)
}

// applySeeded makes the project's seeded flow definitions its login config
// and answers the version that is live.
func (f originFixture) applySeeded(t *testing.T) api.ReleaseID {
	t.Helper()
	listResp, err := f.client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionListResponse{}, listResp, helpers.MustMarshal(t, listResp))
	var definitions []api.FlowDefinition
	for _, definition := range listResp.(*api.FlowDefinitionListResponse).FlowDefinitions {
		definitions = append(definitions, definition.FlowDefinition)
	}
	require.NotEmpty(t, definitions, "a seeded project should hold at least one flow definition")
	return helpers.ApplyLoginConfig(t, f.client, api.ProjectID(f.project), api.ConfigurationBundle{FlowDefinitions: definitions}).Version
}

// deployPreview serves the release on previewOrigin through the service:
// no operation does.
func (f originFixture) deployPreview(t *testing.T, releaseID api.ReleaseID) {
	t.Helper()
	_, err := service.NewDeploymentService(harness.EnsureServiceDB(t), harness.EnsureVariableService(t)).Create(t.Context(), service.CreateDeploymentInput{
		ProjectID:  f.project,
		ReleaseID:  string(releaseID),
		OriginKind: domain.DeploymentOriginKindPreview,
		Origins:    []string{previewOrigin},
		Reason:     domain.DeploymentReasonDeploy,
		PreviewTTL: time.Hour,
	})
	require.NoError(t, err)
}

// TestDeploymentFreezesOrigins serves a primary origin only while the newest
// primary deployment names it and the project lists it. An origin added since
// waits for a deploy, one removed stops at once, and once a deploy has left it
// out it stays out when it comes back.
func TestDeploymentFreezesOrigins(t *testing.T) {
	t.Parallel()

	const added = "https://added.acme.com"
	assertOpens := func(t *testing.T, projectID, origin string) {
		t.Helper()
		resp, body := openFlow(t, projectID, origin)
		require.Equal(t, http.StatusCreated, resp.StatusCode, "Origin %q: %s", origin, body)
	}
	fixture := newOriginFixture(t)
	deployPrimary(t, fixture.project)
	assertOpens(t, fixture.project, appOrigin)

	fixture.addOrigin(t, domain.Origin{Pattern: added, Kind: domain.OriginKindPrimary})
	assertFlowCode(t, fixture.project, added, domain.ErrReleaseNotDeployed(nil).Code)
	deployPrimary(t, fixture.project)
	assertOpens(t, fixture.project, added)

	require.NoError(t, harness.EnsureProjectService(t).RemoveOrigin(t.Context(), fixture.project, appOrigin))
	resp, body := openFlow(t, fixture.project, appOrigin)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, string(body))
	assert.Equal(t, domain.ErrProjectOriginNotAllowed(nil).Code, errorCode(body))

	deployPrimary(t, fixture.project)
	fixture.addOrigin(t, domain.Origin{Pattern: appOrigin, Kind: domain.OriginKindPrimary})
	assertFlowCode(t, fixture.project, appOrigin, domain.ErrReleaseNotDeployed(nil).Code)
}

func assertFlowCode(t *testing.T, projectID, origin, code string) {
	t.Helper()
	resp, body := openFlow(t, projectID, origin)
	assert.Equal(t, http.StatusConflict, resp.StatusCode, "Origin %q: %s", origin, body)
	assert.Equal(t, code, errorCode(body), "Origin %q: %s", origin, body)
}

// TestFlowSubmitFromLivePreview pins that submit admits a live preview Origin
// through Gate (not primary-only validation). Primary-only would answer
// req.invalid for a preview URL; Gate reaches the step when a preview row is live.
func TestFlowSubmitFromLivePreview(t *testing.T) {
	t.Parallel()

	fixture := newOriginFixture(t)
	fixture.deployPreview(t, fixture.applySeeded(t))

	resp, body := openFlow(t, fixture.project, previewOrigin)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
	var opened api.FlowResponse
	require.NoError(t, opened.UnmarshalJSON(body), string(body))
	zflow := flowCookie(t, resp)

	resp, body = submitFlow(t, opened.ID, zflow, previewOrigin)
	require.NotEqual(t, domain.ErrRequestInvalid().Code, errorCode(body),
		"live preview Origin must not be refused as req.invalid: %s", body)
	assert.Less(t, resp.StatusCode, http.StatusBadRequest, "Origin %s: %s", previewOrigin, body)
	var answered api.FlowResponse
	require.NoError(t, answered.UnmarshalJSON(body), string(body))
}

// TestOriginlessFlowContinues opens a flow with no Origin, as a native app or a
// backend does, and submits its first step on a server reached at a host the
// project does not list. The harness's server leaves out the production
// request-host middleware the host fallback comes from, so this one runs
// behind it.
func TestOriginlessFlowContinues(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	internalapi.MountAPI(mux, func(next http.Handler) http.Handler {
		return harness.SpecChecked(t, internalapi.WithRequestHostMiddleware(internalapi.WithFlowCookies(next)))
	}, func(next http.Handler) http.Handler { return next }, harness.EnsureAPIServers(t))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	base := server.URL + client.PathPrefix
	const host = "auth.acme.test"
	fixture := newOriginFixture(t)
	deployPrimary(t, fixture.project)

	body, err := json.Marshal(map[string]string{"project_id": fixture.project, "purpose": "login"})
	require.NoError(t, err)
	resp, body := postFlowAtHost(t, base+"/flows", body, host, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
	var opened api.FlowResponse
	require.NoError(t, opened.UnmarshalJSON(body), string(body))

	body, err = json.Marshal(map[string]any{
		"action": "submit",
		"fields": map[string]string{"email": "nobody@example.test"},
	})
	require.NoError(t, err)
	resp, body = postFlowAtHost(t, base+"/flows/"+opened.ID+"/submit", body, host, flowCookieFrom(t, resp))
	assert.Less(t, resp.StatusCode, http.StatusBadRequest, string(body))
}

// postFlowAtHost posts to url with no Origin, as a request to host.
func postFlowAtHost(t *testing.T, url string, body []byte, host string, cookie *http.Cookie) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, bytes.NewReader(body))
	require.NoError(t, err)
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, respBody
}

// openFlow starts a login flow the way a browser on origin does. Sent raw:
// the generated client cannot set an opaque Origin.
func openFlow(t *testing.T, projectID, origin string) (*http.Response, []byte) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"project_id": projectID, "purpose": "login"})
	require.NoError(t, err)
	return postFlow(t, "/flows", body, origin, nil)
}

// submitFlow submits an email to the flow's first step from origin.
func submitFlow(t *testing.T, flowID, zflow, origin string) (*http.Response, []byte) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"action": "submit",
		"fields": map[string]string{"email": "nobody@example.test"},
	})
	require.NoError(t, err)
	return postFlow(t, "/flows/"+flowID+"/submit", body, origin, &http.Cookie{Name: internalapi.FlowCookieName(flowID), Value: zflow})
}

func postFlow(t *testing.T, path string, body []byte, origin string, cookie *http.Cookie) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.APIBaseURL(t)+path, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, respBody
}

func flowCookie(t *testing.T, resp *http.Response) string {
	t.Helper()
	return flowCookieFrom(t, resp).Value
}

// flowCookieFrom is the flow cookie resp sets, to send back with the flow's
// next request. It is the first one: the others delete flow cookies.
func flowCookieFrom(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()
	for _, cookie := range resp.Cookies() {
		if strings.HasPrefix(cookie.Name, "_zflow_") {
			return &http.Cookie{Name: cookie.Name, Value: cookie.Value}
		}
	}
	require.Fail(t, "no flow cookie", resp.Header.Values("Set-Cookie"))
	return nil
}

// errorCode is the code of an error response, "" when body is not one.
func errorCode(body []byte) string {
	var details api.ErrorDetails
	if err := details.UnmarshalJSON(body); err != nil {
		return ""
	}
	return string(details.Code)
}
