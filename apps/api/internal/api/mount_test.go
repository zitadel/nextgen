package api

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/instrumentation/zotel"
)

// probeHandler answers the probes and no other operation, so a response
// tells how far a request got: 200 from a probe, 401 from an operation that
// needs the credential the request does not send, the envelope's 404 and 405
// from the router.
type probeHandler struct{ api.UnimplementedHandler }

func (probeHandler) GetLive(context.Context) (api.GetLiveRes, error) {
	return &api.GetLiveOK{Data: strings.NewReader("ok")}, nil
}

func (probeHandler) GetReady(context.Context) (api.GetReadyRes, error) {
	return &api.GetReadyOK{Data: strings.NewReader("ok")}, nil
}

type mountedAPI struct {
	mux     *http.ServeMux
	spans   *tracetest.InMemoryExporter
	metrics *sdkmetric.ManualReader
}

func newMountedAPI(t *testing.T) mountedAPI {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	metrics := sdkmetric.NewManualReader()
	servers, err := NewServers(probeHandler{}, NewSecurityHandler(nil),
		api.WithErrorHandler(OgenErrorHandler(0)),
		api.WithNotFound(OgenNotFound(nil)),
		api.WithMethodNotAllowed(OgenMethodNotAllowed),
		api.WithTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))),
		api.WithMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(metrics), sdkmetric.WithView(zotel.MeterViews()...))),
	)
	require.NoError(t, err)
	mux := http.NewServeMux()
	identity := func(h http.Handler) http.Handler { return h }
	MountAPI(mux, identity, identity, servers)
	return mountedAPI{mux: mux, spans: spans, metrics: metrics}
}

func (m mountedAPI) serve(r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	m.mux.ServeHTTP(rec, r)
	return rec
}

// The API answers under its prefix only. The probes answer at the root too,
// for good. An operation's old root path, and its old unscoped path under
// the prefix, are paths the API lacks: its 404.
func TestMountAPIServesThePrefixOnly(t *testing.T) {
	t.Parallel()
	m := newMountedAPI(t)

	for _, tt := range []struct {
		method, path string
		status       int
		code         string // the envelope's, when the router answers
	}{
		{method: http.MethodGet, path: "/api/v1/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/users/me", status: http.StatusUnauthorized},
		{method: http.MethodPatch, path: "/api/v1/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/users/me", status: http.StatusUnauthorized},
		{method: http.MethodGet, path: "/users/me", status: http.StatusNotFound, code: "req.not_found"},
		{method: http.MethodGet, path: "/api/v1/users/me", status: http.StatusNotFound, code: "req.not_found"},

		{method: http.MethodGet, path: "/livez", status: http.StatusOK},
		{method: http.MethodGet, path: "/readyz", status: http.StatusOK},
		{method: http.MethodGet, path: "/api/v1/livez", status: http.StatusOK},
		{method: http.MethodGet, path: "/api/v1/readyz", status: http.StatusOK},

		// The bare prefix is the API's: its 404, not the mux's redirect.
		{method: http.MethodGet, path: "/api/v1", status: http.StatusNotFound, code: "req.not_found"},
		{method: http.MethodGet, path: "/api/v1/", status: http.StatusNotFound, code: "req.not_found"},
		{method: http.MethodGet, path: "/api/v1/nope", status: http.StatusNotFound, code: "req.not_found"},
		{method: http.MethodGet, path: "/api/v1x/users/me", status: http.StatusNotFound, code: "req.not_found"},
		{method: http.MethodGet, path: "/nope", status: http.StatusNotFound, code: "req.not_found"},
		{method: http.MethodGet, path: "/livez/", status: http.StatusNotFound, code: "req.not_found"},

		{method: http.MethodPost, path: "/livez", status: http.StatusMethodNotAllowed, code: "req.method_not_allowed"},
		{method: http.MethodPost, path: "/api/v1/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/sessions/me/csrf", status: http.StatusMethodNotAllowed, code: "req.method_not_allowed"},
	} {
		rec := m.serve(httptest.NewRequest(tt.method, tt.path, nil))
		name := tt.method + " " + tt.path
		assert.Equal(t, tt.status, rec.Code, name)
		if tt.code != "" {
			var envelope struct{ Code string }
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope), name)
			assert.Equal(t, tt.code, envelope.Code, name)
		}
		assert.Empty(t, rec.Header().Get("Deprecation"), name)
	}
}

