//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestFlowSSOSubmitRedirectsToProvider covers the sso submission: the
// redirect step carries the authorize URL built from the issued state
// record, the response binds the browser with the cookie, and the record
// pins the connection revision of the submission, the return target and
// the PKCE verifier the challenge was derived from.
func TestFlowSSOSubmitRedirectsToProvider(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)
	admitLoginOrigin(t, f.project.ID)
	// Static endpoints: the client is built without a discovery fetch.
	connection := helpers.OIDCConnection("google")
	oidcConn := connection.Oidc.Value
	oidcConn.AuthorizationEndpoint = api.NewOptString("https://accounts.example.test/authorize")
	oidcConn.TokenEndpoint = api.NewOptString("https://accounts.example.test/token")
	oidcConn.UserinfoEndpoint = api.NewOptString("https://accounts.example.test/userinfo")
	oidcConn.JwksURI = api.NewOptString("https://accounts.example.test/keys")
	// The document carries a reference; the engine fills it from the
	// project's variables when it builds the authorize URL.
	oidcConn.ClientID = "${{ GOOGLE_CLIENT_ID }}"
	connection.Oidc = api.NewOptConnectionOidc(oidcConn)
	// A save is refused while a variable it names has no value, so the
	// value comes first. A deployment freezes the variables.
	varsResp, err := f.client.SetVariables(t.Context(), api.UpdateVariablesRequest{
		"GOOGLE_CLIENT_ID": api.NewVariableScalarVariableInput(api.NewStringVariableScalar("google-client")),
	}, api.SetVariablesParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	require.IsType(t, &api.VariablesByKind{}, varsResp, helpers.MustMarshal(t, varsResp))
	created := f.create(t, connection)

	f.enableSSO(t)
	defResp, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: ssoLoginFlowDefinition(apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)),
	}, api.PublishFlowDefinitionParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))

	deployPrimary(t, string(f.projectID()))
	createResp, err := f.client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	// Sent raw: the generated client surfaces only the first Set-Cookie
	// line, and this response has two.
	returnTarget := url.URL{Scheme: "https", Host: "login.example.test", Path: "/login", RawQuery: "flow=" + flowID}
	submission := api.FlowSubmitRequest{
		Action:        "sso",
		SSOProviderID: api.NewOptString("google"),
		ReturnTarget:  api.NewOptString(returnTarget.String()),
	}
	body, err := submission.MarshalJSON()
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.APIBaseURL(t)+"/projects/"+string(f.projectID())+"/flows/"+flowID+"/submit", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://login.example.test")
	req.AddCookie(&http.Cookie{Name: internalapi.FlowCookieName(flowID), Value: zflow})
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(respBody))
	var ok api.FlowResponse
	require.NoError(t, ok.UnmarshalJSON(respBody), string(respBody))

	step := ok.Step
	require.Equal(t, "sso-redirect", step.Name)
	require.Equal(t, "sso.redirect.title", step.Texts.Value.TitleKey.Value)
	require.Empty(t, step.Fields)
	require.Empty(t, step.Actions)
	require.True(t, step.RedirectURL.IsSet(), "the redirect step carries the authorize url")
	redirect := step.RedirectURL.Value
	require.Equal(t, "https://accounts.example.test/authorize", redirect.Scheme+"://"+redirect.Host+redirect.Path)
	query := redirect.Query()
	require.Equal(t, "google-client", query.Get("client_id"))
	require.Equal(t, "https://login.example.test/__nextgen/idp/google/callback", query.Get("redirect_uri"))
	require.Equal(t, "code", query.Get("response_type"))
	require.Equal(t, "openid", query.Get("scope"))
	require.Equal(t, "S256", query.Get("code_challenge_method"))
	require.NotEmpty(t, query.Get("state"))
	require.NotEmpty(t, query.Get("nonce"))

	// The flow cookie is re-sealed first, then the binding cookie. Without a
	// request host the handler keeps Secure, so the binding cookie carries
	// the __Host- prefix.
	cookies := resp.Cookies()
	require.Len(t, cookies, 2, resp.Header.Values("Set-Cookie"))
	require.Equal(t, internalapi.FlowCookieName(flowID), cookies[0].Name)
	require.NotEmpty(t, cookies[0].Value)
	binding := cookies[1]
	require.Equal(t, "__Host-_zsso", binding.Name)
	require.True(t, binding.HttpOnly)
	require.True(t, binding.Secure)
	require.Equal(t, http.SameSiteLaxMode, binding.SameSite)
	require.Equal(t, "/", binding.Path)
	require.Equal(t, int(domain.AuthAttemptTTL.Seconds()), binding.MaxAge)

	// A revision created after the submission is not the pinned one.
	revised := helpers.OIDCConnection("google")
	revised.DisplayName = "Google Workspace"
	revisedResp := f.revise(t, revised)
	require.NotEqual(t, created.RevisionID, revisedResp.RevisionID)

	stmts := harness.EnsureServiceDB(t).Statements()
	record, err := stmts.ConsumeSSOState(t.Context(), f.project.ID, domain.HashSecret(query.Get("state")), binding.Value)
	require.NoError(t, err, "the state in the URL and the nonce in the cookie find the record")
	require.NotEmpty(t, record.AuthAttemptID)
	require.Equal(t, "google", record.Pending.ProviderSlug)
	require.Equal(t, created.RevisionID, record.Pending.ConnectionRevisionID)
	require.Equal(t, "https://login.example.test/__nextgen/idp/google/callback", record.Pending.RedirectURI)
	require.Equal(t, returnTarget.String(), record.Pending.ReturnTarget)
	require.Equal(t, query.Get("nonce"), record.Pending.OIDCNonce)

	crypter, err := harness.EnsureKeyService(t).GetProjectCrypter(t.Context(), f.project.ID, domain.EncryptionKeyPurposeSecret)
	require.NoError(t, err)
	verifier, err := record.Pending.DecryptPKCEVerifier(crypter)
	require.NoError(t, err)
	require.Equal(t, oidc.NewSHACodeChallenge(verifier.Reveal()), query.Get("code_challenge"), "the challenge is derived from the stored verifier")
}
