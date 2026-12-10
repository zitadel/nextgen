package domain

import "time"

// PrefixDevMessage is the ID namespace of a message in a project's dev inbox
// (devmsg_<opaque>).
const PrefixDevMessage ResourcePrefix = "devmsg"

// DevInboxRetention is how long the dev inbox keeps a message (on-ramp.md §4).
const DevInboxRetention = 24 * time.Hour

// DevInboxMaxMessages caps how many messages listDevMessages reads.
const DevInboxMaxMessages = 500

func ErrDevInboxPermissionDenied() Error {
	return newError(PrefixDevMessage.ErrorCodePrefix("permission_denied"), "dev inbox: requires the project secret or the project admin role", nil, nil)
}

func ErrDevInboxNotFound() Error {
	return newError(PrefixDevMessage.ErrorCodePrefix("not_found"), "dev inbox: project not found", nil, nil)
}

// DevMessage is a message a project would have sent, kept in its dev inbox
// instead: the project is unclaimed, or its login config names no email
// provider. An agent reads a code from it while it tests a flow.
type DevMessage struct {
	ProjectID string
	ID        string
	// UserID is the user the message is for, empty when it is for no user
	// yet (an invitation).
	UserID   string
	Template string
	From     string
	To       string
	Subject  string
	Text     string
	HTML     string
	// Code is the one-time code the message carries, empty for one that
	// carries none, so an agent need not parse the text.
	Code string
	// Link is the link the message carries, empty for one that carries none.
	Link      string
	CreatedAt time.Time
}
