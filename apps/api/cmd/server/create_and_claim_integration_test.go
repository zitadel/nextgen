//go:build sqlite_integration

package server

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/mcp"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
	configdefaults "github.com/zitadel/nextgen/packages/config/defaults"
)

// person is someone who signs in to the platform: their personal team, and
// the cookie of a session of theirs.
type person struct {
	userID, teamID string
	session        *domain.Session
	cookie         string
}

// signUp creates a person on the platform as sign-in leaves them, with their
// personal team, and signs them in.
func signUp(t *testing.T, platform *app) person {
	t.Helper()
	ctx := t.Context()
	userID := "user_" + strings.ToLower(time.Now().Format("150405.000000000"))
	userID = strings.ReplaceAll(userID, ".", "")
	email, err := domain.NewCreateAttribute("email", userID+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, platform.db.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		return tx.Statements().CreateUser(ctx, &domain.CreateUser{
			ProjectID:  domain.PlatformProjectID,
			SchemaURL:  apischemas.DefaultHumanUserSchemaURL(configdefaults.DefaultBuiltinSchemaBase),
			ID:         userID,
			Attributes: domain.CreateAttributes{*email},
		})
	}))
	require.NoError(t, service.NewPersonalTeamService(platform.db, domain.PlatformProjectID).
		EnsurePersonalTeam(ctx, domain.PlatformProjectID, userID))
	membership, err := platform.db.Statements().GetPersonalTeamMembership(ctx, domain.PlatformProjectID, userID)
	require.NoError(t, err)

	// A handed-off sign-in with a verified factor, exchanged for a session,
	// as the harness's CreateActiveSession does.
	stmts := platform.db.Statements()
	attempt := &domain.AuthAttempt{
		ProjectID:      domain.PlatformProjectID,
		RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword},
		Checks:         []domain.AuthCheck{&domain.AuthFactorUser{UserID: userID}, &domain.AuthFactorPassword{}},
	}
	require.NoError(t, stmts.CreateAuthAttempt(ctx, attempt))
	handoff := "handoff_" + userID
	sum := sha256.Sum256([]byte(handoff))
	attempt.HandoffToken = &domain.HandoffToken{TokenHash: sum[:]}
	require.NoError(t, stmts.HandoffAuthAttempt(ctx, attempt))
	sessions := service.NewSessionService(platform.db, service.StatementsUserRefResolver{Pool: platform.db},
		service.SessionConfig{DefaultTTL: time.Hour, MaxTTL: 24 * time.Hour})
	session, err := sessions.Exchange(ctx, service.ExchangeInput{ProjectID: domain.PlatformProjectID, HandoffToken: handoff})
	require.NoError(t, err)
	crypter, err := platform.keys.GetProjectCrypter(ctx, domain.PlatformProjectID, domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)
	cookie, err := session.Token(crypter)
	require.NoError(t, err)
	return person{userID: userID, teamID: membership.TeamID, session: session, cookie: cookie}
}

// pat is a new personal access token of p, with project.write and
// team.write. Each is a credential a cell has not asked the platform about,
// so none of its answers is cached yet.
func (p person) pat(t *testing.T, platform *app) (token, tokenID string) {
	t.Helper()
	created, token, err := service.NewPersonalAccessTokenService(platform.db, domain.PlatformProjectID, api.PersonScopes).
		Create(t.Context(), service.CreatePersonalAccessTokenInput{
			ProjectID: domain.PlatformProjectID,
			UserID:    p.userID,
			Name:      "CI " + time.Now().Format(time.RFC3339Nano),
			Scopes:    []string{"project.write", "team.write", "team.read"},
			ExpiresAt: time.Now().Add(time.Hour),
			SessionID: p.session.ID,
		})
	require.NoError(t, err)
	return token, created.TokenID
}

// withCookie sends a request with the person's session cookie, and the CSRF
// token on a write, as the console does.
func withCookie(t *testing.T, server *httptest.Server, method, path, cookie, body string) answer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "__Host-zitadel_session", Value: cookie})
	req.Header.Set(api.CSRFHeader, api.CSRFToken(cookie))
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	got := answer{status: resp.StatusCode}
	_ = json.Unmarshal(raw, &got.body)
	return got
}

// callFrom sends a GET as the client from does through the edge, with header
// besides, and returns the answer's status and request ids.
func callFrom(t *testing.T, server *httptest.Server, from domain.EventClientMetadata, path, bearer string, header http.Header) (int, []string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+path, nil)
	require.NoError(t, err)
	maps.Copy(req.Header, header)
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("User-Agent", from.UserAgent)
	if from.IP != "" {
		req.Header.Set("X-Forwarded-For", from.IP)
	}
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Values("X-Request-Id")
}

