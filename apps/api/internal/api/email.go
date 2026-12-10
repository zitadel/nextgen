package api

import (
	"context"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithDevInboxService wires listDevMessages (on-ramp.md §4).
func (h *Handler) WithDevInboxService(s *service.DevInboxService) *Handler {
	h.devInboxService = s
	return h
}

// devInboxAccess gates a project's dev inbox. A message holds a code that
// signs a user in, so reading it asks admin (opDelete), as the contract
// says: the project secret or an admin.
var devInboxAccess = resourceAccess{
	readMiss:  domain.ErrDevInboxNotFound,
	writeMiss: domain.ErrDevInboxNotFound,
	denied:    domain.ErrDevInboxPermissionDenied,
}

func (h *Handler) ListDevMessages(ctx context.Context, params api.ListDevMessagesParams) (api.ListDevMessagesRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), devInboxAccess, opDelete); err != nil {
		return nil, err
	}
	page, next, err := h.devInboxService.List(ctx, string(params.ProjectID), int(params.Limit.Or(0)), string(params.PageToken.Or("")))
	if err != nil {
		return nil, err
	}
	resp := &api.ListDevMessagesResponse{Messages: make([]api.DevMessage, 0, len(page))}
	for _, m := range page {
		item := api.DevMessage{
			ID:        m.ID,
			Template:  api.DevMessageTemplate(m.Template),
			From:      m.From,
			To:        m.To,
			Subject:   m.Subject,
			Text:      m.Text,
			CreatedAt: m.CreatedAt,
		}
		if m.UserID != "" {
			item.UserID = api.NewOptString(m.UserID)
		}
		if m.HTML != "" {
			item.HTML = api.NewOptString(m.HTML)
		}
		if m.Code != "" {
			item.Code = api.NewOptString(m.Code)
		}
		if m.Link != "" {
			item.Link = api.NewOptString(m.Link)
		}
		resp.Messages = append(resp.Messages, item)
	}
	if next != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(next))
	}
	return resp, nil
}

// emailSettingsFromAPI maps the login config's `email` to a revision the
// release build validates.
func emailSettingsFromAPI(projectID string, in api.EmailSettings) *domain.EmailSettings {
	settings := &domain.EmailSettings{
		ProjectID: projectID,
		Provider:  domain.EmailProvider(in.Provider),
		From:      in.From,
		APIKey:    in.APIKey.Or(""),
	}
	if smtp, ok := in.SMTP.Get(); ok {
		settings.SMTP = &domain.EmailSMTP{
			Host:     smtp.Host,
			Port:     smtp.Port,
			Username: smtp.Username.Or(""),
			Password: smtp.Password.Or(""),
		}
	}
	return settings
}

func emailErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrEmailSettingsInvalid("").Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrEmailSettingsNotFound().Code, domain.ErrDevInboxNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrDevInboxPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrEmailNotSent(nil).Code:
		return errorResponseWithStatusCode(http.StatusBadGateway, err)
	default:
		return internalErrorResponse(err)
	}
}
