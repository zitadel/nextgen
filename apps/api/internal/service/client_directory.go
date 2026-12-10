package service

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

// applicationClients is what [ClientDirectory] needs of the applications.
type applicationClients interface {
	Client(ctx context.Context, projectID, deploymentID, clientID string) (domain.ApplicationClientDocument, error)
	AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*ServedApplicationClient, error)
	ServedClientOf(ctx context.Context, projectID, deploymentID, clientID string) (*ServedApplicationClient, error)
	ServedAPI(ctx context.Context, projectID, deploymentID, identifier string) (*ServedAPI, error)
	ServedAPIs(ctx context.Context, projectID, deploymentID string) ([]*ServedAPI, error)
}

// clientDocumentReader reads the document a client presents as its ID.
type clientDocumentReader interface {
	Get(ctx context.Context, clientID string) (domain.ApplicationClientDocument, error)
}

// ClientDocumentAdmission decides whether a project's issuer admits clients
// that present a client ID metadata document (ADR 082 §9).
type ClientDocumentAdmission interface {
	AdmitsClientDocuments(ctx context.Context, projectID string) (bool, error)
}

// clientAdmission is the policy a client with a document is held to before
// its document is fetched: [ClientAdmissionPolicy].
type clientAdmission interface {
	Check(ctx context.Context, projectID, deploymentID, clientID string) error
	CheckCurrent(ctx context.Context, projectID, clientID string) error
}

// ThirdPartyAPIs says whether a project's login config serves an API open
// to third-party clients: [applicationService.HasThirdPartyAPI].
type ThirdPartyAPIs interface {
	HasThirdPartyAPI(ctx context.Context, projectID string) (bool, error)
}

// IssuerClientDocuments admits client documents on the platform project's
// issuer, and on a customer project's while its login config serves an API
// with `third_party: true`: declaring one is how a project lets MCP clients
// and other outside clients in (ADR 082 §9,
// docs/design/api/agent-authority.md §1). The zero value admits none
// anywhere.
type IssuerClientDocuments struct {
	// Admitted is the server's oauth.client_documents setting.
	Admitted bool
	// APIs answers for customer projects. Nil, none admits.
	APIs ThirdPartyAPIs
}

// AdmitsClientDocuments implements [ClientDocumentAdmission].
func (p IssuerClientDocuments) AdmitsClientDocuments(ctx context.Context, projectID string) (bool, error) {
	if !p.Admitted {
		return false, nil
	}
	if projectID == domain.PlatformProjectID {
		return true, nil
	}
	if p.APIs == nil {
		return false, nil
	}
	return p.APIs.HasThirdPartyAPI(ctx, projectID)
}

// RequestClient is what the sign-in shows of the client of an authorization
// request.
type RequestClient struct {
	// ApplicationID is the application the client belongs to, empty for a
	// client that presents a metadata document.
	ApplicationID string
	// Name is the client's name, or its application's.
	Name string
	// FirstParty is whether the client is the project's own, which is asked
	// no consent (ADR 082 §3).
	FirstParty bool
	// Public is whether the client holds no secret.
	Public bool
	// DocumentHost is the host that serves the client's metadata document,
	// empty for a client of an application.
	DocumentHost string
	// Digest is the client as the server read it: its name and document.
	// A remembered consent asks again when it changed (ADR 082, amendment
	// of 2026-12-02).
	Digest string
}

// ClientDirectory finds the client of an OAuth request: a client of the
// project's applications, or one that presents a client ID metadata
// document where the project's issuer admits those and its policy admits
// that one. Such a client is public, never first-party, and exists nowhere
// but in its document.
type ClientDirectory struct {
	applications applicationClients
	documents    clientDocumentReader
	admission    ClientDocumentAdmission
	policy       clientAdmission
	// ownOrigin is the server's public origin. No client's document is
	// fetched from it: the server would be asking itself who a client is.
	ownOrigin string
	// cliClientID is the URL of the CLI's document on the platform issuer,
	// which the directory answers from memory with cliClient; empty, it
	// serves no CLI (ServeCLIClient).
	cliClientID string
	cliClient   domain.ApplicationClientDocument
	// approvalClientID is the approval page's client on every project's
	// issuer, which the directory answers from memory with approvalClient;
	// empty, it serves none (ServeApprovalClient).
	approvalClientID string
	approvalClient   domain.ApplicationClientDocument
	// platformFirstParty are the clients the platform project's issuer asks
	// no consent, named by the deployment's configuration (ADR 094 §8).
	platformFirstParty []string
}

