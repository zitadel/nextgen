// Package session keeps a user logged in: the session value, the three kinds of
// storage and the service that renews.
package session

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/jose"
)

// renewBefore is how long before the expiry an access token is renewed.
const renewBefore = 30 * time.Second

// ZitadelUserSession is one logged-in user. It is pure data: reading it does no
// I/O, and operations that change tokens return a new session.
type ZitadelUserSession struct {
	ID              identifier.ZitadelSessionID
	UserID          identifier.ZitadelUserID
	ServerSessionID identifier.ZitadelServerSessionID
	Team            identifier.ZitadelTeamID
	AuthTime        time.Time
	ACR             string
	AMR             []string
	// Actor is the person who acts for the user, or empty.
	Actor identifier.ZitadelUserID
	// Identifier, IdentifierProperty and Display name the user. Only the hosted
	// session knows them. Show Display, else Identifier, else UserID.
	Identifier         string
	IdentifierProperty string
	Display            string
	// Claims are the checked claims of the ID token.
	Claims jose.ZitadelClaims
	// Tokens are the tokens of the login.
	Tokens grant.ZitadelTokenSet
	// ResourceTokens are the tokens for further APIs. The login adds one entry
	// for each resource that it asks for, without a token.
	ResourceTokens map[identifier.ZitadelResourceURL]grant.ZitadelTokenSet
	// ResourceProjects names the ZITADEL v4 project of each resource.
	ResourceProjects map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID
	CreatedAt        time.Time
	LastUsed         time.Time

	owner       *ZitadelSessions
	stored      bool
	chunks      int
	unavailable error
	clock       func() time.Time
}

func (s ZitadelUserSession) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

func (s ZitadelUserSession) token(set grant.ZitadelTokenSet) (credential.ZitadelAccessToken, error) {
	if set.AccessToken.IsZero() {
		return credential.ZitadelAccessToken{}, failure.New(failure.CodeLoginRequired)
	}
	if !set.ExpiresAt.IsZero() && !s.now().Before(set.ExpiresAt) {
		if s.unavailable != nil {
			return credential.ZitadelAccessToken{}, s.unavailable
		}
		return credential.ZitadelAccessToken{}, failure.New(failure.CodeTryAgain)
	}
	return set.AccessToken, nil
}

// AccessToken returns the access token of the login.
func (s ZitadelUserSession) AccessToken() (credential.ZitadelAccessToken, error) {
	return s.token(s.Tokens)
}

// AccessTokenFor returns the access token of one API.
func (s ZitadelUserSession) AccessTokenFor(resource identifier.ZitadelResourceURL) (credential.ZitadelAccessToken, error) {
	return s.token(s.ResourceTokens[resource])
}

// WithResourceTokens returns a copy that holds the tokens of one more API.
func (s ZitadelUserSession) WithResourceTokens(resource identifier.ZitadelResourceURL, set grant.ZitadelTokenSet) ZitadelUserSession {
	next := maps.Clone(s.ResourceTokens)
	if next == nil {
		next = map[identifier.ZitadelResourceURL]grant.ZitadelTokenSet{}
	}
	next[resource] = set
	s.ResourceTokens = next
	return s
}

// Principal reads the session in the form of the dialect.
func (s ZitadelUserSession) Principal(d dialect.ZitadelDialect) (dialect.ZitadelPrincipal, error) {
	claims := maps.Clone(s.Claims)
	if claims == nil {
		claims = jose.ZitadelClaims{}
	}
	claims["sub"] = string(s.UserID)
	// A session always comes from the login of a person.
	claims["sid"] = string(s.ID)
	if s.ServerSessionID != "" {
		claims["sid"] = string(s.ServerSessionID)
	}
	// The ID token does not name the scopes that were granted. The token set does.
	if _, ok := claims["scope"]; !ok && len(s.Tokens.Scopes) > 0 {
		claims["scope"] = strings.Join(ids.Strings(s.Tokens.Scopes), " ")
	}
	// The session holds what a hook or a later login changed.
	if s.ACR != "" {
		claims["acr"] = s.ACR
	}
	if len(s.AMR) > 0 {
		claims["amr"] = slices.Clone(s.AMR)
	}
	if !s.AuthTime.IsZero() {
		claims["auth_time"] = s.AuthTime.Unix()
	}
	if s.Actor != "" {
		claims["act"] = map[string]any{"sub": string(s.Actor)}
	}
	p, err := d.Principal(claims, s.Tokens.AccessToken)
	if err != nil || s.Team == "" || p.Team() == s.Team {
		return p, err
	}
	p, _ = requestctx.WithTeam(p, string(s.Team)).(dialect.ZitadelPrincipal)
	return p, nil
}

