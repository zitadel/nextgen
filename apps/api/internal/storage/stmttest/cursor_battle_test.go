//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
	"github.com/zitadel/nextgen/internal/storage/idpconnection"
	"github.com/zitadel/nextgen/internal/storage/invitation"
	"github.com/zitadel/nextgen/internal/storage/oauthsettings"
	"github.com/zitadel/nextgen/internal/storage/policystore"
	"github.com/zitadel/nextgen/internal/storage/release"
)

func sampleFlowDefinition(projectID, id, name string) *domain.FlowDefinition {
	pivotAction := domain.Pivot
	return &domain.FlowDefinition{
		ProjectID:     projectID,
		RevisionID:    id,
		Name:          name,
		SchemaVersion: "1.0.0",
		UserSchema:    "https://example.com/schemas/human-user.json",
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin: "identifier",
		},
		Audience: domain.FlowDefinitionAudience{AppIDs: []string{"app-1"}},
		Steps: []domain.FlowDefinitionStep{{
			Name:   "identifier",
			Fields: []domain.Field{"email"},
			Actions: []domain.FlowStepAction{
				{Name: "submit", Kind: domain.FlowActionKindSubmit, TextKey: "identifier.submit", Primary: true},
			},
			Transitions: map[string]domain.FlowStepTransition{
				"submit":   {Target: "done"},
				"register": {Action: &pivotAction, Target: "register-flow"},
			},
		}},
	}
}

func newTestEncryptionKey(id, projectID string) *domain.EncryptionKey {
	return &domain.EncryptionKey{
		ID:        id,
		ProjectID: projectID,
		Key:       "encrypted-fixture-key",
		Algorithm: jose.A256GCM,
		State:     domain.KeyStateNotActiveYet,
		Purpose:   domain.EncryptionKeyPurposeKEK,
	}
}

// TestCursorBattle_DrainAllListIncarnations covers B1–B3 for every List* path:
// ASC drain, DESC drain, and NextCursor emission via drainIncarnation.
func TestCursorBattle_DrainAllListIncarnations(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("projects", func(t *testing.T) { battleProjects(t, d) })
		t.Run("projects_name", func(t *testing.T) { battleProjectsByName(t, d) })
		t.Run("projects_created_at", func(t *testing.T) { battleProjectsByCreation(t, d) })
		t.Run("teams", func(t *testing.T) { battleTeams(t, d) })
		t.Run("grants", func(t *testing.T) { battleGrants(t, d) })
		t.Run("grants_expires_at", func(t *testing.T) { battleGrantsExpiresAt(t, d) })
		t.Run("authorized_projects", func(t *testing.T) { battleAuthorizedProjects(t, d) })
		t.Run("authorized_projects_created_at", func(t *testing.T) { battleAuthorizedProjectsByCreation(t, d) })
		t.Run("project_members", func(t *testing.T) { battleProjectMembers(t, d) })
		t.Run("authorized_projects_name", func(t *testing.T) { battleAuthorizedProjectsByName(t, d) })
		t.Run("users", func(t *testing.T) { battleUsers(t, d) })
		t.Run("tokens", func(t *testing.T) { battleTokens(t, d) })
		t.Run("sessions", func(t *testing.T) { battleSessions(t, d) })
		t.Run("brandings", func(t *testing.T) { battleBrandings(t, d) })
		t.Run("oauth_settings", func(t *testing.T) { battleOAuthSettings(t, d) })
		t.Run("releases", func(t *testing.T) { battleReleases(t, d) })
		t.Run("invitations", func(t *testing.T) { battleInvitations(t, d) })
		t.Run("deployments", func(t *testing.T) { battleDeployments(t, d) })
		t.Run("deployments_origin", func(t *testing.T) { battleDeploymentsOfOrigin(t, d) })
		t.Run("deployments_live", func(t *testing.T) { battleLiveDeployments(t, d) })
		t.Run("previews", func(t *testing.T) { battlePreviews(t, d) })
		t.Run("idp_connections", func(t *testing.T) { battleIDPConnections(t, d) })
		t.Run("idp_connection_revisions", func(t *testing.T) { battleIDPConnectionRevisions(t, d) })
		t.Run("idp_identity_links", func(t *testing.T) { battleIDPIdentityLinks(t, d) })
		t.Run("applications", func(t *testing.T) { battleApplications(t, d) })
		t.Run("flow_definitions", func(t *testing.T) { battleFlowDefinitions(t, d) })
		t.Run("json_schemas", func(t *testing.T) { battleJSONSchemas(t, d) })
		t.Run("json_schemas_latest", func(t *testing.T) { battleJSONSchemasLatest(t, d) })
		t.Run("flow_definitions_latest", func(t *testing.T) { battleFlowDefinitionsLatest(t, d) })
		t.Run("encryption_keys", func(t *testing.T) { battleEncryptionKeys(t, d) })
		t.Run("team_memberships", func(t *testing.T) { battleTeamMemberships(t, d) })
		t.Run("user_teams", func(t *testing.T) { battleUserTeams(t, d) })
		t.Run("user_passwords", func(t *testing.T) { battleUserPasswords(t, d) })
		t.Run("user_totps", func(t *testing.T) { battleUserTOTPs(t, d) })
		t.Run("user_passkeys", func(t *testing.T) { battleUserPasskeys(t, d) })
		t.Run("user_recovery_codes", func(t *testing.T) { battleUserRecoveryCodes(t, d) })
		t.Run("origins", func(t *testing.T) { battleOrigins(t, d) })
		t.Run("policies", func(t *testing.T) { battlePolicies(t, d) })
		t.Run("policy_revisions", func(t *testing.T) { battlePolicyRevisions(t, d) })
		t.Run("events_by_values", func(t *testing.T) { battleEventsByValues(t, d) })
	})
}

