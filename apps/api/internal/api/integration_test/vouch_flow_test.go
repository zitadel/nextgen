//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

const vouchShopAPI = "https://vouch-shop.example/mcp"

// vouchShop is a project's Shop that vouches for its users: its web client
// may vouch, its batch client may not, and its MCP server is open to
// third-party clients.
type vouchShop struct {
	f                       signInFixture
	webClientID, webSecret  string
	batchClientID, batchKey string
}

// deployVouchShop deploys Shop with `vouch.create` create into f's project,
// as applyLoginConfig would.
func deployVouchShop(t *testing.T, f signInFixture, create string) vouchShop {
	t.Helper()
	shop := vouchShop{
		f:             f,
		webClientID:   "shop-web-" + helpers.RandString(6),
		webSecret:     "shop-web-secret-" + helpers.RandString(8),
		batchClientID: "shop-batch-" + helpers.RandString(6),
		batchKey:      "shop-batch-secret-" + helpers.RandString(8),
	}
	doc, err := json.Marshal(map[string]any{
		"slug": "shop",
		"name": "Shop",
		"clients": []any{
			map[string]any{
				"slug": "web", "client_id": shop.webClientID, "type": "confidential",
				"grant_types": []string{"authorization_code"}, "redirect_uris": []string{"https://vouch-shop.example/callback"},
				"secret": "${{ SHOP_WEB_SECRET }}",
			},
			map[string]any{
				"slug": "batch", "client_id": shop.batchClientID, "type": "confidential",
				"grant_types": []string{"client_credentials"},
				"secret":      "${{ SHOP_BATCH_SECRET }}",
			},
		},
		"apis": []any{map[string]any{
			"slug": "support", "identifier": vouchShopAPI, "kind": "mcp", "name": "Shop support",
			"third_party": true, "clients": []string{"web"},
			"scopes": []any{map[string]any{"name": "orders.read", "description": "See your orders"}},
		}},
		"vouch": map[string]any{"clients": []string{"web"}, "create": create},
	})
	require.NoError(t, err)
	require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(),
		domain.VariableOwner{ProjectID: f.project.ID}, nil,
		[]service.VariableToSet{
			{Name: "SHOP_WEB_SECRET", Value: shop.webSecret, IsSecret: true},
			{Name: "SHOP_BATCH_SECRET", Value: shop.batchKey, IsSecret: true},
		}))
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID:    f.project.ID,
		Applications: []service.BuildApplication{{Document: doc}},
		OAuth:        &service.CreateOAuthSettingsInput{ProjectID: f.project.ID, Enabled: true},
	})
	require.NoError(t, err)
	pointers, err := projectContent(t, service.WithAuthzListUnrestricted(t.Context()), f.project.ID).Pointers()
	require.NoError(t, err)
	for _, pointer := range built.Release.Pointers {
		if pointer.Kind == domain.ReleasePointerKindOauth || pointer.Kind == domain.ReleasePointerKindApplication {
			pointers = append(pointers, pointer)
		}
	}
	created, err := harness.EnsureReleaseService(t).Create(t.Context(), service.CreateReleaseInput{ProjectID: f.project.ID, Pointers: releasePointers(pointers)})
	require.NoError(t, err)
	_, err = harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: f.project.ID, ReleaseID: created.Release.ID, To: domain.DeployToPrimary(), Reason: domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
	return shop
}

// startFlow starts a sign-in on the project's own origin, as the widget on
// Shop's sign-in page does.
func (s vouchShop) startFlow(t *testing.T, extra map[string]any) (flowAnswer, *http.Cookie) {
	t.Helper()
	body := map[string]any{"project_id": s.f.project.ID, "purpose": "login"}
	for k, v := range extra {
		body[k] = v
	}
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	resp, answered := browser(t, http.MethodPost, "/api/v1/flows", raw)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(answered))
	var answer flowAnswer
	require.NoError(t, json.Unmarshal(answered, &answer))
	return answer, flowCookieFrom(t, resp)
}

// vouchAnswer is a flow response with the vouch's outcome.
type vouchAnswer struct {
	flowAnswer
	Vouch struct {
		UserID  string `json:"user_id"`
		Created bool   `json:"created"`
	} `json:"vouch"`
}

