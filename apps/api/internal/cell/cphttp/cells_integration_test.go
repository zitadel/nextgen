//go:build postgres_integration || sqlite_integration

package cphttp_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/jobs"
	"github.com/zitadel/nextgen/internal/service"
	storagedb "github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

var _ cphttp.CellCalls = (*service.CellCallService)(nil)
var _ service.PlatformSender = (*cphttp.Client)(nil)

// joinedCell is a cell that joined the test's platform: its id, and its
// clients, signed with its key.
type joinedCell struct {
	id     string
	signed *http.Client
	client *cphttp.Client
}

func (p *platform) joinedCell(opts ...cphttp.Option) joinedCell {
	p.t.Helper()
	cellID, token := p.addCell()
	keys := p.join(cellID, token)
	signed := cphttp.NewSignedClient(cellID, keys, p.server.Client().Transport)
	return joinedCell{id: cellID, signed: signed, client: cphttp.NewClient(p.server.URL, signed, opts...)}
}

// post sends v to path signed as c, and returns the status and the body.
func (c joinedCell) post(t *testing.T, url, path string, v any) (int, string) {
	t.Helper()
	body, err := json.Marshal(v)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url+path, bytes.NewReader(body))
	require.NoError(t, err)
	resp, err := c.signed.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// newCellProject mints the id of a project cellID holds, which the
// platform's database does not, and drops what the platform keeps of it when
// the test ends.
func (p *platform) newCellProject(cellID string) cell.ProjectSummary {
	p.t.Helper()
	id, err := p.db.Statements().NewManagedID(string(domain.ProjectIDPrefix(cellID)))
	require.NoError(p.t, err)
	p.t.Cleanup(func() {
		_, _ = p.db.Statements().DeleteProjectByID(context.Background(), id)
		_, _ = p.db.Statements().DeleteProjectRegistryEntry(context.Background(), id)
	})
	now := time.Now().UTC().Truncate(time.Millisecond)
	return cell.ProjectSummary{
		ProjectID: id, Name: "claimed " + rand.Text()[:6],
		Origins: []string{"https://app.example.com"}, OriginKinds: []string{"primary"},
		CreatedAt: now, UpdatedAt: now,
	}
}

// teamAdmin is a person of the platform who admins a team of it: their
// credential, and the team.
func (p *platform) teamAdmin() (credential, userID, teamID string) {
	p.t.Helper()
	ctx := p.t.Context()
	team, err := domain.NewTeam(p.projectID, "claimers "+rand.Text()[:6])
	require.NoError(p.t, err)
	require.NoError(p.t, p.db.Statements().CreateTeam(ctx, team))
	userID = "user_" + strings.ToLower(rand.Text())
	require.NoError(p.t, p.db.Statements().CreateAuthzAssignment(ctx, domain.NewTeamRoleAssignment(p.projectID, team.ID, userID, domain.ProjectRoleAdmin)))
	credential = "zpat_" + rand.Text()
	p.authority.people.Store(credential, userID)
	return credential, userID, team.ID
}

func callError(t *testing.T, err error) *cphttp.CallError {
	t.Helper()
	e, ok := errors.AsType[*cphttp.CallError](err)
	require.True(t, ok, "not the platform's refusal of the call: %v", err)
	return e
}

func requestAPIEvents(t *testing.T, p *platform) map[string]int {
	t.Helper()
	opts := events.ListOptions(p.projectID, 200)
	opts.Filter = storagedb.And(opts.Filter, storagedb.Equal(storagedb.Col(domain.EventFieldEventType), string(domain.EventTypeRequestAPI)))
	page, err := p.db.Statements().ListEvents(t.Context(), opts)
	require.NoError(t, err)
	seen := map[string]int{}
	for _, ev := range page.Items {
		seen[ev.ID]++
	}
	return seen
}

