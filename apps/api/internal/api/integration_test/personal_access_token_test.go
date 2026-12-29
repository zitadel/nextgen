//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/service"
)

const personalAccessTokens = "/platform/users/me/personal_access_tokens"

// createdPAT is what createMyPersonalAccessToken answers.
type createdPAT struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Scopes    []string  `json:"scopes"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	ClientID  *string   `json:"client_id"`
	Token     string    `json:"token"`
}

// patBody is a create request for scopes that expires in a week.
func patBody(name string, scopes ...string) string {
	body, _ := json.Marshal(map[string]any{
		"name":       name,
		"scopes":     scopes,
		"expires_at": time.Now().Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339),
	})
	return string(body)
}

// createPAT creates a PAT for the person of cookie from their Console
// session, as the Console does.
func createPAT(t *testing.T, cookie *http.Cookie, scopes ...string) createdPAT {
	t.Helper()
	status, body := consoleCall(t, cookie, http.MethodPost, personalAccessTokens, patBody("CI "+helpers.RandString(6), scopes...))
	require.Equal(t, http.StatusCreated, status, body)
	return decodePAT(t, body)
}

func decodePAT(t *testing.T, body string) createdPAT {
	t.Helper()
	var created createdPAT
	require.NoError(t, json.Unmarshal([]byte(body), &created))
	return created
}

// TestPersonalAccessTokenOnTheAPI pins ADR 095: a PAT a person creates from
// their Console session acts as them on the management API, capped by its
// scopes, and is seen in events with its owner as actor.
func TestPersonalAccessTokenOnTheAPI(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	cookie := sessionCookieOf(t, session)
	pat := createPAT(t, cookie, "user.read", "team.write", "personal_access_token.read")
	queryUsers := "/projects/" + project.ID + "/users/query"

	t.Run("it is shown once, as a PAT, with its record", func(t *testing.T) {
		assert.True(t, strings.HasPrefix(pat.ID, "tkn_"), pat.ID)
		assert.True(t, strings.HasPrefix(pat.Token, domain.PersonalAccessTokenPrefix+strings.TrimPrefix(pat.ID, "tkn_")+"_"), pat.Token)
		assert.Nil(t, pat.ClientID, "a Console session is no client")
		assert.Equal(t, []string{"personal_access_token.read", "team.write", "user.read"}, pat.Scopes)
		assert.WithinDuration(t, time.Now().Add(7*24*time.Hour), pat.ExpiresAt, time.Minute)

		status, body := consoleCall(t, cookie, http.MethodGet, personalAccessTokens, "")
		require.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, pat.ID)
		assert.Contains(t, body, pat.Name)
		assert.NotContains(t, body, pat.Token, "a list never answers the token")
		assert.NotContains(t, body, `"token"`)
	})

	t.Run("a scope it has, on a project its owner is granted", func(t *testing.T) {
		status, body := bearerCall(t, pat.Token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("a scope it lacks is refused, naming the scope", func(t *testing.T) {
		status, body := bearerCall(t, pat.Token, http.MethodGet, "/projects/"+project.ID, "")
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
		assert.Contains(t, body, "project.write")
	})

	t.Run("a scope is no grant: a project its owner has no role on stays unknown", func(t *testing.T) {
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		status, body := bearerCall(t, pat.Token, http.MethodPost, "/projects/"+other.ID+"/users/query", `{}`)
		cookieStatus, cookieBody := consoleCall(t, cookie, http.MethodPost, "/projects/"+other.ID+"/users/query", `{}`)
		assert.Equal(t, cookieStatus, status, "as the owner's own session is answered")
		assert.Equal(t, errorCode([]byte(cookieBody)), errorCode([]byte(body)))
		assert.NotEqual(t, http.StatusOK, status, body)
	})

	t.Run("an operation only a project secret may call takes no PAT", func(t *testing.T) {
		status, body := bearerCall(t, pat.Token, http.MethodPost, "/projects/"+project.ID+"/claim/init", `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})

	t.Run("it reads its owner's own records", func(t *testing.T) {
		status, body := bearerCall(t, pat.Token, http.MethodGet, personalAccessTokens, "")
		require.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, pat.ID)
	})

	t.Run("its writes name its owner, the PAT and that a PAT acted", func(t *testing.T) {
		// The events of a project nobody has claimed are read by operators
		// only; a claimed one's by its members.
		claimProject(t, project.ID)
		teamName := helpers.RandString(10)
		status, body := bearerCall(t, pat.Token, http.MethodPost, "/projects/"+project.ID+"/teams", `{"name":"`+teamName+`"}`)
		require.Equal(t, http.StatusCreated, status, body)

		events, err := harness.EnsureEventService(t).List(t.Context(), service.ListEventsRequest{
			ProjectID:  project.ID,
			EventTypes: []string{string(domain.EventTypeTeamCreated)},
			ActorID:    *session.UserID,
		})
		require.NoError(t, err)
		require.NotEmpty(t, events.Events)
		event := events.Events[0]
		require.NotNil(t, event.ActorType)
		assert.Equal(t, domain.EventActorTypeHuman, *event.ActorType, "a PAT's actor has its owner's kind")
		assert.Equal(t, pat.ID, event.TokenID)
		assert.Equal(t, "pat_shared", event.DelegationType)
		assert.Empty(t, event.ClientID)
	})

	t.Run("its creation is recorded, and no event holds the token", func(t *testing.T) {
		platform := harness.EnsurePlatformProject(t)
		events, err := harness.EnsureEventService(t).List(t.Context(), service.ListEventsRequest{
			ProjectID:  platform.ID,
			EntityType: "token",
			EntityID:   pat.ID,
		})
		require.NoError(t, err)
		var issued *domain.Event
		for _, event := range events.Events {
			if event.EventType == domain.EventTypeAuthTokenIssued {
				issued = event
			}
		}
		require.NotNil(t, issued, "creating a PAT records auth.token.issued")
		require.NotNil(t, issued.ActorID)
		assert.Equal(t, *session.UserID, *issued.ActorID)
		raw, err := json.Marshal(events.Events)
		require.NoError(t, err)
		assert.Contains(t, string(raw), "personal_access_token")
		_, secret, err := domain.ParsePersonalAccessToken(pat.Token)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), secret, "the secret is never recorded")
	})

	t.Run("the record holds the secret's hash, never the secret", func(t *testing.T) {
		record, err := harness.EnsureServiceDB(t).Statements().GetTokenByID(t.Context(), harness.EnsurePlatformProject(t).ID, pat.ID)
		require.NoError(t, err)
		_, secret, err := domain.ParsePersonalAccessToken(pat.Token)
		require.NoError(t, err)
		assert.Equal(t, domain.HashOf(secret), record.SecretHash)
		for _, stored := range []string{domaintest.RawHash(t, record.SecretHash), record.Name, record.ClientID, strings.Join(record.Scope, " ")} {
			assert.NotContains(t, stored, secret)
		}
		assert.Equal(t, pat.Name, record.Name)
	})

	t.Run("a wrong secret for its record is refused", func(t *testing.T) {
		id, _, err := domain.ParsePersonalAccessToken(pat.Token)
		require.NoError(t, err)
		forged := domain.PersonalAccessTokenString(id, strings.Repeat("A", 43))
		status, body := bearerCall(t, forged, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)

		mistyped := pat.Token[:len(pat.Token)-1] + "x"
		if mistyped == pat.Token {
			mistyped = pat.Token[:len(pat.Token)-1] + "y"
		}
		status, body = bearerCall(t, mistyped, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})
}

