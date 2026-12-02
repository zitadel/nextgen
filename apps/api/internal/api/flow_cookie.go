package api

import (
	"context"
	"net/http"
	"strings"
)

const (
	// flowCookiePrefix is the name of a flow's cookie before the flow's id.
	// Each flow has its own cookie, so a second sign-in in the same browser
	// does not end the first (ADR 081 §8.3).
	flowCookiePrefix        = "_zflow_"
	flowCookieMaxAgeSeconds = 600
	// maxFlowCookies bounds the flow cookies one browser holds. Each carries
	// a sealed flow state of a few KB, and the browser sends all of them on
	// every request to the host, where a proxy refuses a request whose
	// headers outgrow its limit.
	maxFlowCookies = 3
)

// FlowCookieName is the name of the cookie that holds the sealed state of the
// flow with flowID.
func FlowCookieName(flowID string) string {
	return flowCookiePrefix + flowID
}

type flowCookiesKey struct{}

type browserSessionCookieKey struct{}

// WithBrowserSessionCookie lets POST /flows read the session cookie the
// browser holds, which no security scheme of that public operation reads: a
// live session answers an authorization request without a sign-in
// (ADR 081 §8). It runs after WithLoopbackSessionCookie, which gives a
// loopback cookie the canonical name. A chain without it answers every
// request with a sign-in.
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

// WithFlowCookies lets the flow handlers read the flow cookies the browser
// sent. A cookie is named after its flow, so no parameter of the spec can
// carry it. A chain without this middleware reads none: every flow but a new
// one is refused.
func WithFlowCookies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var held []*http.Cookie
		for _, c := range r.Cookies() {
			if strings.HasPrefix(c.Name, flowCookiePrefix) {
				held = append(held, c)
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), flowCookiesKey{}, held)))
	})
}

// FlowCookie is the sealed state the browser holds for the flow with flowID,
// or "" when it holds none. The server's wiring test reads it too, to pin
// WithFlowCookies in the API's chain.
func FlowCookie(ctx context.Context, flowID string) string {
	held, _ := ctx.Value(flowCookiesKey{}).([]*http.Cookie)
	for _, c := range held {
		if c.Name == FlowCookieName(flowID) {
			return c.Value
		}
	}
	return ""
}

// flowSetCookie is the Set-Cookie value that holds the sealed state of the
// flow with flowID, or that deletes it with clear.
func flowSetCookie(ctx context.Context, flowID, value string, clear bool) string {
	c := &http.Cookie{
		Name:     FlowCookieName(flowID),
		HttpOnly: true,
		// Secure follows the request scheme so Safari can keep the cookie on
		// http://localhost (see cookieSecureFromContext).
		Secure:   cookieSecureFromContext(ctx),
		SameSite: http.SameSiteStrictMode,
		// Path=/ ensures that each Set-Cookie replaces the previous one in
		// the browser's cookie jar rather than accumulating — without an
		// explicit path the browser derives the path from the request URI,
		// which differs across /flows and /flows/{flow_id}/submit endpoints.
		Path: "/",
	}
	if clear {
		c.MaxAge = -1 // emits "Max-Age=0", instructing browsers to delete
		return c.String()
	}
	c.Value = value
	c.MaxAge = flowCookieMaxAgeSeconds
	return c.String()
}

// startFlowSetCookies are the Set-Cookie values of a flow that starts: its
// own cookie first, then the deletion of the oldest flow cookies the browser
// sent, so it holds at most maxFlowCookies. A browser sends its cookies
// oldest first (RFC 6265 §5.4), and renewing a cookie keeps its age, so the
// oldest is the flow that started first.
func startFlowSetCookies(ctx context.Context, flowID, value string) []string {
	cookies := []string{flowSetCookie(ctx, flowID, value, false)}
	held, _ := ctx.Value(flowCookiesKey{}).([]*http.Cookie)
	overLimit := max(len(held)+1-maxFlowCookies, 0)
	for _, c := range held[:overLimit] {
		cookies = append(cookies, flowSetCookie(ctx, strings.TrimPrefix(c.Name, flowCookiePrefix), "", true))
	}
	return cookies
}

// continueFlowSetCookies are the Set-Cookie values of a flow the request
// named requestedID that now stands at flowID: its cookie first, then the
// deletion of the cookie under requestedID when a pivot or a pop moved the
// flow to another id.
func continueFlowSetCookies(ctx context.Context, requestedID, flowID, value string, clear bool) []string {
	cookies := []string{flowSetCookie(ctx, flowID, value, clear)}
	if requestedID != flowID {
		cookies = append(cookies, flowSetCookie(ctx, requestedID, "", true))
	}
	return cookies
}
