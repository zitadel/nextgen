// Package zitadel is what the login needs of a Zitadel SDK for Go: a handful
// of calls over the generated client. An SDK would ship this file; nothing in
// it knows about pages, routes or cookies.
package zitadel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"

	"github.com/go-faster/jx"
	"github.com/ogen-go/ogen/ogenerrors"

	"go.zitadel.com/zitadel/v5/api"
)

// Client talks to one Zitadel project with its secret.
type Client struct {
	api     *api.Client
	project api.ProjectID
	origin  url.URL
}

// New returns a client for the project. origin is where the login runs, one
// of the project's origins.
func New(server, project, secret, origin string) (*Client, error) {
	parsed, err := url.Parse(origin)
	if err != nil {
		return nil, err
	}
	client, err := api.New(server, credentials(secret))
	if err != nil {
		return nil, err
	}
	return &Client{api: client, project: api.ProjectID(project), origin: *parsed}, nil
}

// Error is a refusal by Zitadel. Code is stable, so the login can pick its own
// words for the ones it expects.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Code is the code of a refusal by Zitadel, empty for any other error.
func Code(err error) string {
	if refusal, ok := errors.AsType[*Error](err); ok {
		return refusal.Code
	}
	return ""
}

// Step is where a sign-in stands.
type Step struct {
	// ID names the sign-in in the next [Client.Continue].
	ID string
	// Session is the session token once the person is signed in.
	Session string
	// Allowed are the methods the project offers, Missing the ones this person
	// still has to do.
	Allowed, Missing []api.SignInMethod
	// Passkey is the prompt for the browser, nil when there is none.
	Passkey *Passkey
}

// Passkey is a prompt for navigator.credentials: Action is get or create.
type Passkey struct {
	Action  string `json:"action"`
	Options any    `json:"options"`
}

// Done reports whether the person is signed in.
func (s *Step) Done() bool { return s.Session != "" }

// Offers reports whether the project lets people sign in with the method.
func (s *Step) Offers(method string) bool {
	for _, allowed := range s.Allowed {
		if string(allowed) == method {
			return true
		}
	}
	return false
}

// SignIn starts a sign-in. An empty password only asks what the page can
// offer. The request is the visitor's, whose address goes along.
func (c *Client) SignIn(r *http.Request, email, password string) (*Step, error) {
	res, err := c.api.CreateSignIn(r.Context(), &api.CreateSignInRequest{
		Origin:     api.AppOrigin(c.origin.String()),
		Client:     visitor(r),
		Identifier: optional(email),
		Password:   optional(password),
	}, api.CreateSignInParams{ProjectID: c.project})
	return step(res, err)
}

// ContinueWithPasskey sends the browser's answer to [Step.Passkey].
func (c *Client) ContinueWithPasskey(r *http.Request, signIn, credential string) (*Step, error) {
	answer, err := object[api.PasskeyCredential](credential)
	if err != nil {
		return nil, err
	}
	res, err := c.api.VerifySignIn(r.Context(), &api.VerifySignInRequest{
		Origin:  api.AppOrigin(c.origin.String()),
		Client:  visitor(r),
		Passkey: api.NewOptPasskeyCredential(answer),
	}, api.VerifySignInParams{ProjectID: c.project, AttemptID: api.AttemptID(signIn)})
	return step(res, err)
}

// SignUp creates an account for a stranger and signs them in. captcha is the
// token of the widget on the page.
func (c *Client) SignUp(r *http.Request, email, password, captcha string) (*Step, error) {
	attributes, err := json.Marshal(map[string]string{"email": email})
	if err != nil {
		return nil, err
	}
	user, err := object[api.CreateSignUpRequestAttributes](string(attributes))
	if err != nil {
		return nil, err
	}
	res, err := c.api.CreateSignUp(r.Context(), &api.CreateSignUpRequest{
		Origin:     api.AppOrigin(c.origin.String()),
		Client:     visitor(r),
		Attributes: user,
		Password:   password,
		Captcha:    optional(captcha),
	}, api.CreateSignUpParams{ProjectID: c.project})
	return step(res, err)
}

// Caller is the person behind a request.
type Caller struct {
	UserID, SessionID, Name string
}

// Caller answers who holds the session token, nil when nobody does.
func (c *Client) Caller(ctx context.Context, session string) (*Caller, error) {
	if session == "" {
		return nil, nil
	}
	res, err := c.api.GetMySession(withSession(ctx, session), api.GetMySessionParams{ProjectID: c.project})
	if err != nil {
		return nil, err
	}
	switch res := res.(type) {
	case *api.SessionResponseHeaders:
		return &Caller{
			UserID:    string(res.Response.UserID.Or("")),
			SessionID: string(res.Response.SessionID),
			Name:      res.Response.User.Value.Identifier.Or(string(res.Response.UserID.Or(""))),
		}, nil
	case *api.AuthUnauthorizedHeaders, *api.SessNotFoundHeaders:
		return nil, nil
	default:
		return nil, refusal(res)
	}
}

