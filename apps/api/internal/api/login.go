package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithLoginService wires the pinned_logins integrity mode. A chainable
// setter, so NewHandler's call sites stay unchanged; without it the Login
// endpoints answer an internal error and every save answers as with the mode off.
func (h *Handler) WithLoginService(s *service.LoginService) *Handler {
	h.loginService = s
	return h
}

func loginErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrLoginNotFound().Code,
		domain.ErrLoginVersionNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrLoginAlreadyExists().Code,
		domain.ErrLoginOriginNotServed("").Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrLoginInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	default:
		return internalErrorResponse(err)
	}
}

func (h *Handler) logins(ctx context.Context, projectID string, op accessOp) (*service.LoginService, error) {
	if err := h.requireProjectAccess(ctx, projectID, projectAccess, op); err != nil {
		return nil, err
	}
	if h.loginService == nil {
		return nil, domain.ErrInternal(errors.New("login service not configured"))
	}
	return h.loginService, nil
}

func (h *Handler) CreateLogin(ctx context.Context, req *api.CreateLoginReq, params api.CreateLoginParams) (api.CreateLoginRes, error) {
	logins, err := h.logins(ctx, string(params.ProjectID), opWrite)
	if err != nil {
		return nil, err
	}
	view, err := logins.Create(ctx, service.CreateLoginInput{
		ProjectID: string(params.ProjectID),
		Slug:      string(req.Slug),
		Flows:     req.Flows,
	})
	if err != nil {
		return nil, err
	}
	return toAPILogin(view), nil
}

