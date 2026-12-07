package cell

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMintFlowIDNamesTheCell(t *testing.T) {
	cell := Config{Self: "eu1", Cells: []string{"eu1", "us1"}}
	id := cell.MintFlowID("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7")
	if id != "flow_eu1_01KWH8Q5NZT7F0N9WD3P2E4YM7" {
		t.Fatalf("MintFlowID = %q", id)
	}
	if got, ok := FlowCell(id); !ok || got != "eu1" {
		t.Fatalf("FlowCell(%q) = %q, %v", id, got, ok)
	}
	if got := (Config{}).MintFlowID("flow_01KWH8Q5NZT7F0N9WD3P2E4YM7"); got != "flow_01KWH8Q5NZT7F0N9WD3P2E4YM7" {
		t.Fatalf("off a cell MintFlowID = %q", got)
	}
	for _, id := range []string{"flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", "flow_eu1_", "sess_eu1_x", "flow__x"} {
		if c, ok := FlowCell(id); ok {
			t.Errorf("FlowCell(%q) = %q, want none", id, c)
		}
	}
}

func TestPublicRoute(t *testing.T) {
	const p = "proj_01M97AR369CZ7DE2926434HH4H"
	for _, tc := range []struct {
		method, target, body string
		project, cell        string
	}{
		{"GET", "/oauth/" + p + "/jwks", "", p, ""},
		{"POST", "/oauth/" + p + "/token", "grant_type=x", p, ""},
		{"GET", "/oauth/" + p + "/.well-known/openid-configuration", "", p, ""},
		{"GET", "/.well-known/oauth-authorization-server/oauth/" + p, "", p, ""},
		{"GET", "/.well-known/oauth-authorization-server/__nextgen/oauth/" + p, "", p, ""},
		{"GET", "/.well-known/oauth-authorization-server", "", "", ""},
		{"GET", "/oauth/token", "", "", ""},
		{"GET", "/api/v1/sessions/me?project_id=" + p, "", p, ""},
		{"DELETE", "/api/v1/sessions/me?project_id=" + p, "", p, ""},
		{"GET", "/api/v1/sessions/me", "", "", ""},
		{"POST", "/api/v1/flows", `{"project_id":"` + p + `","purpose":"login"}`, p, ""},
		{"GET", "/api/v1/flows", "", "", ""},
		{"GET", "/api/v1/flows/flow_us1_01KWH8Q5NZT7F0N9WD3P2E4YM7", "", "", "us1"},
		{"POST", "/api/v1/flows/flow_us1_01KWH8Q5NZT7F0N9WD3P2E4YM7/submit", "{}", "", "us1"},
		{"GET", "/api/v1/flows/flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", "", "", ""},
		{"GET", "/api/v1/users/me", "", "", ""},
		{"GET", "/api/v1/projects/" + p + "/sessions/me", "", p, ""},
		{"POST", "/api/v1/projects/" + p + "/flows", `{"purpose":"login"}`, p, ""},
		{"GET", "/api/v1/projects/" + p + "/flows/flow_01KWH8Q5NZT7F0N9WD3P2E4YM7", "", p, ""},
		{"GET", "/api/v1/projects/" + p + "/users/me/passkeys", "", p, ""},
		{"GET", "/api/v1/projects/" + p + "/users/user_1", "", "", ""},
		{"GET", "/api/v1/projects/" + p + "/schemas", "", "", ""},
		{"GET", "/idp/google/callback?code=c&state=" + p + ".r4nd0m", "", p, ""},
		{"GET", "/__nextgen/idp/google/callback?state=" + p + ".r4nd0m", "", p, ""},
		{"GET", "/idp/google/callback?state=r4nd0m", "", "", ""},
		{"GET", "/idp/google/callback?state=" + p + ".", "", "", ""},
	} {
		var r = httptest.NewRequest(tc.method, tc.target, nil)
		if tc.body != "" {
			r = httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
		}
		project, cell := publicRoute(r)
		if project != tc.project || cell != tc.cell {
			t.Errorf("%s %s = (%q, %q), want (%q, %q)", tc.method, tc.target, project, cell, tc.project, tc.cell)
		}
		if tc.body != "" {
			b, _ := io.ReadAll(r.Body)
			if string(b) != tc.body {
				t.Errorf("%s %s left body %q", tc.method, tc.target, b)
			}
		}
	}
}

func TestPublicRouteKeepsAnOversizeBody(t *testing.T) {
	body := `{"project_id":"proj_x","pad":"` + strings.Repeat("a", maxBody) + `"}`
	r := httptest.NewRequest("POST", "/api/v1/flows", strings.NewReader(body))
	if p, _ := publicRoute(r); p != "" {
		t.Fatalf("oversize body routed to %q", p)
	}
	b, _ := io.ReadAll(r.Body)
	if len(b) != len(body) {
		t.Fatalf("body is %d bytes after the peek, want %d", len(b), len(body))
	}
}
