// Package logout ends sessions: the logout of the user and the logout messages
// from ZITADEL.
package logout

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/telemetry"
)

// ZitadelLogoutStartOptions are the choices of one logout.
type ZitadelLogoutStartOptions struct {
	// ReturnTo is a path of this application.
	ReturnTo string
	// RevokeTokens cancels the tokens at ZITADEL first.
	RevokeTokens bool
}

// ZitadelLogoutReceiver accepts logout messages from a login server.
type ZitadelLogoutReceiver interface {
	http.Handler
}

// ZitadelLogoutParts are all helpers of a ZitadelLogout.
type ZitadelLogoutParts struct {
	Services port.ZitadelServices
	Tokens   *grant.ZitadelTokenClient
	Sessions session.ZitadelUserSessionSource
	Keys     login.KeySource
	ClientID identifier.ZitadelClientID
	// ReturnURL is the address of the route that calls Finish. It must be
	// registered as a post-logout address. Empty sends none.
	ReturnURL       string
	DefaultReturnTo string
	Sealer          credential.ZitadelSealer
	Algorithms      jose.ZitadelStandardAlgorithms
	Leeway          time.Duration
	Insecure        bool
}

// ZitadelLogout ends sessions.
type ZitadelLogout struct{ parts ZitadelLogoutParts }

// NewLogout needs the parts.
func NewLogout(parts ZitadelLogoutParts) *ZitadelLogout { return &ZitadelLogout{parts: parts} }

const (
	stateName    = "__Host-zitadel-logout"
	statePurpose = "logout"
	stateLife    = 10 * time.Minute
)

func (l *ZitadelLogout) stateCookie(value string, age int) *http.Cookie {
	name := stateName
	if l.parts.Insecure {
		name = strings.TrimPrefix(name, "__Host-")
	}
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: !l.parts.Insecure, SameSite: http.SameSiteLaxMode}
}

// origin is the address of the application, whose own URLs can be return URLs.
func (l *ZitadelLogout) origin(r *http.Request) *url.URL {
	if u, err := url.Parse(l.parts.ReturnURL); err == nil && u.Host != "" {
		return u
	}
	if hosted, ok := l.parts.Sessions.(*session.ZitadelHostedSession); ok && r != nil {
		scheme, host := bridge.Hosted(hosted).Origin(r)
		return &url.URL{Scheme: scheme, Host: host}
	}
	return nil
}

func (l *ZitadelLogout) returnTo(r *http.Request, value string) string {
	if r, ok := login.ParseReturnTo(value, l.origin(r)); ok {
		if local := r.URL().String(); isLocalURL(local) {
			return local
		}
	}
	return l.parts.DefaultReturnTo
}

