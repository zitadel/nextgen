package login

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-faster/jx"
	"github.com/ogen-go/ogen/ogenerrors"

	"go.zitadel.com/zitadel/v5/api"
)

// flowCookiePrefix names a flow's state cookie. Each flow in a browser has
// its own, so a second sign-in does not end the first (ADR 081 §8.3), and no
// parameter of the spec can carry a cookie whose name is not known in advance.
const flowCookiePrefix = "_zflow_"

// FlowCookieName is the name of the cookie holding the sealed state of the
// flow with flowID. The value is HttpOnly and rotated on every response; the
// flow ID is only a key into it.
func FlowCookieName(flowID string) string { return flowCookiePrefix + flowID }

// projectSecret authenticates every request with a project secret, the
// bearer token the API's OAuth2 scheme takes. The session cookie scheme is
// skipped: it is for a browser signed in through the login.
type projectSecret string

func (s projectSecret) OAuth2(context.Context, api.OperationName) (api.OAuth2, error) {
	return api.OAuth2{Token: string(s)}, nil
}

func (projectSecret) SessionCookie(context.Context, api.OperationName) (api.SessionCookie, error) {
	return api.SessionCookie{}, ogenerrors.ErrSkipClientSecurity
}

// Flow drives one login flow through the API on a browser's behalf: the
// conversation CreateFlow → SubmitFlowStep, once per step → ExchangeHandoff.
// It renders nothing and serves no HTTP; Mount does both on top of it.
type Flow struct {
	client    *api.Client
	projectID api.ProjectID
	// Origin is cfg.PublicOrigin, sent as the Origin header a browser would
	// send: it selects the deployment, and an SSO return target must be on it.
	Origin string
	// CookieName and Cookie are the flow cookie of the API's last response.
	// The host hands them to the browser after every step and seeds the next
	// Flow from the browser's copy; the API refuses a stale value.
	CookieName string
	Cookie     string
	// CookieMaxAge is the seconds the API gave Cookie, for the browser's copy
	// to expire with it; 0 when the API set none.
	CookieMaxAge int
	// UserAgent and ClientIP are the browser's own, forwarded so the API
	// stamps them on the session it creates. Left empty, every session a
	// mounted login makes would record this app server instead.
	UserAgent string
	ClientIP  string
}

// forwardedKey carries the browser's identity to the shared client's
// transport. It cannot ride on the Flow: the client is built once and copied
// per request, so the context is what reaches a RoundTrip.
type forwardedKey struct{}

type forwarded struct{ userAgent, clientIP, cookie string }

// forward returns ctx carrying what the transport must put on the wire: the
// browser's identity, and the flow cookie, which is named after its flow and
// so cannot be a parameter of the spec.
func (f *Flow) forward(ctx context.Context) context.Context {
	cookie := ""
	if f.CookieName != "" && f.Cookie != "" {
		cookie = (&http.Cookie{Name: f.CookieName, Value: f.Cookie}).String()
	}
	if f.UserAgent == "" && f.ClientIP == "" && cookie == "" {
		return ctx
	}
	return context.WithValue(ctx, forwardedKey{}, forwarded{f.UserAgent, f.ClientIP, cookie})
}

// forwardingTransport puts the browser's identity on the wire. The server
// reads User-Agent and the first X-Forwarded-For hop when it stamps a session.
type forwardingTransport struct{ base http.RoundTripper }

func (t forwardingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	v, ok := r.Context().Value(forwardedKey{}).(forwarded)
	if !ok {
		return t.base.RoundTrip(r)
	}
	r = r.Clone(r.Context())
	if v.userAgent != "" {
		r.Header.Set("User-Agent", v.userAgent)
	}
	if v.clientIP != "" {
		r.Header.Set("X-Forwarded-For", v.clientIP)
	}
	if v.cookie != "" {
		r.Header.Add("Cookie", v.cookie)
	}
	return t.base.RoundTrip(r)
}

// NewFlow is a flow driver for cfg's project. One per browser request: copy
// a shared one, so the client is built once.
func NewFlow(cfg Config) (*Flow, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	client, err := api.New(cfg.ServerURL, projectSecret(cfg.ProjectSecret),
		api.WithClient(&http.Client{Transport: forwardingTransport{http.DefaultTransport}}))
	if err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	return &Flow{client: client, projectID: api.ProjectID(cfg.ProjectID), Origin: cfg.PublicOrigin}, nil
}