// The OpenAPI document this binary embeds is a MountAPI mount outside the
// ogen/auth chain, so a client can read the contract that deployment speaks
// without auth. OPTIONS answers CORS preflight; a matching If-None-Match is 304.
func TestMountAPIServesTheOpenAPIDocument(t *testing.T) {
	t.Parallel()
	m := newMountedAPI(t)

	rec := m.serve(httptest.NewRequest(http.MethodGet, openapibundled.Path, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
	etag := rec.Header().Get("ETag")
	require.NotEmpty(t, etag)
	assert.True(t, strings.HasPrefix(etag, `"sha256-`), "etag: %s", etag)

	var doc struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Title string `json:"title"`
		} `json:"info"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
	assert.True(t, strings.HasPrefix(doc.OpenAPI, "3.1."), "openapi version: %s", doc.OpenAPI)
	assert.Equal(t, "Zitadel NextGen", doc.Info.Title)

	head := m.serve(httptest.NewRequest(http.MethodHead, openapibundled.Path, nil))
	require.Equal(t, http.StatusOK, head.Code)
	assert.Empty(t, head.Body.String())

	options := m.serve(httptest.NewRequest(http.MethodOptions, openapibundled.Path, nil))
	require.Equal(t, http.StatusNoContent, options.Code)
	assert.Equal(t, "*", options.Header().Get("Access-Control-Allow-Origin"))
	assert.Contains(t, options.Header().Get("Access-Control-Allow-Methods"), "GET")
	assert.Empty(t, options.Body.String())

	notModified := httptest.NewRequest(http.MethodGet, openapibundled.Path, nil)
	notModified.Header.Set("If-None-Match", etag)
	cached := m.serve(notModified)
	require.Equal(t, http.StatusNotModified, cached.Code)
	assert.Empty(t, cached.Body.String())

	gzipped := httptest.NewRequest(http.MethodGet, openapibundled.Path, nil)
	gzipped.Header.Set("Accept-Encoding", "br, gzip")
	compressed := m.serve(gzipped)
	require.Equal(t, http.StatusOK, compressed.Code)
	assert.Equal(t, "gzip", compressed.Header().Get("Content-Encoding"))
	assert.Equal(t, "Accept-Encoding", compressed.Header().Get("Vary"))
	assert.NotEqual(t, etag, compressed.Header().Get("ETag"), "each encoding is its own representation")
	assert.Less(t, compressed.Body.Len(), rec.Body.Len()/4)
	zr, err := gzip.NewReader(compressed.Body)
	require.NoError(t, err)
	inflated, err := io.ReadAll(zr)
	require.NoError(t, err)
	assert.Equal(t, rec.Body.Bytes(), inflated)

	refused := httptest.NewRequest(http.MethodGet, openapibundled.Path, nil)
	refused.Header.Set("Accept-Encoding", "gzip;q=0, identity")
	plain := m.serve(refused)
	assert.Empty(t, plain.Header().Get("Content-Encoding"))
	assert.Equal(t, rec.Body.Len(), plain.Body.Len())

	post := m.serve(httptest.NewRequest(http.MethodPost, openapibundled.Path, nil))
	assert.Equal(t, http.StatusMethodNotAllowed, post.Code)
	assert.Equal(t, "*", post.Header().Get("Access-Control-Allow-Origin"))
}

// A CORS preflight keeps ogen's answer.
func TestMountAPIAnswersAPreflight(t *testing.T) {
	t.Parallel()
	m := newMountedAPI(t)

	r := httptest.NewRequest(http.MethodOptions, "/api/v1/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/users/me", nil)
	r.Header.Set("Origin", "https://app.example.com")
	r.Header.Set("Access-Control-Request-Method", http.MethodPatch)
	rec := m.serve(r)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, "GET,PATCH", rec.Header().Get("Access-Control-Allow-Methods"))
}
