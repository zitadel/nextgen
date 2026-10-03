package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-faster/jx"
	api "go.zitadel.com/zitadel/v5/api"
)

// Operation ids. They are the `op` tag on every sample and the only
// per-operation value that ever reaches a tag: paths carrying resource ids
// never do, so the vocabulary — and the number of time series — is bounded
// by this list, not by the dataset.
const (
	OpCreateFlow     = "create_flow"
	OpSubmitIdent    = "submit_identifier"
	OpSubmitPassword = "submit_password"
	OpGetUser        = "get_user"
	OpGetMySession   = "get_my_session"
)

// Operations lists every operation id, for the entry script to declare one
// sub-metric per operation from the same vocabulary the tags use.
var Operations = []string{OpCreateFlow, OpSubmitIdent, OpSubmitPassword, OpGetUser, OpGetMySession}

// opKey carries the operation id from a typed call into the client's Do,
// which only sees the *http.Request. The generated client propagates the
// context it was called with.
type opKey struct{}

// WithOp tags the context with the operation id of the call about to be made.
func WithOp(ctx context.Context, op string) context.Context {
	return context.WithValue(ctx, opKey{}, op)
}

// OpFromRequest returns the operation id a typed call attached, or "unknown".
func OpFromRequest(r *http.Request) string {
	if op, ok := r.Context().Value(opKey{}).(string); ok {
		return op
	}
	return "unknown"
}

// flowCookieKey carries the flow cookie a journey sends from a typed call
// into the client's Do. The cookie is named after its flow, so no parameter
// of the generated client carries it.
type flowCookieKey struct{}

// WithFlowCookie is ctx carrying the flow cookie the client's Do sends with
// a typed call made with it.
func WithFlowCookie(ctx context.Context, cookie *http.Cookie) context.Context {
	return context.WithValue(ctx, flowCookieKey{}, cookie)
}

// FlowCookieFromRequest returns the flow cookie a typed call attached, which
// the client's Do sends with the request.
func FlowCookieFromRequest(r *http.Request) (*http.Cookie, bool) {
	cookie, ok := r.Context().Value(flowCookieKey{}).(*http.Cookie)
	return cookie, ok
}

// LoginResult is what a completed login journey hands back.
type LoginResult struct {
	HandoffToken string `json:"handoff_token"`
	SessionID    string `json:"session_id"`
}

// Login drives POST /flows → submit identifier → submit password through the
// typed client and returns the handoff token. The flow's sealed
// `_zflow_{flow_id}` cookie is carried from one response's Set-Cookie into
// the next request by the journey itself, through FlowCookieFromRequest, so it
// is sent where no cookie jar would send it (a Secure cookie over http).
// Every failure is an *OpError naming the operation that failed.
func Login(ctx context.Context, c *api.Client, t Target) (LoginResult, error) {
	created, err := c.CreateFlow(WithOp(ctx, OpCreateFlow), &api.CreateFlowRequest{
		ProjectID: api.ProjectID(t.ProjectID),
		Purpose:   api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{})
	if err != nil {
		return LoginResult{}, Classify(OpCreateFlow, err)
	}
	flow, ok := created.(*api.FlowResponseHeaders)
	if !ok {
		switch r := created.(type) {
		case *api.CreateFlowBadRequest:
			return LoginResult{}, classifyResponse(OpCreateFlow, http.StatusBadRequest, (*api.ErrorDetails)(r))
		case *api.CreateFlowForbidden:
			return LoginResult{}, classifyResponse(OpCreateFlow, http.StatusForbidden, (*api.ErrorDetails)(r))
		case *api.CreateFlowConflict:
			return LoginResult{}, classifyResponse(OpCreateFlow, http.StatusConflict, (*api.ErrorDetails)(r))
		default:
			return LoginResult{}, classifyResponse(OpCreateFlow, http.StatusBadRequest, created)
		}
	}
	cookie, err := flowCookie(flow.SetCookie)
	if err != nil {
		return LoginResult{}, &OpError{Op: OpCreateFlow, Status: http.StatusCreated, Code: CodeUnexpectedResponse, Err: err}
	}

	step, err := submit(ctx, c, OpSubmitIdent, flow.Response.ID, cookie, map[string]string{"email": t.Email})
	if err != nil {
		return LoginResult{}, err
	}
	cookie, err = flowCookie(step.SetCookie)
	if err != nil {
		return LoginResult{}, &OpError{Op: OpSubmitIdent, Status: http.StatusOK, Code: CodeUnexpectedResponse, Err: err}
	}

	step, err = submit(ctx, c, OpSubmitPassword, step.Response.ID, cookie, map[string]string{"x-auth-methods#password": t.Password})
	if err != nil {
		return LoginResult{}, err
	}
	handoff, ok := step.Response.HandoffToken.Get()
	if !ok {
		return LoginResult{}, &OpError{Op: OpSubmitPassword, Status: http.StatusOK, Code: CodeUnexpectedResponse,
			Err: fmt.Errorf("no handoff token; step %q", step.Response.Step.Name)}
	}
	return LoginResult{HandoffToken: handoff, SessionID: step.Response.SessionID}, nil
}

func submit(ctx context.Context, c *api.Client, op, id string, cookie *http.Cookie, fields map[string]string) (*api.FlowResponseHeaders, error) {
	raw := make(api.FlowSubmitRequestFields, len(fields))
	for k, v := range fields {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, &OpError{Op: op, Code: CodeTransport, Err: err}
		}
		raw[k] = jx.Raw(b)
	}
	req := &api.FlowSubmitRequest{Action: "submit", Fields: api.NewOptFlowSubmitRequestFields(raw)}
	res, err := c.SubmitFlowStep(WithFlowCookie(WithOp(ctx, op), cookie), req, api.SubmitFlowStepParams{FlowID: id})
	if err != nil {
		return nil, Classify(op, err)
	}
	switch r := res.(type) {
	case *api.FlowResponseHeaders:
		// A rejected input is a 200 with the same step and an error key, not
		// a 4xx, so it has to be checked here or it counts as a success.
		if e, ok := r.Response.Step.Error.Get(); ok {
			return nil, &OpError{Op: op, Status: http.StatusOK, Code: CodeStepError,
				Err: fmt.Errorf("step %q answered error %q", r.Response.Step.Name, e)}
		}
		return r, nil
	case *api.SubmitFlowStepBadRequestHeaders:
		if step, ok := r.Response.GetFlowResponse(); ok {
			return nil, &OpError{Op: op, Status: http.StatusBadRequest, Code: CodeStepError,
				Err: fmt.Errorf("step %q answered error %q", step.Step.Name, step.Step.Error.Or(""))}
		}
		refusal, _ := r.Response.GetErrorDetails()
		return nil, &OpError{Op: op, Status: http.StatusBadRequest, Code: string(refusal.Code),
			Err: fmt.Errorf("submission refused: %s", refusal.Message)}
	default:
		return nil, classifyResponse(op, http.StatusConflict, res)
	}
}

