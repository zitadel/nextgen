package domain

import (
	"slices"
	"strings"

	"github.com/zitadel/oidc/v3/pkg/oidc"
)

// ScopeAccess is what a scope lets a client do, as the consent step groups
// it (ADR 082 §8).
type ScopeAccess string

const (
	// ScopeAccessRead reads: a scope named `<group>.read`.
	ScopeAccessRead ScopeAccess = "read"
	// ScopeAccessChange creates or changes: every other verb of a resource,
	// such as `write`, `create` or `set_password`.
	ScopeAccessChange ScopeAccess = "change"
	// ScopeAccessDelete removes: a scope named `<group>.delete`.
	ScopeAccessDelete ScopeAccess = "delete"
	// ScopeAccessOffline keeps the client connected: `offline_access`, which
	// asks for a refresh token and reaches no API on its own.
	ScopeAccessOffline ScopeAccess = "offline"
)

// ScopeAccessOf classifies scope by the naming rule `<group>.<verb>`: the
// `.read` suffix is read, the `.delete` suffix is delete, and anything else
// an API defines is change. A standard scope that releases claims
// ([ClaimScopes]) reads the person's own data, so it is read. Only an API's
// own declaration of a scope's access is to override it (ADR 082, amendment
// of 2026-12-02); an operation's markers never do, since they do not map
// onto the scopes that gate them.
func ScopeAccessOf(scope string) ScopeAccess {
	switch {
	case scope == oidc.ScopeOfflineAccess:
		return ScopeAccessOffline
	case slices.Contains(ClaimScopes, scope), strings.HasSuffix(scope, ".read"):
		return ScopeAccessRead
	case strings.HasSuffix(scope, ".delete"):
		return ScopeAccessDelete
	default:
		return ScopeAccessChange
	}
}

// ScopeGroup is the group the consent step shows a scope in, by the naming
// rule: the part of its name before the verb, `user` for `user.read`. Empty
// for `offline_access` and for a name without a verb. Only an API's own
// declaration of a scope's group is to override it.
func ScopeGroup(scope string) string {
	if scope == oidc.ScopeOfflineAccess {
		return ""
	}
	resource, _, found := strings.Cut(scope, ".")
	if !found {
		return ""
	}
	return resource
}

// ConsentPreselected reports whether the consent step ticks scope before the
// person chooses: reading, and staying connected. Every change and every
// delete takes a deliberate tick (ADR 082 §8).
func ConsentPreselected(scope string) bool {
	access := ScopeAccessOf(scope)
	return access == ScopeAccessRead || access == ScopeAccessOffline
}

// ConsentRequired reports whether scope is granted only on the consent step,
// even to a first-party client that is otherwise asked none: a scope that
// hands the client a credential of the person's that outlives its grant
// (ADR 095 §5).
func ConsentRequired(scope string) bool {
	return scope == ScopePersonalAccessTokenCreate
}

// ConsentGrant checks chosen, the scopes a person granted on the consent
// step, against requested, the ones the request asked for, and returns them
// in the request's order. chosen must be a subset of requested, and when the
// request asks for any API scope, chosen must hold one: granting nothing is
// what deny is for.
func ConsentGrant(requested, chosen []string) ([]string, error) {
	for _, scope := range chosen {
		if !slices.Contains(requested, scope) {
			return nil, ErrFlowConsentScopesInvalid()
		}
	}
	granted := slices.DeleteFunc(slices.Clone(requested), func(scope string) bool { return !slices.Contains(chosen, scope) })
	if len(APIScopes(requested)) > 0 && len(APIScopes(granted)) == 0 {
		return nil, ErrFlowConsentScopesInvalid()
	}
	return granted, nil
}

// ConsentGrantUnnamed is what an accept that names no scopes grants. When
// the request asks for an API scope it is refused: the person chooses those,
// and a screen that offered no choice must not grant even the reads. A
// request for no API scope grants what starts ticked, `offline_access`.
func ConsentGrantUnnamed(requested []string) ([]string, error) {
	if len(APIScopes(requested)) > 0 {
		return nil, ErrFlowConsentScopesInvalid()
	}
	return slices.DeleteFunc(slices.Clone(requested), func(scope string) bool { return !ConsentPreselected(scope) }), nil
}