// battleEventsByValues pages ListEventsByValues over two categories whose
// events interleave, with a third category between them that the list leaves
// out, so every page boundary falls between arms: a row dropped or repeated on
// resume fails. Page sizes 1 and 2 resume after every row and every other.
// Past events.MaxValuesPerStatement the values run as several statements; the
// batched incarnation pads the list with unknown values to drain that path.
func battleEventsByValues(t *testing.T, d dialect) {
	t.Helper()
	projectID, _ := uniqueEventIDs(t)
	ensureEventProject(t, d.stmts, projectID)

	cycle := []domain.EventCategory{domain.EventCategoryAuth, domain.EventCategoryEntity, domain.EventCategoryAdmin}
	var inserted []*domain.Event
	for i := range 9 {
		ev := sampleEvent(projectID, fmt.Sprintf("evt-battle-%02d-%s", i, uniqueSuffix(t)))
		ev.Category = cycle[i%len(cycle)]
		require.NoError(t, d.stmts.InsertEvent(t.Context(), ev))
		if ev.Category != domain.EventCategoryAdmin {
			inserted = append(inserted, ev)
		}
	}
	slices.SortFunc(inserted, func(a, b *domain.Event) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	want := make([]string, 0, len(inserted))
	for _, ev := range inserted {
		want = append(want, ev.ID)
	}

	categories := []string{string(domain.EventCategoryAuth), string(domain.EventCategoryEntity)}
	// The two categories land in different statements of the batched read.
	padded := []string{categories[0]}
	for i := range events.MaxValuesPerStatement {
		padded = append(padded, fmt.Sprintf("unknown_%d", i))
	}
	padded = append(padded, categories[1])
	for name, values := range map[string][]string{"one_statement": categories, "batched": padded} {
		for _, limit := range []uint32{1, 2} {
			t.Run(fmt.Sprintf("%s_limit_%d", name, limit), func(t *testing.T) {
				drainIncarnation(t, want, events.CreatedAtAsc(), func(page database.Page[domain.EventField]) (*database.ListResult[*domain.Event], error) {
					opts := events.ListOptions(projectID, page.Limit)
					opts.Pagination = page
					return d.stmts.ListEventsByValues(t.Context(), opts, domain.EventFieldCategory, values)
				}, func(ev *domain.Event) string { return ev.ID }, limit)
			})
		}
	}
}

// battleOrigins pages ListOrigins across several projects that share the same
// pattern. Without project_id in the default keyset, tied (created_at, pattern)
// rows from different projects would be skipped on resume.
func battleOrigins(t *testing.T, d dialect) {
	t.Helper()
	prefix := uniqueProjectID(t)
	pattern := "https://battle.example.com"
	projectIDs := make([]string, 0, 5)
	for i := range 5 {
		id := prefix + "-" + string(rune('a'+i))
		p := newTestProject(id)
		require.NoError(t, d.stmts.CreateProject(t.Context(), p))
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), id) })
		inserted, err := d.stmts.InsertOrigin(t.Context(), id, domain.Origin{
			Pattern: pattern,
			Kind:    domain.OriginKindPrimary,
		})
		require.NoError(t, err)
		require.True(t, inserted)
		projectIDs = append(projectIDs, id)
	}
	filters := make([]database.Filter[domain.OriginField], 0, len(projectIDs))
	for _, id := range projectIDs {
		filters = append(filters, database.Equal(database.Col(domain.OriginFieldProjectID), id))
	}
	filter := database.Or(filters...)
	orderAsc := database.OrderBy[domain.OriginField]{
		Columns: []database.Column[domain.OriginField]{
			database.Col(domain.OriginFieldCreatedAt),
			database.Col(domain.OriginFieldPattern),
			database.Col(domain.OriginFieldProjectID),
		},
		Direction: database.OrderAsc,
	}
	originKey := func(o *domain.Origin) string { return o.ProjectID + "|" + o.Pattern }
	baseline, err := d.stmts.ListOrigins(t.Context(), &database.ListOptions[domain.OriginField]{
		Filter: filter,
		Pagination: database.Page[domain.OriginField]{
			Limit:   uint32(len(projectIDs)),
			OrderBy: orderAsc,
		},
	})
	require.NoError(t, err)
	require.Len(t, baseline.Items, len(projectIDs))
	want := make([]string, 0, len(baseline.Items))
	for _, o := range baseline.Items {
		want = append(want, originKey(o))
	}
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.OriginField]) (*database.ListResult[*domain.Origin], error) {
		return d.stmts.ListOrigins(t.Context(), &database.ListOptions[domain.OriginField]{
			Filter: filter, Pagination: page,
		})
	}, originKey, 2)
}

func battleProjects(t *testing.T, d dialect) {
	t.Helper()
	prefix := uniqueProjectID(t)
	want := make([]string, 0, 5)
	for i := range 5 {
		id := prefix + "-" + string(rune('a'+i))
		p := newTestProject(id)
		require.NoError(t, d.stmts.CreateProject(t.Context(), p))
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), id) })
		want = append(want, id)
	}
	filters := make([]database.Filter[domain.ProjectField], 0, len(want))
	for _, id := range want {
		filters = append(filters, database.Equal(database.Col(domain.ProjectFieldID), id))
	}
	filter := database.Or(filters...)
	orderAsc := database.OrderBy[domain.ProjectField]{
		Columns:   []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
		return d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{
			Filter: filter, Pagination: page,
		})
	}, func(p *domain.Project) string { return p.ID }, 2)
}

// battleProjectsByName drains ListProjects under a name search and nothing
// else, ordered by id: what a platform admin's search runs, since every
// project is theirs to act on (ADR 075 §6).
func battleProjectsByName(t *testing.T, d dialect) {
	t.Helper()
	needle := strings.ToLower(rand.Text())
	want := make([]string, 0, 5)
	for range 5 {
		want = append(want, ensureNamedProject(t, d.stmts, "Battle "+strings.ToUpper(needle)))
	}
	slices.Sort(want)
	filter := database.StringContainsFold(database.Col(domain.ProjectFieldName), needle)
	drainIncarnation(t, want, authorizedProjectsOrderAsc, func(page database.Page[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
		return d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{
			Filter: filter, Pagination: page,
		})
	}, func(p *domain.Project) string { return p.ID }, 2)
}

// projectsOrderByCreationAsc is the order `GET /users/me/projects` pages in
// when asked for one: creation time, with id breaking ties. Descending is
// newest first.
var projectsOrderByCreationAsc = database.OrderBy[domain.ProjectField]{
	Columns: []database.Column[domain.ProjectField]{
		database.Col(domain.ProjectFieldCreatedAt),
		database.Col(domain.ProjectFieldID),
	},
	Direction: database.OrderAsc,
}

