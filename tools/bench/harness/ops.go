package harness

import (
	"context"
	"fmt"
	"net/http"

	api "go.zitadel.com/zitadel/v5/api"
)

// Operation ids. They are the `op` tag on every sample and the only
// per-operation value that ever reaches a tag: paths carrying resource ids
// never do, so the vocabulary — and the number of time series — is bounded
// by this list, not by the dataset.
const (
	OpCreateSignIn   = "create_sign_in"
	OpVerifyPassword = "verify_password"
	OpGetUser        = "get_user"
)

// Operations lists every operation id, for the entry script to declare one
// sub-metric per operation from the same vocabulary the tags use.
var Operations = []string{OpCreateSignIn, OpVerifyPassword, OpGetUser}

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

// LoginResult is what a completed login journey hands back.
type LoginResult struct {
	SessionID    string `json:"session_id"`
	SessionToken string `json:"session_token"`
}

// Login signs the user in the way an application's server does: it opens a
// sign-in, which is what its login page draws, and verifies the login name and
// password a person entered there. Every failure is an *OpError naming the
// operation that failed.
func Login(ctx context.Context, c *api.Client, t Target) (LoginResult, error) {
	project, origin := api.ProjectID(t.ProjectID), api.NewOptAppOrigin(api.AppOrigin(t.Origin))
	created, err := c.CreateSignIn(WithOp(ctx, OpCreateSignIn), &api.CreateSignInRequest{Origin: origin}, api.CreateSignInParams{ProjectID: project})
	opened, err := signInAnswer(OpCreateSignIn, created, err)
	if err != nil {
		return LoginResult{}, err
	}
	attempt, ok := opened.AttemptID.Get()
	if !ok {
		return LoginResult{}, &OpError{Op: OpCreateSignIn, Status: http.StatusOK, Code: CodeUnexpectedResponse, Err: fmt.Errorf("no attempt; state %q", opened.State)}
	}

	verified, err := c.VerifySignIn(WithOp(ctx, OpVerifyPassword), &api.VerifySignInRequest{
		Origin:     origin,
		Identifier: api.NewOptString(t.Email),
		Password:   api.NewOptString(t.Password),
	}, api.VerifySignInParams{ProjectID: project, AttemptID: attempt})
	done, err := signInAnswer(OpVerifyPassword, verified, err)
	if err != nil {
		return LoginResult{}, err
	}
	token, ok := done.SessionToken.Get()
	if !ok {
		return LoginResult{}, &OpError{Op: OpVerifyPassword, Status: http.StatusOK, Code: CodeUnexpectedResponse, Err: fmt.Errorf("no session; state %q", done.State)}
	}
	return LoginResult{SessionID: string(done.Session.Value.SessionID), SessionToken: token}, nil
}

// signInAnswer is the answer the sign-in calls share, or their failure
// classified.
func signInAnswer(op string, res any, err error) (*api.SignInResponse, error) {
	if err != nil {
		return nil, Classify(op, err)
	}
	if answer, ok := res.(*api.SignInResponseHeaders); ok {
		return &answer.Response, nil
	}
	return nil, classifyResponse(op, 0, res)
}

// GetUser performs GET /users/{id} with the operator bearer.
func GetUser(ctx context.Context, c *api.Client, t Target) (*api.User, error) {
	res, err := c.GetUser(WithOp(ctx, OpGetUser), api.GetUserParams{ProjectID: api.ProjectID(t.ProjectID), UserID: api.UserID(t.UserID)})
	if err != nil {
		return nil, Classify(OpGetUser, err)
	}
	switch r := res.(type) {
	case *api.User:
		return r, nil
	case *api.UnauthorizedResponse:
		return nil, classifyResponse(OpGetUser, http.StatusUnauthorized, r)
	case *api.GetUserNotFound:
		return nil, classifyResponse(OpGetUser, http.StatusNotFound, r)
	default:
		return nil, classifyResponse(OpGetUser, 0, res)
	}
}
