package domain

import (
	"context"
	"sync"
)

type principalStatusKey struct{}

// PrincipalStatusMemo remembers, for one request, whether a user is active in
// their home project. Every grant check opens with that question
// (ADR 053 §3); asked inside each statement it reads the user's row once per
// statement, and on a multi-region database (CockroachDB POC) that row may
// sit in another region: about one ocean round trip per statement. With a
// memo the store asks it once, reads current, and the checks that follow
// read only the authorization tables. The answer is the request's: the next
// request asks again, so a deactivation takes effect as before.
type PrincipalStatusMemo struct {
	mu     sync.Mutex
	active map[[2]string]bool
}

// WithPrincipalStatusMemo gives ctx an empty memo, for one request.
func WithPrincipalStatusMemo(ctx context.Context) context.Context {
	return context.WithValue(ctx, principalStatusKey{}, &PrincipalStatusMemo{})
}

// PrincipalStatusMemoFrom returns the memo of ctx, or nil when it has none:
// each check then asks the status itself.
func PrincipalStatusMemoFrom(ctx context.Context) *PrincipalStatusMemo {
	memo, _ := ctx.Value(principalStatusKey{}).(*PrincipalStatusMemo)
	return memo
}

// Lookup returns what the memo knows of userID in projectID.
func (m *PrincipalStatusMemo) Lookup(projectID, userID string) (active, known bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active, known = m.active[[2]string{projectID, userID}]
	return active, known
}

// Store records whether userID is active in projectID.
func (m *PrincipalStatusMemo) Store(projectID, userID string, active bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		m.active = make(map[[2]string]bool)
	}
	m.active[[2]string{projectID, userID}] = active
}
