package domain

import "time"

// PrefixIDPIdentityLink namespaces identity link ids ("idplink_01KWH3B...").
// No API addresses a link by id; GET /users/{user_id}/identity_links lists a
// user's links.
const PrefixIDPIdentityLink ResourcePrefix = "idplink"

// IDPIdentityLink pins one provider subject on one connection to one user.
// ConnectionID is the connection's id (idp_...), never a revision id: the link
// must survive edits to the connection. Rows are never updated.
type IDPIdentityLink struct {
	ProjectID    string
	ID           string
	ConnectionID string
	// ConnectionName is the display name of the connection, read from the
	// newest revision of its document. Reads fill it; a write leaves it empty.
	ConnectionName string
	// Subject is the provider's identifier for the account, compared as an
	// exact string. Never empty.
	Subject string
	// Email is the email the provider reported for the account when the link
	// was created. Empty when the provider sent none, and for links created
	// before it was recorded, so a read leaves it empty for those.
	Email     string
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
)
