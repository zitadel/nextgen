//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
	api "go.zitadel.com/zitadel/v5/api"
)

// The claim lifecycle of docs/design/api/on-ramp.md §1: an agent creates a
// project without an account, builds on loopback origins, and a person claims
// it before it goes live. Nobody claims it: it stops when the window ends and
// is deleted ClaimGrace later.

// apiError is the ADR 030 error body, as much of it as these tests read.
type apiError struct {
	Code    string `json:"code"`
	Details struct {
		Details map[string]any `json:"details"`
	} `json:"details"`
}

func decodeAPIError(t *testing.T, raw string) apiError {
	t.Helper()
	var body apiError
	require.NoError(t, json.Unmarshal([]byte(raw), &body), raw)
	return body
}

// projectClaimBody is getProject.claim.
type projectClaimBody struct {
	Status       string     `json:"status"`
	WindowEndsAt *time.Time `json:"window_ends_at"`
	DeletesAt    *time.Time `json:"deletes_at"`
}

func getProjectClaim(t *testing.T, projectID string, bearer map[string]string) projectClaimBody {
	t.Helper()
	status, raw := cookieRequest(t, nil, http.MethodGet, "/projects/"+projectID, "", bearer)
	require.Equal(t, http.StatusOK, status, raw)
	var body struct {
		Claim *projectClaimBody `json:"claim"`
	}
	require.NoError(t, json.Unmarshal([]byte(raw), &body), raw)
	require.NotNil(t, body.Claim, raw)
	return *body.Claim
}