// seedProjectsOutOfIDOrder creates five projects whose ids sort in neither
// the order they were created in nor its reverse, and returns the ids oldest
// first. An id carries no creation order on every dialect (ADR 047), so a
// list that pages these by id in either direction fails the drain.
func seedProjectsOutOfIDOrder(t *testing.T, stmts service.AllStatements) []string {
	t.Helper()
	prefix := uniqueProjectID(t)
	created := make([]*domain.Project, 0, 5)
	for _, letter := range []string{"c", "a", "e", "b", "d"} {
		p := newTestProject(prefix + "-" + letter)
		require.NoError(t, stmts.CreateProject(t.Context(), p))
		t.Cleanup(func() { _, _ = stmts.DeleteProjectByID(context.Background(), p.ID) })
		created = append(created, p)
	}
	// From the stored timestamps, not the insert order: two inserts the
	// database stamped alike are told apart by id, as the list tells them.
	slices.SortStableFunc(created, func(a, b *domain.Project) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	oldestFirst := projectIDs(created)

	byID := slices.Sorted(slices.Values(oldestFirst))
	require.NotEqual(t, byID, oldestFirst, "creation order must differ from id order")
	slices.Reverse(byID)
	require.NotEqual(t, byID, oldestFirst, "creation order must differ from reverse id order")
	return oldestFirst
}

// battleProjectsByCreation drains ListProjects by creation time, which is what
// a platform admin's console pages newest first (ADR 075 §6).
func battleProjectsByCreation(t *testing.T, d dialect) {
	t.Helper()
	want := seedProjectsOutOfIDOrder(t, d.stmts)
	filters := make([]database.Filter[domain.ProjectField], 0, len(want))
	for _, id := range want {
		filters = append(filters, database.Equal(database.Col(domain.ProjectFieldID), id))
	}
	filter := database.Or(filters...)
	drainIncarnation(t, want, projectsOrderByCreationAsc, func(page database.Page[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
		return d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{
			Filter: filter, Pagination: page,
		})
	}, func(p *domain.Project) string { return p.ID }, 2)
}

func battleTeams(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	want := make([]string, 0, 5)
	for range 5 {
		team := newTestTeam(projectID, "")
		require.NoError(t, d.stmts.CreateTeam(t.Context(), team))
		want = append(want, team.ID)
	}
	filter := database.Equal(database.Col(domain.TeamFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.TeamField]{
		Columns:   []database.Column[domain.TeamField]{database.Col(domain.TeamFieldID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.TeamField]) (*database.ListResult[*domain.Team], error) {
		return d.stmts.ListTeams(unfilteredListCtx(t), &database.ListOptions[domain.TeamField]{
			Filter: filter, Pagination: page,
		})
	}, func(team *domain.Team) string { return team.ID }, 2)
}

func battleGrants(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	want := make([]string, 0, 5)
	for i := range 5 {
		a := newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, "user_battle_"+uniqueSuffix(t)+string(rune('a'+i)), "project", "viewer", domain.NewProjectAssignmentScope())
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), a))
		want = append(want, a.ID)
	}
	orderAsc := database.OrderBy[domain.AuthzAssignmentField]{
		Columns:   []database.Column[domain.AuthzAssignmentField]{database.Col(domain.AuthzAssignmentFieldID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.AuthzAssignmentField]) (*database.ListResult[*domain.AuthzAssignment], error) {
		return d.stmts.ListManagedGrants(t.Context(), projectID, &database.ListOptions[domain.AuthzAssignmentField]{
			Pagination: page,
		})
	}, func(a *domain.AuthzAssignment) string { return a.ID }, 2)
}

func battleAuthorizedProjects(t *testing.T, d dialect) {
	t.Helper()
	u := seedAuthorizedUser(t, d.stmts)
	want := make([]string, 0, 5)
	for range 5 {
		customer := ensureProject(t, d.stmts)
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, u.teamID)))
		want = append(want, customer)
	}
	slices.Sort(want)
	drainIncarnation(t, want, authorizedProjectsOrderAsc, func(page database.Page[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
		return d.stmts.ListAuthorizedProjects(t.Context(), u.platform, u.userID, &database.ListOptions[domain.ProjectField]{
			Pagination: page,
		})
	}, func(p *domain.Project) string { return p.ID }, 2)
}

// battleAuthorizedProjectsByCreation drains the authorized-projects query by
// creation time: the grant predicate and the created_at keyset share one
// statement, and descending is the console's newest-first Projects list.
func battleAuthorizedProjectsByCreation(t *testing.T, d dialect) {
	t.Helper()
	u := seedAuthorizedUser(t, d.stmts)
	want := seedProjectsOutOfIDOrder(t, d.stmts)
	for _, customer := range want {
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, u.teamID)))
	}
	// Created and never granted: it must not take a place on any page.
	ensureProject(t, d.stmts)
	drainIncarnation(t, want, projectsOrderByCreationAsc, func(page database.Page[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
		return d.stmts.ListAuthorizedProjects(t.Context(), u.platform, u.userID, &database.ListOptions[domain.ProjectField]{
			Pagination: page,
		})
	}, func(p *domain.Project) string { return p.ID }, 2)
}

// battleAuthorizedProjectsByName drains the authorized-projects query under a
// name search: neither a reachable project whose name does not match nor a
// match the user cannot reach may land on any page (ADR 053 §6).
func battleAuthorizedProjectsByName(t *testing.T, d dialect) {
	t.Helper()
	u := seedAuthorizedUser(t, d.stmts)
	needle := strings.ToLower(rand.Text())
	want := make([]string, 0, 5)
	for range 5 {
		customer := ensureNamedProject(t, d.stmts, "Battle "+strings.ToUpper(needle))
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, u.teamID)))
		want = append(want, customer)
	}
	other := ensureNamedProject(t, d.stmts, "Battle other")
	require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(other, u.teamID)))
	ensureNamedProject(t, d.stmts, "Battle "+needle)
	slices.Sort(want)
	filter := database.StringContainsFold(database.Col(domain.ProjectFieldName), needle)
	drainIncarnation(t, want, authorizedProjectsOrderAsc, func(page database.Page[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
		return d.stmts.ListAuthorizedProjects(t.Context(), u.platform, u.userID, &database.ListOptions[domain.ProjectField]{
			Filter: filter, Pagination: page,
		})
	}, func(p *domain.Project) string { return p.ID }, 2)
}

// battleProjectMembers drains the members of a project with five people granted
// admin directly, each also holding a delegated second row, which must not
// take a second place on a page.
func battleProjectMembers(t *testing.T, d dialect) {
	t.Helper()
	home, schemaURL := ensureUserTestProject(t, d.stmts)
	projectID := ensureProject(t, d.stmts)
	want := make([]string, 0, 5)
	for i := range 5 {
		userID := "user_battle_admin_" + uniqueSuffix(t) + string(rune('a'+i))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "Admin")))
		for _, delegation := range []*string{nil, new("dlg-" + userID)} {
			a := newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, userID, "project", "admin", domain.NewProjectAssignmentScope())
			if delegation != nil {
				a.GrantorType, a.GrantorID, a.DelegationID = new("user"), new(userID), delegation
			}
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), a))
		}
		want = append(want, userID)
	}
	slices.Sort(want)
	orderAsc := database.OrderBy[domain.ProjectMemberField]{
		Columns:   []database.Column[domain.ProjectMemberField]{database.Col(domain.ProjectMemberFieldUserID)},
		Direction: database.OrderAsc,
	}
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.ProjectMemberField]) (*database.ListResult[*domain.ProjectMemberRecord], error) {
		return d.stmts.ListProjectMembers(t.Context(), projectID, "", page)
	}, func(r *domain.ProjectMemberRecord) string { return r.UserID }, 2)
}

