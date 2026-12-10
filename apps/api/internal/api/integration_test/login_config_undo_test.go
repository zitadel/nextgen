//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// undoShopApplication is an application with one public client: applying it lets
// a new client in.
func undoShopApplication(clients ...string) service.BuildReleaseInput {
	type client struct {
		Slug         string   `json:"slug"`
		ClientID     string   `json:"client_id"`
		Type         string   `json:"type"`
		GrantTypes   []string `json:"grant_types"`
		RedirectURIs []string `json:"redirect_uris"`
		Secret       string   `json:"secret"`
	}
	doc := struct {
		Slug    string   `json:"slug"`
		Name    string   `json:"name"`
		Clients []client `json:"clients"`
	}{Slug: "shop", Name: "Shop"}
	for _, slug := range clients {
		doc.Clients = append(doc.Clients, client{
			Slug: slug, ClientID: "shop-" + slug, Type: "confidential", Secret: "${{ SHOP_" + strings.ToUpper(slug) + "_SECRET }}", GrantTypes: []string{"authorization_code"},
			RedirectURIs: []string{"https://" + slug + ".shop.example/callback"},
		})
	}
	raw, _ := json.Marshal(doc)
	return service.BuildReleaseInput{Applications: []service.BuildApplication{{Document: raw}}}
}

func TestUndoEndsWhatTheUndoneVersionLetIn(t *testing.T) {
	t.Parallel()
	live, projectID := newLoginConfigProject(t, true)
	stmts := harness.DB.Statements()
	require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(),
		domain.VariableOwner{ProjectID: projectID}, nil,
		[]service.VariableToSet{
			{Name: "SHOP_WEB_SECRET", Value: "web-secret", IsSecret: true},
			{Name: "SHOP_AGENT_SECRET", Value: "agent-secret", IsSecret: true},
		}))

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: projectID, Name: helpers.TeamName()})
	require.NoError(t, err)
	userID := "user_" + helpers.RandString(10)
	email, err := domain.NewCreateAttribute("email", helpers.RandString(10)+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID: projectID, SchemaURL: apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
		ID: userID, InitialMembershipTeamID: &team.ID, Attributes: domain.CreateAttributes{*email},
	}))
	delegated := func(version, parentID string) string {
		t.Helper()
		delegation := &domain.Delegation{
			ProjectID: projectID, Type: domain.DelegationTypeConsent, UserID: userID, ClientID: "shop-web",
			Grantor: userID, ParentID: parentID, Scopes: []string{"orders.read"},
			ExpiresAt: time.Now().Add(time.Hour), LoginConfigVersion: version,
		}
		if parentID != "" {
			delegation.Type = domain.DelegationTypeExchange
		}
		require.NoError(t, stmts.CreateDelegation(t.Context(), delegation))
		return delegation.ID
	}
	revokedFor := func(delegationID string) string {
		t.Helper()
		delegation, err := stmts.GetDelegation(t.Context(), projectID, delegationID)
		require.NoError(t, err)
		return delegation.RevokedReason
	}

	signedIn := func(version string) string {
		t.Helper()
		session := &domain.Session{ProjectID: projectID, LoginConfigVersion: version}
		require.NoError(t, stmts.InsertSession(t.Context(), session))
		return session.ID
	}
	alive := func(sessionID string) bool {
		t.Helper()
		_, err := stmts.GetSessionByID(t.Context(), projectID, sessionID)
		if err != nil {
			require.ErrorIs(t, err, domain.ErrSessionNotFound())
			return false
		}
		return true
	}
	apply := func(bundle service.BuildReleaseInput) string {
		t.Helper()
		out, err := live.Apply(t.Context(), service.ApplyLoginConfigInput{ProjectID: projectID, Bundle: bundle})
		require.NoError(t, err)
		require.True(t, out.Changed)
		return out.Live.Release.ID
	}
	undo := func() {
		t.Helper()
		_, err := live.Undo(t.Context(), projectID, nil)
		require.NoError(t, err)
	}

	original := liveNow(t, live, projectID).Release.ID
	before := signedIn(original)
	consentBefore := delegated(original, "")

	// A version that only tightens a policy lets nobody new in: its undo
	// ends nothing.
	policy := apply(passwordPolicy(20))
	underPolicy := signedIn(policy)
	undo()
	assert.True(t, alive(underPolicy))
	assert.True(t, alive(before))

	// A version that adds an application, and with it a client, does.
	withShop := apply(undoShopApplication("web"))
	underShop, underShopToo := signedIn(withShop), signedIn(withShop)
	consentUnderShop := delegated(withShop, "")
	exchangedBelow := delegated("", consentUnderShop)
	undo()
	assert.Equal(t, domain.DelegationRevokedReasonConfigUndone, revokedFor(consentUnderShop))
	assert.Equal(t, domain.DelegationRevokedReasonParent, revokedFor(exchangedBelow), "the chain below an undone delegation ends with it")
	assert.Empty(t, revokedFor(consentBefore), "a delegation of another version stays")
	assert.False(t, alive(underShop))
	assert.False(t, alive(underShopToo))
	assert.True(t, alive(before), "a session of another version stays")
	assert.True(t, alive(underPolicy), "a session of another version stays")

	// A new revision of the application that adds a client lets in; one
	// that drops a client does not.
	apply(undoShopApplication("web"))
	withAgent := apply(undoShopApplication("web", "agent"))
	underAgent := signedIn(withAgent)
	undo()
	assert.False(t, alive(underAgent))
	apply(undoShopApplication("web", "agent"))
	dropsAgent := apply(undoShopApplication("web"))
	underWeb := signedIn(dropsAgent)
	undo()
	assert.True(t, alive(underWeb), "a version that dropped a client let nobody new in")

	events, err := stmts.ListEventsAfterCursor(t.Context(), projectID, time.Time{}, "", 1000)
	require.NoError(t, err)
	ended := map[string]bool{}
	for _, event := range events {
		if event.EventType != domain.EventTypeSessionDeleted || event.EntityID == nil {
			continue
		}
		var payload domain.SessionDeletedPayload
		require.NoError(t, json.Unmarshal(event.Payload, &payload))
		assert.Equal(t, domain.SessionDeletedReasonConfigUndone, payload.Reason)
		ended[*event.EntityID] = true
	}
	assert.Equal(t, map[string]bool{underShop: true, underShopToo: true, underAgent: true}, ended)
}