// recordedRequest is the one request.api event server recorded on the
// project for the call userAgent made, once it is written.
func recordedRequest(t *testing.T, server *app, projectID, userAgent string) (domain.RequestAPIPayload, *domain.Event, domain.EventMetadata) {
	t.Helper()
	var recorded []*domain.Event
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		recorded = requestsOf(c, t.Context(), server, projectID, userAgent)
		assert.Len(c, recorded, 1, "the events of %s", userAgent)
	}, 30*time.Second, 50*time.Millisecond)
	var (
		payload  domain.RequestAPIPayload
		metadata domain.EventMetadata
	)
	require.NoError(t, json.Unmarshal(recorded[0].Payload, &payload))
	require.NoError(t, json.Unmarshal(recorded[0].Metadata, &metadata))
	return payload, recorded[0], metadata
}

// requestsOf are the request.api events server holds on the project of the
// calls userAgent made.
func requestsOf(t require.TestingT, ctx context.Context, server *app, projectID, userAgent string) []*domain.Event {
	opts := events.ListOptions(projectID, 100)
	opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldEventType), string(domain.EventTypeRequestAPI)))
	page, err := server.db.Statements().ListEvents(ctx, opts)
	require.NoError(t, err)
	var of []*domain.Event
	for _, ev := range page.Items {
		var metadata domain.EventMetadata
		require.NoError(t, json.Unmarshal(ev.Metadata, &metadata))
		if metadata.Client != nil && metadata.Client.UserAgent == userAgent {
			of = append(of, ev)
		}
	}
	return of
}

// unique is a project name no other create of the test uses.
func unique(prefix string) string {
	return prefix + " " + time.Now().Format("150405.000000000")
}

// callTool calls a tool of server's MCP endpoint as an MCP client holding
// bearer does.
func callTool(t *testing.T, server *httptest.Server, bearer, tool string, arguments map[string]any) *sdk.CallToolResult {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   server.URL + mcp.Path,
		HTTPClient: &http.Client{Transport: bearerTransport(bearer)},
	}, nil)
	require.NoError(t, err)
	defer session.Close()
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: tool, Arguments: arguments})
	require.NoError(t, err)
	return result
}

// bearerTransport sends its token with every request.
type bearerTransport string

func (token bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(r)
}