// battleGrantsExpiresAt pages a mix of nil and set expires_at values sorted by
// the nullable column. Ascending and descending must both drain every row;
// a missing Nullable flag on expires_at would drop the NULL block past the
// first non-nil cursor (#766).
func battleGrantsExpiresAt(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	want := make([]string, 0, 4)
	for range 2 {
		a := newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, "user_expnil_"+uniqueSuffix(t), "project", "viewer", domain.NewProjectAssignmentScope())
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), a))
		want = append(want, a.ID)
	}
	base := time.Now().Add(time.Hour)
	for i := range 2 {
		a := newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, "user_expset_"+uniqueSuffix(t), "project", "editor", domain.NewProjectAssignmentScope())
		exp := base.Add(time.Duration(i) * time.Hour)
		a.ExpiresAt = &exp
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), a))
		want = append(want, a.ID)
	}

	for name, direction := range map[string]database.OrderDirection{
		"asc":  database.OrderAsc,
		"desc": database.OrderDesc,
	} {
		t.Run(name, func(t *testing.T) {
			got := pageAll(t, len(want), nil, func(cursor []byte) (*database.ListResult[*domain.AuthzAssignment], error) {
				return d.stmts.ListManagedGrants(t.Context(), projectID, &database.ListOptions[domain.AuthzAssignmentField]{
					Pagination: database.Page[domain.AuthzAssignmentField]{
						Limit:  2,
						Cursor: cursor,
						OrderBy: database.OrderBy[domain.AuthzAssignmentField]{
							Columns: []database.Column[domain.AuthzAssignmentField]{
								database.Col(domain.AuthzAssignmentFieldExpiresAt),
								database.Col(domain.AuthzAssignmentFieldID),
							},
							Direction: direction,
						},
					},
				})
			}, func(a *domain.AuthzAssignment) string { return a.ID })
			assert.ElementsMatch(t, want, got, "every grant must appear exactly once across all pages")
		})
	}
}

func battleUsers(t *testing.T, d dialect) {
	t.Helper()
	projectID, schemaURL := ensureUserTestProject(t, d.stmts)
	want := make([]string, 0, 5)
	for i := range 5 {
		id := "usr-battle-" + string(rune('a'+i)) + "-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, id, id+"@example.com", "Battle")))
		t.Cleanup(func() { _ = d.stmts.DeleteUserByID(context.Background(), projectID, id) })
		want = append(want, id)
	}
	filter := database.Equal(database.Col(domain.UserFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.UserField]{
		Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.UserField]) (*database.ListResult[*domain.User], error) {
		return d.stmts.ListUsers(unfilteredListCtx(t), &database.ListOptions[domain.UserField]{
			Filter: filter, Pagination: page,
		}, service.UserQueryOptions{})
	}, func(u *domain.User) string { return u.ID }, 2)

	// B6: default EnsureListOptions OrderBy still pages.
	t.Run("default_order", func(t *testing.T) {
		got := pageAll(t, len(want), nil, func(cursor []byte) (*database.ListResult[*domain.User], error) {
			return d.stmts.ListUsers(unfilteredListCtx(t), &database.ListOptions[domain.UserField]{
				Filter:     filter,
				Pagination: database.Page[domain.UserField]{Limit: 2, Cursor: cursor},
			}, service.UserQueryOptions{})
		}, func(u *domain.User) string { return u.ID })
		assertDrainMatch(t, want, got)
	})
}

func battleTokens(t *testing.T, d dialect) {
	t.Helper()
	projectID, schemaURL := ensureUserTestProject(t, d.stmts)
	userID := "usr-tok-" + uniqueSuffix(t)
	require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Tok")))
	t.Cleanup(func() { _ = d.stmts.DeleteUserByID(context.Background(), projectID, userID) })

	want := make([]string, 0, 5)
	for range 5 {
		tok := &domain.Token{
			ProjectID:  projectID,
			UserID:     userID,
			Type:       domain.TokenTypePersonalAccessToken,
			SecretHash: domain.HashOf(uniqueSuffix(t)),
		}
		require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
		tokenID := tok.TokenID
		t.Cleanup(func() { _, _ = d.stmts.DeleteTokenByID(context.Background(), projectID, tokenID) })
		want = append(want, tokenID)
	}
	filter := database.And(
		database.Equal(database.Col(domain.TokenFieldProjectID), projectID),
		database.Equal(database.Col(domain.TokenFieldUserID), userID),
	)
	orderAsc := database.OrderBy[domain.TokenField]{
		Columns:   []database.Column[domain.TokenField]{database.Col(domain.TokenFieldTokenID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.TokenField]) (*database.ListResult[*domain.Token], error) {
		return d.stmts.ListTokens(t.Context(), &database.ListOptions[domain.TokenField]{
			Filter: filter, Pagination: page,
		})
	}, func(tok *domain.Token) string { return tok.TokenID }, 2)

	// B3b: Tokens without OrderBy emit no NextCursor.
	t.Run("next_cursor_requires_order_by", func(t *testing.T) {
		full, err := d.stmts.ListTokens(t.Context(), &database.ListOptions[domain.TokenField]{
			Filter:     filter,
			Pagination: database.Page[domain.TokenField]{Limit: 2},
		})
		require.NoError(t, err)
		require.Len(t, full.Items, 2)
		assert.Empty(t, full.NextCursor)
	})
}

func battleSessions(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	want := make([]string, 0, 5)
	for range 5 {
		want = append(want, createAnonymousSession(t, d.stmts, projectID).ID)
	}
	filter := database.Equal(database.Col(domain.SessionFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.SessionField]{
		Columns:   []database.Column[domain.SessionField]{database.Col(domain.SessionFieldID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.SessionField]) (*database.ListResult[*domain.Session], error) {
		return d.stmts.ListSessions(t.Context(), &database.ListOptions[domain.SessionField]{
			Filter: filter, Pagination: page,
		})
	}, func(s *domain.Session) string { return s.ID }, 2)

	t.Run("default_order_id", func(t *testing.T) {
		got := pageAll(t, len(want), nil, func(cursor []byte) (*database.ListResult[*domain.Session], error) {
			return d.stmts.ListSessions(t.Context(), &database.ListOptions[domain.SessionField]{
				Filter:     filter,
				Pagination: database.Page[domain.SessionField]{Limit: 2, Cursor: cursor},
			})
		}, func(s *domain.Session) string { return s.ID })
		assertDrainMatch(t, want, got)
	})
}

func battleBrandings(t *testing.T, d dialect) {
	t.Helper()
	projectID, _ := uniqueBrandingIDs(t)
	ensureBrandingProject(t, d.stmts, projectID)
	want := make([]string, 0, 5)
	for range 5 {
		entity := sampleBranding(projectID, "")
		require.NoError(t, d.stmts.CreateBranding(t.Context(), entity))
		want = append(want, entity.RevisionID)
	}
	filter := database.Equal(database.Col(domain.BrandingFieldProjectID), projectID)
	orderAsc := branding.NewestFirst()
	orderAsc.Direction = database.OrderAsc
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.BrandingField]) (*database.ListResult[*domain.Branding], error) {
		return d.stmts.ListBrandings(unfilteredListCtx(t), &database.ListOptions[domain.BrandingField]{
			Filter: filter, Pagination: page,
		})
	}, func(b *domain.Branding) string { return b.RevisionID }, 2)

	t.Run("newest_first_helper", func(t *testing.T) {
		got := pageAll(t, len(want), nil, func(cursor []byte) (*database.ListResult[*domain.Branding], error) {
			opts := branding.ListOptions(projectID, 2)
			opts.Pagination.Cursor = cursor
			return d.stmts.ListBrandings(unfilteredListCtx(t), opts)
		}, func(b *domain.Branding) string { return b.RevisionID })
		assertDrainMatch(t, want, got)
	})
}

