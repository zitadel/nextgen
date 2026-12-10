package api_test

import (
	"context"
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
	res, err := c.ListMyConsents(t.Context(), api.ListMyConsentsParams{ProjectID: "proj_1"})
	require.NoError(t, err)
	forbidden, ok := res.(*api.ListMyConsentsForbidden)
	require.True(t, ok, "a 403, read as such: %T", res)
	assert.Equal(t, api.ErrorCode("auth.scope_insufficient"), forbidden.Code)
}

// bearer is a security source that holds one token.
type bearer string

func (b bearer) OAuth2(context.Context, api.OperationName) (api.OAuth2, error) {
	return api.OAuth2{Token: string(b)}, nil
}

func (bearer) SessionCookie(context.Context, api.OperationName) (api.SessionCookie, error) {
	return api.SessionCookie{}, nil
}

// A params struct whose required ID is left out (ProjectID, added to most
// operations by the platform/projects path split) must fail with an error,
// never be sent as /projects//... and come back as a typed NotFound.
func TestNewRefusesAnEmptyPathParam(t *testing.T) {
	t.Parallel()
	var sent int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sent++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"req.not_found","message":"not found"}`))
	}))
	t.Cleanup(srv.Close)
	client, err := api.New(srv.URL, bearer("zps_test"), api.WithClient(srv.Client()))
	require.NoError(t, err)

	res, err := client.GetUser(context.Background(), api.GetUserParams{UserID: "usr_1"})
	require.ErrorIs(t, err, api.ErrEmptyPathParam)
	assert.Nil(t, res)
	assert.ErrorContains(t, err, "/api/v1/projects//users/usr_1")

	_, err = client.GetProject(context.Background(), api.GetProjectParams{})
	require.ErrorIs(t, err, api.ErrEmptyPathParam)
	assert.Equal(t, 0, sent)

	// A full set of IDs goes through, whatever the server answers.
	res, err = client.GetUser(context.Background(), api.GetUserParams{ProjectID: "proj_1", UserID: "usr_1"})
	require.NoError(t, err)
	assert.IsType(t, &api.GetUserNotFound{}, res)
	assert.Equal(t, 1, sent)
}

// A 503 the server answers while it cannot complete a request comes back as
// the operation's error response, not as an error, with the seconds its
// Retry-After asks the caller to wait. What a region refuses decodes too: its
// codes are the API's own, with the region's in details.reason.
func TestAnUnavailableAnswerSaysWhenToRetry(t *testing.T) {
	t.Parallel()
	answers := map[string]struct {
		status     int
		retryAfter string
		body       string
	}{
		"proj_down":   {http.StatusServiceUnavailable, "5", `{"code":"unavailable","message":"Try again shortly.","details":{"reason":"cell.directory_unavailable"}}`},
		"proj_twice":  {http.StatusBadRequest, "", `{"code":"req.invalid","message":"A request carries one Authorization header at most.","details":{"reason":"cell.authorization"}}`},
		"proj_origin": {http.StatusForbidden, "", `{"code":"auth.scope_insufficient","message":"The credential does not cover this request.","details":{"reason":"cell.not_forwarded"}}`},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := answers[filepath.Base(r.URL.Path)]
		if a.retryAfter != "" {
			w.Header().Set("Retry-After", a.retryAfter)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_, _ = w.Write([]byte(a.body))
	}))
	t.Cleanup(srv.Close)
	c, err := api.New(srv.URL, bearer("zps_test"), api.WithClient(srv.Client()))
	require.NoError(t, err)

	for id, a := range answers {
		res, err := c.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.ProjectID(id)})
		require.NoError(t, err, id)
		e, ok := res.(*api.GetProjectErrorResponseStatusCodeWithHeaders)
		require.True(t, ok, "%s: %T", id, res)
		assert.Equal(t, a.status, e.StatusCode, id)
		if a.retryAfter != "" {
			assert.Equal(t, api.NewOptInt(5), e.RetryAfter, id)
		}
	}
}
