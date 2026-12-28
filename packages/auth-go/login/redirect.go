// Package login starts and finishes a login, without a web server.
package login

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/session"
)

// ZitadelRedirect is a location, relative allowed, and the cookies to set.
type ZitadelRedirect struct {
	Location *url.URL
	Cookies  []*http.Cookie
}

// ZitadelLoginResult is the result of a finished login.
type ZitadelLoginResult struct {
	Session  session.ZitadelUserSession
	Cookies  []*http.Cookie
	ReturnTo *url.URL
}

// ZitadelPrompt says what the login page must ask.
type ZitadelPrompt string

// PromptLogin asks to log in again.
func PromptLogin() ZitadelPrompt { return "login" }

// PromptSelectAccount lets the user pick an account.
func PromptSelectAccount() ZitadelPrompt { return "select_account" }

// PromptConsent asks for consent again.
func PromptConsent() ZitadelPrompt { return "consent" }

// PromptCreate opens the registration form.
func PromptCreate() ZitadelPrompt { return "create" }

// PromptNone allows no page at all.
func PromptNone() ZitadelPrompt { return "none" }

// ZitadelLoginStartOptions are the choices of one login.
type ZitadelLoginStartOptions struct {
	// ReturnTo is a path of this application.
	ReturnTo  string
	Scopes    []identifier.ZitadelScope
	Team      identifier.ZitadelTeamID
	LoginHint string
	IdpHint   identifier.ZitadelIdpID
	UILocales []string
	Prompt    ZitadelPrompt
	Assurance authorize.ZitadelAssurance
	// Resources are the APIs that the login is for.
	Resources []identifier.ZitadelResourceURL
	// Projects names the ZITADEL v4 project of each resource.
	Projects map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID
	// Previous are the cookies of the request, so that the logins of other
	// browser tabs stay valid.
	Previous []*http.Cookie
}

// ZitadelReturnTo is an address that is on the same site.
type ZitadelReturnTo struct{ url *url.URL }

// URL returns a copy of the address.
func (r ZitadelReturnTo) URL() *url.URL {
	u := *r.url
	return &u
}

