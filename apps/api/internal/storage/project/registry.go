package project

import (
	"encoding/json"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
)

// SplitByCell separates projects this database holds (no cell) from the
// registry entries of projects a cell holds (D94), whose origins the entry
// keeps.
func SplitByCell(projects []*domain.Project) (local, remote []*domain.Project) {
	for _, p := range projects {
		if p.Cell == "" {
			local = append(local, p)
		} else {
			remote = append(remote, p)
		}
	}
	return local, remote
}

// MarshalEntryOrigins encodes a registry entry's origins as the JSON array
// the entry keeps: each origin's pattern and kind, normalized.
func MarshalEntryOrigins(origins []domain.Origin) ([]byte, error) {
	normalized := domain.NormalizeOrigins(origins)
	if normalized == nil {
		normalized = []domain.Origin{}
	}
	b, err := json.Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("encode registry origins: %w", err)
	}
	return b, nil
}

// UnmarshalEntryOrigins decodes what MarshalEntryOrigins wrote.
func UnmarshalEntryOrigins(raw []byte) ([]domain.Origin, error) {
	origins := []domain.Origin{}
	if len(raw) == 0 {
		return origins, nil
	}
	if err := json.Unmarshal(raw, &origins); err != nil {
		return nil, fmt.Errorf("decode registry origins: %w", err)
	}
	return origins, nil
}
