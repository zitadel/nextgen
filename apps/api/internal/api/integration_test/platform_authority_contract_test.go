//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// contractPerson is a person of the platform project with one way of
// reaching the customer project, and what a check on it answers.
type contractPerson struct {
	name   string
	userID string
	cookie *http.Cookie
	pat    string
	// want is the decision and the grant set's path for each project
	// relation, without a target.
	want map[string]contractWant
	// writes is set for a person who may create a team on the project: the
	// path the event of that write records when the platform answered.
	writes domain.AuthzGrantPath
}

type contractWant struct {
	decision resolver.Decision
	path     resolver.Path
}

// TestPlatformAuthorityContract is the contract ADR 104 §3 sets between the
// two ways a server answers for a person of the platform project: reading
// the platform's rows itself, and asking a PlatformAuthority for the
// person's grant set on the project, here over HTTP (/_cp/v1/authorize) as a
// cell asks. On a fixture with every path a grant reaches a project by, both
// give the same decisions, footholds (403 against 404) and lists, in the
// resolver and on the API, and the events of a write record the path the
// platform named.
func TestPlatformAuthorityContract(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	stmts := harness.EnsureServiceDB(t).Statements()
	platform := harness.EnsurePlatformProject(t)
	customer, err := harness.EnsureProjectService(t).Create(ctx, helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	other, err := harness.EnsureProjectService(t).Create(ctx, helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	customerUser, customerTeam := harness.CreateUserOwnedByTeam(t, customer.ID)

	assign := func(a *domain.AuthzAssignment) {
		t.Helper()
		require.NoError(t, stmts.CreateAuthzAssignment(ctx, a))
	}
	projectGrant := func(principalType domain.AuthzPrincipalType, principalID, relation string, scope domain.AuthzAssignmentScope) *domain.AuthzAssignment {
		a := &domain.AuthzAssignment{
			ProjectID: customer.ID, CatalogID: domain.SystemCatalogID,
			PrincipalType: principalType, PrincipalID: principalID,
			ObjectType: "project", Relation: relation,
		}
		a.ApplyScope(scope)
		return a
	}
	platformAdmin := func(userID, relation string) {
		t.Helper()
		row := domain.NewPlatformAdminAssignment(platform.ID, userID)
		row.Relation = relation
		assign(row)
		t.Cleanup(func() { _ = stmts.RevokeAuthzAssignment(context.Background(), platform.ID, row.ID) })
	}
	allow := func(path resolver.Path) contractWant { return contractWant{resolver.DecisionAllow, path} }
	forbidden := contractWant{resolver.DecisionForbidden, resolver.PathNone}
	notFound := contractWant{resolver.DecisionNotFound, resolver.PathNone}

	var people []*contractPerson
	person := func(name string, want map[string]contractWant, writes domain.AuthzGrantPath) *contractPerson {
		t.Helper()
		userID, cookie := platformSessionUser(t)
		p := &contractPerson{name: name, userID: userID, cookie: cookie, want: want, writes: writes}
		people = append(people, p)
		return p
	}

	directAdmin := person("direct admin", map[string]contractWant{
		"admin": allow(resolver.PathDirect), "editor": allow(resolver.PathDirect), "viewer": allow(resolver.PathDirect),
	}, domain.AuthzGrantPathDirect)
	assign(projectGrant(domain.AuthzPrincipalTypeUser, directAdmin.userID, domain.ProjectRoleAdmin, domain.NewProjectAssignmentScope()))

	directViewer := person("direct viewer", map[string]contractWant{
		"admin": forbidden, "editor": forbidden, "viewer": allow(resolver.PathDirect),
	}, "")
	assign(projectGrant(domain.AuthzPrincipalTypeUser, directViewer.userID, domain.ProjectRoleViewer, domain.NewProjectAssignmentScope()))

	// A role a team of the person holds on the project: the person's own
	// personal team, of which they are admin, is named.
	teamEditor := person("team editor", map[string]contractWant{
		"admin": forbidden, "editor": allow(resolver.PathTeam), "viewer": allow(resolver.PathTeam),
	}, domain.AuthzGrantPathTeam)
	teamEditorTeam, err := stmts.GetPersonalTeamMembership(ctx, platform.ID, teamEditor.userID)
	require.NoError(t, err)
	assign(projectGrant(domain.AuthzPrincipalTypeTeam, teamEditorTeam.TeamID, domain.ProjectRoleEditor, domain.NewProjectAssignmentScope()))

	// The team holding the project: its admin administers the project, a
	// member with no role on the team only knows the project is there.
	owner := person("owning team admin", map[string]contractWant{
		"admin": allow(resolver.PathOwningTeam), "editor": allow(resolver.PathOwningTeam), "viewer": allow(resolver.PathOwningTeam),
	}, domain.AuthzGrantPathOwningTeam)
	ownerTeam, err := stmts.GetPersonalTeamMembership(ctx, platform.ID, owner.userID)
	require.NoError(t, err)
	harness.SeedOwningTeam(t, customer.ID, ownerTeam.TeamID)
	holder := person("owning team member without a role", map[string]contractWant{
		"admin": forbidden, "editor": forbidden, "viewer": forbidden,
	}, "")
	require.NoError(t, stmts.CreateTeamMembership(ctx, &domain.TeamMembership{
		ProjectID: platform.ID, TeamID: ownerTeam.TeamID, UserID: holder.userID, Status: domain.MembershipStatusActive,
	}))

	operator := person("platform admin", map[string]contractWant{
		"admin": allow(resolver.PathPlatformAdmin), "editor": allow(resolver.PathPlatformAdmin), "viewer": allow(resolver.PathPlatformAdmin),
	}, domain.AuthzGrantPathPlatformAdmin)
	platformAdmin(operator.userID, domain.ProjectRoleAdmin)

	platformViewer := person("platform viewer", map[string]contractWant{
		"admin": notFound, "editor": notFound, "viewer": allow(resolver.PathPlatformAdmin),
	}, "")
	platformAdmin(platformViewer.userID, domain.ProjectRoleViewer)

	// A grant on the project wins over the platform admin path (ADR 075 §3).
	both := person("platform viewer and direct admin", map[string]contractWant{
		"admin": allow(resolver.PathDirect), "editor": allow(resolver.PathDirect), "viewer": allow(resolver.PathDirect),
	}, domain.AuthzGrantPathDirect)
	platformAdmin(both.userID, domain.ProjectRoleViewer)
	assign(projectGrant(domain.AuthzPrincipalTypeUser, both.userID, domain.ProjectRoleAdmin, domain.NewProjectAssignmentScope()))

	lapsed := person("expired grant", map[string]contractWant{
		"admin": notFound, "editor": notFound, "viewer": notFound,
	}, "")
	expired := projectGrant(domain.AuthzPrincipalTypeUser, lapsed.userID, domain.ProjectRoleAdmin, domain.NewProjectAssignmentScope())
	past := time.Now().Add(-time.Hour)
	expired.ExpiresAt = &past
	assign(expired)

	// A role on one team of the project only: no project-wide role, but the
	// team's users are the person's to read.
	scoped := person("team-scoped viewer", map[string]contractWant{
		"admin": forbidden, "editor": forbidden, "viewer": forbidden,
	}, "")
	assign(projectGrant(domain.AuthzPrincipalTypeUser, scoped.userID, domain.ProjectRoleViewer, domain.NewTeamAssignmentScope(customerTeam)))

	nobody := person("no role", map[string]contractWant{
		"admin": notFound, "editor": notFound, "viewer": notFound,
	}, "")
	_ = nobody

	scopes := []string{"project.read", "user.read", "team.read", "team.write", "role_assignment.read", "events.read"}
	for _, p := range people {
		p.pat = createPAT(t, p.cookie, scopes...).Token
	}

	// Deactivated after its credentials were made: it holds nothing.
	inactive := person("deactivated", map[string]contractWant{
		"admin": notFound, "editor": notFound, "viewer": notFound,
	}, "")
	assign(projectGrant(domain.AuthzPrincipalTypeUser, inactive.userID, domain.ProjectRoleAdmin, domain.NewProjectAssignmentScope()))
	inactive.pat = createPAT(t, inactive.cookie, scopes...).Token
	require.NoError(t, stmts.DeactivateUser(ctx, platform.ID, inactive.userID))

	// The platform as a cell asks it: over HTTP, answering from this
	// database.
	authorityServer := httptest.NewServer(cphttp.Handler(internalapi.NewLocalPlatformAuthority(
		harness.NewSecurityHandler(t, helpers.PlatformAuthorityLegacy), harness.EnsureServiceDB(t))))
	t.Cleanup(authorityServer.Close)
	// And as a cell asks it: signed, through Verified, as a joined cell,
	// with the cell's cache.
	authorities := map[string]cell.PlatformAuthority{
		helpers.PlatformAuthorityHTTP:   cphttp.NewClient(authorityServer.URL, authorityServer.Client()),
		helpers.PlatformAuthoritySigned: harness.NewSignedPlatform(t).Client(cphttp.WithCache()),
	}

	t.Run("the resolver answers the same from the grant set", func(t *testing.T) {
		for _, p := range people {
			for mode, authority := range authorities {
				t.Run(p.name+" "+mode, func(t *testing.T) {
					answer, err := authority.Authorize(t.Context(), cell.AuthorizeRequest{
						Credential: p.cookie.Value, ProjectID: customer.ID, Endpoint: cell.EndpointAPI,
					})
					require.NoError(t, err)
					assert.Equal(t, p.userID, answer.Principal.UserID)
					assert.Equal(t, platform.ID, answer.Principal.HomeProjectID)
					// The platform still knows who a deactivated person is: it
					// answers that they hold nothing.
					assert.Equal(t, p != inactive, answer.Principal.Active)
					grants := internalapi.GrantSetOf(customer.ID, answer)

					rows := resolver.Request{
						PrincipalType:     domain.AuthzPrincipalTypeUser,
						PrincipalID:       p.userID,
						ProjectID:         customer.ID,
						ObjectType:        "project",
						HomeProjectID:     platform.ID,
						PlatformProjectID: platform.ID,
					}
					withGrants := rows
					withGrants.Grants = grants

					type target struct {
						name                   string
						resourceID, resourceTo string
					}
					for _, tg := range []target{
						{name: "the project"},
						{name: "a user of the team", resourceID: customerUser, resourceTo: customerTeam},
						{name: "the team", resourceID: customerTeam, resourceTo: customerTeam},
						{name: "an unknown user", resourceID: unknownLike(customerUser)},
					} {
						for _, relation := range []string{"admin", "editor", "viewer"} {
							a, b := rows, withGrants
							a.Relation, b.Relation = relation, relation
							a.ResourceID, b.ResourceID = tg.resourceID, tg.resourceID
							a.ResourceTeamID, b.ResourceTeamID = tg.resourceTo, tg.resourceTo
							wantDecision, wantPath, err := resolver.New().CheckPath(t.Context(), stmts, a)
							require.NoError(t, err)
							gotDecision, gotPath, err := resolver.New().CheckPath(t.Context(), stmts, b)
							require.NoError(t, err)
							assert.Equal(t, wantDecision, gotDecision, "%s on %s", relation, tg.name)
							assert.Equal(t, wantPath == resolver.PathPlatformAdmin, gotPath == resolver.PathPlatformAdmin, "%s on %s: rows %s, grant set %s", relation, tg.name, wantPath, gotPath)
							if tg.resourceID == "" {
								assert.Equal(t, p.want[relation], contractWant{gotDecision, gotPath}, "%s: %s, %s", relation, gotDecision, gotPath)
							}
						}
					}

					for _, kind := range []domain.ResourceKind{domain.ResourceKindUser, domain.ResourceKindTeam} {
						a, b := resolver.ListRequest{Request: rows, ResourceKind: kind}, resolver.ListRequest{Request: withGrants, ResourceKind: kind}
						a.Relation, b.Relation = "viewer", "viewer"
						want, err := resolver.New().ListObjects(t.Context(), stmts, a)
						require.NoError(t, err)
						got, err := resolver.New().ListObjects(t.Context(), stmts, b)
						require.NoError(t, err)
						assert.ElementsMatch(t, want, got, "list of %s", kind)
					}

					a, b := rows, withGrants
					a.Relation, b.Relation = "viewer", "viewer"
					wantDecisions, wantPaths, err := resolver.New().CheckProjects(t.Context(), stmts, a, []string{other.ID, customer.ID})
					require.NoError(t, err)
					gotDecisions, gotPaths, err := resolver.New().CheckProjects(t.Context(), stmts, b, []string{other.ID, customer.ID})
					require.NoError(t, err)
					assert.Equal(t, wantDecisions, gotDecisions)
					for i := range wantPaths {
						assert.Equal(t, wantPaths[i] == resolver.PathPlatformAdmin, gotPaths[i] == resolver.PathPlatformAdmin)
					}
				})
			}
		}
	})

	servers := map[string]*httptest.Server{
		helpers.PlatformAuthorityLegacy: harness.NewTestServerWith(t, harness.NewSecurityHandler(t, helpers.PlatformAuthorityLegacy)),
		helpers.PlatformAuthorityLocal:  harness.NewTestServerWith(t, harness.NewSecurityHandler(t, helpers.PlatformAuthorityLocal)),
		helpers.PlatformAuthorityHTTP:   harness.NewTestServerWith(t, harness.NewSecurityHandler(t, helpers.PlatformAuthorityHTTP)),
		helpers.PlatformAuthoritySigned: harness.NewTestServerWith(t, harness.NewSecurityHandler(t, helpers.PlatformAuthoritySigned)),
	}
	modes := []string{helpers.PlatformAuthorityLegacy, helpers.PlatformAuthorityLocal, helpers.PlatformAuthorityHTTP, helpers.PlatformAuthoritySigned}

	t.Run("the API answers the same", func(t *testing.T) {
		project := "/projects/" + customer.ID
		requests := []struct{ method, path, body string }{
			{http.MethodGet, project, ""},
			{http.MethodPost, project + "/users/query", `{}`},
			{http.MethodPost, project + "/teams/query", `{}`},
			{http.MethodPost, project + "/role_assignments/query", `{}`},
			{http.MethodGet, project + "/users/" + customerUser, ""},
			{http.MethodGet, project + "/users/" + unknownLike(customerUser), ""},
			{http.MethodGet, project + "/teams/" + customerTeam, ""},
			{http.MethodGet, project + "/members", ""},
			{http.MethodGet, project + "/events", ""},
			// Writes to what is not there: the gate answers, nothing changes.
			{http.MethodDelete, project + "/teams/" + unknownLike(customerTeam), ""},
			{http.MethodDelete, project + "/role_assignments/" + unknownLike(customerTeam), ""},
		}
		for _, p := range people {
			t.Run(p.name, func(t *testing.T) {
				for _, credential := range []string{"session", "pat"} {
					for _, r := range requests {
						var answers [4]contractAnswer
						for i, mode := range modes {
							answers[i] = contractCall(t, servers[mode], p, credential, r.method, r.path, r.body)
						}
						for i := 1; i < len(modes); i++ {
							assert.Equal(t, answers[0], answers[i], "%s %s with a %s, %s against %s", r.method, r.path, credential, modes[i], modes[0])
						}
					}
				}
			})
		}
	})

	t.Run("a write records the path the platform named", func(t *testing.T) {
		for _, p := range people {
			if p.writes == "" {
				continue
			}
			t.Run(p.name, func(t *testing.T) {
				for _, mode := range modes {
					got := contractCall(t, servers[mode], p, "session", http.MethodPost, "/projects/"+customer.ID+"/teams", `{"name":"`+helpers.TeamName()+`"}`)
					require.Equal(t, http.StatusCreated, got.status, "%s: %s", mode, got.body)
					var created struct {
						ID string `json:"id"`
					}
					require.NoError(t, json.Unmarshal([]byte(got.body), &created))

					opts := events.ListOptions(customer.ID, 100)
					opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldEntityID), created.ID))
					page, err := stmts.ListEvents(t.Context(), opts)
					require.NoError(t, err)
					require.NotEmpty(t, page.Items, mode)
					for _, ev := range page.Items {
						var meta domain.EventMetadata
						require.NoError(t, json.Unmarshal(ev.Metadata, &meta))
						want := p.writes
						if mode == helpers.PlatformAuthorityLegacy && want != domain.AuthzGrantPathPlatformAdmin {
							// Reading the rows itself, a server records the
							// platform admin path only (ADR 075 §3).
							assert.Nil(t, meta.Authorization, "%s: %s", mode, ev.EventType)
							continue
						}
						require.NotNil(t, meta.Authorization, "%s: %s", mode, ev.EventType)
						assert.Equal(t, string(want), meta.Authorization.Path, "%s: %s", mode, ev.EventType)
						assert.Equal(t, platform.ID, meta.Authorization.ActorHomeProjectID, mode)
					}
				}
			})
		}
	})
}

type contractAnswer struct {
	status int
	body   string
}

// contractCall sends one request to server as p, with its session cookie
// (and the CSRF token on writes, as the Console sends it) or its PAT.
func contractCall(t *testing.T, server *httptest.Server, p *contractPerson, credential, method, path, body string) contractAnswer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, server.URL+client.PathPrefix+path, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	switch credential {
	case "session":
		req.AddCookie(p.cookie)
		if method != http.MethodGet {
			req.Header.Set(internalapi.CSRFHeader, internalapi.CSRFToken(p.cookie.Value))
		}
	case "pat":
		req.Header.Set("Authorization", "Bearer "+p.pat)
	}
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	// The same document, whatever order a payload's map wrote its keys in.
	var document any
	if json.Unmarshal(raw, &document) == nil {
		raw, err = json.Marshal(document)
		require.NoError(t, err)
	}
	return contractAnswer{status: resp.StatusCode, body: string(raw)}
}
