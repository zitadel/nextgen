package domain

import "time"

// TeamTrustedIssuer is an issuer of identity assertions a team trusts, such
// as a Claude organization's `https://identity.anthropic.com/issuers/<id>`:
// its assertions (ID-JAG) get tokens for the team's members by the JWT
// bearer grant. A team has at most one; an issuer is trusted at most once in
// a project.
type TeamTrustedIssuer struct {
	ProjectID string
	TeamID    string
	// Issuer is the assertions' iss, an https URL matched as an exact string.
	Issuer    string
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// AssertionClockSkew is how far an identity assertion's times may be off
// this server's clock.
const AssertionClockSkew = 60 * time.Second

// MaxAssertionLifetime bounds an identity assertion's exp after its iat: an
// assertion is for one exchange, made right away.
const MaxAssertionLifetime = 5 * time.Minute

// TeamTrustedIssuerUpdatedPayload is the payload of team.trusted_issuer.updated.
type TeamTrustedIssuerUpdatedPayload struct {
	Issuer  string `json:"issuer"`
	Enabled bool   `json:"enabled"`
	// PreviousIssuer is the issuer the team trusted before the write, empty
	// when it had none.
	PreviousIssuer string `json:"previous_issuer,omitempty"`
}

// ErrTeamTrustedIssuerNotFound is a team without a trusted issuer.
func ErrTeamTrustedIssuerNotFound() Error {
	return newError(PrefixTeam.ErrorCodePrefix("trusted_issuer_not_found"), "the team has no trusted issuer", nil, nil)
}

// ErrTeamTrustedIssuerInvalid refuses a trusted issuer whose issuer is no
// plain https URL. details names the field.
func ErrTeamTrustedIssuerInvalid(details any) Error {
	return newError(PrefixTeam.ErrorCodePrefix("trusted_issuer_invalid"), "the trusted issuer is invalid", details, nil)
}

// ErrTeamTrustedIssuerTaken refuses an issuer the project already trusts on
// another team: an assertion's issuer leads to one team.
func ErrTeamTrustedIssuerTaken() Error {
	return newError(PrefixTeam.ErrorCodePrefix("trusted_issuer_taken"), "the project already trusts this issuer", nil, nil)
}
