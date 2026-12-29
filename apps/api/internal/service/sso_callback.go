package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
)

var errSSOCallbackMixUp = errors.New("sso callback answered by another connection")

// refusedEventType is the event a callback refused before its exchange is
// recorded with, chosen like for any other callback: a failure after a code
// arrived is an exchange failure, a callback without one an authorization
// failure.
func refusedEventType(in SSOCallbackInput) domain.EventType {
	if in.Code == "" {
		return domain.EventTypeAuthSSOAuthorizationFailed
	}
	return domain.EventTypeAuthSSOExchangeFailed
}

// oauthErrorAccessDenied is the one authorization error code that means the
// person declined (RFC 6749 §4.1.2.1).
const oauthErrorAccessDenied = "access_denied"

// SSOCallback finishes an external sign-in when the provider redirects
// the browser back: it consumes the state record, exchanges the code, and
// parks the outcome on the attempt for the next sign-in call to settle.
type SSOCallback struct {
	connections IDPConnectionService
	attempts    AuthAttemptService
	keys        KeyService
	variables   VariableService
	// httpClient is the hardened egress client; the token endpoint is a
	// tenant-authored URL (ADR 061).
	httpClient *http.Client
}

func NewSSOCallback(connections IDPConnectionService, attempts AuthAttemptService, keys KeyService, variables VariableService, httpClient *http.Client) *SSOCallback {
	return &SSOCallback{connections: connections, attempts: attempts, keys: keys, variables: variables, httpClient: httpClient}
}

// SSOCallbackInput is the provider's redirect, picked apart by the
// handler.
type SSOCallbackInput struct {
	// Issuer is the authorization response's `iss` (RFC 9207), empty when
	// the provider sent none.
	Issuer string
	// ConnectionSlug is the connection the callback path names: each
	// connection has its own redirect URI, so it says which provider sent the
	// browser back.
	ConnectionSlug string
	// State is the state query value, verbatim.
	State string
	// Code is the authorization code; empty when the provider failed.
	Code string
	// BindingNonce is the browser's binding cookie value, empty when the
	// cookie is absent.
	BindingNonce string
	// Error, ErrorDescription and ErrorURI are the provider's authorization
	// error response (RFC 6749 §4.1.2.1), all empty on success.
	Error            string
	ErrorDescription string
	ErrorURI         string
}

type SSOCallbackOutput struct {
	// ReturnTarget is where the browser goes next: the page the sign-in
	// started on, stored on the record at submit.
	ReturnTarget string
	// Failure is why the person is not signed in, when the ceremony failed, for
	// the handler to log (ADR 030): [domain.ErrSignInProviderCancelled] or
	// [domain.ErrSignInProviderFailed], with its cause. It is set beside an
	// error too, when storing the outcome failed.
	Failure error
	// ProjectID and Slug name the project and the connection, for that line.
	ProjectID string
	Slug      string
}