// ParseReturnTo accepts a path of this site, or an address with the same origin
// as the application. It refuses every form that a browser could read as
// another site.
func ParseReturnTo(value string, origin *url.URL) (ZitadelReturnTo, bool) {
	if value == "" || strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || r == '\\' }) ||
		value != strings.TrimSpace(value) {
		return ZitadelReturnTo{}, false
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Opaque != "" {
		return ZitadelReturnTo{}, false
	}
	if u.Scheme != "" || u.Host != "" {
		if origin == nil || u.Scheme != origin.Scheme || authority(u) != authority(origin) {
			return ZitadelReturnTo{}, false
		}
		u.Scheme, u.Host = "", ""
		if u.Path == "" {
			u.Path = "/"
		}
	}
	path, err := url.PathUnescape(withoutDotSegments(u.EscapedPath()))
	if err != nil || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.HasPrefix(path, "//") || strings.HasPrefix(path, `/\`) {
		return ZitadelReturnTo{}, false
	}
	return ZitadelReturnTo{url: u}, true
}

// authority is the host and port of an address, with the default port of its
// scheme filled in.
func authority(u *url.URL) string {
	port := u.Port()
	if port == "" && u.Scheme == "https" {
		port = "443"
	} else if port == "" && u.Scheme == "http" {
		port = "80"
	}
	return strings.ToLower(u.Hostname()) + ":" + port
}

// withoutDotSegments resolves "." and ".." as a browser does, and keeps empty
// segments, so that a leading "//" shows.
func withoutDotSegments(escaped string) string {
	segments := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	kept := make([]string, 0, len(segments))
	for i, segment := range segments {
		switch strings.ReplaceAll(strings.ToLower(segment), "%2e", ".") {
		case ".":
		case "..":
			kept = kept[:max(0, len(kept)-1)]
		default:
			kept = append(kept, segment)
			continue
		}
		if i == len(segments)-1 {
			kept = append(kept, "")
		}
	}
	return "/" + strings.Join(kept, "/")
}

// loginAttempt is the record of one login.
type loginAttempt struct {
	State     string                     `json:"state"`
	Nonce     string                     `json:"nonce"`
	Verifier  string                     `json:"verifier"`
	ReturnTo  string                     `json:"return_to"`
	CreatedAt int64                      `json:"created_at"`
	Team      identifier.ZitadelTeamID   `json:"team,omitempty"`
	Assurance authorize.ZitadelAssurance `json:"assurance"`
	// Scopes are the scopes of the login. A server does not repeat them in its
	// answer when it grants all of them (RFC 6749 section 5.1).
	Scopes []identifier.ZitadelScope `json:"scopes,omitempty"`
	// Resources are the APIs that the login asked for, and Projects their
	// ZITADEL v4 projects. The session keeps both.
	Resources []identifier.ZitadelResourceURL                               `json:"resources,omitempty"`
	Projects  map[identifier.ZitadelResourceURL]identifier.ZitadelProjectID `json:"projects,omitempty"`
}

// AttemptName is the cookie of the login attempts over https.
const AttemptName = "__Host-zitadel-attempt"

const (
	attemptLife    = 10 * time.Minute
	maxAttempts    = 5
	attemptPurpose = "attempt"
)

// attemptCookie keeps up to five login attempts in one sealed cookie.
type attemptCookie struct {
	sealer credential.ZitadelSealer
	clock  func() time.Time
	secure bool
}

// name is the name of the cookie.
func (c *attemptCookie) name() string {
	if c.secure {
		return AttemptName
	}
	return strings.TrimPrefix(AttemptName, "__Host-")
}

// read returns the attempts that are still valid.
func (c *attemptCookie) read(cookies []*http.Cookie) []loginAttempt {
	for _, cookie := range cookies {
		if cookie.Name != c.name() {
			continue
		}
		raw, err := c.sealer.Open(attemptPurpose, cookie.Value)
		var list []loginAttempt
		if err != nil || json.Unmarshal(raw, &list) != nil {
			return nil
		}
		now := c.clock()
		return slices.DeleteFunc(list, func(a loginAttempt) bool {
			return !now.Before(time.Unix(a.CreatedAt, 0).Add(attemptLife))
		})
	}
	return nil
}

// write seals the newest attempts. An empty list clears the cookie.
func (c *attemptCookie) write(list []loginAttempt) (*http.Cookie, error) {
	cookie := &http.Cookie{Name: c.name(), Path: "/", HttpOnly: true, Secure: c.secure, SameSite: http.SameSiteLaxMode, MaxAge: -1}
	// Older attempts are dropped until the cookie fits the browser limit.
	for list = list[max(0, len(list)-maxAttempts):]; len(list) > 0; list = list[1:] {
		raw, err := json.Marshal(list)
		if err != nil {
			return nil, failure.New(failure.CodeSessionTooLarge, failure.Cause(err))
		}
		value, err := c.sealer.Seal(attemptPurpose, raw)
		if err != nil {
			return nil, err
		}
		if len(value) <= 4000 {
			cookie.Value, cookie.MaxAge = value, int(attemptLife/time.Second)
			return cookie, nil
		}
	}
	return cookie, nil
}

// LoginPageURL is the address of the login page of the hosted mode for a
// request: loginPath with the requested path and query in next, and the sign-in
// options. A next of the request or of loginPath is left out, so that redirects
// do not nest.
func LoginPageURL(loginPath string, request *url.URL, o config.ZitadelSignInOptions) *url.URL {
	page, err := url.Parse(loginPath)
	if err != nil {
		page = &url.URL{Path: config.DefaultLoginPath}
	}
	var kept []string
	for pair := range strings.SplitSeq(request.RawQuery, "&") {
		name, _, _ := strings.Cut(pair, "=")
		if name, err = url.QueryUnescape(name); pair != "" && (err != nil || name != "next") {
			kept = append(kept, pair)
		}
	}
	// The slashes are collapsed, so that next is never read as another host.
	next := "/" + strings.TrimLeft(request.EscapedPath(), "/")
	if len(kept) > 0 {
		next += "?" + strings.Join(kept, "&")
	}
	q := page.Query()
	q.Set("next", next)
	for name, value := range map[string]string{"account_name": o.AccountName, "flow_purpose": o.FlowPurpose, "team_id": o.TeamID} {
		if value != "" {
			q.Set(name, value)
		}
	}
	page.RawQuery = q.Encode()
	return page
}

// PendingSignIn reports whether the query opens the login page with work to
// finish, so that a signed-in user must see the page too.
func PendingSignIn(query url.Values) bool {
	switch query.Get("flow_purpose") {
	case "profiling", "reauth", "link_account":
		return true
	}
	return query.Has("auth_request") || query.Has("flow")
}