// GetUser performs GET /users/{id} with the operator bearer.
func GetUser(ctx context.Context, c *api.Client, t Target) (*api.User, error) {
	res, err := c.GetUser(WithOp(ctx, OpGetUser), api.GetUserParams{UserID: api.UserID(t.UserID)})
	if err != nil {
		return nil, Classify(OpGetUser, err)
	}
	switch r := res.(type) {
	case *api.User:
		return r, nil
	case *api.GetUserUnauthorized:
		return nil, classifyResponse(OpGetUser, http.StatusUnauthorized, (*api.ErrorDetails)(r))
	case *api.GetUserNotFound:
		return nil, classifyResponse(OpGetUser, http.StatusNotFound, (*api.ErrorDetails)(r))
	default:
		return nil, classifyResponse(OpGetUser, 0, res)
	}
}

// flowCookie finds the flow cookie among the Set-Cookie headers the typed
// response carries as plain strings: the one with a value. The others delete
// flow cookies, and the headers' order is not the server's: the k6 module
// rebuilds them from a map.
func flowCookie(setCookie []string) (*http.Cookie, error) {
	for _, raw := range setCookie {
		c, err := http.ParseSetCookie(raw)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(c.Name, "_zflow_") && c.Value != "" {
			return &http.Cookie{Name: c.Name, Value: c.Value}, nil
		}
	}
	return nil, errors.New("response carried no flow cookie")
}

// GetMySession performs GET /sessions/me presenting the session token the
// context carries (WithSession) and returns the session id.
func GetMySession(ctx context.Context, c *api.Client, t Target) (string, error) {
	res, err := c.GetMySession(WithOp(ctx, OpGetMySession), api.GetMySessionParams{ProjectID: api.NewOptProjectID(api.ProjectID(t.ProjectID))})
	if err != nil {
		return "", Classify(OpGetMySession, err)
	}
	switch r := res.(type) {
	case *api.SessionResponseHeaders:
		return string(r.Response.SessionID), nil
	case *api.AuthUnauthorizedHeaders:
		return "", &OpError{Op: OpGetMySession, Status: http.StatusUnauthorized, Code: r.Response.Code, Err: errors.New(r.Response.Message)}
	case *api.SessNotFoundHeaders:
		return "", &OpError{Op: OpGetMySession, Status: http.StatusNotFound, Code: r.Response.Code, Err: errors.New(r.Response.Message)}
	default:
		return "", classifyResponse(OpGetMySession, 0, res)
	}
}
