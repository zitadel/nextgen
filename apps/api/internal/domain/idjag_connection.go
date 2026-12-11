package domain

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// AssertionClockSkew is how far an identity assertion's times may be off
// this server's clock.
const AssertionClockSkew = 60 * time.Second

// maxIDJAGIssuerLength bounds the issuer of an `id_jag` block, which every
// token request compares and every delegation stores.
const maxIDJAGIssuerLength = 512

// MaxAssertionLifetime bounds an identity assertion's exp after its iat: an
// assertion is for one exchange, made right away.
const MaxAssertionLifetime = 5 * time.Minute

// IDJAGConnection is what the grant reads of the `id_jag` block of a
// connection's newest revision: whose assertions it trusts and for whom.
type IDJAGConnection struct {
	// ID is the connection's id, which a delegation granted on it names.
	ID string
	// Issuer is the assertions' iss, an https URL compared as an exact
	// string.
	Issuer string
	// Domains are the email domains of the users an assertion may name.
	Domains []string
	// Enabled is false for a connection turned off: it trusts nobody.
	Enabled bool
}

// Covers reports whether an assertion's email is at one of the
// connection's domains: the part after the last @, lowercased, equal to one
// of them. A subdomain is not covered.
func (c *IDJAGConnection) Covers(email string) bool {
	at := strings.LastIndexByte(email, '@')
	if c == nil || at <= 0 || at == len(email)-1 {
		return false
	}
	return slices.Contains(c.Domains, strings.ToLower(email[at+1:]))
}

// Same reports whether c and other trust the same issuer for the same
// domains, turned on or off alike: whether a revision left the connection's
// Cross App Access settings as they were. Two nil connections are the same.
func (c *IDJAGConnection) Same(other *IDJAGConnection) bool {
	if c == nil || other == nil {
		return c == other
	}
	return c.Issuer == other.Issuer && c.Enabled == other.Enabled && slices.Equal(c.Domains, other.Domains)
}

// idjagDocument is the part of a connection document the grant reads.
type idjagDocument struct {
	OIDC           json.RawMessage `json:"oidc"`
	SubjectClaim   json.RawMessage `json:"subject_claim"`
	ClaimMapping   json.RawMessage `json:"claim_mapping"`
	VerifiedClaims json.RawMessage `json:"verified_claims"`
	Provisioning   json.RawMessage `json:"provisioning"`
	IDJAG          *struct {
		Issuer  string   `json:"issuer"`
		Domains []string `json:"domains"`
		Enabled *bool    `json:"enabled"`
	} `json:"id_jag"`
}

// ParseIDJAGConnection reads the Cross App Access settings (the `id_jag`
// block) of the connection id at the revision document, or nil when the
// document has none. The block may sit on a sign-in connection or alone; the
// schema keeps the sign-in fields off a connection without an `oidc` block,
// and this refuses what the schema states, in case a document skipped it.
func ParseIDJAGConnection(id string, document []byte) (*IDJAGConnection, error) {
	var doc idjagDocument
	if err := json.Unmarshal(document, &doc); err != nil {
		return nil, ErrInternal(fmt.Errorf("decode identity provider document: %w", err))
	}
	if doc.IDJAG == nil {
		return nil, nil
	}
	if len(doc.OIDC) == 0 {
		for _, field := range []struct {
			name  string
			value json.RawMessage
		}{
			{"subject_claim", doc.SubjectClaim},
			{"claim_mapping", doc.ClaimMapping},
			{"verified_claims", doc.VerifiedClaims},
			{"provisioning", doc.Provisioning},
		} {
			if len(field.value) > 0 {
				return nil, ErrRequestInvalid().WithDetails(map[string]any{"field": field.name, "reason": "a connection without an oidc block signs nobody in and does not take it"})
			}
		}
	}
	if doc.IDJAG.Issuer == "" || len(doc.IDJAG.Domains) == 0 {
		return nil, ErrRequestInvalid().WithDetails(map[string]any{"field": "id_jag", "reason": "issuer and domains are required"})
	}
	if !validIDJAGIssuer(doc.IDJAG.Issuer) {
		return nil, ErrRequestInvalid().WithDetails(map[string]any{"field": "id_jag.issuer", "reason": "must be a plain https URL of at most 512 characters, without user info, query or fragment"})
	}
	return &IDJAGConnection{
		ID:      id,
		Issuer:  doc.IDJAG.Issuer,
		Domains: slices.Clone(doc.IDJAG.Domains),
		Enabled: doc.IDJAG.Enabled == nil || *doc.IDJAG.Enabled,
	}, nil
}

// validIDJAGIssuer reports whether issuer is a plain https URL: the
// schema's pattern lets through what url.Parse reads otherwise, such as user
// info that hides the real host, and http on localhost, which no issuer of
// assertions this server fetches keys from may use.
func validIDJAGIssuer(issuer string) bool {
	if len(issuer) > maxIDJAGIssuerLength || strings.TrimSpace(issuer) != issuer {
		return false
	}
	u, err := url.Parse(issuer)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil &&
		u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.Opaque == ""
}

// ErrIDPIssuerTaken refuses an `id_jag` block whose issuer another
// connection of the project already trusts: an assertion's issuer leads to
// one connection.
func ErrIDPIssuerTaken() Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("issuer_taken"), "identity provider connection: another connection of the project already trusts this issuer", nil, nil)
}
