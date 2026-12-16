package domain

import (
	"encoding/json"
	"time"
)

// CellOutboxKind is what a cell's outbox item tells the platform (ADR 102 §4).
type CellOutboxKind string

const (
	// CellOutboxSummary: a project's name or origins changed.
	CellOutboxSummary CellOutboxKind = "summary"
	// CellOutboxDeletion: a project was deleted.
	CellOutboxDeletion CellOutboxKind = "deletion"
	// CellOutboxEvent: a request.api event of a platform person.
	CellOutboxEvent CellOutboxKind = "event"
)

// CellOutboxItem is one call a cell owes the platform, kept in the cell's
// database until the platform answers it with 2xx.
type CellOutboxItem struct {
	// Seq orders the items; the database assigns it.
	Seq  int64
	Kind CellOutboxKind
	// Key is what makes two items the same: a newer one replaces the older.
	// One summary and one deletion per project, one item per event.
	Key       string
	ProjectID string
	// Payload is the call's body: a cell.ProjectSummary, a
	// cell.ProjectDeletion or a cell.Event.
	Payload json.RawMessage
	// Revision grows with every replacement, so a send that read an older
	// revision does not delete the newer one.
	Revision      int64
	Attempts      int
	NextAttemptAt time.Time
	LastError     string
	CreatedAt     time.Time
}

// NewCellOutboxItem is an item of kind about projectID, due now. key names
// what it replaces: the project for a summary or deletion, the event's id
// for an event.
func NewCellOutboxItem(kind CellOutboxKind, key, projectID string, payload any, now time.Time) (*CellOutboxItem, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to encode the outbox item")
	}
	return &CellOutboxItem{
		Kind:          kind,
		Key:           string(kind) + ":" + key,
		ProjectID:     projectID,
		Payload:       raw,
		NextAttemptAt: now,
		CreatedAt:     now,
	}, nil
}
