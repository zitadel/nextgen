package cphttp_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
)

// clock is a clock a test moves.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *clock { return &clock{now: time.Now()} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakePlatform answers /_cp/v1/authorize as a test says: refusing, failing,
// hanging or answering, and counts the questions.
type fakePlatform struct {
	asked   atomic.Int32
	mu      sync.Mutex
	respond func(cell.AuthorizeRequest) (*cell.Answer, error)
	down    atomic.Bool
	server  *httptest.Server
}

func newFakePlatform(t *testing.T, respond func(cell.AuthorizeRequest) (*cell.Answer, error)) *fakePlatform {
	t.Helper()
	p := &fakePlatform{respond: respond}
	release := make(chan struct{})
	answer := cphttp.Handler(authorityFunc(func(_ context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.respond(req)
	}))
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.asked.Add(1)
		if p.down.Load() {
			// A platform that does not answer in time.
			select {
			case <-r.Context().Done():
			case <-release:
			}
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		answer.ServeHTTP(w, r)
	}))
	t.Cleanup(p.server.Close)
	t.Cleanup(func() { close(release) })
	return p
}

func (p *fakePlatform) set(respond func(cell.AuthorizeRequest) (*cell.Answer, error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.respond = respond
}

func answering(userID string, expires time.Time) func(cell.AuthorizeRequest) (*cell.Answer, error) {
	return func(cell.AuthorizeRequest) (*cell.Answer, error) {
		return &cell.Answer{
			Principal: cell.Principal{UserID: userID, Active: true, TokenType: "pat"},
			Grants:    []cell.Grant{{Relation: "admin", Path: cell.GrantPathDirect}},
			ExpiresAt: expires,
		}, nil
	}
}

func refusing(cell.AuthorizeRequest) (*cell.Answer, error) { return nil, cell.ErrRefused }

func question(credential string) cell.AuthorizeRequest {
	return cell.AuthorizeRequest{Credential: credential, ProjectID: "proj_eu1_1", Endpoint: cell.EndpointAPI}
}

func cachingClient(p *fakePlatform, c *clock) *cphttp.Client {
	return cphttp.NewClient(p.server.URL, p.server.Client(), cphttp.WithCache(), cphttp.WithClock(c.Now), cphttp.WithTimeout(200*time.Millisecond))
}

func TestTheCacheKeepsAnAnswerForTenSeconds(t *testing.T) {
	c := newClock()
	p := newFakePlatform(t, answering("user_1", time.Now().Add(time.Hour)))
	client := cachingClient(p, c)
	ctx := t.Context()

	_, err := client.Authorize(ctx, question("zpat_a"))
	require.NoError(t, err)
	c.advance(cphttp.AnswerFor - time.Second)
	answer, err := client.Authorize(ctx, question("zpat_a"))
	require.NoError(t, err)
	assert.Equal(t, "user_1", answer.Principal.UserID)
	assert.Equal(t, int32(1), p.asked.Load(), "a fresh answer is not asked again")

	// Another project or endpoint is another question.
	other := question("zpat_a")
	other.ProjectID = "proj_eu1_2"
	_, err = client.Authorize(ctx, other)
	require.NoError(t, err)
	mcp := question("zpat_a")
	mcp.Endpoint = cell.EndpointMCP
	_, err = client.Authorize(ctx, mcp)
	require.NoError(t, err)
	assert.Equal(t, int32(3), p.asked.Load())

	// The role was revoked: the cell learns it once the answer is 10 s old.
	p.set(refusing)
	_, err = client.Authorize(ctx, question("zpat_a"))
	require.NoError(t, err, "still within the 10 s")
	c.advance(2 * time.Second)
	_, err = client.Authorize(ctx, question("zpat_a"))
	require.ErrorIs(t, err, cell.ErrRefused)

	// The cached answer is the cell's own copy.
	p.set(answering("user_1", time.Now().Add(time.Hour)))
	c.advance(cphttp.RefusalFor)
	first, err := client.Authorize(ctx, question("zpat_b"))
	require.NoError(t, err)
	first.Grants[0].Relation = "viewer"
	second, err := client.Authorize(ctx, question("zpat_b"))
	require.NoError(t, err)
	assert.Equal(t, "admin", second.Grants[0].Relation)
}

func TestTheCacheKeepsARefusalForOneSecond(t *testing.T) {
	c := newClock()
	p := newFakePlatform(t, refusing)
	client := cachingClient(p, c)

	_, err := client.Authorize(t.Context(), question("zpat_a"))
	require.ErrorIs(t, err, cell.ErrRefused)
	p.set(answering("user_1", time.Now().Add(time.Hour)))
	_, err = client.Authorize(t.Context(), question("zpat_a"))
	require.ErrorIs(t, err, cell.ErrRefused, "the refusal is repeated within 1 s")
	assert.Equal(t, int32(1), p.asked.Load())

	c.advance(cphttp.RefusalFor)
	_, err = client.Authorize(t.Context(), question("zpat_a"))
	require.NoError(t, err)
	assert.Equal(t, int32(2), p.asked.Load())
}

// An answer that gives no grant on its project says "no access", and a claim
// ends it: it is kept no longer than a refusal, so a person who just claimed
// a project is not answered 404 for 10 s.
func TestTheCacheKeepsAnAnswerWithoutAGrantForOneSecond(t *testing.T) {
	c := newClock()
	p := newFakePlatform(t, func(cell.AuthorizeRequest) (*cell.Answer, error) {
		return &cell.Answer{Principal: cell.Principal{UserID: "user_1", Active: true, TokenType: "pat"}}, nil
	})
	client := cachingClient(p, c)
	ctx := t.Context()

	answer, err := client.Authorize(ctx, question("zpat_a"))
	require.NoError(t, err)
	assert.Empty(t, answer.Grants)
	_, err = client.Authorize(ctx, question("zpat_a"))
	require.NoError(t, err)
	assert.Equal(t, int32(1), p.asked.Load(), "kept within 1 s")

	p.set(answering("user_1", time.Now().Add(time.Hour)))
	c.advance(cphttp.RefusalFor)
	answer, err = client.Authorize(ctx, question("zpat_a"))
	require.NoError(t, err)
	assert.Len(t, answer.Grants, 1, "the grant is seen once the second has passed")
	assert.Equal(t, int32(2), p.asked.Load())

	// A question about no project has no grants to give: kept 10 s.
	none := question("zpat_b")
	none.ProjectID = ""
	_, err = client.Authorize(ctx, none)
	require.NoError(t, err)
	c.advance(cphttp.AnswerFor - time.Second)
	_, err = client.Authorize(ctx, none)
	require.NoError(t, err)
	assert.Equal(t, int32(3), p.asked.Load())
}

// ForgetProject drops every answer about the project, whoever asked, and no
// other: the next question about it is asked again.
func TestForgetProjectAsksAgainAboutTheProject(t *testing.T) {
	c := newClock()
	p := newFakePlatform(t, answering("user_1", time.Now().Add(time.Hour)))
	client := cachingClient(p, c)
	ctx := t.Context()

	other := question("zpat_a")
	other.ProjectID = "proj_eu1_2"
	for _, q := range []cell.AuthorizeRequest{question("zpat_a"), question("zpat_b"), other} {
		_, err := client.Authorize(ctx, q)
		require.NoError(t, err)
	}
	require.Equal(t, int32(3), p.asked.Load())

	client.ForgetProject("proj_eu1_1")
	for _, q := range []cell.AuthorizeRequest{question("zpat_a"), question("zpat_b"), other} {
		_, err := client.Authorize(ctx, q)
		require.NoError(t, err)
	}
	assert.Equal(t, int32(5), p.asked.Load(), "both answers about proj_eu1_1 asked again, the other kept")
}

func TestTheCacheNeverKeepsAnAnswerPastItsExpiry(t *testing.T) {
	t.Run("the answer's", func(t *testing.T) {
		c := newClock()
		p := newFakePlatform(t, answering("user_1", c.Now().Add(3*time.Second)))
		client := cachingClient(p, c)
		_, err := client.Authorize(t.Context(), question("zpat_a"))
		require.NoError(t, err)
		c.advance(3 * time.Second)
		_, err = client.Authorize(t.Context(), question("zpat_a"))
		require.NoError(t, err)
		assert.Equal(t, int32(2), p.asked.Load())
	})

	t.Run("the credential's, also for a stale read", func(t *testing.T) {
		c := newClock()
		expires := c.Now().Add(5 * time.Second)
		p := newFakePlatform(t, func(cell.AuthorizeRequest) (*cell.Answer, error) {
			return &cell.Answer{Principal: cell.Principal{UserID: "user_1", Active: true}, ExpiresAt: c.Now().Add(time.Hour), CredentialExpiresAt: &expires}, nil
		})
		client := cachingClient(p, c)
		_, err := client.Authorize(t.Context(), question("zpat_a"))
		require.NoError(t, err)
		c.advance(6 * time.Second)
		p.down.Store(true)
		_, err = client.Authorize(cell.WithReadOnly(t.Context()), question("zpat_a"))
		require.ErrorIs(t, err, domain.ErrPlatformUnavailable())
	})

	t.Run("a signed token's exp", func(t *testing.T) {
		c := newClock()
		exp := c.Now().Add(2 * time.Second).Unix()
		payload := base64.RawURLEncoding.EncodeToString([]byte(`{"exp":` + strconv.FormatInt(exp, 10) + `}`))
		token := "eyJhbGciOiJSUzI1NiJ9." + payload + ".sig"
		p := newFakePlatform(t, answering("user_1", c.Now().Add(time.Hour)))
		client := cachingClient(p, c)
		_, err := client.Authorize(t.Context(), question(token))
		require.NoError(t, err)
		c.advance(3 * time.Second)
		_, err = client.Authorize(t.Context(), question(token))
		require.NoError(t, err)
		assert.Equal(t, int32(2), p.asked.Load())
	})
}

func TestAPlatformThatDoesNotAnswerIsUnavailable(t *testing.T) {
	c := newClock()
	p := newFakePlatform(t, answering("user_1", time.Now().Add(time.Hour)))
	client := cachingClient(p, c)
	ctx := t.Context()

	_, err := client.Authorize(ctx, question("zpat_a"))
	require.NoError(t, err)
	p.down.Store(true)
	c.advance(cphttp.AnswerFor)

	started := time.Now()
	_, err = client.Authorize(ctx, question("zpat_a"))
	require.Error(t, err, "a write never gets a stale answer")
	assert.ErrorIs(t, err, domain.ErrPlatformUnavailable())
	assert.NotErrorIs(t, err, cell.ErrRefused)
	assert.True(t, domain.IsServerFault(err))
	assert.Less(t, time.Since(started), 2*time.Second, "the client waits no longer than its timeout")

	answer, err := client.Authorize(cell.WithReadOnly(ctx), question("zpat_a"))
	require.NoError(t, err, "a read gets the answer while it is at most 60 s old")
	assert.Equal(t, "user_1", answer.Principal.UserID)

	_, err = client.Authorize(cell.WithReadOnly(ctx), question("zpat_unknown"))
	require.ErrorIs(t, err, domain.ErrPlatformUnavailable(), "a read nothing was cached for")

	c.advance(cphttp.StaleFor - cphttp.AnswerFor)
	_, err = client.Authorize(cell.WithReadOnly(ctx), question("zpat_a"))
	require.ErrorIs(t, err, domain.ErrPlatformUnavailable(), "an answer older than 60 s serves nothing")

	// Back up: answered again.
	p.down.Store(false)
	_, err = client.Authorize(ctx, question("zpat_a"))
	require.NoError(t, err)
}

func TestARefusalIsNeverServedStale(t *testing.T) {
	c := newClock()
	p := newFakePlatform(t, answering("user_1", time.Now().Add(time.Hour)))
	client := cachingClient(p, c)
	_, err := client.Authorize(t.Context(), question("zpat_a"))
	require.NoError(t, err)
	c.advance(cphttp.AnswerFor)
	p.set(refusing)
	_, err = client.Authorize(t.Context(), question("zpat_a"))
	require.ErrorIs(t, err, cell.ErrRefused)
	c.advance(cphttp.RefusalFor)
	p.down.Store(true)
	_, err = client.Authorize(cell.WithReadOnly(t.Context()), question("zpat_a"))
	require.ErrorIs(t, err, domain.ErrPlatformUnavailable(), "the refusal replaced the answer")
}

// A question asked again is not answered from the cache, and its answer
// replaces the cached one; only an answer from the cache says it is.
func TestAQuestionAskedAgainReachesThePlatform(t *testing.T) {
	c := newClock()
	p := newFakePlatform(t, answering("user_1", time.Now().Add(time.Hour)))
	client := cachingClient(p, c)

	answer, err := client.Authorize(t.Context(), question("zpat_a"))
	require.NoError(t, err)
	assert.False(t, answer.Cached)
	answer, err = client.Authorize(t.Context(), question("zpat_a"))
	require.NoError(t, err)
	assert.True(t, answer.Cached)

	p.set(answering("user_2", time.Now().Add(time.Hour)))
	answer, err = client.Authorize(cell.WithAskAgain(t.Context()), question("zpat_a"))
	require.NoError(t, err)
	assert.Equal(t, "user_2", answer.Principal.UserID)
	assert.False(t, answer.Cached)
	assert.Equal(t, int32(2), p.asked.Load())

	answer, err = client.Authorize(t.Context(), question("zpat_a"))
	require.NoError(t, err)
	assert.Equal(t, "user_2", answer.Principal.UserID, "the newer answer is kept")
	assert.Equal(t, int32(2), p.asked.Load())

	p.set(refusing)
	_, err = client.Authorize(cell.WithAskAgain(t.Context()), question("zpat_a"))
	require.ErrorIs(t, err, cell.ErrRefused)
}
