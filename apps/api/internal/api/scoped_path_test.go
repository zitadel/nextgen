package api

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScopedPath(t *testing.T) {
	const p = "proj_01M97AR369CZ7DE2926434HH4H"
	for _, tc := range []struct {
		in, want, project string
		ok                bool
	}{
		{"/api/v1/projects/" + p + "/users", "/api/v1/users", p, true},
		{"/api/v1/projects/" + p + "/users/user_1/passkeys", "/api/v1/users/user_1/passkeys", p, true},
		{"/api/v1/projects/" + p + "/users/me", "/api/v1/users/me", p, true},
		{"/api/v1/projects/" + p + "/sessions/me/csrf", "/api/v1/sessions/me/csrf", p, true},
		{"/api/v1/projects/" + p + "/flows/flow_1/submit", "/api/v1/flows/flow_1/submit", p, true},
		{"/api/v1/projects/" + p + "/teams", "/api/v1/teams", p, true},
		{"/api/v1/projects/" + p, "", "", false},
		{"/api/v1/projects/" + p + "/members", "", "", false},
		{"/api/v1/projects/" + p + "/origins", "", "", false},
		{"/api/v1/projects/" + p + "/nope", "", "", false},
		{"/api/v1/projects/query", "", "", false},
		{"/api/v1/platform/me", "/api/v1/users/me", "", true},
		{"/api/v1/platform/me/personal_access_tokens", "/api/v1/users/me/personal_access_tokens", "", true},
		{"/api/v1/platform/projects", "/api/v1/projects", "", true},
		{"/api/v1/platform/projects/query", "/api/v1/projects/query", "", true},
		{"/api/v1/platform/projects/" + p, "/api/v1/projects/" + p, "", true},
		{"/api/v1/platform/projects/" + p + "/members", "/api/v1/projects/" + p + "/members", "", true},
		{"/api/v1/platform/projects/" + p + "/claim/status", "/api/v1/projects/" + p + "/claim/status", "", true},
		{"/api/v1/platform/projects/" + p + "/grants/asgn_1", "/api/v1/grants/asgn_1", p, true},
		{"/api/v1/platform/projects/" + p + "/invitations", "/api/v1/invitations", p, true},
		{"/api/v1/platform/invitations/accept", "/api/v1/invitations/accept", "", true},
		{"/api/v1/platform/search", "/api/v1/search", "", true},
		{"/api/v1/platform/teams/team_1", "/api/v1/teams/team_1", "proj_platform", true},
		{"/api/v1/platform/users", "", "", false},
		{"/api/v1/platformx", "", "", false},
		{"/api/v1/users", "", "", false},
	} {
		got, project, ok := scopedPath(tc.in)
		if got != tc.want || project != tc.project || ok != tc.ok {
			t.Errorf("scopedPath(%q) = (%q, %q, %v), want (%q, %q, %v)", tc.in, got, project, ok, tc.want, tc.project, tc.ok)
		}
	}
}

func TestScopedTargetSetsTheProjectParameter(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/projects/proj_a/schemas?project_id=proj_b&x=1", nil)
	target, project, ok := scopedTarget(r.URL)
	if !ok || project != "proj_a" || target.Path != "/api/v1/schemas" {
		t.Fatalf("scopedTarget = %v, %q, %v", target, project, ok)
	}
	if q := target.Query(); q.Get("project_id") != "proj_a" || q.Get("x") != "1" {
		t.Fatalf("query = %q", target.RawQuery)
	}
}

func TestSetBodyProject(t *testing.T) {
	for _, tc := range []struct {
		body, want string
		ok         bool
	}{
		{`{"purpose":"login"}`, `{"project_id":"proj_a","purpose":"login"}`, true},
		{`{"project_id":"proj_a","purpose":"login"}`, `{"project_id":"proj_a","purpose":"login"}`, true},
		{`{"project_id":"proj_b"}`, "", false},
		{`not json`, `not json`, true},
	} {
		r := httptest.NewRequest("POST", "/api/v1/flows", strings.NewReader(tc.body))
		ok := setBodyProject(r, "proj_a")
		if ok != tc.ok {
			t.Errorf("setBodyProject(%s) = %v", tc.body, ok)
			continue
		}
		if !ok {
			continue
		}
		got, _ := io.ReadAll(r.Body)
		if string(got) != tc.want {
			t.Errorf("body %s became %s, want %s", tc.body, got, tc.want)
		}
	}
}
