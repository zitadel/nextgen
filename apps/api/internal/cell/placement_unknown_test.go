package cell

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refusedDSN is a database nothing listens for: connections are refused.
func refusedDSN(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	return "postgres://u:p@" + addr + "/cp?sslmode=disable"
}

// TestAProjectNoDatabaseCanPlaceIsUnavailable: with neither of the control
// plane's databases readable and no placement read before, a request for a
// project, by its path or by its secret, answers 503 with a Retry-After of
// how long that answer is kept. It is not served here, where another cell's
// secret is refused as unknown (401) and another cell's project is not found
// (404).
func TestAProjectNoDatabaseCanPlaceIsUnavailable(t *testing.T) {
	rt := New(Config{Self: "us1", PlatformDSN: refusedDSN(t), PlatformPrimaryDSN: refusedDSN(t), Secret: []byte("s")})
	called := false
	h := rt.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusUnauthorized)
	}))

	secret := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_eu/users", nil)
	secret.Header.Set("Authorization", "Bearer zsk_proj_eu.eyJhbGciOiJkaXIifQ..x.y.z")
	for name, r := range map[string]*http.Request{
		"secret": secret,
		"path":   httptest.NewRequest(http.MethodGet, "/oauth/proj_eu/authorize", nil),
	} {
		called = false
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		assert.False(t, called, name)
		assert.Equal(t, http.StatusServiceUnavailable, w.Code, name)
		assert.Equal(t, "5", w.Header().Get("Retry-After"), name, "not before the answer is read again")
		assert.Contains(t, w.Body.String(), `"code":"unavailable"`, name)
	}
}

// TestAHopTheCellCannotVerifyIsUnavailable: a hop signed with another
// secret (deployments overlapping during a rotation) or expired on its way
// is a fault between our servers: 503, which the control plane relays to the
// browser, never a 401 that signs the console out.
func TestAHopTheCellCannotVerifyIsUnavailable(t *testing.T) {
	cp := Config{Cells: []string{"us1"}, Secret: []byte("old-secret")}
	hop, err := cp.SignHop("proj_1", "us1", Person{User: "usr_1", Home: "proj_platform"}, RequestBinding(http.MethodGet, "/api/v1/projects/proj_1/users", "", nil))
	require.NoError(t, err)
	called := false
	h := wrap(Config{Self: "us1", Secret: []byte("new-secret")}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	r := httptest.NewRequest(http.MethodGet, "/us1/api/v1/projects/proj_1/users", nil)
	r.Header.Set("Authorization", "Bearer "+hop)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	assert.False(t, called)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "1", w.Header().Get("Retry-After"))
	assert.JSONEq(t, `{"code":"unavailable","message":"The service could not complete the request right now. Try again shortly.","details":{"reason":"cell.hop_unavailable"}}`, w.Body.String())
}

// TestMadeUpProjectsDoNotDropAPlacement: a full placement cache drops the
// misses made-up ids left, not a placement read before, which the cell
// serves while neither database can be read.
func TestMadeUpProjectsDoNotDropAPlacement(t *testing.T) {
	rt := New(Config{Self: "us1", PlatformDSN: refusedDSN(t), PlatformPrimaryDSN: refusedDSN(t), Secret: []byte("s")})
	pf := rt.Platform()
	pf.pl["proj_mine"] = placementEntry{pl: Placement{ProjectID: "proj_mine", Cell: "us1"}, found: true, until: time.Now().Add(-time.Second)}
	for i := len(pf.pl); i < placementMax; i++ {
		pf.pl[fmt.Sprintf("proj_madeup%d", i)] = placementEntry{until: time.Now().Add(time.Minute)}
	}
	h := rt.Wrap(servedHere)

	_, code := serveTimed(h, "/oauth/proj_another/authorize")
	assert.Equal(t, http.StatusServiceUnavailable, code)
	_, code = serveTimed(h, "/oauth/proj_mine/authorize")
	assert.Equal(t, http.StatusOK, code, "the placement read before is served")
	assert.Less(t, len(pf.pl), placementMax)
}
