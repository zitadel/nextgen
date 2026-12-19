package api

import (
	"context"
	"net/http"
	"net/url"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

const idpCallbackProxyPrefix = httputil.ProxyPrefix
const idpCallbackUpstreamPrefix = "/idp"

// IDPCallbackUpstreamPattern is the callback of a project whose id names no
// cell: the platform project's, and every project a release before cells
// created. It names no project, so in a deployment with cells it reaches the
// platform, which sends a callback of another cell's project on to the
// project's own path (IDPCallbackHandler).
const IDPCallbackUpstreamPattern = idpCallbackUpstreamPrefix + "/{" + idpCallbackSlugWildcard + "}/callback"
const IDPCallbackPattern = idpCallbackProxyPrefix + IDPCallbackUpstreamPattern

// IDPProjectCallbackUpstreamPattern is the callback of a project whose id
// names its cell (ADR 103 §8): the project is in the path, so the edge routes
// it to the project's cell as it routes the project's API.
const IDPProjectCallbackUpstreamPattern = idpCallbackUpstreamPrefix + "/{" + idpCallbackProjectWildcard + "}/{" + idpCallbackSlugWildcard + "}/callback"
const IDPProjectCallbackPattern = idpCallbackProxyPrefix + IDPProjectCallbackUpstreamPattern

const idpCallbackSlugWildcard = "slug"
const idpCallbackProjectWildcard = "project_id"

func IDPCallbackPath(slug string) string {
	return idpCallbackProxyPrefix + IDPCallbackUpstreamPath(slug)
}

func IDPCallbackUpstreamPath(slug string) string {
	return idpCallbackUpstreamPrefix + "/" + url.PathEscape(slug) + "/callback"
}

// IDPProjectCallbackPath is the callback of projectID's connection slug on
// the browser's origin, with the project in the path.
func IDPProjectCallbackPath(projectID, slug string) string {
	return idpCallbackProxyPrefix + IDPProjectCallbackUpstreamPath(projectID, slug)
}

func IDPProjectCallbackUpstreamPath(projectID, slug string) string {
	return idpCallbackUpstreamPrefix + "/" + url.PathEscape(projectID) + "/" + url.PathEscape(slug) + "/callback"
}

// IDPCallbackPathFor is the redirect URI's path a sign-in of projectID with
// connection slug registers: with the project in it when the project's id
// names a cell, so the edge can route the provider's redirect to that cell,
// and without it for an id that names none, whose redirect URI was
// registered before cells and must not change.
func IDPCallbackPathFor(projectID, slug string) string {
	if _, ok := domain.ProjectCell(projectID); ok {
		return IDPProjectCallbackPath(projectID, slug)
	}
	return IDPCallbackPath(slug)
}

func IDPCallbackPathPrefixes() []string {
	return []string{idpCallbackProxyPrefix + idpCallbackUpstreamPrefix, idpCallbackUpstreamPrefix}
}

// ssoBindingCookieName is the browser-binding cookie's name. The `__Host-`
// prefix requires Secure, so an http loopback host, where Secure is dropped
// for Safari (see cookieSecureFromContext), drops the prefix too. Non-loopback
// http keeps the prefix and Secure, and the browser discards the cookie: such
// a deployment is unsupported. The callback must pick the name through this
// function from its own request; a submit and a callback that reach the
// server over different schemes do not find each other's cookie.
func ssoBindingCookieName(secure bool) string {
	if secure {
		return "__Host-_zsso"
	}
	return "_zsso"
}

// ssoBindingSetCookie is the Set-Cookie value that binds the callback to
// this browser. SameSite=Lax, not Strict: the callback is a cross-site
// top-level GET, which a Strict cookie is not sent with. It gets the
// attempt's full TTL from this submission, so it outlives the record by the
// time already spent on the step; a lingering cookie is inert, the record
// holds only the hash of its nonce.
func ssoBindingSetCookie(ctx context.Context, nonce string) string {
	secure := cookieSecureFromContext(ctx)
	return (&http.Cookie{
		Name:     ssoBindingCookieName(secure),
		Value:    nonce,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
		MaxAge:   int(domain.AuthAttemptTTL.Seconds()),
	}).String()
}
