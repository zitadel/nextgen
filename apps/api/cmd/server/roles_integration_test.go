//go:build sqlite_integration

package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zotel"
	"github.com/zitadel/nextgen/internal/service"
)

// startRole starts a server of the role env names on a SQLite database of its
// own, as the server command would, and serves it at a test server.
func startRole(t *testing.T, env map[string]string) (*app, *httptest.Server) {
	t.Helper()
	return startRoleWith(t, env, nil)
}

// startRoleWith is startRole with wrap, when set, in front of the server's
// handler.
func startRoleWith(t *testing.T, env map[string]string, wrap func(http.Handler) http.Handler) (*app, *httptest.Server) {
	t.Helper()
	dataDir := env["NEXTGEN_SERVER_DATA_DIR"]
	if dataDir == "" {
		dataDir = t.TempDir()
	}
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)
	t.Setenv("NEXTGEN_SERVER_CONSOLE_ENABLED", "false")
	for _, key := range []string{"NEXTGEN_ROLE", "NEXTGEN_CELL_ID", "NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT", "NEXTGEN_CELL_PLATFORM_URL", "NEXTGEN_CELL_JOIN_TOKEN"} {
		t.Setenv(key, env[key])
	}
	pats := env["NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED"]
	if pats == "" {
		pats = "false"
	}
	t.Setenv("NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED", pats)
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))
	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	sfs := &ShutdownFuncs{}
	telemetry, err := zotel.NewOtelMetrics(ctx, zotel.MetricsConfig{ServiceName: "test"})
	require.NoError(t, err)
	sfs.Add(telemetry.Shutdown)
	a, err := startApp(ctx, cfg, nil, phases{migrate: true, seed: true, serve: true}, telemetry, sfs)
	require.NoError(t, err)
	handler := a.handler
	if wrap != nil {
		handler = wrap(handler)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		server.Close()
		cancel()
		a.close()
		_ = sfs.Exec(context.Background())
	})
	return a, server
}

type answer struct {
	status int
	body   map[string]any
	// location is the Location header, for a client that follows none.
	location string
}

func (a answer) misdirectedTo() map[string]any {
	details, _ := a.body["details"].(map[string]any)
	inner, _ := details["details"].(map[string]any)
	return inner
}

func call(t *testing.T, server *httptest.Server, method, path, bearer, body string) answer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	got := answer{status: resp.StatusCode, location: resp.Header.Get("Location")}
	_ = json.Unmarshal(raw, &got.body)
	return got
}

type createdProject struct {
	ID            string `json:"id"`
	ProjectSecret string `json:"project_secret"`
}

