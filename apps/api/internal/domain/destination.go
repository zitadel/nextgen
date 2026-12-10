package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PrefixDestination is the dialect-minted ID prefix for destinations
// (dst_<opaque>) and the public error-code prefix (dst.not_found).
const PrefixDestination ResourcePrefix = "dst"

// DestinationType is how a destination receives events.
type DestinationType string

const (
	// DestinationTypeWebhook POSTs batches of events, signed with the
	// destination's secret (Zitadel-Signature).
	DestinationTypeWebhook DestinationType = "webhook"
	// DestinationTypeOTLP sends one OTLP/HTTP log record per event.
	DestinationTypeOTLP DestinationType = "otlp"
)

// DestinationPauseAfter is how long a destination may fail before it is
// paused (agent-authority.md §6).
const DestinationPauseAfter = 24 * time.Hour

// MaxDestinationsPerProject bounds how many destinations one project holds.
const MaxDestinationsPerProject = 10

// Destination sends a project's events to the customer's own systems
// (agent-authority.md §6). It is the project's own resource; the operator's
// sinks ([EventSink]) stay for the platform.
type Destination struct {
	ProjectID string
	ID        string
	Name      string
	Type      DestinationType
	URL       string
	// EncryptedSecret is the webhook signing secret, encrypted with the
	// project's secret key. Empty for OTLP.
	EncryptedSecret string
	CreatedAt       time.Time

	Delivery DestinationDelivery
}

// DestinationDelivery is where a destination's delivery stands. The cursor
// (CursorCreatedAt, CursorEventID) is the last event delivered, keyset-ordered
// as the events list is; a destination starts at its creation and is never
// sent the events before it.
type DestinationDelivery struct {
	CursorCreatedAt time.Time
	CursorEventID   string

	LastDeliveredAt *time.Time
	LastError       string
	LastErrorAt     *time.Time
	// FailingSince is when the destination started failing, nil while it
	// delivers.
	FailingSince *time.Time
	// Attempts counts the failed attempts in a row.
	Attempts int
	// NextAttemptAt is when the next attempt may run, nil for at once.
	NextAttemptAt *time.Time
	// PausedAt is when the destination was paused after failing for
	// [DestinationPauseAfter]; a paused destination is not sent anything.
	PausedAt *time.Time
}

// Failed records a failed attempt at now: the error, and when the next
// attempt may run, backing off exponentially from 5 seconds to 10 minutes.
// A destination failing for [DestinationPauseAfter] is paused.
func (d *DestinationDelivery) Failed(now time.Time, err error) {
	d.LastError = truncate(err.Error(), 1024)
	d.LastErrorAt = &now
	if d.FailingSince == nil {
		d.FailingSince = &now
	}
	d.Attempts++
	backoff := 5 * time.Second << min(d.Attempts-1, 7)
	backoff = min(backoff, 10*time.Minute)
	next := now.Add(backoff)
	d.NextAttemptAt = &next
	if now.Sub(*d.FailingSince) >= DestinationPauseAfter {
		d.PausedAt = &now
	}
}

// Delivered records that the events up to and including the one at
// (createdAt, eventID) were delivered at now.
func (d *DestinationDelivery) Delivered(now, createdAt time.Time, eventID string) {
	d.CursorCreatedAt, d.CursorEventID = createdAt, eventID
	d.LastDeliveredAt = &now
	d.FailingSince, d.NextAttemptAt = nil, nil
	d.Attempts = 0
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// DestinationSignatureHeader is the header a webhook delivery is signed in.
const DestinationSignatureHeader = "Zitadel-Signature"

// SignDestinationBody is the Zitadel-Signature value of body sent at t:
// "t=<unix>,v1=<hex HMAC-SHA256 of "<unix>.<body>">".
func SignDestinationBody(secret string, t time.Time, body []byte) string {
	ts := strconv.FormatInt(t.Unix(), 10)
	return "t=" + ts + ",v1=" + destinationMAC(secret, ts, body)
}

// VerifyDestinationSignature checks a Zitadel-Signature header against body,
// refusing a timestamp further than tolerance from now. A receiver does what
// it does; the server uses it in tests and the docs show it.
func VerifyDestinationSignature(secret, header string, body []byte, now time.Time, tolerance time.Duration) error {
	var ts, mac string
	for part := range strings.SplitSeq(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch key {
		case "t":
			ts = value
		case "v1":
			mac = value
		}
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || mac == "" {
		return fmt.Errorf("malformed %s header", DestinationSignatureHeader)
	}
	if d := now.Sub(time.Unix(unix, 0)); d > tolerance || d < -tolerance {
		return fmt.Errorf("signature timestamp outside tolerance")
	}
	if !hmac.Equal([]byte(mac), []byte(destinationMAC(secret, ts, body))) {
		return fmt.Errorf("signature mismatch")
	}
	return nil
}

func destinationMAC(secret, ts string, body []byte) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(ts))
	h.Write([]byte("."))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// NewDestinationSecret mints a webhook signing secret: "whsec_" and 32
// random bytes.
func NewDestinationSecret() (string, error) {
	plain, err := randomSecret(32)
	if err != nil {
		return "", err
	}
	return "whsec_" + plain, nil
}

// ErrDestinationInvalid refuses a destination's name, type or URL; the
// message says which, with WithMessage.
func ErrDestinationInvalid() Error {
	return newError(PrefixDestination.ErrorCodePrefix("invalid"), "destination: invalid", nil, nil)
}

func ErrDestinationNotFound() Error {
	return newError(PrefixDestination.ErrorCodePrefix("not_found"), "destination not found", nil, nil)
}

func ErrDestinationPermissionDenied() Error {
	return newError(PrefixDestination.ErrorCodePrefix("permission_denied"), "insufficient permissions to manage destinations", nil, nil)
}

func ErrDestinationAlreadyExists() Error {
	return newError(PrefixDestination.ErrorCodePrefix("already_exists"), "a destination with this name already exists in the project", nil, nil)
}

func ErrDestinationLimit() Error {
	return newError(PrefixDestination.ErrorCodePrefix("limit"), "a project holds at most 10 destinations", nil, nil)
}
