package events

import (
	"encoding/json"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// The policy of each operation that had one while a policy event's payload
// still held `operation`.
var policyOfOperation = map[string]string{
	domain.OperationPasswordSet: domain.PolicyPassword,
	domain.OperationUserCreate:  domain.PolicySignUp,
	domain.OperationClientAdmit: domain.PolicyClientAdmission,
}

// MarshalWire encodes a domain event as the documented OpenAPI Event JSON
// shape (snake_case). OccurredAtWait is an insert-only hint and is omitted.
func MarshalWire(e *domain.Event) ([]byte, error) {
	payload := NormalizeJSON(e.Payload)
	// A policy event stored before the payload key became `policy` has
	// `operation`, and events are never rewritten (ADR 048).
	if e.EventType == domain.EventTypePolicyCreated || e.EventType == domain.EventTypePolicyUpdated {
		var fields map[string]json.RawMessage
		var operation string
		if json.Unmarshal(payload, &fields) == nil && fields["policy"] == nil && json.Unmarshal(fields["operation"], &operation) == nil {
			name, ok := policyOfOperation[operation]
			if !ok {
				name = operation
			}
			fields["policy"], _ = json.Marshal(name)
			delete(fields, "operation")
			payload, _ = json.Marshal(fields)
		}
	}
	m := map[string]any{
		"id":          e.ID,
		"project_id":  e.ProjectID,
		"event_type":  string(e.EventType),
		"category":    string(e.Category),
		"occurred_at": e.OccurredAt.UTC().Format(time.RFC3339Nano),
		"created_at":  e.CreatedAt.UTC().Format(time.RFC3339Nano),
		"client_id":   e.ClientID,
		"payload":     json.RawMessage(payload),
	}
	if e.TeamID != nil {
		m["team_id"] = *e.TeamID
	}
	if e.ActorID != nil {
		m["actor_id"] = *e.ActorID
	}
	if e.ActorType != nil {
		m["actor_type"] = string(*e.ActorType)
	}
	if e.EntityType != nil {
		m["entity_type"] = *e.EntityType
	}
	if e.EntityID != nil {
		m["entity_id"] = *e.EntityID
	}
	if e.UserID != nil {
		m["user_id"] = *e.UserID
	}
	if e.TokenID != "" {
		m["token_id"] = e.TokenID
	}
	if e.DelegationType != "" {
		m["delegation_type"] = e.DelegationType
	}
	if e.DelegationID != "" {
		m["delegation_id"] = e.DelegationID
	}
	if e.Grantor != "" {
		m["grantor"] = e.Grantor
	}
	if e.Fingerprint != "" {
		m["fingerprint"] = e.Fingerprint
	}
	if e.RequestID != nil {
		m["request_id"] = *e.RequestID
	}
	if e.SessionID != nil {
		m["session_id"] = *e.SessionID
	}
	if e.FlowID != nil {
		m["flow_id"] = *e.FlowID
	}
	if e.CorrelationID != nil {
		m["correlation_id"] = *e.CorrelationID
	}
	meta := NormalizeJSON(e.Metadata)
	if len(meta) > 0 && string(meta) != "{}" && string(meta) != "null" {
		m["metadata"] = json.RawMessage(meta)
	}
	return json.Marshal(m)
}
