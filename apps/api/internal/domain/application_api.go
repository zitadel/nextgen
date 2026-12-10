package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/oidc/v3/pkg/oidc"

	"github.com/zitadel/nextgen/internal/httputil"
)

// The kinds of a protected API.
const (
	APIKindMCP  = "mcp"
	APIKindHTTP = "http"
)

const (
	// DefaultAPIAccessTokenLifetime is how long an API's access token lives
	// when the API names no lifetime.
	DefaultAPIAccessTokenLifetime = 5 * time.Minute
	// MaxAPIAccessTokenLifetime bounds an API's access token lifetime.
	MaxAPIAccessTokenLifetime = time.Hour
)

// ApplicationAPIDocument is one entry of an application's `apis`: an API or
// MCP server the application serves, which the project's issuer signs access
// tokens for (ADR 082 §5, docs/design/api/agent-authority.md §1).
type ApplicationAPIDocument struct {
	Slug string `json:"slug"`
	// Identifier is the resource indicator (RFC 8707) and the token's aud.
	Identifier string `json:"identifier"`
	Kind       string `json:"kind"`
	// Name is shown on the consent screen.
	Name string `json:"name"`
	// ThirdParty opens the API to clients that are not the application's own
	// first-party clients.
	ThirdParty bool `json:"third_party"`
	// AccessTokenLifetime is a duration such as `5m`; empty is
	// [DefaultAPIAccessTokenLifetime].
	AccessTokenLifetime string `json:"access_token_lifetime"`
	// Clients are slugs of the application's clients that serve the API:
	// they verify its tokens and ask for decisions.
	Clients []string              `json:"clients"`
	Scopes  []ApplicationAPIScope `json:"scopes"`
	Actions []DecisionAction      `json:"actions"`
}

// ApplicationAPIScope is one scope an API defines.
type ApplicationAPIScope struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Lifetime is how long an access token for the API lives. The document was
// validated, so a lifetime that does not parse falls back to the default.
func (a ApplicationAPIDocument) Lifetime() time.Duration {
	lifetime, err := time.ParseDuration(a.AccessTokenLifetime)
	if err != nil || lifetime <= 0 || lifetime > MaxAPIAccessTokenLifetime {
		return DefaultAPIAccessTokenLifetime
	}
	return lifetime
}

// ScopeNames are the names of the scopes the API defines, in order.
func (a ApplicationAPIDocument) ScopeNames() []string {
	names := make([]string, len(a.Scopes))
	for i, scope := range a.Scopes {
		names[i] = scope.Name
	}
	return names
}

// ScopeDescription is the description the API gives scope, and whether it
// defines it.
func (a ApplicationAPIDocument) ScopeDescription(scope string) (string, bool) {
	i := slices.IndexFunc(a.Scopes, func(s ApplicationAPIScope) bool { return s.Name == scope })
	if i < 0 {
		return "", false
	}
	return a.Scopes[i].Description, true
}

// API is the API of the document whose identifier is identifier.
func (d ApplicationDocument) API(identifier string) (ApplicationAPIDocument, bool) {
	i := slices.IndexFunc(d.APIs, func(api ApplicationAPIDocument) bool { return api.Identifier == identifier })
	if i < 0 {
		return ApplicationAPIDocument{}, false
	}
	return d.APIs[i], true
}

// ErrApplicationAPINotFound reports a resource no API of the project's
// served applications declares.
func ErrApplicationAPINotFound() Error {
	return newError(PrefixApplication.ErrorCodePrefix("api_not_found"), "application: no API of the project has this identifier", nil, nil)
}

// reservedAPIScopes are the OpenID Connect scopes, which are built in and no
// API declares.
var reservedAPIScopes = []string{oidc.ScopeOpenID, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopePhone, oidc.ScopeAddress, oidc.ScopeOfflineAccess}

// The decisions a rule makes.
const (
	decideAllow = "allow"
	decideDeny  = "deny"
	decideAsk   = "ask"
)

