package oauth

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zitadel/oidc/v3/pkg/op"
)

// TestMountNamesEveryEndpoint checks that a request to an endpoint matches a
// pattern of that endpoint, under a project's issuer and under the platform
// project's, so the server span and the log line name it; any other path
// under the prefix still reaches the OP handler through the catch-all.
func TestMountNamesEveryEndpoint(t *testing.T) {
	mux := http.NewServeMux()
	New(Config{PublicBase: mustParseURL(t, "https://api.example.com"), Admission: &admission{}, Settings: enabled}).
		Mount(mux, func(h http.Handler) http.Handler { return h })

	for _, path := range opEndpointPaths() {
		_, pattern := mux.Handler(httptest.NewRequest(http.MethodPost, Prefix+"/proj_local_123"+path, nil))
		assert.Equal(t, Prefix+"/{tenant}"+path, pattern)
		_, pattern = mux.Handler(httptest.NewRequest(http.MethodPost, Prefix+path, nil))
		assert.Equal(t, Prefix+path, pattern)
	}
	_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, Prefix+"/proj_local_123/unknown", nil))
	assert.Equal(t, Prefix+"/", pattern)
	_, pattern = mux.Handler(httptest.NewRequest(http.MethodGet, Prefix+"/proj_local_123/.well-known/openid-configuration", nil))
	assert.Equal(t, Prefix+"/{tenant}/.well-known/openid-configuration", pattern)
}

// TestOpEndpointPathsListsEveryRoutedEndpoint checks opEndpointPaths against
// every endpoint field of op.Endpoints, so an endpoint routed in opEndpoints,
// or one a newer library version adds, is never left to the catch-all.
func TestOpEndpointPathsListsEveryRoutedEndpoint(t *testing.T) {
	endpoints := reflect.ValueOf(opEndpoints())
	var routed []string
	for _, field := range endpoints.Fields() {
		if e, ok := field.Interface().(*op.Endpoint); ok && e != nil {
			routed = append(routed, e.Relative())
		}
	}
	assert.ElementsMatch(t, routed, opEndpointPaths())
	assert.Len(t, opEndpointPaths(), 6)
}
