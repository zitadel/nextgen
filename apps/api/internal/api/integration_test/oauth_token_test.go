//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/oidc"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// TestOAuthToken exchanges a code at the token endpoint of a project whose
// deployed release enables OAuth. The sign-in that issues a code over HTTP is
// oauth_sign_in_test.go's; this test issues it through the service. What the
// redemption checks on the database is oauth_code_test.go's to assert: this
// test covers the client's authentication and the endpoint's answers.
func TestOAuthToken(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: oauthAppOrigin, Kind: domain.OriginKindPrimary},
	}, true, nil)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	web := applicationFixture{project: project, client: client}.create(t, shopApplication(webClient("web", ""))).ClientSecrets[0]
	deployBundle(t, project.ID, service.BuildReleaseInput{
		ProjectID: project.ID,
		OAuth:     &service.CreateOAuthSettingsInput{ProjectID: project.ID, Enabled: true},
	})
	requests := service.NewAuthRequestService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t))

	const (
		redirectURI = "https://web.example.com/callback"
		verifier    = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	)

	// codeFor starts a sign-in at the authorization endpoint for web, with
	// the parameters in query beside its own, and gives the stored request a
	// code for userID.
	codeFor := func(t *testing.T, query url.Values, userID string) string {
		t.Helper()
		query.Set("client_id", web.ClientID)
		query.Set("redirect_uri", redirectURI)
		query.Set("response_type", "code")
		query.Set("state", "xyz")
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.EnsureTestServer(t).URL+"/oauth/"+project.ID+"/authorize?"+query.Encode(), nil)
		require.NoError(t, err)
		for k, v := range forwarded(t, oauthAppOrigin, "") {
			req.Header.Set(k, v)
		}
		//egress:allow integration-test harness talking to the server under test
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		require.Equal(t, http.StatusFound, resp.StatusCode)
		location, err := resp.Location()
		require.NoError(t, err)

		session := harness.CreateActiveSession(t, project.ID, userID)
		code, err := requests.IssueCode(t.Context(), project.ID, location.Query().Get("auth_request"), userID, session.ID, nil)
		require.NoError(t, err)
		return code
	}
	// issue starts a sign-in at the authorization endpoint, with PKCE when
	// pkce is set, and gives the stored request a code for a new user.
	issue := func(t *testing.T, pkce bool) (code, userID string) {
		t.Helper()
		query := url.Values{}
		if pkce {
			query.Set("code_challenge", oidc.NewSHACodeChallenge(verifier))
			query.Set("code_challenge_method", "S256")
		}
		userID = harness.CreateUserWithTeam(t, project.ID)
		return codeFor(t, query, userID), userID
	}
	// exchange posts form to the token endpoint, as the client's backend
	// does, with HTTP Basic authentication when basic is set. The client is
	// the form's client_id, or web's when the form has none.
	exchange := func(t *testing.T, form url.Values, basic bool, secret string) (*http.Response, map[string]any) {
		t.Helper()
		clientID := cmp.Or(form.Get("client_id"), web.ClientID)
		form.Set("grant_type", "authorization_code")
		form.Del("client_id")
		if !basic {
			form.Set("client_id", clientID)
			form.Set("client_secret", secret)
		}
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+project.ID+"/token", strings.NewReader(form.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if basic {
			req.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(secret))
		}
		//egress:allow integration-test harness talking to the server under test
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body), string(raw))
		return resp, body
	}

	for _, tc := range []struct {
		name  string
		pkce  bool
		basic bool
	}{
		{name: "with PKCE and client_secret_basic", pkce: true, basic: true},
		{name: "without PKCE and client_secret_post"},
	} {
		t.Run("a code is exchanged "+tc.name, func(t *testing.T) {
			code, userID := issue(t, tc.pkce)
			form := url.Values{"code": {code}, "redirect_uri": {redirectURI}}
			if tc.pkce {
				form.Set("code_verifier", verifier)
			}

			resp, body := exchange(t, form, tc.basic, web.Secret)

			require.Equal(t, http.StatusOK, resp.StatusCode, body)
			assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
			token, ok := body["access_token"].(string)
			require.True(t, ok, body)
			delete(body, "access_token")
			assert.Equal(t, map[string]any{"token_type": "Bearer", "expires_in": float64(300)}, body, "no scope, refresh_token or id_token")

			key, err := harness.EnsureKeyService(t).GetProjectSigningKey(t.Context(), project.ID, domain.SigningKeyPurposeToken)
			require.NoError(t, err)
			parsed, err := jose.ParseSigned(token, []jose.SignatureAlgorithm{jose.EdDSA})
			require.NoError(t, err)
			payload, err := parsed.Verify(signingPublicKey(t, key))
			require.NoError(t, err)
			var claims map[string]any
			require.NoError(t, json.Unmarshal(payload, &claims))
			assert.Equal(t, oauthAppOrigin+"/oauth/"+project.ID, claims["iss"])
			assert.Equal(t, userID, claims["sub"])
			assert.Equal(t, []any{web.ClientID}, claims["aud"])
			assert.Equal(t, web.ClientID, claims["client_id"])
		})
	}

	// userinfo asks the back channel's userinfo who token is for.
	userinfo := func(t *testing.T, token string) (*http.Response, map[string]any) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.EnsureTestServer(t).URL+"/oauth/"+project.ID+"/userinfo", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		//egress:allow integration-test harness talking to the server under test
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body), string(raw))
		return resp, body
	}

	// The token names the app's origin as its issuer, and comes to the
	// server's own base, which is none of the project's issuers. Userinfo
	// finds the client in the newest deployment to that issuer.
	t.Run("userinfo answers who the access token is for", func(t *testing.T) {
		code, userID := issue(t, false)
		resp, body := exchange(t, url.Values{"code": {code}, "redirect_uri": {redirectURI}}, true, web.Secret)
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		token, ok := body["access_token"].(string)
		require.True(t, ok, body)

		resp, body = userinfo(t, token)

		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.Equal(t, map[string]any{"sub": userID}, body)
	})

	// A user of a schema whose x-claim names a claim of every scope that
	// releases claims, email_verified, which nothing verified, and
	// department, which is no standard claim. nickname names none.
	claimingSchema := harness.CreateUserSchema(t, project, `{
		"title": "ClaimingUser",
		"metaSchema": "`+helpers.BuiltinSchemaBaseURL+`/user-schema.json",
		"kind": "user-schema",
		"objectType": "claiming-user",
		"type": "object",
		"x-auth-methods": {"password": {"enabled": false}, "passkey": {"enabled": true}},
		"properties": {
			"email":         {"type": "string", "format": "email", "x-claim": "email"},
			"emailVerified": {"type": "boolean", "x-claim": "email_verified"},
			"givenName":     {"type": "string", "x-claim": "given_name"},
			"familyName":    {"type": "string", "x-claim": "family_name"},
			"nickname":      {"type": "string"},
			"phone":         {"type": "string", "x-claim": "phone_number"},
			"department":    {"type": "string", "x-claim": "department"},
			"home": {
				"type": "object",
				"x-claim": "address",
				"properties": {"street_address": {"type": "string"}, "locality": {"type": "string"}}
			}
		}
	}`)
	// claimingUser creates a user of claimingSchema with a value for each
	// of its properties.
	claimingUser := func(t *testing.T) (userID, email string) {
		t.Helper()
		email = helpers.RandString(8) + "@example.com"
		var attributes domain.CreateAttributes
		for key, value := range map[domain.AttributeKey]any{
			"email":               email,
			"emailVerified":       true,
			"givenName":           "Ada",
			"familyName":          "Lovelace",
			"nickname":            "ada",
			"phone":               "+41 44 000 00 00",
			"department":          "Research",
			"home.street_address": "1 Analytical Way",
			"home.locality":       "London",
		} {
			attribute, err := domain.NewCreateAttribute(key, value, domain.AttributeUniquenessUnspecified)
			require.NoError(t, err)
			attributes = append(attributes, *attribute)
		}
		userID = "user_" + helpers.RandString(8)
		require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
			ProjectID:  project.ID,
			SchemaURL:  claimingSchema,
			ID:         userID,
			Attributes: attributes,
		}))
		return userID, email
	}

	// The token carries the standard scopes the request named, and userinfo
	// releases their claims from the user's schema (ADR 082 §6): no
	// email_verified, no claim the schema invents, and nothing from a scope
	// the token does not carry or a schema without x-claim. openid waits for
	// the ID token.
	for _, tc := range []struct {
		name string
		// defaultSchema signs in a user of the default schema, which
		// annotates no property, rather than of claimingSchema.
		defaultSchema bool
		scope         string
		wantScope     any
		wantClaims    func(userID, email string) map[string]any
	}{
		{
			name:      "profile and email",
			scope:     "openid profile email",
			wantScope: "profile email",
			wantClaims: func(userID, email string) map[string]any {
				return map[string]any{"sub": userID, "given_name": "Ada", "family_name": "Lovelace", "email": email}
			},
		},
		{
			name:      "address and phone",
			scope:     "address phone",
			wantScope: "address phone",
			wantClaims: func(userID, _ string) map[string]any {
				return map[string]any{
					"sub":          userID,
					"phone_number": "+41 44 000 00 00",
					"address":      map[string]any{"street_address": "1 Analytical Way", "locality": "London"},
				}
			},
		},
		{
			name:       "no scope that releases claims",
			scope:      "openid",
			wantClaims: func(userID, _ string) map[string]any { return map[string]any{"sub": userID} },
		},
		{
			name:          "a schema without x-claim",
			defaultSchema: true,
			scope:         "profile email",
			wantScope:     "profile email",
			wantClaims:    func(userID, _ string) map[string]any { return map[string]any{"sub": userID} },
		},
	} {
		t.Run("userinfo for "+tc.name, func(t *testing.T) {
			var userID, email string
			if tc.defaultSchema {
				userID = harness.CreateUserWithTeam(t, project.ID)
			} else {
				userID, email = claimingUser(t)
			}
			code := codeFor(t, url.Values{"scope": {tc.scope}}, userID)
			resp, body := exchange(t, url.Values{"code": {code}, "redirect_uri": {redirectURI}}, true, web.Secret)
			require.Equal(t, http.StatusOK, resp.StatusCode, body)
			assert.Equal(t, tc.wantScope, body["scope"])
			token, ok := body["access_token"].(string)
			require.True(t, ok, body)

			resp, body = userinfo(t, token)

			require.Equal(t, http.StatusOK, resp.StatusCode, body)
			assert.Equal(t, tc.wantClaims(userID, email), body)
		})
	}

	t.Run("a wrong secret is refused without using up the code", func(t *testing.T) {
		code, _ := issue(t, false)

		resp, body := exchange(t, url.Values{"code": {code}, "redirect_uri": {redirectURI}}, true, "wrong")

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		assert.Equal(t, "invalid_client", body["error"])
		assert.Equal(t, `Basic realm="oauth"`, resp.Header.Get("WWW-Authenticate"))

		resp, body = exchange(t, url.Values{"code": {code}, "redirect_uri": {redirectURI}}, true, web.Secret)
		assert.Equal(t, http.StatusOK, resp.StatusCode, body)
	})

	// The endpoint does not tell which client IDs exist.
	t.Run("an unknown client gets the answer of a wrong secret", func(t *testing.T) {
		code, _ := issue(t, false)

		wrongResp, wrong := exchange(t, url.Values{"code": {code}, "redirect_uri": {redirectURI}}, true, "wrong")
		resp, body := exchange(t, url.Values{"code": {code}, "redirect_uri": {redirectURI}, "client_id": {"nobody"}}, true, web.Secret)

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		assert.Equal(t, "invalid_client", body["error"])
		assert.Equal(t, wrongResp.StatusCode, resp.StatusCode)
		assert.Equal(t, wrong, body)
		assert.Equal(t, `Basic realm="oauth"`, resp.Header.Get("WWW-Authenticate"))
	})

	for _, tc := range []struct {
		name string
		form url.Values
	}{
		{name: "a missing code_verifier", form: url.Values{"redirect_uri": {redirectURI}}},
		{name: "a wrong code_verifier", form: url.Values{"redirect_uri": {redirectURI}, "code_verifier": {verifier + "x"}}},
		{name: "a wrong redirect_uri", form: url.Values{"redirect_uri": {redirectURI + "/other"}, "code_verifier": {verifier}}},
	} {
		t.Run(tc.name+" is refused", func(t *testing.T) {
			code, _ := issue(t, true)
			tc.form.Set("code", code)

			resp, body := exchange(t, tc.form, true, web.Secret)

			assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
			assert.Equal(t, "invalid_grant", body["error"])
		})
	}
}
