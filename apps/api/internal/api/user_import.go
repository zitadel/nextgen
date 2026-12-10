package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/service"
)

// ImportUsers brings another system's users in with their password hashes
// (docs/design/api/on-ramp.md §3). The import sets credentials, so it asks
// an admin of the project, and the cover check before an existing user
// changes (ADR 094 §4).
func (h *Handler) ImportUsers(ctx context.Context, req *api.ImportUsersRequest, params api.ImportUsersParams) (api.ImportUsersRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, userAccess, opAdminWrite); err != nil {
		return nil, err
	}
	users := make([]service.ImportUser, len(req.Users))
	for i, user := range req.Users {
		attributes, err := convertUsingJson[map[string]any](user.Attributes)
		if err != nil {
			return nil, err
		}
		in := service.ImportUser{
			ID:            user.ID,
			SchemaURL:     user.Schema,
			Attributes:    *attributes,
			EmailVerified: user.EmailVerified.Or(false),
		}
		if password, ok := user.Password.Get(); ok {
			in.EncodedHash = password.EncodedHash
		}
		for _, link := range user.IdentityLinks {
			in.IdentityLinks = append(in.IdentityLinks, service.ImportIdentityLink{
				ConnectionID: link.IdpID,
				Subject:      link.Subject,
			})
		}
		users[i] = in
	}
	results, err := h.userService.ImportUsers(ctx, service.ImportUsersInput{
		ProjectID: projectID,
		Source:    req.Source,
		Users:     users,
		CheckExisting: func(ctx context.Context, userID string) error {
			return h.requireUserCover(ctx, userAccess, projectID, userID)
		},
	})
	if err != nil {
		return nil, err
	}
	res := &api.ImportUsersResponse{Users: make([]api.ImportUserResult, len(results))}
	for i, result := range results {
		out := api.ImportUserResult{
			ID:     result.ID,
			Status: api.ImportUserResultStatus(result.Status),
		}
		if result.UserID != "" {
			out.UserID = api.NewOptString(result.UserID)
		}
		if result.Err != nil {
			out.Code = api.NewOptString(result.Err.Code)
			out.Message = api.NewOptString(result.Err.Message)
		}
		res.Users[i] = out
	}
	return res, nil
}
