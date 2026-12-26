package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"

	"github.com/zitadel/nextgen/internal/api"
	oasapi "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
)

// A path nothing serves, through the server's own chain, at the root and
// under the API's prefix: a browser gets the error page and a program the
// envelope, and with request_id_header set both quote the ID the proxy in
// front gave the request, as on the hosted cloud (ADR 076). Neither says it
// is deprecated: no operation moved from there (ADR 077).
func TestBuildHTTPMuxAnswersAPathNothingServes(t *testing.T) {
	apiServers, err := api.NewServers(oasapi.UnimplementedHandler{}, api.NewSecurityHandler(nil),
		apiServerOptions(muxTracerProvider, noop.NewMeterProvider(), consoleLink("/console"), 0)...)
	require.NoError(t, err)
	mux, err := buildHTTPMux(ServerConfig{RequestIDHeader: "x-vercel-id"}, idgen.NewULID(), apiServers, idpCallbackEcho(), nil, nil, nil, nil, nil)
	require.NoError(t, err)

	const vercelRequestID = "2vxlh-1792820352212-3ce3eb4ad630"
	const requestID = "req_" + vercelRequestID
	// With oauth.enabled off, the OAuth server's paths are such paths too.
	for _, path := range []string{"/no-such-page", "/api/v1/no-such-page", "/api/v1", "/oauth/proj_123/token", "/.well-known/oauth-authorization-server/oauth/proj_123"} {
		send := func(accept string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodGet, path, nil)
			r.Header.Set("Accept", accept)
			r.Header.Set("X-Vercel-Id", "sfo1::fra1::"+vercelRequestID)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			return rec
		}

		page := send("text/html,application/xhtml+xml,*/*;q=0.8")
		assert.Equal(t, http.StatusNotFound, page.Code, path)
		assert.Equal(t, requestID, page.Header().Get("X-Request-Id"), path)
		assert.Contains(t, page.Body.String(), "Request ID <code>"+requestID+"</code>", path)
		assert.Contains(t, page.Body.String(), `<a class="error-action" href="/console/">Open the console</a>`, path)
		assert.Empty(t, page.Header().Get("Deprecation"), path)

		envelope := send("*/*")
		assert.Equal(t, http.StatusNotFound, envelope.Code, path)
		assert.Equal(t, requestID, envelope.Header().Get("X-Request-Id"), path)
		assert.JSONEq(t, `{"code":"req.not_found","message":"No API operation matches this path."}`, envelope.Body.String(), path)
		assert.Empty(t, envelope.Header().Get("Deprecation"), path)
	}
}

func TestBuildHTTPMuxReadsNoMoreThanTheLargestRequest(t *testing.T) {
	apiServers, err := api.NewServers(oasapi.UnimplementedHandler{}, api.NewSecurityHandler(nil),
		apiServerOptions(muxTracerProvider, noop.NewMeterProvider(), consoleLink("/console"), 0)...)
	require.NoError(t, err)
	mux, err := buildHTTPMux(ServerConfig{}, idgen.NewULID(), apiServers, idpCallbackEcho(), nil, nil, nil, nil, nil)
	require.NoError(t, err)

	createProject := func(length int) *httptest.ResponseRecorder {
		body := `{"name":"` + strings.Repeat("a", length-len(`{"name":""}`)) + `"}`
		r := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec
	}

	assert.NotEqual(t, http.StatusRequestEntityTooLarge, createProject(maxRequestBody).Code)
	refused := createProject(maxRequestBody + 1)
	assert.Equal(t, http.StatusRequestEntityTooLarge, refused.Code)
	assert.JSONEq(t, `{"code":"req.too_large","message":"The body of the request is too large. It can have at most 4194304 bytes."}`, refused.Body.String())
}
