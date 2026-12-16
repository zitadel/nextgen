package api

import (
	"context"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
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

// IntegrityVersionHeader carries the live configuration's version on a save
// to a project in the validate_on_save mode.
const IntegrityVersionHeader = "Zitadel-Version"

// WithIntegrityService wires the validate_on_save mode. A chainable setter,
// so NewHandler's call sites stay unchanged; without it every project saves
// as with the mode off.
func (h *Handler) WithIntegrityService(s *service.IntegrityService) *Handler {
	h.integrityService = s
	return h
}

// integritySave saves one resource through the validate_on_save mode. ok is
// false when the project is not in that mode and the caller saves as usual.
func (h *Handler) integritySave(ctx context.Context, bundle service.BuildReleaseInput, expected api.OptString) (_ *service.IntegrityApplyOutput, ok bool, _ error) {
	if h.integrityService == nil {
		return nil, false, nil
	}
	mode, err := h.integrityService.Mode(ctx, bundle.ProjectID)
	if err != nil {
		return nil, false, err
	}
	if mode != domain.IntegrityModeValidateOnSave {
		return nil, false, nil
	}
	input := service.IntegrityApplyInput{Bundle: bundle}
	if version, set := expected.Get(); set {
		input.ExpectedVersion = &version
	}
	output, err := h.integrityService.Apply(ctx, input)
	if err != nil {
		return nil, true, err
	}
	if holder, held := ctx.Value(integrityVersionKey{}).(*integrityVersionHolder); held {
		holder.version = output.Version
	}
	return output, true, nil
}

func (h *Handler) PublishConfiguration(ctx context.Context, req *api.ApplyRequest, params api.PublishConfigurationParams) (api.PublishConfigurationRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, releaseAccess, opWrite); err != nil {
		return nil, err
	}
	if err := requireBuildKindScopes(ctx, req.Bundle); err != nil {
		return nil, err
	}
	if h.integrityService == nil {
		return nil, domain.ErrIntegrityModeMismatch(domain.IntegrityModeOff)
	}
	mode, err := h.integrityService.Mode(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if mode != domain.IntegrityModeValidateOnSave {
		return nil, domain.ErrIntegrityModeMismatch(mode)
	}
	bundle, err := mapBuildReleaseRequest(projectID, &api.BuildReleaseRequest{Bundle: req.Bundle})
	if err != nil {
		return nil, err
	}
	input := service.IntegrityApplyInput{Bundle: bundle, DryRun: req.DryRun.Or(false)}
	if version, set := req.ExpectedVersion.Get(); set {
		input.ExpectedVersion = &version
	}
	output, err := h.integrityService.Apply(ctx, input)
	if err != nil {
		return nil, err
	}
	pointers, err := output.Content.Pointers()
	if err != nil {
		return nil, err
	}
	resources := make([]string, len(pointers))
	for i, pointer := range pointers {
		resources[i] = pointer.Kind.String() + "/" + pointer.Handle
	}
	return &api.ApplyResponse{Version: output.Version, Live: !input.DryRun, Resources: resources}, nil
}

type integrityVersionKey struct{}

// integrityVersionHolder takes the version a save made live, for the router
// to put in the answer's header.
type integrityVersionHolder struct{ version string }

// integrityVersionOperations are the saves that answer IntegrityVersionHeader.
var integrityVersionOperations = map[api.OperationName]bool{
	api.PublishSchemaOperation:         true,
	api.PublishFlowDefinitionOperation: true,
	api.PublishIdpOperation:            true,
	api.PublishPolicyOperation:         true,
	api.PublishBrandingOperation:       true,
}

// withIntegrityVersion lets a per-resource save answer the version it made
// live in IntegrityVersionHeader. Any other request reaches its operation
// untouched.
func withIntegrityVersion(next Router) Router {
	return integrityVersionRouter{next}
}

type integrityVersionRouter struct{ Router }

func (i integrityVersionRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route, ok := i.FindPath(r.Method, r.URL)
	if !ok || !integrityVersionOperations[route.Name()] {
		i.Router.ServeHTTP(w, r)
		return
	}
	holder := &integrityVersionHolder{}
	r = r.WithContext(context.WithValue(r.Context(), integrityVersionKey{}, holder))
	i.Router.ServeHTTP(&integrityVersionWriter{ResponseWriter: w, holder: holder}, r)
}

type integrityVersionWriter struct {
	http.ResponseWriter
	holder *integrityVersionHolder
	wrote  bool
}

func (w *integrityVersionWriter) WriteHeader(status int) {
	if !w.wrote && w.holder.version != "" {
		w.Header().Set(IntegrityVersionHeader, w.holder.version)
	}
	w.wrote = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *integrityVersionWriter) Write(body []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *integrityVersionWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
