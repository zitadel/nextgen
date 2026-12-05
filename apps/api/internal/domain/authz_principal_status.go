package domain

import (
	"context"
	"sync"
	"time"
)

type principalStatusKey struct{}

// PrincipalStatusMemo remembers, for one request, whether a user is active in
// their home project. Every grant check opens with that question
// (ADR 053 §3); asked inside each statement it reads the user's row once per
// statement, and on a multi-region database (CockroachDB POC) that row may
// sit in another region: about one ocean round trip per statement. With a
// memo the store asks it once, from the local copy first (about 4 s stale,
// a deny read again current), and the checks that follow read only the
// authorization tables. An answer is kept for principalStatusMaxAge at
// most, so a long request asks again, and the next request always does.
type PrincipalStatusMemo struct {
	mu     sync.Mutex
	active map[[2]string]principalStatus
}

type principalStatus struct {
	active bool
	at     time.Time
}

// principalStatusMaxAge bounds how long a request trusts a status it read:
// a deactivation then reaches a running request within the copy's lag plus
// this.
const principalStatusMaxAge = 2 * time.Second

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
	st, ok := m.active[[2]string{projectID, userID}]
	if !ok || time.Since(st.at) > principalStatusMaxAge {
		return false, false
	}
	return st.active, true
}

// Store records whether userID is active in projectID.
func (m *PrincipalStatusMemo) Store(projectID, userID string, active bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		m.active = make(map[[2]string]principalStatus)
	}
	m.active[[2]string{projectID, userID}] = principalStatus{active: active, at: time.Now()}
}