// SignOut ends the session.
func (c *Client) SignOut(ctx context.Context, caller *Caller) error {
	res, err := c.api.RevokeSession(ctx, api.RevokeSessionParams{ProjectID: c.project, SessionID: api.SessionID(caller.SessionID)})
	if err != nil {
		return err
	}
	if _, ok := res.(*api.RevokeSessionNoContent); !ok {
		return refusal(res)
	}
	return nil
}

// AddPasskey starts adding a passkey to a signed-in person's account.
func (c *Client) AddPasskey(ctx context.Context, caller *Caller) (id string, prompt *Passkey, err error) {
	res, err := c.api.CreateUserPasskeyRegistration(ctx, &api.BeginUserPasskeyRegistrationRequest{
		RpID:      c.origin.Hostname(),
		RpOrigins: []url.URL{c.origin},
		Username:  optional(caller.Name),
	}, api.CreateUserPasskeyRegistrationParams{ProjectID: c.project, UserID: api.UserID(caller.UserID)})
	if err != nil {
		return "", nil, err
	}
	started, ok := res.(*api.BeginUserPasskeyRegistrationResponse)
	if !ok {
		return "", nil, refusal(res)
	}
	return started.RegistrationID, &Passkey{Action: "create", Options: started.Options}, nil
}

// SavePasskey stores the passkey the browser created.
func (c *Client) SavePasskey(ctx context.Context, caller *Caller, id, credential string) error {
	attestation, err := object[api.FinishUserPasskeyRegistrationRequestAttestation](credential)
	if err != nil {
		return err
	}
	res, err := c.api.CompleteUserPasskeyRegistration(ctx,
		&api.FinishUserPasskeyRegistrationRequest{Attestation: attestation},
		api.CompleteUserPasskeyRegistrationParams{ProjectID: c.project, UserID: api.UserID(caller.UserID), RegistrationID: id})
	if err != nil {
		return err
	}
	if _, ok := res.(*api.FinishUserPasskeyRegistrationResponse); !ok {
		return refusal(res)
	}
	return nil
}

func step(res any, err error) (*Step, error) {
	if err != nil {
		return nil, err
	}
	signIn, ok := res.(*api.SignInResponse)
	if !ok {
		return nil, refusal(res)
	}
	out := &Step{
		ID:      string(signIn.AttemptID),
		Session: signIn.SessionToken.Or(""),
		Allowed: signIn.Allowed,
		Missing: signIn.Missing,
	}
	if passkey, ok := signIn.Passkey.Get(); ok {
		out.Passkey = &Passkey{Action: string(passkey.Action), Options: passkey.Options}
	}
	return out, nil
}

// refusal turns any of the generated error types, one per status and
// operation, into the one [Error] a caller can use.
func refusal(res any) error {
	raw, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("unexpected answer %T", res)
	}
	var refused Error
	if err := json.Unmarshal(raw, &refused); err != nil || refused.Code == "" {
		return fmt.Errorf("unexpected answer %T", res)
	}
	return &refused
}

func object[T ~map[string]jx.Raw](raw string) (T, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return nil, err
	}
	out := make(T, len(fields))
	for name, value := range fields {
		out[name] = jx.Raw(value)
	}
	return out, nil
}

func optional(value string) api.OptString {
	return api.OptString{Value: value, Set: value != ""}
}

func visitor(r *http.Request) api.OptSignInClient {
	// Behind a proxy, take the address the proxy vouches for instead.
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return api.NewOptSignInClient(api.SignInClient{IP: optional(ip), UserAgent: optional(r.UserAgent())})
}

// credentials answers with the project secret, or with the person's session
// for a call made on their behalf.
type credentials string

type sessionKey struct{}

func withSession(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, sessionKey{}, token)
}

func (s credentials) OAuth2(ctx context.Context, _ api.OperationName) (api.OAuth2, error) {
	if ctx.Value(sessionKey{}) != nil {
		return api.OAuth2{}, ogenerrors.ErrSkipClientSecurity
	}
	return api.OAuth2{Token: string(s)}, nil
}

func (credentials) SessionCookie(ctx context.Context, _ api.OperationName) (api.SessionCookie, error) {
	token, ok := ctx.Value(sessionKey{}).(string)
	if !ok {
		return api.SessionCookie{}, ogenerrors.ErrSkipClientSecurity
	}
	return api.SessionCookie{APIKey: token}, nil
}