func battleOAuthSettings(t *testing.T, d dialect) {
	t.Helper()
	projectID, _ := uniqueOAuthSettingsIDs(t)
	ensureOAuthSettingsProject(t, d.stmts, projectID)
	want := make([]string, 0, 5)
	for range 5 {
		entity := sampleOAuthSettings(projectID, "")
		require.NoError(t, d.stmts.CreateOAuthSettings(t.Context(), entity))
		want = append(want, entity.ID)
	}
	filter := database.Equal(database.Col(domain.OAuthSettingsFieldProjectID), projectID)
	orderAsc := oauthsettings.NewestFirst()
	orderAsc.Direction = database.OrderAsc
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.OAuthSettingsField]) (*database.ListResult[*domain.OAuthSettings], error) {
		return d.stmts.ListOAuthSettings(unfilteredListCtx(t), &database.ListOptions[domain.OAuthSettingsField]{
			Filter: filter, Pagination: page,
		})
	}, func(s *domain.OAuthSettings) string { return s.ID }, 2)

	t.Run("newest_first_helper", func(t *testing.T) {
		got := pageAll(t, len(want), nil, func(cursor []byte) (*database.ListResult[*domain.OAuthSettings], error) {
			opts := oauthsettings.ListOptions(projectID, 2)
			opts.Pagination.Cursor = cursor
			return d.stmts.ListOAuthSettings(unfilteredListCtx(t), opts)
		}, func(s *domain.OAuthSettings) string { return s.ID })
		assertDrainMatch(t, want, got)
	})
}

func battleFlowDefinitions(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	want := make([]string, 0, 5)
	for i := range 5 {
		id := "flow-" + uniqueSuffix(t) + "-" + string(rune('a'+i))
		def := sampleFlowDefinition(projectID, id, "Flow "+string(rune('A'+i)))
		require.NoError(t, d.stmts.CreateFlowDefinition(t.Context(), def))
		t.Cleanup(func() { _ = d.stmts.DeleteFlowDefinitionRevision(context.Background(), projectID, id) })
		want = append(want, id)
	}
	filter := database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.FlowDefinitionField]{
		Columns:   []database.Column[domain.FlowDefinitionField]{database.Col(domain.FlowDefinitionFieldRevisionID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.FlowDefinitionField]) (*database.ListResult[*domain.FlowDefinition], error) {
		return d.stmts.ListFlowDefinitions(unfilteredListCtx(t), &database.ListOptions[domain.FlowDefinitionField]{
			Filter: filter, Pagination: page,
		}, service.FlowDefinitionQueryOptions{})
	}, func(def *domain.FlowDefinition) string { return def.RevisionID }, 2)

	t.Run("default_order", func(t *testing.T) {
		got := pageAll(t, len(want), nil, func(cursor []byte) (*database.ListResult[*domain.FlowDefinition], error) {
			return d.stmts.ListFlowDefinitions(unfilteredListCtx(t), &database.ListOptions[domain.FlowDefinitionField]{
				Filter:     filter,
				Pagination: database.Page[domain.FlowDefinitionField]{Limit: 2, Cursor: cursor},
			}, service.FlowDefinitionQueryOptions{})
		}, func(def *domain.FlowDefinition) string { return def.RevisionID })
		assertDrainMatch(t, want, got)
	})
}

// battleFlowDefinitionsLatest is battleJSONSchemasLatest for flow definitions:
// every flow has a superseded revision a drain must never return.
func battleFlowDefinitionsLatest(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	suffix := uniqueSuffix(t)
	want := make([]string, 0, 5)
	for i := range 5 {
		name := "battle-latest-" + suffix + "-" + string(rune('a'+i))
		var latest string
		for range 2 {
			def := sampleFlowDefinition(projectID, "", name)
			require.NoError(t, d.stmts.CreateFlowDefinition(t.Context(), def))
			revisionID := def.RevisionID
			t.Cleanup(func() { _ = d.stmts.DeleteFlowDefinitionRevision(context.Background(), projectID, revisionID) })
			latest = revisionID
		}
		want = append(want, latest)
	}
	filter := database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.FlowDefinitionField]{
		Columns: []database.Column[domain.FlowDefinitionField]{
			database.Col(domain.FlowDefinitionFieldCreatedAt),
			database.Col(domain.FlowDefinitionFieldRevisionID),
		},
		Direction: database.OrderAsc,
	}
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.FlowDefinitionField]) (*database.ListResult[*domain.FlowDefinition], error) {
		return d.stmts.ListFlowDefinitions(unfilteredListCtx(t), &database.ListOptions[domain.FlowDefinitionField]{
			Filter: filter, Pagination: page,
		}, service.FlowDefinitionQueryOptions{LatestRevision: true})
	}, func(def *domain.FlowDefinition) string { return def.RevisionID }, 2)
}

func battleJSONSchemas(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	created := make([]*domain.JSONSchema, 0, 5)
	want := make([]string, 0, 5)
	for i := range 5 {
		schema := &domain.JSONSchema{
			ProjectID:  projectID,
			RevisionID: "https://example.com/schemas/battle-" + uniqueSuffix(t) + "-" + string(rune('a'+i)),
			Schema:     []byte(`{"type":"object"}`),
		}
		require.NoError(t, d.stmts.CreateJSONSchema(t.Context(), schema))
		url := schema.RevisionID
		t.Cleanup(func() { _ = d.stmts.DeleteJSONSchemaRevision(context.Background(), projectID, url) })
		created = append(created, schema)
		want = append(want, url)
	}
	filter := database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.JSONSchemaField]{
		Columns:   []database.Column[domain.JSONSchemaField]{database.Col(domain.JSONSchemaFieldRevisionID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.JSONSchemaField]) (*database.ListResult[*domain.JSONSchema], error) {
		return d.stmts.ListJSONSchemas(unfilteredListCtx(t), &database.ListOptions[domain.JSONSchemaField]{
			Filter: filter, Pagination: page,
		}, service.JSONSchemaQueryOptions{})
	}, func(s *domain.JSONSchema) string { return s.RevisionID }, 2)

	// SchemaService.ListSchemas pages by (created_at, url); url breaks
	// created_at ties. Expected order comes from the timestamps the dialect
	// scanned back at insert, so it holds whether or not they collide (the
	// generic tie-at-the-boundary property is runListCursorTie's).
	t.Run("created_at_url_order", func(t *testing.T) {
		byCreated := slices.Clone(created)
		slices.SortFunc(byCreated, func(a, b *domain.JSONSchema) int {
			if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
				return c
			}
			return strings.Compare(a.RevisionID, b.RevisionID)
		})
		wantByCreated := make([]string, 0, len(byCreated))
		for _, schema := range byCreated {
			wantByCreated = append(wantByCreated, schema.RevisionID)
		}
		orderCreatedAsc := database.OrderBy[domain.JSONSchemaField]{
			Columns: []database.Column[domain.JSONSchemaField]{
				database.Col(domain.JSONSchemaFieldCreatedAt),
				database.Col(domain.JSONSchemaFieldRevisionID),
			},
			Direction: database.OrderAsc,
		}
		drainIncarnation(t, wantByCreated, orderCreatedAsc, func(page database.Page[domain.JSONSchemaField]) (*database.ListResult[*domain.JSONSchema], error) {
			return d.stmts.ListJSONSchemas(unfilteredListCtx(t), &database.ListOptions[domain.JSONSchemaField]{
				Filter: filter, Pagination: page,
			}, service.JSONSchemaQueryOptions{})
		}, func(s *domain.JSONSchema) string { return s.RevisionID }, 2)
	})
}

