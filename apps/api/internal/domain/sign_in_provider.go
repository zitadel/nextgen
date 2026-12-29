package domain

// SignInProvider is an identity provider a login page can offer: a connection
// slug resolved to its display name and template.
type SignInProvider struct {
	Slug     string
	Name     string
	Template string
	// ConnectionID is the connection's stable id. The page never sees it: it is
	// matched against the connection a provider account came through.
	ConnectionID string
}

// HintedProvider is the slug of the provider that an authorization request's
// hint names: the one whose slug is the hint, else the one whose catalog
// template is, so `idp_hint=claude` finds a Claude connection under any slug.
// Two providers of that template leave the choice to the person, and so does a
// hint no provider goes by.
func HintedProvider(hint string, providers []SignInProvider) string {
	if hint == "" {
		return ""
	}
	byTemplate := ""
	for _, p := range providers {
		if p.Slug == hint {
			return p.Slug
		}
		if p.Template == hint {
			if byTemplate != "" {
				return ""
			}
			byTemplate = p.Slug
		}
	}
	return byTemplate
}