// String prints the IDs only.
func (s ZitadelUserSession) String() string {
	return "session " + string(s.ID) + " of " + string(s.UserID)
}

// GoString prints like String.
func (s ZitadelUserSession) GoString() string { return s.String() }

// From returns the session of the context.
func From(ctx context.Context) (ZitadelUserSession, bool) {
	s, ok := requestctx.Session(ctx).(ZitadelUserSession)
	return s, ok
}

// wireTokens is the sealed form of a token set.
type wireTokens struct {
	Access  string                    `json:"access_token,omitempty"`
	Expires int64                     `json:"expires_at,omitempty"`
	Refresh string                    `json:"refresh_token,omitempty"`
	ID      string                    `json:"id_token,omitempty"`
	Scopes  []identifier.ZitadelScope `json:"scopes,omitempty"`
	// Project is only set on the entry of a resource.
	Project identifier.ZitadelProjectID `json:"project,omitempty"`
}

type wireSession struct {
	ID              identifier.ZitadelSessionID                  `json:"id"`
	UserID          identifier.ZitadelUserID                     `json:"user_id"`
	ServerSessionID identifier.ZitadelServerSessionID            `json:"server_session_id,omitempty"`
	Team            identifier.ZitadelTeamID                     `json:"team,omitempty"`
	AuthTime        int64                                        `json:"auth_time,omitempty"`
	ACR             string                                       `json:"acr,omitempty"`
	AMR             []string                                     `json:"amr,omitempty"`
	Actor           identifier.ZitadelUserID                     `json:"actor,omitempty"`
	Claims          jose.ZitadelClaims                           `json:"claims,omitempty"`
	Tokens          wireTokens                                   `json:"tokens"`
	Resources       map[identifier.ZitadelResourceURL]wireTokens `json:"resources,omitempty"`
	CreatedAt       int64                                        `json:"created_at"`
	LastUsed        int64                                        `json:"last_used"`
}

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func fromUnix(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.Unix(v, 0).UTC()
}

func toWire(set grant.ZitadelTokenSet) wireTokens {
	return wireTokens{set.AccessToken.Reveal(), unix(set.ExpiresAt), set.RefreshToken.Reveal(), set.IDToken.Reveal(), set.Scopes, ""}
}

func (w wireTokens) set() grant.ZitadelTokenSet {
	set := grant.ZitadelTokenSet{ExpiresAt: fromUnix(w.Expires), Scopes: w.Scopes}
	set.AccessToken, _ = credential.NewAccessToken(w.Access)
	set.RefreshToken, _ = credential.NewRefreshToken(w.Refresh)
	set.IDToken, _ = credential.NewIDToken(w.ID)
	return set
}

func encode(s ZitadelUserSession) ([]byte, error) {
	w := wireSession{
		ID: s.ID, UserID: s.UserID, ServerSessionID: s.ServerSessionID, Team: s.Team,
		AuthTime: unix(s.AuthTime), ACR: s.ACR, AMR: s.AMR, Actor: s.Actor, Claims: s.Claims,
		Tokens: toWire(s.Tokens), CreatedAt: unix(s.CreatedAt), LastUsed: unix(s.LastUsed),
	}
	for resource, set := range s.ResourceTokens {
		if w.Resources == nil {
			w.Resources = map[identifier.ZitadelResourceURL]wireTokens{}
		}
		entry := toWire(set)
		entry.Project = s.ResourceProjects[resource]
		w.Resources[resource] = entry
	}
	return json.Marshal(w)
}