// A person creates a PAT for themselves from their Console session, or with a
// token issued for them that carries the create scope; a PAT holds no scope
// that token lacks, names its client, and never creates another. Its scopes
// are those a person's token can use, and it lives at most 90 days
// (ADR 095 §2, §3, §5).
func TestPersonalAccessTokenCreation(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	cookie := sessionCookieOf(t, session)

	t.Run("a person's token creates one with the create scope, within its own scopes", func(t *testing.T) {
		t.Parallel()
		without := harness.AccessToken(t, session, helpers.APIAudience, "user.read")
		status, body := bearerCall(t, without, http.MethodPost, personalAccessTokens, patBody("from a token", "user.read"))
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
		assert.Contains(t, body, "personal_access_token.create")

		token := harness.AccessToken(t, session, helpers.APIAudience, "user.read", "personal_access_token.create")
		status, body = bearerCall(t, token, http.MethodPost, personalAccessTokens, patBody("beyond", "user.read", "team.write"))
		require.Equal(t, http.StatusBadRequest, status, body)
		assert.Equal(t, "tkn.pat_invalid", errorCode([]byte(body)))
		assert.Contains(t, body, "team.write", "the refusal names the scope the creating token lacks")

		status, body = bearerCall(t, token, http.MethodPost, personalAccessTokens, patBody("from a token", "user.read"))
		require.Equal(t, http.StatusCreated, status, body)
		pat := decodePAT(t, body)
		require.NotNil(t, pat.ClientID)
		assert.Equal(t, "client_test_agent", *pat.ClientID, "the record names the client that created it")

		status, body = bearerCall(t, pat.Token, http.MethodPost, "/projects/"+project.ID+"/users/query", `{}`)
		require.Equal(t, http.StatusOK, status, body)

		status, body = consoleCall(t, cookie, http.MethodGet, personalAccessTokens, "")
		require.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, `"client_test_agent"`, "the list names it too")
	})

	t.Run("a PAT never creates one", func(t *testing.T) {
		t.Parallel()
		pat := createPAT(t, cookie, "user.read", "personal_access_token.read")
		status, body := bearerCall(t, pat.Token, http.MethodPost, personalAccessTokens, patBody("from a PAT", "user.read"))
		require.Equal(t, http.StatusUnauthorized, status, body)
	})

	t.Run("no PAT holds the create scope", func(t *testing.T) {
		t.Parallel()
		status, body := consoleCall(t, cookie, http.MethodPost, personalAccessTokens, patBody("chain", "user.read", "personal_access_token.create"))
		require.Equal(t, http.StatusBadRequest, status, body)
		assert.Equal(t, "tkn.pat_invalid", errorCode([]byte(body)))
	})

	t.Run("a scope no person's token can use is refused", func(t *testing.T) {
		t.Parallel()
		status, body := consoleCall(t, cookie, http.MethodPost, personalAccessTokens, patBody("unusable", "user.read", "flow_definition.delete"))
		require.Equal(t, http.StatusBadRequest, status, body)
		assert.Equal(t, "tkn.pat_invalid", errorCode([]byte(body)))
		assert.Contains(t, body, "flow_definition.delete")
	})

	t.Run("an expiry more than 90 days away is refused", func(t *testing.T) {
		t.Parallel()
		body, _ := json.Marshal(map[string]any{
			"name":       "forever",
			"scopes":     []string{"user.read"},
			"expires_at": time.Now().Add(91 * 24 * time.Hour).UTC().Format(time.RFC3339),
		})
		status, answer := consoleCall(t, cookie, http.MethodPost, personalAccessTokens, string(body))
		require.Equal(t, http.StatusBadRequest, status, answer)
		assert.Equal(t, "tkn.pat_invalid", errorCode([]byte(answer)))
	})

	t.Run("a person homed in another project holds none", func(t *testing.T) {
		t.Parallel()
		_, _, other := ownSessionUser(t)
		status, body := consoleCall(t, other, http.MethodPost, personalAccessTokens, patBody("elsewhere", "user.read"))
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "tkn.pat_owner_not_platform", errorCode([]byte(body)))
	})
}

