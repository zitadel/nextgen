package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

// A decision's events carry the delegation type the caller's token was
// issued with (auth.token.issued), not the API client's own direct call.
func TestDecisionCallerChain_EventDelegationType(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		caller domain.DecisionCallerChain
		want   string
	}{
		"exchanged token": {
			caller: domain.DecisionCallerChain{UserID: "user_alice", ClientID: "client_agent", Act: json.RawMessage(`{"sub":"client_agent"}`), DelegationID: "dlg_1"},
			want:   "exchanged",
		},
		"identity assertion or consent": {
			caller: domain.DecisionCallerChain{UserID: "user_alice", ClientID: "client_claude", DelegationID: "dlg_2"},
			want:   "delegated",
		},
		"client acting as itself": {
			caller: domain.DecisionCallerChain{ClientID: "client_agent"},
			want:   "direct",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.caller.EventDelegationType())
		})
	}
}
