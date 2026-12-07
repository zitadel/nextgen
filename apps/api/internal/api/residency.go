package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// GetResidencies lists the data residencies a project can be created in, and
// whether a create must name one. Zitadel Cloud offers several and requires
// one; a self-hosted server offers none, and its projects stay where it runs.
func (h *Handler) GetResidencies(_ context.Context) (api.GetResidenciesRes, error) {
	cfg := cell.Load()
	out := make([]api.Residency, 0)
	for _, r := range cfg.Residencies() {
		out = append(out, api.Residency{ID: api.ResidencyID(r.ID), Name: r.Name, Jurisdiction: r.Jurisdiction})
	}
	return &api.ResidenciesResponse{Residencies: out, Required: cfg.ResidencyRequired()}, nil
}

// placeProject is the cell a new project goes to, or "" to create it here.
// A person names a residency; the control plane picks its cell. Naming a
// cell (?cell=) is for platform operators only, so cells stay an operator's
// concern and can be split or moved without any client noticing.
func (h *Handler) placeProject(ctx context.Context, residency api.OptResidencyID) (string, error) {
	return h.placeProjectIn(ctx, cell.Load(), residency)
}

func (h *Handler) placeProjectIn(ctx context.Context, cfg cell.Config, residency api.OptResidencyID) (string, error) {
	if cellID := cell.RequestedCell(ctx); cellID != "" {
		ok, err := h.createdByOperator(ctx)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", domain.ErrProjectCellForbidden()
		}
		return cellID, nil
	}
	r, named := residency.Get()
	switch {
	case cfg.IsCell():
		// The control plane already placed the project here; a residency it
		// passes on names this cell's own.
		if named && string(r) != cell.ResidencyOf(cfg.Self) {
			return "", domain.ErrProjectResidencyUnknown([]string{cell.ResidencyOf(cfg.Self)})
		}
		return "", nil
	case named && !cfg.ResidencyRequired():
		return "", domain.ErrProjectResidencyUnsupported()
	case named:
		cellID, ok := cfg.CellFor(string(r))
		if !ok {
			return "", domain.ErrProjectResidencyUnknown(cfg.ResidencyIDs())
		}
		return cellID, nil
	case cfg.ResidencyRequired():
		return "", domain.ErrProjectResidencyRequired(cfg.ResidencyIDs())
	}
	return "", nil
}

// createdByOperator says the person creating the project (by token, or by
// the console cookie the control plane resolved) is a platform operator.
func (h *Handler) createdByOperator(ctx context.Context) (bool, error) {
	person, ok := projectCreator(ctx)
	if !ok {
		person = cell.Creator(ctx)
	}
	if person == "" || h.platformProjectID == "" {
		return false, nil
	}
	// A token's person may be homed in a customer project; only a person of
	// the platform project can be an operator.
	if scope, ok := GetScopeContext(ctx); ok && scope.PrincipalID == person && scope.ProjectID != h.platformProjectID {
		return false, nil
	}
	return h.platformOperatorWith(ctx, resolver.New(), ScopeContext{
		ProjectID:         h.platformProjectID,
		PrincipalType:     domain.AuthzPrincipalTypeUser,
		PrincipalID:       person,
		PlatformProjectID: h.platformProjectID,
	})
}

// projectResidency is the residency a project's data is kept in: the cell's
// own on a cell, the directory's answer on the control plane, and none on a
// server that keeps every project where it runs. A test swaps it, since the
// cell configuration is read once from the environment.
var projectResidency = cellProjectResidency

func cellProjectResidency(ctx context.Context, projectID string) api.OptResidencyID {
	cfg := cell.Load()
	var cellID string
	switch {
	case cfg.IsCell():
		cellID = cfg.Self
	case cfg.IsControlPlane():
		if dir := cell.DefaultDirectory(); dir != nil {
			cellID, _ = dir.Get(ctx, projectID)
		}
	}
	if r := cell.ResidencyOf(cellID); r != "" {
		return api.NewOptResidencyID(api.ResidencyID(r))
	}
	return api.OptResidencyID{}
}
