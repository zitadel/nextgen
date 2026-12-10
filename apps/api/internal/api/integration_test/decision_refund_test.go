//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The refund story's pieces (agent-authority.md §3, §4): Shop's support
// agent refunds orders through Shop's API, whose backend asks Zitadel first.
const (
	refundAPI         = "https://shop.example/refunds"
	refundAgent       = "refund-agent"
	refundBackend     = "refund-backend"
	refundAgentSecret = "refund-agent-secret"
	refundBackendKey  = "refund-backend-secret"
)

// deployRefundShop adds Shop's refund API with the contract's rules (allow
// up to 500, ask one approver up to 5,000, deny above), its backend, which
// asks, and its support agent, which acts, to what the project serves.
func deployRefundShop(t *testing.T, projectID string) {
	t.Helper()
	deployRefundShopWith(t, projectID, []any{
		map[string]any{"name": "small", "when": "context.amount <= 500", "decide": "allow"},
		map[string]any{"name": "medium", "when": "context.amount <= 5000", "decide": "ask", "approvals": 1},
		map[string]any{"name": "large", "decide": "deny"},
	})
}

// deployRefundShopWith deploys the refund shop with rules of its own for
// refund.create.
func deployRefundShopWith(t *testing.T, projectID string, rules []any) {
	t.Helper()
	shop, err := json.Marshal(map[string]any{
		"slug": "shop", "name": "Shop",
		"clients": []any{
			map[string]any{
				"slug": "backend", "client_id": refundBackend, "type": "confidential", "first_party": true,
				"grant_types": []string{"client_credentials"}, "secret": "${{ REFUND_BACKEND_SECRET }}",
			},
			map[string]any{
				"slug": "agent", "client_id": refundAgent, "type": "confidential", "first_party": true,
				"grant_types": []string{"client_credentials", "urn:ietf:params:oauth:grant-type:token-exchange"},
				"secret":      "${{ REFUND_AGENT_SECRET }}",
			},
		},
		"apis": []any{map[string]any{
			"slug": "refunds", "identifier": refundAPI, "kind": "http", "name": "Shop refunds",
			"clients": []string{"backend"},
			"scopes":  []any{map[string]any{"name": "refunds.write", "description": "Refund orders"}},
			"actions": []any{map[string]any{
				"name": "refund.create", "description": "Refund an order", "scope": "refunds.write",
				"context": map[string]string{"amount": "number", "order_id": "string"},
				"rules":   rules,
			}},
		}},
	})
	require.NoError(t, err)
	require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(),
		domain.VariableOwner{ProjectID: projectID}, nil,
		[]service.VariableToSet{
			{Name: "REFUND_BACKEND_SECRET", Value: refundBackendKey, IsSecret: true},
			{Name: "REFUND_AGENT_SECRET", Value: refundAgentSecret, IsSecret: true},
		}))
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID:    projectID,
		Applications: []service.BuildApplication{{Document: shop}},
		OAuth:        &service.CreateOAuthSettingsInput{ProjectID: projectID, Enabled: true},
	})
	require.NoError(t, err)
	pointers, err := projectContent(t, service.WithAuthzListUnrestricted(t.Context()), projectID).Pointers()
	require.NoError(t, err)
	for _, pointer := range built.Release.Pointers {
		if pointer.Kind == domain.ReleasePointerKindOauth || pointer.Kind == domain.ReleasePointerKindApplication {
			pointers = append(pointers, pointer)
		}
	}
	created, err := harness.EnsureReleaseService(t).Create(t.Context(), service.CreateReleaseInput{ProjectID: projectID, Pointers: releasePointers(pointers)})
	require.NoError(t, err)
	_, err = harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: projectID, ReleaseID: created.Release.ID, To: domain.DeployToPrimary(), Reason: domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
}

