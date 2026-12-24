package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

// signInCookieName is the name, without its prefix, of the cookie that ties a
// sign-in a browser started to that browser (ADR 104 §2). The attempt's id
// follows it, so two sign-ins in one browser do not end each other.
const signInCookieName = "_zsignin_"

// maxSignInCookies bounds the sign-ins one browser has open. It sends every
// cookie with every request to the host, and a proxy in between refuses headers
// that outgrow its limit.
const maxSignInCookies = 3

// signInCookiePrefix is what the name of a sign-in's cookie starts with. Only
// the host itself can set a `__Host-` cookie, no sibling subdomain. The prefix
// requires Secure, which Safari refuses on http://localhost.
func signInCookiePrefix(secure bool) string {
	if secure {
		return "__Host-" + signInCookieName
	}
	return signInCookieName
}

type browserSessionCookieKey struct{}

// WithBrowserSessionCookie lets the sign-in operations read the session cookie
// the browser holds, which their security does not name: a live session answers
// an authorization request without a sign-in (ADR 081 §8). It runs after
// WithLoopbackSessionCookie, which gives a loopback cookie the canonical name.
// Behind a chain without it every request asks for a sign-in.
func WithBrowserSessionCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			r = r.WithContext(context.WithValue(r.Context(), browserSessionCookieKey{}, c.Value))
		}
		next.ServeHTTP(w, r)
	})
}

// BrowserSessionCookie is the session cookie the browser sent, or "". The
// server's wiring test reads it too, to pin WithBrowserSessionCookie in the
// API's chain.
func BrowserSessionCookie(ctx context.Context) string {
	value, _ := ctx.Value(browserSessionCookieKey{}).(string)
	return value
}

type signInCookiesKey struct{}

// WithSignInCookies lets the sign-in operations read the cookies of the
// sign-ins this browser started. Each is named after its sign-in, so no
// parameter of the spec can carry it. Behind a chain without this middleware no
// browser continues a sign-in.
func WithSignInCookies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var held []*http.Cookie
		for _, c := range r.Cookies() {
			if strings.HasPrefix(strings.TrimPrefix(c.Name, "__Host-"), signInCookieName) {
				held = append(held, c)
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), signInCookiesKey{}, held)))
	})
}

// SignInCookies are the cookies [WithSignInCookies] found. The server's wiring
// test reads them too.
func SignInCookies(ctx context.Context) []*http.Cookie {
	held, _ := ctx.Value(signInCookiesKey{}).([]*http.Cookie)
	return held
}

// errCookieNotOurs reports a cookie value that none of our keys sealed.
var errCookieNotOurs = errors.New("the cookie is not sealed with a key of this server")

// openCookie decrypts a cookie value sealed with a project's cookie key.
func (h *Handler) openCookie(ctx context.Context, raw string) (string, error) {
	header, err := domain.DecodeStoredKeyJWEHeader(raw)
	if err != nil {
		return "", errCookieNotOurs
	}
	decrypter, err := h.keyService.GetCrypter(ctx, header.KeyID, header.EncryptionAlgorithm)
	if domainError, ok := errors.AsType[domain.Error](err); ok && !domain.IsServerFault(domainError) {
		return "", errCookieNotOurs
	}
	if err != nil {
		return "", err
	}
	plain, err := decrypter.Decrypt(raw)
	if err != nil {
		return "", errCookieNotOurs
	}
	return plain, nil
}

// signInTicket is what a sign-in's cookie holds, sealed.
type signInTicket struct {
	ProjectID string `json:"project_id"`
	AttemptID string `json:"attempt_id"`
}

// holdBrowserToSignIn refuses a browser that did not start the sign-in. To it,
// the sign-in does not exist.
func (h *Handler) holdBrowserToSignIn(ctx context.Context, projectID, attemptID string, secure bool) error {
	name := signInCookiePrefix(secure) + attemptID
	for _, c := range SignInCookies(ctx) {
		if c.Name != name {
			continue
		}
		plain, err := h.openCookie(ctx, c.Value)
		if errors.Is(err, errCookieNotOurs) {
			continue
		}
		if err != nil {
			return err
		}
		var ticket signInTicket
		if json.Unmarshal([]byte(plain), &ticket) == nil && ticket == (signInTicket{ProjectID: projectID, AttemptID: attemptID}) {
			return nil
		}
	}
	return domain.ErrAuthAttemptNotFound()
}

// startSignInCookies are the Set-Cookie values of a sign-in that starts: its
// own first, then the end of the oldest ones over the limit. A browser sends its
// cookies oldest first (RFC 6265 §5.4).
func (h *Handler) startSignInCookies(ctx context.Context, projectID, attemptID string, secure bool) ([]string, error) {
	plain, err := json.Marshal(signInTicket{ProjectID: projectID, AttemptID: attemptID})
	if err != nil {
		return nil, domain.ErrInternal(err)
	}
	crypter, err := h.keyService.GetProjectCrypter(ctx, projectID, domain.EncryptionKeyPurposeCookie)
	if err != nil {
		return nil, err
	}
	sealed, err := crypter.Encrypt(string(plain))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to seal the cookie of a sign-in")
	}
	prefix := signInCookiePrefix(secure)
	cookies := []string{signInCookie(prefix+attemptID, sealed, secure)}
	var older []string
	for _, c := range SignInCookies(ctx) {
		if strings.HasPrefix(c.Name, prefix) {
			older = append(older, c.Name)
		}
	}
	for _, name := range older[:max(len(older)+1-maxSignInCookies, 0)] {
		cookies = append(cookies, signInCookie(name, "", secure))
	}
	return cookies, nil
}

// signInCookie is the Set-Cookie value for value, or the one that deletes the
// cookie without a value. Strict: every call comes from the login page itself.
func signInCookie(name, value string, secure bool) string {
	c := http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   int(domain.AuthAttemptTTL.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	}
	if value == "" {
		c.MaxAge = -1
	}
	return c.String()
}
