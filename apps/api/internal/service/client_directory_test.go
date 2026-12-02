package service_test

import (
	"context"
	"errors"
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

// Client documents are admitted on the platform project's issuer and on no
// other (ADR 082 §9), and nowhere on a server whose operator turned them
// off.
func TestPlatformClientDocuments(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		admitted  bool
		projectID string
		want      bool
	}{
		{admitted: true, projectID: domain.PlatformProjectID, want: true},
		{admitted: true, projectID: "proj_1"},
		{admitted: true, projectID: ""},
		{admitted: false, projectID: domain.PlatformProjectID},
		{admitted: false, projectID: "proj_1"},
	} {
		got, err := service.PlatformClientDocuments{Admitted: tt.admitted}.AdmitsClientDocuments(t.Context(), tt.projectID)
		require.NoError(t, err)
		assert.Equal(t, tt.want, got, "admitted %v, project %q", tt.admitted, tt.projectID)
	}
}
