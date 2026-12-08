package cell

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestACellRelaysASecretRequestAsItCame: a request with a project secret
// that enters a cell other than its project's (the SDK proxy's session
// exchange from the other side of the world) goes to the project's cell
// with the browser's cookies and forwarded origin, and the session cookie
// the home cell sets comes back. Without it the exchange succeeds and the
// browser never holds the session.
func TestACellRelaysASecretRequestAsItCame(t *testing.T) {
	var got *http.Request
	edge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Header().Add("Set-Cookie", "__Host-zitadel_session=s1; Path=/; Secure; HttpOnly")
		w.Header().Add("Set-Cookie", "_zflow_x=; Max-Age=0")
		w.WriteHeader(http.StatusOK)
	}))
	defer edge.Close()

	p := newPlatform(Config{Self: "eu1"})
	p.pl["proj_us"] = placementEntry{pl: Placement{ProjectID: "proj_us", Cell: "us1"}, found: true, until: time.Now().Add(time.Hour)}
	cfg := Config{Self: "eu1", Base: edge.URL, Secret: []byte("hop-secret"), s: &shared{platform: p}}
	called := false
	h := wrap(cfg, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	r := httptest.NewRequest(http.MethodPost, "https://preview.example/api/v1/projects/proj_us/sessions/exchange", strings.NewReader(`{"token":"t"}`))
	r.Header.Set("Authorization", "Bearer zsk_proj_us.a.b.c.d.e")
	r.Header.Set("Cookie", "_zflow_x=f1")
	r.Header.Set("Origin", "http://localhost:3000")
	r.Header.Set("X-Forwarded-Host", "localhost:3000")
	r.Header.Set("X-Forwarded-Proto", "http")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	assert.False(t, called, "the project's cell serves it, not this one")
	require.NotNil(t, got)
	assert.Equal(t, "/us1/api/v1/projects/proj_us/sessions/exchange", got.URL.Path)
	assert.Equal(t, "Bearer zsk_proj_us.a.b.c.d.e", got.Header.Get("Authorization"))
	assert.Equal(t, "_zflow_x=f1", got.Header.Get("Cookie"))
	assert.Equal(t, "http://localhost:3000", got.Header.Get("Origin"))
	assert.Equal(t, "localhost:3000", got.Header.Get("X-Forwarded-Host"))
	assert.Equal(t, "http", got.Header.Get("X-Forwarded-Proto"))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, []string{"__Host-zitadel_session=s1; Path=/; Secure; HttpOnly", "_zflow_x=; Max-Age=0"}, w.Header().Values("Set-Cookie"))
	assert.Equal(t, "us1", w.Header().Get(ServedByHeader))
}
