//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// plainCall calls the API with no credential.
func plainCall(t *testing.T, method, path string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, harness.APIBaseURL(t)+path, nil)
	require.NoError(t, err)
	resp, err := harness.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(raw)
}

// ownApproval is the approval an agent's call that lets someone in or locks
// someone out answers with (docs/design/api/agent-authority.md §4).
type ownApproval struct {
	DecisionID  string `json:"decision_id"`
	ApprovalID  string `json:"approval_id"`
	ApprovalURL string `json:"approval_url"`
}

// approvalAsked reads the approval a 403 auth.approval_required names.
func approvalAsked(t *testing.T, status int, body string) ownApproval {
	t.Helper()
	require.Equal(t, http.StatusForbidden, status, body)
	var refused struct {
		Code    string `json:"code"`
		Details struct {
			Details ownApproval `json:"details"`
		} `json:"details"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &refused))
	require.Equal(t, "auth.approval_required", refused.Code, body)
	approval := refused.Details.Details
	require.NotEmpty(t, approval.ApprovalID, body)
	assert.Equal(t, helpers.ApprovalBase().JoinPath("approvals", approval.ApprovalID).String(), approval.ApprovalURL)
	return approval
}

// askedCall makes an agent's call that a person must approve first, and
// reads the approval it answers with.
func askedCall(t *testing.T, bearer, method, path, body string) ownApproval {
	t.Helper()
	status, answer := bearerCall(t, bearer, method, path, body)
	return approvalAsked(t, status, answer)
}

// approverToken is the approval page's token for userID, signed in to the
// platform afresh with a passkey and user verification.
func approverToken(t *testing.T, userID string) string {
	t.Helper()
	passkey := domain.SetAuthFactorPasskey(time.Now())
	passkey.UserVerified = true
	passkey.UserID = userID
	session := harness.CreateSessionWithFactor(t, harness.EnsurePlatformProject(t).ID, userID, passkey)
	return harness.ProjectAccessToken(t, session, helpers.AccessTokenIssuer,
		helpers.ApprovalPageClientID(), helpers.ApprovalBase().String())
}

// approvedBearerCall makes an agent's call of an operation a person
// approves: the call asks, the person the token acts for approves on the
// approval page, and the same call goes through.
func approvedBearerCall(t *testing.T, session *domain.Session, bearer, method, path, body string) (int, string) {
	t.Helper()
	approval := askedCall(t, bearer, method, path, body)
	status, answer := bearerCall(t, approverToken(t, *session.UserID), http.MethodPost, "/approvals/"+approval.ApprovalID+"/approve", "")
	require.Equal(t, http.StatusOK, status, answer)
	return bearerCall(t, bearer, method, path, body)
}

// An agent's call that lets someone in waits for a person: it opens one
// approval and answers with the same one until it is answered; only the
// person acted for or an admin of the project approves it, on the platform
// issuer; then the same request goes through once, and the decision and its
// approval are in the project's own history.
func TestAgentsCallThatLetsSomeoneInWaitsForAPerson(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	claimProject(t, project.ID)
	agent := harness.AccessToken(t, session, helpers.APIAudience, "grant.create")
	invitations := "/invitations?project_id=" + project.ID
	viewer := `{"type":"project_member","project_member":{"relation":"viewer"}}`

	approval := askedCall(t, agent, http.MethodPost, invitations, viewer)
	again := askedCall(t, agent, http.MethodPost, invitations,
		`{"project_member":{"relation":"viewer"},"type":"project_member"}`)
	assert.Equal(t, approval, again, "the same arguments in another order are the same request, with the same approval")
	other := askedCall(t, agent, http.MethodPost, invitations,
		`{"type":"project_member","project_member":{"relation":"admin"}}`)
	assert.NotEqual(t, approval.ApprovalID, other.ApprovalID, "another request asks its own")

	status, signIn := plainCall(t, http.MethodGet, "/approvals/"+approval.ApprovalID+"/sign_in")
	require.Equal(t, http.StatusOK, status, signIn)
	assert.JSONEq(t, `{"issuer":"`+helpers.AccessTokenIssuer+`","client_id":"`+helpers.ApprovalPageClientID()+`"}`, signIn,
		"the platform's people approve on the platform issuer")

	stranger := platformUser(t)
	status, refused := bearerCall(t, approverToken(t, stranger), http.MethodPost, "/approvals/"+approval.ApprovalID+"/approve", "")
	assert.Equal(t, http.StatusForbidden, status, "neither acted for nor an admin of the project: %s", refused)

	status, read := bearerCall(t, approverToken(t, *session.UserID), http.MethodGet, "/approvals/"+approval.ApprovalID, "")
	require.Equal(t, http.StatusOK, status, read)
	assert.Contains(t, read, `"createInvitation"`)
	status, granted := bearerCall(t, approverToken(t, *session.UserID), http.MethodPost, "/approvals/"+approval.ApprovalID+"/approve", "")
	require.Equal(t, http.StatusOK, status, granted)

	status, body := bearerCall(t, agent, http.MethodPost, invitations, viewer)
	require.Equal(t, http.StatusCreated, status, body)
	next := askedCall(t, agent, http.MethodPost, invitations, viewer)
	assert.NotEqual(t, approval.ApprovalID, next.ApprovalID, "an approval lets one request through")

	// The project acted on records the decision, its approval and its
	// outcome. They are in the agent's request's chain, which its token's
	// session decided, so they are found by what they are about.
	events, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), &database.ListOptions[domain.EventField]{
		Filter: database.And(
			database.Equal(database.Col(domain.EventFieldProjectID), project.ID),
			database.Equal(database.Col(domain.EventFieldCategory), domain.EventCategoryAuthz),
			database.Or(
				database.Equal(database.Col(domain.EventFieldEntityID), approval.DecisionID),
				database.Equal(database.Col(domain.EventFieldEntityID), approval.ApprovalID),
			),
		),
	})
	require.NoError(t, err)
	types := map[domain.EventType]bool{}
	for _, event := range events.Items {
		types[event.EventType] = true
	}
	for _, want := range []domain.EventType{
		domain.EventTypeAuthzDecisionAsked, domain.EventTypeAuthzApprovalAnswered,
		domain.EventTypeAuthzApprovalClosed, domain.EventTypeAuthzOutcomeReported,
	} {
		assert.True(t, types[want], "%s in the project's history", want)
	}
}

// An admin of the project approves an agent's call too, and an approval
// granted for one person's agent lets no other agent's request through.
func TestAnAdminApprovesAnAgentsCall(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	claimProject(t, project.ID)
	admin := platformUser(t)
	harness.SeedProjectAdmin(t, project.ID, admin)
	agent := harness.AccessToken(t, session, helpers.APIAudience, "grant.create")
	invitations := "/invitations?project_id=" + project.ID
	viewer := `{"type":"project_member","project_member":{"relation":"viewer"}}`

	approval := askedCall(t, agent, http.MethodPost, invitations, viewer)
	status, granted := bearerCall(t, approverToken(t, admin), http.MethodPost, "/approvals/"+approval.ApprovalID+"/approve", "")
	require.Equal(t, http.StatusOK, status, granted)

	adminsAgent := harness.AccessToken(t, harness.CreateActiveSession(t, harness.EnsurePlatformProject(t).ID, admin), helpers.APIAudience, "grant.create")
	askedCall(t, adminsAgent, http.MethodPost, invitations, viewer)

	status, body := bearerCall(t, agent, http.MethodPost, invitations, viewer)
	require.Equal(t, http.StatusCreated, status, body)
}
