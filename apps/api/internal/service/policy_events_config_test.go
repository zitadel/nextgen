package service_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/service"
)

func TestPolicyEventsConfig_Validate(t *testing.T) {
	for _, decisions := range []service.PolicyDecisions{service.PolicyDecisionsNone, service.PolicyDecisionsDeny, service.PolicyDecisionsAll} {
		require.NoError(t, service.PolicyEventsConfig{Decisions: decisions}.Validate())
	}
	for _, decisions := range []service.PolicyDecisions{"", "denied", "ALL"} {
		require.Error(t, service.PolicyEventsConfig{Decisions: decisions}.Validate())
	}
}
