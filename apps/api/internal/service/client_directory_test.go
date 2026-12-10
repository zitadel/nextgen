package service_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

const directoryDocumentID = "https://client.example.test/oauth/client-metadata.json"

// failingAdmission is a [service.ClientDocumentAdmission] that cannot decide.
type failingAdmission struct{ err error }

func (f failingAdmission) AdmitsClientDocuments(context.Context, string) (bool, error) {
	return false, f.err
}

// clientPolicy is the directory's admission policy as a function: what the
// policy of a deployment's release says of a client's document.
type clientPolicy func(projectID, deploymentID, clientID string) error

func (p clientPolicy) Check(_ context.Context, projectID, deploymentID, clientID string) error {
	return p(projectID, deploymentID, clientID)
}

// currentDeploymentPolicy is the deployment a clientPolicy is asked with
// when its caller named none: the one the project serves now.
const currentDeploymentPolicy = "(the current deployment)"

func (p clientPolicy) CheckCurrent(_ context.Context, projectID, clientID string) error {
	return p(projectID, currentDeploymentPolicy, clientID)
}

// admitsEveryClient is the policy of a project that published none.
func admitsEveryClient(string, string, string) error { return nil }

// A client that presents a document exists only where the project's issuer
// admits documents and its policy admits that one. Where the issuer admits
// none its client ID names nobody, as any other unknown client ID does.
func TestClientDirectory_ClientWithADocument(t *testing.T) {
	t.Parallel()
	document := domain.ApplicationClientDocument{Name: "Example Code", Type: "public", GrantTypes: []string{"authorization_code"}}
	boom := domain.ErrInternal(errors.New("boom"))
	tests := []struct {
		name      string
		clientID  string
		admission service.ClientDocumentAdmission
		policy    clientPolicy
		documents clientDocuments
		want      domain.ApplicationClientDocument
		wantErr   error
	}{
		{name: "admitted", admission: admitsClientDocuments(true), documents: clientDocuments{directoryDocumentID: document}, want: document},
		{name: "not admitted", admission: admitsClientDocuments(false), documents: clientDocuments{directoryDocumentID: document}, wantErr: domain.ErrApplicationClientNotFound()},
		{name: "the admission cannot decide", admission: failingAdmission{err: boom}, documents: clientDocuments{directoryDocumentID: document}, wantErr: domain.ErrInternal(nil)},
		{name: "no document there", admission: admitsClientDocuments(true), documents: clientDocuments{}, wantErr: domain.ErrClientDocumentInvalid("")},
		{
			name: "its host does not answer", admission: admitsClientDocuments(true),
			documents: clientDocuments{directoryDocumentID: domain.ErrClientDocumentUnavailable("the document's host did not answer in time")},
			wantErr:   domain.ErrClientDocumentUnavailable(""),
		},
		{
			// The policy is asked with the release the request resolved, and
			// before anyone reads the document, which is there to be read.
			name: "its host is one the project's policy does not name", admission: admitsClientDocuments(true),
			policy: func(projectID, deploymentID, clientID string) error {
				if projectID != "proj_1" || deploymentID != "dep_1" || clientID != directoryDocumentID {
					return boom
				}
				return domain.ErrClientDocumentNotAdmitted()
			},
			documents: clientDocuments{directoryDocumentID: boom},
			wantErr:   domain.ErrClientDocumentNotAdmitted(),
		},
		{
			name: "the policy cannot be read", admission: admitsClientDocuments(true),
			policy:    func(string, string, string) error { return boom },
			documents: clientDocuments{directoryDocumentID: document},
			wantErr:   domain.ErrInternal(nil),
		},
		{
			// The server does not ask itself who a client is.
			name: "a document on the server's own origin", clientID: "https://zitadel.example.test/oauth/client-metadata.json",
			admission: admitsClientDocuments(true),
			documents: clientDocuments{"https://zitadel.example.test/oauth/client-metadata.json": document},
			wantErr:   domain.ErrClientDocumentInvalid(""),
		},
		{
			name: "the server's own origin with its port spelled out", clientID: "https://zitadel.example.test:443/oauth/client-metadata.json",
			admission: admitsClientDocuments(true),
			documents: clientDocuments{"https://zitadel.example.test:443/oauth/client-metadata.json": document},
			wantErr:   domain.ErrClientDocumentInvalid(""),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// No application is asked: none has a client ID that is a URL.
			applications := servicemocks.NewMockApplicationService(gomock.NewController(t))
			policy := tt.policy
			if policy == nil {
				policy = admitsEveryClient
			}
			directory := service.NewClientDirectory(applications, tt.documents, tt.admission, policy, "https://zitadel.example.test")
			clientID := directoryDocumentID
			if tt.clientID != "" {
				clientID = tt.clientID
			}

			got, err := directory.Client(t.Context(), "proj_1", "dep_1", clientID)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				_, err = directory.RequestClient(t.Context(), "proj_1", "dep_1", clientID)
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)

			shown, err := directory.RequestClient(t.Context(), "proj_1", "dep_1", clientID)
			require.NoError(t, err)
			assert.Len(t, shown.Digest, 64, "the client as read, which a remembered consent compares")
			shown.Digest = ""
			assert.Equal(t, &service.RequestClient{Name: "Example Code", Public: true, DocumentHost: "client.example.test"}, shown)

			// It holds no secret, so none authenticates it.
			_, err = directory.AuthenticateClient(t.Context(), "proj_1", "dep_1", clientID, "a-secret")
			assert.ErrorIs(t, err, domain.ErrApplicationClientSecretInvalid())
		})
	}
}

