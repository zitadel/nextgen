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
	// ScopeAccessRead reads: a scope named `<resource>.read`.
	ScopeAccessRead ScopeAccess = "read"
	// ScopeAccessChange creates or changes: every other verb of a resource,
	// such as `write`, `create` or `set_password`.
	ScopeAccessChange ScopeAccess = "change"
	// ScopeAccessDelete removes: a scope named `<resource>.delete`.
	ScopeAccessDelete ScopeAccess = "delete"
	// ScopeAccessOffline keeps the client connected: `offline_access`, which
	// asks for a refresh token and reaches no API on its own.
	ScopeAccessOffline ScopeAccess = "offline"
)

// ScopeAccessOf classifies scope by its name: the `.read` suffix is read, the
// `.delete` suffix is delete, and anything else an API defines is change.
// The name is the one rule: an operation's own markers do not map onto the
// scopes that gate it.
func ScopeAccessOf(scope string) ScopeAccess {
	switch {
	case scope == oidc.ScopeOfflineAccess:
		return ScopeAccessOffline
	case strings.HasSuffix(scope, ".read"):
		return ScopeAccessRead
	case strings.HasSuffix(scope, ".delete"):
		return ScopeAccessDelete
	default:
		return ScopeAccessChange
	}
}

// ScopeResource is the resource a scope belongs to, the part of its name
// before the verb: `user` for `user.read`. Empty for `offline_access`.
func ScopeResource(scope string) string {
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

// ConsentDefaultGrant is what the consent step grants when an accept names
// no scopes: the preselected ones, so a login component that predates the
// choice grants no write it never showed as one.
func ConsentDefaultGrant(requested []string) []string {
	return slices.DeleteFunc(slices.Clone(requested), func(scope string) bool { return !ConsentPreselected(scope) })
}
