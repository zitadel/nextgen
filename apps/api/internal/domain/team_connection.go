package domain

import (
	"slices"
	"strings"
	"time"
)

// TeamConnectionSlugPrefix starts the slug of every connection a team owns.
// The dot is outside the slug pattern of a declared connection
// (`^[a-z0-9][a-z0-9_-]*$`), so a login config can never name, and so never
// revise, a team's connection.
const TeamConnectionSlugPrefix = "team."

// TeamConnectionSecretRef is the client_secret a team connection's document
// carries. The document schema only takes a variable reference, and a team's
// secret is no variable: it lives encrypted on the team connection, which the
// sign-in reads instead whenever the connection belongs to a team.
const TeamConnectionSecretRef = "${{ TEAM_CONNECTION_CLIENT_SECRET }}"

// TeamConnectionSlug is the slug of the connection teamID owns. A team owns at
// most one connection in the MVP, so the team names it.
func TeamConnectionSlug(teamID string) string {
	return TeamConnectionSlugPrefix + teamID
}

// IsTeamConnectionSlug reports whether slug names a team's connection.
func IsTeamConnectionSlug(slug string) bool {
	return strings.HasPrefix(slug, TeamConnectionSlugPrefix)
}

// TeamConnection is a team's own sign-in: an OIDC connection a B2B customer's
// people sign in through, written at runtime through the API rather than
// declared in the login config (identity model, "Code or API").
//
// The connection's document is an ordinary [IDPConnection] revision, so
// sign-ins pin it and identity links key on it as for any connection. What
// changes in place lives here: whether it is on, the email domains it answers
// for, and its client secret.
type TeamConnection struct {
	ProjectID string
	TeamID    string
	// ConnectionID is the [IDPConnection] holding the document.
	ConnectionID string
	// Issuer is the document's OIDC issuer, which never changes: a token
	// endpoint that trusts the connection's assertions finds it by it.
	Issuer  string
	Enabled bool
	// Domains are the email domains, lowercase, the connection answers for:
	// sign-in finds the connection by them, and it creates only users whose
	// email is in one of them. Each domain belongs to one team of a project.
	Domains []string
	// ClientSecret is the client secret, encrypted with the project's secret
	// key. It is never returned by the API.
	ClientSecret string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// HoldsEmail reports whether email's domain is one of the connection's.
func (c *TeamConnection) HoldsEmail(email string) bool {
	domain, ok := EmailDomain(email)
	if !ok {
		return false
	}
	return slices.Contains(c.Domains, domain)
}

// EmailDomain returns the lowercase domain of an email address, and false
// when value is no address with exactly one @ and a domain after it.
func EmailDomain(value string) (string, bool) {
	local, domain, ok := strings.Cut(strings.TrimSpace(value), "@")
	if !ok || local == "" || domain == "" || strings.Contains(domain, "@") {
		return "", false
	}
	return strings.ToLower(domain), true
}

// TeamConnectionUpdatedPayload is the payload of team.connection.updated. It
// never carries the secret, only whether this change set a new one.
type TeamConnectionUpdatedPayload struct {
	TeamID              string   `json:"team_id"`
	IDPID               string   `json:"idp_id"`
	RevisionID          string   `json:"revision_id"`
	Enabled             bool     `json:"enabled"`
	Domains             []string `json:"domains"`
	ClientSecretChanged bool     `json:"client_secret_changed"`
}

func ErrTeamConnectionNotFound() Error {
	return newError(PrefixTeam.ErrorCodePrefix("connection_not_found"), "the team has no connection", nil, nil)
}

// ErrTeamConnectionDomainTaken refuses a domain another team's connection in
// the project answers for: sign-in finds a connection by its domain, so one
// domain can lead to one team only. details names the domain.
func ErrTeamConnectionDomainTaken(details any) Error {
	return newError(PrefixTeam.ErrorCodePrefix("connection_domain_taken"), "another team's connection already answers for this email domain", details, nil)
}

// ErrTeamConnectionIssuerTaken refuses an issuer another team's connection
// in the project has: a token endpoint that trusts an issuer's assertions
// finds the team by it, so one issuer leads to one team only.
func ErrTeamConnectionIssuerTaken() Error {
	return newError(PrefixTeam.ErrorCodePrefix("connection_issuer_taken"), "another team's connection already has this issuer", nil, nil)
}

// ErrTeamConnectionCreationRefused refuses to create the user a team
// connection's provider asserted outside a sign-in: the email is not
// verified, not of the connection's domains, or the user schema needs more
// than it. The person signs in through the login instead.
func ErrTeamConnectionCreationRefused() Error {
	return newError(PrefixTeam.ErrorCodePrefix("connection_creation_refused"), "the team connection may not create this user", nil, nil)
}

// ErrTeamConnectionSecretRequired refuses the first write of a team's
// connection without a client secret.
func ErrTeamConnectionSecretRequired() Error {
	return newError(PrefixTeam.ErrorCodePrefix("connection_secret_required"), "a new team connection needs its client_secret", nil, nil)
}

// ErrTeamConnectionInvalid refuses a connection the sign-in could not use,
// such as a domain that is no domain. details says what.
func ErrTeamConnectionInvalid(details any) Error {
	return newError(PrefixTeam.ErrorCodePrefix("connection_invalid"), "the team connection is invalid", details, nil)
}