// A caller that names no deployment does not choose the policy: the client
// is held to the one the project serves now, which the sign-in never asks
// for, because an authorization request names its deployment.
func TestClientDirectory_NoDeploymentNamedAsksTheCurrentPolicy(t *testing.T) {
	t.Parallel()
	document := domain.ApplicationClientDocument{Name: "Example Code", Type: "public", GrantTypes: []string{"authorization_code"}}
	var asked []string
	policy := clientPolicy(func(_, deploymentID, _ string) error {
		asked = append(asked, deploymentID)
		if deploymentID == currentDeploymentPolicy {
			return domain.ErrClientDocumentNotAdmitted()
		}
		return nil
	})
	applications := servicemocks.NewMockApplicationService(gomock.NewController(t))
	// The document is there to be read, and nobody reads it for a client the
	// current policy refuses.
	documents := clientDocuments{directoryDocumentID: domain.ErrInternal(errors.New("boom"))}
	directory := service.NewClientDirectory(applications, documents, admitsClientDocuments(true), policy, "https://zitadel.example.test")

	_, err := directory.Client(t.Context(), "proj_1", "", directoryDocumentID)
	require.ErrorIs(t, err, domain.ErrClientDocumentNotAdmitted())
	assert.Equal(t, []string{currentDeploymentPolicy}, asked)

	// A project whose issuer admits no document has no such client, and its
	// policy is not asked at all.
	asked = nil
	closed := service.NewClientDirectory(applications, documents, admitsClientDocuments(false), policy, "https://zitadel.example.test")
	_, err = closed.Client(t.Context(), "proj_1", "", directoryDocumentID)
	require.ErrorIs(t, err, domain.ErrApplicationClientNotFound())
	assert.Empty(t, asked)

	// The current policy admits it: the document is read.
	admitted := service.NewClientDirectory(applications, clientDocuments{directoryDocumentID: document}, admitsClientDocuments(true), clientPolicy(admitsEveryClient), "https://zitadel.example.test")
	got, err := admitted.Client(t.Context(), "proj_1", "", directoryDocumentID)
	require.NoError(t, err)
	assert.Equal(t, document, got)
}

