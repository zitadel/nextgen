package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"go.zitadel.com/zitadel/v5/api"
)

// The spec's servers URL is the contract (ADR 077), and PathPrefix what the
// server mounts the API under and the clients call; the server's
// apps/api/api/client and @zitadel/api's API_PREFIX have the same test. A
// change to one alone would leave the others behind.
//
// The spec lives in the monorepo, beside the server module. Outside it (a
// consumer's `go test all` over the module cache) there is nothing to hold
// the constant against, so the test skips; inside it a missing spec fails.
func TestPathPrefixIsTheSpecsServerURL(t *testing.T) {
	t.Parallel()
	serverModule := filepath.Join("..", "..", "..", "apps", "api")
	if _, err := os.Stat(filepath.Join(serverModule, "go.mod")); err != nil {
		t.Skipf("outside the monorepo (%v): no spec to check against", err)
	}
	raw, err := os.ReadFile(filepath.Join(serverModule, "api", "openapi", "openapi-spec.yaml"))
	require.NoError(t, err)
	var spec struct {
		Servers []struct {
			URL string `yaml:"url"`
		} `yaml:"servers"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &spec))
	require.NotEmpty(t, spec.Servers)
	assert.Equal(t, spec.Servers[0].URL, api.PathPrefix)
}

func TestBaseURL(t *testing.T) {
	t.Parallel()
	for origin, want := range map[string]string{
		"https://zitadel.example.com":         "https://zitadel.example.com/api/v1",
		"https://zitadel.example.com/":        "https://zitadel.example.com/api/v1",
		"http://localhost:8080":               "http://localhost:8080/api/v1",
		"https://example.com/zitadel":         "https://example.com/zitadel/api/v1",
		"https://zitadel.example.com/api/v1":  "https://zitadel.example.com/api/v1",
		"https://zitadel.example.com/api/v1/": "https://zitadel.example.com/api/v1",
	} {
		assert.Equal(t, want, api.BaseURL(origin), origin)
	}
}

// The generated client puts an operation's path after its base URL's own.
func TestNewCallsTheAPIUnderThePrefix(t *testing.T) {
	t.Parallel()
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)

	c, err := api.New(srv.URL, nil, api.WithClient(srv.Client()))
	require.NoError(t, err)
	_, err = c.GetLive(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "/api/v1/livez", path)
}

// A create that belongs in another cell is answered 307, and the client sends
// it there itself: the same method, body and token, at the address it was
// given. No caller builds the second request.
func TestCreateProjectFollowsTheRedirectToAnotherCell(t *testing.T) {
	t.Parallel()
	var targets, credentials, bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		targets = append(targets, r.Method+" "+r.URL.RequestURI())
		credentials = append(credentials, r.Header.Get("Authorization"))
		bodies = append(bodies, string(body))
		if !r.URL.Query().Has("residency") {
			w.Header().Set("Location", "/api/v1/projects?residency=us1")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"proj_us1_01M9A4M28BGASK74HRPCH1KEW2","name":"Acme","project_secret":"zs_us1_a","preview_secret":"zs_us1_b","origins":[],"created_at":"2026-12-22T08:00:00Z","claimed":true}`))
	}))
	t.Cleanup(srv.Close)

	c, err := api.New(srv.URL, bearer("a person's token"))
	require.NoError(t, err)
	res, err := c.CreateProject(t.Context(), &api.CreateProjectRequest{Name: "Acme", Origins: []api.ProjectOrigin{}}, api.CreateProjectParams{})
	require.NoError(t, err)
	created, ok := res.(*api.CreateProjectResponse)
	require.True(t, ok, "the redirect is followed, not returned: %T", res)
	assert.Equal(t, "proj_us1_01M9A4M28BGASK74HRPCH1KEW2", created.ID)
	assert.Equal(t, []string{"POST /api/v1/projects", "POST /api/v1/projects?residency=us1"}, targets)
	assert.Equal(t, []string{"Bearer a person's token", "Bearer a person's token"}, credentials)
	require.Len(t, bodies, 2)
	assert.Contains(t, bodies[0], `"Acme"`)
	assert.Equal(t, bodies[0], bodies[1])
}

// A person's token without user.read is answered 403 auth.scope_insufficient
// by listMyConsents, and the client reads that answer for what it is rather
// than failing to decode it as another error.
func TestListMyConsentsReadsAnInsufficientScope(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":"auth.scope_insufficient","message":"the token was not issued with user.read"}`))
	}))
	t.Cleanup(srv.Close)

	c, err := api.New(srv.URL, bearer("a person's token"), api.WithClient(srv.Client()))
	require.NoError(t, err)
	res, err := c.ListMyConsents(t.Context(), api.ListMyConsentsParams{})
	require.NoError(t, err)
	forbidden, ok := res.(*api.ListMyConsentsForbidden)
	require.True(t, ok, "a 403, read as such: %T", res)
	assert.True(t, forbidden.IsAuthScopeInsufficient(), "the 403 names auth.scope_insufficient: %v", forbidden.Type)
}

// bearer is a security source that holds one token.
type bearer string

func (b bearer) OAuth2(context.Context, api.OperationName) (api.OAuth2, error) {
	return api.OAuth2{Token: string(b)}, nil
}

func (bearer) SessionCookie(context.Context, api.OperationName) (api.SessionCookie, error) {
	return api.SessionCookie{}, nil
}