// battleJSONSchemasLatest is the load-bearing case for #923: latest mode adds a
// correlated anti-join to the same WHERE the keyset predicate lives in, so a
// page boundary is where the two would fall out of step. Every object type here
// has a superseded revision, so a drain that returns one of them — or drops a
// current one — is a broken composition, not a slow test.
func battleJSONSchemasLatest(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	suffix := uniqueSuffix(t)
	want := make([]string, 0, 5)
	for i := range 5 {
		objectType := "battle-latest-" + suffix + "-" + string(rune('a'+i))
		var latestURL string
		for _, revision := range []string{"-v1", "-v2"} {
			schema := &domain.JSONSchema{
				ProjectID:  projectID,
				RevisionID: "https://example.com/schemas/" + objectType + revision,
				ObjectType: &objectType,
				Schema:     []byte(`{"type":"object"}`),
			}
			require.NoError(t, d.stmts.CreateJSONSchema(t.Context(), schema))
			url := schema.RevisionID
			t.Cleanup(func() { _ = d.stmts.DeleteJSONSchemaRevision(context.Background(), projectID, url) })
			latestURL = url
		}
		want = append(want, latestURL)
	}
	filter := database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.JSONSchemaField]{
		Columns: []database.Column[domain.JSONSchemaField]{
			database.Col(domain.JSONSchemaFieldCreatedAt),
			database.Col(domain.JSONSchemaFieldRevisionID),
		},
		Direction: database.OrderAsc,
	}
	// Seeded oldest first within an object type and object type by object type,
	// so the surviving revisions are already in created_at order.
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.JSONSchemaField]) (*database.ListResult[*domain.JSONSchema], error) {
		return d.stmts.ListJSONSchemas(unfilteredListCtx(t), &database.ListOptions[domain.JSONSchemaField]{
			Filter: filter, Pagination: page,
		}, service.JSONSchemaQueryOptions{LatestRevision: true})
	}, func(s *domain.JSONSchema) string { return s.RevisionID }, 2)
}

func battleEncryptionKeys(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	want := make([]string, 0, 5)
	for range 5 {
		key := newTestEncryptionKey("", projectID)
		require.NoError(t, d.stmts.CreateEncryptionKey(t.Context(), key))
		want = append(want, key.ID)
	}
	filter := database.Equal(database.Col(domain.EncryptionKeyFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.EncryptionKeyField]{
		Columns:   []database.Column[domain.EncryptionKeyField]{database.Col(domain.EncryptionKeyFieldID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.EncryptionKeyField]) (*database.ListResult[*domain.EncryptionKey], error) {
		return d.stmts.ListEncryptionKeys(t.Context(), &database.ListOptions[domain.EncryptionKeyField]{
			Filter: filter, Pagination: page,
		})
	}, func(k *domain.EncryptionKey) string { return k.ID }, 2)
}

func battleTeamMemberships(t *testing.T, d dialect) {
	t.Helper()
	projectID, schemaURL := ensureUserTestProject(t, d.stmts)
	team := newTestTeam(projectID, "")
	require.NoError(t, d.stmts.CreateTeam(t.Context(), team))

	want := make([]string, 0, 5)
	for i := range 5 {
		userID := "usr-mem-" + string(rune('a'+i)) + "-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Mem")))
		t.Cleanup(func() { _ = d.stmts.DeleteUserByID(context.Background(), projectID, userID) })
		require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: projectID,
			TeamID:    team.ID,
			UserID:    userID,
			Status:    domain.MembershipStatusActive,
		}))
		want = append(want, userID)
	}
	filter := database.And(
		database.Equal(database.Col(domain.TeamMembershipFieldProjectID), projectID),
		database.Equal(database.Col(domain.TeamMembershipFieldTeamID), team.ID),
	)
	orderAsc := database.OrderBy[domain.TeamMembershipField]{
		Columns:   []database.Column[domain.TeamMembershipField]{database.Col(domain.TeamMembershipFieldUserID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.TeamMembershipField]) (*database.ListResult[*domain.TeamMembership], error) {
		return d.stmts.ListTeamMemberships(t.Context(), &database.ListOptions[domain.TeamMembershipField]{
			Filter: filter, Pagination: page,
		})
	}, func(m *domain.TeamMembership) string { return m.UserID }, 2)
}

func battleUserTeams(t *testing.T, d dialect) {
	t.Helper()
	projectID, schemaURL := ensureUserTestProject(t, d.stmts)
	userID := "usr-teams-" + uniqueSuffix(t)
	require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Teams")))
	t.Cleanup(func() { _ = d.stmts.DeleteUserByID(context.Background(), projectID, userID) })

	want := make([]string, 0, 5)
	for range 5 {
		team := newTestTeam(projectID, "")
		require.NoError(t, d.stmts.CreateTeam(t.Context(), team))
		require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: projectID,
			TeamID:    team.ID,
			UserID:    userID,
			Status:    domain.MembershipStatusActive,
		}))
		want = append(want, team.ID)
	}
	filter := database.And(
		database.Equal(database.Col(domain.UserTeamFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserTeamFieldUserID), userID),
	)
	orderAsc := database.OrderBy[domain.UserTeamField]{
		Columns:   []database.Column[domain.UserTeamField]{database.Col(domain.UserTeamFieldTeamID)},
		Direction: database.OrderAsc,
	}
	slices.Sort(want)
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.UserTeamField]) (*database.ListResult[*domain.UserTeam], error) {
		return d.stmts.ListUserTeams(t.Context(), &database.ListOptions[domain.UserTeamField]{
			Filter: filter, Pagination: page,
		})
	}, func(ut *domain.UserTeam) string { return ut.TeamID }, 2)
}