// A PAT ends when it is revoked, when it expires, when its owner loses the
// role it relied on, and while its owner is not active (ADR 095 §3, §5).
func TestPersonalAccessTokenEnds(t *testing.T) {
	t.Parallel()

	t.Run("revoked by itself", func(t *testing.T) {
		t.Parallel()
		project, session := personOn(t, harness.SeedProjectAdmin)
		pat := createPAT(t, sessionCookieOf(t, session), "user.read", "personal_access_token.delete")
		queryUsers := "/projects/" + project.ID + "/users/query"
		status, body := bearerCall(t, pat.Token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusOK, status, body)

		status, body = bearerCall(t, pat.Token, http.MethodDelete, personalAccessTokens+"/"+pat.ID, "")
		require.Equal(t, http.StatusNoContent, status, body)

		status, body = bearerCall(t, pat.Token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})

	t.Run("revoked from the Console, and never someone else's", func(t *testing.T) {
		t.Parallel()
		_, owner := personOn(t, harness.SeedProjectAdmin)
		_, stranger := personOn(t, harness.SeedProjectAdmin)
		pat := createPAT(t, sessionCookieOf(t, owner), "user.read")

		status, body := consoleCall(t, sessionCookieOf(t, stranger), http.MethodDelete, personalAccessTokens+"/"+pat.ID, "")
		require.Equal(t, http.StatusNotFound, status, body)
		assert.Equal(t, "tkn.pat_not_found", errorCode([]byte(body)))
		status, body = consoleCall(t, sessionCookieOf(t, stranger), http.MethodDelete, personalAccessTokens+"/"+unknownLike(pat.ID), "")
		require.Equal(t, http.StatusNotFound, status, body)

		status, body = consoleCall(t, sessionCookieOf(t, owner), http.MethodDelete, personalAccessTokens+"/"+pat.ID, "")
		require.Equal(t, http.StatusNoContent, status, body)
		status, body = consoleCall(t, sessionCookieOf(t, owner), http.MethodGet, personalAccessTokens, "")
		require.Equal(t, http.StatusOK, status, body)
		assert.NotContains(t, body, pat.ID)
	})

	t.Run("a scope it lacks does not revoke it", func(t *testing.T) {
		t.Parallel()
		_, session := personOn(t, harness.SeedProjectAdmin)
		pat := createPAT(t, sessionCookieOf(t, session), "user.read")
		status, body := bearerCall(t, pat.Token, http.MethodDelete, personalAccessTokens+"/"+pat.ID, "")
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Contains(t, body, "personal_access_token.delete")
	})

	t.Run("expired", func(t *testing.T) {
		t.Parallel()
		project, session := personOn(t, harness.SeedProjectAdmin)
		token := expiredPAT(t, *session.UserID)
		status, body := bearerCall(t, token, http.MethodPost, "/projects/"+project.ID+"/users/query", `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})

	t.Run("its owner lost the role it relied on", func(t *testing.T) {
		t.Parallel()
		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		userID := platformUser(t)
		grant := harness.SeedProjectAdmin(t, project.ID, userID)
		session := harness.CreateActiveSession(t, harness.EnsurePlatformProject(t).ID, userID)
		pat := createPAT(t, sessionCookieOf(t, session), "user.read")
		queryUsers := "/projects/" + project.ID + "/users/query"

		status, body := bearerCall(t, pat.Token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusOK, status, body)

		require.NoError(t, harness.EnsureServiceDB(t).Statements().RevokeAuthzAssignment(t.Context(), project.ID, grant.ID))
		status, body = bearerCall(t, pat.Token, http.MethodPost, queryUsers, `{}`)
		assert.NotEqual(t, http.StatusOK, status, body)
		cookieStatus, _ := consoleCall(t, sessionCookieOf(t, session), http.MethodPost, queryUsers, `{}`)
		assert.Equal(t, cookieStatus, status, "as the owner's own session is now answered")
	})

	t.Run("its owner is deactivated", func(t *testing.T) {
		t.Parallel()
		project, session := personOn(t, harness.SeedProjectAdmin)
		pat := createPAT(t, sessionCookieOf(t, session), "user.read")
		queryUsers := "/projects/" + project.ID + "/users/query"
		status, body := bearerCall(t, pat.Token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusOK, status, body)

		require.NoError(t, harness.EnsureServiceDB(t).Statements().DeactivateUser(t.Context(), session.ProjectID, *session.UserID))
		status, body = bearerCall(t, pat.Token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})
}

// expiredPAT is a PAT for userID whose record expired a minute ago: a
// creation refuses a past expiry, so the record is written as one that
// outlived its 90 days would be.
func expiredPAT(t *testing.T, userID string) string {
	t.Helper()
	platform := harness.EnsurePlatformProject(t)
	expired := time.Now().Add(-time.Minute)
	secret := strings.Repeat("e", 43)
	record := &domain.Token{
		ProjectID:  platform.ID,
		UserID:     userID,
		Type:       domain.TokenTypePersonalAccessToken,
		Name:       "expired",
		Scope:      []string{"user.read"},
		ExpiresAt:  &expired,
		SecretHash: domain.HashOf(secret),
	}
	require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateToken(t.Context(), record))
	t.Cleanup(func() {
		_, _ = harness.EnsureServiceDB(t).Statements().DeleteTokenByID(context.Background(), platform.ID, record.TokenID)
	})
	return domain.PersonalAccessTokenString(record.TokenID, secret)
}

// Through the MCP endpoint a PAT is a person's credential: it is shown the
// tools its scopes cover among those a person's token reaches, and its calls
// act as its owner.
func TestPersonalAccessTokenThroughTheMCPEndpoint(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	pat := createPAT(t, sessionCookieOf(t, session), "user.read", "team.read", "personal_access_token.read")
	server := newMCPServer(t)

	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	mcpSession, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: projectSecret{secret: pat.Token}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = mcpSession.Close() })

	listed, err := mcpSession.ListTools(t.Context(), nil)
	require.NoError(t, err)
	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	assert.Contains(t, names, "queryUsers")
	assert.Contains(t, names, "getTeam")
	assert.Contains(t, names, "listMyPersonalAccessTokens")
	for _, hidden := range []string{"createUser", "deleteUser", "createTeam", "createProjectClaim", "createMyPersonalAccessToken", "revokeMyPersonalAccessToken"} {
		assert.NotContains(t, names, hidden)
	}

	read, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryUsers", Arguments: map[string]any{"project_id": project.ID}})
	require.NoError(t, err)
	require.False(t, read.IsError, mcpText(t, read))

	mine, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{Name: "listMyPersonalAccessTokens", Arguments: map[string]any{}})
	require.NoError(t, err)
	require.False(t, mine.IsError, mcpText(t, mine))
	assert.Contains(t, mcpText(t, mine), pat.ID)
	assert.NotContains(t, mcpText(t, mine), pat.Token)
}

// An agent the person signed in with the create scope makes a PAT for its
// unattended work through the MCP endpoint, then works with that PAT alone
// (ADR 095 §5).
func TestAnAgentCreatesItsOwnPersonalAccessTokenThroughTheMCPEndpoint(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	server := newMCPServer(t)
	// The person at the client says yes when the endpoint asks before the
	// PAT is created (x-zitadel-asks), and the question is kept.
	var asked []string
	var mu sync.Mutex
	connect := func(t *testing.T, bearer string) *sdk.ClientSession {
		client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, &sdk.ClientOptions{
			ElicitationHandler: func(_ context.Context, req *sdk.ElicitRequest) (*sdk.ElicitResult, error) {
				mu.Lock()
				defer mu.Unlock()
				asked = append(asked, req.Params.Message)
				return &sdk.ElicitResult{Action: "accept", Content: map[string]any{"confirm": true}}, nil
			},
		})
		mcpSession, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
			Endpoint:   server.URL,
			HTTPClient: &http.Client{Transport: projectSecret{secret: bearer}},
		}, nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = mcpSession.Close() })
		return mcpSession
	}

	signedIn := connect(t, harness.AccessToken(t, session, helpers.EndpointAudience, "user.read", "personal_access_token.create"))
	created, err := signedIn.CallTool(t.Context(), &sdk.CallToolParams{
		Name: "createMyPersonalAccessToken",
		Arguments: map[string]any{"body": map[string]any{
			"name":       "nightly report",
			"scopes":     []string{"user.read"},
			"expires_at": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
		}},
	})
	require.NoError(t, err)
	require.False(t, created.IsError, mcpText(t, created))
	pat := decodePAT(t, mcpText(t, created))
	require.NotEmpty(t, pat.Token)
	mu.Lock()
	require.Len(t, asked, 1, "the person is asked before the PAT is created")
	assert.Contains(t, asked[0], "createMyPersonalAccessToken")
	mu.Unlock()

	unattended := connect(t, pat.Token)
	read, err := unattended.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryUsers", Arguments: map[string]any{"project_id": project.ID}})
	require.NoError(t, err)
	require.False(t, read.IsError, mcpText(t, read))
}

// A person holds at most domain.PersonalAccessTokenMaxLive PATs that have not
// expired; revoking one makes room for the next.
func TestPersonalAccessTokenCap(t *testing.T) {
	t.Parallel()
	_, session := personOn(t, harness.SeedProjectAdmin)
	cookie := sessionCookieOf(t, session)
	var first createdPAT
	for i := range domain.PersonalAccessTokenMaxLive {
		created := createPAT(t, cookie, "user.read")
		if i == 0 {
			first = created
		}
	}

	status, body := consoleCall(t, cookie, http.MethodPost, personalAccessTokens, patBody("one too many", "user.read"))
	require.Equal(t, http.StatusBadRequest, status, body)
	assert.Equal(t, "tkn.pat_invalid", errorCode([]byte(body)))
	assert.Contains(t, body, "50 personal access tokens")

	status, body = consoleCall(t, cookie, http.MethodDelete, personalAccessTokens+"/"+first.ID, "")
	require.Equal(t, http.StatusNoContent, status, body)
	createPAT(t, cookie, "user.read")
}

// A person's personal access tokens end when their password is set, in the
// transaction that stores it (ADR 095 §3): a token someone created from a
// hijacked session does not outlive the new password. One auth.token.revoked
// names how many ended.
func TestPersonalAccessTokensEndWithThePassword(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	listOwn := func(t *testing.T, pat createdPAT) int {
		t.Helper()
		status, _ := bearerCall(t, pat.Token, http.MethodGet, personalAccessTokens, "")
		return status
	}

	for name, selfService := range map[string]bool{
		"set for them, as setUserPassword does":                 false,
		"set by the person, as a change or a reset will set it": true,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, session := personOn(t, harness.SeedProjectAdmin)
			cookie := sessionCookieOf(t, session)
			first := createPAT(t, cookie, "personal_access_token.read")
			second := createPAT(t, cookie, "personal_access_token.read", "user.read")
			_, bystander := personOn(t, harness.SeedProjectAdmin)
			untouched := createPAT(t, sessionCookieOf(t, bystander), "personal_access_token.read")
			require.Equal(t, http.StatusOK, listOwn(t, first))
			require.Equal(t, http.StatusOK, listOwn(t, second))

			require.NoError(t, harness.EnsureUserService(t).SetPassword(releaseContext(t), service.SetPasswordInput{
				ProjectID:   platform.ID,
				UserID:      *session.UserID,
				Password:    "A new passw0rd, after a scare!",
				SelfService: selfService,
			}))

			assert.Equal(t, http.StatusUnauthorized, listOwn(t, first), "a PAT stops working with the old password")
			assert.Equal(t, http.StatusUnauthorized, listOwn(t, second))
			assert.Equal(t, http.StatusOK, listOwn(t, untouched), "another person's PAT is not theirs to end")

			status, body := consoleCall(t, cookie, http.MethodGet, personalAccessTokens, "")
			require.Equal(t, http.StatusOK, status, body)
			assert.NotContains(t, body, first.ID)
			assert.NotContains(t, body, second.ID)

			events, err := harness.EnsureEventService(t).List(t.Context(), service.ListEventsRequest{
				ProjectID:  platform.ID,
				EventTypes: []string{string(domain.EventTypeAuthTokenRevoked)},
				UserID:     *session.UserID,
			})
			require.NoError(t, err)
			require.Len(t, events.Events, 1, "one event stands for every token that ended")
			event := events.Events[0]
			assert.Empty(t, event.EntityID)
			assert.JSONEq(t, `{"reason":"password_set","type":"personal_access_token","count":2}`, string(event.Payload))

			t.Run("a password set that ends none records none", func(t *testing.T) {
				require.NoError(t, harness.EnsureUserService(t).SetPassword(releaseContext(t), service.SetPasswordInput{
					ProjectID: platform.ID,
					UserID:    *session.UserID,
					Password:  "And an0ther one, to be sure!",
				}))
				events, err := harness.EnsureEventService(t).List(t.Context(), service.ListEventsRequest{
					ProjectID:  platform.ID,
					EventTypes: []string{string(domain.EventTypeAuthTokenRevoked)},
					UserID:     *session.UserID,
				})
				require.NoError(t, err)
				assert.Len(t, events.Events, 1)
			})

			t.Run("the person creates a new one after signing in with the new password", func(t *testing.T) {
				again := harness.CreateActiveSession(t, platform.ID, *session.UserID)
				replacement := createPAT(t, sessionCookieOf(t, again), "personal_access_token.read")
				assert.Equal(t, http.StatusOK, listOwn(t, replacement))
			})
		})
	}
}

// Removing a passkey on the platform project ends the person's personal access
// tokens too, and one auth.token.revoked names how many ended.
func TestPersonalAccessTokensEndWithARemovedPasskey(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	listOwn := func(t *testing.T, pat createdPAT) int {
		t.Helper()
		status, _ := bearerCall(t, pat.Token, http.MethodGet, personalAccessTokens, "")
		return status
	}
	register := func(t *testing.T, userID string) string {
		t.Helper()
		id := "upk_" + helpers.RandString(10)
		require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
			ID:           id,
			ProjectID:    platform.ID,
			UserID:       userID,
			CredentialID: helpers.RandString(20),
			PublicKey:    []byte("key"),
			Transports:   []string{},
		}))
		return id
	}

	_, session := personOn(t, harness.SeedProjectAdmin)
	cookie := sessionCookieOf(t, session)
	passkeyID := register(t, *session.UserID)
	register(t, *session.UserID)
	first := createPAT(t, cookie, "personal_access_token.read")
	second := createPAT(t, cookie, "personal_access_token.read", "user.read")
	_, bystander := personOn(t, harness.SeedProjectAdmin)
	untouched := createPAT(t, sessionCookieOf(t, bystander), "personal_access_token.read")
	require.Equal(t, http.StatusOK, listOwn(t, first))
	require.Equal(t, http.StatusOK, listOwn(t, second))

	status, body := consoleCall(t, cookie, http.MethodDelete, "/platform/users/me/passkeys/"+passkeyID, "")
	require.Equal(t, http.StatusNoContent, status, body)

	assert.Equal(t, http.StatusUnauthorized, listOwn(t, first))
	assert.Equal(t, http.StatusUnauthorized, listOwn(t, second))
	assert.Equal(t, http.StatusOK, listOwn(t, untouched), "another person's PAT is not theirs to end")

	events, err := harness.EnsureEventService(t).List(t.Context(), service.ListEventsRequest{
		ProjectID:  platform.ID,
		EventTypes: []string{string(domain.EventTypeAuthTokenRevoked)},
		UserID:     *session.UserID,
	})
	require.NoError(t, err)
	require.Len(t, events.Events, 1, "one event stands for every token that ended")
	assert.JSONEq(t, `{"reason":"passkey_removed","type":"personal_access_token","count":2}`, string(events.Events[0].Payload))
}

// A password set also stops what could create a new token: no credential
// from before it creates one, a Console session or a token issued in one,
// until its person signs in again (ADR 095 §3). Without this the token the
// set ended is replaced a moment later from the same hijacked session.
func TestNoCredentialFromBeforeAPasswordSetCreatesAPersonalAccessToken(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	// Signed in a minute ago: within the window, and clearly before the
	// password set below, beyond the skew the rule allows between the clocks
	// that stamp a sign-in and a password.
	session := signedInAt(t, platformUser(t), time.Now().Add(-time.Minute))
	cookie := sessionCookieOf(t, session)
	token := harness.AccessToken(t, session, helpers.APIAudience, "user.read", "personal_access_token.create")
	requireNewSignIn := func(t *testing.T, status int, body string) {
		t.Helper()
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "tkn.pat_sign_in_required", errorCode([]byte(body)))
		assert.Contains(t, body, `"reason":"password_set_after_sign_in"`)
		assert.NotContains(t, body, "max_age_seconds", "no window to wait out: only a new sign-in helps")
	}

	// Both credentials create one while the password they signed in with
	// stands.
	createPAT(t, cookie, "user.read")
	status, body := bearerCall(t, token, http.MethodPost, personalAccessTokens, patBody("from a token", "user.read"))
	require.Equal(t, http.StatusCreated, status, body)

	require.NoError(t, harness.EnsureUserService(t).SetPassword(releaseContext(t), service.SetPasswordInput{
		ProjectID: platform.ID,
		UserID:    *session.UserID,
		Password:  "A new passw0rd, after a scare!",
	}))

	t.Run("the session that signed in a moment before the set", func(t *testing.T) {
		status, body := consoleCall(t, cookie, http.MethodPost, personalAccessTokens, patBody("again", "user.read"))
		requireNewSignIn(t, status, body)
	})

	t.Run("the access token issued in that session", func(t *testing.T) {
		status, body := bearerCall(t, token, http.MethodPost, personalAccessTokens, patBody("again", "user.read"))
		requireNewSignIn(t, status, body)
	})

	t.Run("a new access token issued in that session", func(t *testing.T) {
		refreshed := harness.AccessToken(t, session, helpers.APIAudience, "user.read", "personal_access_token.create")
		status, body := bearerCall(t, refreshed, http.MethodPost, personalAccessTokens, patBody("again", "user.read"))
		requireNewSignIn(t, status, body)
	})

	t.Run("both still do everything else", func(t *testing.T) {
		status, body := consoleCall(t, cookie, http.MethodGet, personalAccessTokens, "")
		require.Equal(t, http.StatusOK, status, body)
		readOnly := harness.AccessToken(t, session, helpers.APIAudience, "personal_access_token.read")
		status, body = bearerCall(t, readOnly, http.MethodGet, personalAccessTokens, "")
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("a sign-in after the set creates one again, on both paths", func(t *testing.T) {
		again := harness.CreateActiveSession(t, platform.ID, *session.UserID)
		createPAT(t, sessionCookieOf(t, again), "user.read")
		fresh := harness.AccessToken(t, again, helpers.APIAudience, "user.read", "personal_access_token.create")
		status, body := bearerCall(t, fresh, http.MethodPost, personalAccessTokens, patBody("from a new sign-in", "user.read"))
		require.Equal(t, http.StatusCreated, status, body)
	})
}

// A registration writes the person's password and their first sign-in in one
// transaction, where the database may stamp the sign-in a moment before the
// password (Postgres stamps one at the transaction's start, the other at the
// statement). That sign-in was made with that password, so the person
// creates a token with it.
func TestASignInWrittenWithItsPasswordCreatesAPersonalAccessToken(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	userID := platformUser(t)
	pool := harness.EnsureServiceDB(t)
	attempt := &domain.AuthAttempt{ProjectID: platform.ID}
	require.NoError(t, pool.Statements().CreateAuthAttempt(t.Context(), attempt))
	t.Cleanup(func() { _ = pool.Statements().DeleteAuthAttemptByID(context.Background(), platform.ID, attempt.ID) })

	// As the create_user step does: the password, then the factors.
	require.NoError(t, pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		if err := tx.Statements().SetUserPassword(ctx, &domain.SetUserPassword{ProjectID: platform.ID, UserID: userID, EncodedHash: domaintest.Hashed(t, "not-a-real-hash")}); err != nil {
			return err
		}
		for _, factor := range []domain.AuthFactor{&domain.AuthFactorUser{UserID: userID}, &domain.AuthFactorPassword{}} {
			if _, err := tx.Statements().SetAuthAttemptFactor(ctx, platform.ID, attempt.ID, factor, userID); err != nil {
				return err
			}
		}
		return nil
	}))
	plain := "handoff_" + helpers.RandString(12)
	sum := sha256.Sum256([]byte(plain))
	attempt.HandoffToken = &domain.HandoffToken{TokenHash: sum[:]}
	require.NoError(t, pool.Statements().HandoffAuthAttempt(t.Context(), attempt))
	session, err := harness.EnsureSessionService(t).Exchange(t.Context(), service.ExchangeInput{ProjectID: platform.ID, HandoffToken: plain})
	require.NoError(t, err)

	createPAT(t, sessionCookieOf(t, session), "user.read")
}

// signedInAt signs userID in to the platform project as CreateActiveSession
// does, with the password verified at `at` and not now.
func signedInAt(t *testing.T, userID string, at time.Time) *domain.Session {
	t.Helper()
	return exchangeAttempt(t, &domain.AuthAttempt{
		ProjectID: harness.EnsurePlatformProject(t).ID,
		Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}, domain.SetAuthFactorPassword(at)},
	})
}

// exchangeAttempt stores a completed attempt, hands it off and exchanges it
// for its session.
func exchangeAttempt(t *testing.T, attempt *domain.AuthAttempt) *domain.Session {
	t.Helper()
	stmts := harness.EnsureServiceDB(t).Statements()
	require.NoError(t, stmts.CreateAuthAttempt(t.Context(), attempt))
	t.Cleanup(func() { _ = stmts.DeleteAuthAttemptByID(context.Background(), attempt.ProjectID, attempt.ID) })
	plain := "handoff_" + helpers.RandString(12)
	sum := sha256.Sum256([]byte(plain))
	attempt.HandoffToken = &domain.HandoffToken{TokenHash: sum[:]}
	require.NoError(t, stmts.HandoffAuthAttempt(t.Context(), attempt))
	session, err := harness.EnsureSessionService(t).Exchange(t.Context(), service.ExchangeInput{ProjectID: attempt.ProjectID, HandoffToken: plain})
	require.NoError(t, err)
	return session
}

// A Console session creates a personal access token only within 15 minutes
// of a sign-in in that session (ADR 095 §5): a session someone else got hold
// of has no recent sign-in. A token issued for the person is held to its
// create scope instead.
func TestPersonalAccessTokenNeedsARecentSignIn(t *testing.T) {
	t.Parallel()
	create := func(t *testing.T, session *domain.Session) (int, string) {
		t.Helper()
		return consoleCall(t, sessionCookieOf(t, session), http.MethodPost, personalAccessTokens, patBody("CI "+helpers.RandString(6), "user.read"))
	}
	requireSignIn := func(t *testing.T, status int, body string) {
		t.Helper()
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "tkn.pat_sign_in_required", errorCode([]byte(body)))
		assert.Contains(t, body, `"reason":"sign_in_too_old"`)
		assert.Contains(t, body, `"max_age_seconds":900`, "the refusal names the window")
	}
	longAgo := func() time.Time { return time.Now().Add(-domain.PersonalAccessTokenSignInWindow - time.Minute) }

	t.Run("a session that signed in longer ago is refused, and stays signed in", func(t *testing.T) {
		t.Parallel()
		session := signedInAt(t, platformUser(t), longAgo())
		status, body := create(t, session)
		requireSignIn(t, status, body)

		status, body = consoleCall(t, sessionCookieOf(t, session), http.MethodGet, personalAccessTokens, "")
		require.Equal(t, http.StatusOK, status, body)
		assert.NotContains(t, body, `"id"`, "nothing was created")
	})

	t.Run("a session that signed in within the window creates one", func(t *testing.T) {
		t.Parallel()
		session := signedInAt(t, platformUser(t), time.Now().Add(-domain.PersonalAccessTokenSignInWindow+time.Minute))
		status, body := create(t, session)
		require.Equal(t, http.StatusCreated, status, body)
	})

	t.Run("renewing the session without a proof does not count as a sign-in", func(t *testing.T) {
		t.Parallel()
		session := signedInAt(t, platformUser(t), longAgo())
		// Whoever holds the session can run a sign-in against it. Its
		// factors complete that attempt as they are, so it exchanges into a
		// new session token with nothing proven.
		attempt, err := harness.EnsureAuthAttemptService(t).Create(t.Context(), service.CreateAuthAttemptInput{
			ProjectID: session.ProjectID,
			SessionID: &session.ID,
		})
		require.NoError(t, err)
		require.True(t, attempt.IsCompleted(), "the inherited factors complete the attempt")
		renewed := exchangeAttempt(t, &domain.AuthAttempt{ProjectID: session.ProjectID, SessionID: &session.ID, Checks: attempt.Checks})
		require.Equal(t, session.ID, renewed.ID)
		require.NotEqual(t, session.TokenID, renewed.TokenID)

		status, body := create(t, renewed)
		requireSignIn(t, status, body)
	})

	t.Run("proving the password again in the session does", func(t *testing.T) {
		t.Parallel()
		userID := platformUser(t)
		session := signedInAt(t, userID, longAgo())
		status, body := create(t, session)
		requireSignIn(t, status, body)

		again := exchangeAttempt(t, &domain.AuthAttempt{
			ProjectID: session.ProjectID,
			SessionID: &session.ID,
			Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}, &domain.AuthFactorPassword{}},
		})
		require.Equal(t, session.ID, again.ID)
		status, body = create(t, again)
		require.Equal(t, http.StatusCreated, status, body)
	})

	t.Run("a person's token with the create scope is not held to the window", func(t *testing.T) {
		t.Parallel()
		session := signedInAt(t, platformUser(t), longAgo())
		token := harness.AccessToken(t, session, helpers.APIAudience, "user.read", "personal_access_token.create")
		status, body := bearerCall(t, token, http.MethodPost, personalAccessTokens, patBody("from a token", "user.read"))
		require.Equal(t, http.StatusCreated, status, body)
	})
}
