package project

import (
	"encoding/json"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ListOriginsOptions builds the hydrate list query for the given project ids:
// Or(equal project_id…) ordered by created_at, pattern, project_id.
func ListOriginsOptions(projectIDs []string) *database.ListOptions[domain.OriginField] {
	filters := make([]database.Filter[domain.OriginField], len(projectIDs))
	for i, id := range projectIDs {
		filters[i] = database.Equal(database.Col(domain.OriginFieldProjectID), id)
	}
	return &database.ListOptions[domain.OriginField]{
		Filter: database.Or(filters...),
		Pagination: database.Page[domain.OriginField]{
			OrderBy: database.OrderBy[domain.OriginField]{
				Columns: []database.Column[domain.OriginField]{
					database.Col(domain.OriginFieldCreatedAt),
					database.Col(domain.OriginFieldPattern),
					database.Col(domain.OriginFieldProjectID),
				},
			},
		},
	}
}

// AssignOrigins groups listed storage rows onto projects as wire-shaped
// origins (pattern + kind only). Missing projects get an empty slice.
func AssignOrigins(projects []*domain.Project, listed []*domain.Origin) {
	byProject := make(map[string][]domain.Origin, len(projects))
	for _, o := range listed {
		byProject[o.ProjectID] = append(byProject[o.ProjectID], domain.Origin{
			Pattern: o.Pattern,
			Kind:    o.Kind,
		})
	}
	for _, p := range projects {
		origins := byProject[p.ID]
		if origins == nil {
			origins = []domain.Origin{}
		}
		p.Origins = origins
	}
}

// DecodeOrigins decodes the origins column the dialects' project reads select
// beside the project row: a JSON array of [pattern, kind] pairs in created_at,
// pattern order. NULL or an empty array is an empty, non-nil slice, as
// AssignOrigins gives a project without origins.
func DecodeOrigins(raw []byte) ([]domain.Origin, error) {
	origins := []domain.Origin{}
	if len(raw) == 0 {
		return origins, nil
	}
	var pairs [][2]string
	if err := json.Unmarshal(raw, &pairs); err != nil {
		return nil, fmt.Errorf("decode project origins: %w", err)
	}
	for _, pair := range pairs {
		origins = append(origins, domain.Origin{Pattern: pair[0], Kind: domain.OriginKind(pair[1])})
	}
	return origins, nil
}
