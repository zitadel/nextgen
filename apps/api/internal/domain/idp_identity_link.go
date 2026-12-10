package domain

import "time"

// PrefixIDPIdentityLink namespaces identity link ids ("idplink_01KWH3B...").
// No API addresses a link by id; GET /users/{user_id}/identity_links lists a
// user's links.
const PrefixIDPIdentityLink ResourcePrefix = "idplink"

// IDPIdentityLink pins one subject to one user: a provider's subject on one
// connection, or an application's own user id under a source.
// ConnectionID is the connection's id (idp_...), never a revision id: the link
// must survive edits to the connection. Rows are never updated.
type IDPIdentityLink struct {
	ProjectID string
	ID        string
	// ConnectionID and Source: exactly one is set. ConnectionID is empty for
	// an application's link.
	ConnectionID string
	// Source names where an application's link comes from,
	// "app:<application slug>" (docs/design/api/on-ramp.md §2-3); empty for a
	// provider's link. A source holds one subject per user and one user per
	// subject.
	Source string
	// Subject is the provider's identifier for the account, or the
	// application's id for its user, compared as an exact string. Never empty.
	Subject   string
	UserID    string
	CreatedAt time.Time
}

// IDPIdentityLinkField enumerates the fields of IDPIdentityLink which can be
// used for filtering.
type IDPIdentityLinkField uint8

const (
	IDPIdentityLinkFieldUnspecified IDPIdentityLinkField = iota
	IDPIdentityLinkFieldProjectID
	IDPIdentityLinkFieldID
	IDPIdentityLinkFieldConnectionID
	IDPIdentityLinkFieldSubject
	IDPIdentityLinkFieldUserID
	IDPIdentityLinkFieldCreatedAt
	IDPIdentityLinkFieldSource
)

// IdentityLinkSourceAppPrefix starts the source of an application's link.
const IdentityLinkSourceAppPrefix = "app:"

// AppIdentityLinkSource is the source an application's links carry.
func AppIdentityLinkSource(applicationSlug string) string {
	return IdentityLinkSourceAppPrefix + applicationSlug
}
