package testkit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/session"
)

// ZitadelFixedClock is a clock that only moves when the test moves it.
type ZitadelFixedClock struct {
	mu  sync.Mutex
	now time.Time
}

// NewFixedClock starts at the time.
func NewFixedClock(now time.Time) *ZitadelFixedClock { return &ZitadelFixedClock{now: now} }

// Now returns the time of the clock.
func (c *ZitadelFixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward.
func (c *ZitadelFixedClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// ZitadelFixedRandom gives known bytes. Use it in tests only.
type ZitadelFixedRandom struct {
	mu   sync.Mutex
	data []byte
	at   int
}

func (r *ZitadelFixedRandom) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range p {
		p[i] = r.data[r.at%len(r.data)]
		r.at++
	}
	return len(p), nil
}

// NewFixedRandom repeats the bytes. It is not random: use it in tests only.
func NewFixedRandom(data []byte) *ZitadelFixedRandom {
	if len(data) == 0 {
		data = []byte{0}
	}
	return &ZitadelFixedRandom{data: append([]byte(nil), data...)}
}

// ZitadelScriptedTransport sends requests and can fail the next ones.
type ZitadelScriptedTransport struct {
	mu   sync.Mutex
	fail int
	next http.RoundTripper
}

// NewScriptedTransport closes its connections when the test ends.
func NewScriptedTransport(t testing.TB) *ZitadelScriptedTransport {
	t.Helper()
	next := http.DefaultTransport.(*http.Transport).Clone()
	t.Cleanup(next.CloseIdleConnections)
	return &ZitadelScriptedTransport{next: next}
}

// FailNext makes the next n requests fail like a lost network.
func (s *ZitadelScriptedTransport) FailNext(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = n
}

// RoundTrip implements http.RoundTripper.
func (s *ZitadelScriptedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	failing := s.fail > 0
	if failing {
		s.fail--
	}
	s.mu.Unlock()
	if failing {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, failure.New(failure.CodeServerUnavailable)
	}
	return s.next.RoundTrip(r)
}

// Client returns an HTTP client with this transport.
func (s *ZitadelScriptedTransport) Client() *http.Client { return &http.Client{Transport: s} }

// ZitadelFakeUser is a made-up user.
type ZitadelFakeUser struct {
	ID     identifier.ZitadelUserID
	Team   identifier.ZitadelTeamID
	Roles  []identifier.ZitadelRole
	Scopes []identifier.ZitadelScope
	MFA    bool
	// Service makes the caller a service. A service has no session.
	Service bool
}

// ZitadelFakeUserOption changes a fake user.
type ZitadelFakeUserOption func(*ZitadelFakeUser)

// WithRole gives the user a role.
func WithRole(role identifier.ZitadelRole) ZitadelFakeUserOption {
	return func(u *ZitadelFakeUser) { u.Roles = append(u.Roles, role) }
}

// WithScope gives the token of the user a scope.
func WithScope(scope identifier.ZitadelScope) ZitadelFakeUserOption {
	return func(u *ZitadelFakeUser) { u.Scopes = append(u.Scopes, scope) }
}

// WithTeam puts the user into a team.
func WithTeam(team identifier.ZitadelTeamID) ZitadelFakeUserOption {
	return func(u *ZitadelFakeUser) { u.Team = team }
}

// WithMFA says that the user logged in with two factors.
func WithMFA() ZitadelFakeUserOption { return func(u *ZitadelFakeUser) { u.MFA = true } }

// AsService makes the caller a service instead of a user.
func AsService() ZitadelFakeUserOption { return func(u *ZitadelFakeUser) { u.Service = true } }

// NewFakeUser builds a user with the ID.
func NewFakeUser(id identifier.ZitadelUserID, opts ...ZitadelFakeUserOption) ZitadelFakeUser {
	u := ZitadelFakeUser{ID: id}
	for _, o := range opts {
		o(&u)
	}
	return u
}

// claims are the claims of the user, in the form of Nextgen and of ZITADEL v4.
func (u ZitadelFakeUser) claims(now time.Time) jose.ZitadelClaims {
	c := jose.ZitadelClaims{"sub": string(u.ID), "auth_time": float64(now.Unix()), "acr": "pwd", "amr": []any{"pwd"}}
	if u.MFA {
		c["acr"], c["amr"] = "mfa", []any{"pwd", "mfa"}
	}
	if u.Team != "" {
		c["urn:zitadel:iam:user:resourceowner:id"] = string(u.Team)
		c["team_id"] = string(u.Team)
	}
	if len(u.Roles) > 0 {
		org := string(u.Team)
		if org == "" {
			org = "team-1"
		}
		roles := map[string]any{}
		for _, r := range u.Roles {
			roles[string(r)] = map[string]any{org: org}
		}
		c["urn:zitadel:iam:org:project:roles"] = roles
		names := []any{}
		for _, r := range u.Roles {
			names = append(names, string(r))
		}
		c["roles"] = names
	}
	return c
}

// Session is a logged-in session of the user.
func (u ZitadelFakeUser) Session() session.ZitadelUserSession {
	now := time.Now()
	s := session.ZitadelUserSession{
		ID: identifier.ZitadelSessionID("session-" + string(u.ID)), UserID: u.ID, Team: u.Team,
		AuthTime: now, Claims: u.claims(now), CreatedAt: now, LastUsed: now,
	}
	s.ACR, s.AMR = s.Claims.String("acr"), s.Claims.Strings("amr")
	// The guards read it, so a fake session has one. It never expires.
	s.Tokens.AccessToken, _ = credential.NewAccessToken("fake-access-token-" + string(u.ID))
	s.Tokens.Scopes = slices.Clone(u.Scopes)
	return s
}

// principal is the caller of a service, as ZITADEL v4 names it.
func (u ZitadelFakeUser) principal() dialect.ZitadelPrincipal {
	c := u.claims(time.Now())
	delete(c, "auth_time")
	delete(c, "acr")
	delete(c, "amr")
	c["client_id"] = string(u.ID)
	if len(u.Scopes) > 0 {
		c["scope"] = strings.Join(ids.Strings(u.Scopes), " ")
	}
	p, err := dialect.NewV4().Principal(c, credential.ZitadelAccessToken{})
	if err != nil {
		panic(err) // The claims are made above, so this is a fault of the kit.
	}
	return p
}

// Context returns a context that holds the session of the user, or the
// principal of a service.
func (u ZitadelFakeUser) Context(ctx context.Context) context.Context {
	if u.Service {
		return requestctx.WithPrincipal(ctx, u.principal())
	}
	return requestctx.WithSession(ctx, u.Session())
}

// Request is a request of the caller: its context is that of Context.
func (u ZitadelFakeUser) Request(method, path string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	return r.WithContext(u.Context(r.Context()))
}