// Process consumes the state record and stores the ceremony's outcome on it.
// Any failure after the consume, the provider's, the configuration's or this
// process's, is stored as a generic outcome and returned as the output's
// Failure, and the browser still goes back to the return target, where the
// next call answers it. Process itself returns an error only when
// the state cannot be consumed or the outcome cannot be stored: for both, the
// handler answers its uniform error page, and in the second the output still
// carries the Failure.
func (c *SSOCallback) Process(ctx context.Context, in SSOCallbackInput) (SSOCallbackOutput, error) {
	// The project is read from the state because the lookup needs one and
	// this request carries no other project source. A state without one is
	// answered exactly like an unknown state.
	projectID := domain.SSOStateProjectID(in.State)
	if projectID == "" {
		return SSOCallbackOutput{}, domain.ErrSSOStateInvalid()
	}
	check, err := c.attempts.ConsumeSSOState(ctx, projectID, in.State, in.BindingNonce)
	if err != nil {
		return SSOCallbackOutput{}, err
	}
	// Bound only after the consume: until a record matches, the project
	// comes from the query alone.
	audit.BindPublicRequest(ctx, projectID, "")
	pending := check.Pending

	if in.ConnectionSlug != pending.ProviderSlug {
		return c.fail(ctx, projectID, check, fmt.Errorf("%w: the callback path names connection %q, the state pins %q", errSSOCallbackMixUp, in.ConnectionSlug, pending.ProviderSlug), refusedEventType(in))
	}

	var conn idp.Connection
	var connErr error
	if in.Issuer != "" || (in.Error == "" && in.Code != "") {
		conn, connErr = c.pinnedConnection(ctx, projectID, pending)
	}
	if in.Issuer != "" && connErr == nil && in.Issuer != conn.OIDC.Issuer {
		return c.fail(ctx, projectID, check, fmt.Errorf("%w: the callback's iss %q is not the issuer %q of connection %q", errSSOCallbackMixUp, in.Issuer, conn.OIDC.Issuer, pending.ProviderSlug), refusedEventType(in))
	}
	if in.Error != "" {
		if connErr != nil {
			getLoggingContext(ctx, "sign_in").Warn("sso callback could not check the iss of a provider error",
				slog.String("project_id", projectID),
				slog.String("slug", pending.ProviderSlug),
				slog.Any("error", connErr),
			)
		}
		// The description and URI go to the operator's line and are never
		// stored: the person learns only whether they or the provider said no.
		cause := fmt.Errorf("the provider answered %q: %q (%s)", in.Error, in.ErrorDescription, in.ErrorURI)
		if in.Error != oauthErrorAccessDenied {
			return c.fail(ctx, projectID, check, cause, domain.EventTypeAuthSSOAuthorizationFailed)
		}
		return c.park(ctx, projectID, check, domain.SSOCallbackCancelled, domain.ErrSignInProviderCancelled().WithParent(cause), domain.EventTypeAuthSSOAuthorizationFailed)
	}

	if in.Code == "" {
		return c.fail(ctx, projectID, check, errors.New("the callback carried neither a code nor an error"), domain.EventTypeAuthSSOAuthorizationFailed)
	}

	if connErr != nil {
		return c.fail(ctx, projectID, check, connErr, domain.EventTypeAuthSSOExchangeFailed)
	}
	deploymentID, err := c.deploymentID(ctx, projectID, check.AuthAttemptID)
	if err != nil {
		return c.fail(ctx, projectID, check, err, domain.EventTypeAuthSSOExchangeFailed)
	}
	identity, err := c.exchange(ctx, projectID, deploymentID, in.Code, pending, conn)
	if err != nil {
		return c.fail(ctx, projectID, check, err, domain.EventTypeAuthSSOExchangeFailed)
	}
	result := &domain.SSOCallbackResult{
		Subject:              identity.Subject,
		ConnectionRevisionID: identity.RevisionID,
		Claims:               identity.Claims,
		Verified:             identity.Verified,
		AuthTime:             identity.AuthTime,
	}
	if err := c.attempts.SetSSOCallbackResult(ctx, projectID, check, result, domain.EventTypeAuthSSOExchangeSucceeded); err != nil {
		// The row was replaced or removed, so storing the error key would
		// fail the same way.
		if errors.Is(err, domain.ErrSSOStateInvalid()) {
			return SSOCallbackOutput{}, err
		}
		return c.fail(ctx, projectID, check, domain.ErrInternal(err), domain.EventTypeAuthSSOExchangeFailed)
	}
	return SSOCallbackOutput{ReturnTarget: pending.ReturnTarget, ProjectID: projectID, Slug: pending.ProviderSlug}, nil
}

func (c *SSOCallback) pinnedConnection(ctx context.Context, projectID string, pending *domain.SSOStatePayload) (idp.Connection, error) {
	connection, err := c.connections.GetRevision(ctx, projectID, pending.ConnectionRevisionID)
	if err != nil {
		return idp.Connection{}, err
	}
	return idp.ParseConnection(connection.RevisionID, connection.Document)
}

