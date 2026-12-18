package events

import (
	"encoding/json"
	"strings"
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

// The role assignment events' names before grants were called role
// assignments (ADR 099).
var roleAssignmentOfGrantEvent = map[domain.EventType]domain.EventType{
	"authz.granted": domain.EventTypeRoleAssignmentCreated,
	"authz.revoked": domain.EventTypeRoleAssignmentDeleted,
}

// StoredEventTypes is what a filter on the event types named must match in
// storage: those types and, beside a role assignment type, the grant event
// name it was stored under before the rename. MarshalWire reads such an event
// as the role assignment event it is, so a filter on the new name finds it
// too. Each type is named once, in the order first named.
func StoredEventTypes(types []string) []string {
	if len(types) == 0 {
		return types
	}
	stored := make([]string, 0, len(types))
	seen := make(map[string]bool, len(types))
	add := func(eventType string) {
		if !seen[eventType] {
			seen[eventType] = true
			stored = append(stored, eventType)
		}
	}
	for _, eventType := range types {
		add(eventType)
		for grant, renamed := range roleAssignmentOfGrantEvent {
			if string(renamed) == eventType {
				add(string(grant))
			}
		}
	}
	return stored
}

// MarshalWire encodes a domain event as the documented OpenAPI Event JSON
// shape (snake_case). OccurredAtWait is an insert-only hint and is omitted.
func MarshalWire(e *domain.Event) ([]byte, error) {
	payload := NormalizeJSON(e.Payload)
	eventType := e.EventType
	// A grant event the migration to role assignments did not reach (one a
	// deployment still running the old code wrote after it) reads as the
	// role assignment event it is, its relation as the role.
	if renamed, ok := roleAssignmentOfGrantEvent[eventType]; ok {
		eventType = renamed
	}
	switch {
	case eventType == domain.EventTypeRoleAssignmentCreated || eventType == domain.EventTypeRoleAssignmentDeleted:
		payload = renameKey(payload, "relation", "role")
	case strings.HasPrefix(string(eventType), "invitation."):
		var fields map[string]json.RawMessage
		if json.Unmarshal(payload, &fields) == nil && fields["project_member"] != nil {
			member := renameKey(fields["project_member"], "relation", "role")
			if string(member) != string(fields["project_member"]) {
				fields["project_member"] = member
				payload, _ = json.Marshal(fields)
			}
		}
	}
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
		"event_type":  string(eventType),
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

// renameKey is object with its key from renamed to to, unless it already has
// to or is not an object holding from.
func renameKey(object json.RawMessage, from, to string) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(object, &fields) != nil || fields[from] == nil || fields[to] != nil {
		return object
	}
	fields[to] = fields[from]
	delete(fields, from)
	renamed, err := json.Marshal(fields)
	if err != nil {
		return object
	}
	return renamed
}
