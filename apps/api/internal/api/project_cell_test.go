package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

type refusalBody struct {
	Code    string `json:"code"`
	Details struct {
		Details domain.MisdirectedDetails `json:"details"`
	} `json:"details"`
}

// ADR 103 §11: a project path names a project of the server's cell. One whose
// id names another cell, or none, is a path nothing serves, read from the id
// before anything looks it up; the platform project is no cell's.
func TestAProjectPathOfAnotherCellIsNotFound(t *testing.T) {
	t.Parallel()
	var served []string
	handler := WithToolPathProjects(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		project, _ := PathProject(r.Context())
		served = append(served, project)
	}), "proj_platform", ProjectPlacement{Cell: "eu1"})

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
		var body refusalBody
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), path)
		assert.Equal(t, domain.ErrRequestNotFound().Code, body.Code, path)
	}
	assert.ElementsMatch(t, []string{"proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5", "proj_platform"}, served)
}

// ADR 103 §8: in a deployment with cells, a cell answers an id of another cell
// 421 cell.misdirected naming that cell; an id of no cell stays 404. The
// platform serves a project's access for a project of any cell.
func TestAProjectPathOfAnotherCellIsMisdirected(t *testing.T) {
	t.Parallel()
	const us1Project = "/api/v1/projects/proj_us1_01KWH1P4MYS7F0N9WD3P2E4YM5"
	serve := func(placement ProjectPlacement, method, path string) *httptest.ResponseRecorder {
		handler := WithToolPathProjects(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		}), "proj_platform", placement)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}
	cellOf := ProjectPlacement{Cell: "eu1", Misdirect: true}
	platform := ProjectPlacement{Cell: "eu1", Misdirect: true, Platform: true}

	rec := serve(cellOf, http.MethodGet, us1Project)
	require.Equal(t, http.StatusMisdirectedRequest, rec.Code)
	var body refusalBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, cell.ErrCodeMisdirected, body.Code)
	assert.Equal(t, domain.MisdirectedDetails{ServedBy: domain.ServedByCell, CellID: "us1"}, body.Details.Details)

	assert.Equal(t, http.StatusNotFound, serve(cellOf, http.MethodGet, "/api/v1/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5").Code)
	assert.Equal(t, http.StatusTeapot, serve(cellOf, http.MethodGet, "/api/v1/projects/proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5").Code)
	assert.Equal(t, http.StatusMisdirectedRequest, serve(cellOf, http.MethodPost, us1Project+"/role_assignments/query").Code,
		"a cell serves no project's access")

	assert.Equal(t, http.StatusTeapot, serve(platform, http.MethodPost, us1Project+"/role_assignments/query").Code)
	assert.Equal(t, http.StatusTeapot, serve(platform, http.MethodGet, us1Project+"/members").Code)
	assert.Equal(t, http.StatusMisdirectedRequest, serve(platform, http.MethodGet, us1Project+"/users/query").Code,
		"the platform's tools serve another cell's project data nowhere")
	assert.Equal(t, http.StatusNotFound, serve(platform, http.MethodGet, "/api/v1/projects/proj_x/members").Code)
}

func TestProjectCellRefusal(t *testing.T) {
	t.Parallel()
	local := ProjectPlacement{Cell: "local"}
	require.NoError(t, projectCellRefusal("proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5", local, false))
	require.NoError(t, projectCellRefusal(domain.PlatformProjectID, local, false), "the platform project is no cell's")
	require.ErrorIs(t, projectCellRefusal("proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5", local, false), domain.ErrRequestNotFound(),
		"an `all` server is alone: another cell's project is nowhere it knows of")
	require.NoError(t, projectCellRefusal("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", local, false),
		"an upgraded `all` server holds the projects a release before cells created")
	require.ErrorIs(t, projectCellRefusal("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", ProjectPlacement{Cell: "eu1"}, false), domain.ErrRequestNotFound(),
		"no other cell holds them")
	require.ErrorIs(t, projectCellRefusal("proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5", ProjectPlacement{}, false), domain.ErrRequestNotFound(),
		"a server with no cell holds no project")
	require.ErrorIs(t, projectCellRefusal("proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5", ProjectPlacement{Cell: "us1", Misdirect: true}, false),
		domain.ErrCellMisdirected())
	require.ErrorIs(t, projectCellRefusal("proj_01KWH1P4MYS7F0N9WD3P2E4YM5", ProjectPlacement{Cell: "us1", Misdirect: true}, false),
		domain.ErrRequestNotFound())
	assert.Equal(t, cell.ErrCodeMisdirected, domain.ErrCellMisdirected().Code)
}

