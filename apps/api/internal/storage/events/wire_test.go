package events_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/events"
)

func TestMarshalWire_SnakeCaseOmitsInsertHint(t *testing.T) {
	t.Parallel()
	actor := domain.EventActorTypeHuman
	entityID := "user_1"
	ev := &domain.Event{
		ID:             "evt_1",
		ProjectID:      "proj_1",
		EventType:      domain.EventTypeUserCreated,
		Category:       domain.EventCategoryEntity,
		OccurredAt:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		CreatedAt:      time.Date(2026, 1, 2, 3, 4, 6, 0, time.UTC),
		ClientID:       "cli_1",
		ActorType:      &actor,
		EntityID:       &entityID,
		Payload:        json.RawMessage(`{"user_id":"user_1"}`),
		OccurredAtWait: time.Second,
	}

	raw, err := events.MarshalWire(ev)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, "proj_1", got["project_id"])
	assert.Equal(t, "user.created", got["event_type"])
	assert.NotContains(t, got, "ProjectID")
	assert.NotContains(t, got, "EventType")
	assert.NotContains(t, got, "OccurredAtWait")
}

// The shipper sends what MarshalWire returns, so a sink gets the translated
// payload too.
func TestMarshalWire_PolicyEventStoredWithOperation(t *testing.T) {
	t.Parallel()
	raw, err := events.MarshalWire(&domain.Event{
		ID:        "evt_1",
		ProjectID: "proj_1",
		EventType: domain.EventTypePolicyCreated,
		Category:  domain.EventCategoryEntity,
		Payload:   json.RawMessage(`{"operation":"user.create","revision_id":"rev_1","config":{}}`),
	})
	require.NoError(t, err)

	var got struct {
		Payload map[string]any `json:"payload"`
	}
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, map[string]any{"policy": "sign_up", "revision_id": "rev_1", "config": map[string]any{}}, got.Payload)
}

func TestMarshalWire_GrantEventStoredBeforeRoleAssignments(t *testing.T) {
	t.Parallel()
	for stored, want := range map[domain.EventType]string{
		"authz.granted": "role_assignment.created",
		"authz.revoked": "role_assignment.deleted",
	} {
		raw, err := events.MarshalWire(&domain.Event{
			ID:        "evt_1",
			ProjectID: "proj_1",
			EventType: stored,
			Category:  domain.EventCategoryEntity,
			Payload:   json.RawMessage(`{"relation":"admin","user_id":"user_1"}`),
		})
		require.NoError(t, err)

		var got struct {
			EventType string         `json:"event_type"`
			Payload   map[string]any `json:"payload"`
		}
		require.NoError(t, json.Unmarshal(raw, &got))
		assert.Equal(t, want, got.EventType)
		assert.Equal(t, map[string]any{"role": "admin", "user_id": "user_1"}, got.Payload)
	}
}

func TestMarshalWire_InvitationStoredWithRelation(t *testing.T) {
	t.Parallel()
	raw, err := events.MarshalWire(&domain.Event{
		ID:        "evt_1",
		ProjectID: "proj_1",
		EventType: domain.EventTypeInvitationCreated,
		Category:  domain.EventCategoryEntity,
		Payload:   json.RawMessage(`{"type":"project_member","project_member":{"relation":"viewer"}}`),
	})
	require.NoError(t, err)

	var got struct {
		Payload map[string]any `json:"payload"`
	}
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, map[string]any{"type": "project_member", "project_member": map[string]any{"role": "viewer"}}, got.Payload)
}

func TestStoredEventTypes(t *testing.T) {
	t.Parallel()
	assert.Empty(t, events.StoredEventTypes(nil))
	assert.Equal(t, []string{"user.created"}, events.StoredEventTypes([]string{"user.created"}))
	assert.Equal(t,
		[]string{"role_assignment.created", "authz.granted", "user.created", "role_assignment.deleted", "authz.revoked"},
		events.StoredEventTypes([]string{"role_assignment.created", "user.created", "role_assignment.deleted"}))
	assert.Equal(t,
		[]string{"authz.granted", "role_assignment.created"},
		events.StoredEventTypes([]string{"authz.granted", "role_assignment.created", "authz.granted"}),
		"each type once")
}
