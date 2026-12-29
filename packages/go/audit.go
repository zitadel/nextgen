package zitadel

import (
	"context"
	"encoding/json"
	"time"

	"go.zitadel.com/zitadel/v5/api"
)

// AuditEntry is one thing that happened in a project, or that someone tried
// and was refused.
type AuditEntry struct {
	ID string
	At time.Time
	// Who is the id of the user who did it. It is empty when nobody was signed
	// in: the project secret, a sign-in that failed, or Zitadel on its own.
	Who string
	// Via is the way in: "console", "cli", "mcp" for an agent, or "api" for any
	// other call, an SDK's included. It is empty for what Zitadel did on its
	// own. A later server may name another.
	Via string
	// Action is what happened, such as "project.updated". When it was refused,
	// it is the operation that was tried, such as "updateProject".
	Action string
	// Target is what it happened to, such as the project "proj_123". It is
	// empty when it is about nothing in particular.
	Target AuditTarget
	// Denied is whether it was refused because the person's role doesn't allow
	// it. Then nothing changed.
	Denied bool
}

// AuditTarget is what an AuditEntry is about.
type AuditTarget struct {
	// Type is the kind of thing, such as "project" or "user".
	Type string
	ID   string
}

// Audit says who did what in a project, and which way they came in: the
// console, the CLI, an agent over MCP, or the API. What someone was refused is
// there too.
type Audit struct {
	api *api.Client
}

// auditCategories are all but "request", which holds one event for each API
// call, reads included.
var auditCategories = []api.ListEventsCategoryItem{
	api.ListEventsCategoryItemAuth, api.ListEventsCategoryItemAuthz, api.ListEventsCategoryItemSession,
	api.ListEventsCategoryItemAdmin, api.ListEventsCategoryItemEntity, api.ListEventsCategoryItemPolicy,
	api.ListEventsCategoryItemSignal,
}

// List lists the newest limit things that happened in project, newest first.
func (a *Audit) List(ctx context.Context, project Project, limit int) ([]AuditEntry, error) {
	var entries []AuditEntry
	params := api.ListEventsParams{ProjectID: api.ProjectID(project.ID), Category: auditCategories}
	for len(entries) < limit {
		params.Limit = api.NewOptLimit(api.Limit(min(limit-len(entries), 100)))
		res, err := a.api.ListEvents(ctx, params)
		page, err := answer[*api.ListEventsResponse](res, err)
		if err != nil {
			return nil, err
		}
		for _, event := range page.Events {
			entry, err := auditEntry(event)
			if err != nil {
				return nil, err
			}
			entries = append(entries, entry)
		}
		next := page.NextPageToken.Or("")
		if next == "" {
			break
		}
		params.PageToken = api.NewOptPageToken(next)
	}
	return entries, nil
}

// auditEntry reads what every type of event has in common.
func auditEntry(event api.Event) (AuditEntry, error) {
	var common struct {
		ID         string    `json:"id"`
		EventType  string    `json:"event_type"`
		OccurredAt time.Time `json:"occurred_at"`
		ActorID    string    `json:"actor_id"`
		RequestID  string    `json:"request_id"`
		EntityType string    `json:"entity_type"`
		EntityID   string    `json:"entity_id"`
		Metadata   struct {
			InvokedBy string `json:"invoked_by"`
		} `json:"metadata"`
	}
	body, err := event.MarshalJSON()
	if err == nil {
		err = json.Unmarshal(body, &common)
	}
	if err != nil {
		return AuditEntry{}, err
	}
	entry := AuditEntry{
		ID:     common.ID,
		At:     common.OccurredAt,
		Who:    common.ActorID,
		Via:    common.Metadata.InvokedBy,
		Action: common.EventType,
		Target: AuditTarget{Type: common.EntityType, ID: common.EntityID},
	}
	if entry.Via == "" && common.RequestID != "" {
		entry.Via = "api"
	}
	if denied, ok := event.GetAuthzDeniedEvent(); ok {
		entry.Denied, entry.Action = true, denied.Payload.OperationID
	}
	return entry, nil
}