func battleReleases(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureReleaseProject(t, d.stmts)
	// Five distinct pinned sets, not five copies of one: the content hash is
	// unique per project, so repeating a set would be rejected by the index
	// rather than giving the drain another row to page over.
	created := make([]*domain.Release, 0, 5)
	for i := range 5 {
		created = append(created, createRelease(t, d.stmts, projectID, string(rune('a'+i)), domain.ReleaseMetadata{}))
	}
	// drainIncarnation compares the paged ids against this slice in order, so
	// it has to be the order the query produces rather than the order the rows
	// were written. Two releases can land on the same created_at, and the id
	// that breaks that tie is a UUID on Spanner — unrelated to insertion
	// order. Sort by the same key the index does.
	slices.SortFunc(created, func(a, b *domain.Release) int {
		return cmp.Or(
			a.CreatedAt.Compare(b.CreatedAt),
			cmp.Compare(a.ID, b.ID),
		)
	})
	want := make([]string, 0, len(created))
	for _, entity := range created {
		want = append(want, entity.ID)
	}
	filter := database.Equal(database.Col(domain.ReleaseFieldProjectID), projectID)
	orderAsc := release.NewestFirst()
	orderAsc.Direction = database.OrderAsc
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.ReleaseField]) (*database.ListResult[*domain.Release], error) {
		return d.stmts.ListReleases(unfilteredListCtx(t), &database.ListOptions[domain.ReleaseField]{
			Filter: filter, Pagination: page,
		})
	}, func(r *domain.Release) string { return r.ID }, 2)

	t.Run("newest_first_helper", func(t *testing.T) {
		got := pageAll(t, len(want), nil, func(cursor []byte) (*database.ListResult[*domain.Release], error) {
			opts := release.ListOptions(projectID, 2)
			opts.Pagination.Cursor = cursor
			return d.stmts.ListReleases(unfilteredListCtx(t), opts)
		}, func(r *domain.Release) string { return r.ID })
		assertDrainMatch(t, want, got)
	})
}

func battleInvitations(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	now := invitationNow()
	created := make([]*domain.Invitation, 0, 5)
	for range 5 {
		created = append(created, createInvitation(t, d.stmts, projectID, now.Add(time.Hour)))
	}
	// Sort by the index's key: created_at can tie, and id is then unrelated to
	// insertion order.
	slices.SortFunc(created, func(a, b *domain.Invitation) int {
		return cmp.Or(
			a.CreatedAt.Compare(b.CreatedAt),
			cmp.Compare(a.ID, b.ID),
		)
	})
	want := invitationIDs(created)
	filter := database.Equal(database.Col(domain.InvitationFieldProjectID), projectID)
	orderAsc := invitation.NewestFirst()
	orderAsc.Direction = database.OrderAsc
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.InvitationField]) (*database.ListResult[*domain.Invitation], error) {
		return d.stmts.ListInvitations(t.Context(), &database.ListOptions[domain.InvitationField]{
			Filter: filter, Pagination: page,
		})
	}, func(i *domain.Invitation) string { return i.ID }, 2)

	t.Run("newest_first_helper", func(t *testing.T) {
		got := pageAll(t, len(want), nil, func(cursor []byte) (*database.ListResult[*domain.Invitation], error) {
			opts := invitation.ListOptions(projectID, []domain.InvitationStatus{domain.InvitationStatusPending}, nil, now, 2)
			opts.Pagination.Cursor = cursor
			return d.stmts.ListInvitations(t.Context(), opts)
		}, func(i *domain.Invitation) string { return i.ID })
		assertDrainMatch(t, want, got)
	})
}

// battleIDPConnections works like battleJSONSchemasLatest: the list joins each
// connection to its revisions and keeps only the newest, and a page boundary is
// where that and the keyset predicate can fall out of step. Every connection
// here has a superseded revision, so a stale or missing row shows the break.
func battleIDPConnections(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	suffix := uniqueSuffix(t)
	created := make([]*domain.IDPConnection, 0, 5)
	for i := range 5 {
		slug := "battle-" + suffix + "-" + string(rune('a'+i))
		entity := createIDPConnection(t, d.stmts, projectID, slug, idpConnectionDocument("https://v1.example.com"))
		entity.Document = idpConnectionDocument("https://v2.example.com")
		require.NoError(t, d.stmts.ReviseIDPConnection(t.Context(), entity))
		created = append(created, entity)
	}
	want := idpConnectionIDsInDefaultOrder(created)

	filter := database.Equal(database.Col(domain.IDPConnectionFieldProjectID), projectID)
	orderAsc := database.OrderBy[domain.IDPConnectionField]{
		Columns: []database.Column[domain.IDPConnectionField]{
			database.Col(domain.IDPConnectionFieldCreatedAt),
			database.Col(domain.IDPConnectionFieldID),
		},
		Direction: database.OrderAsc,
	}
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.IDPConnectionField]) (*database.ListResult[*domain.IDPConnection], error) {
		return d.stmts.ListIDPConnections(unfilteredListCtx(t), &database.ListOptions[domain.IDPConnectionField]{
			Filter: filter, Pagination: page,
		})
	}, func(c *domain.IDPConnection) string { return c.ID }, 2)

	// Slug is the other column the contract lets a caller sort on, and unlike
	// created_at it is a single key with no tiebreaker.
	t.Run("slug_order", func(t *testing.T) {
		bySlug := slices.SortedFunc(slices.Values(created), func(a, b *domain.IDPConnection) int {
			return strings.Compare(a.Slug, b.Slug)
		})
		wantBySlug := make([]string, 0, len(bySlug))
		for _, entity := range bySlug {
			wantBySlug = append(wantBySlug, entity.ID)
		}
		orderSlugAsc := database.OrderBy[domain.IDPConnectionField]{
			Columns:   []database.Column[domain.IDPConnectionField]{database.Col(domain.IDPConnectionFieldSlug)},
			Direction: database.OrderAsc,
		}
		drainIncarnation(t, wantBySlug, orderSlugAsc, func(page database.Page[domain.IDPConnectionField]) (*database.ListResult[*domain.IDPConnection], error) {
			return d.stmts.ListIDPConnections(unfilteredListCtx(t), &database.ListOptions[domain.IDPConnectionField]{
				Filter: filter, Pagination: page,
			})
		}, func(c *domain.IDPConnection) string { return c.ID }, 2)
	})
}

