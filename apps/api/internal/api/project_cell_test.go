package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// ADR 103 §11: a project path names a project of the server's cell. One whose
// id names another cell, or none, is a path nothing serves, read from the id
// before anything looks it up; the platform project is no cell's.
func TestAProjectPathOfAnotherCellIsNotFound(t *testing.T) {
	t.Parallel()
	var served []string
	handler := WithToolPathProjects(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		project, _ := PathProject(r.Context())
		served = append(served, project)
	}), "proj_platform", "eu1")

	for path, want := range map[string]int{
		"/api/v1/projects/proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5/users/query": http.StatusOK,
		"/api/v1/projects/proj_us1_01KWH1P4MYS7F0N9WD3P2E4YM5/users/query": http.StatusNotFound,
		"/api/v1/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/users/query":     http.StatusNotFound,
		"/api/v1/projects/proj_eu1_/users/query":                           http.StatusNotFound,
		"/api/v1/projects/proj_EU1_01KWH1P4MYS7F0N9WD3P2E4YM5/users/query": http.StatusNotFound,
		"/api/v1/projects/user_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5/users/query": http.StatusNotFound,
		"/api/v1/platform/users/query":                                     http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		require.Equal(t, want, rec.Code, path)
		if want != http.StatusNotFound {
			continue
		}
		var body struct {
			Code string `json:"code"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), path)
		assert.Equal(t, domain.ErrRequestNotFound().Code, body.Code, path)
	}
	assert.ElementsMatch(t, []string{"proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5", "proj_platform"}, served)
}

func TestProjectCellRefusal(t *testing.T) {
	t.Parallel()
	require.NoError(t, projectCellRefusal("proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5", "local"))
	require.NoError(t, projectCellRefusal(domain.PlatformProjectID, "local"), "the platform project is no cell's")
	require.ErrorIs(t, projectCellRefusal("proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5", "local"), domain.ErrRequestNotFound())
	require.NoError(t, projectCellRefusal("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "local"),
		"an upgraded `all` server holds the projects a release before cells created")
	require.ErrorIs(t, projectCellRefusal("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", "eu1"), domain.ErrRequestNotFound(),
		"no other cell holds them")
	require.ErrorIs(t, projectCellRefusal("proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5", ""), domain.ErrRequestNotFound(),
		"a server with no cell holds no project")
}