// Every other client is an application's, and the directory adds nothing to
// what the applications say of it.
func TestClientDirectory_ClientOfAnApplication(t *testing.T) {
	t.Parallel()
	applications := servicemocks.NewMockApplicationService(gomock.NewController(t))
	directory := service.NewClientDirectory(applications, clientDocuments{}, admitsClientDocuments(true), clientPolicy(admitsEveryClient), "https://zitadel.example.test")
	document := domain.ApplicationClientDocument{Type: "confidential", IsFirstParty: true}
	served := &service.ServedApplicationClient{
		Application: &domain.Application{Document: []byte(`{"slug":"reports","name":"Acme Reports","clients":[]}`)},
		Document:    document,
	}
	applications.EXPECT().Client(gomock.Any(), "proj_1", "dep_1", "client_1").Return(document, nil)
	applications.EXPECT().AuthenticateClient(gomock.Any(), "proj_1", "dep_1", "client_1", "s3cret").Return(served, nil)
	applications.EXPECT().ServedClientOf(gomock.Any(), "proj_1", "dep_1", "client_1").Return(served, nil)

	got, err := directory.Client(t.Context(), "proj_1", "dep_1", "client_1")
	require.NoError(t, err)
	assert.Equal(t, document, got)
	authenticated, err := directory.AuthenticateClient(t.Context(), "proj_1", "dep_1", "client_1", "s3cret")
	require.NoError(t, err)
	assert.Same(t, served, authenticated)
	shown, err := directory.RequestClient(t.Context(), "proj_1", "dep_1", "client_1")
	require.NoError(t, err)
	digest := shown.Digest
	assert.Len(t, digest, 64, "the client as read, which a remembered consent compares")
	shown.Digest = ""
	assert.Equal(t, &service.RequestClient{Name: "Acme Reports", FirstParty: true}, shown)

	// A client whose document changed is another client to the person who
	// consented to it: its digest changes with the document.
	changed := *served
	changed.Document.RedirectURIs = append(changed.Document.RedirectURIs, "https://elsewhere.example.test/callback")
	applications.EXPECT().ServedClientOf(gomock.Any(), "proj_1", "dep_1", "client_1").Return(&changed, nil)
	again, err := directory.RequestClient(t.Context(), "proj_1", "dep_1", "client_1")
	require.NoError(t, err)
	assert.NotEqual(t, digest, again.Digest)
}

type thirdPartyAPIs map[string]bool

func (a thirdPartyAPIs) HasThirdPartyAPI(_ context.Context, projectID string) (bool, error) {
	return a[projectID], nil
}

// Client documents are admitted on the platform project's issuer, and on a
// customer project's while it serves an API open to third parties (ADR 082
// §9, agent-authority.md §1), and nowhere on a server whose operator turned
// them off.
func TestIssuerClientDocuments(t *testing.T) {
	t.Parallel()
	apis := thirdPartyAPIs{"proj_open": true}
	for _, tt := range []struct {
		admitted  bool
		projectID string
		want      bool
	}{
		{admitted: true, projectID: domain.PlatformProjectID, want: true},
		{admitted: true, projectID: "proj_open", want: true},
		{admitted: true, projectID: "proj_1"},
		{admitted: true, projectID: ""},
		{admitted: false, projectID: domain.PlatformProjectID},
		{admitted: false, projectID: "proj_open"},
	} {
		got, err := service.IssuerClientDocuments{Admitted: tt.admitted, APIs: apis}.AdmitsClientDocuments(t.Context(), tt.projectID)
		require.NoError(t, err)
		assert.Equal(t, tt.want, got, "admitted %v, project %q", tt.admitted, tt.projectID)
	}
	got, err := service.IssuerClientDocuments{Admitted: true}.AdmitsClientDocuments(t.Context(), "proj_open")
	require.NoError(t, err)
	assert.False(t, got, "no API reader admits no customer project")
}

