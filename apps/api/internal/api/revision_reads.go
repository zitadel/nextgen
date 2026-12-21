package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

func (h *Handler) ListSchemaRevisions(context.Context, api.ListSchemaRevisionsParams) (api.ListSchemaRevisionsRes, error) {
	return nil, domain.ErrNotImplemented()
}

func (h *Handler) GetSchemaRevision(context.Context, api.GetSchemaRevisionParams) (api.GetSchemaRevisionRes, error) {
	return nil, domain.ErrNotImplemented()
}

func (h *Handler) ListFlowDefinitionRevisions(context.Context, api.ListFlowDefinitionRevisionsParams) (api.ListFlowDefinitionRevisionsRes, error) {
	return nil, domain.ErrNotImplemented()
}

func (h *Handler) GetFlowDefinitionRevision(context.Context, api.GetFlowDefinitionRevisionParams) (api.GetFlowDefinitionRevisionRes, error) {
	return nil, domain.ErrNotImplemented()
}

func (h *Handler) ListBrandingRevisions(context.Context, api.ListBrandingRevisionsParams) (api.ListBrandingRevisionsRes, error) {
	return nil, domain.ErrNotImplemented()
}

func (h *Handler) GetBrandingRevision(context.Context, api.GetBrandingRevisionParams) (api.GetBrandingRevisionRes, error) {
	return nil, domain.ErrNotImplemented()
}
