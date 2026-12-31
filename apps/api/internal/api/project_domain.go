package api

import (
	"context"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// projectDomainErrorResponse maps the dom.* errors to their statuses.
func projectDomainErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrProjectDomainNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrProjectDomainPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrProjectDomainInvalid().Code, domain.ErrProjectDomainReserved().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrProjectDomainLimit().Code, domain.ErrProjectDomainTaken().Code,
		domain.ErrProjectDomainNotProven(nil).Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

// ListProjectDomains lists the hostnames a project serves its login on.
func (h *Handler) ListProjectDomains(ctx context.Context, params api.ListProjectDomainsParams) (api.ListProjectDomainsRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, domainAccess, opRead); err != nil {
		return nil, err
	}
	listed, err := h.projectDomainService.List(ctx, service.ListProjectDomainsRequest{
		ProjectID: projectID,
		Limit:     int(params.Limit.Or(0)),
		PageToken: string(params.PageToken.Or("")),
	})
	if err != nil {
		return nil, err
	}
	resp := &api.ListProjectDomainsResponse{Domains: make([]api.ProjectDomain, 0, len(listed.Domains))}
	for _, projectDomain := range listed.Domains {
		resp.Domains = append(resp.Domains, *h.projectDomainToAPI(projectDomain))
	}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
}

// AddProjectDomain stores a hostname as pending.
func (h *Handler) AddProjectDomain(ctx context.Context, req *api.AddProjectDomainRequest, params api.AddProjectDomainParams) (api.AddProjectDomainRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, domainAccess, opWrite); err != nil {
		return nil, err
	}
	added, err := h.projectDomainService.Add(ctx, projectID, req.Hostname)
	if err != nil {
		return nil, err
	}
	return h.projectDomainToAPI(added), nil
}

// GetProjectDomain reads one of a project's domains.
func (h *Handler) GetProjectDomain(ctx context.Context, params api.GetProjectDomainParams) (api.GetProjectDomainRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, domainAccess, opRead); err != nil {
		return nil, err
	}
	projectDomain, err := h.projectDomainService.Get(ctx, projectID, string(params.DomainID))
	if err != nil {
		return nil, err
	}
	return h.projectDomainToAPI(projectDomain), nil
}

// VerifyProjectDomain asks DNS for the domain's record.
func (h *Handler) VerifyProjectDomain(ctx context.Context, params api.VerifyProjectDomainParams) (api.VerifyProjectDomainRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, domainAccess, opWrite); err != nil {
		return nil, err
	}
	verified, err := h.projectDomainService.Verify(ctx, projectID, string(params.DomainID))
	if err != nil {
		return nil, err
	}
	return h.projectDomainToAPI(verified), nil
}

// RemoveProjectDomain deletes a domain, for the project's admins.
func (h *Handler) RemoveProjectDomain(ctx context.Context, params api.RemoveProjectDomainParams) (api.RemoveProjectDomainRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, domainAccess, opDelete); err != nil {
		return nil, err
	}
	if err := h.projectDomainService.Remove(ctx, projectID, string(params.DomainID)); err != nil {
		return nil, err
	}
	return &api.RemoveProjectDomainNoContent{}, nil
}

func (h *Handler) projectDomainToAPI(d *domain.ProjectDomain) *api.ProjectDomain {
	loginURL, issuer := h.addresses.onDomain(d)
	resp := &api.ProjectDomain{
		ID:         api.DomainID(d.ID),
		Hostname:   d.Hostname,
		Status:     api.ProjectDomainStatus(d.Status()),
		DNSRecords: []api.DomainDNSRecord{},
		LoginURL:   loginURL,
		Issuer:     issuer,
		CreatedAt:  d.CreatedAt,
	}
	if !d.Local() {
		resp.DNSRecords = append(resp.DNSRecords, api.DomainDNSRecord{
			Type:  api.DomainDNSRecordTypeTXT,
			Name:  d.VerificationRecordName(),
			Value: d.VerificationRecordValue(),
		})
	}
	if d.VerifiedAt != nil {
		resp.VerifiedAt = api.NewOptNilDateTime(*d.VerifiedAt)
	}
	return resp
}
