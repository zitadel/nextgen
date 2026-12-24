package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
)

// SSORedirectIssuer issues the redirect that begins a sign-in with a provider
// on an auth attempt: it pins the connection revision the release names, issues
// the single-use state record and builds the authorize URL the browser is sent
// to. The client is built before the state record is issued, so a provider that
// cannot be reached leaves no record behind.
type SSORedirectIssuer struct {
	connections IDPConnectionService
	attempts    AuthAttemptService
	keys        KeyService
	variables   VariableService
	// httpClient is the hardened egress client; discovery fetches a
	// tenant-authored URL (ADR 061).
	httpClient *http.Client
}

func NewSSORedirectIssuer(connections IDPConnectionService, attempts AuthAttemptService, keys KeyService, variables VariableService, httpClient *http.Client) *SSORedirectIssuer {
	return &SSORedirectIssuer{connections: connections, attempts: attempts, keys: keys, variables: variables, httpClient: httpClient}
}

// IssueSSORedirectInput names the provider the person picked and what the API
// derived from the request: the callback route the provider sends the browser to,
// and the page the callback hands it back to.
type IssueSSORedirectInput struct {
	ProjectID    string
	AttemptID    string
	ProviderSlug string
	RedirectURI  string
	ReturnTarget string
	// Reauthenticate asks the provider to have the person sign in there again,
	// whatever session it still knows them from.
	Reauthenticate bool
}

// SSORedirect is the authorize URL and the nonce the handler sets as the
// browser-binding cookie; the state record keeps the nonce's hash.
type SSORedirect struct {
	RedirectURL  string
	BindingNonce string
}

// Issue starts the sign-in. A connection that cannot be served is
// [domain.ErrSignInProviderFailed], with the cause for the log only.
func (i *SSORedirectIssuer) Issue(ctx context.Context, in IssueSSORedirectInput) (SSORedirect, error) {
	connection, err := pinnedIDPConnection(ctx, i.connections, in.ProjectID, in.ProviderSlug)
	if err != nil {
		return SSORedirect{}, err
	}
	// The engine's rejections stay out of err: the error analysis unions
	// every assignment to a variable, so a later `return err` would put the
	// engine's codes on the sign-in calls, where unavailable hides them.
	conn, parseErr := idp.ParseConnection(connection.RevisionID, connection.Document)
	if parseErr != nil {
		return SSORedirect{}, i.unavailable(parseErr)
	}
	// The client secret is not read here: the authorize request does not
	// use it.
	if resolveErr := resolveSSOClientID(ctx, i.variables, in.ProjectID, sealedDeploymentID(ctx), &conn); resolveErr != nil {
		return SSORedirect{}, i.unavailable(resolveErr)
	}
	client, clientErr := idp.NewOIDCClient(ctx, conn, in.RedirectURI, i.httpClient)
	if clientErr != nil {
		return SSORedirect{}, i.unavailable(clientErr)
	}
	var encrypter crypto.Encrypter
	if conn.OIDC.PKCEEnabled {
		crypter, err := i.keys.GetProjectCrypter(ctx, in.ProjectID, domain.EncryptionKeyPurposeSecret)
		if err != nil {
			return SSORedirect{}, err
		}
		encrypter = crypter
	}
	state, err := i.attempts.IssueSSOState(ctx, IssueSSOStateInput{
		ProjectID:            in.ProjectID,
		AttemptID:            in.AttemptID,
		ProviderSlug:         in.ProviderSlug,
		ConnectionRevisionID: connection.RevisionID,
		RedirectURI:          in.RedirectURI,
		ReturnTarget:         in.ReturnTarget,
		PKCEEncrypter:        encrypter,
	})
	if err != nil {
		return SSORedirect{}, err
	}
	redirect, err := idp.NewAuthorizeRedirect(client, idp.AuthorizeRequest{
		State:          state.State,
		Nonce:          state.OIDCNonce,
		PKCEVerifier:   state.PKCEVerifier,
		Reauthenticate: in.Reauthenticate,
	})
	if err != nil {
		return SSORedirect{}, err
	}
	return SSORedirect{RedirectURL: redirect.URL, BindingNonce: state.BindingNonce}, nil
}

