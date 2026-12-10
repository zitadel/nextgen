//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// shopModel is the contract's example (on-ramp.md §5): a store's managers,
// directly or through a team, refund its orders, and so may a refunder,
// which a client can be.
const shopModel = `model
  schema 1.1
type user
type client
type team
  relations
    define member: [user]
type store
  relations
    define manager: [user, team#member]
    define refunder: [user, client] or manager
type order
  relations
    define store: [store]
    define can_refund: refunder from store
`

// shopModelWithoutOrders drops the order type the relations below use.
const shopModelWithoutOrders = `model
  schema 1.1
type user
type client
type team
  relations
    define member: [user]
type store
  relations
    define manager: [user, team#member]
    define refunder: [user, client] or manager
`

// TestCustomerAuthorizationModel is the customer's own model over HTTP from
// end to end: the model is applied with the login config, relations are
// written, queried and checked (directly, through a team, through a
// tuple-to-userset, and for a client's own token), and a change that would
// orphan stored relations is refused until they are deleted.
func TestCustomerAuthorizationModel(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	deployRefundShop(t, f.project.ID)
	secret := f.client.Token()
	project := "?project_id=" + f.project.ID

	apply := func(t *testing.T, model string) (int, map[string]any) {
		t.Helper()
		return relationCall(t, http.MethodPut, "/login_config"+project, "", secret, map[string]any{
			"set": map[string]any{"authorization": map[string]any{"model": model}},
		})
	}
	check := func(t *testing.T, body map[string]any) (int, map[string]any) {
		t.Helper()
		return relationCall(t, http.MethodPost, "/relations/check", refundBackend, refundBackendKey, body)
	}
	allowed := func(t *testing.T, subject, relation, object string) bool {
		t.Helper()
		status, answer := check(t, map[string]any{"project_id": f.project.ID, "subject": subject, "relation": relation, "object": object})
		require.Equal(t, http.StatusOK, status, answer)
		return answer["allowed"].(bool)
	}
	eventCount := func(t *testing.T, typ domain.EventType) int {
		t.Helper()
		events, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), &database.ListOptions[domain.EventField]{
			Filter: database.And(
				database.Equal(database.Col(domain.EventFieldProjectID), f.project.ID),
				database.Equal(database.Col(domain.EventFieldEventType), string(typ)),
			),
		})
		require.NoError(t, err)
		return len(events.Items)
	}

	// Before a model, relations have nothing to be written against.
	status, body := relationCall(t, http.MethodPost, "/relations"+project, "", secret, map[string]any{
		"writes": []any{map[string]any{"object": "store:s1", "relation": "manager", "subject": "user:" + f.userID}},
	})
	require.Equal(t, http.StatusConflict, status, body)
	assert.Equal(t, "rln.no_model", body["code"])

	// A construct outside the profile is refused with where it is.
	status, body = apply(t, "model\n  schema 1.1\ntype user\ntype doc\n  relations\n    define a: [user]\n    define b: [user]\n    define c: a and b\n")
	require.Equal(t, http.StatusBadRequest, status, body)
	resources := body["details"].(map[string]any)["resources"].([]any)
	require.Len(t, resources, 1)
	refused := resources[0].(map[string]any)
	assert.Equal(t, "azm.invalid", refused["code"])
	assert.Equal(t, "authorization", refused["kind"])
	refusal := refused["details"].(map[string]any)["details"].(map[string]any)["refusals"].([]any)[0].(map[string]any)
	assert.EqualValues(t, 8, refusal["line"], refusal)
	assert.NotZero(t, refusal["column"], refusal)

	status, body = apply(t, shopModel)
	require.Equal(t, http.StatusOK, status, body)
	version := body["version"]
	assert.Equal(t, 1, eventCount(t, domain.EventTypeAuthzModelUpdated))

	status, body = relationCall(t, http.MethodGet, "/authorization_model"+project, "", secret, nil)
	require.Equal(t, http.StatusOK, status, body)
	assert.Equal(t, shopModel, body["model"])
	assert.Equal(t, version, body["login_config_version"])

	// One write the model does not allow refuses them all, by its index.
	status, body = relationCall(t, http.MethodPost, "/relations"+project, "", secret, map[string]any{
		"writes": []any{
			map[string]any{"object": "store:s1", "relation": "manager", "subject": "team:" + f.teamID + "#member"},
			map[string]any{"object": "order:o1", "relation": "can_refund", "subject": "user:" + f.userID},
		},
	})
	require.Equal(t, http.StatusBadRequest, status, body)
	assert.Equal(t, "rln.invalid", body["code"])
	assert.EqualValues(t, 1, body["details"].(map[string]any)["details"].(map[string]any)["index"], body)
	assert.Zero(t, eventCount(t, domain.EventTypeAuthzRelationWritten), "a refused call writes nothing")

	writes := []any{
		map[string]any{"object": "store:s1", "relation": "manager", "subject": "team:" + f.teamID + "#member"},
		map[string]any{"object": "order:o1", "relation": "store", "subject": "store:s1"},
		map[string]any{"object": "store:s2", "relation": "refunder", "subject": "user:" + f.userID},
		map[string]any{"object": "store:s1", "relation": "refunder", "subject": "client:" + refundAgent},
	}
	status, body = relationCall(t, http.MethodPost, "/relations"+project, "", secret, map[string]any{"writes": writes})
	require.Equal(t, http.StatusNoContent, status, body)
	status, body = relationCall(t, http.MethodPost, "/relations"+project, "", secret, map[string]any{"writes": writes})
	require.Equal(t, http.StatusNoContent, status, body)
	assert.Equal(t, 4, eventCount(t, domain.EventTypeAuthzRelationWritten), "writing what exists writes no event")

	t.Run("check: direct, through a team, through the order's store", func(t *testing.T) {
		assert.True(t, allowed(t, "user:"+f.userID, "refunder", "store:s2"), "direct")
		assert.True(t, allowed(t, "user:"+f.userID, "manager", "store:s1"), "a member of the team that manages s1")
		assert.True(t, allowed(t, "user:"+f.userID, "can_refund", "order:o1"), "refunder from the order's store")
		assert.False(t, allowed(t, "user:user_stranger", "can_refund", "order:o1"))
		assert.False(t, allowed(t, "user:"+f.userID, "can_refund", "order:o2"))
		assert.True(t, allowed(t, "client:"+refundAgent, "can_refund", "order:o1"), "a client holds relations too")
	})

	t.Run("check: a client's own token is the client", func(t *testing.T) {
		status, answer := check(t, map[string]any{"token": refundAgentToken(t, f), "relation": "can_refund", "object": "order:o1"})
		require.Equal(t, http.StatusOK, status, answer)
		assert.Equal(t, true, answer["allowed"])
	})

	t.Run("check: refused questions", func(t *testing.T) {
		status, answer := check(t, map[string]any{"project_id": f.project.ID, "subject": "user:" + f.userID, "relation": "owner", "object": "store:s1"})
		assert.Equal(t, http.StatusBadRequest, status, answer)
		assert.Equal(t, "rln.invalid", answer["code"])
		status, answer = check(t, map[string]any{"subject": "user:" + f.userID, "relation": "manager", "object": "store:s1"})
		assert.Equal(t, http.StatusBadRequest, status, answer, "a subject needs its project")
		status, answer = relationCall(t, http.MethodPost, "/relations/check", refundBackend, "wrong", map[string]any{
			"project_id": f.project.ID, "subject": "user:" + f.userID, "relation": "manager", "object": "store:s1",
		})
		assert.Equal(t, http.StatusUnauthorized, status, answer)
	})

	t.Run("query: filtered and paged", func(t *testing.T) {
		status, page := relationCall(t, http.MethodPost, "/relations/query"+project, "", secret, map[string]any{"object": "store:s1", "limit": 1})
		require.Equal(t, http.StatusOK, status, page)
		require.Len(t, page["relations"], 1)
		next, ok := page["next_page_token"].(string)
		require.True(t, ok, page)
		status, page = relationCall(t, http.MethodPost, "/relations/query"+project, "", secret, map[string]any{"object": "store:s1", "limit": 1, "page_token": next})
		require.Equal(t, http.StatusOK, status, page)
		require.Len(t, page["relations"], 1)
		assert.Nil(t, page["next_page_token"])

		status, page = relationCall(t, http.MethodPost, "/relations/query"+project, "", secret, map[string]any{"subject": "client"})
		require.Equal(t, http.StatusOK, status, page)
		require.Len(t, page["relations"], 1)
		assert.Equal(t, "client:"+refundAgent, page["relations"].([]any)[0].(map[string]any)["subject"])
	})

	t.Run("a change that orphans stored relations is refused until they are deleted", func(t *testing.T) {
		status, body := apply(t, shopModelWithoutOrders)
		require.Equal(t, http.StatusConflict, status, body)
		assert.Equal(t, "azm.in_use", body["code"])
		inUse := body["details"].(map[string]any)["details"].(map[string]any)["in_use"].([]any)
		require.Len(t, inUse, 1)
		assert.Equal(t, map[string]any{"type": "order", "relations": float64(1)}, inUse[0])

		status, body = relationCall(t, http.MethodPost, "/relations"+project, "", secret, map[string]any{
			"deletes": []any{map[string]any{"object": "order:o1", "relation": "store", "subject": "store:s1"}},
		})
		require.Equal(t, http.StatusNoContent, status, body)
		assert.Equal(t, 1, eventCount(t, domain.EventTypeAuthzRelationDeleted))

		status, body = apply(t, shopModelWithoutOrders)
		require.Equal(t, http.StatusOK, status, body)
		assert.Equal(t, 2, eventCount(t, domain.EventTypeAuthzModelUpdated))

		// Undo restores the model with orders.
		status, body = relationCall(t, http.MethodPost, "/login_config/undo"+project, "", secret, map[string]any{})
		require.Equal(t, http.StatusOK, status, body)
		status, body = relationCall(t, http.MethodGet, "/authorization_model"+project, "", secret, nil)
		require.Equal(t, http.StatusOK, status, body)
		assert.Equal(t, shopModel, body["model"])
		assert.Equal(t, 3, eventCount(t, domain.EventTypeAuthzModelUpdated))
	})
}

