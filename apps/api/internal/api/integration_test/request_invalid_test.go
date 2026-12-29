//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
)

// A body the API cannot read is refused as req.invalid naming the field it
// got wrong, whatever it got wrong, by its path from the body's top: so a
// client that sent the body without its schema in front of it, such as an
// agent, learns which field to fix.
func TestRequestInvalidNamesTheFieldABodyGotWrong(t *testing.T) {
	t.Parallel()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	refusal := func(t *testing.T, path, body string) (int, string, []string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			harness.APIBaseURL(t)+"/projects/"+project.ID+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+harness.ProjectSecret(t, project))
		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		var got struct {
			Code    string `json:"code"`
			Details struct {
				Details struct {
					Fields []string `json:"fields"`
				} `json:"details"`
			} `json:"details"`
		}
		require.NoError(t, json.Unmarshal(raw, &got), string(raw))
		return resp.StatusCode, got.Code, got.Details.Details.Fields
	}

	for _, tt := range []struct {
		name   string
		path   string
		body   string
		fields []string
	}{
		{name: "a value outside its enum", path: "/branding", body: `{"layout":"diagonal"}`, fields: []string{"layout"}},
		{name: "a value of the wrong type", path: "/branding", body: `{"theme":"dark"}`, fields: []string{"theme"}},
		{name: "a field the body has no property for", path: "/branding", body: `{"layuot":"split"}`, fields: []string{"layuot"}},
		{name: "a value of the wrong type below the top", path: "/branding", body: `{"typography":{"font_family":5}}`, fields: []string{"typography.font_family"}},
		{name: "fields missing below the top", path: "/applications", body: `{"application":{"slug":"shop"}}`, fields: []string{"application.name", "application.clients"}},
		{name: "an authentication dry run without its operation", path: "/policies/evaluate", body: `{"policy":"authentication","config":{"mfa_enforced":true}}`, fields: []string{"operation"}},
		{name: "an authentication dry run with its checks outside facts", path: "/policies/evaluate", body: `{"policy":"authentication","config":{"mfa_enforced":true},"operation":"auth.attempt.hand_off","completed_factors":[]}`, fields: []string{"completed_factors"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status, code, fields := refusal(t, tt.path, tt.body)
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, "req.invalid", code)
			assert.Equal(t, tt.fields, fields)
		})
	}
}