// WithPlatformFirstPartyClients names the clients the platform project's
// issuer asks no consent (oauth.first_party_clients, ADR 094 §8). There the
// first_party flag of a client's document decides nothing: an admin of the
// platform project may publish an application, and a first-party client of
// that issuer would carry every scope it asks for, for every customer who
// signs in to it, unasked. Every other issuer keeps the flag.
func (d *ClientDirectory) WithPlatformFirstPartyClients(clientIDs []string) *ClientDirectory {
	d.platformFirstParty = slices.Clone(clientIDs)
	return d
}

// firstParty is doc with IsFirstParty as the project's issuer decides it: on
// the platform project's, by the configuration's list; on any other, as the
// document says. A client with a metadata document is never first-party.
func (d *ClientDirectory) firstParty(projectID, clientID string, doc domain.ApplicationClientDocument) domain.ApplicationClientDocument {
	switch {
	case d.isApprovalClient(clientID):
		doc.IsFirstParty = true
	case domain.IsClientDocumentID(clientID):
		doc.IsFirstParty = false
	case projectID == domain.PlatformProjectID:
		doc.IsFirstParty = slices.Contains(d.platformFirstParty, clientID)
	}
	return doc
}

// NewClientDirectory builds the directory. admission says which issuers
// serve clients by their document at all, and policy which of those clients
// a project admits. ownOrigin is the server's public origin, as a browser
// spells it.
func NewClientDirectory(applications applicationClients, documents clientDocumentReader, admission ClientDocumentAdmission, policy clientAdmission, ownOrigin string) *ClientDirectory {
	return &ClientDirectory{applications: applications, documents: documents, admission: admission, policy: policy, ownOrigin: ownOrigin}
}

// ServeCLIClient makes the directory answer clientID, the URL the platform
// issuer serves the CLI's document at (domain.CLIClientDocumentPath), with
// that document, read from memory and never fetched. It is the one URL on
// the server's own origin that names a client: every other one is still
// refused, and every rule for a document on another host stays as it is.
//
// The CLI is a client of the platform project's issuer, where that issuer
// admits client documents at all (oauth.client_documents), and of no other
// project's. Its host is not held to the hosts of the client_admission
// policy, which say whose documents may be fetched: nothing is.
func (d *ClientDirectory) ServeCLIClient(clientID string) error {
	document, err := domain.ParseClientDocument(clientID, domain.CLIClientDocument(clientID))
	if err != nil {
		return fmt.Errorf("the CLI's client document: %w", err)
	}
	d.cliClientID, d.cliClient = clientID, document
	return nil
}

// isCLIClient reports whether clientID is the CLI's, as ServeCLIClient set
// it: the exact string, so no other spelling of the URL names it.
func (d *ClientDirectory) isCLIClient(clientID string) bool {
	return d.cliClientID != "" && clientID == d.cliClientID
}

// cliClientOf is the CLI on projectID's issuer: the platform's, where it
// admits client documents. Elsewhere its client ID names nobody, as any
// other unknown client ID does.
func (d *ClientDirectory) cliClientOf(ctx context.Context, projectID string) (domain.ApplicationClientDocument, error) {
	if projectID != domain.PlatformProjectID {
		return domain.ApplicationClientDocument{}, domain.ErrApplicationClientNotFound()
	}
	admitted, err := d.admission.AdmitsClientDocuments(ctx, projectID)
	if err != nil {
		return domain.ApplicationClientDocument{}, err
	}
	if !admitted {
		return domain.ApplicationClientDocument{}, domain.ErrApplicationClientNotFound()
	}
	client := d.cliClient
	id := *client.ClientID
	client.ClientID = &id
	client.GrantTypes = slices.Clone(client.GrantTypes)
	client.RedirectURIs = slices.Clone(client.RedirectURIs)
	return client, nil
}

// ServeApprovalClient makes the directory answer clientID on every
// project's issuer with the approval page's client, which returns to
// redirectURI (docs/design/api/agent-authority.md §4). It is answered from
// memory, never fetched and never declared: clientID is a URL on the
// server's own origin, which no project's login config can name as its own.
func (d *ClientDirectory) ServeApprovalClient(clientID, redirectURI string) {
	d.approvalClientID = clientID
	d.approvalClient = domain.ApprovalClientDocument(clientID, redirectURI)
}