// refundCall calls the API under test, with HTTP Basic as user/secret or,
// when user is empty, with secret as a bearer token.
func refundCall(t *testing.T, method, path, user, secret string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(t.Context(), method, harness.EnsureTestServer(t).URL+client.PathPrefix+path, reader)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != "" {
		req.SetBasicAuth(url.QueryEscape(user), url.QueryEscape(secret))
	} else if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out), string(raw))
	return resp.StatusCode, out
}

// openRefundReceipt checks a decision's receipt as an auditor would, with
// the project's published keys and no call to the decision API, and returns
// its claims.
func openRefundReceipt(t *testing.T, projectID string, decision map[string]any) map[string]any {
	t.Helper()
	receipt, ok := decision["receipt"].(string)
	require.True(t, ok, "an answered decision carries its receipt: %v", decision)
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.Get(harness.EnsureTestServer(t).URL + "/oauth/" + projectID + "/jwks")
	require.NoError(t, err)
	defer resp.Body.Close()
	var keys jose.JSONWebKeySet
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&keys))
	parsed, err := jose.ParseSigned(receipt, []jose.SignatureAlgorithm{jose.EdDSA, jose.ES256, jose.RS256})
	require.NoError(t, err)
	header := parsed.Signatures[0].Header
	assert.Equal(t, service.DecisionReceiptType, header.ExtraHeaders[jose.HeaderType])
	found := keys.Key(header.KeyID)
	require.Len(t, found, 1, "the receipt's key is in the project's JWKS")
	payload, err := parsed.Verify(found[0])
	require.NoError(t, err)
	var claims map[string]any
	require.NoError(t, json.Unmarshal(payload, &claims))
	assert.Equal(t, decision["decision_id"], claims["jti"])
	assert.Equal(t, refundAPI, claims["aud"])
	return claims
}

