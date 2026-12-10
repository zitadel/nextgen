package domain

import (
	"fmt"
	"slices"
)

// The values of an application's `vouch.create`.
const (
	// VouchCreateAuto creates a user the application vouches for whom no
	// link names yet.
	VouchCreateAuto = "auto"
	// VouchCreateLinkOnly signs in only a user an `app:` link already names.
	VouchCreateLinkOnly = "link_only"
)

// UserSourceVouch is the `source` of a user.created event for a user an
// application's vouch created, beside [EventSourceImport].
const UserSourceVouch = "vouch"

// MaxVouchedUserID bounds the application's own id of a vouched user, in
// bytes.
const MaxVouchedUserID = 255

// ApplicationVouchDocument is an application's `vouch`: its server may
// confirm who is signed in to it during a sign-in flow, instead of asking the
// person to sign in again (docs/design/api/on-ramp.md §2). Absent, the
// application cannot vouch.
type ApplicationVouchDocument struct {
	// Clients are slugs of the application's confidential clients that may
	// vouch.
	Clients []string `json:"clients"`
	// Create is [VouchCreateAuto] or [VouchCreateLinkOnly]; empty is auto.
	Create string `json:"create"`
	// Schema is the user schema (its objectType) a created user follows;
	// empty is the schema the flow runs on.
	Schema string `json:"schema"`
}

// Creates reports whether vouching for a user no link names creates one.
func (v ApplicationVouchDocument) Creates() bool {
	return v.Create != VouchCreateLinkOnly
}

// VouchingClient is the client slug names when it may vouch for the
// application's users: the document lets it, and it is confidential.
func (d ApplicationDocument) VouchingClient(slug string) bool {
	if d.Vouch == nil || !slices.Contains(d.Vouch.Clients, slug) {
		return false
	}
	index := slices.IndexFunc(d.Clients, func(c ApplicationClientDocument) bool { return c.Slug == slug })
	return index >= 0 && d.Clients[index].IsConfidential()
}

// validateApplicationVouch adds to failures what the schema cannot check of
// `vouch`: each client is one of the application's confidential clients.
func validateApplicationVouch(doc ApplicationDocument, failures map[string]string) {
	if doc.Vouch == nil {
		return
	}
	for i, slug := range doc.Vouch.Clients {
		at := fmt.Sprintf("/vouch/clients/%d", i)
		index := slices.IndexFunc(doc.Clients, func(c ApplicationClientDocument) bool { return c.Slug == slug })
		switch {
		case index < 0:
			failures[at] = "names no client of the application"
		case !doc.Clients[index].IsConfidential():
			failures[at] = "names a public client; only a confidential client may vouch"
		}
	}
}

// PrefixVouch is the error-code namespace of vouching. It names no resource.
const PrefixVouch ResourcePrefix = "vouch"

// ErrVouchUserUnknown answers a vouch for a user no link of the application
// names, when the application only links (`create: link_only`).
func ErrVouchUserUnknown() Error {
	return newError(PrefixVouch.ErrorCodePrefix("user_unknown"), "No user is linked to this id of the application, and the application only links existing users.", nil, nil)
}

// ErrVouchEmailTaken answers a vouch that would create a user with an email
// another user of the project holds. Vouching never merges accounts.
func ErrVouchEmailTaken() Error {
	return newError(PrefixVouch.ErrorCodePrefix("email_taken"), "Another user of the project holds this email; vouching never links an existing account by email.", nil, nil)
}

// ErrVouchClientUnauthorized answers a vouch whose HTTP Basic credentials
// authenticate no client of the flow's project.
func ErrVouchClientUnauthorized() Error {
	return newError(PrefixVouch.ErrorCodePrefix("client_unauthorized"), "vouch: authenticate with HTTP Basic as a confidential client of the flow's project", nil, nil)
}

// ErrVouchNotAllowed answers a vouch by a client of the project that its
// application's `vouch.clients` does not name.
func ErrVouchNotAllowed() Error {
	return newError(PrefixVouch.ErrorCodePrefix("not_allowed"), "This client may not vouch: name it in its application's vouch.clients in the login config.", nil, nil)
}

// ErrVouchInvalid answers a vouch whose user the request does not describe
// well enough, such as an empty or too long id; reason says what is wrong.
func ErrVouchInvalid(reason string) Error {
	return newError(PrefixVouch.ErrorCodePrefix("invalid"), "vouch: the user the request describes is not valid", map[string]any{"reason": reason}, nil)
}

// ErrVouchUserInactive answers a vouch for a linked user who is not active:
// a deactivated or locked user is not signed in by their application either.
func ErrVouchUserInactive() Error {
	return newError(PrefixVouch.ErrorCodePrefix("user_inactive"), "The user linked to this id of the application is not active.", nil, nil)
}