// unclaimedProject is what an anonymous createProject stores: a project with a
// claim window and no owner.
func unclaimedProject(t *testing.T) (*domain.Project, map[string]string) {
	t.Helper()
	project, err := harness.EnsureProjectService(t).CreateUnclaimed(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	return project, map[string]string{"Authorization": "Bearer " + harness.ProjectSecret(t, project)}
}

func setClaimWindowEnd(t *testing.T, projectID string, end time.Time) {
	t.Helper()
	require.NoError(t, harness.EnsureServiceDB(t).Statements().SetProjectClaimWindowEnd(t.Context(), projectID, &end))
}

// TestCreateProjectWithoutCredential: with no credential, createProject takes
// loopback origins only, and the project it makes is unclaimed for
// domain.ClaimWindow.
func TestCreateProjectWithoutCredential(t *testing.T) {
	t.Parallel()

	t.Run("a public origin needs a claim", func(t *testing.T) {
		t.Parallel()
		status, raw := cookieRequest(t, nil, http.MethodPost, "/projects",
			`{"name":"`+helpers.ProjectName()+`","origins":[{"pattern":"https://shop.example.com","kind":"primary"}]}`, nil)
		require.Equal(t, http.StatusBadRequest, status, raw)
		body := decodeAPIError(t, raw)
		assert.Equal(t, "claim.origin_needs_claim", body.Code, raw)
		assert.Equal(t, "https://shop.example.com", body.Details.Details["origin"], raw)
	})

	t.Run("loopback origins make an unclaimed project", func(t *testing.T) {
		t.Parallel()
		status, raw := cookieRequest(t, nil, http.MethodPost, "/projects",
			`{"name":"`+helpers.ProjectName()+`","origins":[{"pattern":"http://localhost:3000","kind":"primary"}]}`, nil)
		require.Equal(t, http.StatusCreated, status, raw)
		var created struct {
			ID            string `json:"id"`
			ProjectSecret string `json:"project_secret"`
		}
		require.NoError(t, json.Unmarshal([]byte(raw), &created))
		harness.CleanupProject(t, created.ID)

		claim := getProjectClaim(t, created.ID, map[string]string{"Authorization": "Bearer " + created.ProjectSecret})
		assert.Equal(t, "unclaimed", claim.Status)
		require.NotNil(t, claim.WindowEndsAt)
		require.NotNil(t, claim.DeletesAt)
		assert.WithinDuration(t, time.Now().Add(domain.ClaimWindow), *claim.WindowEndsAt, time.Minute)
		assert.Equal(t, claim.WindowEndsAt.Add(domain.ClaimGrace), *claim.DeletesAt)
	})
}

// TestClaimRequiredToGoLive: the project secret of an unclaimed project adds
// loopback origins freely; a public origin answers claim.required with the
// claim link, the same link every time, and the same call succeeds once a
// person claimed the project.
func TestClaimRequiredToGoLive(t *testing.T) {
	t.Parallel()

	project, bearer := unclaimedProject(t)
	origins := "/projects/" + project.ID + "/origins"
	const live = `{"pattern":"https://shop.example.com","kind":"primary"}`

	status, raw := cookieRequest(t, nil, http.MethodPost, origins, `{"pattern":"http://localhost:5173","kind":"primary"}`, bearer)
	require.Equal(t, http.StatusCreated, status, raw)

	required := func() map[string]any {
		t.Helper()
		status, raw := cookieRequest(t, nil, http.MethodPost, origins, live, bearer)
		require.Equal(t, http.StatusForbidden, status, raw)
		body := decodeAPIError(t, raw)
		require.Equal(t, "claim.required", body.Code, raw)
		return body.Details.Details
	}
	first := required()
	require.NotEmpty(t, first["challenge_id"])
	assert.Contains(t, first["claim_url"], "/claim?")
	assert.Contains(t, first["claim_url"], first["challenge_id"])
	expiresAt, err := time.Parse(time.RFC3339Nano, first["expires_at"].(string))
	require.NoError(t, err)
	// The link lives as long as the window, not ten minutes.
	assert.WithinDuration(t, *project.ClaimWindowEndsAt, expiresAt, time.Second)

	// One open challenge per project: the agent asks again and gets the
	// same link, and so does createProjectClaim.
	second := required()
	assert.Equal(t, first["challenge_id"], second["challenge_id"])
	assert.Equal(t, first["claim_url"], second["claim_url"])

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetToken(bearer["Authorization"][len("Bearer "):])
	init := mustInitClaim(t, client, project.ID)
	assert.Equal(t, first["challenge_id"], string(init.ChallengeID))

	// The person claims it.
	userID := harness.CreateUserWithTeam(t, harness.EnsurePlatformProject(t).ID)
	client.SetSessionToken(platformSessionCookie(t, userID).Value)
	completeResp, err := client.CompleteProjectClaim(t.Context(),
		&api.CompleteClaimRequest{ChallengeID: init.ChallengeID},
		api.CompleteProjectClaimParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.CompleteClaimResponse{}, completeResp, helpers.MustMarshal(t, completeResp))

	// The agent resends the same call, and it goes through.
	status, raw = cookieRequest(t, nil, http.MethodPost, origins, live, bearer)
	require.Equal(t, http.StatusCreated, status, raw)

	claim := getProjectClaim(t, project.ID, bearer)
	assert.Equal(t, "claimed", claim.Status)
	assert.Nil(t, claim.WindowEndsAt)
	assert.Nil(t, claim.DeletesAt)
}

// TestUnclaimedProjectStops: once the window ended, the project secret is
// refused everywhere with claim.project_stopped, except getProject, which says
// when the project will be deleted.
func TestUnclaimedProjectStops(t *testing.T) {
	t.Parallel()

	project, bearer := unclaimedProject(t)
	ended := time.Now().Add(-time.Minute).UTC()
	setClaimWindowEnd(t, project.ID, ended)

	claim := getProjectClaim(t, project.ID, bearer)
	assert.Equal(t, "stopped", claim.Status)
	require.NotNil(t, claim.WindowEndsAt)
	require.NotNil(t, claim.DeletesAt)
	assert.WithinDuration(t, ended, *claim.WindowEndsAt, time.Second)
	assert.WithinDuration(t, ended.Add(domain.ClaimGrace), *claim.DeletesAt, time.Second)

	for _, call := range []struct {
		name, method, path, body string
	}{
		{"listEvents", http.MethodGet, "/events?project_id=" + project.ID, ""},
		{"addProjectOrigin", http.MethodPost, "/projects/" + project.ID + "/origins", `{"pattern":"http://localhost:3000","kind":"primary"}`},
		{"createFlow", http.MethodPost, "/flows", `{"project_id":"` + project.ID + `","purpose":"login"}`},
	} {
		t.Run(call.name, func(t *testing.T) {
			status, raw := cookieRequest(t, nil, call.method, call.path, call.body, bearer)
			require.Equal(t, http.StatusForbidden, status, raw)
			body := decodeAPIError(t, raw)
			assert.Equal(t, "claim.project_stopped", body.Code, raw)
			assert.NotEmpty(t, body.Details.Details["deletes_at"], raw)
		})
	}
}

// TestClaimsLapseDeletesStoppedProject runs the claims.lapse job with a fake
// clock: a stopped project survives the grace period and is deleted after it,
// with project.deleted saying why.
func TestClaimsLapseDeletesStoppedProject(t *testing.T) {
	t.Parallel()

	project, _ := unclaimedProject(t)
	// Well before any other test's window, so the job's cut-off below
	// reaches this project alone.
	ended := time.Now().Add(-3 * time.Hour).UTC()
	setClaimWindowEnd(t, project.ID, ended)
	db := harness.EnsureServiceDB(t)

	inGrace := service.NewClaimsLapse(db).WithClock(func() time.Time { return ended.Add(domain.ClaimGrace - time.Minute) })
	require.NoError(t, inGrace.Perform(t.Context()))
	_, err := db.Statements().GetProjectByID(t.Context(), project.ID)
	require.NoError(t, err, "a stopped project lives out the grace period")

	lapsed := service.NewClaimsLapse(db).WithClock(func() time.Time { return ended.Add(domain.ClaimGrace + time.Minute) })
	require.NoError(t, lapsed.Perform(t.Context()))
	_, err = db.Statements().GetProjectByID(t.Context(), project.ID)
	var notFound *database.NoRowFoundError
	require.ErrorAs(t, err, &notFound)

	// Running it again deletes nothing and writes no second event.
	require.NoError(t, lapsed.Perform(t.Context()))

	opts := events.ListOptions(project.ID, 100)
	opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldEventType), string(domain.EventTypeProjectDeleted)))
	deleted, err := db.Statements().ListEvents(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, deleted.Items, 1)
	assert.JSONEq(t, `{"reason":"claim_window_lapsed"}`, string(deleted.Items[0].Payload))
}

// projectWithPrimaryOrigin creates a project that serves origin, for tests
// about something else than the claim: an anonymous createProject would
// refuse a public origin.
func projectWithPrimaryOrigin(t *testing.T, origin string) *domain.Project {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(),
		[]domain.Origin{{Pattern: origin, Kind: domain.OriginKindPrimary}}, true)
	require.NoError(t, err)
	return project
}
