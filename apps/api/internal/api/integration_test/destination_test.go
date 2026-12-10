//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// A receiver gets the project's events from the moment its destination was
// created, in order and signed with the secret that only createDestination
// answered, and getDestination says how far delivery got.
func TestDestinationReceivesSignedEvents(t *testing.T) {
	t.Parallel()
	h := harness.EnsureTestServer(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(h.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	pid := api.ProjectID(project.ID)

	// An event from before the destination is never sent.
	_, err = client.AddProjectOrigin(t.Context(), &api.ProjectOrigin{Pattern: "https://before.example.com", Kind: api.ProjectOriginKindPrimary}, api.AddProjectOriginParams{ProjectID: pid})
	require.NoError(t, err)

	var (
		mu       sync.Mutex
		secret   string
		received []struct{ ID, Type string }
		refused  int
	)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		if err := domain.VerifyDestinationSignature(secret, r.Header.Get(domain.DestinationSignatureHeader), body, time.Now(), 5*time.Minute); err != nil {
			refused++
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		var batch struct {
			Events []struct {
				ID        string `json:"id"`
				EventType string `json:"event_type"`
				ProjectID string `json:"project_id"`
			} `json:"events"`
		}
		if err := json.Unmarshal(body, &batch); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for _, ev := range batch.Events {
			assert.Equal(t, project.ID, ev.ProjectID)
			received = append(received, struct{ ID, Type string }{ev.ID, ev.EventType})
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)

	res, err := client.CreateDestination(t.Context(), &api.CreateDestinationRequest{
		Name: "siem", Type: api.DestinationTypeWebhook, URL: receiver.URL + "/zitadel",
	}, api.CreateDestinationParams{ProjectID: pid})
	require.NoError(t, err)
	created, ok := res.(*api.CreateDestinationResponse)
	require.True(t, ok, helpers.MustMarshal(t, res))
	mu.Lock()
	secret = created.SigningSecret.Or("")
	mu.Unlock()
	require.Regexp(t, `^whsec_`, secret, "a webhook answers its signing secret once")
	dstID := created.Destination.ID
	assert.Equal(t, api.DestinationDeliveryStatusDelivering, created.Destination.Delivery.Status)

	_, err = client.AddProjectOrigin(t.Context(), &api.ProjectOrigin{Pattern: "https://after.example.com", Kind: api.ProjectOriginKindPrimary}, api.AddProjectOriginParams{ProjectID: pid})
	require.NoError(t, err)

	// What the job does on every tick, here at once and without holding
	// back fresh events. The receiver is on loopback, which the server's
	// egress client refuses unless allow-listed: the test sends with a
	// plain client.
	delivery := audit.NewDestinationDelivery(harness.DB.Statements(), service.DestinationSecrets(harness.EnsureKeyService(t)), receiver.Client()).WithSettle(0)
	require.NoError(t, delivery.Perform(t.Context()))

	mu.Lock()
	types := make([]string, 0, len(received))
	for _, ev := range received {
		types = append(types, ev.Type)
	}
	assert.Zero(t, refused, "every delivery verifies")
	mu.Unlock()
	assert.Equal(t, []string{"destination.created", "origin.added"}, types, "the events since the destination, in order")

	got, err := client.GetDestination(t.Context(), api.GetDestinationParams{ProjectID: pid, DestinationID: dstID})
	require.NoError(t, err)
	dest, ok := got.(*api.Destination)
	require.True(t, ok, helpers.MustMarshal(t, got))
	assert.Equal(t, api.DestinationDeliveryStatusDelivering, dest.Delivery.Status)
	assert.Equal(t, received[len(received)-1].ID, dest.Delivery.LastEventID.Or(""))
	assert.True(t, dest.Delivery.LastDeliveredAt.Set)
	assert.NotContains(t, helpers.MustMarshal(t, got), secret, "no read returns the secret")

	// Delivered once: another tick sends nothing new.
	require.NoError(t, delivery.Perform(t.Context()))
	mu.Lock()
	assert.Len(t, received, 2)
	mu.Unlock()

	// The name is unique in the project.
	dup, err := client.CreateDestination(t.Context(), &api.CreateDestinationRequest{
		Name: "siem", Type: api.DestinationTypeOtlp, URL: "https://collector.example.com/v1/logs",
	}, api.CreateDestinationParams{ProjectID: pid})
	require.NoError(t, err)
	assert.Contains(t, helpers.MustMarshal(t, dup), "dst.already_exists")

	// Neither a plain-http URL nor anything but webhook and otlp is taken.
	bad, err := client.CreateDestination(t.Context(), &api.CreateDestinationRequest{
		Name: "plain", Type: api.DestinationTypeWebhook, URL: "http://siem.example.com/hook",
	}, api.CreateDestinationParams{ProjectID: pid})
	require.NoError(t, err)
	assert.Contains(t, helpers.MustMarshal(t, bad), "dst.invalid")

	list, err := client.ListDestinations(t.Context(), api.ListDestinationsParams{ProjectID: pid})
	require.NoError(t, err)
	listed, ok := list.(*api.ListDestinationsResponse)
	require.True(t, ok, helpers.MustMarshal(t, list))
	require.Len(t, listed.Destinations, 1)
	assert.Equal(t, dstID, listed.Destinations[0].ID)

	del, err := client.DeleteDestination(t.Context(), api.DeleteDestinationParams{ProjectID: pid, DestinationID: dstID})
	require.NoError(t, err)
	require.IsType(t, &api.DeleteDestinationNoContent{}, del, helpers.MustMarshal(t, del))
	gone, err := client.GetDestination(t.Context(), api.GetDestinationParams{ProjectID: pid, DestinationID: dstID})
	require.NoError(t, err)
	assert.Contains(t, helpers.MustMarshal(t, gone), "dst.not_found")
}