// The CLI signs in to the platform issuer as the client whose document that
// issuer serves (ADR 095 §5). The directory answers its one URL from memory,
// on plain http as on https, without fetching it or asking the hosts of the
// policy: the document and the policy here would refuse it if asked.
func TestClientDirectory_TheCLI(t *testing.T) {
	t.Parallel()
	boom := domain.ErrInternal(errors.New("boom"))
	for _, cliClientID := range []string{
		"https://zitadel.example.test/oauth/cli-client.json",
		"http://localhost:8080/oauth/cli-client.json",
	} {
		t.Run(cliClientID, func(t *testing.T) {
			t.Parallel()
			applications := servicemocks.NewMockApplicationService(gomock.NewController(t))
			refusesEverything := clientPolicy(func(string, string, string) error { return boom })
			directory := service.NewClientDirectory(applications, clientDocuments{cliClientID: boom},
				admitsClientDocuments(true), refusesEverything, "https://zitadel.example.test")
			require.NoError(t, directory.ServeCLIClient(cliClientID))

			for _, deploymentID := range []string{"dep_1", ""} {
				got, err := directory.Client(t.Context(), domain.PlatformProjectID, deploymentID, cliClientID)
				require.NoError(t, err)
				assert.Equal(t, cliClientID, *got.ClientID)
				assert.Equal(t, domain.CLIClientName, got.Name)
				assert.True(t, got.IsPublic(), "it holds no secret")
				assert.False(t, got.IsFirstParty, "the person is asked to consent")
				assert.Equal(t, []string{"authorization_code", "refresh_token"}, got.GrantTypes)
				assert.Equal(t, []string{"http://127.0.0.1/callback"}, got.RedirectURIs)
			}

			// A caller that changes what it was given changes no later answer.
			got, err := directory.Client(t.Context(), domain.PlatformProjectID, "", cliClientID)
			require.NoError(t, err)
			got.RedirectURIs[0], *got.ClientID = "https://attacker.example.test/callback", "changed"
			again, err := directory.Client(t.Context(), domain.PlatformProjectID, "", cliClientID)
			require.NoError(t, err)
			assert.Equal(t, []string{"http://127.0.0.1/callback"}, again.RedirectURIs)
			assert.Equal(t, cliClientID, *again.ClientID)

			// The consent step names the server as who vouches for it.
			shown, err := directory.RequestClient(t.Context(), domain.PlatformProjectID, "dep_1", cliClientID)
			require.NoError(t, err)
			// It has a digest, as every client the step shows does: an answer
			// is remembered for the client the step showed.
			assert.Len(t, shown.Digest, 64)
			shown.Digest = ""
			assert.Equal(t, &service.RequestClient{Name: domain.CLIClientName, Public: true, DocumentHost: clientHost(t, cliClientID)}, shown)

			_, err = directory.AuthenticateClient(t.Context(), domain.PlatformProjectID, "dep_1", cliClientID, "a-secret")
			assert.ErrorIs(t, err, domain.ErrApplicationClientSecretInvalid())
		})
	}
}

// The CLI is a client of the platform project's issuer alone, and only while
// that issuer admits client documents. Every other URL on the server's own
// origin still names no client.
func TestClientDirectory_TheCLIIsThePlatformsAlone(t *testing.T) {
	t.Parallel()
	const cliClientID = "https://zitadel.example.test/oauth/cli-client.json"
	applications := servicemocks.NewMockApplicationService(gomock.NewController(t))
	directory := func(t *testing.T, admitted bool) *service.ClientDirectory {
		t.Helper()
		d := service.NewClientDirectory(applications, clientDocuments{}, admitsClientDocuments(admitted), clientPolicy(admitsEveryClient), "https://zitadel.example.test")
		require.NoError(t, d.ServeCLIClient(cliClientID))
		return d
	}

	// A customer project's issuer, even one that admits client documents.
	_, err := directory(t, true).Client(t.Context(), "proj_1", "dep_1", cliClientID)
	require.ErrorIs(t, err, domain.ErrApplicationClientNotFound())
	_, err = directory(t, true).RequestClient(t.Context(), "proj_1", "dep_1", cliClientID)
	require.ErrorIs(t, err, domain.ErrApplicationClientNotFound())

	// The platform's issuer with oauth.client_documents off.
	_, err = directory(t, false).Client(t.Context(), domain.PlatformProjectID, "dep_1", cliClientID)
	require.ErrorIs(t, err, domain.ErrApplicationClientNotFound())

	// The admission cannot decide.
	failing := service.NewClientDirectory(applications, clientDocuments{}, failingAdmission{err: domain.ErrInternal(errors.New("boom"))},
		clientPolicy(admitsEveryClient), "https://zitadel.example.test")
	require.NoError(t, failing.ServeCLIClient(cliClientID))
	_, err = failing.Client(t.Context(), domain.PlatformProjectID, "dep_1", cliClientID)
	require.ErrorIs(t, err, domain.ErrInternal(nil))

	// Another path, or the same URL spelled with its port, is no CLI.
	for _, other := range []string{
		"https://zitadel.example.test/oauth/client-metadata.json",
		"https://zitadel.example.test:443/oauth/cli-client.json",
	} {
		_, err := directory(t, true).Client(t.Context(), domain.PlatformProjectID, "dep_1", other)
		require.ErrorIs(t, err, domain.ErrClientDocumentInvalid(""), other)
	}

	// A directory never told of the CLI serves none.
	none := service.NewClientDirectory(applications, clientDocuments{}, admitsClientDocuments(true), clientPolicy(admitsEveryClient), "https://zitadel.example.test")
	_, err = none.Client(t.Context(), domain.PlatformProjectID, "dep_1", cliClientID)
	require.ErrorIs(t, err, domain.ErrClientDocumentInvalid(""))
}

