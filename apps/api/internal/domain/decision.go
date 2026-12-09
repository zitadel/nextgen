package domain

// DecisionAction is one action an API wants decided at use, an entry of the
// API's `actions` (docs/design/api/agent-authority.md §3). The Decisions
// lane evaluates it; the application document only carries it.
type DecisionAction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Scope is one of the API's scopes; the caller's token must hold it.
	Scope string `json:"scope"`
	// Context maps each key the API passes with a call to its type:
	// `string`, `number` or `boolean`.
	Context map[string]string `json:"context,omitempty"`
	// Rules are tried in order; the first that matches decides.
	Rules []DecisionRule `json:"rules"`
}

// DecisionRule is one rule of an action.
type DecisionRule struct {
	Name string `json:"name"`
	// When is a CEL expression; empty always matches.
	When   string `json:"when,omitempty"`
	Decide string `json:"decide"`
	// Approvals is how many people must approve an `ask`; nil is one.
	Approvals *int `json:"approvals,omitempty"`
}