// resolveSSOClientID fills a `${{ NAME }}` client_id on conn. A literal
// client_id is left as it is. A variable marked secret is refused rather than
// decrypted: the value goes into a URL the browser sees. The redirect issuer
// and the callback both resolve through this.
func resolveSSOClientID(ctx context.Context, variables VariableService, projectID, deploymentID string, conn *idp.Connection) error {
	name, ok := domain.VariableReferenceName(conn.OIDC.ClientID)
	if !ok {
		return nil
	}
	clientID, err := plainVariable(ctx, variables, projectID, deploymentID, name)
	if err != nil {
		return err
	}
	if clientID == "" {
		return fmt.Errorf("client_id variable %q is missing, a secret, or not a string", name)
	}
	conn.OIDC.ClientID = clientID
	return nil
}

// ssoVariable is the variable name names for this sign-in, from the set its
// deployment froze.
func ssoVariable(ctx context.Context, variables VariableService, projectID, deploymentID, name string) (*domain.Variable, error) {
	if deploymentID == "" {
		return nil, domain.ErrReleaseNotDeployed(nil)
	}
	set, err := variables.GetDeploymentVariables(ctx, projectID, deploymentID)
	if err != nil {
		return nil, err
	}
	return set.Variables()[name], nil
}

// plainVariable is the string value of name that a browser may see. A
// secret, a non-string, or a missing name returns an empty value.
func plainVariable(ctx context.Context, variables VariableService, projectID, deploymentID, name string) (string, error) {
	variable, err := ssoVariable(ctx, variables, projectID, deploymentID, name)
	if err != nil || variable == nil || variable.IsSecret {
		return "", err
	}
	value, _ := variable.Value.(string)
	return value, nil
}

// secretVariable is the decrypted string of a secret variable. A missing
// name or a plain value returns no secret. A decrypt failure is
// [domain.ErrFailedToDecryptVariable], as
// [VariableService.DecryptVariableSetSecrets] reports one.
func secretVariable(ctx context.Context, variables VariableService, decrypter crypto.Decrypter, projectID, deploymentID, name string) (domain.Secret, error) {
	variable, err := ssoVariable(ctx, variables, projectID, deploymentID, name)
	if err != nil || variable == nil || !variable.IsSecret {
		return domain.Secret{}, err
	}
	plain, err := variable.GetDecryptedValue(decrypter)
	if err != nil {
		return domain.Secret{}, domain.ErrFailedToDecryptVariable(err).WithDetails(map[string]any{"name": name})
	}
	value, _ := plain.(string)
	return domain.NewSecret(value), nil
}

// sealedDeploymentID is the deployment the request sealed, empty when the
// request resolved to none.
func sealedDeploymentID(ctx context.Context) string {
	resolution := RuntimeResolutionFromContext(ctx)
	if resolution == nil || resolution.Deployment == nil {
		return ""
	}
	return resolution.Deployment.ID
}

// unavailable turns an engine rejection of the connection into the error the
// person can act on; the cause they must not see reaches the log through it. An
// internal error is a bug in this process, not the provider, and stays
// internal; it is wrapped rather than passed so the error analysis does not put
// the engine's codes on the sign-in calls.
func (i *SSORedirectIssuer) unavailable(err error) error {
	if errors.Is(err, domain.ErrInternal(nil)) {
		return domain.ErrInternal(err)
	}
	return domain.ErrSignInProviderFailed(err)
}

// pinnedIDPConnection is the revision of slug the request's release pins.
func pinnedIDPConnection(ctx context.Context, connections IDPConnectionService, projectID, slug string) (*domain.IDPConnection, error) {
	pins, err := runtimePins(ctx, domain.ReleasePointerKindIDP)
	if err != nil {
		return nil, err
	}
	pin, ok := pins[slug]
	if !ok {
		return nil, domain.ErrInternal(nil).WithMessage(fmt.Sprintf("release does not pin identity provider %q", slug))
	}
	connection, err := connections.GetRevision(ctx, projectID, pin.RevisionID)
	if errors.Is(err, domain.ErrIDPConnectionNotFound()) {
		return nil, domain.ErrInternal(err).WithMessage(fmt.Sprintf("release pins a missing identity provider %q", slug))
	}
	return connection, err
}

func signInProvider(connection *domain.IDPConnection) (domain.SignInProvider, error) {
	doc, err := domain.ParseIDPConnectionDocument(connection.Document)
	if err != nil {
		return domain.SignInProvider{}, domain.ErrInternal(err).WithMessage("failed to read identity provider connection document")
	}
	provider := domain.SignInProvider{Slug: connection.Slug, Name: doc.DisplayName, ConnectionID: connection.ID}
	if doc.Template != nil {
		provider.Template = *doc.Template
	}
	return provider, nil
}