func (h *Handler) ListLogins(ctx context.Context, params api.ListLoginsParams) (api.ListLoginsRes, error) {
	logins, err := h.logins(ctx, string(params.ProjectID), opRead)
	if err != nil {
		return nil, err
	}
	views, err := logins.List(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	// A project has a handful of Logins: the page is cut from the whole list,
	// and the token is the last slug of the page before.
	if after, set := params.PageToken.Get(); set {
		views = slices.DeleteFunc(views, func(view *service.LoginView) bool { return view.Login.Slug <= string(after) })
	}
	response := &api.ListLoginsResponse{Logins: []api.Login{}}
	limit := int(params.Limit.Or(20))
	for i, view := range views {
		if i == limit {
			response.NextPageToken = api.NewOptNilPageToken(api.PageToken(views[i-1].Login.Slug))
			break
		}
		response.Logins = append(response.Logins, *toAPILogin(view))
	}
	return response, nil
}

func (h *Handler) GetLogin(ctx context.Context, params api.GetLoginParams) (api.GetLoginRes, error) {
	logins, err := h.logins(ctx, string(params.ProjectID), opRead)
	if err != nil {
		return nil, err
	}
	view, err := logins.Get(ctx, string(params.ProjectID), string(params.LoginSlug))
	if err != nil {
		return nil, err
	}
	return toAPILogin(view), nil
}

func (h *Handler) UpdateLogin(ctx context.Context, req api.OptUpdateLoginReq, params api.UpdateLoginParams) (api.UpdateLoginRes, error) {
	logins, err := h.logins(ctx, string(params.ProjectID), opWrite)
	if err != nil {
		return nil, err
	}
	input := service.UpdateLoginInput{
		ProjectID: string(params.ProjectID),
		Slug:      string(params.LoginSlug),
		Resources: req.Value.Resources,
		DryRun:    req.Value.DryRun.Or(false),
	}
	if version, set := req.Value.ExpectedVersion.Get(); set {
		input.ExpectedVersion = &version
	}
	result, err := logins.Update(ctx, input)
	if err != nil {
		return nil, loginRefusal(err)
	}
	return new(toAPILoginUpdateResult(result)), nil
}

func (h *Handler) UpdateAllLogins(ctx context.Context, params api.UpdateAllLoginsParams) (api.UpdateAllLoginsRes, error) {
	logins, err := h.logins(ctx, string(params.ProjectID), opWrite)
	if err != nil {
		return nil, err
	}
	results, err := logins.UpdateAll(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	response := &api.UpdateAllLoginsOK{Results: make([]api.LoginUpdateResult, len(results))}
	for i, result := range results {
		response.Results[i] = toAPILoginUpdateResult(result)
	}
	return response, nil
}

func (h *Handler) RollbackLogin(ctx context.Context, req *api.RollbackLoginReq, params api.RollbackLoginParams) (api.RollbackLoginRes, error) {
	logins, err := h.logins(ctx, string(params.ProjectID), opWrite)
	if err != nil {
		return nil, err
	}
	input := service.RevertLoginInput{
		ProjectID: string(params.ProjectID),
		Slug:      string(params.LoginSlug),
		ToVersion: req.ToVersion,
	}
	if version, set := req.ExpectedVersion.Get(); set {
		input.ExpectedVersion = &version
	}
	result, err := logins.Revert(ctx, input)
	if err != nil {
		return nil, loginRefusal(err)
	}
	return new(toAPILoginUpdateResult(result)), nil
}

func (h *Handler) SetApplicationLogin(ctx context.Context, req *api.SetApplicationLoginReq, params api.SetApplicationLoginParams) (api.SetApplicationLoginRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, applicationAccess, opWrite); err != nil {
		return nil, err
	}
	if h.loginService == nil {
		return nil, domain.ErrInternal(errors.New("login service not configured"))
	}
	input := service.SetApplicationLoginInput{ProjectID: projectID, ApplicationID: params.ApplicationID}
	if req.Login.Set {
		input.Login = new(req.Login.Value)
	}
	if req.Origins != nil {
		input.Origins = &req.Origins
	}
	settings, err := h.loginService.SetApplicationLogin(ctx, input)
	if err != nil {
		return nil, loginRefusal(err)
	}
	return new(toAPIApplicationLogin(settings)), nil
}

func toAPIApplicationLogin(settings *domain.ApplicationLogin) api.ApplicationLogin {
	login := api.NilString{Null: true}
	if settings.Login != "" {
		login = api.NewNilString(settings.Login)
	}
	origins := settings.Origins
	if origins == nil {
		origins = []string{}
	}
	return api.ApplicationLogin{ApplicationID: settings.ApplicationID, Slug: settings.Slug, Login: login, Origins: origins}
}

func toAPILogin(view *service.LoginView) *api.Login {
	login := &api.Login{
		Slug:         api.LoginSlug(view.Login.Slug),
		Flows:        view.Login.Flows,
		Applications: make([]api.ApplicationLogin, len(view.Applications)),
		Version:      view.Version,
		Updates:      make([]api.LoginUpdatesItem, len(view.Updates)),
		Update:       toAPILoginUpdateOutcome(view.WouldSucceed),
		Reasons:      toAPILoginReasons(view.Reasons),
	}
	for i, application := range view.Applications {
		login.Applications[i] = toAPIApplicationLogin(application)
	}
	for i, update := range view.Updates {
		login.Updates[i] = api.LoginUpdatesItem{
			Resource: update.Resource,
			Update:   toAPILoginUpdateOutcome(update.WouldSucceed),
			Reasons:  toAPILoginReasons(update.Reasons),
		}
	}
	return login
}

func toAPILoginUpdateResult(result *service.UpdateLoginOutput) api.LoginUpdateResult {
	changed := result.Changed
	if changed == nil {
		changed = []string{}
	}
	return api.LoginUpdateResult{
		Login:   api.LoginSlug(result.Login),
		Version: result.Version,
		Updated: result.Updated,
		Changed: changed,
		Reasons: toAPILoginReasons(result.Reasons),
	}
}

func toAPILoginUpdateOutcome(wouldSucceed bool) api.LoginUpdateOutcome {
	if wouldSucceed {
		return api.LoginUpdateOutcomeWouldSucceed
	}
	return api.LoginUpdateOutcomeWouldFail
}

// toAPILoginReasons leaves reasons out of the answer when there are none.
func toAPILoginReasons(failures []domain.IntegrityFailure) []api.IntegrityFailure {
	if len(failures) == 0 {
		return nil
	}
	reasons := make([]api.IntegrityFailure, len(failures))
	for i, failure := range failures {
		reasons[i] = api.IntegrityFailure{Resource: failure.Resource, Rule: failure.Rule, Message: failure.Message}
		if failure.Field != "" {
			reasons[i].Field = api.NewOptString(failure.Field)
		}
	}
	return reasons
}

// loginRefusalDetails is what a refused Login request names in place of failures.
type loginRefusalDetails struct {
	Reasons []domain.IntegrityFailure `json:"reasons"`
}

// loginRefusal answers a refusal of a Login request with reasons.
func loginRefusal(err error) error {
	refusal, refused := errors.AsType[domain.Error](err)
	details, listed := refusal.Details.(domain.IntegrityRefusalDetails)
	if !refused || !listed {
		return err
	}
	refusal.Details = loginRefusalDetails{Reasons: details.Failures}
	return refusal
}

// loginToUpdate is one entry of logins_to_update on a save's answer.
type loginToUpdate struct {
	Login            string                    `json:"login"`
	Link             string                    `json:"link"`
	Update           api.LoginUpdateOutcome    `json:"update"`
	OnlyWouldSucceed []string                  `json:"only_would_succeed,omitempty"`
	Reasons          []domain.IntegrityFailure `json:"reasons,omitempty"`
}

type loginsToUpdateKey struct{}

// loginsToUpdateHolder takes the Logins a save leaves to update, for the
// router to add to the answer.
type loginsToUpdateHolder struct {
	set    bool
	logins []loginToUpdate
}

// loginsToUpdate lists, on the answer of a save to a project in the
// pinned_logins mode, the Logins that serve an older revision of the saved
// resource. In any other mode it does nothing.
func (h *Handler) loginsToUpdate(ctx context.Context, projectID string, kind domain.ReleasePointerKind, handle string) error {
	holder, held := ctx.Value(loginsToUpdateKey{}).(*loginsToUpdateHolder)
	if h.loginService == nil || !held {
		return nil
	}
	pinned, err := h.loginService.Pinned(ctx, projectID)
	if err != nil || !pinned {
		return err
	}
	listed, err := h.loginService.ToUpdate(ctx, projectID, kind, handle)
	if err != nil {
		return err
	}
	holder.set, holder.logins = true, make([]loginToUpdate, len(listed))
	for i, entry := range listed {
		holder.logins[i] = loginToUpdate{
			Login:            entry.Login,
			Link:             "/projects/" + projectID + "/logins/" + entry.Login,
			Update:           toAPILoginUpdateOutcome(entry.WouldSucceed),
			OnlyWouldSucceed: entry.Only,
			Reasons:          entry.Reasons,
		}
	}
	return nil
}

// loginsToUpdateOperations are the saves that answer logins_to_update.
var loginsToUpdateOperations = map[api.OperationName]bool{
	api.PublishSchemaOperation:         true,
	api.PublishFlowDefinitionOperation: true,
	api.PublishIdpOperation:            true,
	api.PublishPolicyOperation:         true,
	api.PublishBrandingOperation:       true,
}

// withLoginsToUpdate adds logins_to_update to the answer of a per-resource
// save to a project in the pinned_logins mode. Any other request, and any
// save to a project in another mode, is answered untouched.
func withLoginsToUpdate(next Router) Router {
	return loginsToUpdateRouter{next}
}

type loginsToUpdateRouter struct{ Router }

func (l loginsToUpdateRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route, ok := l.FindPath(r.Method, r.URL)
	if !ok || !loginsToUpdateOperations[route.Name()] {
		l.Router.ServeHTTP(w, r)
		return
	}
	holder := &loginsToUpdateHolder{}
	held := &heldResponse{ResponseWriter: w, status: http.StatusOK}
	l.Router.ServeHTTP(held, r.WithContext(context.WithValue(r.Context(), loginsToUpdateKey{}, holder)))

	body := held.body.Bytes()
	end := bytes.LastIndexByte(body, '}')
	if holder.set && held.status < http.StatusMultipleChoices && end > 0 {
		if listed, err := json.Marshal(holder.logins); err == nil {
			body = slices.Concat(body[:end], []byte(`,"logins_to_update":`), listed, body[end:])
		}
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(held.status)
	_, _ = w.Write(body)
}

// heldResponse keeps an answer back until its body can be completed.
type heldResponse struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (h *heldResponse) WriteHeader(status int) { h.status = status }

func (h *heldResponse) Write(body []byte) (int, error) { return h.body.Write(body) }
