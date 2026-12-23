package service

import (
	"context"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
)

// The sign-in that another application asked for. Its authorization request
// sent the browser to the login page, and the sign-in ends where that
// application waits: with a code, or with the refusal of the person.

// SignInAuthRequest is the authorization request the login page was opened for.
type SignInAuthRequest struct {
	ID string
	// Binding is the value of the cookie that shows this is the browser the
	// request was sent to.
	Binding string
}

// SignInConsent is what the person answered to [domain.SignInActionConsent].
type SignInConsent struct {
	Accept bool
	// Scopes are the ones the person granted, nil when the page named none.
	Scopes []string
}

// SignInStart is what the application that asked wants the page to start with.
// It proves nothing and binds nobody: the person may do something else.
type SignInStart struct {
	// SignUp asks for a new account.
	SignUp bool
	// Connection is the slug of the provider to go to without a click.
	Connection string
}

// admit returns the authorization request a new sign-in answers, nil without
// one.
func (s *signInService) admit(ctx context.Context, projectID, origin string, request *SignInAuthRequest) (*AdmittedAuthRequest, error) {
	if request == nil {
		return nil, nil
	}
	return s.authRequests.Admit(ctx, AdmitAuthRequestInput{ProjectID: projectID, ID: request.ID, Binding: request.Binding, Origin: origin})
}

// answerWithoutSignIn answers the request from the session the person holds
// already, or refuses one that forbids a page. It answers nil when the person
// has to do something.
func (s *signInService) answerWithoutSignIn(ctx context.Context, request *AdmittedAuthRequest, session *BrowserSession, schemas []signInSchema) (*SignInResult, error) {
	in := flowengine.AuthRequestInput{ProjectID: request.ProjectID, RequestID: request.ID}
	refusal := flowengine.RefusalLoginRequired
	if session != nil {
		ids := make([]string, len(schemas))
		for i, schema := range schemas {
			ids[i] = schema.id
		}
		answers, err := sessionMayAnswer(ctx, s.db.Statements(), s.requirements, request, *session, ids, time.Now())
		if err != nil {
			return nil, err
		}
		if answers {
			in.UserID, in.SessionID = session.UserID, session.ID
			consent, err := s.authRequests.Consent(ctx, in)
			if err != nil {
				return nil, err
			}
			if consent == nil || consent.Remembered {
				in.Scopes = rememberedScopes(consent)
				redirectTo, err := s.authRequests.Answer(ctx, in)
				if err != nil {
					return nil, err
				}
				return &SignInResult{RedirectTo: redirectTo, RequestedBy: &request.Client}, nil
			}
			refusal = flowengine.RefusalConsentRequired
		}
	}
	if !slices.Contains(request.Prompt, domain.AuthRequestPromptNone) {
		return nil, nil
	}
	redirectTo, err := s.authRequests.Refuse(ctx, in, refusal)
	if err != nil {
		return nil, err
	}
	return &SignInResult{RedirectTo: redirectTo, RequestedBy: &request.Client}, nil
}

// rememberedScopes are the scopes a person granted earlier. Nil, without a
// consent, grants the ones the request names, so an empty grant is not nil.
func rememberedScopes(consent *flowengine.Consent) []string {
	if consent == nil {
		return nil
	}
	return append(make([]string, 0, len(consent.Granted)), consent.Granted...)
}

// asRequested adds to the first answer of a sign-in who asked for it and what
// they want the page to start with.
func (r *SignInResult) asRequested(request *AdmittedAuthRequest) *SignInResult {
	if request == nil {
		return r
	}
	r.RequestedBy = &request.Client
	r.StartWith.SignUp = slices.Contains(request.Prompt, domain.AuthRequestPromptCreate)
	var providers []domain.FlowSSOProvider
	for i, action := range r.Actions {
		if action.Connection != nil {
			providers = append(providers, *action.Connection)
		}
		if action.Identifier != nil && action.Identifier.Value == nil && request.LoginHint != "" {
			hinted := *action.Identifier
			hinted.Value = &request.LoginHint
			r.Actions[i].Identifier = &hinted
		}
	}
	r.StartWith.Connection = domain.HintedSSOProvider(request.IDPHint, providers)
	return r
}

