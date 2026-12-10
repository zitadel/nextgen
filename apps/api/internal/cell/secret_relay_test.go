package cell

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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
	assert.Equal(t, "us1", w.Header().Get(servedByHeader))
}

// edgeOf stands in for the deployment's edge (vercel.json): the cell's
// prefix, the control plane's and the server's own paths go to the cell,
// anything else to the deployment's other services, whose requests it keeps.
type edgeOf struct {
	srv      *httptest.Server
	cell     http.Handler
	cellHits atomic.Int64
	other    []*http.Request
}

func newEdgeOf(t *testing.T) *edgeOf {
	e := &edgeOf{}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/eu1/") && !strings.HasPrefix(p, "/api/") && !strings.HasPrefix(p, "/oauth/") && !strings.HasPrefix(p, "/cp/") {
			e.other = append(e.other, r.Clone(r.Context()))
			w.WriteHeader(http.StatusOK)
			return
		}
		if e.cellHits.Add(1) > 25 {
			w.WriteHeader(http.StatusLoopDetected)
			return
		}
		e.cell.ServeHTTP(w, r)
	}))
	t.Cleanup(e.srv.Close)
	return e
}

// TestACellRelaysToNoCellTheCallerNames: a bearer that names a cell
// (zsk_<cell>_...) is no secret, so its word never becomes a relay target:
// neither "api", which the edge would send back to a cell again and again,
// nor "cloud", another service of the deployment, which would get the
// protection bypass and the caller's cookies.
func TestACellRelaysToNoCellTheCallerNames(t *testing.T) {
	edge := newEdgeOf(t)
	edge.cell = wrap(Config{Self: "eu1", Base: edge.srv.URL, Secret: []byte("hop-secret"), Bypass: "bypass-secret"},
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))

	r, err := http.NewRequest(http.MethodGet, edge.srv.URL+"/api/v1/x", nil)
	require.NoError(t, err)
	r.Header.Set("Authorization", "Bearer zsk_api_proj_a.b.c.d.e")
	resp, err := http.DefaultClient.Do(r)
	require.NoError(t, err)
	resp.Body.Close()
	assert.LessOrEqual(t, edge.cellHits.Load(), int64(2), "at most once to the control plane's path")

	r, err = http.NewRequest(http.MethodPost, edge.srv.URL+"/eu1/api/account/ensure", strings.NewReader(`{"x":1}`))
	require.NoError(t, err)
	r.Header.Set("Authorization", "Bearer zsk_cloud_proj_a.b.c.d.e")
	r.Header.Set("Cookie", "__Host-zitadel_session=attacker")
	resp, err = http.DefaultClient.Do(r)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusTeapot, resp.StatusCode)
	assert.Empty(t, edge.other)
}
