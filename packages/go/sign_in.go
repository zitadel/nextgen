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
	// VisitorIP and VisitorUserAgent are the visitor's address and User-Agent
	// header, for the project's events and the person's list of sessions.
	// Empty, those show your server.
	VisitorIP, VisitorUserAgent string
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
	// Identifier is what to ask for together with a password. Nil, the person
	// is known, so ask for the password alone.
	Identifier *SignInIdentifier `json:"identifier,omitempty"`
}

// SignInIdentifier is the identifier to ask for. When it is ReadOnly, show its
// Value.
type SignInIdentifier struct {
	Value    string `json:"value,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// SignInResult is where a sign-in stands.
type SignInResult struct {
	// SessionToken is the token of the person's session once they are signed
	// in, and empty while the project asks for more. Keep it in an HttpOnly
	// cookie.
	SessionToken string
	// UserID says who signed in, set together with SessionToken.
	UserID string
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
	if len(input.Passkey) > 0 && input.Attempt == "" {
		return nil, errors.New("zitadel: a passkey answers an earlier sign-in, so send its Attempt too")
	}
	visitor := api.OptSignInClient{Set: input.VisitorIP != "" || input.VisitorUserAgent != ""}
	visitor.Value.IP = api.OptString{Value: input.VisitorIP, Set: input.VisitorIP != ""}
	visitor.Value.UserAgent = api.OptString{Value: input.VisitorUserAgent, Set: input.VisitorUserAgent != ""}
	var (
		origin     = api.NewOptAppOrigin(api.AppOrigin(input.Origin))
		identifier = api.OptString{Value: input.Identifier, Set: input.Identifier != ""}
		password   = api.OptString{Value: input.Password, Set: input.Password != ""}
		res        any
		err        error
	)
	if input.Attempt == "" {
		res, err = c.api.CreateSignIn(ctx, &api.CreateSignInRequest{
			Origin: origin, Client: visitor, Identifier: identifier, Password: password,
		}, api.CreateSignInParams{ProjectID: api.ProjectID(project.ID)})
	} else {
		request := &api.VerifySignInRequest{Origin: origin, Client: visitor, Identifier: identifier, Password: password}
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
	result := &SignInResult{SessionToken: answered.SessionToken.Or(""), UserID: string(answered.Session.Value.UserID.Or("")), Attempt: string(answered.AttemptID.Or(""))}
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
		if ask, ok := action.Identifier.Get(); ok {
			next.Identifier = &SignInIdentifier{Value: ask.Value.Or(""), ReadOnly: ask.ReadOnly.Or(false)}
		}
		result.Actions = append(result.Actions, next)
	}
	return result, nil
}
