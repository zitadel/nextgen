package api

import (
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

func integrityErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrIntegrityWouldBreak(nil).Code:
		return errorResponseWithStatusCode(http.StatusUnprocessableEntity, err)
	case domain.ErrIntegrityVersionConflict("").Code,
		domain.ErrIntegrityModeMismatch("").Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrIntegrityModeInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	default:
		return internalErrorResponse(err)
	}
}
