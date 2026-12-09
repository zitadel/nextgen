package domain

// DecisionAction is one action an API wants Zitadel to decide, declared in
// the API's `actions` in the application document (contracts
// docs/design/api/agent-authority.md §3). The API passes Context with each
// call to requestDecision; Rules decide it, first match wins, and no match
// denies.
type DecisionAction struct {
	// Name is unique in the API: [a-z][a-z0-9_.-]*.
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Scope is the scope of the API the caller's token must hold.
	Scope string `json:"scope,omitempty"`
	// Context maps each key the API passes to its type: string, number or
	// boolean.
	Context map[string]string `json:"context,omitempty"`
	Rules   []DecisionRule    `json:"rules"`
}

// DecisionRule is one rule of an action. A rule without When always
// matches.
type DecisionRule struct {
	Name string `json:"name"`
	// When is a CEL expression over context, caller and action.
	When string `json:"when,omitempty"`
	// Decide is allow, deny or ask.
	Decide string `json:"decide"`
	// Approvals is how many people must approve an ask; nil means one.
	Approvals *int `json:"approvals,omitempty"`
}

// The answers a rule gives.
const (
	DecideAllow = "allow"
	DecideDeny  = "deny"
	DecideAsk   = "ask"
)

// The types a context key may have.
const (
	DecisionContextString  = "string"
	DecisionContextNumber  = "number"
	DecisionContextBoolean = "boolean"
)

// RequiredApprovals is how many people must approve an ask of the rule.
func (r DecisionRule) RequiredApprovals() int {
	if r.Approvals == nil {
		return 1
	}
	return *r.Approvals
}
