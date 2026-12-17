package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// PrefixIDPConnection namespaces connection ids ("conn_01KWH3B..."), the id an
// identity link references.
const PrefixIDPConnection ResourcePrefix = "conn"

// PrefixIDPConnectionRevision namespaces revision ids ("connrev_01KWH3B..."),
// what attempts and releases pin. A revision is a row of its own, so it carries
// its own prefix rather than reusing the connection's.
const PrefixIDPConnectionRevision ResourcePrefix = "connrev"

func ErrIDPConnectionNotFound() Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("not_found"), "identity provider connection: not found", nil, nil)
}

// ErrIDPConnectionFieldImmutable rejects a revision that changes a field the
// connection is identified by: protocol, subject_claim, and issuer, the field
// naming the authority.
// Those values decide which provider account a stored subject belongs to, so
// changing one would repoint existing identities rather than reconfigure
// them. details names the offending field.
func ErrIDPConnectionFieldImmutable(details any) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("field_immutable"), "identity provider connection: the field is fixed for the life of the connection", details, nil)
}

// ErrIDPConnectionPermissionDenied answers a caller whose project grant does
// not reach the operation, such as a viewer revising a connection.
func ErrIDPConnectionPermissionDenied() Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("permission_denied"), "identity provider connection: the caller's project role does not allow this operation", nil, nil)
}

// ErrIDPConnectionRevisionConflict reports a revision that landed on the same
// instant as another revision of the same connection, so neither is newest.
func ErrIDPConnectionRevisionConflict() Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("revision_conflict"), "identity provider connection: another revision of the same connection was created at the same instant", nil, nil)
}

// IDPConnectionDocument holds the few document fields the server reads. The
// rest of the document belongs to the API contract and stays opaque here.
type IDPConnectionDocument struct {
	Protocol     *string `json:"protocol"`
	SubjectClaim *string `json:"subject_claim"`
	Template     *string `json:"template"`
	DisplayName  string  `json:"display_name"`
	OIDC         struct {
		Issuer *string `json:"issuer"`
	} `json:"oidc"`
	IDJAG struct {
		Issuer *string `json:"issuer"`
	} `json:"id_jag"`
}

func ParseIDPConnectionDocument(document []byte) (IDPConnectionDocument, error) {
	var doc IDPConnectionDocument
	err := json.Unmarshal(document, &doc)
	return doc, err
}

// IDPConnectionImmutableFieldsChanged returns the dotted paths of the identity
// fields that next changes against stored (see ErrIDPConnectionFieldImmutable),
// in the order protocol, subject_claim, oidc.issuer, id_jag.issuer. An absent subject_claim
// counts as "sub", because the engine resolves it to that claim (internal/idp).
// protocol is fixed, absent included: a connection signs people in, or not,
// for its whole life, so no identity link loses its provider. The `id_jag`
// block may come and go, but while it stays its issuer is fixed.
func IDPConnectionImmutableFieldsChanged(stored, next []byte) ([]string, error) {
	before, err := ParseIDPConnectionDocument(stored)
	if err != nil {
		return nil, err
	}
	after, err := ParseIDPConnectionDocument(next)
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, field := range []struct {
		path          string
		before, after *string
	}{
		{"protocol", before.Protocol, after.Protocol},
		{"subject_claim", subOrClaim(before.SubjectClaim), subOrClaim(after.SubjectClaim)},
		{"oidc.issuer", before.OIDC.Issuer, after.OIDC.Issuer},
		{"id_jag.issuer", before.IDJAG.Issuer, after.IDJAG.Issuer},
	} {
		if field.path == "id_jag.issuer" && (field.before == nil || field.after == nil) {
			continue
		}
		if !sameString(field.before, field.after) {
			changed = append(changed, field.path)
		}
	}
	return changed, nil
}

var oidcDefaultSubjectClaim = "sub"

// subOrClaim returns claim, or "sub" when it is absent.
func subOrClaim(claim *string) *string {
	if claim == nil {
		return &oidcDefaultSubjectClaim
	}
	return claim
}

func sameString(a, b *string) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

// ErrIDPDiscoveryFailed reports that the provider's discovery document could
// not serve the connection: the fetch failed or timed out, the body did not
// parse, the issuer differs from the configured one, or a needed endpoint
// is absent. The user sees the same generic error as for a misconfigured
// provider; the separate code lets the log tell an unreachable or malformed
// provider from a rejected client. cause is log-only.
func ErrIDPDiscoveryFailed(cause error) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("discovery_failed"), "identity provider connection: discovery failed", nil, cause)
}