func createProject(t *testing.T, server *httptest.Server) createdProject {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/api/v1/projects",
		strings.NewReader(`{"name":"a project","seed_defaults":false}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var project createdProject
	require.NoError(t, json.Unmarshal(raw, &project))
	return project
}

// ADR 103 §1, §8, §10: a platform runs its built-in cell eu1 beside it and a
// remote cell us1 joins it with a join token. Each cell serves its own
// projects; a cell answers another cell's project 421 naming it, and an id of
// no cell 404; the platform's paths are the platform's alone. Both cells ask
// the platform about a platform credential over the signed contract, eu1 in
// memory.
func TestAPlatformWithItsBuiltInCellAndARemoteCell(t *testing.T) {
	ctx := t.Context()
	platform, platformServer := startRole(t, map[string]string{
		"NEXTGEN_ROLE":                       "platform",
		"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT": "true",
	})

	cells := service.NewCellService(platform.db, domain.PlatformProjectID)
	enrolled, err := cells.List(ctx)
	require.NoError(t, err)
	require.Len(t, enrolled, 1)
	assert.Equal(t, DefaultBuiltinCellID, enrolled[0].ID)
	assert.Equal(t, cell.CellActive, enrolled[0].State, "the built-in cell joined the platform as a remote cell does")

	_, joinToken, err := cells.Create(ctx, "us1", "us", "https://us1.example.com")
	require.NoError(t, err)
	us1, us1Server := startRole(t, map[string]string{
		"NEXTGEN_ROLE":              "cell",
		"NEXTGEN_CELL_ID":           "us1",
		"NEXTGEN_CELL_PLATFORM_URL": platformServer.URL,
		"NEXTGEN_CELL_JOIN_TOKEN":   joinToken,
	})
	enrolled, err = cells.List(ctx)
	require.NoError(t, err)
	require.Len(t, enrolled, 2)
	assert.Equal(t, cell.CellActive, enrolled[1].State, "us1 joined with its token")

	eu1Project := createProject(t, platformServer)
	us1Project := createProject(t, us1Server)
	require.True(t, strings.HasPrefix(eu1Project.ID, "proj_eu1_"), eu1Project.ID)
	require.True(t, strings.HasPrefix(us1Project.ID, "proj_us1_"), us1Project.ID)

	t.Run("each cell serves its own projects", func(t *testing.T) {
		got := call(t, platformServer, http.MethodGet, "/api/v1/projects/"+eu1Project.ID, eu1Project.ProjectSecret, "")
		assert.Equal(t, http.StatusOK, got.status, got.body)
		assert.Equal(t, eu1Project.ID, got.body["id"])
		got = call(t, us1Server, http.MethodGet, "/api/v1/projects/"+us1Project.ID, us1Project.ProjectSecret, "")
		assert.Equal(t, http.StatusOK, got.status, got.body)
		assert.Equal(t, us1Project.ID, got.body["id"])
	})

	t.Run("another cell's project is misdirected, naming its cell", func(t *testing.T) {
		got := call(t, us1Server, http.MethodGet, "/api/v1/projects/"+eu1Project.ID, eu1Project.ProjectSecret, "")
		assert.Equal(t, http.StatusMisdirectedRequest, got.status, got.body)
		assert.Equal(t, cell.ErrCodeMisdirected, got.body["code"])
		assert.Equal(t, map[string]any{"served_by": "cell", "cell_id": "eu1"}, got.misdirectedTo())

		got = call(t, platformServer, http.MethodGet, "/api/v1/projects/"+us1Project.ID+"/users/query", us1Project.ProjectSecret, "")
		assert.Equal(t, http.StatusMisdirectedRequest, got.status, got.body)
		assert.Equal(t, map[string]any{"served_by": "cell", "cell_id": "us1"}, got.misdirectedTo())
	})

	t.Run("an id of no cell is not found", func(t *testing.T) {
		for _, server := range []*httptest.Server{platformServer, us1Server} {
			got := call(t, server, http.MethodGet, "/api/v1/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "", "")
			assert.Equal(t, http.StatusNotFound, got.status, got.body)
			assert.Equal(t, domain.ErrRequestNotFound().Code, got.body["code"])
		}
	})

	t.Run("the platform's paths are served by the platform alone", func(t *testing.T) {
		for _, path := range []string{
			"/api/v1/platform/cells",
			"/api/v1/projects/query",
			"/api/v1/projects/" + us1Project.ID + "/members",
			"/api/v1/mcp",
			"/_cp/v1/authorize",
		} {
			method := http.MethodGet
			if path == "/api/v1/projects/query" || path == "/_cp/v1/authorize" || path == "/api/v1/mcp" {
				method = http.MethodPost
			}
			got := call(t, us1Server, method, path, "", "{}")
			assert.Equal(t, http.StatusMisdirectedRequest, got.status, path)
			assert.Equal(t, map[string]any{"served_by": "platform"}, got.misdirectedTo(), path)

			got = call(t, platformServer, method, path, "", "{}")
			assert.NotEqual(t, http.StatusMisdirectedRequest, got.status, path)
			assert.NotEqual(t, http.StatusNotFound, got.status, path)
		}
	})

	t.Run("each cell asks the platform about a platform credential, signed", func(t *testing.T) {
		// The platform answers no: 401. A cell that could not ask would
		// answer 503 platform.unavailable instead.
		got := call(t, platformServer, http.MethodGet, "/api/v1/projects/"+eu1Project.ID, "zpat_notatoken", "")
		assert.Equal(t, http.StatusUnauthorized, got.status, got.body)
		got = call(t, us1Server, http.MethodGet, "/api/v1/projects/"+us1Project.ID, "zpat_notatoken", "")
		assert.Equal(t, http.StatusUnauthorized, got.status, got.body)
	})

	t.Run("a cell's outbox reaches the platform", func(t *testing.T) {
		got := call(t, us1Server, http.MethodPatch, "/api/v1/projects/"+us1Project.ID, us1Project.ProjectSecret, `{"name":"renamed"}`)
		require.Equal(t, http.StatusOK, got.status, got.body)
		pending := func() int {
			items, err := us1.db.Statements().ListDueCellOutbox(ctx, time.Now().Add(time.Hour), 10)
			require.NoError(t, err)
			return len(items)
		}
		require.Equal(t, 1, pending(), "the summary waits in the outbox")
		require.Eventually(t, func() bool {
			_, err := us1.jobs.RunDueOnce(ctx, 10)
			require.NoError(t, err)
			return pending() == 0
		}, 20*time.Second, 200*time.Millisecond, "the platform took the summary")
	})
}
