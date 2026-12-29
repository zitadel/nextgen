package api

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// TestEventsAnswerTheRequestClientToAdminsOnly closes ADR 094's escalation
// path 6 for events: the IP and user agent a request came from, and those of
// the visitor its caller named, are answered to an admin of the project, as a
// session's are, and dropped for anyone else the events gate lets read, with
// every other key kept.
func TestEventsAnswerTheRequestClientToAdminsOnly(t *testing.T) {
	t.Parallel()

	stored := json.RawMessage(`{"client":{"ip":"203.0.113.9","user_agent":"Mozilla/5.0 (test)","origin":"https://app.example.com"},
		"visitor":{"ip":"198.51.100.7","user_agent":"Mozilla/5.0 (visitor)","origin":"https://login.example.com"},"trace_id":"abc","parent_span_id":"def"}`)
	getEvent := func(t *testing.T, principal gatePrincipal, adminAllows bool) (*api.RequestAPIEvent, []domain.AuthzCheckParams) {
		t.Helper()
		f := newGateFixture(t, true, true, adminAllows)
		// The target stands in for the platform project, whose events are
		// always visible, so the read goes straight to the statement.
		f.handler.eventService = service.NewEventService(f.handler.pool, contractTarget)
		event := requestAPIEvent(t, stored)
		event.ProjectID = contractTarget
		f.stmts.MockAllStatements.EXPECT().GetEventByID(gomock.Any(), contractTarget, "evt_req").Return(event, nil)

		res, err := f.handler.GetEvent(WithScopeContext(t.Context(), principal.scope), api.GetEventParams{ProjectID: contractTarget, EventID: "evt_req"})
		require.NoError(t, err)
		got, ok := res.(*api.Event).GetRequestAPIEvent()
		require.True(t, ok)
		return &got, f.stmts.recordedChecks()
	}
	client := func(t *testing.T, e *api.RequestAPIEvent) api.EventMetadataClient {
		t.Helper()
		md, ok := e.Metadata.Get()
		require.True(t, ok)
		c, ok := md.Client.Get()
		require.True(t, ok, "the client keeps its other keys")
		return c
	}

	visitor := func(t *testing.T, e *api.RequestAPIEvent) api.EventMetadataVisitor {
		t.Helper()
		v, ok := e.Metadata.Value.Visitor.Get()
		require.True(t, ok, "the visitor keeps its other keys")
		return v
	}

	for _, p := range gatePrincipals {
		t.Run(p.name+"/an admin reads where a request came from", func(t *testing.T) {
			got, checks := getEvent(t, p, true)
			c := client(t, got)
			assert.Equal(t, "203.0.113.9", c.IP.Or(""))
			assert.Equal(t, "Mozilla/5.0 (test)", c.UserAgent.Or(""))
			v := visitor(t, got)
			assert.Equal(t, "198.51.100.7", v.IP.Or(""))
			assert.Equal(t, "Mozilla/5.0 (visitor)", v.UserAgent.Or(""))
			require.Len(t, checks, 2, "the gate, then the admin question")
			assert.Equal(t, viewer, checks[0].Relation)
			assert.Equal(t, admin, checks[1].Relation)
		})
		t.Run(p.name+"/a viewer reads the event without it", func(t *testing.T) {
			got, _ := getEvent(t, p, false)
			c := client(t, got)
			assert.False(t, c.IP.Set, "the IP is an admin's to read")
			assert.False(t, c.UserAgent.Set, "the user agent is an admin's to read")
			assert.Equal(t, "https://app.example.com", c.Origin.Or(""))
			v := visitor(t, got)
			assert.False(t, v.IP.Set, "the visitor's IP is an admin's to read")
			assert.False(t, v.UserAgent.Set, "the visitor's user agent is an admin's to read")
			assert.Equal(t, "https://login.example.com", v.Origin.Or(""))
			md, _ := got.Metadata.Get()
			assert.Equal(t, "abc", md.TraceID.Or(""), "the other keys are kept")
			assert.Equal(t, `"def"`, string(md.AdditionalProps["parent_span_id"]), "unknown keys are kept")
		})
	}

	t.Run("an event without a client is answered as stored", func(t *testing.T) {
		e := requestAPIEvent(t, json.RawMessage(`{"trace_id":"abc"}`))
		redacted, err := withoutRequestClient(e)
		require.NoError(t, err)
		assert.Same(t, e, redacted)
	})

	t.Run("an MCP client's name and version are an admin's to read", func(t *testing.T) {
		redacted, err := withoutRequestClient(requestAPIEvent(t, json.RawMessage(`{"invoked_by":"mcp","mcp":{"client_name":"claude-code","client_version":"2.1.0","protocol_version":"2026-07-28","confirmed":true}}`)))
		require.NoError(t, err)
		assert.JSONEq(t, `{"invoked_by":"mcp","mcp":{"protocol_version":"2026-07-28","confirmed":true}}`, string(redacted.Metadata))
	})

	t.Run("an MCP client with nothing left is dropped", func(t *testing.T) {
		redacted, err := withoutRequestClient(requestAPIEvent(t, json.RawMessage(`{"invoked_by":"mcp","mcp":{"client_name":"claude-code"}}`)))
		require.NoError(t, err)
		assert.JSONEq(t, `{"invoked_by":"mcp"}`, string(redacted.Metadata))
	})

	t.Run("a client with nothing left is dropped", func(t *testing.T) {
		redacted, err := withoutRequestClient(requestAPIEvent(t, json.RawMessage(`{"client":{"ip":"203.0.113.9"}}`)))
		require.NoError(t, err)
		assert.JSONEq(t, `{}`, string(redacted.Metadata))
	})
}
