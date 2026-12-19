package project

import (
	"encoding/json"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
)

// appliedRevision is one stored entry of a project's applied revisions.
type appliedRevision struct {
	Kind       string `json:"kind"`
	Handle     string `json:"handle"`
	RevisionID string `json:"revision_id"`
}

// MarshalAppliedRevisions encodes the revisions configuration files last
// saved, for the projects table's applied_revisions column.
func MarshalAppliedRevisions(pointers []domain.ReleasePointer) ([]byte, error) {
	entries := make([]appliedRevision, len(pointers))
	for i, pointer := range pointers {
		entries[i] = appliedRevision{Kind: pointer.Kind.String(), Handle: pointer.Handle, RevisionID: pointer.RevisionID}
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return nil, fmt.Errorf("encode applied revisions: %w", err)
	}
	return encoded, nil
}

// UnmarshalAppliedRevisions decodes the applied_revisions column. An empty
// column holds no revisions.
func UnmarshalAppliedRevisions(encoded []byte) ([]domain.ReleasePointer, error) {
	if len(encoded) == 0 {
		return nil, nil
	}
	var entries []appliedRevision
	if err := json.Unmarshal(encoded, &entries); err != nil {
		return nil, fmt.Errorf("decode applied revisions: %w", err)
	}
	pointers := make([]domain.ReleasePointer, len(entries))
	for i, entry := range entries {
		kind, err := domain.ReleasePointerKindString(entry.Kind)
		if err != nil {
			return nil, fmt.Errorf("decode applied revisions: %w", err)
		}
		pointers[i] = domain.ReleasePointer{Kind: kind, Handle: entry.Handle, RevisionID: entry.RevisionID}
	}
	return pointers, nil
}
