package api

import (
	"context"
	"encoding/json"
	"errors"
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
		domain.ErrIntegrityWouldOverwrite(nil).Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

// IntegrityVersionHeader carries the live configuration's version on a save.
const IntegrityVersionHeader = "Zitadel-Version"

// IntegrityWarningsHeader carries, on a save, what the live configuration
// breaks that did not refuse the save: a JSON array of
// domain.IntegrityFailure. Absent when there is nothing to warn about.
const IntegrityWarningsHeader = "Zitadel-Warnings"

// WithIntegrityService makes every save live at once. A chainable setter, so
// NewHandler's call sites stay unchanged; without it a save writes a revision
// that a release and a deployment make live, which tests of those still use.
func (h *Handler) WithIntegrityService(s *service.IntegrityService) *Handler {
	h.integrityService = s
	return h
}

// integritySave saves one resource and makes it live. ok is false when the
// handler has no integrity service and the caller saves as before.
func (h *Handler) integritySave(ctx context.Context, bundle service.BuildReleaseInput, expected api.OptString, strict api.OptBool) (_ *service.IntegrityApplyOutput, ok bool, _ error) {
	if h.integrityService == nil {
		return nil, false, nil
	}
	input := service.IntegrityApplyInput{Bundle: bundle, Strict: strict.Or(false)}
	if version, set := expected.Get(); set {
		input.ExpectedVersion = &version
	}
	output, err := h.integrityService.Apply(ctx, input)
	if errors.Is(err, service.ErrIntegrityNoPrimaryOrigin) {
		// Nothing can serve the change, so it is kept as a revision only,
		// which strict refuses like any other warning.
		if input.Strict {
			return nil, true, domain.ErrIntegrityWouldBreak([]domain.IntegrityFailure{integrityNotServed})
		}
		if holder, held := ctx.Value(integrityVersionKey{}).(*integrityVersionHolder); held {
			holder.warnings = []domain.IntegrityFailure{integrityNotServed}
		}
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	if holder, held := ctx.Value(integrityVersionKey{}).(*integrityVersionHolder); held {
		holder.version = output.Version
		holder.warnings = output.Warnings
	}
	return output, true, nil
}

// integrityNotServed warns that a save was kept but nothing serves it.
var integrityNotServed = domain.IntegrityFailure{
	Resource: "project",
	Rule:     domain.IntegrityRuleNoPrimaryOrigin,
	Message:  "the project has no primary origin, so nothing serves this change: add one, then save the configuration again",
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
		return nil, domain.ErrNotImplemented()
	}
	bundle, err := mapConfigurationBundle(projectID, req.Bundle)
	if err != nil {
		return nil, err
	}
	input := service.IntegrityApplyInput{
		Bundle:    bundle,
		DryRun:    req.DryRun.Or(false),
		Strict:    req.Strict.Or(false),
		FromFiles: true,
		Force:     req.Force.Or(false),
		GitDirty:  req.GitDirty.Or(false),
	}
	if message, set := req.Message.Get(); set {
		input.Message = &message
	}
	if sha, set := req.GitSha.Get(); set {
		input.GitSHA = &sha
	}
	if version, set := req.ExpectedVersion.Get(); set {
		input.ExpectedVersion = &version
	}
	output, err := h.integrityService.Apply(ctx, input)
	if errors.Is(err, service.ErrIntegrityNoPrimaryOrigin) {
		return nil, domain.ErrDeploymentInvalid().WithMessage("the project has no primary origin: add one, then save again")
	}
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
	warnings := make([]api.ConfigurationWarning, len(output.Warnings))
	for i, warning := range output.Warnings {
		warnings[i] = api.ConfigurationWarning{Resource: warning.Resource, Rule: warning.Rule, Message: warning.Message}
		if warning.Field != "" {
			warnings[i].Field = api.NewOptString(warning.Field)
		}
	}
	changes := make([]api.ConfigurationChange, len(output.Changes))
	for i, change := range output.Changes {
		changes[i] = api.ConfigurationChange{
			Kind:   api.ReleasePointerKind(change.Kind.String()),
			Handle: change.Handle,
			Change: api.ConfigurationChangeChange(change.Change),
		}
	}
	origins := make([]api.Origin, len(output.Origins))
	for i, origin := range output.Origins {
		origins[i] = api.Origin(origin)
	}
	return &api.ApplyResponse{
		Version:   output.Version,
		Live:      !input.DryRun,
		Changed:   output.Changed,
		Changes:   changes,
		Resources: resources,
		Origins:   origins,
		Warnings:  warnings,
	}, nil
}

type integrityVersionKey struct{}

// integrityVersionHolder takes the version a save made live and its
// warnings, for the router to put in the answer's headers.
type integrityVersionHolder struct {
	version  string
	warnings []domain.IntegrityFailure
}

// integrityVersionOperations are the saves that answer IntegrityVersionHeader
// and IntegrityWarningsHeader.
var integrityVersionOperations = map[api.OperationName]bool{
	api.PublishSchemaOperation:         true,
	api.PublishFlowDefinitionOperation: true,
	api.PublishConnectionOperation:     true,
	api.PublishPolicyOperation:         true,
	api.PublishBrandingOperation:       true,
}

// withIntegrityVersion lets a per-resource save answer the version it made
// live in IntegrityVersionHeader and its warnings in IntegrityWarningsHeader.
// Any other request reaches its operation untouched.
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
	if !w.wrote && len(w.holder.warnings) > 0 {
		if encoded, err := json.Marshal(w.holder.warnings); err == nil {
			w.Header().Set(IntegrityWarningsHeader, string(encoded))
		}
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