func decode(raw []byte, clock func() time.Time) (ZitadelUserSession, error) {
	var w wireSession
	if err := json.Unmarshal(raw, &w); err != nil {
		return ZitadelUserSession{}, err
	}
	s := ZitadelUserSession{
		ID: w.ID, UserID: w.UserID, ServerSessionID: w.ServerSessionID, Team: w.Team,
		AuthTime: fromUnix(w.AuthTime), ACR: w.ACR, AMR: slices.Clip(w.AMR), Actor: w.Actor, Claims: w.Claims,
		Tokens: w.Tokens.set(), CreatedAt: fromUnix(w.CreatedAt), LastUsed: fromUnix(w.LastUsed), clock: clock,
	}
	for resource, tokens := range w.Resources {
		s = s.WithResourceTokens(resource, tokens.set())
		if tokens.Project != "" {
			if s.ResourceProjects == nil {
				s.ResourceProjects = map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID{}
			}
			s.ResourceProjects[resource] = tokens.Project
		}
	}
	return s, nil
}

// ZitadelUserSessionSource loads, saves and ends sessions.
type ZitadelUserSessionSource interface {
	Load(request *http.Request) (s ZitadelUserSession, found bool, err error)
	Save(ctx context.Context, s ZitadelUserSession) ([]*http.Cookie, error)
	End(ctx context.Context, s ZitadelUserSession) ([]*http.Cookie, error)
}

// ZitadelSessions is the sessions service: the source, renewal and the team
// switch.
type ZitadelSessions struct {
	source   ZitadelUserSessionSource
	renewer  *grant.ZitadelTokenRenewer
	clock    func() time.Time
	loginURL func(identifier.ZitadelTeamID) *url.URL
}

// NewSessions needs the source and the clock. Without a renewer no token is
// renewed, and loginURL can be nil.
func NewSessions(source ZitadelUserSessionSource, renewer *grant.ZitadelTokenRenewer, clock func() time.Time,
	loginURL func(identifier.ZitadelTeamID) *url.URL) *ZitadelSessions {
	return &ZitadelSessions{source: source, renewer: renewer, clock: clock, loginURL: loginURL}
}

// Load returns the session of the request without renewing it.
func (s *ZitadelSessions) Load(r *http.Request) (ZitadelUserSession, bool, error) {
	return s.source.Load(r)
}

// Save writes the session and returns the cookies to set.
func (s *ZitadelSessions) Save(ctx context.Context, session ZitadelUserSession) ([]*http.Cookie, error) {
	return s.source.Save(ctx, session)
}

// End ends the session and returns the cookies to clear.
func (s *ZitadelSessions) End(ctx context.Context, session ZitadelUserSession) ([]*http.Cookie, error) {
	return s.source.End(ctx, session)
}

// SwitchTeam changes the active team. ZITADEL gives the tokens of another team
// only through a new login, so another team gives login_required with the
// address of that login.
func (s *ZitadelSessions) SwitchTeam(_ context.Context, session ZitadelUserSession, team identifier.ZitadelTeamID) (ZitadelUserSession, error) {
	if session.Team == team {
		return session, nil
	}
	var u *url.URL
	if s.loginURL != nil {
		u = s.loginURL(team)
	}
	return ZitadelUserSession{}, failure.New(failure.CodeLoginRequired, failure.LoginURL(u))
}

type reloader interface {
	reload(ctx context.Context, id identifier.ZitadelSessionID) (ZitadelUserSession, bool, error)
}

// prober is a source that also says what to do with its cookie.
type prober interface {
	probe(r *http.Request) (ZitadelUserSession, bool, []*http.Cookie, error)
}

// lapser is a source that clears its own cookies when a session has ended by
// its idle or maximum lifetime.
type lapser interface {
	lapsed(ctx context.Context, r *http.Request) []*http.Cookie
}