// ADR 103 §11: a project is created in a cell and held on the platform. An
// anonymous create stays in the cell the client reached, unclaimed, and is
// claimed later; a person's create goes to the residency they name, or their
// team's default, and the cell completes the claim on the platform at once.
func TestProjectsAreCreatedInACellAndClaimedOnThePlatform(t *testing.T) {
	ctx := t.Context()
	// claimsDown has the platform answer every claim a cell completes 502,
	// as an unreachable platform does.
	var claimsDown atomic.Bool
	platform, platformServer := startRoleWith(t, map[string]string{
		"NEXTGEN_ROLE":                           "platform",
		"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT":     "true",
		"NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED": "true",
	}, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if claimsDown.Load() && r.URL.Path == "/_cp/v1/claims/complete" {
				http.Error(w, "bad gateway", http.StatusBadGateway)
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	_, joinToken, err := service.NewCellService(platform.db, domain.PlatformProjectID).Create(ctx, "us1", "us", "https://us1.example.com")
	require.NoError(t, err)
	us1, us1Server := startRole(t, map[string]string{
		"NEXTGEN_ROLE":                           "cell",
		"NEXTGEN_CELL_ID":                        "us1",
		"NEXTGEN_CELL_PLATFORM_URL":              platformServer.URL,
		"NEXTGEN_CELL_JOIN_TOKEN":                joinToken,
		"NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED": "true",
	})
	ada := signUp(t, platform)
	// A redirected create is checked as answered: these two servers have no
	// router before them that would route the request it repeats.
	for _, server := range []*httptest.Server{platformServer, us1Server} {
		server.Client().CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	projectsOf := func(t *testing.T, server *app, name string) []*domain.Project {
		t.Helper()
		projects, err := server.db.Statements().ListProjects(ctx, &database.ListOptions[domain.ProjectField]{
			Filter: database.Equal(database.Col(domain.ProjectFieldName), name),
			Pagination: database.Page[domain.ProjectField]{
				OrderBy: database.OrderBy[domain.ProjectField]{
					Columns: []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldID)},
				},
			},
		})
		require.NoError(t, err)
		return projects.Items
	}

	create := func(t *testing.T, server *httptest.Server, bearer, query string) answer {
		t.Helper()
		return call(t, server, http.MethodPost, "/api/v1/projects"+query, bearer,
			`{"name":"`+unique("a project")+`","seed_defaults":false}`)
	}

	t.Run("the platform lists the residencies, its built-in cell the default", func(t *testing.T) {
		got := call(t, platformServer, http.MethodGet, "/api/v1/platform/residencies", "", "")
		require.Equal(t, http.StatusOK, got.status, got.body)
		assert.Equal(t, []any{
			map[string]any{"id": "eu1", "jurisdiction": "eu", "default": true},
			map[string]any{"id": "us1", "jurisdiction": "us", "default": false},
		}, got.body["residencies"])
	})

	t.Run("an anonymous create stays in the cell it reached, unclaimed, and is claimed later", func(t *testing.T) {
		got := create(t, us1Server, "", "")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		assert.Equal(t, false, got.body["claimed"])
		assert.Nil(t, got.body["team_id"])
		assertClaimDeadline(t, got)
		id, secret := got.body["id"].(string), got.body["project_secret"].(string)
		require.True(t, strings.HasPrefix(id, "proj_us1_"), id)

		init := call(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/claim/init", secret, `{}`)
		require.Equal(t, http.StatusCreated, init.status, init.body)
		// Before the claim the person has no grant on it, and us1 keeps the
		// platform's answer saying so.
		before := withCookie(t, us1Server, http.MethodGet, "/api/v1/projects/"+id, ada.cookie, "")
		require.Equal(t, http.StatusNotFound, before.status, before.body)
		completed := withCookie(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/claim/complete", ada.cookie,
			`{"challenge_id":"`+init.body["challenge_id"].(string)+`"}`)
		require.Equal(t, http.StatusOK, completed.status, completed.body)
		assert.Equal(t, ada.teamID, completed.body["team_id"])

		// The claim drops that answer: the project is theirs at once, not
		// once the answer is 10 s old.
		after := withCookie(t, us1Server, http.MethodGet, "/api/v1/projects/"+id, ada.cookie, "")
		require.Equal(t, http.StatusOK, after.status, after.body)

		// A claimed project's events are shown on its cell, which has no
		// grants and reads the claim from its registry.
		listed := withCookie(t, us1Server, http.MethodGet, "/api/v1/projects/"+id+"/events?event_type=project.created", ada.cookie, "")
		require.Equal(t, http.StatusOK, listed.status, listed.body)
		events, _ := listed.body["events"].([]any)
		assert.Len(t, events, 1, listed.body)

		held, err := platform.db.Statements().GetProjectRegistryEntry(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, ada.teamID, held.HoldingTeamID, "the platform holds it for the team")
		here, err := us1.db.Statements().GetProjectRegistryEntry(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, ada.teamID, here.HoldingTeamID, "the cell knows it is claimed")

		again := withCookie(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/claim/complete", ada.cookie,
			`{"challenge_id":"`+init.body["challenge_id"].(string)+`"}`)
		assert.Equal(t, http.StatusConflict, again.status, again.body)
	})

	t.Run("an anonymous create names no residency", func(t *testing.T) {
		got := create(t, us1Server, "", "?residency=us1")
		assert.Equal(t, http.StatusBadRequest, got.status, got.body)
		assert.Equal(t, domain.ErrProjectResidencyAnonymous().Code, got.body["code"])
	})

	t.Run("a person's create in the residency they name is claimed at once", func(t *testing.T) {
		token, _ := ada.pat(t, platform)
		got := create(t, us1Server, token, "?residency=us1")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		assert.Equal(t, true, got.body["claimed"])
		assert.Equal(t, ada.teamID, got.body["team_id"])
		assert.NotContains(t, got.body, "claim_deadline", "a claimed project has no deadline")
		id := got.body["id"].(string)
		require.True(t, strings.HasPrefix(id, "proj_us1_"), id)
		held, err := platform.db.Statements().GetProjectRegistryEntry(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, ada.teamID, held.HoldingTeamID)
	})

	t.Run("another cell's residency is misdirected, naming it; an unknown one is refused", func(t *testing.T) {
		token, _ := ada.pat(t, platform)
		got := create(t, us1Server, token, "?residency=eu1")
		assert.Equal(t, http.StatusMisdirectedRequest, got.status, got.body)
		assert.Equal(t, cell.ErrCodeMisdirected, got.body["code"])
		assert.Equal(t, map[string]any{"served_by": "cell", "cell_id": "eu1"}, got.misdirectedTo())

		got = create(t, platformServer, token, "?residency=us1")
		assert.Equal(t, http.StatusMisdirectedRequest, got.status, got.body)
		assert.Equal(t, map[string]any{"served_by": "cell", "cell_id": "us1"}, got.misdirectedTo())

		got = create(t, us1Server, token, "?residency=ap1")
		assert.Equal(t, http.StatusBadRequest, got.status, got.body)
		assert.Equal(t, domain.ErrProjectResidencyUnknown().Code, got.body["code"])
	})

	t.Run("a person's create without a residency goes to their team's default", func(t *testing.T) {
		token, _ := ada.pat(t, platform)
		name := unique("redirected")
		got := call(t, us1Server, http.MethodPost, "/api/v1/projects?trace=1", token, `{"name":"`+name+`","seed_defaults":false}`)
		assert.Equal(t, http.StatusTemporaryRedirect, got.status, got.body)
		assert.Equal(t, "/api/v1/projects?residency=eu1&trace=1", got.location,
			"a team that names none has the built-in cell")
		assert.Empty(t, projectsOf(t, us1, name), "nothing is created before the redirect")
		got = call(t, us1Server, http.MethodPost, got.location, token, `{"name":"`+name+`","seed_defaults":false}`)
		assert.Equal(t, http.StatusMisdirectedRequest, got.status, "the request it repeats is never redirected again")
		got = create(t, platformServer, token, "")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		assert.Equal(t, true, got.body["claimed"])
		assert.Equal(t, ada.teamID, got.body["team_id"])
		assert.True(t, strings.HasPrefix(got.body["id"].(string), "proj_eu1_"), got.body["id"])

		set := call(t, platformServer, http.MethodPatch, "/api/v1/platform/teams/"+ada.teamID, token, `{"default_residency":"ap1"}`)
		assert.Equal(t, http.StatusBadRequest, set.status, set.body)
		assert.Equal(t, domain.ErrProjectResidencyUnknown().Code, set.body["code"])
		set = call(t, platformServer, http.MethodPatch, "/api/v1/platform/teams/"+ada.teamID, token, `{"default_residency":"us1"}`)
		require.Equal(t, http.StatusOK, set.status, set.body)
		assert.Equal(t, "us1", set.body["default_residency"])

		// The cells cache the platform's answer about a credential for a
		// while; a new token is asked about afresh.
		token, _ = ada.pat(t, platform)
		got = create(t, platformServer, token, "")
		assert.Equal(t, http.StatusTemporaryRedirect, got.status, got.body)
		assert.Equal(t, "/api/v1/projects?residency=us1", got.location)
		got = create(t, us1Server, token, "")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		assert.Equal(t, true, got.body["claimed"])
		assert.True(t, strings.HasPrefix(got.body["id"].(string), "proj_us1_"), got.body["id"])

		// An MCP tool calls the API of the server it is on, where no redirect
		// can be followed: the answer says so, and what it says holds.
		name = unique("a tool's project")
		result := callTool(t, platformServer, token, "createProject", map[string]any{"body": map[string]any{"name": name}})
		assert.True(t, result.IsError)
		said, _ := result.StructuredContent.(map[string]any)
		assert.Equal(t, "us1", said["residency"], said)
		assert.Equal(t, "/api/v1/projects?residency=us1", said["location"], said)
		assert.Contains(t, said["message"], "Nothing was created", said)
		assert.Empty(t, projectsOf(t, platform, name))
		assert.Empty(t, projectsOf(t, us1, name))
		result = callTool(t, platformServer, token, "createProject", map[string]any{"body": map[string]any{"name": name}, "residency": "us1"})
		assert.True(t, result.IsError)
		said, _ = result.StructuredContent.(map[string]any)
		assert.Equal(t, json.Number("421"), said["status"], "naming the residency creates nothing here either: %v", said)
		assert.Empty(t, projectsOf(t, platform, name))

		set = call(t, platformServer, http.MethodPatch, "/api/v1/platform/teams/"+ada.teamID, token, `{"default_residency":null}`)
		require.Equal(t, http.StatusOK, set.status, set.body)
		assert.Nil(t, set.body["default_residency"])
	})

	t.Run("a create that names a team goes to that team's default, refused first when the team is", func(t *testing.T) {
		token, _ := ada.pat(t, platform)
		// The creator of a platform team is its first admin.
		made := withCookie(t, platformServer, http.MethodPost, "/api/v1/platform/teams", ada.cookie, `{"name":"`+unique("US Admins")+`"}`)
		require.Equal(t, http.StatusCreated, made.status, made.body)
		team := made.body["id"].(string)
		set := call(t, platformServer, http.MethodPatch, "/api/v1/platform/teams/"+team, token, `{"default_residency":"us1"}`)
		require.Equal(t, http.StatusOK, set.status, set.body)
		inTeam := func(server *httptest.Server, bearer, path, name, teamID string) answer {
			return call(t, server, http.MethodPost, path, bearer, `{"name":"`+name+`","seed_defaults":false,"team_id":"`+teamID+`"}`)
		}

		token, _ = ada.pat(t, platform)
		name := unique("for a team")
		got := inTeam(platformServer, token, "/api/v1/projects", name, team)
		require.Equal(t, http.StatusTemporaryRedirect, got.status, got.body)
		assert.Equal(t, "/api/v1/projects?residency=us1", got.location, "the team's default, not the personal team's eu1")
		assert.Empty(t, projectsOf(t, platform, name), "nothing is created before the redirect")

		got = inTeam(us1Server, token, got.location, name, team)
		require.Equal(t, http.StatusCreated, got.status, got.body)
		assert.Equal(t, team, got.body["team_id"])
		assert.True(t, strings.HasPrefix(got.body["id"].(string), "proj_us1_"), got.body["id"])

		// The MCP endpoint reads the team's default too.
		name = unique("a tool's team project")
		result := callTool(t, platformServer, token, "createProject", map[string]any{"body": map[string]any{"name": name, "team_id": team}})
		assert.True(t, result.IsError)
		said, _ := result.StructuredContent.(map[string]any)
		assert.Equal(t, "us1", said["residency"], said)
		assert.Empty(t, projectsOf(t, platform, name))

		// us1 is not the personal team's default, so a redirect would hide
		// the refusal.
		got = inTeam(us1Server, token, "/api/v1/projects", unique("refused"), "team_unknown")
		assert.Equal(t, http.StatusNotFound, got.status, got.body)
		assert.Equal(t, domain.ErrTeamNotFound().Code, got.body["code"])

		grace := signUp(t, platform)
		joined := withCookie(t, platformServer, http.MethodPost, "/api/v1/platform/teams/"+team+"/memberships", ada.cookie, `{"user_id":"`+grace.userID+`"}`)
		require.Equal(t, http.StatusCreated, joined.status, joined.body)
		role := withCookie(t, platformServer, http.MethodPut, "/api/v1/platform/teams/"+team+"/memberships/"+grace.userID+"/role", ada.cookie, `{"role":"viewer"}`)
		require.Equal(t, http.StatusOK, role.status, role.body)
		token, _ = grace.pat(t, platform)
		got = inTeam(platformServer, token, "/api/v1/projects", unique("refused"), team)
		assert.Equal(t, http.StatusForbidden, got.status, got.body)
		assert.Equal(t, domain.ErrTeamAdminRequired().Code, got.body["code"])
	})

	t.Run("a project's search is served by its cell at the project's path", func(t *testing.T) {
		token, _ := ada.pat(t, platform)
		got := create(t, us1Server, token, "?residency=us1")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		id := got.body["id"].(string)
		name := unique("searchable")
		team := call(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/teams", token, `{"name":"`+name+`"}`)
		require.Equal(t, http.StatusCreated, team.status, team.body)

		found := call(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/search", token,
			`{"query":"`+name+`","types":["team"]}`)
		require.Equal(t, http.StatusOK, found.status, found.body)
		assert.Equal(t, []any{id}, found.body["searched_project_ids"])
		results, _ := found.body["results"].([]any)
		require.Len(t, results, 1, found.body)
		assert.Equal(t, team.body["id"], results[0].(map[string]any)["id"])

		elsewhere := call(t, platformServer, http.MethodPost, "/api/v1/platform/search?project_id="+id, token,
			`{"query":"`+name+`","types":["team"]}`)
		assert.Equal(t, http.StatusMisdirectedRequest, elsewhere.status, elsewhere.body)
		assert.Equal(t, map[string]any{"served_by": "cell", "cell_id": "us1"}, elsewhere.misdirectedTo())
		elsewhere = call(t, platformServer, http.MethodPost, "/api/v1/projects/"+id+"/search", token,
			`{"query":"`+name+`","types":["team"]}`)
		assert.Equal(t, http.StatusMisdirectedRequest, elsewhere.status, elsewhere.body)
		assert.Equal(t, map[string]any{"served_by": "cell", "cell_id": "us1"}, elsewhere.misdirectedTo())
		// us1 serves no search that names its project in the query any more:
		// that path is the platform's.
		misplaced := call(t, us1Server, http.MethodPost, "/api/v1/platform/search?project_id="+id, token,
			`{"query":"`+name+`","types":["team"]}`)
		assert.Equal(t, http.StatusMisdirectedRequest, misplaced.status, misplaced.body)
	})

	t.Run("a project's secret manages its access through its cell", func(t *testing.T) {
		got := create(t, us1Server, "", "")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		id, secret := got.body["id"].(string), got.body["project_secret"].(string)
		members := "/api/v1/projects/" + id + "/members"

		// The platform cannot open the secret: it names the cell that can.
		elsewhere := call(t, platformServer, http.MethodGet, members, secret, "")
		assert.Equal(t, http.StatusMisdirectedRequest, elsewhere.status, elsewhere.body)
		assert.Equal(t, map[string]any{"served_by": "cell", "cell_id": "us1"}, elsewhere.misdirectedTo())

		// Unclaimed, nobody of the platform is a member yet.
		listed := call(t, us1Server, http.MethodGet, members, secret, "")
		require.Equal(t, http.StatusOK, listed.status, listed.body)

		init := call(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/claim/init", secret, `{}`)
		require.Equal(t, http.StatusCreated, init.status, init.body)
		completed := withCookie(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/claim/complete", ada.cookie,
			`{"challenge_id":"`+init.body["challenge_id"].(string)+`"}`)
		require.Equal(t, http.StatusOK, completed.status, completed.body)

		listed = call(t, us1Server, http.MethodGet, members, secret, "")
		require.Equal(t, http.StatusOK, listed.status, listed.body)
		assert.NotEmpty(t, listed.body["members"], listed.body)
		// The project's own cell records the call, where the project's events
		// are read, with the client's address; the platform records none.
		from := domain.EventClientMetadata{IP: "203.0.113.7", UserAgent: "client-of-us1"}
		status, requestIDs := callFrom(t, us1Server, from, members, secret, nil)
		require.Equal(t, http.StatusOK, status)
		payload, event, metadata := recordedRequest(t, us1, id, from.UserAgent)
		assert.Equal(t, "listProjectMembers", payload.OperationID)
		assert.Equal(t, "listProjectMembers", payload.RouteTemplate)
		assert.Equal(t, http.StatusOK, payload.Status)
		assert.Equal(t, from.IP, metadata.Client.IP)
		require.NotNil(t, event.RequestID)
		assert.Equal(t, []string{*event.RequestID}, requestIDs, "the answer names the request its event names")
		// A refusal of the platform's is recorded as it was answered.
		from.UserAgent = "client-of-us1-refused"
		status, _ = callFrom(t, us1Server, from, "/api/v1/projects/"+id+"/role_assignments/asgn_none", secret, nil)
		payload, _, _ = recordedRequest(t, us1, id, from.UserAgent)
		assert.Equal(t, status, payload.Status)
		assert.Equal(t, http.StatusNotFound, payload.Status)
		assert.Equal(t, "getRoleAssignment", payload.OperationID)
		for _, userAgent := range []string{"client-of-us1", "client-of-us1-refused"} {
			assert.Empty(t, requestsOf(t, ctx, platform, id, userAgent), userAgent)
		}

		assignments := call(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/role_assignments/query", secret, `{}`)
		require.Equal(t, http.StatusOK, assignments.status, assignments.body)

		invited := call(t, us1Server, http.MethodPost, "/api/v1/projects/"+id+"/invitations", secret,
			`{"type":"project_member","project_member":{"role":"viewer"}}`)
		require.Equal(t, http.StatusCreated, invited.status, invited.body)
		pending := call(t, us1Server, http.MethodGet, "/api/v1/projects/"+id+"/invitations", secret, "")
		require.Equal(t, http.StatusOK, pending.status, pending.body)

		// The secret's own project is listed by its cell, which holds it.
		queried := call(t, us1Server, http.MethodPost, "/api/v1/projects/query", secret, `{}`)
		require.Equal(t, http.StatusOK, queried.status, queried.body)
		projects, _ := queried.body["projects"].([]any)
		require.Len(t, projects, 1, queried.body)
		assert.Equal(t, id, projects[0].(map[string]any)["id"])

		// A secret of another project is refused on this one's access, and
		// a person's credential on it is the platform's.
		other := create(t, us1Server, "", "")
		require.Equal(t, http.StatusCreated, other.status, other.body)
		mismatch := call(t, us1Server, http.MethodGet, members, other.body["project_secret"].(string), "")
		assert.Equal(t, http.StatusForbidden, mismatch.status, mismatch.body)
		assert.Equal(t, "auth.project_mismatch", mismatch.body["code"])
		token, _ := ada.pat(t, platform)
		person := call(t, us1Server, http.MethodGet, members, token, "")
		assert.Equal(t, http.StatusMisdirectedRequest, person.status, person.body)
		assert.Equal(t, map[string]any{"served_by": "platform"}, person.misdirectedTo())

		// The platform takes a cell's word only signed by the cell, for the
		// project's own cell, and no client's address from one it refuses.
		word, err := json.Marshal(map[string]string{
			"credential_sha256": domain.HashSecret(secret), "project_id": id,
			"token_type": domain.TokenTypeProjectToken.String(), "client_address": "203.0.113.66",
		})
		require.NoError(t, err)
		for _, vouch := range []string{"e30", base64.RawURLEncoding.EncodeToString(word)} {
			forged := http.Header{cell.VouchHeader: {vouch}}
			status, _ := callFrom(t, platformServer, domain.EventClientMetadata{}, members, secret, forged)
			assert.Equal(t, http.StatusUnauthorized, status)
		}

		// The platform's own cell takes the same way, in memory, and shares
		// the platform's database: the call is recorded once.
		builtin := create(t, platformServer, "", "")
		require.Equal(t, http.StatusCreated, builtin.status, builtin.body)
		builtinID := builtin.body["id"].(string)
		require.True(t, strings.HasPrefix(builtinID, "proj_eu1_"), builtinID)
		from = domain.EventClientMetadata{IP: "203.0.113.8", UserAgent: "client-of-eu1"}
		status, requestIDs = callFrom(t, platformServer, from, "/api/v1/projects/"+builtinID+"/members", builtin.body["project_secret"].(string), nil)
		assert.Equal(t, http.StatusOK, status)
		payload, event, metadata = recordedRequest(t, platform, builtinID, from.UserAgent)
		assert.Equal(t, "listProjectMembers", payload.OperationID)
		assert.Equal(t, from.IP, metadata.Client.IP)
		require.NotNil(t, event.RequestID)
		assert.Equal(t, []string{*event.RequestID}, requestIDs)
		queried = call(t, platformServer, http.MethodPost, "/api/v1/projects/query", builtin.body["project_secret"].(string), `{}`)
		require.Equal(t, http.StatusOK, queried.status, queried.body)
		assert.Len(t, queried.body["projects"], 1, queried.body)
	})

	t.Run("a team's default residency that takes no new projects is refused, not moved", func(t *testing.T) {
		token, _ := ada.pat(t, platform)
		set := call(t, platformServer, http.MethodPatch, "/api/v1/platform/teams/"+ada.teamID, token, `{"default_residency":"us1"}`)
		require.Equal(t, http.StatusOK, set.status, set.body)
		drained, err := platform.db.Statements().SetCellState(ctx, "us1", cell.CellActive, cell.CellDraining, time.Now())
		require.NoError(t, err)
		require.True(t, drained)
		defer func() {
			_, err := platform.db.Statements().SetCellState(ctx, "us1", cell.CellDraining, cell.CellActive, time.Now())
			require.NoError(t, err)
			token, _ := ada.pat(t, platform)
			set := call(t, platformServer, http.MethodPatch, "/api/v1/platform/teams/"+ada.teamID, token, `{"default_residency":null}`)
			require.Equal(t, http.StatusOK, set.status, set.body)
		}()

		token, _ = ada.pat(t, platform)
		got := create(t, us1Server, token, "")
		assert.Equal(t, http.StatusBadRequest, got.status, got.body)
		assert.Equal(t, domain.ErrProjectResidencyUnknown().Code, got.body["code"])
		assert.Contains(t, got.body["message"], "us1, takes no new projects")
		got = create(t, us1Server, token, "?residency=us1")
		assert.Equal(t, http.StatusBadRequest, got.status, got.body)
		got = create(t, platformServer, token, "?residency=eu1")
		assert.Equal(t, http.StatusCreated, got.status, got.body, "a named active residency still creates")
	})

	t.Run("a credential the platform refuses drops the project", func(t *testing.T) {
		token, tokenID := ada.pat(t, platform)
		// us1 asks about the token, and keeps the answer for a while.
		got := create(t, us1Server, token, "?residency=us1")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		require.NoError(t, service.NewPersonalAccessTokenService(platform.db, domain.PlatformProjectID, api.PersonScopes).
			Revoke(ctx, domain.PlatformProjectID, ada.userID, tokenID))

		name := unique("refused")
		got = call(t, us1Server, http.MethodPost, "/api/v1/projects?residency=us1", token, `{"name":"`+name+`","seed_defaults":false}`)
		assert.Equal(t, http.StatusUnauthorized, got.status, got.body)
		assert.Empty(t, projectsOf(t, us1, name), "the project was not kept")
	})

	// notClaimedThere is the person's project the platform could not be
	// reached for: the window covers it as it covers an anonymous one.
	var notClaimedThere string
	t.Run("a platform that cannot be reached leaves the project unclaimed, and kept", func(t *testing.T) {
		token, _ := ada.pat(t, platform)
		got := create(t, us1Server, token, "?residency=us1")
		require.Equal(t, http.StatusCreated, got.status, got.body)

		claimsDown.Store(true)
		defer claimsDown.Store(false)
		got = create(t, us1Server, token, "?residency=us1")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		assert.Equal(t, false, got.body["claimed"])
		assert.Nil(t, got.body["team_id"])
		assertClaimDeadline(t, got)
		id, secret := got.body["id"].(string), got.body["project_secret"].(string)
		notClaimedThere = id
		kept := call(t, us1Server, http.MethodGet, "/api/v1/projects/"+id, secret, "")
		assert.Equal(t, http.StatusOK, kept.status, kept.body)
		_, err := platform.db.Statements().GetProjectRegistryEntry(ctx, id)
		var notFound *database.NoRowFoundError
		assert.ErrorAs(t, err, &notFound, "the platform holds it for nobody")
	})

	t.Run("the cell deletes the projects nobody claimed once the window closed, and the platform drops them", func(t *testing.T) {
		// Nobody claims this one.
		got := create(t, us1Server, "", "")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		unclaimed := got.body["id"].(string)
		// The platform holds this one for ada, but the cell did not learn
		// of it (it failed after the platform's step): the cell's job
		// deletes it, and the platform has to drop it too.
		got = create(t, us1Server, "", "")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		heldThere := got.body["id"].(string)
		init := call(t, us1Server, http.MethodPost, "/api/v1/projects/"+heldThere+"/claim/init", got.body["project_secret"].(string), `{}`)
		require.Equal(t, http.StatusCreated, init.status, init.body)
		completed := withCookie(t, us1Server, http.MethodPost, "/api/v1/projects/"+heldThere+"/claim/complete", ada.cookie,
			`{"challenge_id":"`+init.body["challenge_id"].(string)+`"}`)
		require.Equal(t, http.StatusOK, completed.status, completed.body)
		entry, err := us1.db.Statements().GetProjectRegistryEntry(ctx, heldThere)
		require.NoError(t, err)
		entry.HoldingTeamID, entry.ClaimedAt = "", nil
		require.NoError(t, us1.db.Statements().PutProjectRegistryEntry(ctx, entry))
		// And this one is claimed, and stays.
		token, _ := ada.pat(t, platform)
		got = create(t, us1Server, token, "?residency=us1")
		require.Equal(t, http.StatusCreated, got.status, got.body)
		claimed := got.body["id"].(string)

		sync := service.CellOutbox{PlatformProjectID: domain.PlatformProjectID}
		at := func(d time.Duration) func() time.Time { return func() time.Time { return time.Now().Add(d) } }
		report, err := service.NewUnclaimedDeletionWithClock(us1.db, sync, "us1", service.UnclaimedDeletionConfig{}, at(13*24*time.Hour)).Perform(ctx)
		require.NoError(t, err)
		assert.Empty(t, report.Deleted, "nothing goes before the window closes")

		report, err = service.NewUnclaimedDeletionWithClock(us1.db, sync, "us1", service.UnclaimedDeletionConfig{}, at(15*24*time.Hour)).Perform(ctx)
		require.NoError(t, err)
		var deleted []string
		for _, project := range report.Deleted {
			deleted = append(deleted, project.ProjectID)
		}
		assert.Contains(t, deleted, unclaimed)
		assert.Contains(t, deleted, heldThere)
		assert.Contains(t, deleted, notClaimedThere, "a person's create the platform did not claim goes too")
		assert.NotContains(t, deleted, claimed)
		_, err = us1.db.Statements().GetProjectByID(ctx, unclaimed)
		var notFound *database.NoRowFoundError
		assert.ErrorAs(t, err, &notFound, "the cell deleted it")
		_, err = us1.db.Statements().GetProjectByID(ctx, claimed)
		assert.NoError(t, err, "a claimed project stays")

		// The cell's outbox tells the platform, which drops the project.
		require.Eventually(t, func() bool {
			_, err := us1.jobs.RunDueOnce(ctx, 10)
			require.NoError(t, err)
			_, err = platform.db.Statements().GetProjectRegistryEntry(ctx, heldThere)
			return errors.As(err, &notFound)
		}, 20*time.Second, 200*time.Millisecond, "the platform dropped the registry entry")
		_, err = platform.db.Statements().GetProjectByID(ctx, heldThere)
		assert.ErrorAs(t, err, &notFound, "and its placeholder")
		listed := withCookie(t, platformServer, http.MethodGet, "/api/v1/platform/users/me/projects", ada.cookie, "")
		require.Equal(t, http.StatusOK, listed.status, listed.body)
		assert.NotContains(t, fmt.Sprint(listed.body), heldThere, "ada's projects no longer list it")
		assert.Contains(t, fmt.Sprint(listed.body), claimed)
	})
}

// assertClaimDeadline checks that a create answered claim_deadline 14 days
// after created_at.
func assertClaimDeadline(t *testing.T, got answer) {
	t.Helper()
	created, err := time.Parse(time.RFC3339Nano, got.body["created_at"].(string))
	require.NoError(t, err)
	deadline, ok := got.body["claim_deadline"].(string)
	require.True(t, ok, "an unclaimed project answers its claim_deadline: %v", got.body)
	at, err := time.Parse(time.RFC3339Nano, deadline)
	require.NoError(t, err)
	assert.Equal(t, created.Add(domain.ClaimWindow), at)
}

// ADR 103 §11: a cell the platform drains takes no new project, not even an
// anonymous one, which names no residency and brings no credential: the
// cell asks the platform about itself.
func TestADrainingCellTakesNoAnonymousProject(t *testing.T) {
	ctx := t.Context()
	platform, platformServer := startRole(t, map[string]string{
		"NEXTGEN_ROLE":                       "platform",
		"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT": "true",
	})
	_, joinToken, err := service.NewCellService(platform.db, domain.PlatformProjectID).Create(ctx, "us1", "us", "https://us1.example.com")
	require.NoError(t, err)
	_, us1Server := startRole(t, map[string]string{
		"NEXTGEN_ROLE":              "cell",
		"NEXTGEN_CELL_ID":           "us1",
		"NEXTGEN_CELL_PLATFORM_URL": platformServer.URL,
		"NEXTGEN_CELL_JOIN_TOKEN":   joinToken,
	})
	// The cell asks about itself at its first anonymous create, so it is
	// drained before that one: it keeps the answer for 10 s.
	drained, err := platform.db.Statements().SetCellState(ctx, "us1", cell.CellActive, cell.CellDraining, time.Now())
	require.NoError(t, err)
	require.True(t, drained)

	got := call(t, us1Server, http.MethodPost, "/api/v1/projects", "", `{"name":"`+unique("a project")+`","seed_defaults":false}`)
	require.Equal(t, http.StatusBadRequest, got.status, got.body)
	assert.Equal(t, "proj.residency_unknown", got.body["code"])
	assert.Contains(t, got.body["message"], "us1, takes no new projects")
	assert.Contains(t, got.body["message"], "eu1")

	// The platform's own cell, active, still takes them.
	got = call(t, platformServer, http.MethodPost, "/api/v1/projects", "", `{"name":"`+unique("a project")+`","seed_defaults":false}`)
	require.Equal(t, http.StatusCreated, got.status, got.body)
}
