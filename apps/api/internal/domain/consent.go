package domain

import (
	"slices"
	"time"
)

const (
	// PrefixConsent prefixes the id of a consent (ADR 047): what a person let
	// a client do with an API (ADR 082 §8).
	PrefixConsent ResourcePrefix = "consent"
	// ConsentTTL is how long a remembered consent stands after the person
	// last answered the consent step (ADR 082, amendment of 2026-12-02).
	// Skipping the step does not renew it, so an assured client asks again
	// at most this often. How long it should be, whether use should renew
	// it, and whether it becomes a policy setting are open until the policy
	// work decides them (the amendment's open question).
	ConsentTTL = 90 * 24 * time.Hour
)

// ErrConsentNotFound is a consent the person does not have: unknown, or
// another person's.
func ErrConsentNotFound() Error {
	return newError(PrefixConsent.ErrorCodePrefix("not_found"), "consent: not found", nil, nil)
}

// Consent is what a person consented to a client doing with an API, kept per
// person, client and API (ADR 082 §8, amendment of 2026-12-02).
type Consent struct {
	ProjectID string
	ID        string
	UserID    string
	ClientID  string
	// Resource is the API, by the identifier the request named as its
	// `resource`. Empty for a request that named none.
	Resource string
	// Scopes are the scopes the person granted, and Declined the ones they
	// were offered and left unticked. Both record every answer, one to a
	// scope that is never remembered too: such an answer is shown to the
	// person, but ticks nothing and skips no step.
	Scopes   []string
	Declined []string
	// ClientDigest is the client as the server read it when the person
	// answered: a client that changed is asked again.
	ClientDigest string
	// SessionID is the session the person last answered the step in.
	SessionID string
	// ClientName is the name the client is shown under, filled in only by
	// the list that shows it. Empty when no stored client holds the client.
	ClientName string
	CreatedAt  time.Time
	// UpdatedAt is when the person last answered the step.
	UpdatedAt time.Time
	ExpiresAt time.Time
}

// StoredClient is a client an application of the project stores, read with
// the newest revision document of that application.
type StoredClient struct {
	ClientID string
	Slug     string
	Document []byte
}

// Live reports whether the consent still stands at now.
func (c *Consent) Live(now time.Time) bool {
	return c != nil && now.Before(c.ExpiresAt)
}

// Answered returns the scopes of requested a skipped step issues, and
// whether the person already answered for every one of them: each was
// granted or declined, or is never remembered (never reports true), which a
// skip does not issue. A request for an API scope skips only when one of its
// API scopes was granted, since granting nothing is what deny is for.
func (c *Consent) Answered(requested []string, never func(string) bool) (granted []string, ok bool) {
	if c == nil {
		return nil, false
	}
	granted = []string{}
	for _, scope := range requested {
		switch {
		case never != nil && never(scope):
		case slices.Contains(c.Scopes, scope):
			granted = append(granted, scope)
		case slices.Contains(c.Declined, scope):
		default:
			return nil, false
		}
	}
	if len(APIScopes(requested)) > 0 && len(APIScopes(granted)) == 0 {
		return nil, false
	}
	return granted, true
}

// Withdraws reports whether an answer of the step that offered offered and
// granted granted takes back a scope the consent grants. It reads what the
// consent holds, not whether it still counts: a refresh grant outlives an
// expired consent, and the client's document changing.
func (c *Consent) Withdraws(offered, granted []string) bool {
	return c != nil && slices.ContainsFunc(offered, func(scope string) bool {
		return !slices.Contains(granted, scope) && slices.Contains(c.Scopes, scope)
	})
}

// RememberConsent is what a consent holds after the person answered the
// step: for each scope the step offered, their answer, granted or declined;
// for each scope it did not offer, the answer it held before. Both results
// are sorted.
func RememberConsent(remembered *Consent, offered, granted []string) (scopes, declined []string) {
	scopes, declined = []string{}, []string{}
	if remembered != nil {
		for _, scope := range remembered.Scopes {
			if !slices.Contains(offered, scope) {
				scopes = append(scopes, scope)
			}
		}
		for _, scope := range remembered.Declined {
			if !slices.Contains(offered, scope) {
				declined = append(declined, scope)
			}
		}
	}
	for _, scope := range offered {
		if slices.Contains(granted, scope) {
			scopes = append(scopes, scope)
		} else {
			declined = append(declined, scope)
		}
	}
	slices.Sort(scopes)
	slices.Sort(declined)
	return slices.Compact(scopes), slices.Compact(declined)
}
