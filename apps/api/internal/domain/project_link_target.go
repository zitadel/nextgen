package domain

import (
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/httputil"
)

const defaultLinkTargetPath = "/login"

func ErrProjectLinkTargetInvalid() Error {
	return newError(PrefixProject.ErrorCodePrefix("link_target_invalid"), "the link target is invalid", nil, nil)
}

// LinkTarget is the login page a link opens when the server creates the link
// outside a browser request (ADR 081 §4).
type LinkTarget struct {
	Origin string
	Path   string
}

// NewLinkTarget validates a link target against the origins of its project.
func NewLinkTarget(origin, path string, projectOrigins []Origin) (*LinkTarget, error) {
	normalized, err := NormalizeOrigin(origin)
	if err != nil || !slices.ContainsFunc(projectOrigins, func(o Origin) bool {
		return o.Kind == OriginKindPrimary && o.Pattern == normalized
	}) {
		return nil, linkTargetInvalid("origin", "the link target origin must be a primary origin of the project")
	}
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?#") {
		return nil, linkTargetInvalid("path", "the link target path must start with / and have no query or fragment")
	}
	// A path the parser would rewrite is refused, so the stored path is the checked one.
	if u, err := httputil.ParseRedirectTarget(normalized + path); err != nil || u.String() != normalized+path {
		return nil, linkTargetInvalid("path", "the link target path is not a valid path")
	}
	return &LinkTarget{Origin: normalized, Path: path}, nil
}

// LinkTargetInEffect returns the link target set on the project, or the
// default when none was set. It returns nil when no link target is in effect.
// p.Origins must be loaded.
func (p *Project) LinkTargetInEffect() *LinkTarget {
	if p.LinkTarget != nil {
		return p.LinkTarget
	}
	// The platform project's login is the Console's, which is not at /login.
	if p.ID == PlatformProjectID {
		return nil
	}
	var public, loopback []string
	for _, o := range p.Origins {
		switch {
		case o.Kind != OriginKindPrimary:
		case IsLoopbackOrigin(o.Pattern):
			loopback = append(loopback, o.Pattern)
		default:
			public = append(public, o.Pattern)
		}
	}
	candidates := public
	if len(public) == 0 {
		candidates = loopback
	}
	if len(candidates) != 1 {
		return nil
	}
	return &LinkTarget{Origin: candidates[0], Path: defaultLinkTargetPath}
}

func linkTargetInvalid(field, message string) Error {
	return ErrProjectLinkTargetInvalid().WithMessage(message).
		WithDetails(RequestInvalidFieldDetails{Field: "link_target." + field})
}
