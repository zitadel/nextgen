package service

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// RequestClients finds the client an authorization request names:
// [ClientDirectory].
type RequestClients interface {
	RequestClient(ctx context.Context, projectID, deploymentID, clientID string) (*RequestClient, error)
}

// authCodeIssuer is the part of [AuthRequestService] a flow needs.
type authCodeIssuer interface {
	IssueCode(ctx context.Context, projectID, authRequestID, userID, sessionID string, scopes []string) (string, error)
}

// FlowAuthRequests answers authorization requests for the flow engine.
type FlowAuthRequests struct {
	requests authCodeIssuer
	clients  RequestClients
	db       StatementPool
}

// NewFlowAuthRequests builds the engine's view of the authorization requests.
func NewFlowAuthRequests(requests authCodeIssuer, clients RequestClients, db StatementPool) *FlowAuthRequests {
	return &FlowAuthRequests{requests: requests, clients: clients, db: db}
}

// Consent implements [flowengine.AuthRequestService]. A first-party client
// needs no consent unless the request says `prompt=consent` (ADR 081 §11,
// ADR 082 §3); every other client is asked for on every request, because no
// consent is remembered yet (ADR 082 §8).
func (a *FlowAuthRequests) Consent(ctx context.Context, in flowengine.AuthRequestInput) (_ *flowengine.Consent, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Consent")
	defer end(&err)

	request, target, err := a.request(ctx, in)
	if err != nil {
		return nil, err
	}
	// Another flow answered the request: its scopes are the ones that flow
	// granted, and nothing is left to consent to.
	if request.CodeHash != "" {
		return nil, domain.ErrFlowAuthRequestInvalid()
	}
	client, err := requestingClient(ctx, a.clients, request)
	if err != nil {
		return nil, err
	}
	if client.FirstParty && !slices.Contains(request.Prompt, domain.AuthRequestPromptConsent) {
		return nil, nil
	}
	return &flowengine.Consent{
		Client: flowengine.ConsentClient{
			ID:           request.ClientID,
			Name:         client.Name,
			RedirectHost: target.Host,
			DocumentHost: client.DocumentHost,
			Loopback:     client.Public && domain.IsLoopbackOrigin(target.Scheme+"://"+target.Host),
		},
		Resource: request.Resource,
		Scopes:   request.Scopes,
	}, nil
}

// Answer implements [flowengine.AuthRequestService]. A request that expired
// while the person signed in, or that another flow answered first, is
// [domain.ErrFlowAuthRequestInvalid]: the sign-in is not at fault, and the
// client starts again.
func (a *FlowAuthRequests) Answer(ctx context.Context, in flowengine.AuthRequestInput) (_ string, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Answer")
	defer end(&err)

	request, target, err := a.request(ctx, in)
	if err != nil {
		return "", err
	}
	code, err := a.issueCode(ctx, in, in.Scopes)
	if err != nil {
		return "", err
	}
	query := target.Query()
	query.Set("code", code)
	return answerTo(target, query, request), nil
}

// Deny implements [flowengine.AuthRequestService]. The request is spent like
// an answered one, so no later flow answers it: it gets a code that nobody
// receives.
func (a *FlowAuthRequests) Deny(ctx context.Context, in flowengine.AuthRequestInput) (_ string, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Deny")
	defer end(&err)

	request, target, err := a.request(ctx, in)
	if err != nil {
		return "", err
	}
	if _, err := a.issueCode(ctx, in, nil); err != nil {
		return "", err
	}
	query := target.Query()
	// RFC 6749 §4.1.2.1: the resource owner denied the request.
	query.Set("error", "access_denied")
	return answerTo(target, query, request), nil
}

// Refuse implements [flowengine.AuthRequestService].
func (a *FlowAuthRequests) Refuse(ctx context.Context, in flowengine.AuthRequestInput, refusal string) (_ string, err error) {
	ctx, end := startSpan(ctx, "FlowAuthRequests.Refuse")
	defer end(&err)

	request, _, err := a.request(ctx, in)
	if err != nil {
		return "", err
	}
	return refuseAuthRequest(ctx, a.db.Statements(), request, refusal)
}