// vouch calls vouchFlow as Shop's server does: no Origin, the browser's flow
// cookie, HTTP Basic as clientID.
func (s vouchShop) vouch(t *testing.T, flowID string, cookie *http.Cookie, clientID, secret string, user map[string]any) (*http.Response, []byte) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"user": user})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/api/v1/flows/"+flowID+"/vouch", bytes.NewReader(raw))
	require.NoError(t, err)
	for k, v := range forwarded(t, signInIssuerOrigin, "") {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	if clientID != "" {
		req.SetBasicAuth(clientID, secret)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, body
}

func (s vouchShop) vouchOK(t *testing.T, flowID string, cookie *http.Cookie, user map[string]any) (vouchAnswer, *http.Response) {
	t.Helper()
	resp, raw := s.vouch(t, flowID, cookie, s.webClientID, s.webSecret, user)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var answer vouchAnswer
	require.NoError(t, json.Unmarshal(raw, &answer))
	return answer, resp
}

// appLink is the subject's `app:shop` link of the project, nil for none.
func appLink(t *testing.T, projectID, subject string) *domain.IDPIdentityLink {
	t.Helper()
	link, err := harness.EnsureServiceDB(t).Statements().GetIDPIdentityLink(t.Context(), database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), projectID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSource), domain.AppIdentityLinkSource("shop")),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSubject), subject),
	))
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil
	}
	require.NoError(t, err)
	return link
}

// vouchChecks counts the user's auth.check.succeeded events of check type
// Vouch.
func vouchChecks(t *testing.T, projectID, userID string) int {
	t.Helper()
	opts := events.ListOptions(projectID, 100)
	opts.Filter = database.And(opts.Filter,
		database.Equal(database.Col(domain.EventFieldUserID), userID),
		database.Equal(database.Col(domain.EventFieldEventType), string(domain.EventTypeAuthCheckSucceeded)),
	)
	page, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), opts)
	require.NoError(t, err)
	n := 0
	for _, ev := range page.Items {
		var payload domain.AuthCheckPayload
		require.NoError(t, json.Unmarshal(ev.Payload, &payload))
		if payload.CheckType == domain.AuthCheckTypeVouch.String() {
			n++
		}
	}
	return n
}

// vouchedCustomer is a customer Shop has not vouched for yet.
func vouchedCustomer() map[string]any {
	return map[string]any{"id": "cus_" + helpers.RandString(8), "email": helpers.RandString(8) + "@example.com"}
}