func (c *SSOCallback) deploymentID(ctx context.Context, projectID, attemptID string) (string, error) {
	if attemptID == "" {
		return "", nil
	}
	attempt, err := c.attempts.GetByID(ctx, projectID, attemptID)
	if err != nil {
		return "", err
	}
	return attempt.DeploymentID, nil
}

func (c *SSOCallback) exchange(ctx context.Context, projectID, deploymentID, code string, pending *domain.SSOStatePayload, conn idp.Connection) (idp.ExternalIdentity, error) {
	if err := resolveSSOClientID(ctx, c.variables, projectID, deploymentID, &conn); err != nil {
		return idp.ExternalIdentity{}, err
	}
	secret, err := c.resolveClientSecret(ctx, projectID, deploymentID, conn)
	if err != nil {
		return idp.ExternalIdentity{}, err
	}
	verifier, err := pending.DecryptPKCEVerifier(decrypterOfWritingKey(ctx, c.keys))
	if err != nil {
		return idp.ExternalIdentity{}, err
	}
	client, err := idp.NewOIDCClient(ctx, conn, pending.RedirectURI, c.httpClient)
	if err != nil {
		return idp.ExternalIdentity{}, err
	}
	return client.Callback(ctx, idp.CallbackRequest{
		Code:         code,
		Nonce:        pending.OIDCNonce,
		PKCEVerifier: verifier,
		RedirectURI:  pending.RedirectURI,
		RevisionID:   pending.ConnectionRevisionID,
		ClientSecret: secret,
	})
}

// resolveClientSecret reads the secret for the token exchange from the
// variable the connection names. A plain value is refused: it is readable
// through the variables surface, and refusing it makes the misconfiguration
// visible.
func (c *SSOCallback) resolveClientSecret(ctx context.Context, projectID, deploymentID string, conn idp.Connection) (domain.Secret, error) {
	name, ok := domain.VariableReferenceName(conn.OIDC.ClientSecretRef)
	if !ok {
		// The schema accepts only a whole-value `${{ NAME }}` reference. The
		// value is not echoed: it may be a pasted secret, and this error is
		// logged.
		return domain.Secret{}, errors.New("client_secret is not a variable reference")
	}
	secret, err := secretVariable(ctx, c.variables, decrypterOfWritingKey(ctx, c.keys), projectID, deploymentID, name)
	if err != nil {
		return domain.Secret{}, err
	}
	if secret.IsZero() {
		return domain.Secret{}, fmt.Errorf("client_secret variable %q is missing, not a secret, or not a string", name)
	}
	return secret, nil
}

// fail stores that the provider failed with eventType and hands the cause the
// person must not see to the handler's line. An internal error is still stored,
// so the person can try again from the login page: the state is already
// consumed, and the error page has no way back.
func (c *SSOCallback) fail(ctx context.Context, projectID string, check *domain.SSOCallbackCheck, cause error, eventType domain.EventType) (SSOCallbackOutput, error) {
	return c.park(ctx, projectID, check, domain.SSOCallbackFailed, domain.ErrSignInProviderFailed(cause), eventType)
}

// park stores outcome on the consumed record, emitting eventType, and sends the
// browser back to the return target, where the next call answers it. When the
// store fails, the failure still comes back beside the error: the ceremony's
// cause is the operator's either way.
func (c *SSOCallback) park(ctx context.Context, projectID string, check *domain.SSOCallbackCheck, outcome domain.SSOCallbackFailure, failure error, eventType domain.EventType) (SSOCallbackOutput, error) {
	out := SSOCallbackOutput{
		Failure:   failure,
		ProjectID: projectID,
		Slug:      check.Pending.ProviderSlug,
	}
	result := &domain.SSOCallbackResult{Failure: outcome}
	if err := c.attempts.SetSSOCallbackResult(ctx, projectID, check, result, eventType); err != nil {
		return out, err
	}
	out.ReturnTarget = check.Pending.ReturnTarget
	return out, nil
}