// refuseAuthRequest spends request and returns the redirect that tells its
// client refusal. The request expires, as a denied one is spent, so no later
// flow answers it: once the browser signs in, a reload of the login page
// would otherwise send a code for the state the client heard refused.
func refuseAuthRequest(ctx context.Context, stmts AllStatements, request *domain.AuthRequest, refusal string) (string, error) {
	target, err := url.Parse(request.RedirectURI)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("the authorization request holds a redirect URI that does not parse")
	}
	if err := stmts.ExpireAuthRequest(ctx, request.ProjectID, request.ID, time.Now().UTC()); err != nil {
		// It expired, or another flow answered it a moment ago.
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return "", domain.ErrFlowAuthRequestInvalid()
		}
		if mapped := mapStorageError(err); mapped != err {
			return "", mapped
		}
		return "", domain.ErrInternal(err).WithMessage("failed to spend the authorization request")
	}
	query := target.Query()
	query.Set("error", refusal)
	return answerTo(target, query, request), nil
}

// requestingClient finds the client that sent request. A client gone since
// is [domain.ErrFlowAuthRequestInvalid]: nothing is left to answer.
func requestingClient(ctx context.Context, clients RequestClients, request *domain.AuthRequest) (*RequestClient, error) {
	client, err := clients.RequestClient(ctx, request.ProjectID, request.DeploymentID, request.ClientID)
	// The client, the release that declared it or the document that
	// describes it went away, or the project's policy stopped admitting it.
	if errors.Is(err, domain.ErrApplicationClientNotFound()) || errors.Is(err, domain.ErrReleaseRevoked()) ||
		errors.Is(err, domain.ErrClientDocumentInvalid("")) || errors.Is(err, domain.ErrClientDocumentNotAdmitted()) {
		return nil, domain.ErrFlowAuthRequestInvalid()
	}
	// The document's host does not answer, and the server kept no copy:
	// the person may try again.
	if errors.Is(err, domain.ErrClientDocumentUnavailable("")) {
		return nil, domain.ErrUnavailable().WithParent(err)
	}
	return client, err
}

// request reads the request and the redirect URI its answer goes to: the one
// the authorization endpoint matched against the client's registered ones.
func (a *FlowAuthRequests) request(ctx context.Context, in flowengine.AuthRequestInput) (*domain.AuthRequest, *url.URL, error) {
	request, err := a.db.Statements().GetAuthRequest(ctx, in.ProjectID, in.RequestID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil, domain.ErrFlowAuthRequestInvalid()
		}
		if mapped := mapStorageError(err); mapped != err {
			return nil, nil, mapped
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to read the authorization request")
	}
	target, err := url.Parse(request.RedirectURI)
	if err != nil {
		return nil, nil, domain.ErrInternal(err).WithMessage("the authorization request holds a redirect URI that does not parse")
	}
	return request, target, nil
}

func (a *FlowAuthRequests) issueCode(ctx context.Context, in flowengine.AuthRequestInput, scopes []string) (string, error) {
	code, err := a.requests.IssueCode(ctx, in.ProjectID, in.RequestID, in.UserID, in.SessionID, scopes)
	if errors.Is(err, domain.ErrAuthCodeNotIssued()) {
		return "", domain.ErrFlowAuthRequestInvalid()
	}
	return code, err
}

// answerTo is target with query, the request's state, and the issuer, which
// the client checks the answer came from (RFC 9207).
func answerTo(target *url.URL, query url.Values, request *domain.AuthRequest) string {
	query.Set("state", request.State)
	query.Set("iss", request.Issuer)
	answer := *target
	answer.RawQuery = query.Encode()
	return answer.String()
}

var _ flowengine.AuthRequestService = (*FlowAuthRequests)(nil)