// isApprovalClient reports whether clientID is the approval page's, as
// ServeApprovalClient set it: the exact string.
func (d *ClientDirectory) isApprovalClient(clientID string) bool {
	return d.approvalClientID != "" && clientID == d.approvalClientID
}

// approvalClientOf is a copy of the approval page's client, which every
// project's issuer serves.
func (d *ClientDirectory) approvalClientOf() domain.ApplicationClientDocument {
	client := d.approvalClient
	id := *client.ClientID
	client.ClientID = &id
	client.GrantTypes = slices.Clone(client.GrantTypes)
	client.RedirectURIs = slices.Clone(client.RedirectURIs)
	return client
}

// AdmitsClientDocuments reports whether the project's issuer serves clients
// by their document, which its metadata says.
func (d *ClientDirectory) AdmitsClientDocuments(ctx context.Context, projectID string) (bool, error) {
	return d.admission.AdmitsClientDocuments(ctx, projectID)
}

// Client finds the client for the release of deploymentID: the client that
// release serves, or for a client with a document, the one its policy
// admits.
//
// A caller that cannot vouch for a deployment names none, and a client with
// a document is then held to the policy the project serves now.
func (d *ClientDirectory) Client(ctx context.Context, projectID, deploymentID, clientID string) (_ domain.ApplicationClientDocument, err error) {
	if d.isCLIClient(clientID) {
		return d.cliClientOf(ctx, projectID)
	}
	if d.isApprovalClient(clientID) {
		return d.approvalClientOf(), nil
	}
	if !domain.IsClientDocumentID(clientID) {
		doc, err := d.applications.Client(ctx, projectID, deploymentID, clientID)
		if err != nil {
			return domain.ApplicationClientDocument{}, err
		}
		return d.firstParty(projectID, clientID, doc), nil
	}
	ctx, end := startSpan(ctx, "ClientDirectory.Client")
	defer end(&err)

	if deploymentID != "" {
		return d.document(ctx, projectID, deploymentID, clientID)
	}
	if err := d.servesDocument(ctx, projectID, clientID); err != nil {
		return domain.ApplicationClientDocument{}, err
	}
	if err := d.policy.CheckCurrent(ctx, projectID, clientID); err != nil {
		return domain.ApplicationClientDocument{}, err
	}
	return d.documents.Get(ctx, clientID)
}

// AuthenticateClient finds the client when secret is its secret. A client
// with a document has none: it is public, and proves itself with PKCE.
func (d *ClientDirectory) AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*ServedApplicationClient, error) {
	if !d.isCLIClient(clientID) && !d.isApprovalClient(clientID) && !domain.IsClientDocumentID(clientID) {
		served, err := d.applications.AuthenticateClient(ctx, projectID, deploymentID, clientID, secret)
		if err != nil {
			return nil, err
		}
		doc := d.firstParty(projectID, clientID, served.Document)
		if doc.IsFirstParty == served.Document.IsFirstParty {
			return served, nil
		}
		decided := *served
		decided.Document = doc
		return &decided, nil
	}
	return nil, domain.ErrApplicationClientSecretInvalid()
}

// RequestClient finds what the sign-in shows of the client.
func (d *ClientDirectory) RequestClient(ctx context.Context, projectID, deploymentID, clientID string) (_ *RequestClient, err error) {
	ctx, end := startSpan(ctx, "ClientDirectory.RequestClient")
	defer end(&err)

	// The server vouches for the CLI's name: its own host serves the
	// document.
	if d.isCLIClient(clientID) {
		document, err := d.cliClientOf(ctx, projectID)
		if err != nil {
			return nil, err
		}
		digest, err := clientDigest(document.Name, document)
		if err != nil {
			return nil, err
		}
		return &RequestClient{Name: document.Name, Public: true, DocumentHost: clientDocumentHost(clientID), Digest: digest}, nil
	}
	// The server vouches for its own approval page, which asks no consent.
	if d.isApprovalClient(clientID) {
		document := d.approvalClientOf()
		digest, err := clientDigest(document.Name, document)
		if err != nil {
			return nil, err
		}
		return &RequestClient{Name: document.Name, FirstParty: true, Public: true, Digest: digest}, nil
	}
	if domain.IsClientDocumentID(clientID) {
		document, err := d.document(ctx, projectID, deploymentID, clientID)
		if err != nil {
			return nil, err
		}
		host := clientDocumentHost(clientID)
		name := cmp.Or(document.Name, host)
		digest, err := clientDigest(name, document)
		if err != nil {
			return nil, err
		}
		return &RequestClient{Name: name, Public: true, DocumentHost: host, Digest: digest}, nil
	}
	served, err := d.applications.ServedClientOf(ctx, projectID, deploymentID, clientID)
	if err != nil {
		return nil, err
	}
	application, err := domain.ParseApplicationDocument(served.Application.Document)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to parse stored application")
	}
	name := cmp.Or(served.Document.Name, application.Name)
	digest, err := clientDigest(name, served.Document)
	if err != nil {
		return nil, err
	}
	return &RequestClient{
		ApplicationID: served.Application.ID,
		Name:          name,
		FirstParty:    d.firstParty(projectID, clientID, served.Document).IsFirstParty,
		Public:        served.Document.IsPublic(),
		Digest:        digest,
	}, nil
}

