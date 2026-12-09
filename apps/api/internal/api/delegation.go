package api

import (
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// delegationErrorResponse maps the dlg.* errors to their statuses.
func delegationErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrDelegationNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrDelegationInvalid().Code, domain.ErrDelegationSubjectInvalid().Code,
		domain.ErrDelegationOtherApplication().Code, domain.ErrDelegationScopeNotHeld().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrDelegationPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrDelegationNotActive().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
