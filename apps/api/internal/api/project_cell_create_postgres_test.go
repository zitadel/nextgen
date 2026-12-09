//go:build postgres_integration

package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	v2postgres "github.com/zitadel/nextgen/internal/storage/dialect/postgres"
	"github.com/zitadel/nextgen/internal/storage/testdb"
)

// fakeCell stands in for a cell's server: it checks the control plane's
// signature on a create and an abandon, and answers as each test says.
type fakeCell struct {
	t   *testing.T
	cfg cell.Config

	mu        sync.Mutex
	creates   []string // project ids, one per create asked
	abandons  []string
	onCreate  func(attempt int, id string, req *api.CreateProjectRequest) (int, any)
	onAbandon func(id string) int
}

func (c *fakeCell) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	require.NoError(c.t, err)
	switch r.URL.Path {
	case "/api/v1/projects":
		id, err := c.cfg.VerifyCreate(r.Header.Get(cell.CreateHeader), time.Now(), body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		var req api.CreateProjectRequest
		require.NoError(c.t, json.Unmarshal(body, &req))
		c.mu.Lock()
		c.creates = append(c.creates, id)
		attempt := len(c.creates)
		c.mu.Unlock()
		status, answer := c.onCreate(attempt, id, &req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(answer)
	case cell.AbandonPath:
		if r.Header.Get(cell.AbandonHeader) == "" {
			http.Error(w, "unsigned", http.StatusUnauthorized)
			return
		}
		var in struct {
			ProjectID string `json:"project_id"`
		}
		require.NoError(c.t, json.Unmarshal(body, &in))
		c.mu.Lock()
		c.abandons = append(c.abandons, in.ProjectID)
		c.mu.Unlock()
		w.WriteHeader(c.onAbandon(in.ProjectID))
	default:
		http.NotFound(w, r)
	}
}

func (c *fakeCell) asked() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.creates...)
}

func createdAnswer(id string, req *api.CreateProjectRequest) any {
	return map[string]any{
		"id": id, "name": req.Name, "project_secret": "zsk_secret", "preview_secret": "zpk_secret",
		"origins": []any{}, "created_at": time.Now().UTC().Format(time.RFC3339Nano),
	}
}

