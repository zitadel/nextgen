// Package identifier holds the typed identifiers of the library, so that one
// kind of string cannot be passed where another is expected. Secrets and tokens
// are not identifiers and live in the package credential.
package identifier

// ZitadelUserID names one user.
type ZitadelUserID string

// ZitadelClientID names one application.
type ZitadelClientID string

// ZitadelTeamID names one team.
type ZitadelTeamID string

// ZitadelProjectID names one project.
type ZitadelProjectID string

// ZitadelSessionID names one session of the application.
type ZitadelSessionID string

// ZitadelServerSessionID names one session at ZITADEL.
type ZitadelServerSessionID string

// ZitadelKeyID names one key.
type ZitadelKeyID string

// ZitadelScope is one permission in a token.
type ZitadelScope string

// ZitadelRole is one role.
type ZitadelRole string

// ZitadelIssuer is the issuer address. Its original text is used for every
// comparison: the library never adds or strips a slash.
type ZitadelIssuer string

// ZitadelResourceURL is the address of one API and the audience of its tokens.
// Its original text is kept.
type ZitadelResourceURL string

// ZitadelAudience is one value that the aud claim must contain.
type ZitadelAudience string

// ZitadelIdpID names one identity provider, the hint of a login.
type ZitadelIdpID string

// Audience returns the audience of the tokens of this resource.
func (r ZitadelResourceURL) Audience() ZitadelAudience { return ZitadelAudience(r) }

// Strings converts identifiers to plain wire strings.
func Strings[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

// From converts wire strings to identifiers.
func From[T ~string](values []string) []T {
	out := make([]T, len(values))
	for i, v := range values {
		out[i] = T(v)
	}
	return out
}
