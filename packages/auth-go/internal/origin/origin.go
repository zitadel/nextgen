// Package origin tells whether a request is a write that another site made.
package origin

import (
	"net/http"
	"net/url"
	"strings"

	"go.zitadel.com/auth/internal/bridge"
)

// CrossSite reports a write that another site made, which must not act for the
// user. The browser names the site of a request, and without that the origin must
// have the host of the application, which in the hosted mode can come from a
// trusted proxy.
func CrossSite(sessions any, r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	host := r.Host
	if public, hosted := bridge.SessionsHost(sessions, r); hosted {
		host = public
	}
	switch site, origin := r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Origin"); {
	case site != "":
		return site != "same-origin" && site != "none"
	case origin == "":
		return false
	default:
		u, err := url.Parse(origin)
		return err != nil || !strings.EqualFold(u.Host, host)
	}
}
