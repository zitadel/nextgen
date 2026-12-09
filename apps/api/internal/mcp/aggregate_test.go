package mcp

import (
	"encoding/json"
	"net/http"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// aggregateEvents pages listEvents as the caller and answers counts: what a
// dashboard asks, in one call, without the events themselves.
func TestAggregateEventsCountsWhatListEventsAnswers(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"events":[` +
		`{"event_type":"auth.check.failed","created_at":"2026-12-09T10:00:00Z"},` +
		`{"event_type":"auth.check.failed","created_at":"2026-12-09T09:00:00Z"},` +
		`{"event_type":"session.established","created_at":"2026-12-08T09:00:00Z"}]}`}
	session := newEndpoint(t, everyScope, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      aggregateTool,
		Arguments: map[string]any{"project_id": "proj_9", "group_by": []string{"event_type", "day"}, "category": []string{"auth"}},
	})
	require.NoError(t, err)
	require.False(t, result.IsError, textOf(t, result))
	var answered aggregateResult
	encoded, err := json.Marshal(result.StructuredContent)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(encoded, &answered))
	assert.Equal(t, 3, answered.Scanned)
	assert.False(t, answered.Truncated)
	assert.Equal(t, []aggregateGroup{
		{Key: map[string]string{"event_type": "auth.check.failed", "day": "2026-12-09"}, Count: 2},
		{Key: map[string]string{"event_type": "session.established", "day": "2026-12-08"}, Count: 1},
	}, answered.Groups)
	assert.Equal(t, "2026-12-08T09:00:00Z", answered.Oldest)

	sent := api.requests()
	require.Len(t, sent, 1, "a page without next_page_token is the last")
	assert.Equal(t, http.MethodGet, sent[0].Method)
	assert.Contains(t, sent[0].Target, "/events?")
	assert.Contains(t, sent[0].Target, "category=auth")
	assert.Contains(t, sent[0].Target, "limit=100")
	assert.NotContains(t, sent[0].Target, "group_by")
}

func TestAggregateEventsIsOfferedWhereListEventsIs(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})
	assert.Contains(t, toolNames(t, e.connectTo(t, "/x/events/readonly", &person{}, testSecret)), aggregateTool)
	assert.NotContains(t, toolNames(t, e.connectTo(t, "/x/users", &person{}, testSecret)), aggregateTool)
}

func TestAggregateEventsRefusesWhatItCannotGroupBy(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"events":[]}`}
	session := newEndpoint(t, everyScope, api).connect(t, &person{})
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      aggregateTool,
		Arguments: map[string]any{"group_by": []string{"password"}},
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Empty(t, api.requests())
}
