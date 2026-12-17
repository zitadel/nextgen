package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The platform admin operations (ADR 098 §3): any platform admin lists,
// makes and ends platform admins. Writes only from the person's own console
// session, signed in within the last 15 minutes (requireOwnRecentSession):
// a leaked token never mints a platform admin.

var platformAdminAccess = resourceAccess{
	readMiss:  domain.ErrRequestNotFound,
	writeMiss: domain.ErrRequestNotFound,
	denied:    domain.ErrPlatformPermissionDenied,
}

func (h *Handler) platformAdmins() (*service.PlatformAdminService, error) {
	if h.platformProjectID == "" || h.pool == nil {
		return nil, domain.ErrRequestNotFound().WithMessage("the deployment has no platform project")
	}
	return service.NewPlatformAdminService(h.pool, h.platformProjectID, h.root), nil
}

// ListPlatformAdmins lists the platform admins, for a platform admin.
func (h *Handler) ListPlatformAdmins(ctx context.Context) (api.ListPlatformAdminsRes, error) {
	admins, err := h.platformAdmins()
	if err != nil {
		return nil, err
	}
	if err := h.requirePlatformAdmin(ctx, platformAdminAccess, "only a platform admin lists the platform admins"); err != nil {
		return nil, err
	}
	list, err := admins.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]api.PlatformAdmin, 0, len(list))
	for _, a := range list {
		out = append(out, platformAdminResponse(a))
	}
	return &api.ListPlatformAdminsResponse{PlatformAdmins: out}, nil
}

// CreatePlatformAdmin makes a user of the platform project a platform admin.
func (h *Handler) CreatePlatformAdmin(ctx context.Context, req *api.CreatePlatformAdminRequest) (api.CreatePlatformAdminRes, error) {
	admins, err := h.platformAdmins()
	if err != nil {
		return nil, err
	}
	if err := h.requirePlatformAdminOwnSession(ctx, "only a platform admin makes another"); err != nil {
		return nil, err
	}
	admin, created, err := admins.Create(ctx, req.UserID)
	if err != nil {
		return nil, err
	}
	resp := platformAdminResponse(admin)
	if !created {
		ok := api.CreatePlatformAdminOK(resp)
		return &ok, nil
	}
	answer := api.CreatePlatformAdminCreated(resp)
	return &answer, nil
}

// DeletePlatformAdmin ends a user's platform admin.
func (h *Handler) DeletePlatformAdmin(ctx context.Context, params api.DeletePlatformAdminParams) (api.DeletePlatformAdminRes, error) {
	admins, err := h.platformAdmins()
	if err != nil {
		return nil, err
	}
	if err := h.requirePlatformAdminOwnSession(ctx, "only a platform admin ends another's platform admin"); err != nil {
		return nil, err
	}
	if err := admins.Delete(ctx, string(params.UserID)); err != nil {
		return nil, err
	}
	return &api.DeletePlatformAdminNoContent{}, nil
}

// requirePlatformAdminOwnSession is requirePlatformAdmin, from the person's
// own console session signed in within the last 15 minutes.
func (h *Handler) requirePlatformAdminOwnSession(ctx context.Context, message string) error {
	if err := h.requirePlatformAdmin(ctx, platformAdminAccess, message); err != nil {
		return err
	}
	return h.requireOwnRecentSession(ctx)
}

// requirePlatformAdminsOwnSession asks requireOwnRecentSession of a caller
// who is a platform admin, for a write to a user of the platform project that
// signs in as them (ADR 098 §3): their credentials or identifiers. Anyone
// else is the cover check's.
func (h *Handler) requirePlatformAdminsOwnSession(ctx context.Context, targetProjectID string) error {
	if !h.platformHomed(targetProjectID) {
		return nil
	}
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.PrincipalID == "" {
		return nil
	}
	admin, err := h.platformAdmin(ctx, scope)
	if err != nil {
		return err
	}
	if !admin {
		return nil
	}
	return h.requireOwnRecentSession(ctx)
}

// requireOwnRecentSession refuses every credential but the person's own
// console session cookie whose person proved a credential in it within
// [domain.PersonalAccessTokenSignInWindow] (ADR 098 §3, own session only):
// no access token, personal access token or CLI login token, and no older
// sign-in. ADR 097's step-up replaces the window once it ships.
func (h *Handler) requireOwnRecentSession(ctx context.Context) error {
	if _, cookie := sessionCookieFromContext(ctx); !cookie {
		return domain.ErrRecentSignInRequired()
	}
	token, ok := sessionTokenFromContext(ctx)
	if !ok || token.Type != domain.TokenTypeSessionToken || token.SessionID == nil || token.UserID == "" ||
		h.platformProjectID == "" || token.ProjectID != h.platformProjectID {
		return domain.ErrRecentSignInRequired()
	}
	stmts := h.pool.Statements()
	session, err := stmts.GetSessionByID(ctx, token.ProjectID, *token.SessionID)
	if errors.Is(err, domain.ErrSessionNotFound()) {
		return domain.ErrRecentSignInRequired()
	}
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read the session")
	}
	if session.State() != domain.SessionStateActive || session.UserID == nil || *session.UserID != token.UserID ||
		!domain.SignedInRecently(session, time.Now()) {
		return domain.ErrRecentSignInRequired()
	}
	// A sign-in from before the person's current password proves nothing
	// about who holds it now (as for a personal access token, ADR 095 §3).
	password, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), token.ProjectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), token.UserID),
	))
	if _, none := errors.AsType[*database.NoRowFoundError](err); none {
		return nil
	}
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read when the person's password was set")
	}
	if !domain.SignedInWithPassword(session, password.CreatedAt) {
		return domain.ErrRecentSignInRequired()
	}
	return nil
}

func platformAdminResponse(a *domain.PlatformAdmin) api.PlatformAdmin {
	grantor := api.PlatformAdminGrantorUser
	if a.FromConfig {
		grantor = api.PlatformAdminGrantorConfig
	}
	return api.PlatformAdmin{
		UserID:           a.UserID,
		Root:             a.Root,
		Grantor:          grantor,
		RoleAssignmentID: a.RoleAssignmentID,
		CreatedAt:        a.CreatedAt,
	}
}

func platformErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrPlatformAdminInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrPlatformPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrPlatformAdminUserNotFound().Code, domain.ErrPlatformAdminNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrPlatformAdminUserNotActive().Code, domain.ErrPlatformAdminFromConfiguration().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