// TestAllowedInDecision is allowed(relation, object) in an action's rules
// over HTTP (on-ramp.md §5, "In decisions"): the one decision call checks the
// caller's relations in the project's model and records each check in its
// event; a check the model cannot answer fails the call, never the rule.
func TestAllowedInDecision(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	deployRefundShopWith(t, f.project.ID, []any{
		map[string]any{"name": "blocked", "when": `allowed("blocked", resource)`, "decide": "deny"},
		map[string]any{"name": "holder", "when": `allowed("can_refund", "order:" + context.order_id) && context.amount <= 500`, "decide": "allow"},
		map[string]any{"name": "rest", "decide": "deny"},
	})
	secret := f.client.Token()
	project := "?project_id=" + f.project.ID
	agentAccess := refundAgentToken(t, f)

	decide := func(t *testing.T, orderID string, amount int) (int, map[string]any) {
		t.Helper()
		return refundCall(t, http.MethodPost, "/decisions", refundBackend, refundBackendKey, map[string]any{
			"token": agentAccess, "api": refundAPI, "action": "refund.create",
			"context":  map[string]any{"amount": amount, "order_id": orderID},
			"resource": "order:" + orderID,
		})
	}
	relationsOf := func(t *testing.T, decisionID string) []any {
		t.Helper()
		events, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), &database.ListOptions[domain.EventField]{
			Filter: database.And(
				database.Equal(database.Col(domain.EventFieldProjectID), f.project.ID),
				database.Equal(database.Col(domain.EventFieldEntityID), decisionID),
			),
		})
		require.NoError(t, err)
		require.Len(t, events.Items, 1)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(events.Items[0].Payload, &payload))
		relations, _ := payload["relations"].([]any)
		return relations
	}

	// Without a model, no relation can be checked: the call fails, and no
	// rule matches by a check that could not be made.
	status, body := decide(t, "o1", 100)
	require.Equal(t, http.StatusBadRequest, status, body)
	assert.Equal(t, "dec.invalid", body["code"], body)
	assert.Contains(t, fmt.Sprint(body["details"]), "no authorization model", body)

	model := shopModel + `    define blocked: [user, client]
`
	status, body = relationCall(t, http.MethodPut, "/login_config"+project, "", secret, map[string]any{
		"set": map[string]any{"authorization": map[string]any{"model": model}},
	})
	require.Equal(t, http.StatusOK, status, body)
	status, body = relationCall(t, http.MethodPost, "/relations"+project, "", secret, map[string]any{"writes": []any{
		map[string]any{"object": "order:o1", "relation": "store", "subject": "store:s1"},
		map[string]any{"object": "order:o2", "relation": "store", "subject": "store:s1"},
		map[string]any{"object": "store:s1", "relation": "refunder", "subject": "client:" + refundAgent},
		map[string]any{"object": "order:o2", "relation": "blocked", "subject": "client:" + refundAgent},
	}})
	require.Equal(t, http.StatusNoContent, status, body)
	subject := "client:" + refundAgent

	t.Run("a refunder of the order's store is allowed, and the checks are recorded", func(t *testing.T) {
		status, decision := decide(t, "o1", 100)
		require.Equal(t, http.StatusOK, status, decision)
		assert.Equal(t, "allow", decision["decision"])
		assert.Equal(t, "holder", decision["rule"])
		assert.Equal(t, []any{
			map[string]any{"relation": "blocked", "object": "order:o1", "subject": subject, "allowed": false},
			map[string]any{"relation": "can_refund", "object": "order:o1", "subject": subject, "allowed": true},
		}, relationsOf(t, decision["decision_id"].(string)))
	})

	t.Run("a blocked order is denied by the first rule", func(t *testing.T) {
		status, decision := decide(t, "o2", 100)
		require.Equal(t, http.StatusOK, status, decision)
		assert.Equal(t, "deny", decision["decision"])
		assert.Equal(t, "blocked", decision["rule"])
		assert.Equal(t, []any{
			map[string]any{"relation": "blocked", "object": "order:o2", "subject": subject, "allowed": true},
		}, relationsOf(t, decision["decision_id"].(string)))
	})

	t.Run("an order of another store falls through", func(t *testing.T) {
		status, decision := decide(t, "o3", 100)
		require.Equal(t, http.StatusOK, status, decision)
		assert.Equal(t, "deny", decision["decision"])
		assert.Equal(t, "rest", decision["rule"])
		assert.Len(t, relationsOf(t, decision["decision_id"].(string)), 2)
	})

	t.Run("a malformed object fails the call", func(t *testing.T) {
		status, body := refundCall(t, http.MethodPost, "/decisions", refundBackend, refundBackendKey, map[string]any{
			"token": agentAccess, "api": refundAPI, "action": "refund.create",
			"context":  map[string]any{"amount": 100, "order_id": "o1"},
			"resource": "not an object",
		})
		require.Equal(t, http.StatusBadRequest, status, body)
		assert.Equal(t, "dec.invalid", body["code"], body)
	})
}

// relationCall calls the API under test as refundCall does, and reads an
// answer without a body as an empty object.
func relationCall(t *testing.T, method, path, user, secret string, body any) (int, map[string]any) {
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
	} else {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	out := map[string]any{}
	if len(raw) > 0 {
		require.NoError(t, json.Unmarshal(raw, &out), string(raw))
	}
	return resp.StatusCode, out
}