func TestSideOfPath(t *testing.T) {
	t.Parallel()
	const p = "proj_eu1_01KWH1P4MYS7F0N9WD3P2E4YM5"
	for path, want := range map[string]Side{
		"/api/v1/platform":                                   SidePlatform,
		"/api/v1/platform/users/query":                       SidePlatform,
		"/api/v1/platform/cells":                             SidePlatform,
		"/api/v1/projects/query":                             SidePlatform,
		"/api/v1/mcp":                                        SidePlatform,
		"/api/v1/mcp/x/all/readonly":                         SidePlatform,
		"/api/v1/projects/" + p + "/role_assignments":        SidePlatform,
		"/api/v1/projects/" + p + "/members/user_1":          SidePlatform,
		"/api/v1/projects/" + p + "/invitations":             SidePlatform,
		"/api/v1/projects/proj_platform/users":               SidePlatform,
		"/projects/" + p + "/members":                        SidePlatform,
		"/platform/users":                                    SidePlatform,
		"/_cp/v1/authorize":                                  SidePlatform,
		"/oauth/token":                                       SidePlatform,
		"/.well-known/openid-configuration":                  SidePlatform,
		"/.well-known/oauth-protected-resource/api/v1/mcp":   SidePlatform,
		"/api/v1/projects":                                   SideCell,
		"/api/v1/projects/" + p:                              SideCell,
		"/api/v1/projects/" + p + "/users/query":             SideCell,
		"/api/v1/projects/" + p + "/membersx":                SideCell,
		"/api/v1/projects/" + p + "/claim":                   SideCell,
		"/api/v1/projects/" + p + "/flows":                   SideCell,
		"/api/v1/projects/%70roj_platform/users":             SidePlatform,
		"/projects/" + p + "/users":                          SideCell,
		"/oauth/" + p + "/token":                             SideCell,
		"/oauth/" + p + "/.well-known/openid-configuration":  SideCell,
		"/.well-known/oauth-authorization-server/oauth/" + p: SideCell,
		"/api/v1/livez":                                      SideAny,
		"/livez":                                             SideAny,
		"/readyz":                                            SideAny,
		"/api/v1/openapi.json":                               SideAny,
		"/cron/jobs":                                         SideAny,
		"/csp-report":                                        SideAny,
		"/api/v1/platformx":                                  SideAny,
		"/nothing/here":                                      SideAny,
	} {
		assert.Equal(t, want, SideOfPath(path), path)
	}
}

