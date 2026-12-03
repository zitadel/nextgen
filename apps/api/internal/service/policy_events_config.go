package service

import "fmt"

// PolicyDecisions selects which policy decisions are recorded as events
// (ADR 093).
type PolicyDecisions string

const (
	PolicyDecisionsNone PolicyDecisions = "none"
	PolicyDecisionsDeny PolicyDecisions = "deny"
	PolicyDecisionsAll  PolicyDecisions = "all"
)

// PolicyEventsConfig configures the events a policy evaluation records.
type PolicyEventsConfig struct {
	Decisions PolicyDecisions `mapstructure:"decisions"`
}

// Validate refuses a value that names no selection, so a typo does not
// silently record nothing.
func (c PolicyEventsConfig) Validate() error {
	switch c.Decisions {
	case PolicyDecisionsNone, PolicyDecisionsDeny, PolicyDecisionsAll:
		return nil
	}
	return fmt.Errorf("events.policy.decisions must be %q, %q or %q, got %q",
		PolicyDecisionsNone, PolicyDecisionsDeny, PolicyDecisionsAll, c.Decisions)
}