// TestTheCellsCalls runs a cell's calls about its projects against the
// platform's handlers, signed (ADR 103 §3, §4, §11).
func TestTheCellsCalls(t *testing.T) {
	require.NotEmpty(t, databases)
	for _, d := range databases {
		t.Run(d.name, func(t *testing.T) {
			p := newPlatform(t, d)
			home := p.joinedCell()
			other := p.joinedCell()
			ctx := t.Context()

			t.Run("authorize answers only for a project placed on the calling cell", func(t *testing.T) {
				summary := p.newCellProject(home.id)
				question := cell.AuthorizeRequest{Credential: "zpat_x", ProjectID: summary.ProjectID, Endpoint: cell.EndpointAPI}
				_, err := home.client.Authorize(ctx, question)
				require.NoError(t, err, "a project not claimed yet is placed on the cell its id names")

				status, body := other.post(t, p.server.URL, cell.PathAuthorize, question)
				assert.Equal(t, http.StatusForbidden, status, body)
				assert.Contains(t, body, cell.ErrCodeNotPlaced)
				_, err = other.client.Authorize(ctx, question)
				require.Error(t, err)
				assert.NotErrorIs(t, err, cell.ErrRefused, "a project of another cell is never a refused credential")

				status, body = home.post(t, p.server.URL, cell.PathAuthorize, cell.AuthorizeRequest{Credential: "zpat_x", ProjectID: p.projectID, Endpoint: cell.EndpointAPI})
				assert.Equal(t, http.StatusForbidden, status, "the platform's own project is on no cell: %s", body)

				answer, err := other.client.Authorize(ctx, cell.AuthorizeRequest{Credential: "zpat_x", Endpoint: cell.EndpointAPI})
				require.NoError(t, err, "a question naming no project gets the principal")
				assert.Equal(t, "user_1", answer.Principal.UserID)
				assert.Empty(t, answer.Grants)
				assert.Empty(t, answer.Principal.Teams)

				status, body = home.post(t, p.server.URL, cell.PathAuthorize, map[string]any{"credential": "zpat_x", "endpoint": "api", "user_id": "user_2"})
				assert.Equal(t, http.StatusBadRequest, status, "nothing about the caller is taken from the cell: %s", body)
			})

			t.Run("a refusal is kept 1 s on the cell", func(t *testing.T) {
				clock := newClock()
				cached := cphttp.NewClient(p.server.URL, home.signed, cphttp.WithCache(), cphttp.WithClock(clock.Now))
				question := cell.AuthorizeRequest{Credential: refusedCredential, Endpoint: cell.EndpointAPI}
				before := p.authority.asked.Load()
				for range 3 {
					_, err := cached.Authorize(ctx, question)
					require.ErrorIs(t, err, cell.ErrRefused)
				}
				assert.Equal(t, before+1, p.authority.asked.Load())
				clock.advance(cphttp.RefusalFor)
				_, err := cached.Authorize(ctx, question)
				require.ErrorIs(t, err, cell.ErrRefused)
				assert.Equal(t, before+2, p.authority.asked.Load())
			})

			t.Run("a claim is recorded once, for the cell's own project", func(t *testing.T) {
				summary := p.newCellProject(home.id)
				credential, _, teamID := p.teamAdmin()
				claim := cell.ClaimCompleteRequest{Credential: credential, TeamID: teamID, ClientAddress: "192.0.2.7", Project: summary}

				done, err := home.client.CompleteClaim(ctx, claim)
				require.NoError(t, err)
				assert.Equal(t, summary.ProjectID, done.ProjectID)
				assert.Equal(t, teamID, done.TeamID)

				entry, err := p.db.Statements().GetProjectRegistryEntry(ctx, summary.ProjectID)
				require.NoError(t, err)
				assert.Equal(t, home.id, entry.CellID)
				assert.Equal(t, teamID, entry.HoldingTeamID)
				assert.Equal(t, summary.Name, entry.Name)
				assert.Equal(t, []domain.Origin{{Pattern: "https://app.example.com", Kind: domain.OriginKindPrimary}}, entry.Origins)
				held, err := p.db.Statements().GetActiveOwningTeamGrant(ctx, summary.ProjectID)
				require.NoError(t, err)
				assert.Equal(t, teamID, held.PrincipalID)

				again, err := home.client.CompleteClaim(ctx, claim)
				require.NoError(t, err, "the same claim again answers as the first")
				assert.Equal(t, done.ClaimedAt.Unix(), again.ClaimedAt.Unix())

				otherCredential, _, otherTeam := p.teamAdmin()
				_, err = home.client.CompleteClaim(ctx, cell.ClaimCompleteRequest{Credential: otherCredential, TeamID: otherTeam, Project: summary})
				require.ErrorIs(t, err, domain.ErrProjectAlreadyClaimed(), "another team's claim")
				conflict, ok := errors.AsType[domain.Error](err)
				require.True(t, ok)
				assert.Equal(t, domain.ClaimConflictDetails{TeamID: teamID}, conflict.Details, "the 409 names the team that holds it")

				_, err = other.client.CompleteClaim(ctx, claim)
				e := callError(t, err)
				assert.Equal(t, http.StatusForbidden, e.Status)
				assert.Equal(t, cell.ErrCodeNotPlaced, e.Code, "a project whose id names another cell")

				// Once claimed, the registry places it: another cell is refused
				// its questions.
				status, _ := other.post(t, p.server.URL, cell.PathAuthorize, cell.AuthorizeRequest{Credential: credential, ProjectID: summary.ProjectID, Endpoint: cell.EndpointAPI})
				assert.Equal(t, http.StatusForbidden, status)
			})

			t.Run("a claim's credential is checked for the endpoint it arrived through", func(t *testing.T) {
				for _, tt := range []struct{ named, asked cell.Endpoint }{
					{named: cell.EndpointMCP, asked: cell.EndpointMCP},
					{named: cell.EndpointAPI, asked: cell.EndpointAPI},
					{named: "", asked: cell.EndpointAPI},
				} {
					credential, _, teamID := p.teamAdmin()
					_, err := home.client.CompleteClaimForTeam(ctx, cell.ClaimCompleteRequest{
						Credential: credential, Endpoint: tt.named, TeamID: teamID, Project: p.newCellProject(home.id),
					})
					require.NoError(t, err, tt.named)
					assert.Equal(t, tt.asked, p.authority.endpoint.Load(), tt.named)
				}

				credential, _, teamID := p.teamAdmin()
				before := p.authority.asked.Load()
				status, body := home.post(t, p.server.URL, cell.PathClaimComplete, cell.ClaimCompleteRequest{
					Credential: credential, Endpoint: "console", TeamID: teamID, Project: p.newCellProject(home.id),
				})
				assert.Equal(t, http.StatusBadRequest, status, body)
				assert.Equal(t, before, p.authority.asked.Load(), "an unknown endpoint is asked about nowhere")
			})

			t.Run("a claim is refused for a credential, or a team, the person may not use", func(t *testing.T) {
				summary := p.newCellProject(home.id)
				_, _, teamID := p.teamAdmin()
				_, err := home.client.CompleteClaim(ctx, cell.ClaimCompleteRequest{Credential: refusedCredential, TeamID: teamID, Project: summary})
				require.ErrorIs(t, err, cell.ErrRefused)

				credential, _, _ := p.teamAdmin()
				_, err = home.client.CompleteClaimForTeam(ctx, cell.ClaimCompleteRequest{Credential: credential, TeamID: teamID, Project: summary})
				require.ErrorIs(t, err, domain.ErrTeamNotFound(), "a team the person is no member of is not found, so they learn nothing of it")

				_, err = p.db.Statements().GetProjectRegistryEntry(ctx, summary.ProjectID)
				assert.Error(t, err, "nothing was recorded")
			})

			t.Run("the outbox delivers once the platform is back, and nothing twice", func(t *testing.T) {
				summary := p.newCellProject(home.id)
				credential, _, teamID := p.teamAdmin()
				_, err := home.client.CompleteClaim(ctx, cell.ClaimCompleteRequest{Credential: credential, TeamID: teamID, Project: summary})
				require.NoError(t, err)

				stmts := p.db.Statements()
				renamed := &domain.Project{
					ID: summary.ProjectID, Name: "renamed", CreatedAt: summary.CreatedAt, UpdatedAt: summary.UpdatedAt.Add(time.Second),
					Origins: []domain.Origin{{Pattern: "https://preview.example.com", Kind: domain.OriginKindPreview}},
				}
				require.NoError(t, service.EnqueueProjectSummary(ctx, stmts, renamed, time.Now()))
				var sent []string
				for range 3 {
					ev := &domain.Event{
						ProjectID: p.projectID, EventType: domain.EventTypeRequestAPI, Category: domain.EventCategoryRequest,
						OccurredAt: time.Now().Add(-time.Minute), Payload: json.RawMessage(`{"operation_id":"getProject","method":"GET","status":200}`),
					}
					require.NoError(t, service.EnqueuePlatformEvent(ctx, stmts, ev))
					sent = append(sent, ev.ID)
				}

				clock := newClock()
				sender := service.NewCellOutboxSenderWithClock(p.db, home.client, clock.Now)
				p.down.Store(true)
				require.NoError(t, sender.Perform(ctx), "a platform that is down fails no run")
				due, err := stmts.ListDueCellOutbox(ctx, clock.Now().Add(time.Hour), 100)
				require.NoError(t, err)
				require.Len(t, due, 4, "everything waits")
				assert.Equal(t, 1, due[0].Attempts, "the first call failed and waits")

				p.down.Store(false)
				require.NoError(t, stmts.EnqueueCellOutbox(ctx, mustItem(t, domain.CellOutboxDeletion, summary.ProjectID, cell.ProjectDeletion{ProjectID: summary.ProjectID, DeletedAt: time.Now()})))
				clock.advance(time.Minute)
				require.NoError(t, sender.Perform(ctx))
				due, err = stmts.ListDueCellOutbox(ctx, clock.Now().Add(time.Hour), 100)
				require.NoError(t, err)
				assert.Empty(t, due, "the platform took every call")

				_, err = stmts.GetProjectRegistryEntry(ctx, summary.ProjectID)
				assert.Error(t, err, "the deletion dropped the registry entry")
				_, err = stmts.GetActiveOwningTeamGrant(ctx, summary.ProjectID)
				assert.Error(t, err, "and the team's hold")
				_, err = stmts.GetProjectByID(ctx, summary.ProjectID)
				assert.Error(t, err, "and the platform's placeholder of the project")

				stored := requestAPIEvents(t, p)
				for _, id := range sent {
					assert.Equal(t, 1, stored[id], "event %s", id)
				}
				// The same batch again, as after a lost answer, stores nothing new.
				var again []cell.Event
				for _, id := range sent {
					again = append(again, cell.Event{ID: id, Type: string(domain.EventTypeRequestAPI), ProjectID: p.projectID, OccurredAt: time.Now(), Payload: json.RawMessage(`{}`)})
				}
				require.NoError(t, home.client.SendEvents(ctx, again))
				stored = requestAPIEvents(t, p)
				for _, id := range sent {
					assert.Equal(t, 1, stored[id], "event %s", id)
				}
				require.NoError(t, sender.Perform(ctx))
			})

			t.Run("the outbox is sent by a job of the jobs engine", func(t *testing.T) {
				ev := &domain.Event{
					ProjectID: p.projectID, EventType: domain.EventTypeRequestAPI, Category: domain.EventCategoryRequest,
					OccurredAt: time.Now(), Payload: json.RawMessage(`{"operation_id":"getProject","method":"GET","status":200}`),
				}
				require.NoError(t, service.EnqueuePlatformEvent(ctx, p.db.Statements(), ev))

				engine := jobs.New(jobs.PoolTransactor(p.db), jobs.Config{})
				sender := service.NewCellOutboxSender(p.db, home.client)
				require.NoError(t, engine.RegisterWorker("cell-outbox", service.JobNameCellOutbox, func(ctx context.Context, _ jobs.Work) error {
					return sender.Perform(ctx)
				}, jobs.WorkerOpts{}))
				require.NoError(t, p.db.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
					_, err := tx.Statements().SetPeriodic(ctx, service.JobNameCellOutbox, time.Second, domain.PeriodicOpts{})
					return err
				}))
				require.Eventually(t, func() bool {
					_, err := engine.RunDueOnce(ctx, 10)
					require.NoError(t, err)
					return requestAPIEvents(t, p)[ev.ID] == 1
				}, 10*time.Second, 200*time.Millisecond)
			})

			t.Run("a summary updates the registry, newest first, from the project's cell", func(t *testing.T) {
				summary := p.newCellProject(home.id)
				credential, _, teamID := p.teamAdmin()
				_, err := home.client.CompleteClaim(ctx, cell.ClaimCompleteRequest{Credential: credential, TeamID: teamID, Project: summary})
				require.NoError(t, err)

				newer := summary
				newer.Name, newer.UpdatedAt = "newer", summary.UpdatedAt.Add(time.Second)
				require.NoError(t, home.client.SendSummary(ctx, newer))
				older := summary
				older.Name, older.UpdatedAt = "older", summary.UpdatedAt.Add(-time.Second)
				require.NoError(t, home.client.SendSummary(ctx, older))
				entry, err := p.db.Statements().GetProjectRegistryEntry(ctx, summary.ProjectID)
				require.NoError(t, err)
				assert.Equal(t, "newer", entry.Name)

				assert.Equal(t, http.StatusForbidden, callError(t, other.client.SendSummary(ctx, newer)).Status)
				assert.Equal(t, http.StatusForbidden, callError(t, other.client.SendDeletion(ctx, cell.ProjectDeletion{ProjectID: summary.ProjectID})).Status)
				_, err = p.db.Statements().GetProjectRegistryEntry(ctx, summary.ProjectID)
				require.NoError(t, err, "another cell deletes nothing")
			})

			t.Run("events are only request.api events of the platform's people", func(t *testing.T) {
				id, err := p.db.Statements().NewManagedID(string(domain.PrefixEvent))
				require.NoError(t, err)
				for name, ev := range map[string]cell.Event{
					"another type":    {ID: id, Type: "user.created", ProjectID: p.projectID, Payload: json.RawMessage(`{}`)},
					"another project": {ID: id, Type: string(domain.EventTypeRequestAPI), ProjectID: "proj_" + home.id + "_x", Payload: json.RawMessage(`{}`)},
					"no id":           {Type: string(domain.EventTypeRequestAPI), ProjectID: p.projectID, Payload: json.RawMessage(`{}`)},
				} {
					assert.Equal(t, http.StatusBadRequest, callError(t, home.client.SendEvents(ctx, []cell.Event{ev})).Status, name)
				}
			})
		})
	}
}

func mustItem(t *testing.T, kind domain.CellOutboxKind, projectID string, payload any) *domain.CellOutboxItem {
	t.Helper()
	item, err := domain.NewCellOutboxItem(kind, projectID, projectID, payload, time.Now())
	require.NoError(t, err)
	return item
}
