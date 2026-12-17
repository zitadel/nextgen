package domain

import "time"

// PrefixIDPIdentityLink namespaces identity link ids ("connlink_01KWH3B...").
// No API addresses a link by id; GET /users/{user_id}/identity_links lists a
// user's links.
const PrefixIDPIdentityLink ResourcePrefix = "connlink"

// IDPIdentityLink pins one provider subject on one connection to one user.
// ConnectionID is the connection's id (idp_...), never a revision id: the link
// must survive edits to the connection. Rows are never updated.
type IDPIdentityLink struct {
	ProjectID    string
	ID           string
	ConnectionID string
	// Subject is the provider's identifier for the account, compared as an
	// exact string. Never empty.
	Subject   string
	UserID    string
	CreatedAt time.Time
	// ConnectionName is the display name from the connection revision the
	// request's release pins, or from the newest revision otherwise. Filled
	// only by the lists that show it.
	ConnectionName string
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