// refundAgentToken is the agent's own token for the refund API, from the
// project's token endpoint.
func refundAgentToken(t *testing.T, f signInFixture) string {
	t.Helper()
	form := url.Values{"grant_type": {"client_credentials"}, "resource": {refundAPI}, "scope": {"refunds.write"}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+f.project.ID+"/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(refundAgent), url.QueryEscape(refundAgentSecret))
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	return body["access_token"].(string)
}

// refundExchange asks the agent's token exchange with subject.
func refundExchange(t *testing.T, f signInFixture, subject string) (*http.Response, map[string]any) {
	t.Helper()
	form := url.Values{
		"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"subject_token":      {subject},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"},
		"resource":           {refundAPI},
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+f.project.ID+"/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(refundAgent), url.QueryEscape(refundAgentSecret))
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	return resp, body
}

// TestDecisionRefund is story step 3's limit (agent-authority.md §3, §4),
// over HTTP from end to end: Shop's agent refunds 500 at once, 600 after
// one approver says yes (and only once), and never 6,000; every answer and
// every outcome is an event of the decision.
func TestDecisionRefund(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	deployRefundShop(t, f.project.ID)

	// The agent's own token for the refund API, as the backend receives it.
	agentAccess := refundAgentToken(t, f)

	decide := func(t *testing.T, amount int) (int, map[string]any) {
		t.Helper()
		return refundCall(t, http.MethodPost, "/decisions", refundBackend, refundBackendKey, map[string]any{
			"token": agentAccess, "api": refundAPI, "action": "refund.create",
			"context": map[string]any{"amount": amount, "order_id": "ord_" + helpers.RandString(6)},
		})
	}
	outcome := func(t *testing.T, decisionID, result string) (int, map[string]any) {
		t.Helper()
		return refundCall(t, http.MethodPost, "/decisions/"+decisionID+"/outcome", refundBackend, refundBackendKey,
			map[string]any{"outcome": result})
	}
	// eventsOf reads a decision's events from storage: the project is not
	// claimed, so the events API shows nobody its events yet (ADR 049 §4).
	eventsOf := func(t *testing.T, decisionID string) []domain.EventType {
		t.Helper()
		events, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), &database.ListOptions[domain.EventField]{
			Filter: database.And(
				database.Equal(database.Col(domain.EventFieldProjectID), f.project.ID),
				database.Equal(database.Col(domain.EventFieldCorrelationID), decisionID),
			),
		})
		require.NoError(t, err)
		types := make([]domain.EventType, 0, len(events.Items))
		for _, event := range events.Items {
			types = append(types, event.EventType)
		}
		return types
	}

	t.Run("500 is allowed at once, and its outcome is recorded once", func(t *testing.T) {
		t.Parallel()
		status, decision := decide(t, 500)
		require.Equal(t, http.StatusOK, status, decision)
		assert.Equal(t, "allow", decision["decision"])
		assert.Equal(t, "small", decision["rule"])
		id := decision["decision_id"].(string)
		claims := openRefundReceipt(t, f.project.ID, decision)
		assert.Equal(t, "allow", claims["decision"])
		assert.Contains(t, claims, "valid_until")

		// A receipt is a record, never a credential: the token exchange
		// takes it as no subject, and the decision call as no caller.
		resp, body := refundExchange(t, f, decision["receipt"].(string))
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"], body)
		status, asked := refundCall(t, http.MethodPost, "/decisions", refundBackend, refundBackendKey, map[string]any{
			"token": decision["receipt"], "api": refundAPI, "action": "refund.create",
			"context": map[string]any{"amount": 10, "order_id": "ord_1"},
		})
		assert.NotEqual(t, http.StatusOK, status, asked)

		status, reported := outcome(t, id, "succeeded")
		require.Equal(t, http.StatusOK, status, reported)
		assert.Equal(t, "succeeded", reported["status"])
		assert.Equal(t, claims, openRefundReceipt(t, f.project.ID, reported), "every read signs the same claims")
		status, again := outcome(t, id, "failed")
		assert.Equal(t, http.StatusConflict, status, again)

		assert.ElementsMatch(t, []domain.EventType{domain.EventTypeAuthzDecisionAllowed, domain.EventTypeAuthzOutcomeReported}, eventsOf(t, id))
	})

	t.Run("6,000 is denied, whatever anyone says", func(t *testing.T) {
		t.Parallel()
		status, decision := decide(t, 6000)
		require.Equal(t, http.StatusOK, status, decision)
		assert.Equal(t, "deny", decision["decision"])
		assert.Equal(t, "large", decision["rule"])
		assert.Nil(t, decision["approval"])
		claims := openRefundReceipt(t, f.project.ID, decision)
		assert.Equal(t, "deny", claims["decision"])
		assert.NotContains(t, claims, "valid_until")
		assert.Equal(t, []domain.EventType{domain.EventTypeAuthzDecisionDenied}, eventsOf(t, decision["decision_id"].(string)))
	})

	t.Run("600 asks one approver, then is allowed once", func(t *testing.T) {
		t.Parallel()
		harness.SeedAPIApprover(t, f.project.ID, refundAPI, f.userID)

		status, decision := decide(t, 600)
		require.Equal(t, http.StatusOK, status, decision)
		assert.Equal(t, "ask", decision["decision"])
		assert.Equal(t, "pending", decision["status"])
		assert.NotContains(t, decision, "receipt", "an open ask has none")
		approval := decision["approval"].(map[string]any)
		approvalID := approval["approval_id"].(string)
		assert.Equal(t, helpers.ApprovalBase().JoinPath("approvals", approvalID).String(), approval["url"])
		id := decision["decision_id"].(string)
		status, early := outcome(t, id, "succeeded")
		assert.Equal(t, http.StatusConflict, status, "nothing runs before the approval: %v", early)

		// The approval page learns, with no credential, where to sign the
		// approver in: Shop's issuer on Shop's origin, as its built-in client.
		status, signIn := refundCall(t, http.MethodGet, "/approvals/"+approvalID+"/sign_in", "", "", nil)
		require.Equal(t, http.StatusOK, status, signIn)
		issuer, err := url.Parse(signIn["issuer"].(string))
		require.NoError(t, err)
		assert.Equal(t, "https", issuer.Scheme, issuer)
		assert.Equal(t, "/__nextgen/oauth/"+f.project.ID, issuer.Path, "Shop's issuer, through Shop's proxy")
		assert.Equal(t, helpers.ApprovalPageClientID(), signIn["client_id"])
		status, unknown := refundCall(t, http.MethodGet, "/approvals/apv_"+helpers.RandString(26)+"/sign_in", "", "", nil)
		assert.Equal(t, http.StatusNotFound, status, unknown)

		// The approver signs in to the approval page with a passkey and
		// user verification.
		passkey := domain.SetAuthFactorPasskey(time.Now())
		passkey.UserVerified = true
		passkey.UserID = f.userID
		session := harness.CreateSessionWithFactor(t, f.project.ID, f.userID, passkey)
		page := harness.ProjectAccessToken(t, session, helpers.ConsoleOrigin+"/oauth/"+f.project.ID,
			helpers.ApprovalPageClientID(), helpers.ApprovalBase().String())

		// The approval page's token asks no decision: it was issued for no API.
		status, asked := refundCall(t, http.MethodPost, "/decisions", refundBackend, refundBackendKey, map[string]any{
			"token": page, "api": refundAPI, "action": "refund.create",
			"context": map[string]any{"amount": 10, "order_id": "ord_" + helpers.RandString(6)},
		})
		assert.NotEqual(t, http.StatusOK, status, asked)

		// The agent's own token answers no approval.
		status, refused := refundCall(t, http.MethodPost, "/approvals/"+approvalID+"/approve", "", agentAccess, nil)
		assert.Equal(t, http.StatusUnauthorized, status, refused)

		status, read := refundCall(t, http.MethodGet, "/approvals/"+approvalID, "", page, nil)
		require.Equal(t, http.StatusOK, status, read)
		assert.Equal(t, "pending", read["status"])
		status, granted := refundCall(t, http.MethodPost, "/approvals/"+approvalID+"/approve", "", page, nil)
		require.Equal(t, http.StatusOK, status, granted)
		assert.Equal(t, "granted", granted["status"])
		status, twice := refundCall(t, http.MethodPost, "/approvals/"+approvalID+"/approve", "", page, nil)
		assert.Equal(t, http.StatusConflict, status, "one answer per person: %v", twice)
		status, closed := refundCall(t, http.MethodGet, "/approvals/"+approvalID+"/sign_in", "", "", nil)
		assert.Equal(t, http.StatusNotFound, status, "nobody signs in to a closed approval: %v", closed)

		status, read = refundCall(t, http.MethodGet, "/decisions/"+id, refundBackend, refundBackendKey, nil)
		require.Equal(t, http.StatusOK, status, read)
		assert.Equal(t, "allowed", read["status"])
		claims := openRefundReceipt(t, f.project.ID, read)
		assert.Equal(t, "allow", claims["decision"], "the ask came to an allow")
		require.Len(t, claims["approvals"], 1)
		assert.Equal(t, f.userID, claims["approvals"].([]any)[0].(map[string]any)["approver_id"])

		status, reported := outcome(t, id, "failed")
		require.Equal(t, http.StatusOK, status, reported)
		assert.Equal(t, "failed", reported["status"])
		status, again := outcome(t, id, "succeeded")
		assert.Equal(t, http.StatusConflict, status, "allowed once: %v", again)

		assert.ElementsMatch(t, []domain.EventType{
			domain.EventTypeAuthzDecisionAsked, domain.EventTypeAuthzApprovalAnswered,
			domain.EventTypeAuthzApprovalClosed, domain.EventTypeAuthzOutcomeReported,
		}, eventsOf(t, id))
	})
}
