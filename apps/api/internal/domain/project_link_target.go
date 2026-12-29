package domain

import (
	"slices"
	"strings"
	"unicode"

	"github.com/zitadel/nextgen/internal/httputil"
)

func ErrProjectLinkTargetInvalid() Error {
	return newError(PrefixProject.ErrorCodePrefix("link_target_invalid"), "the link target is invalid", nil, nil)
}

// LinkTarget is the URL of the login page a link opens when the server creates
// the link outside a browser request (ADR 081 §4).
type LinkTarget string

// Origin returns the URL up to its path. RemoveOrigin compares it whole, so an
// origin that only prefixes this one is not taken for it.
func (t LinkTarget) Origin() string {
	scheme, rest, _ := strings.Cut(string(t), "://")
	host, _, _ := strings.Cut(rest, "/")
	return scheme + "://" + host
}

// NewLinkTarget validates the origin and the path of a link target against the
// origins of its project, and returns the URL with its origin normalized.
func NewLinkTarget(rawURL string, projectOrigins []Origin) (*LinkTarget, error) {
	// The origin ends where the path, a query or a fragment starts.
	scheme, rest, _ := strings.Cut(rawURL, "://")
	host, path := rest, ""
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		host, path = rest[:i], rest[i:]
	}
	origin := scheme + "://" + host
	normalized, err := NormalizeOrigin(origin)
	// NormalizeOrigin trims, and a URL with a space in it is not a URL.
	if err != nil || strings.ContainsFunc(origin, unicode.IsSpace) || !slices.ContainsFunc(projectOrigins, func(o Origin) bool {
		return o.Kind == OriginKindPrimary && o.Pattern == normalized
	}) {
		return nil, linkTargetInvalid("the link target must start with a primary origin of the project")
	}
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?#") {
		return nil, linkTargetInvalid("the link target must have a path after the origin, and no query or fragment")
	}
	// A path the parser would rewrite is refused, so the stored path is the checked one.
	if u, err := httputil.ParseRedirectTarget(normalized + path); err != nil || u.String() != normalized+path {
		return nil, linkTargetInvalid("the link target is not a valid URL, or is longer than 2048 bytes")
	}
	return new(LinkTarget(normalized + path)), nil
}

func linkTargetInvalid(message string) Error {
	return ErrProjectLinkTargetInvalid().WithMessage(message).
		WithDetails(RequestInvalidFieldDetails{Field: "link_target"})
}
