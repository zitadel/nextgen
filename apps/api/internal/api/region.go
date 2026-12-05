package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/region"
)

// ListRegions lists the database regions a project can be created in, the
// primary one first; none on a database without regions.
func (h *Handler) ListRegions(context.Context) (api.ListRegionsRes, error) {
	regions := region.List()
	resp := &api.ListRegionsResponse{Regions: make([]api.Region, 0, len(regions))}
	for _, r := range regions {
		reg := api.Region{Name: r.Name, Primary: r.Primary}
		if r.Residency != "" {
			reg.Residency = api.NewOptString(r.Residency)
		}
		resp.Regions = append(resp.Regions, reg)
	}
	return resp, nil
}
