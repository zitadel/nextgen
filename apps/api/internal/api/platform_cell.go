package api

import (
	"context"
	"net/http"
	"net/url"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// The cell operations (ADR 102 §7) are the platform admins' (ADR 098 §3): a
// platform admin lists the cells, and adds one only from their own console
// session, signed in within the last 15 minutes, since the join token it
// answers enrolls a server that the platform then answers about platform
// credentials.

func (h *Handler) cells() (*service.CellService, error) {
	if h.platformProjectID == "" || h.pool == nil {
		return nil, domain.ErrRequestNotFound().WithMessage("the deployment has no platform project")
	}
	return service.NewCellService(h.pool, h.platformProjectID), nil
}

// ListCells lists the deployment's cells, for a platform admin.
func (h *Handler) ListCells(ctx context.Context) (api.ListCellsRes, error) {
	cells, err := h.cells()
	if err != nil {
		return nil, err
	}
	if err := h.requirePlatformAdmin(ctx, platformAdminAccess, "only a platform admin lists the cells"); err != nil {
		return nil, err
	}
	list, err := cells.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]api.Cell, 0, len(list))
	for _, c := range list {
		out = append(out, cellResponse(c))
	}
	return &api.ListCellsResponse{Cells: out}, nil
}

// CreateCell adds a pending cell and answers its one-time join token.
func (h *Handler) CreateCell(ctx context.Context, req *api.CreateCellRequest) (api.CreateCellRes, error) {
	cells, err := h.cells()
	if err != nil {
		return nil, err
	}
	if err := h.requirePlatformAdminOwnSession(ctx, "only a platform admin adds a cell"); err != nil {
		return nil, err
	}
	c, joinToken, err := cells.Create(ctx, req.ID, req.Jurisdiction, req.URL.String())
	if err != nil {
		return nil, err
	}
	return &api.CreateCellResponse{
		Cell:               cellResponse(c),
		JoinToken:          joinToken,
		JoinTokenExpiresAt: c.CreatedAt.Add(domain.CellJoinTokenTTL),
	}, nil
}

func cellResponse(c *domain.Cell) api.Cell {
	u, _ := url.Parse(c.URL)
	if u == nil {
		u = &url.URL{}
	}
	return api.Cell{
		ID:           c.ID,
		Jurisdiction: c.Jurisdiction,
		URL:          *u,
		State:        api.CellState(c.State),
		CreatedAt:    c.CreatedAt,
		UpdatedAt:    c.UpdatedAt,
	}
}

func cellErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrCellInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrCellAlreadyExists().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrCellNotPlaced().Code:
		// Only the platform's /_cp/ handlers answer it; a cell's own API never
		// should, but if it does it is a refusal, not a fault.
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrCellMisdirected().Code:
		// Another server serves the request (ADR 102 §8): the edge's to
		// send there, never this server's to relay.
		return errorResponseWithStatusCode(http.StatusMisdirectedRequest, err)
	default:
		return internalErrorResponse(err)
	}
}