// battleApplications pages the application list in both orders the contract
// offers. Each application is revised once, so a row that the join repeated
// per revision would show up as a duplicate id.
func battleApplications(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	suffix := uniqueSuffix(t)
	created := make([]*domain.Application, 0, 5)
	for i := range 5 {
		// Slugs run against creation order, so the two drains differ.
		entity := createApplication(t, d.stmts, projectID, "battle-"+suffix+"-"+string(rune('e'-i)))
		entity.Document = applicationDocument(entity.Slug, &domain.ApplicationClient{Slug: "web"})
		require.NoError(t, d.stmts.ReviseApplication(t.Context(), entity, nil))
		created = append(created, entity)
	}
	ids := func(compare func(a, b *domain.Application) int) []string {
		sorted := slices.SortedFunc(slices.Values(created), compare)
		out := make([]string, 0, len(sorted))
		for _, entity := range sorted {
			out = append(out, entity.ID)
		}
		return out
	}
	list := func(page database.Page[domain.ApplicationField]) (*database.ListResult[*domain.Application], error) {
		return d.stmts.ListApplications(unfilteredListCtx(t), &database.ListOptions[domain.ApplicationField]{
			Filter: database.Equal(database.Col(domain.ApplicationFieldProjectID), projectID), Pagination: page,
		})
	}
	id := func(a *domain.Application) string { return a.ID }

	drainIncarnation(t, ids(func(a, b *domain.Application) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	}), database.OrderBy[domain.ApplicationField]{
		Columns: []database.Column[domain.ApplicationField]{
			database.Col(domain.ApplicationFieldCreatedAt),
			database.Col(domain.ApplicationFieldID),
		},
		Direction: database.OrderAsc,
	}, list, id, 2)

	t.Run("slug_order", func(t *testing.T) {
		drainIncarnation(t, ids(func(a, b *domain.Application) int {
			return strings.Compare(a.Slug, b.Slug)
		}), database.OrderBy[domain.ApplicationField]{
			Columns:   []database.Column[domain.ApplicationField]{database.Col(domain.ApplicationFieldSlug)},
			Direction: database.OrderAsc,
		}, list, id, 2)
	})
}

// battleIDPConnectionRevisions pages one connection's history: the same join
// without the newest-revision filter, where the keyset sits on the revision row
// and the identity columns come from the connection. Each row's id is a
// revision id.
func battleIDPConnectionRevisions(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	entity := createIDPConnection(t, d.stmts, projectID, "battle-rev-"+uniqueSuffix(t), idpConnectionDocument("https://v1.example.com"))
	revisions := []domain.IDPConnection{*entity}
	for i := range 5 {
		entity.Document = idpConnectionDocument("https://v" + string(rune('a'+i)) + ".example.com")
		require.NoError(t, d.stmts.ReviseIDPConnection(t.Context(), entity))
		revisions = append(revisions, *entity)
	}
	want := idpRevisionIDsOldestFirst(revisions)

	// The drain walks both directions, so this reuses the newest-first key and
	// only flips the direction.
	orderAsc := idpconnection.RevisionsNewestFirst()
	orderAsc.Direction = database.OrderAsc
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.IDPConnectionField]) (*database.ListResult[*domain.IDPConnection], error) {
		return d.stmts.ListIDPConnectionRevisions(unfilteredListCtx(t), projectID, entity.ID, page)
	}, func(c *domain.IDPConnection) string { return c.RevisionID }, 2)
}

// battleIDPIdentityLinks drains one user's links in the service's order,
// created_at then id. Another user's link on the same connection is seeded too,
// so the exact drain also pins that the user filter keeps it out.
func battleIDPIdentityLinks(t *testing.T, d dialect) {
	t.Helper()
	f := newIDPIdentityLinkFixture(t, d.stmts)
	links := make([]*domain.IDPIdentityLink, 0, 5)
	for i := range 5 {
		link := f.link("subject-" + string(rune('a'+i)))
		require.NoError(t, d.stmts.CreateIDPIdentityLink(t.Context(), link))
		links = append(links, link)
	}
	stranger := f.link("subject-stranger")
	stranger.UserID = createLinkUser(t, d.stmts, f.projectID, f.schemaURL, "stranger")
	require.NoError(t, d.stmts.CreateIDPIdentityLink(t.Context(), stranger))

	// Links created in the same instant tie on created_at, so the expected
	// order comes from the stored values rather than the insert order.
	slices.SortFunc(links, func(a, b *domain.IDPIdentityLink) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	want := make([]string, len(links))
	for i, link := range links {
		want[i] = link.ID
	}
	filter := database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), f.projectID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), f.userID),
	)
	orderAsc := database.OrderBy[domain.IDPIdentityLinkField]{
		Columns: []database.Column[domain.IDPIdentityLinkField]{
			database.Col(domain.IDPIdentityLinkFieldCreatedAt),
			database.Col(domain.IDPIdentityLinkFieldID),
		},
		Direction: database.OrderAsc,
	}
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
		return d.stmts.ListIDPIdentityLinks(t.Context(), &database.ListOptions[domain.IDPIdentityLinkField]{
			Filter: filter, Pagination: page,
		})
	}, func(link *domain.IDPIdentityLink) string { return link.ID }, 2)
}

// battlePolicies drains a project's policies in the service's order, first
// publish then id; each one is revised once so the drain also pins that a
// policy pages as one row.
func battlePolicies(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	policies := make([]*domain.Policy, 0, 5)
	for i := range 5 {
		entity := createPolicy(t, d.stmts, projectID, "battle."+string(rune('a'+i)), `{}`)
		revisePolicy(t, d, entity, `{"n":1}`)
		policies = append(policies, entity)
	}
	slices.SortFunc(policies, func(a, b *domain.Policy) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	want := make([]string, len(policies))
	for i, p := range policies {
		want[i] = p.ID
	}

	filter := database.Equal(database.Col(domain.PolicyFieldProjectID), projectID)
	drainIncarnation(t, want, policystore.FirstPublishedFirst(), func(page database.Page[domain.PolicyField]) (*database.ListResult[*domain.Policy], error) {
		return d.stmts.ListPolicies(unfilteredListCtx(t), &database.ListOptions[domain.PolicyField]{
			Filter: filter, Pagination: page,
		})
	}, func(p *domain.Policy) string { return p.ID }, 2)
}

// battlePolicyRevisions drains one policy's revisions; the drain walks both
// directions, so it reuses the newest-first key and only flips the direction.
func battlePolicyRevisions(t *testing.T, d dialect) {
	t.Helper()
	projectID := ensureProject(t, d.stmts)
	entity := createPolicy(t, d.stmts, projectID, testPolicyName, `{}`)
	want := []string{entity.RevisionID}
	for i := range 4 {
		revisePolicy(t, d, entity, `{"n":`+string(rune('1'+i))+`}`)
		want = append(want, entity.RevisionID)
	}

	orderAsc := policystore.NewestRevisionFirst()
	orderAsc.Direction = database.OrderAsc
	drainIncarnation(t, want, orderAsc, func(page database.Page[domain.PolicyField]) (*database.ListResult[*domain.Policy], error) {
		return d.stmts.ListPolicyRevisions(unfilteredListCtx(t), projectID, entity.ID, page)
	}, func(p *domain.Policy) string { return p.RevisionID }, 2)
}
