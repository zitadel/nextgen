package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/idp"
)

// FlowSSORedirectIssuer implements [flowengine.SSORedirectIssuer] over the
// connection service, the IdP engine and the auth-attempt service. The
// client is built before the state record is issued, so a provider that
// cannot be reached leaves no record behind.
type FlowSSORedirectIssuer struct {
	connections IDPConnectionService
	attempts    AuthAttemptService
	keys        KeyService
	variables   VariableService
	// httpClient is the hardened egress client; discovery fetches a
	// tenant-authored URL (ADR 061).
	httpClient *http.Client
	// teams serves teams' own connections, which no release pins; nil, none
	// is found.
	teams *TeamConnectionService
}

// WithTeamConnections lets the issuer start sign-ins through teams' own
// connections, at their newest revision.
func (i *FlowSSORedirectIssuer) WithTeamConnections(teams *TeamConnectionService) *FlowSSORedirectIssuer {
	i.teams = teams
	return i
}

// ssoConnection is the revision a sign-in through slug uses: a team's own
// connection's newest one while it is live, else the one the request's
// release pins.
func ssoConnection(ctx context.Context, connections IDPConnectionService, teams *TeamConnectionService, projectID, slug string) (*domain.IDPConnection, error) {
	if !domain.IsTeamConnectionSlug(slug) {
		return pinnedIDPConnection(ctx, connections, projectID, slug)
	}
	if teams == nil {
		return nil, domain.ErrIDPConnectionNotFound()
	}
	return teams.LiveConnection(ctx, projectID, slug)
}

func NewFlowSSORedirectIssuer(connections IDPConnectionService, attempts AuthAttemptService, keys KeyService, variables VariableService, httpClient *http.Client) *FlowSSORedirectIssuer {
	return &FlowSSORedirectIssuer{connections: connections, attempts: attempts, keys: keys, variables: variables, httpClient: httpClient}
}

var _ flowengine.SSORedirectIssuer = (*FlowSSORedirectIssuer)(nil)

func (i *FlowSSORedirectIssuer) Issue(ctx context.Context, in flowengine.IssueSSORedirectInput) (flowengine.SSORedirectOutput, error) {
	connection, err := ssoConnection(ctx, i.connections, i.teams, in.ProjectID, in.ProviderSlug)
	if err != nil {
		return flowengine.SSORedirectOutput{}, err
	}
	// The engine's rejections stay out of err: the error analysis unions
	// every assignment to a variable, so a later `return err` would put the
	// engine's codes on the submit endpoint, where unavailable hides them.
	conn, parseErr := idp.ParseConnection(connection.RevisionID, connection.Document)
	if parseErr != nil {
		return flowengine.SSORedirectOutput{}, i.unavailable(parseErr)
	}
	// The client secret is not read here: the authorize request does not
	// use it.
	if resolveErr := resolveSSOClientID(ctx, i.variables, in.ProjectID, sealedDeploymentID(ctx), &conn); resolveErr != nil {
		return flowengine.SSORedirectOutput{}, i.unavailable(resolveErr)
	}
	client, clientErr := idp.NewOIDCClient(ctx, conn, in.RedirectURI, i.httpClient)
	if clientErr != nil {
		return flowengine.SSORedirectOutput{}, i.unavailable(clientErr)
	}
	var encrypter crypto.Encrypter
	if conn.OIDC.PKCEEnabled {
		crypter, err := i.keys.GetProjectCrypter(ctx, in.ProjectID, domain.EncryptionKeyPurposeSecret)
		if err != nil {
			return flowengine.SSORedirectOutput{}, err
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
		return flowengine.SSORedirectOutput{}, err
	}
	redirect, err := idp.NewAuthorizeRedirect(client, idp.AuthorizeRequest{
		State:        state.State,
		Nonce:        state.OIDCNonce,
		PKCEVerifier: state.PKCEVerifier,
	})
	if err != nil {
		return flowengine.SSORedirectOutput{}, err
	}
	return flowengine.SSORedirectOutput{RedirectURL: redirect.URL, BindingNonce: state.BindingNonce}, nil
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

// secretVariable is the decrypted string of a secret variable, read live
// rather than from the set the deployment froze: setVariables rotates a
// secret at once, and an undo never brings a replaced one back. A missing
// name or a plain value returns an empty string. A decrypt failure is
// [domain.ErrFailedToDecryptVariable], as [VariableService.GetDecryptedVariables]
// reports one.
func secretVariable(ctx context.Context, variables VariableService, projectID, deploymentID, name string) (string, error) {
	if deploymentID == "" {
		return "", domain.ErrReleaseNotDeployed(nil)
	}
	// Every deployment serves the primary kind: previews are gone.
	kind := domain.DeploymentOriginKindPrimary
	read, err := variables.GetDecryptedVariables(ctx, domain.VariableOwner{ProjectID: projectID}, &kind, name)
	if err != nil {
		return "", err
	}
	for _, variable := range read {
		if variable.Name != name || !variable.IsSecret {
			continue
		}
		value, _ := variable.Value.(string)
		return value, nil
	}
	return "", nil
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

// unavailable turns an engine rejection of the connection into the step
// error the user can act on; the cause the user must not see reaches the
// step's line through it. An internal error is a bug in this process, not
// the provider, and stays internal; it is wrapped rather than passed so the
// error analysis does not put the engine's codes on the submit endpoint.
func (i *FlowSSORedirectIssuer) unavailable(err error) error {
	if errors.Is(err, domain.ErrInternal(nil)) {
		return domain.ErrInternal(err)
	}
	return domain.ErrFlowSSOUnavailable(err)
}
