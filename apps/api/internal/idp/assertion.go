package idp

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// assertionIssuerPattern is the connection schema's pattern for the issuer of
// an identity assertion connection: https, with no query string or fragment.
// Unlike an OIDC issuer it has no exception for the local development hosts,
// because the issuer's keys are only ever fetched over TLS.
var assertionIssuerPattern = regexp.MustCompile(`^https://[^\s/?#]+(/[^\s?#]*)?$`)

// AssertionConnection is the token endpoint's view of a pinned identity
// assertion connection: the issuer whose assertions the project's issuer
// trades for access tokens (ADR 082, amendment of 2026-12-04), and the teams
// it maps people into.
type AssertionConnection struct {
	RevisionID string
	Slug       string
	// Issuer is the issuer's URL, compared whole with an assertion's `iss`.
	Issuer string
	// TeamIDs are the teams of the connection's project the mapping names,
	// in the document's order. The issuer signs in a person who is an
	// active member of one of them, and nobody else.
	TeamIDs []string
}

// assertionBody mirrors the stored revision of an identity assertion
// connection. The raw fields are the ones the protocol has no use for: they
// are only checked to be absent.
type assertionBody struct {
	Slug              string `json:"slug"`
	Protocol          string `json:"protocol"`
	IdentityAssertion *struct {
		Issuer string `json:"issuer"`
	} `json:"identity_assertion"`
	Teams []struct {
		Team string `json:"team"`
	} `json:"teams"`
	SubjectClaim   json.RawMessage `json:"subject_claim"`
	ClaimMapping   json.RawMessage `json:"claim_mapping"`
	VerifiedClaims json.RawMessage `json:"verified_claims"`
	Provisioning   json.RawMessage `json:"provisioning"`
	OIDC           json.RawMessage `json:"oidc"`
}

// ParseAssertionConnection turns a stored revision of an identity assertion
// connection into the token endpoint's view, re-checking the rules a grant
// relies on, as [ParseConnection] does for a sign-in connection. revisionID
// may be empty when the parse only checks a document.
func ParseAssertionConnection(revisionID string, body []byte) (AssertionConnection, error) {
	var stored assertionBody
	if err := json.Unmarshal(body, &stored); err != nil {
		return AssertionConnection{}, domain.ErrInternal(fmt.Errorf("decode connection revision: %w", err))
	}
	if stored.Protocol != domain.IDPProtocolIdentityAssertion {
		return AssertionConnection{}, domain.ErrInternal(fmt.Errorf("protocol %q is no identity assertion", stored.Protocol))
	}
	if stored.IdentityAssertion == nil {
		return AssertionConnection{}, domain.ErrIDPProtocolBlockMissing(domain.IDPProtocolIdentityAssertion)
	}
	// The connection finds its people by the assertion's email among the
	// members of its teams, and creates none: it has no subject to link, no
	// claims to map and nothing to provision.
	for _, field := range []struct {
		name  string
		value json.RawMessage
	}{
		{"oidc", stored.OIDC},
		{"subject_claim", stored.SubjectClaim},
		{"claim_mapping", stored.ClaimMapping},
		{"verified_claims", stored.VerifiedClaims},
		{"provisioning", stored.Provisioning},
	} {
		if len(field.value) > 0 {
			return AssertionConnection{}, domain.ErrIDPFieldNotForProtocol(field.name)
		}
	}
	if !assertionIssuerPattern.MatchString(stored.IdentityAssertion.Issuer) {
		return AssertionConnection{}, domain.ErrIDPEndpointCleartext("issuer")
	}
	teamIDs := make([]string, 0, len(stored.Teams))
	for _, mapped := range stored.Teams {
		if !domain.PrefixTeam.Matches(mapped.Team) || slices.Contains(teamIDs, mapped.Team) {
			return AssertionConnection{}, domain.ErrIDPTeamsInvalid()
		}
		teamIDs = append(teamIDs, mapped.Team)
	}
	if len(teamIDs) == 0 {
		return AssertionConnection{}, domain.ErrIDPTeamsInvalid()
	}
	return AssertionConnection{
		RevisionID: revisionID,
		Slug:       stored.Slug,
		Issuer:     stored.IdentityAssertion.Issuer,
		TeamIDs:    teamIDs,
	}, nil
}

// CheckConnection runs the engine's parse for the document's protocol: the
// write-time check after the schema. It returns the teams the connection
// maps people into, which the caller checks against the project.
func CheckConnection(body []byte) (teamIDs []string, err error) {
	var stored struct {
		Protocol          string          `json:"protocol"`
		IdentityAssertion json.RawMessage `json:"identity_assertion"`
		Teams             json.RawMessage `json:"teams"`
	}
	if err := json.Unmarshal(body, &stored); err != nil {
		return nil, domain.ErrInternal(fmt.Errorf("decode connection revision: %w", err))
	}
	if stored.Protocol == domain.IDPProtocolIdentityAssertion {
		connection, err := ParseAssertionConnection("", body)
		return connection.TeamIDs, err
	}
	// A sign-in connection maps its people into no team yet.
	switch {
	case len(stored.IdentityAssertion) > 0:
		return nil, domain.ErrIDPFieldNotForProtocol("identity_assertion")
	case len(stored.Teams) > 0:
		return nil, domain.ErrIDPFieldNotForProtocol("teams")
	}
	_, err = ParseConnection("", body)
	return nil, err
}
