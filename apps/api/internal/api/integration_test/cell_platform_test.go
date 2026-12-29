//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
)

// testClock is a clock a test moves.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type cellAnswer struct {
	status     int
	retryAfter string
	body       string
}

// cellCall sends one request to server with the session cookie, and the
// CSRF token on a write, as the Console sends it.
func cellCall(t *testing.T, server *httptest.Server, cookie *http.Cookie, method, path, body string) cellAnswer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, server.URL+client.PathPrefix+path, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(cookie)
	if method != http.MethodGet {
		req.Header.Set(internalapi.CSRFHeader, internalapi.CSRFToken(cookie.Value))
	}
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return cellAnswer{status: resp.StatusCode, retryAfter: resp.Header.Get("Retry-After"), body: string(raw)}
}

// TestACellAsksThePlatform runs a server as a cell does (ADR 104 §6): it
// asks a platform signed, keeps its answers 10 s, and answers 503
// platform.unavailable with Retry-After when the platform does not answer,
// serving only reads it has an answer at most 60 s old for. The clock the
// cell's cache reads is the test's.
func TestACellAsksThePlatform(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	stmts := harness.EnsureServiceDB(t).Statements()
	clock := &testClock{now: time.Now()}
	platform := harness.NewSignedPlatform(t)
	security := harness.NewSecurityHandler(t, helpers.PlatformAuthorityLegacy).
		WithPlatformAuthority(platform.Client(cphttp.WithCache(), cphttp.WithClock(clock.Now)))
	server := harness.NewTestServerWith(t, security)

	customer, err := harness.EnsureProjectService(t).Create(ctx, helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	project := "/projects/" + customer.ID
	userID, cookie := platformSessionUser(t)
	grant := harness.SeedProjectAdmin(t, customer.ID, userID)

	t.Run("a revoked role is refused once the answer is 10 s old", func(t *testing.T) {
		require.Equal(t, http.StatusOK, cellCall(t, server, cookie, http.MethodGet, project, "").status)
		require.NoError(t, stmts.RevokePlatformGrant(context.Background(), customer.ID, grant.ID))

		got := cellCall(t, server, cookie, http.MethodGet, project, "")
		assert.Equal(t, http.StatusOK, got.status, "the cell still holds the platform's answer")

		clock.advance(cphttp.AnswerFor)
		got = cellCall(t, server, cookie, http.MethodGet, project, "")
		assert.Equal(t, http.StatusNotFound, got.status, got.body)
	})

	harness.SeedProjectAdmin(t, customer.ID, userID)
	clock.advance(cphttp.AnswerFor)
	team := `{"name":"` + helpers.TeamName() + `"}`

	t.Run("a platform that does not answer gets writes and fresh reads a 503", func(t *testing.T) {
		require.Equal(t, http.StatusOK, cellCall(t, server, cookie, http.MethodGet, project, "").status)
		platform.SetDown(true)
		t.Cleanup(func() { platform.SetDown(false) })

		got := cellCall(t, server, cookie, http.MethodGet, project, "")
		assert.Equal(t, http.StatusOK, got.status, "a fresh answer needs no platform: %s", got.body)

		clock.advance(cphttp.AnswerFor)
		got = cellCall(t, server, cookie, http.MethodPost, project+"/teams", team)
		assert.Equal(t, http.StatusServiceUnavailable, got.status, got.body)
		assert.Contains(t, got.body, domain.ErrPlatformUnavailable().Code)
		assert.NotEmpty(t, got.retryAfter, "a 503 says when to try again")

		got = cellCall(t, server, cookie, http.MethodGet, project, "")
		assert.Equal(t, http.StatusOK, got.status, "a read is served with an answer at most 60 s old: %s", got.body)

		_, other := platformSessionUser(t)
		got = cellCall(t, server, other, http.MethodGet, project, "")
		assert.Equal(t, http.StatusServiceUnavailable, got.status, "a read nothing is cached for: %s", got.body)
		assert.NotEmpty(t, got.retryAfter)

		clock.advance(cphttp.StaleFor - cphttp.AnswerFor)
		got = cellCall(t, server, cookie, http.MethodGet, project, "")
		assert.Equal(t, http.StatusServiceUnavailable, got.status, "an answer older than 60 s serves nothing: %s", got.body)
		assert.Contains(t, got.body, domain.ErrPlatformUnavailable().Code)

		platform.SetDown(false)
		got = cellCall(t, server, cookie, http.MethodPost, project+"/teams", `{"name":"`+helpers.TeamName()+`"}`)
		assert.Equal(t, http.StatusCreated, got.status, got.body)
	})
}