// isLocalURL reports a path of this site. A browser reads "//" and "/\" as the
// start of another one. It is the last check before the value is redirected to.
func isLocalURL(value string) bool {
	return strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && !strings.HasPrefix(value, `/\`)
}

// Start ends the session in the application and returns the address that ends
// it at ZITADEL. A failed cancellation of a token is logged and does not keep
// the session.
func (l *ZitadelLogout) Start(r *http.Request, o ZitadelLogoutStartOptions) (redirect login.ZitadelRedirect, err error) {
	ctx, end := observe.Start(r.Context(), l.parts.Services.Observer, telemetry.SpanLogoutStart)
	defer func() {
		end(err, telemetry.ZitadelAttribute{Key: telemetry.AttributeLogoutRevoke, Value: o.RevokeTokens})
	}()
	returnTo := l.returnTo(r, o.ReturnTo)
	local, err := url.Parse(returnTo)
	if err != nil {
		return redirect, fail.ConfigInvalid("defaultReturnTo")
	}
	if l.parts.Sessions == nil {
		return redirect, fail.ConfigInvalid("sessionSource")
	}
	// The hosted session ends at ZITADEL, also when its check fails.
	if hosted, ok := l.parts.Sessions.(*session.ZitadelHostedSession); ok {
		return login.ZitadelRedirect{Location: local, Cookies: bridge.Hosted(hosted).SignOut(r)}, nil
	}
	if l.parts.ClientID == "" {
		return redirect, failure.New(failure.CodeConfigInvalid, failure.Field("clientId"))
	}
	// ZITADEL sends the browser back to it, with the state of this logout.
	if l.parts.ReturnURL == "" {
		return redirect, fail.ConfigInvalid("redirectUrl")
	}
	s, found, err := l.parts.Sessions.Load(r)
	if err != nil {
		return redirect, err
	}
	if !found {
		return login.ZitadelRedirect{Location: local}, nil
	}
	if o.RevokeTokens {
		l.revoke(ctx, s)
	}
	cookies, err := l.parts.Sessions.End(ctx, s)
	if err != nil {
		return redirect, err
	}
	redirect = login.ZitadelRedirect{Location: local, Cookies: cookies}
	// A session without an ID token ends with End.
	if s.Tokens.IDToken.IsZero() {
		return redirect, nil
	}
	server, err := l.parts.Tokens.Metadata(ctx)
	if err != nil || server.EndSessionEndpoint == nil {
		l.parts.Services.Logger.WarnContext(ctx, "the session at ZITADEL was not ended", "code", failure.CodeOf(err))
		return redirect, nil
	}
	address := *server.EndSessionEndpoint
	q := address.Query()
	q.Set("id_token_hint", s.Tokens.IDToken.Reveal())
	q.Set("client_id", string(l.parts.ClientID))
	var random [32]byte
	if _, err := io.ReadFull(l.parts.Services.Random, random[:]); err != nil {
		return redirect, fail.ConfigInvalid("random", failure.Cause(err))
	}
	state := base64.RawURLEncoding.EncodeToString(random[:])
	value, err := l.parts.Sealer.Seal(statePurpose, []byte(state+"\n"+returnTo))
	if err != nil {
		return redirect, err
	}
	q.Set("post_logout_redirect_uri", l.parts.ReturnURL)
	q.Set("state", state)
	redirect.Cookies = append(redirect.Cookies, l.stateCookie(value, int(stateLife/time.Second)))
	address.RawQuery = q.Encode()
	redirect.Location = &address
	return redirect, nil
}

func (l *ZitadelLogout) revoke(ctx context.Context, s session.ZitadelUserSession) {
	sets := []grant.ZitadelTokenSet{s.Tokens}
	for _, set := range s.ResourceTokens {
		sets = append(sets, set)
	}
	revocation := grant.NewRevocation(l.parts.Tokens)
	for _, set := range sets {
		var tokens []interface{ Reveal() string }
		if !set.RefreshToken.IsZero() {
			tokens = append(tokens, set.RefreshToken)
		}
		if !set.AccessToken.IsZero() {
			tokens = append(tokens, set.AccessToken)
		}
		for _, token := range tokens {
			if err := revocation.Revoke(ctx, token); err != nil {
				l.parts.Services.Logger.WarnContext(ctx, "a token was not revoked", "code", failure.CodeOf(err))
			}
		}
	}
}

// Finish checks the state of the request that returns from ZITADEL and gives
// the return page.
func (l *ZitadelLogout) Finish(r *http.Request) (login.ZitadelRedirect, error) {
	cookie, err := r.Cookie(l.stateCookie("", 0).Name)
	if err != nil {
		return login.ZitadelRedirect{}, failure.New(failure.CodeCallbackInvalid)
	}
	raw, err := l.parts.Sealer.Open(statePurpose, cookie.Value)
	state, returnTo, ok := strings.Cut(string(raw), "\n")
	if err != nil || !ok || subtle.ConstantTimeCompare([]byte(state), []byte(r.URL.Query().Get("state"))) != 1 {
		return login.ZitadelRedirect{}, failure.New(failure.CodeCallbackInvalid)
	}
	address, err := url.Parse(l.returnTo(r, returnTo))
	if err != nil {
		return login.ZitadelRedirect{}, failure.New(failure.CodeCallbackInvalid)
	}
	return login.ZitadelRedirect{Location: address, Cookies: []*http.Cookie{l.stateCookie("", -1)}}, nil
}

// BackChannel returns the receiver of back-channel logout messages. It needs a
// session store with a session index.
func (l *ZitadelLogout) BackChannel() (ZitadelLogoutReceiver, error) {
	var index session.ZitadelSessionIndex
	if stored, ok := l.parts.Sessions.(interface {
		Index() session.ZitadelSessionIndex
	}); ok {
		index = stored.Index()
	}
	if index == nil {
		return nil, fail.ConfigInvalid("sessionSource")
	}
	return &backChannelReceiver{parts: l.parts, index: index, replay: proof.NewReplayGuard(l.parts.Services.Cache)}, nil
}

// ZitadelLogoutTarget names the sessions that must end: one session of the
// server, or every session of a user.
type ZitadelLogoutTarget struct {
	UserID          identifier.ZitadelUserID
	ServerSessionID identifier.ZitadelServerSessionID
}

func (t ZitadelLogoutTarget) end(ctx context.Context, index session.ZitadelSessionIndex) error {
	if t.ServerSessionID != "" {
		return index.DeleteByServerSession(ctx, t.ServerSessionID)
	}
	return index.DeleteByUser(ctx, t.UserID)
}

// backChannelReceiver is OpenID Connect Back-Channel Logout 1.0.
type backChannelReceiver struct {
	parts  ZitadelLogoutParts
	index  session.ZitadelSessionIndex
	replay proof.ZitadelReplayGuard
}

const logoutEvent = "http://schemas.openid.net/event/backchannel-logout"

// ServeHTTP answers 200 when the sessions ended, 503 when they could not be
// ended now, and 400 for a message that is refused.
func (b *backChannelReceiver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	ctx, end := observe.Start(r.Context(), b.parts.Services.Observer, telemetry.SpanLogoutReceive)
	err := b.receive(ctx, w, r)
	end(err, telemetry.ZitadelAttribute{Key: telemetry.AttributeLogoutKind, Value: "back_channel"})
	if err != nil {
		b.parts.Services.Logger.WarnContext(ctx, "logout message refused", "code", failure.CodeOf(err))
		status := http.StatusBadRequest
		// The message can be good, so the server sends it again.
		if code := failure.CodeOf(err); code == failure.CodeServerUnavailable || code == failure.CodeStoreUnavailable {
			status = http.StatusServiceUnavailable
		}
		// The server reads only the status, so the body is empty.
		w.WriteHeader(status)
	}
}

func (b *backChannelReceiver) receive(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	invalid := failure.New(failure.CodeTokenInvalid)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseForm(); err != nil {
		return invalid
	}
	token, err := jose.Parse(r.PostForm.Get("logout_token"))
	if err != nil {
		return err
	}
	if err := token.CheckHeader(b.parts.Algorithms); err != nil {
		return err
	}
	keys, err := b.parts.Keys(ctx)
	if err != nil {
		return err
	}
	found, err := keys.Keys(ctx, identifier.ZitadelKeyID(token.Header.String("kid")), token.Header.String("alg"))
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(found, func(k jose.ZitadelPublicKey) bool { return token.Verify(k, b.parts.Algorithms) == nil }) {
		return invalid
	}
	server, err := b.parts.Tokens.Metadata(ctx)
	if err != nil {
		return err
	}
	c := token.Claims
	now := b.parts.Services.Clock()
	if err := c.CheckTime(now, b.parts.Leeway); err != nil {
		return err
	}
	// ZITADEL v4 sends the type JWT.
	typ, hasType := token.Header["typ"]
	name, text := typ.(string)
	name = strings.TrimPrefix(strings.ToLower(name), "application/")
	if hasType && (!text || name != "jwt" && name != "logout+jwt") {
		return invalid
	}
	events, _ := c["events"].(map[string]any)
	_, isLogout := events[logoutEvent].(map[string]any)
	_, hasNonce := c["nonce"]
	_, hasIssuedAt := c.Time("iat")
	expires, hasExpiry := c.Time("exp")
	sub, sid, jti := c.String("sub"), c.String("sid"), c.String("jti")
	if c.String("iss") != string(server.Issuer) || !slices.Contains(c.Strings("aud"), string(b.parts.ClientID)) ||
		!isLogout || hasNonce || !hasIssuedAt || !hasExpiry || jti == "" || (sub == "" && sid == "") {
		return invalid
	}
	// The message counts as used only after the sessions ended, so that the
	// server can send it again after a failure.
	replayed := string(server.Issuer) + "\n" + jti
	sum := sha256.Sum256([]byte(replayed))
	if _, seen, err := b.parts.Services.Cache.Get(ctx, "zitadel:replay:logout:"+base64.RawURLEncoding.EncodeToString(sum[:])); err != nil {
		return fail.StoreUnavailable(err)
	} else if seen {
		return failure.New(failure.CodeProofRepeated)
	}
	target := ZitadelLogoutTarget{UserID: identifier.ZitadelUserID(sub), ServerSessionID: identifier.ZitadelServerSessionID(sid)}
	err = target.end(ctx, b.index)
	if err != nil {
		return fail.StoreUnavailable(err)
	}
	// Recorded after the sessions ended, so that a failed message can be sent
	// again, and only once when two copies arrive together.
	first, err := b.replay.First(ctx, "logout", replayed, expires.Sub(now)+b.parts.Leeway)
	if err != nil {
		return err
	}
	if !first {
		return failure.New(failure.CodeProofRepeated)
	}
	return nil
}

var _ ZitadelLogoutReceiver = (*backChannelReceiver)(nil)