// The following errors come from the engine's connection parse, which runs at
// write time after the schema and again at the start of an attempt (defense
// in depth). Each is a distinct kind, so the log names the rule; at sign-in
// the user sees the generic misconfigured-provider error. Where a rule
// applies to one of several fields, details names the field for the client
// and the parent names it for the log; a value never appears in either. The
// messages stay literal so the error schema generator sees them.

// ErrIDPProtocolBlockMissing reports a document whose protocol names a block
// the document does not carry. protocol is the schema enum value.
func ErrIDPProtocolBlockMissing(protocol string) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("protocol_block_missing"), "identity provider connection: the protocol block is missing", map[string]any{"protocol": protocol}, fmt.Errorf("%s block is missing", protocol))
}

func ErrIDPScopesMissingOpenID() Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("scopes_missing_openid"), "identity provider connection: OIDC scopes must contain openid", nil, nil)
}

// ErrIDPEndpointCleartext reports an endpoint that is not https and not on
// localhost. field is the schema field name; the URL itself never appears.
func ErrIDPEndpointCleartext(field string) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("endpoint_cleartext"), "identity provider connection: an endpoint is not https", map[string]any{"field": field}, fmt.Errorf("%s is not https", field))
}

// ErrIDPEndpointsPartial rejects an OIDC block that sets an endpoint without
// every other endpoint the connection needs. details lists the missing ones.
func ErrIDPEndpointsPartial(missing []string) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("endpoints_partial"), "identity provider connection: the endpoints are partially set", map[string]any{"missing": missing}, fmt.Errorf("missing endpoints: %s", strings.Join(missing, ", ")))
}

// ErrIDPExchangeFailed reports that the code exchange yielded no token. One
// code covers the whole step, as discovery_failed does: the token endpoint
// answered with an error such as invalid_grant or with a non-conformant
// body, or no answer arrived because the address was denied, the connection
// failed, or an egress cap struck.
func ErrIDPExchangeFailed(cause error) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("exchange_failed"), "identity provider connection: the code exchange failed", nil, cause)
}

// ErrIDPIDTokenInvalid reports an id_token the engine will not accept: absent
// from the token response, signed with an algorithm outside the allowlist or
// with a key the JWKS endpoint does not serve, or carrying an issuer,
// audience, expiry, or nonce other than the attempt expects.
func ErrIDPIDTokenInvalid(cause error) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("id_token_invalid"), "identity provider connection: the id_token is invalid", nil, cause)
}

// ErrIDPUserinfoFailed reports a userinfo response the engine cannot take
// claims from: no answer, a non-2xx status, a body that is not a JSON
// object, or a sub other than the id_token's.
func ErrIDPUserinfoFailed(cause error) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("userinfo_failed"), "identity provider connection: the userinfo request failed", nil, cause)
}

// ErrIDPSubjectInvalid reports a subject claim the engine cannot key an
// identity on: absent, null, empty, or a boolean, object, or array. The
// cause names the claim and the shape, never the value.
func ErrIDPSubjectInvalid(cause error) Error {
	return newError(PrefixIDPConnection.ErrorCodePrefix("subject_invalid"), "identity provider connection: the subject claim is absent or not a string or number", nil, cause)
}

// IDPConnection is one identity provider connection at one revision. The
// connection row holds identity — id, slug, timestamps — and every edit appends
// a revision holding the configuration document, so an in-flight auth attempt
// can pin the revision it started on.
//
// RevisionID is the connection's newest revision on a get-by-id, get-by-slug or
// list, and the pinned one on a get-revision; Document is that revision's
// document either way. The document is raw JSON, opaque to storage: the API
// contract owns its shape.
type IDPConnection struct {
	ProjectID  string
	ID         string
	Slug       string
	RevisionID string
	Document   []byte
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// IDPConnectionField enumerates the fields of IDPConnection which can be used
// for filtering and ordering in list operations.
type IDPConnectionField uint8

const (
	IDPConnectionFieldUnspecified IDPConnectionField = iota
	IDPConnectionFieldProjectID
	IDPConnectionFieldID
	IDPConnectionFieldSlug
	IDPConnectionFieldRevisionID
	IDPConnectionFieldCreatedAt
	IDPConnectionFieldUpdatedAt
	IDPConnectionFieldDocument
)