// TestVouchFlow is section 2 of the on-ramp contract (on-ramp.md) over HTTP:
// Shop's server confirms who is signed in to Shop, and the flow its sign-in
// page runs ends signed in as that user, found by Shop's own id or created.
func TestVouchFlow(t *testing.T) {
	t.Parallel()
	shop := deployVouchShop(t, newSignInFixture(t), domain.VouchCreateAuto)

	t.Run("creates and links an unknown user, then signs the same user in again", func(t *testing.T) {
		t.Parallel()
		subject := "cus_" + helpers.RandString(8)
		flow, cookie := shop.startFlow(t, nil)
		first, resp := shop.vouchOK(t, flow.ID, cookie, map[string]any{
			"id": subject, "email": helpers.RandString(8) + "@example.com", "name": "Ana Lima",
		})
		assert.True(t, first.Vouch.Created)
		assert.True(t, strings.HasPrefix(first.Vouch.UserID, "user_"), first.Vouch.UserID)
		assert.NotEmpty(t, first.Step.Complete, "the flow ends signed in")
		assert.NotEmpty(t, first.HandoffToken)
		assert.Contains(t, resp.Header.Get("Cache-Control"), "no-store")
		link := appLink(t, shop.f.project.ID, subject)
		require.NotNil(t, link)
		assert.Equal(t, first.Vouch.UserID, link.UserID)
		assert.Equal(t, 1, vouchChecks(t, shop.f.project.ID, first.Vouch.UserID), "the vouch's check names the user it bound")
		shop.f.exchange(t, signedIn{flowAnswer: first.flowAnswer})

		flow, cookie = shop.startFlow(t, nil)
		again, _ := shop.vouchOK(t, flow.ID, cookie, map[string]any{"id": subject})
		assert.False(t, again.Vouch.Created)
		assert.Equal(t, first.Vouch.UserID, again.Vouch.UserID)
	})

	t.Run("records the email Shop verified as the user's verified email", func(t *testing.T) {
		t.Parallel()
		verifiedEmail := func(userID string) string {
			t.Helper()
			email, err := harness.EnsureServiceDB(t).Statements().GetUserVerifiedEmail(t.Context(), shop.f.project.ID, userID)
			require.NoError(t, err)
			return email
		}
		vouch := func(user map[string]any) vouchAnswer {
			t.Helper()
			flow, cookie := shop.startFlow(t, nil)
			answer, _ := shop.vouchOK(t, flow.ID, cookie, user)
			return answer
		}

		email := helpers.RandString(8) + "@example.com"
		created := vouch(map[string]any{"id": "cus_" + helpers.RandString(8), "email": email, "email_verified": true})
		require.True(t, created.Vouch.Created)
		assert.Equal(t, email, verifiedEmail(created.Vouch.UserID), "a created user's verified email")

		subject := "cus_" + helpers.RandString(8)
		email = helpers.RandString(8) + "@example.com"
		unverified := vouch(map[string]any{"id": subject, "email": email})
		assert.Empty(t, verifiedEmail(unverified.Vouch.UserID), "an email Shop did not verify")

		vouch(map[string]any{"id": subject, "email": helpers.RandString(8) + "@example.com", "email_verified": true})
		assert.Empty(t, verifiedEmail(unverified.Vouch.UserID), "an address the user does not hold here is not recorded")

		vouch(map[string]any{"id": subject, "email": email, "email_verified": true})
		assert.Equal(t, email, verifiedEmail(unverified.Vouch.UserID), "a linked user's own email, verified later")
	})

	t.Run("never links an existing account by its email", func(t *testing.T) {
		t.Parallel()
		subject := "cus_" + helpers.RandString(8)
		flow, cookie := shop.startFlow(t, nil)
		resp, raw := shop.vouch(t, flow.ID, cookie, shop.webClientID, shop.webSecret, map[string]any{"id": subject, "email": shop.f.email})
		assert.Equal(t, http.StatusConflict, resp.StatusCode, string(raw))
		assert.Equal(t, "vouch.email_taken", errorCode(raw))
		assert.Nil(t, appLink(t, shop.f.project.ID, subject), "nothing was linked")
	})

	t.Run("a finished flow takes no second vouch", func(t *testing.T) {
		t.Parallel()
		flow, cookie := shop.startFlow(t, nil)
		shop.vouchOK(t, flow.ID, cookie, vouchedCustomer())
		resp, raw := shop.vouch(t, flow.ID, cookie, shop.webClientID, shop.webSecret, map[string]any{"id": "cus_" + helpers.RandString(8)})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, string(raw))
		assert.Equal(t, "flow.not_found", errorCode(raw))
	})

	t.Run("the flow id alone gets nothing", func(t *testing.T) {
		t.Parallel()
		flow, _ := shop.startFlow(t, nil)
		resp, raw := shop.vouch(t, flow.ID, nil, shop.webClientID, shop.webSecret, map[string]any{"id": "cus_" + helpers.RandString(8)})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, string(raw))
		assert.Equal(t, "flow.not_found", errorCode(raw))
	})

	t.Run("a flow started off the project's origins is not vouched for", func(t *testing.T) {
		t.Parallel()
		raw, err := json.Marshal(map[string]any{"project_id": shop.f.project.ID, "purpose": "login"})
		require.NoError(t, err)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/api/v1/flows", bytes.NewReader(raw))
		require.NoError(t, err)
		for k, v := range forwarded(t, signInIssuerOrigin, "") {
			req.Header.Set(k, v)
		}
		req.Header.Set("Content-Type", "application/json")
		//egress:allow integration-test harness talking to the server under test
		started, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		body, err := io.ReadAll(started.Body)
		require.NoError(t, err)
		require.NoError(t, started.Body.Close())
		require.Equal(t, http.StatusCreated, started.StatusCode, string(body))
		var flow flowAnswer
		require.NoError(t, json.Unmarshal(body, &flow))

		resp, answer := shop.vouch(t, flow.ID, flowCookieFrom(t, started), shop.webClientID, shop.webSecret, map[string]any{"id": "cus_" + helpers.RandString(8)})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, string(answer))
		assert.Equal(t, "flow.not_found", errorCode(answer))
	})

	refusals := []struct {
		name             string
		clientID, secret func() (string, string)
		wantStatus       int
		wantCode         string
	}{
		{name: "no credentials", clientID: func() (string, string) { return "", "" }, wantStatus: http.StatusUnauthorized, wantCode: "auth.unauthorized"},
		{name: "a wrong secret", clientID: func() (string, string) { return shop.webClientID, "wrong" }, wantStatus: http.StatusUnauthorized, wantCode: "vouch.client_unauthorized"},
		{name: "a client vouch.clients does not name", clientID: func() (string, string) { return shop.batchClientID, shop.batchKey }, wantStatus: http.StatusForbidden, wantCode: "vouch.not_allowed"},
		{name: "a client of another project", clientID: func() (string, string) { return "shop-web-" + helpers.RandString(6), "secret" }, wantStatus: http.StatusNotFound, wantCode: "flow.not_found"},
	}
	for _, tt := range refusals {
		t.Run("refuses "+tt.name, func(t *testing.T) {
			t.Parallel()
			subject := "cus_" + helpers.RandString(8)
			flow, cookie := shop.startFlow(t, nil)
			id, secret := tt.clientID()
			resp, raw := shop.vouch(t, flow.ID, cookie, id, secret, map[string]any{"id": subject})
			assert.Equal(t, tt.wantStatus, resp.StatusCode, string(raw))
			assert.Equal(t, tt.wantCode, errorCode(raw))
			assert.Nil(t, appLink(t, shop.f.project.ID, subject))
		})
	}

	t.Run("a token for Shop's API carries Shop's id of the user", func(t *testing.T) {
		t.Parallel()
		host := harness.EnsureClientDocumentHost(t)
		client := documentClient{
			f: shop.f,
			clientID: host.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
				"client_name":                "Example Agent",
				"redirect_uris":              []string{"http://127.0.0.1/callback"},
				"grant_types":                []string{"authorization_code"},
				"token_endpoint_auth_method": "none",
			}),
			redirectURI: "http://127.0.0.1:51008/callback",
			verifier:    helpers.RandString(48),
		}
		resp, raw := client.authorize(t, map[string]string{"resource": vouchShopAPI, "scope": "orders.read"})
		require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
		location, err := resp.Location()
		require.NoError(t, err)
		require.Len(t, resp.Cookies(), 1)
		flow, cookie := client.step(t, "/flows", map[string]any{
			"project_id": shop.f.project.ID, "purpose": "login", "auth_request_id": location.Query().Get("auth_request"),
		}, resp.Cookies()[0])

		subject := "cus_" + helpers.RandString(8)
		vouched, vouchResp := shop.vouchOK(t, flow.ID, cookie, map[string]any{"id": subject, "email": helpers.RandString(8) + "@example.com"})
		require.NotNil(t, vouched.Step.Consent, "a third-party client still asks the person")
		assert.Empty(t, vouched.Step.Complete)

		done, _ := client.step(t, "/flows/"+vouched.ID+"/submit", map[string]any{
			"action": "accept", "fields": map[string]any{"scopes": []string{"orders.read"}},
		}, flowCookieFrom(t, vouchResp))
		require.Equal(t, "redirect", done.Step.Complete)
		answer, err := url.Parse(done.RedirectURI)
		require.NoError(t, err)
		// The page exchanges the handoff for the session the code is bound to.
		shop.f.exchange(t, signedIn{flowAnswer: done})

		resp, tokens := client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")},
			"redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}, "resource": {vouchShopAPI}})
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		parts := strings.Split(tokens["access_token"].(string), ".")
		require.Len(t, parts, 3)
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		require.NoError(t, err)
		var claims struct {
			Subject    string `json:"sub"`
			AppSubject string `json:"app_sub"`
		}
		require.NoError(t, json.Unmarshal(payload, &claims))
		assert.Equal(t, vouched.Vouch.UserID, claims.Subject, "sub stays Zitadel's user id")
		assert.Equal(t, subject, claims.AppSubject)
	})
}