func clientHost(t *testing.T, clientID string) string {
	t.Helper()
	u, err := url.Parse(clientID)
	require.NoError(t, err)
	return u.Host
}

// TestClientDirectory_PlatformFirstPartyClients holds ADR 094 §8, escalation
// path 9: on the platform project's issuer the deployment's configuration
// names the clients that skip consent, so an admin of the platform project
// who publishes an application marked first_party gets no client that
// carries every customer's scopes unasked. Every other issuer keeps the
// document's flag, its project's admins being the ones to decide it.
func TestClientDirectory_PlatformFirstPartyClients(t *testing.T) {
	t.Parallel()
	const configured, published = "console", "published_by_an_admin"
	marked := domain.ApplicationClientDocument{Name: "App", Type: "public", GrantTypes: []string{"authorization_code"}, IsFirstParty: true}
	unmarked := marked
	unmarked.IsFirstParty = false
	served := func(doc domain.ApplicationClientDocument) *service.ServedApplicationClient {
		return &service.ServedApplicationClient{
			Application: &domain.Application{Document: []byte(`{"name":"App"}`)},
			Document:    doc,
		}
	}

	tests := []struct {
		name      string
		projectID string
		clientID  string
		document  domain.ApplicationClientDocument
		want      bool
	}{
		{name: "the platform issuer: a configured client skips consent", projectID: domain.PlatformProjectID, clientID: configured, document: unmarked, want: true},
		{name: "the platform issuer: a document's flag decides nothing", projectID: domain.PlatformProjectID, clientID: published, document: marked, want: false},
		{name: "another issuer: the document's flag decides", projectID: "proj_customer", clientID: published, document: marked, want: true},
		{name: "another issuer: the configuration decides nothing", projectID: "proj_customer", clientID: configured, document: unmarked, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			applications := servicemocks.NewMockApplicationService(gomock.NewController(t))
			applications.EXPECT().ServedClientOf(gomock.Any(), tt.projectID, "dep_1", tt.clientID).Return(served(tt.document), nil)
			applications.EXPECT().Client(gomock.Any(), tt.projectID, "dep_1", tt.clientID).Return(tt.document, nil)
			applications.EXPECT().AuthenticateClient(gomock.Any(), tt.projectID, "dep_1", tt.clientID, "secret").Return(served(tt.document), nil)
			directory := service.NewClientDirectory(applications, clientDocuments{}, admitsClientDocuments(true), clientPolicy(admitsEveryClient), "https://zitadel.example.test").
				WithPlatformFirstPartyClients([]string{configured})

			requestClient, err := directory.RequestClient(t.Context(), tt.projectID, "dep_1", tt.clientID)
			require.NoError(t, err)
			assert.Equal(t, tt.want, requestClient.FirstParty, "consent")

			doc, err := directory.Client(t.Context(), tt.projectID, "dep_1", tt.clientID)
			require.NoError(t, err)
			assert.Equal(t, tt.want, doc.IsFirstParty, "the authorization endpoint's client")

			authenticated, err := directory.AuthenticateClient(t.Context(), tt.projectID, "dep_1", tt.clientID, "secret")
			require.NoError(t, err)
			assert.Equal(t, tt.want, authenticated.Document.IsFirstParty, "the token endpoint's client")
		})
	}

	t.Run("without the setting no client of the platform issuer skips consent", func(t *testing.T) {
		t.Parallel()
		applications := servicemocks.NewMockApplicationService(gomock.NewController(t))
		applications.EXPECT().ServedClientOf(gomock.Any(), domain.PlatformProjectID, "dep_1", configured).Return(served(marked), nil)
		directory := service.NewClientDirectory(applications, clientDocuments{}, admitsClientDocuments(true), clientPolicy(admitsEveryClient), "https://zitadel.example.test")
		requestClient, err := directory.RequestClient(t.Context(), domain.PlatformProjectID, "dep_1", configured)
		require.NoError(t, err)
		assert.False(t, requestClient.FirstParty)
	})
}