// A search naming a project is served by that project's cell, which holds
// what it searches; any other search, and every other request, is its
// path's side.
func TestSideOfRequest(t *testing.T) {
	t.Parallel()
	const p = "proj_us1_01KWH1P4MYS7F0N9WD3P2E4YM5"
	for target, want := range map[string]Side{
		// A project's search is served at its own path; one naming the
		// project in its query is the platform's, which answers 421.
		"/api/v1/projects/" + p + "/search":                         SideCell,
		"/projects/" + p + "/search":                                SideCell,
		"/api/v1/platform/search?project_id=" + p:                   SidePlatform,
		"/platform/search?project_id=" + p + "&limit_per_type=3":    SidePlatform,
		"/api/v1/platform/search":                                   SidePlatform,
		"/api/v1/platform/search?project_id=proj_platform":          SidePlatform,
		"/api/v1/platform/search?project_id=team_1":                 SidePlatform,
		"/api/v1/platform/users/query?project_id=" + p:              SidePlatform,
		"/api/v1/projects/" + p + "/users?project_id=proj_platform": SideCell,
	} {
		assert.Equal(t, want, SideOfRequest(httptest.NewRequest(http.MethodPost, target, nil)), target)
	}

	// A secret of a cell's project takes its access and its own list to its
	// cell, until the cell forwards it with its word.
	sealed := func(project string) string {
		return "Bearer " + base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"dir","enc":"A256GCM","zitadel_project":"`+project+`"}`)) + "..iv.ct.tag"
	}
	prefixed := func(cellID, project string) string {
		return "Bearer zs_" + cellID + "_" + strings.TrimPrefix(sealed(project), "Bearer ")
	}
	for _, tc := range []struct {
		target, bearer, vouch string
		want                  Side
	}{
		{"/api/v1/projects/" + p + "/members", sealed(p), "", SideCell},
		{"/projects/" + p + "/role_assignments/query", sealed(p), "", SideCell},
		{"/api/v1/projects/" + p + "/invitations/inv_1", sealed(p), "", SideCell},
		{"/api/v1/projects/query", sealed(p), "", SideCell},
		{"/api/v1/projects/proj_eu1_01J/members", sealed(p), "", SideCell},
		{"/api/v1/projects/" + p + "/members", sealed(p), "e30", SidePlatform},
		{"/api/v1/projects/query", sealed(p), "e30", SidePlatform},
		{"/api/v1/projects/" + p + "/members", sealed("proj_platform"), "", SidePlatform},
		{"/api/v1/projects/" + p + "/members", "Bearer zpat_x", "", SidePlatform},
		{"/api/v1/projects/" + p + "/members", "Bearer a.b.c", "", SidePlatform},
		{"/api/v1/projects/query", sealed("proj_platform"), "", SidePlatform},
		{"/api/v1/projects/query/members", sealed(p), "", SidePlatform},
		{"/api/v1/platform/users/me", sealed(p), "", SidePlatform},
		// The same with the cell's prefix (ADR 103 §8): read past it, held to it.
		{"/api/v1/projects/" + p + "/members", prefixed("us1", p), "", SideCell},
		{"/api/v1/projects/query", prefixed("us1", p), "", SideCell},
		{"/api/v1/projects/" + p + "/members", prefixed("eu1", p), "", SidePlatform},
		{"/api/v1/projects/query", prefixed("us1", "proj_platform"), "", SidePlatform},
		// A secret's search naming no project searches its own, on its cell.
		{"/api/v1/platform/search", prefixed("us1", p), "", SideCell},
		{"/platform/search", sealed(p), "", SideCell},
		{"/api/v1/platform/search?project_id=" + p, prefixed("us1", p), "", SidePlatform},
		{"/api/v1/platform/search", sealed("proj_platform"), "", SidePlatform},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		req.Header.Set("Authorization", tc.bearer)
		if tc.vouch != "" {
			req.Header.Set(cell.VouchHeader, tc.vouch)
		}
		assert.Equal(t, tc.want, SideOfRequest(req), "%s %s vouched=%v", tc.target, tc.bearer, tc.vouch != "")
	}
}

// A server of one side answers the other side's paths 421, saying who serves
// them, before anything else reads the request.
func TestServeSideRefusesTheOtherSide(t *testing.T) {
	t.Parallel()
	sideOf := func(r *http.Request) Side { return SideOfPath(r.URL.EscapedPath()) }
	same := func(h http.Handler) http.Handler { return h }
	served := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	answer := func(serves Side, path string, accept string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		ServeSide(serves, sideOf, same, served).ServeHTTP(rec, req)
		return rec
	}

	rec := answer(SideCell, "/api/v1/platform/users/query", "text/html")
	require.Equal(t, http.StatusMisdirectedRequest, rec.Code)
	var body refusalBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "an API path answers the envelope, even to a browser")
	assert.Equal(t, domain.MisdirectedDetails{ServedBy: domain.ServedByPlatform}, body.Details.Details)

	rec = answer(SidePlatform, "/api/v1/projects", "")
	require.Equal(t, http.StatusMisdirectedRequest, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, domain.ServedByCell, body.Details.Details.ServedBy)

	rec = answer(SideCell, "/oauth/authorize", "text/html")
	assert.Equal(t, http.StatusMisdirectedRequest, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html", "a browser outside the API gets the page")

	assert.Equal(t, http.StatusTeapot, answer(SideCell, "/api/v1/projects", "").Code)
	assert.Equal(t, http.StatusTeapot, answer(SideCell, "/livez", "").Code)
	assert.Equal(t, http.StatusTeapot, answer(SidePlatform, "/api/v1/platform/users/query", "").Code)
	assert.Equal(t, http.StatusTeapot, answer(SideAny, "/api/v1/platform/users/query", "").Code, "`all` serves everything")
}
