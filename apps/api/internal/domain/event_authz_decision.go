package domain

// The payloads of the decision and approval events (docs/design/api/agent-authority.md
// §5), in the authz category. Every one fills user_id, client_id,
// delegation_id and grantor in the envelope, and correlation_id with the
// decision id. The entity types of these events:
const (
	EventEntityDecision = "decision"
	EventEntityApproval = "approval"
	// EventEntityRelation is an object of a project's own model; the
	// entity id is the object, `type:id`.
	EventEntityRelation = "relation"
	// EventEntityAuthorizationModel is an authorization model revision.
	EventEntityAuthorizationModel = "authorization_model"
)

// AuthzDecisionPayload is the payload of authz.decision.allowed, .denied
// and .asked: what was decided and by which revision's rule. Reason is set
// on denied, ApprovalID and Required on asked.
type AuthzDecisionPayload struct {
	API                   string         `json:"api"`
	Action                string         `json:"action"`
	Rule                  string         `json:"rule,omitempty"`
	Resource              string         `json:"resource,omitempty"`
	Context               map[string]any `json:"context"`
	ApplicationRevisionID string         `json:"application_revision_id"`
	Reason                string         `json:"reason,omitempty"`
	ApprovalID            string         `json:"approval_id,omitempty"`
	Required              int            `json:"required,omitempty"`
	// Relations are the relations the rules checked with allowed().
	Relations []AuthzRelationCheck `json:"relations,omitempty"`
}

// AuthzRelationCheck is one relation a decision's rules checked.
type AuthzRelationCheck struct {
	Relation string `json:"relation"`
	Object   string `json:"object"`
	Subject  string `json:"subject"`
	Allowed  bool   `json:"allowed"`
}

// AuthzApprovalAnsweredPayload is the payload of authz.approval.answered.
type AuthzApprovalAnsweredPayload struct {
	DecisionID string `json:"decision_id"`
	Answer     string `json:"answer"`
	ApproverID string `json:"approver_id"`
	Method     string `json:"method"`
}

// AuthzApprovalClosedPayload is the payload of authz.approval.closed.
type AuthzApprovalClosedPayload struct {
	DecisionID string `json:"decision_id"`
	Status     string `json:"status"`
}

// AuthzOutcomeReportedPayload is the payload of authz.outcome.reported.
type AuthzOutcomeReportedPayload struct {
	Outcome string `json:"outcome"`
	Detail  any    `json:"detail,omitempty"`
}

// AuthzOutcomeUnknownPayload is the payload of authz.outcome.unknown.
type AuthzOutcomeUnknownPayload struct {
	ExpiredAt string `json:"expired_at"`
}
