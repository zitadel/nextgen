//go:build postgres_integration || spanner_integration || sqlite_integration

package helpers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/service"
)

// ClientDocumentHost is a host on which tests publish client ID metadata
// documents, as a client's vendor does: over TLS, each at its own URL.
type ClientDocumentHost struct {
	server    *httptest.Server
	mutex     sync.Mutex
	documents map[string][]byte
	// fetches counts the requests for each path, served or not.
	fetches map[string]int
}

// Publish serves document at path and returns its URL, the client ID of the
// client it describes. The document's own client_id is set to that URL.
func (c *ClientDocumentHost) Publish(t testing.TB, path string, document map[string]any) string {
	t.Helper()
	clientID := c.server.URL + path
	document["client_id"] = clientID
	body, err := json.Marshal(document)
	require.NoError(t, err)
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.documents[path] = body
	t.Cleanup(func() { c.Withdraw(path) })
	return clientID
}

// Withdraw stops serving the document at path.
func (c *ClientDocumentHost) Withdraw(path string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	delete(c.documents, path)
}

// Host is the host and port that serve the documents.
func (c *ClientDocumentHost) Host() string {
	return c.server.Listener.Addr().String()
}

// Fetches is how often the document at path was asked for.
func (c *ClientDocumentHost) Fetches(path string) int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.fetches[path]
}

func (c *ClientDocumentHost) serve(w http.ResponseWriter, r *http.Request) {
	c.mutex.Lock()
	body, ok := c.documents[r.URL.Path]
	c.fetches[r.URL.Path]++
	c.mutex.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// EnsureClientDocumentHost is the one host of client documents the server
// under test can read: its certificate is the only one the server's
// document reader trusts.
func (h *Harness) EnsureClientDocumentHost(t testing.TB) *ClientDocumentHost {
	t.Helper()
	h.clientDocumentHost.mutex.Lock()
	defer h.clientDocumentHost.mutex.Unlock()

	if h.clientDocumentHost.value == nil {
		host := &ClientDocumentHost{documents: map[string][]byte{}, fetches: map[string]int{}}
		host.server = httptest.NewTLSServer(http.HandlerFunc(host.serve))
		h.clientDocumentHost.value = host
	}
	return h.clientDocumentHost.value
}

// AdmitClientDocuments lets the project's issuer serve clients by their
// document for the rest of the test. The server admits them on the platform
// project's issuer alone (ADR 082 §9), whose sign-in a test cannot run
// beside the others'; everything past that decision is the server's own.
func (h *Harness) AdmitClientDocuments(t testing.TB, projectID string) {
	t.Helper()
	h.clientDocumentProjects.Store(projectID, true)
	t.Cleanup(func() { h.clientDocumentProjects.Delete(projectID) })
}

// RefuseClientDocuments takes back what AdmitClientDocuments let the
// project's issuer serve, as a changed policy would.
func (h *Harness) RefuseClientDocuments(t testing.TB, projectID string) {
	t.Helper()
	h.clientDocumentProjects.Delete(projectID)
}

// admittedClientDocuments is the server's admission, plus the projects a
// test opted in.
type admittedClientDocuments struct {
	projects *sync.Map
}

func (a admittedClientDocuments) AdmitsClientDocuments(ctx context.Context, projectID string) (bool, error) {
	if _, ok := a.projects.Load(projectID); ok {
		return true, nil
	}
	return service.PlatformClientDocuments{Admitted: true}.AdmitsClientDocuments(ctx, projectID)
}

// EnsureClientDirectory builds the directory of OAuth clients the way
// cmd/server does, reading client documents from EnsureClientDocumentHost
// without following a redirect, and holding each to the client admission
// policy its deployment's release pins. Nothing is cached, so a test sees
// every change of a document at once.
func (h *Harness) EnsureClientDirectory(t testing.TB) *service.ClientDirectory {
	t.Helper()
	host := h.EnsureClientDocumentHost(t)
	policies := h.EnsurePolicyService(t)
	resolver := h.EnsureRuntimeResolver(t)
	h.clientDirectory.mutex.Lock()
	defer h.clientDirectory.mutex.Unlock()

	if h.clientDirectory.value == nil {
		client := host.server.Client()
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		documents := service.NewClientDocuments(client, cache.Disabled[string, service.CachedClientDocument]{})
		engine, err := policy.New()
		require.NoError(t, err)
		admission, err := service.NewClientAdmissionPolicy(engine, policies, resolver)
		require.NoError(t, err)
		h.clientDirectory.value = service.NewClientDirectory(h.EnsureApplicationService(t), documents,
			admittedClientDocuments{projects: &h.clientDocumentProjects}, admission, ConsoleOrigin)
	}
	return h.clientDirectory.value
}
