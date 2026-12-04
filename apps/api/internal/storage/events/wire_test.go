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

func TestMarshalWire_DeploymentCreatedRetainedDeployments(t *testing.T) {
	t.Parallel()
	payloadOf := func(eventType domain.EventType, payload string) string {
		raw, err := events.MarshalWire(&domain.Event{EventType: eventType, Payload: json.RawMessage(payload)})
		require.NoError(t, err)
		var got struct {
			Payload json.RawMessage `json:"payload"`
		}
		require.NoError(t, json.Unmarshal(raw, &got))
		return string(got.Payload)
	}

	stored := `{"release_id":"rel_2","retained_deployments":[{"origin":"https://app.test","deployments":[{"deployment_id":"dep_1","release_id":"rel_1"}]}]}`
	assert.Equal(t, stored, payloadOf(domain.EventTypeDeploymentCreated, stored), "a stored list is passed through")
	assert.JSONEq(t, `{"release_id":"rel_1","retained_deployments":[]}`, payloadOf(domain.EventTypeDeploymentCreated, `{"release_id":"rel_1"}`))
	assert.Equal(t, `{"release_id":"rel_1"}`, payloadOf(domain.EventTypeReleaseCreated, `{"release_id":"rel_1"}`), "other types are untouched")
}
