package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
)

// servedDirectory is what the decision directory reads of the project's
// live login config: *ClientDirectory.
type servedDirectory interface {
	API(ctx context.Context, projectID, deploymentID, identifier string) (*ServedAPI, error)
	AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*ServedApplicationClient, error)
}

// DecisionDirectory answers the decision service from the project's live
// login config: the API a decision names and the clients that serve it
// (docs/design/api/agent-authority.md §1, §3).
type DecisionDirectory struct {
	served servedDirectory
	// live is the deployment that serves the project's login config, empty
	// when nothing is deployed. A decision call reaches the server's own
	// API, outside any of the project's origins, so the directory names the
	// deployment itself.
	live func(ctx context.Context, projectID string) (string, error)
}

// NewDecisionDirectory reads APIs and clients through served, as the
// project's newest primary deployment serves them.
func NewDecisionDirectory(pool StatementPool, served servedDirectory) *DecisionDirectory {
	return &DecisionDirectory{served: served, live: func(ctx context.Context, projectID string) (string, error) {
		deployment, err := newestPrimary(ctx, pool.Statements(), projectID)
		if err != nil || deployment == nil {
			return "", err
		}
		return deployment.ID, nil
	}}
}

var (
	_ DecisionAPIResolver         = (*DecisionDirectory)(nil)
	_ DecisionClientAuthenticator = (*DecisionDirectory)(nil)
)

// ResolveDecisionAPI finds the API the live login config serves under
// identifier, with the client ids of the clients its `clients` name and the
// actions of the revision that serves it. An API the login config does not
// serve is [domain.ErrApplicationNotFound].
func (d *DecisionDirectory) ResolveDecisionAPI(ctx context.Context, projectID, identifier string) (*DecisionAPI, error) {
	deploymentID, err := d.live(ctx, projectID)
	if err != nil {
		return nil, applicationReadError(err)
	}
	if deploymentID == "" {
		return nil, domain.ErrApplicationNotFound()
	}
	served, err := d.served.API(ctx, projectID, deploymentID, identifier)
	if err != nil {
		if errors.Is(err, domain.ErrApplicationAPINotFound()) {
			return nil, domain.ErrApplicationNotFound()
		}
		return nil, err
	}
	doc, err := domain.ParseApplicationDocument(served.Application.Document)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the application serving the API")
	}
	clientIDs := make(map[string]string, len(doc.Clients))
	for _, client := range doc.Clients {
		if client.ClientID != nil {
			clientIDs[client.Slug] = *client.ClientID
		}
	}
	clients := make([]string, 0, len(served.API.Clients))
	for _, slug := range served.API.Clients {
		if id, ok := clientIDs[slug]; ok {
			clients = append(clients, id)
		}
	}
	var scopes []string
	if names := served.API.ScopeNames(); len(names) > 0 {
		scopes = names
	}
	return &DecisionAPI{
		Scopes:        scopes,
		ApplicationID: served.Application.ID,
		RevisionID:    served.Application.RevisionID,
		Identifier:    served.API.Identifier,
		Clients:       clients,
		Actions:       served.API.Actions,
	}, nil
}

// AuthenticateDecisionClient checks clientID's secret among the live login
// config's clients.
func (d *DecisionDirectory) AuthenticateDecisionClient(ctx context.Context, projectID, clientID, secret string) error {
	deploymentID, err := d.live(ctx, projectID)
	if err != nil {
		return applicationReadError(err)
	}
	if deploymentID == "" {
		return domain.ErrApplicationClientSecretInvalid()
	}
	_, err = d.served.AuthenticateClient(ctx, projectID, deploymentID, clientID, secret)
	return err
}