// Start creates a login flow and returns its first step.
func (f *Flow) Start(ctx context.Context) (*api.FlowResponse, error) {
	res, err := f.client.CreateFlow(f.forward(ctx), &api.CreateFlowRequest{
		ProjectID: f.projectID,
		Purpose:   api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{Origin: f.origin()})
	if err != nil {
		return nil, fmt.Errorf("login: create flow: %w", err)
	}
	return f.response("create flow", res)
}

// Step re-reads the current step of flowID, after a reload or an SSO return.
func (f *Flow) Step(ctx context.Context, flowID string) (*api.FlowResponse, error) {
	res, err := f.client.GetFlowStep(f.forward(ctx), api.GetFlowStepParams{FlowID: flowID})
	if err != nil {
		return nil, fmt.Errorf("login: get step: %w", err)
	}
	return f.response("get step", res)
}

// Submit submits action with the form's fields and returns the next step. A
// submission the API refuses for its values comes back as the same step with
// its Error set, not as a Go error, so the host renders it again.
func (f *Flow) Submit(ctx context.Context, flowID, action string, fields map[string]string) (*api.FlowResponse, error) {
	// shortcut: every value goes as a JSON string, so a checkbox (a boolean
	// property) would be refused; the built-in login collects none. Upgrade
	// by reading the step's field types before submitting.
	values := make(api.FlowSubmitRequestFields, len(fields))
	for name, value := range fields {
		raw, _ := json.Marshal(value)
		values[name] = jx.Raw(raw)
	}
	return f.submit(ctx, flowID, &api.FlowSubmitRequest{
		Action: action,
		Fields: api.NewOptFlowSubmitRequestFields(values),
	})
}

// SubmitSSO starts a sign-in with providerID; the returned step's RedirectURL
// is where the browser goes. returnTarget is the absolute URL the provider's
// callback sends the browser back to, on Origin, where the host reads the
// next step with Step.
func (f *Flow) SubmitSSO(ctx context.Context, flowID, providerID, returnTarget string) (*api.FlowResponse, error) {
	return f.submit(ctx, flowID, &api.FlowSubmitRequest{
		Action:        "sso",
		SSOProviderID: api.NewOptString(providerID),
		ReturnTarget:  api.NewOptString(returnTarget),
	})
}

func (f *Flow) submit(ctx context.Context, flowID string, req *api.FlowSubmitRequest) (*api.FlowResponse, error) {
	step, err := f.submitOnce(ctx, flowID, req)
	if err == nil || !isProofInvalid(err) || req.GateProofs.IsSet() {
		return step, err
	}
	// A step that creates a user is gated by a puzzle, and only a step read
	// issues one: a submit cannot carry a proof it was never given. Rather
	// than read the step before every submit, answer the refusal — which is
	// also what a proof that expired or was already spent comes back as. The
	// gate is checked before the user is created, so nothing happened yet.
	return f.solveAndResubmit(ctx, flowID, req)
}

func (f *Flow) submitOnce(ctx context.Context, flowID string, req *api.FlowSubmitRequest) (*api.FlowResponse, error) {
	res, err := f.client.SubmitFlowStep(f.forward(ctx), req, api.SubmitFlowStepParams{
		FlowID: flowID,
		Origin: f.origin(),
	})
	if err != nil {
		return nil, fmt.Errorf("login: submit: %w", err)
	}
	return f.response("submit", res)
}

// solveAndResubmit reads the step for a fresh puzzle, solves it, and submits
// the same body again. Once: a second refusal is the server's answer.
func (f *Flow) solveAndResubmit(ctx context.Context, flowID string, req *api.FlowSubmitRequest) (*api.FlowResponse, error) {
	step, err := f.Step(ctx, flowID)
	if err != nil {
		return nil, err
	}
	proofs, err := solveGates(step.Step.Gates)
	if err != nil {
		return nil, err
	}
	if proofs == nil {
		return nil, &APIError{Op: "submit", Code: "flow.proof_invalid", Status: 403,
			Message: "the step asks for a proof of work but issued no challenge"}
	}
	req.GateProofs = api.NewOptFlowSubmitRequestGateProofs(proofs)
	return f.submitOnce(ctx, flowID, req)
}

// isProofInvalid reports the refusal a missing, expired or spent sign-up
// proof comes back as.
func isProofInvalid(err error) bool {
	e, ok := errors.AsType[*APIError](err)
	return ok && e.Code == "flow.proof_invalid"
}

// Exchange turns a completed flow's handoff token into the session token the
// host keeps in its session cookie, and the seconds the API gave that
// cookie (0 when it set none), so the host's copy expires with the API's.
func (f *Flow) Exchange(ctx context.Context, handoffToken string) (token string, maxAge int, err error) {
	res, err := f.client.ExchangeHandoff(f.forward(ctx), &api.ExchangeRequest{HandoffToken: handoffToken},
		api.ExchangeHandoffParams{ProjectID: f.projectID})
	if err != nil {
		return "", 0, fmt.Errorf("login: exchange: %w", err)
	}
	session, ok := res.(*api.SessionWithTokenResponseHeaders)
	if !ok {
		return "", 0, apiError("exchange", res)
	}
	return session.Response.SessionToken, cookieMaxAge(session.SetCookie), nil
}

func (f *Flow) origin() api.OptURI {
	u, err := url.Parse(f.Origin)
	if f.Origin == "" || err != nil {
		return api.OptURI{}
	}
	return api.NewOptURI(*u)
}

// response is the flow in res, or the API's error. Every flow operation
// answers the same success type, and a refused submission answers the step
// with its error under 400, which is a step to render like any other.
func (f *Flow) response(op string, res any) (*api.FlowResponse, error) {
	switch r := res.(type) {
	case *api.FlowResponseHeaders:
		f.rotate(r.SetCookie)
		return &r.Response, nil
	case *api.SubmitFlowStepBadRequestHeaders:
		if r.Response.Type == api.FlowResponseSubmitFlowStepBadRequest {
			f.rotate(r.SetCookie)
			return &r.Response.FlowResponse, nil
		}
		return nil, apiError(op, &r.Response.ErrorDetails)
	}
	return nil, apiError(op, res)
}

// rotate takes the new flow cookie out of a response's Set-Cookie lines. The
// name carries the flow's id, which CreateFlow only learns from the response,
// so the prefix is what identifies it.
func (f *Flow) rotate(setCookie []string) {
	for _, line := range setCookie {
		c, err := http.ParseSetCookie(line)
		if err != nil || !strings.HasPrefix(c.Name, flowCookiePrefix) {
			continue
		}
		f.CookieName, f.Cookie, f.CookieMaxAge = c.Name, c.Value, cookieMaxAge(line)
	}
}

// cookieMaxAge is the seconds a Set-Cookie line gives its cookie: Max-Age,
// else what Expires amounts to, else 0, as a browser reads it.
func cookieMaxAge(setCookie string) int {
	c, err := http.ParseSetCookie(setCookie)
	if err != nil {
		return 0
	}
	if c.MaxAge == 0 && !c.Expires.IsZero() {
		return max(0, int(time.Until(c.Expires).Seconds()))
	}
	return max(0, c.MaxAge)
}

// APIError is an error response the API documents: the code a host can act
// on, and the message, for its logs.
type APIError struct {
	Op      string
	Code    api.ErrorCode
	Message string
	// Status is the API's HTTP status, 0 when the response carried none. A
	// 4xx is the browser's mistake and not this server's: the caller answers
	// in kind rather than turning every refusal into a 502.
	Status int
}

// ClientError reports whether err is an API error the request itself caused,
// so retrying it unchanged will fail the same way.
func ClientError(err error) bool {
	e, ok := errors.AsType[*APIError](err)
	return ok && e.Status >= 400 && e.Status < 500
}

func (e *APIError) Error() string {
	return fmt.Sprintf("login: %s: %s (%s)", e.Op, e.Message, e.Code)
}

// restartable are the codes after which the flow is gone for good, so the
// only way on is a fresh one: the state the browser holds is unknown,
// expired, invalid, or already spent.
var restartable = []api.ErrorCode{
	"flow.not_found", "flow.completed", "flow.cookie_invalid", "flow.cookie_expired",
	// The auth attempt behind the flow expired or was already handed off; the
	// widget restarts on it too (zitadel-login.ts).
	"flow.restart_required",
}

// Restartable reports whether err says the flow err came from cannot go on
// and a new one should start.
func Restartable(err error) bool {
	e, ok := errors.AsType[*APIError](err)
	return ok && slices.Contains(restartable, e.Code)
}

// apiError is a documented error response as a Go error. The generated
// client has one Go type per operation and status, so rather than a case
// per type, the response is read back as JSON for the code and message
// every error carries, unwrapping the {StatusCode, Response} envelope.
func apiError(op string, res any) error {
	body, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("login: %s: unexpected response %T", op, res)
	}
	var envelope struct {
		StatusCode int
		Response   json.RawMessage
	}
	status := 0
	if json.Unmarshal(body, &envelope) == nil && len(envelope.Response) > 0 {
		body, status = envelope.Response, envelope.StatusCode
	}
	var details api.ErrorDetails
	if json.Unmarshal(body, &details) == nil && details.Code != "" {
		return &APIError{Op: op, Code: details.Code, Message: details.Message, Status: status}
	}
	return fmt.Errorf("login: %s: unexpected response %T", op, res)
}
