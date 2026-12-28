//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestOAuthClientAdmissionPolicy is the `client_admission` policy over HTTP
// from end to end (ADR 082 §9): a project that publishes none admits a
// client by its document from any host, one that names hosts admits a
// document from those alone and fetches no other, and a client the policy
// stops naming is refused at both endpoints, its grant with it.
func TestOAuthClientAdmissionPolicy(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	host := harness.EnsureClientDocumentHost(t)
	project := api.ProjectID(f.project.ID)

	publishClient := func(t *testing.T) (documentClient, string) {
		t.Helper()
		path := "/" + helpers.RandString(10) + "/client-metadata.json"
		return documentClient{
			f: f,
			clientID: host.Publish(t, path, map[string]any{
				"client_name":                "Example Code",
				"redirect_uris":              []string{"http://127.0.0.1/callback"},
				"grant_types":                []string{"authorization_code", "refresh_token"},
				"token_endpoint_auth_method": "none",
			}),
			redirectURI: "http://127.0.0.1:51004/callback",
			verifier:    helpers.RandString(48),
		}, path
	}
	// deployPolicy publishes the policy that names hosts and deploys a
	// release that pins it: a policy comes only from a release (ADR 066).
	// No host is an empty list, which is not a list left out.
	deployPolicy := func(t *testing.T, hosts ...string) api.ClientAdmitPolicy {
		t.Helper()
		config := api.ClientAdmitConfig{DocumentHosts: append([]string{}, hosts...)}
		resp, err := f.client.PublishPolicy(t.Context(), api.NewClientAdmitPolicyInputPublishPolicyRequest(api.ClientAdmitPolicyInput{
			Policy: api.ClientAdmissionPolicyNameClientAdmission,
			Config: config,
		}), api.PublishPolicyParams{ProjectID: project})
		require.NoError(t, err)
		require.IsType(t, &api.Policy{}, resp, helpers.MustMarshal(t, resp))
		published, ok := resp.(*api.Policy).GetClientAdmitPolicy()
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, config, published.Config)
		deployWithOAuth(t, f.project.ID)
		return published
	}
	signIn := func(t *testing.T, client documentClient) map[string]any {
		t.Helper()
		asked, cookie := client.consent(t)
		done, _ := client.step(t, "/flows/"+asked.ID+"/submit", map[string]any{"action": "accept"}, cookie)
		require.Equal(t, "redirect", done.Step.Complete)
		answer, err := url.Parse(done.RedirectURI)
		require.NoError(t, err)
		f.exchange(t, signedIn{flowAnswer: done})
		resp, tokens := client.token(t, url.Values{
			"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")},
			"redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier},
		})
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		return tokens
	}

	// No policy: the client is admitted, and holds a grant from here on.
	client, _ := publishClient(t)
	tokens := signIn(t, client)

	// The policy names the client's host: nothing changes for it.
	published := deployPolicy(t, host.Host())
	resp, renewed := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshTokenOf(t, tokens)}})
	require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
	resp, raw := client.authorize(t, nil)
	require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
	// The deployment that admits the host, which a later request will name.
	location, err := resp.Location()
	require.NoError(t, err)
	admitting, err := harness.EnsureServiceDB(t).Statements().GetAuthRequest(t.Context(), f.project.ID, location.Query().Get("auth_request"))
	require.NoError(t, err)
	require.NotEmpty(t, admitting.DeploymentID)
	read, err := f.client.GetPolicyRevision(t.Context(), api.GetPolicyRevisionParams{ProjectID: project, RevisionID: published.RevisionID})
	require.NoError(t, err)
	require.IsType(t, &api.Policy{}, read, helpers.MustMarshal(t, read))
	stored, ok := read.(*api.Policy).GetClientAdmitPolicy()
	require.True(t, ok)
	assert.Equal(t, []string{host.Host()}, stored.Config.DocumentHosts)

	// The policy names another host only.
	deployPolicy(t, "client.example.com")

	// The authorization endpoint says so, and not whom the policy names.
	resp, raw = client.authorize(t, nil)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	var refusal struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	require.NoError(t, json.Unmarshal(raw, &refusal), string(raw))
	assert.Equal(t, "invalid_client", refusal.Error)
	assert.Contains(t, refusal.Description, "does not admit")
	assert.NotContains(t, string(raw), "client.example.com")

	// The grant it held is not renewed: the policy is read again at each
	// refresh, with the newest deployment to the issuer.
	resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshTokenOf(t, renewed)}})
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode, body)
	assert.Equal(t, "invalid_client", body["error"])

	// A document on a host the policy does not name is never fetched.
	unseen, path := publishClient(t)
	resp, raw = unseen.authorize(t, nil)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	assert.Zero(t, host.Fetches(path), "the server asked a host its policy does not name")

	// A made-up code that names the deployment which admitted the host
	// chooses no policy: the token endpoint cannot vouch for a code it has
	// not redeemed, so the client is held to today's policy, and its
	// document is not fetched.
	forged, forgedPath := publishClient(t)
	resp, body = forged.token(t, url.Values{
		"grant_type": {"authorization_code"}, "code": {admitting.DeploymentID + ".made-up"},
		"redirect_uri": {forged.redirectURI}, "code_verifier": {forged.verifier},
	})
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode, body)
	assert.Equal(t, "invalid_client", body["error"])
	assert.Zero(t, host.Fetches(forgedPath), "a made-up code had a document fetched that the policy does not admit")

	// A policy that names no host admits none, and one that sets nothing
	// admits any again.
	deployPolicy(t)
	resp, raw = unseen.authorize(t, nil)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	assert.Zero(t, host.Fetches(path))

	resp2, err := f.client.PublishPolicy(t.Context(), api.NewClientAdmitPolicyInputPublishPolicyRequest(api.ClientAdmitPolicyInput{
		Policy: api.ClientAdmissionPolicyNameClientAdmission,
		Config: api.ClientAdmitConfig{},
	}), api.PublishPolicyParams{ProjectID: project})
	require.NoError(t, err)
	require.IsType(t, &api.Policy{}, resp2, helpers.MustMarshal(t, resp2))
	deployWithOAuth(t, f.project.ID)
	resp, raw = unseen.authorize(t, nil)
	require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
	assert.Equal(t, 1, host.Fetches(path))

	// The client is admitted again, and asks the person again: the grant it
	// held ended when it was refused.
	resp, body = client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshTokenOf(t, renewed)}})
	requireInvalidGrant(t, resp, body)
	assert.Equal(t, []string{domain.AuthTokenRevokedReasonClientNotAdmitted}, revokedReasons(t, f))

	t.Run("an entry that is no host is malformed", func(t *testing.T) {
		for _, entry := range []string{"https://client.example.com", "Client.example.com", "*.example.com", "client.example.com/oauth", strings.Repeat("a", 65)} {
			status, code := publishRawPolicy(t, f.client.Token(), f.project.ID,
				`{"policy": "client_admission", "config": {"document_hosts": ["`+entry+`"]}}`)
			assert.Equal(t, http.StatusBadRequest, status, entry)
			assert.Equal(t, api.ErrorCode("req.invalid"), code, entry)
		}
	})

	t.Run("a dry run answers what the endpoint would", func(t *testing.T) {
		evaluate := func(t *testing.T, clientID string) *api.EvaluatePolicyResponse {
			t.Helper()
			resp, err := f.client.EvaluatePolicy(t.Context(), api.NewClientAdmitEvaluateRequestEvaluatePolicyRequest(api.ClientAdmitEvaluateRequest{
				Policy: api.ClientAdmissionPolicyNameClientAdmission,
				Config: api.ClientAdmitConfig{DocumentHosts: []string{"client.example.com"}},
				Input:  api.ClientAdmitEvaluateInput{ClientID: clientID},
			}), api.EvaluatePolicyParams{ProjectID: project})
			require.NoError(t, err)
			require.IsType(t, &api.EvaluatePolicyResponse{}, resp, helpers.MustMarshal(t, resp))
			return resp.(*api.EvaluatePolicyResponse)
		}
		assert.True(t, evaluate(t, "https://client.example.com/oauth/client-metadata.json").Allowed)

		refused := evaluate(t, "https://other.example.com/oauth/client-metadata.json")
		assert.False(t, refused.Allowed)
		assert.Equal(t, "clientdoc.not_admitted", refused.Code.Value)

		malformed := evaluate(t, "http://client.example.com/oauth/client-metadata.json")
		assert.False(t, malformed.Allowed)
		assert.Equal(t, "clientdoc.invalid", malformed.Code.Value)
	})
}