// TestControlPlaneCreatesAProjectInACell drives the control plane's create
// across cells (D94) against a real registry in Postgres and a cell that
// answers as each case says: the reservation, the create in the cell, its
// retry, the activation, a refusal, a cell that answers too late and the
// sweeper that settles what a create left behind.
func TestControlPlaneCreatesAProjectInACell(t *testing.T) {
	ctx := context.Background()
	dsn, stop, err := testdb.PostgresDSN(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	dialect, err := v2postgres.DecodeConfig(dsn)
	require.NoError(t, err)
	dbPool, err := dialect.Connect(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = dbPool.Close(context.Background()) })
	require.NoError(t, dbPool.Migrate(ctx))
	pool, ok := dbPool.(service.Pool)
	require.True(t, ok)
	raw, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(raw.Close)

	const baseURL = "https://example.com/api/schemas"
	validator, err := domain.NewSchemaValidator(baseURL)
	require.NoError(t, err)
	projects := service.NewProjectService(service.NewPool(pool), baseURL, validator, nil, nil, map[string]*regexp.Regexp{})
	registry := projects.(service.ProjectRegistry)

	secret := []byte("hop-secret-for-the-create-test")
	setup := func(t *testing.T) (*Handler, *fakeCell, *cell.Runtime) {
		t.Helper()
		fake := &fakeCell{t: t, cfg: cell.Config{Self: "eu1", Secret: secret}}
		fake.onAbandon = func(string) int { return http.StatusNoContent }
		srv := httptest.NewServer(fake)
		t.Cleanup(srv.Close)
		rt := cell.New(cell.Config{Cells: []string{"eu1"}, Secret: secret, Directory: dsn, Bases: map[string]string{"eu1": srv.URL}})
		h := &Handler{projectService: projects}
		return h.WithCell(rt), fake, rt
	}
	request := func(name string) *api.CreateProjectRequest {
		return &api.CreateProjectRequest{Name: name, Residency: api.NewOptResidencyID("eu")}
	}
	entry := func(t *testing.T, id string) *domain.ProjectEntry {
		t.Helper()
		e, err := pool.Statements().GetProjectEntry(ctx, id)
		if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
			return nil
		}
		require.NoError(t, err)
		return e
	}
	cleanup := func(t *testing.T, fake *fakeCell) {
		t.Cleanup(func() {
			for _, id := range fake.asked() {
				_, _ = pool.Statements().DeleteProjectByID(context.Background(), id)
			}
		})
	}

	t.Run("the cell creates the project under the reserved id, and the entry turns active", func(t *testing.T) {
		h, fake, rt := setup(t)
		cleanup(t, fake)
		fake.onCreate = func(_ int, id string, req *api.CreateProjectRequest) (int, any) {
			e := entry(t, id)
			require.NotNil(t, e, "the id is reserved before the cell is asked")
			assert.Equal(t, domain.ProjectEntryReserving, e.State)
			return http.StatusCreated, createdAnswer(id, req)
		}
		res, err := h.CreateProject(ctx, request("Acme"))
		require.NoError(t, err)
		resp, ok := res.(*api.CreateProjectResponse)
		require.True(t, ok, "got %T", res)
		require.Len(t, fake.asked(), 1)
		assert.Equal(t, fake.asked()[0], resp.ID)
		assert.Equal(t, "zsk_secret", resp.ProjectSecret, "the cell's secrets reach the caller")
		assert.Equal(t, api.ResidencyID("eu"), resp.Residency.Or(""))

		e := entry(t, resp.ID)
		require.NotNil(t, e)
		assert.Equal(t, domain.ProjectEntryActive, e.State)
		assert.Equal(t, "eu1", e.Cell)
		assert.Equal(t, "EU", e.Jurisdiction)
		cellID, err := rt.Directory().Get(ctx, resp.ID)
		require.NoError(t, err)
		assert.Equal(t, "eu1", cellID, "the directory routes to it at once")
		project, err := pool.Statements().GetProjectByID(ctx, resp.ID)
		require.NoError(t, err)
		assert.Equal(t, "eu1", project.Cell, "it lists as the cell's project")
	})

	t.Run("a create the cell did not answer is asked again under the same id", func(t *testing.T) {
		h, fake, _ := setup(t)
		cleanup(t, fake)
		fake.onCreate = func(attempt int, id string, req *api.CreateProjectRequest) (int, any) {
			if attempt == 1 {
				return http.StatusBadGateway, map[string]any{"code": "edge", "message": "no answer"}
			}
			return http.StatusOK, createdAnswer(id, req)
		}
		res, err := h.CreateProject(ctx, request("Retried"))
		require.NoError(t, err)
		resp := res.(*api.CreateProjectResponse)
		asked := fake.asked()
		require.Len(t, asked, 2)
		assert.Equal(t, asked[0], asked[1], "the retry names the reserved id")
		assert.Equal(t, asked[0], resp.ID)
		assert.Equal(t, domain.ProjectEntryActive, entry(t, resp.ID).State)
	})

	t.Run("a refusal drops the reservation and reaches the caller as the cell gave it", func(t *testing.T) {
		h, fake, _ := setup(t)
		cleanup(t, fake)
		fake.onCreate = func(int, string, *api.CreateProjectRequest) (int, any) {
			return http.StatusBadRequest, map[string]any{"code": domain.ErrProjectNameInvalid().Code, "message": "the cell says no"}
		}
		_, err := h.CreateProject(ctx, request("Refused"))
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrProjectNameInvalid())
		require.Len(t, fake.asked(), 1, "a refusal is not asked again")
		assert.Nil(t, entry(t, fake.asked()[0]), "nothing is left reserved")
	})

	t.Run("a cell that never answers leaves the reservation to the sweeper", func(t *testing.T) {
		h, fake, rt := setup(t)
		cleanup(t, fake)
		fake.onCreate = func(int, string, *api.CreateProjectRequest) (int, any) {
			return http.StatusServiceUnavailable, map[string]any{"code": "cell.unavailable", "message": "down"}
		}
		_, err := h.CreateProject(ctx, request("Unanswered"))
		require.Error(t, err)
		assert.True(t, domain.IsServerFault(err), "the caller learns it failed: %v", err)
		asked := fake.asked()
		require.Len(t, asked, 2, "asked once more")
		id := asked[0]
		e := entry(t, id)
		require.NotNil(t, e, "the cell may have created it: the entry stays")
		assert.Equal(t, domain.ProjectEntryReserving, e.State)

		sweeper := NewProjectReservations(registry, rt)
		require.NoError(t, sweeper.Perform(ctx))
		assert.NotNil(t, entry(t, id), "a create in flight is left alone")
		_, err = raw.Exec(ctx, `UPDATE zitadel_nextgen.project_registry SET created_at = now() - interval '10 minutes' WHERE project_id = $1`, id)
		require.NoError(t, err)
		require.NoError(t, sweeper.Perform(ctx))
		fake.mu.Lock()
		abandons := append([]string(nil), fake.abandons...)
		fake.mu.Unlock()
		assert.Contains(t, abandons, id, "the cell is asked to remove what it may have made")
		assert.Nil(t, entry(t, id), "and the entry goes once it did")
	})

	t.Run("a cell that answers after the sweeper gave up does not activate the project", func(t *testing.T) {
		h, fake, _ := setup(t)
		cleanup(t, fake)
		fake.onCreate = func(_ int, id string, req *api.CreateProjectRequest) (int, any) {
			// The sweeper takes the reservation while the cell works.
			changed, err := registry.AbandonReservation(ctx, id)
			require.NoError(t, err)
			require.True(t, changed)
			return http.StatusCreated, createdAnswer(id, req)
		}
		_, err := h.CreateProject(ctx, request("Late"))
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrUnavailable(), "the caller is told to create it again")
		e := entry(t, fake.asked()[0])
		require.NotNil(t, e)
		assert.Equal(t, domain.ProjectEntryAbandoning, e.State, "the sweeper removes it from the cell")
	})
}