// TestVouchFlowLinkOnly is an application that signs in only users its links
// already name.
func TestVouchFlowLinkOnly(t *testing.T) {
	t.Parallel()
	shop := deployVouchShop(t, newSignInFixture(t), domain.VouchCreateLinkOnly)

	t.Run("an unknown user is not created", func(t *testing.T) {
		t.Parallel()
		subject := "cus_" + helpers.RandString(8)
		flow, cookie := shop.startFlow(t, nil)
		resp, raw := shop.vouch(t, flow.ID, cookie, shop.webClientID, shop.webSecret, map[string]any{"id": subject, "email": helpers.RandString(8) + "@example.com"})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, string(raw))
		assert.Equal(t, "vouch.user_unknown", errorCode(raw))
		assert.Nil(t, appLink(t, shop.f.project.ID, subject))
	})

	t.Run("a linked user signs in", func(t *testing.T) {
		t.Parallel()
		subject := "cus_" + helpers.RandString(8)
		require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateIDPIdentityLink(t.Context(), &domain.IDPIdentityLink{
			ProjectID: shop.f.project.ID, Source: domain.AppIdentityLinkSource("shop"), Subject: subject, UserID: shop.f.userID,
		}))
		flow, cookie := shop.startFlow(t, nil)
		vouched, _ := shop.vouchOK(t, flow.ID, cookie, map[string]any{"id": subject})
		assert.False(t, vouched.Vouch.Created)
		assert.Equal(t, shop.f.userID, vouched.Vouch.UserID)
		assert.NotEmpty(t, vouched.HandoffToken)
	})
}