// nameRequester adds to a later answer who asked for the sign-in. The page may
// have been loaded again since the first one.
func (s *signInService) nameRequester(ctx context.Context, attempt *domain.AuthAttempt, result *SignInResult) (*SignInResult, error) {
	if attempt.SignIn.AuthRequestID == "" || result.Done() {
		return result, nil
	}
	client, err := s.authRequests.Requester(ctx, attempt.ProjectID, attempt.SignIn.AuthRequestID)
	if err != nil {
		return nil, err
	}
	result.RequestedBy = client
	return result, nil
}

// answerConsent takes what the person answered. It counts only from a person
// who proved who they are and was asked.
func (s *signInService) answerConsent(ctx context.Context, in SignInInput, attempt *domain.AuthAttempt, schemas []signInSchema) (*SignInResult, error) {
	if attempt.IsExpired() || attempt.IsHandedOff() || attempt.SignIn.ShownClient == "" {
		return nil, domain.ErrAuthAttemptInvalidState()
	}
	if _, err := s.judge(ctx, attempt, schemas); err != nil {
		return nil, err
	}
	if !attempt.IsCompleted() {
		return nil, domain.ErrAuthAttemptInvalidState()
	}
	return s.finish(ctx, in.SignInPage, attempt, in.Consent)
}

// agree is what the request is answered with, once the person agreed to what
// its application asks for or has nothing to agree to. Until then, and when
// they refuse, it returns the sign-in's own answer instead.
func (s *signInService) agree(ctx context.Context, attempt *domain.AuthAttempt, sessionID string, answer *SignInConsent) (*flowengine.AuthRequestInput, *SignInResult, error) {
	in := flowengine.AuthRequestInput{
		ProjectID: attempt.ProjectID,
		RequestID: attempt.SignIn.AuthRequestID,
		UserID:    attempt.ResolvedUserID(),
		SessionID: sessionID,
	}
	if answer != nil && !answer.Accept {
		// Nobody is signed in, so the refusal names no session.
		in.SessionID = ""
		redirectTo, err := s.authRequests.Deny(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		return nil, &SignInResult{ID: attempt.ID, ExpiresAt: attempt.ExpiresAt(), RedirectTo: redirectTo}, nil
	}
	consent, err := s.authRequests.Consent(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case consent == nil:
		// The client may have become the project's own since the person was
		// asked. What they granted still holds.
		if answer != nil {
			in.Scopes = answer.Scopes
		}
		return &in, nil, nil
	case consent.Remembered && attempt.SignIn.ShownClient == "":
		in.Scopes = rememberedScopes(consent)
		return &in, nil, nil
	case answer == nil || attempt.SignIn.ShownClient != consent.Digest:
		// Also a person who agreed to a client that changed meanwhile.
		asks, err := s.askConsent(ctx, attempt, consent)
		return nil, asks, err
	}
	in.Answered, in.ShownDigest = true, consent.Digest
	if answer.Scopes == nil {
		in.Scopes, err = domain.ConsentGrantUnnamed(consent.Scopes)
	} else {
		in.Scopes, err = domain.ConsentGrant(consent.Scopes, answer.Scopes)
	}
	if err != nil {
		return nil, nil, err
	}
	return &in, nil, nil
}

// askConsent asks the person for what the application wants to do, and
// remembers which application they saw.
func (s *signInService) askConsent(ctx context.Context, attempt *domain.AuthAttempt, consent *flowengine.Consent) (*SignInResult, error) {
	actions := newActionList(attempt)
	if !actions.wants(domain.SignInActionConsent) {
		return actions.result(attempt)
	}
	if attempt.SignIn.ShownClient != consent.Digest {
		attempt.SignIn.ShownClient = consent.Digest
		if err := s.db.Statements().SetAuthAttemptSignIn(ctx, attempt.ProjectID, attempt.ID, attempt.SignIn); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to remember what the person was asked")
		}
	}
	actions.add(SignInAction{Type: domain.SignInActionConsent, Consent: &flowengine.StepConsent{
		Client:   consent.Client,
		Resource: consent.Resource,
		Scopes:   consent.Choices(),
	}})
	return actions.result(attempt)
}
