package zitadel

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/go-faster/jx"

	"go.zitadel.com/zitadel/v5/api"
)

// SignInInput is what a person entered on your own login page.
type SignInInput struct {
	// Origin is the origin your login page runs on, one of the project's
	// origins.
	Origin string
	// Attempt is the Attempt of the last answer, to go on with that sign-in.
	// Empty, a new one starts.
	Attempt string
	// Identifier is what the person signs in with, such as their email. It
	// goes with the password.
	Identifier string
	// Password is the password they typed.
	Password string
	// Passkey is what the browser returned for a passkey, the JSON that
	// credential.toJSON() writes.
	Passkey json.RawMessage
}

// SignInAction is something the person can do to get further. Send it to your
// page as JSON.
type SignInAction struct {
	// Type is "password", "passkey" for a passkey they have, or
	// "passkey_register" to set up a new one.
	Type string `json:"type"`
	// Options is the JSON the browser needs for a passkey. Read it with
	// PublicKeyCredential.parseRequestOptionsFromJSON, and with
	// parseCreationOptionsFromJSON for "passkey_register".
	Options json.RawMessage `json:"options,omitempty"`
}

// SignInResult is where a sign-in stands.
type SignInResult struct {
	// SessionToken is the token of the person's session once they are signed
	// in, and empty while the project asks for more. Keep it in an HttpOnly
	// cookie.
	SessionToken string
	// Attempt goes with the next proof. Keep it on your server or in an
	// HttpOnly cookie.
	Attempt string
	// Actions are what the person can do next. Any one of them is enough, so
	// draw them all.
	Actions []SignInAction
}

// SignIn signs a person in to a project from a login page you draw yourself.
// Call it on your server, on a client with the project secret as its token.
//
// A wrong password and an unknown person are both refused with the code
// "sign_in.refused".
func (c *Client) SignIn(ctx context.Context, project Project, input SignInInput) (*SignInResult, error) {
	var (
		identifier = api.OptString{Value: input.Identifier, Set: input.Identifier != ""}
		password   = api.OptString{Value: input.Password, Set: input.Password != ""}
		res        any
		err        error
	)
	if input.Attempt == "" {
		res, err = c.api.CreateSignIn(ctx, &api.CreateSignInRequest{
			Origin: api.NewOptAppOrigin(api.AppOrigin(input.Origin)), Identifier: identifier, Password: password,
		}, api.CreateSignInParams{ProjectID: api.ProjectID(project.ID)})
	} else {
		request := &api.VerifySignInRequest{Origin: api.NewOptAppOrigin(api.AppOrigin(input.Origin)), Identifier: identifier, Password: password}
		if len(input.Passkey) > 0 {
			var passkey api.PasskeyCredential
			if err := passkey.Decode(jx.DecodeBytes(input.Passkey)); err != nil {
				return nil, err
			}
			request.Passkey = api.NewOptPasskeyCredential(passkey)
		}
		res, err = c.api.VerifySignIn(ctx, request, api.VerifySignInParams{ProjectID: api.ProjectID(project.ID), AttemptID: api.AttemptID(input.Attempt)})
	}
	headers, err := answer[*api.SignInResponseHeaders](res, err)
	if err != nil {
		return nil, err
	}
	answered := headers.Response
	result := &SignInResult{SessionToken: answered.SessionToken.Or(""), Attempt: string(answered.AttemptID.Or(""))}
	if result.SessionToken == "" && result.Attempt == "" {
		return nil, errors.New("zitadel: the server answered a sign-in without a session or a way to go on")
	}
	for _, action := range answered.Actions {
		next := SignInAction{Type: string(action.Type)}
		if action.Options.Set {
			if next.Options, err = action.Options.Value.MarshalJSON(); err != nil {
				return nil, err
			}
		}
		result.Actions = append(result.Actions, next)
	}
	return result, nil
}