// The approval page signs approvers in to any project's issuer as one
// client the server answers from memory: public, first-party, without a
// refresh token, returning only to the page. Nothing is fetched or asked of
// the project's applications, and no secret authenticates it.
func TestClientDirectory_TheApprovalPage(t *testing.T) {
	t.Parallel()
	const (
		approvalClientID = "https://zitadel.example.test/console/approvals/client.json"
		callback         = "https://zitadel.example.test/console/approvals/callback"
	)
	boom := domain.ErrInternal(errors.New("boom"))
	applications := servicemocks.NewMockApplicationService(gomock.NewController(t))
	refusesEverything := clientPolicy(func(string, string, string) error { return boom })
	directory := service.NewClientDirectory(applications, clientDocuments{approvalClientID: boom},
		admitsClientDocuments(false), refusesEverything, "https://zitadel.example.test")
	directory.ServeApprovalClient(approvalClientID, callback)

	for _, projectID := range []string{"proj_1", domain.PlatformProjectID} {
		for _, deploymentID := range []string{"dep_1", ""} {
			got, err := directory.Client(t.Context(), projectID, deploymentID, approvalClientID)
			require.NoError(t, err)
			assert.Equal(t, approvalClientID, *got.ClientID)
			assert.Equal(t, domain.ApprovalClientName, got.Name)
			assert.True(t, got.IsPublic(), "it holds no secret")
			assert.True(t, got.IsFirstParty, "the person signs in to answer and is asked no consent")
			assert.Equal(t, []string{"authorization_code"}, got.GrantTypes, "no refresh: every approval is a sign-in of its own")
			assert.Equal(t, []string{callback}, got.RedirectURIs)
		}
	}

	// A caller that changes what it was given changes no later answer.
	got, err := directory.Client(t.Context(), "proj_1", "", approvalClientID)
	require.NoError(t, err)
	got.RedirectURIs[0], *got.ClientID = "https://attacker.example.test/callback", "changed"
	again, err := directory.Client(t.Context(), "proj_1", "", approvalClientID)
	require.NoError(t, err)
	assert.Equal(t, []string{callback}, again.RedirectURIs)
	assert.Equal(t, approvalClientID, *again.ClientID)

	shown, err := directory.RequestClient(t.Context(), "proj_1", "dep_1", approvalClientID)
	require.NoError(t, err)
	assert.Len(t, shown.Digest, 64)
	shown.Digest = ""
	assert.Equal(t, &service.RequestClient{Name: domain.ApprovalClientName, FirstParty: true, Public: true}, shown)

	application, err := directory.ApplicationOf(t.Context(), "proj_1", "dep_1", approvalClientID)
	require.NoError(t, err)
	assert.Empty(t, application, "it belongs to no application of the project")

	_, err = directory.AuthenticateClient(t.Context(), "proj_1", "dep_1", approvalClientID, "a-secret")
	assert.ErrorIs(t, err, domain.ErrApplicationClientSecretInvalid())

	// Without ServeApprovalClient the URL is one more on the server's own
	// origin, which names no client.
	plain := service.NewClientDirectory(applications, clientDocuments{}, admitsClientDocuments(true), clientPolicy(admitsEveryClient), "https://zitadel.example.test")
	_, err = plain.Client(t.Context(), "proj_1", "dep_1", approvalClientID)
	require.ErrorIs(t, err, domain.ErrClientDocumentInvalid(""))
}
