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
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	refusal := func(t *testing.T, path, body string) (int, string, []string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPut,
			harness.APIBaseURL(t)+path+"?project_id="+project.ID, strings.NewReader(body))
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
		body   string
		fields []string
	}{
		{name: "a value outside its enum", body: `{"set":{"branding":{"layout":"diagonal"}}}`, fields: []string{"set.branding.layout"}},
		{name: "a value of the wrong type", body: `{"set":{"branding":{"theme":"dark"}}}`, fields: []string{"set.branding.theme"}},
		{name: "a field the body has no property for", body: `{"set":{"branding":{"layuot":"split"}}}`, fields: []string{"set.branding.layuot"}},
		{name: "a value of the wrong type below the top", body: `{"set":{"branding":{"typography":{"font_family":5}}}}`, fields: []string{"set.branding.typography.font_family"}},
		{name: "fields missing in a list", body: `{"set":{"applications":[{"slug":"shop"}]}}`, fields: []string{"set.applications.name", "set.applications.clients"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status, code, fields := refusal(t, "/login_config", tt.body)
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, "req.invalid", code)
			assert.Equal(t, tt.fields, fields)
		})
	}
}