// clientDigest is the SHA-256 of the client's name and document, as JSON.
func clientDigest(name string, document domain.ApplicationClientDocument) (string, error) {
	encoded, err := json.Marshal(struct {
		Name     string                           `json:"name"`
		Document domain.ApplicationClientDocument `json:"document"`
	}{name, document})
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to encode the client")
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// document reads the client's document, where the project admits one. The
// policy of deploymentID's release is asked before the document is fetched,
// so a host it does not name is never contacted, and a client it stops
// naming is refused the next time it asks, at either endpoint.
func (d *ClientDirectory) document(ctx context.Context, projectID, deploymentID, clientID string) (domain.ApplicationClientDocument, error) {
	if err := d.servesDocument(ctx, projectID, clientID); err != nil {
		return domain.ApplicationClientDocument{}, err
	}
	if err := d.policy.Check(ctx, projectID, deploymentID, clientID); err != nil {
		return domain.ApplicationClientDocument{}, err
	}
	return d.documents.Get(ctx, clientID)
}

// servesDocument is what the server asks of a client's document before any
// policy: a project that admits none has no such client, and no client's
// document is one the server itself serves.
func (d *ClientDirectory) servesDocument(ctx context.Context, projectID, clientID string) error {
	admitted, err := d.admission.AdmitsClientDocuments(ctx, projectID)
	if err != nil {
		return err
	}
	if !admitted {
		return domain.ErrApplicationClientNotFound()
	}
	if d.servedHere(clientID) {
		return domain.ErrClientDocumentInvalid("a client's document is not served by this server")
	}
	return nil
}

// servedHere reports whether clientID is a URL on the server's own origin,
// however it spells the default port.
func (d *ClientDirectory) servedHere(clientID string) bool {
	target, err := url.Parse(clientID)
	own, ownErr := url.Parse(d.ownOrigin)
	if err != nil || ownErr != nil || d.ownOrigin == "" {
		return false
	}
	port := func(u *url.URL) string {
		if u.Port() != "" {
			return u.Port()
		}
		if u.Scheme == "http" {
			return "80"
		}
		return "443"
	}
	return target.Scheme == own.Scheme && strings.EqualFold(target.Hostname(), own.Hostname()) && port(target) == port(own)
}

// clientDocumentHost is the host, and port when it has one, that serves the
// document of clientID.
func clientDocumentHost(clientID string) string {
	target, err := url.Parse(clientID)
	if err != nil {
		return ""
	}
	return target.Host
}

// API finds the API a request's `resource` names among the applications the
// deployment serves, the live login config when deploymentID is empty.
func (d *ClientDirectory) API(ctx context.Context, projectID, deploymentID, identifier string) (*ServedAPI, error) {
	return d.applications.ServedAPI(ctx, projectID, deploymentID, identifier)
}

// APIs lists the APIs the deployment serves, the live login config's when
// deploymentID is empty.
func (d *ClientDirectory) APIs(ctx context.Context, projectID, deploymentID string) ([]*ServedAPI, error) {
	return d.applications.ServedAPIs(ctx, projectID, deploymentID)
}

// ApplicationOf is the application the client belongs to, empty for a
// client that presents a metadata document, for the CLI and for the
// approval page, which belong to none.
func (d *ClientDirectory) ApplicationOf(ctx context.Context, projectID, deploymentID, clientID string) (string, error) {
	if d.isCLIClient(clientID) || d.isApprovalClient(clientID) || domain.IsClientDocumentID(clientID) {
		return "", nil
	}
	served, err := d.applications.ServedClientOf(ctx, projectID, deploymentID, clientID)
	if err != nil {
		return "", err
	}
	return served.Application.ID, nil
}