// Hosted reports whether the sessions are those of the hosted login.
func (s *ZitadelSessions) Hosted() bool {
	_, ok := s.source.(*ZitadelHostedSession)
	return ok
}

// Fresh loads the session of the request, renews it when its token is about to
// expire, and slides its idle limit. It returns the cookies to set. A temporary
// failure keeps the session.
func (s *ZitadelSessions) Fresh(r *http.Request) (session ZitadelUserSession, found bool, cookies []*http.Cookie, err error) {
	defer func() {
		if found {
			session.owner = s
		}
	}()
	// The hosted session needs no renewal. An error means that nothing was
	// decided, and a cookie to clear comes without a session.
	if p, ok := s.source.(prober); ok {
		return p.probe(r)
	}
	session, found, err = s.source.Load(r)
	if err != nil {
		return ZitadelUserSession{}, false, nil, err
	}
	if !found {
		return ZitadelUserSession{}, false, s.lapsed(r), nil
	}
	ctx := r.Context()
	now := s.clock()
	save := now.Sub(session.LastUsed) >= time.Minute && !session.LastUsed.IsZero()
	tokens := session.Tokens
	// Nothing can renew it, so the login ends with its token.
	if tokens.RefreshToken.IsZero() && !tokens.ExpiresAt.IsZero() && !now.Before(tokens.ExpiresAt) {
		return ZitadelUserSession{}, false, nil, nil
	}
	if s.renewer != nil && !tokens.RefreshToken.IsZero() && !tokens.ExpiresAt.IsZero() && tokens.ExpiresAt.Sub(now) < renewBefore {
		renewed, renewErr := s.renewer.Renew(ctx, grant.ZitadelRefreshGrant{RefreshToken: tokens.RefreshToken})
		switch {
		case renewErr == nil:
			if renewed.IDToken.IsZero() {
				renewed.IDToken = tokens.IDToken
			}
			// An answer without scopes keeps the granted ones.
			if len(renewed.Scopes) == 0 {
				renewed.Scopes = tokens.Scopes
			}
			session.Tokens, save = renewed, true
		case errors.Is(renewErr, failure.CodeRenewalRefused):
			return s.refused(ctx, session)
		default:
			session.unavailable, save = renewErr, false
		}
	}
	if save {
		session.LastUsed = now.UTC()
		cookies, err = s.source.Save(ctx, session)
		if errors.Is(err, failure.CodeLoginRequired) {
			return ZitadelUserSession{}, false, nil, nil
		}
		if err != nil {
			return ZitadelUserSession{}, false, nil, err
		}
		session.stored = true
	}
	return session, true, cookies, nil
}

// lapsed returns the cookies that clear a session of the library's own source
// whose lifetime has passed. Another source owns no cookie for the library to
// clear.
func (s *ZitadelSessions) lapsed(r *http.Request) []*http.Cookie {
	if l, ok := s.source.(lapser); ok {
		return l.lapsed(r.Context(), r)
	}
	return nil
}

// refused applies the rule for a refused renewal. A store ends the session
// unless another request renewed it. A cookie is never deleted, because another
// server can have renewed the login at the same moment.
func (s *ZitadelSessions) refused(ctx context.Context, session ZitadelUserSession) (ZitadelUserSession, bool, []*http.Cookie, error) {
	if store, ok := s.source.(reloader); ok {
		again, found, err := store.reload(ctx, session.ID)
		if err != nil {
			return ZitadelUserSession{}, false, nil, err
		}
		if found && again.Tokens.RefreshToken.Reveal() != session.Tokens.RefreshToken.Reveal() {
			return again, true, nil, nil
		}
		cookies, err := s.source.End(ctx, session)
		return ZitadelUserSession{}, false, cookies, err
	}
	now := s.clock()
	if now.Before(session.Tokens.ExpiresAt) {
		return session, true, nil, nil
	}
	if now.Before(session.Tokens.ExpiresAt.Add(time.Minute)) {
		session.unavailable = failure.New(failure.CodeTryAgain)
		return session, true, nil, nil
	}
	return ZitadelUserSession{}, false, nil, nil
}