// validateApplicationAPIs adds to failures every rule of the authorization
// server doc's `apis` break, keyed by location. The schema has checked
// shapes, enums and patterns.
func validateApplicationAPIs(doc ApplicationDocument, failures map[string]string) {
	clientSlugs := make([]string, len(doc.Clients))
	for i, client := range doc.Clients {
		clientSlugs[i] = client.Slug
	}
	seenSlugs := map[string]bool{}
	seenIdentifiers := map[string]bool{}
	for i, api := range doc.APIs {
		at := fmt.Sprintf("/apis/%d", i)
		if seenSlugs[api.Slug] {
			failures[at+"/slug"] = "another API of the application has this slug"
		}
		seenSlugs[api.Slug] = true
		if err := ValidateAPIIdentifier(api.Identifier); err != nil {
			failures[at+"/identifier"] = err.Error()
		} else if seenIdentifiers[api.Identifier] {
			failures[at+"/identifier"] = "another API of the application has this identifier"
		}
		seenIdentifiers[api.Identifier] = true
		if api.AccessTokenLifetime != "" {
			lifetime, err := time.ParseDuration(api.AccessTokenLifetime)
			if err != nil || lifetime <= 0 || lifetime > MaxAPIAccessTokenLifetime {
				failures[at+"/access_token_lifetime"] = "must be a duration of at most 1h"
			}
		}
		for j, slug := range api.Clients {
			if !slices.Contains(clientSlugs, slug) {
				failures[fmt.Sprintf("%s/clients/%d", at, j)] = "names no client of the application"
			}
		}
		scopes := map[string]bool{}
		for j, scope := range api.Scopes {
			scopeAt := fmt.Sprintf("%s/scopes/%d/name", at, j)
			switch {
			case slices.Contains(reservedAPIScopes, scope.Name):
				failures[scopeAt] = "is an OpenID Connect scope, which is built in"
			case scopes[scope.Name]:
				failures[scopeAt] = "another scope of the API has this name"
			}
			scopes[scope.Name] = true
		}
		validateDecisionActions(at, api, scopes, failures)
	}
}

// validateDecisionActions checks what the schema cannot of an API's actions:
// unique names, a scope the API defines, unique rule names, and approvals
// only on `ask`. Compiling each rule's `when` is the policy engine's.
func validateDecisionActions(at string, api ApplicationAPIDocument, scopes map[string]bool, failures map[string]string) {
	names := map[string]bool{}
	for i, action := range api.Actions {
		actionAt := fmt.Sprintf("%s/actions/%d", at, i)
		if names[action.Name] {
			failures[actionAt+"/name"] = "another action of the API has this name"
		}
		names[action.Name] = true
		if !scopes[action.Scope] {
			failures[actionAt+"/scope"] = "names no scope of the API"
		}
		rules := map[string]bool{}
		for j, rule := range action.Rules {
			ruleAt := fmt.Sprintf("%s/rules/%d", actionAt, j)
			if rules[rule.Name] {
				failures[ruleAt+"/name"] = "another rule of the action has this name"
			}
			rules[rule.Name] = true
			if rule.Approvals != nil && rule.Decide != decideAsk {
				failures[ruleAt+"/approvals"] = "only a rule that decides ask takes approvals"
			}
		}
	}
}

// ValidateAPIIdentifier returns why identifier is not one an API may have:
// an absolute https URL, or http on a loopback host, with no query or
// fragment (RFC 8707 §2), in the canonical form a client sends, since it is
// matched exactly.
func ValidateAPIIdentifier(identifier string) error {
	if strings.ContainsAny(identifier, "?#") {
		return errors.New("an API identifier may not have a query or fragment")
	}
	u, err := httputil.ParseRedirectTarget(identifier)
	if err != nil {
		return err
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !IsLoopbackOrigin(u.Scheme+"://"+u.Host)) {
		return errors.New("an API identifier must be an https URL, or http on a loopback host")
	}
	if u.User != nil {
		return errors.New("an API identifier may not hold user information")
	}
	if u.String() != identifier || u.Host != strings.ToLower(u.Host) {
		return errors.New("the API identifier is not in its canonical form")
	}
	return nil
}

// APIAdmitsClient reports whether a client may get a token for api: any
// client when the API is open to third parties, and otherwise only a
// first-party client of the application that declares it (ADR 082 §5). A
// client that presents a metadata document belongs to no application and is
// never first-party.
func APIAdmitsClient(api ApplicationAPIDocument, apiApplicationID, clientApplicationID string, firstParty bool) bool {
	if api.ThirdParty {
		return true
	}
	return firstParty && clientApplicationID != "" && clientApplicationID == apiApplicationID
}