// TestVouchSchemaMustBePinned: a login config whose application names a
// vouch.schema the release cannot pin is refused when it is applied, so a
// vouch never fails at sign-in for it. A schema of the project that the
// change does not carry is pinned at its newest revision, as a flow's is.
func TestVouchSchemaMustBePinned(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(),
		domain.VariableOwner{ProjectID: f.project.ID}, nil,
		[]service.VariableToSet{{Name: "SHOP_WEB_SECRET", Value: "shop-web-secret-" + helpers.RandString(8), IsSecret: true}}))
	build := func(schema string) (*service.CreateReleaseOutput, error) {
		doc, err := json.Marshal(map[string]any{
			"slug": "shop",
			"name": "Shop",
			"clients": []any{map[string]any{
				"slug": "web", "client_id": "shop-web-" + helpers.RandString(6), "type": "confidential",
				"grant_types": []string{"authorization_code"}, "redirect_uris": []string{"https://vouch-shop.example/callback"},
				"secret": "${{ SHOP_WEB_SECRET }}",
			}},
			"vouch": map[string]any{"clients": []string{"web"}, "schema": schema},
		})
		require.NoError(t, err)
		return harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
			ProjectID:    f.project.ID,
			Applications: []service.BuildApplication{{Document: doc}},
		})
	}

	_, err := build("no-such-schema")
	require.ErrorIs(t, err, domain.ErrReleaseUnresolvedReference())
	assert.Contains(t, err.Error(), "vouch.schema no-such-schema")

	pointers, err := projectContent(t, service.WithAuthzListUnrestricted(t.Context()), f.project.ID).Pointers()
	require.NoError(t, err)
	schemaAt := slices.IndexFunc(pointers, func(p domain.ReleasePointer) bool { return p.Kind == domain.ReleasePointerKindSchema })
	require.GreaterOrEqual(t, schemaAt, 0)
	built, err := build(pointers[schemaAt].Handle)
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(built.Release.Pointers, func(p domain.ReleasePointer) bool {
		return p.Kind == domain.ReleasePointerKindSchema && p.Handle == pointers[schemaAt].Handle
	}), "the release pins the vouch schema")
}
