package cell

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnlyTheControlPlaneCreatesInACell(t *testing.T) {
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	eu1 := Config{Self: "eu1", HopKey: cp.hopKey("eu1")}
	now := time.Now()
	body := []byte(`{"name":"acme"}`)
	v, err := cp.signCreate("eu1", "proj_acme", now, body)
	require.NoError(t, err)
	id, err := eu1.VerifyCreate(v, now, body)
	require.NoError(t, err)
	assert.Equal(t, "proj_acme", id, "the create names the id the control plane reserved")
	_, err = eu1.VerifyCreate(v, now, []byte(`{"name":"other"}`))
	assert.Error(t, err, "bound to the body")
	_, err = eu1.VerifyCreate(v, now.Add(time.Minute), body)
	assert.Error(t, err, "expires")
	_, err = eu1.VerifyCreate(strings.Replace(v, "proj_acme", "proj_other", 1), now, body)
	assert.Error(t, err, "bound to the id")
	us, _ := cp.signCreate("us1", "proj_acme", now, body)
	_, err = eu1.VerifyCreate(us, now, body)
	assert.Error(t, err, "us1's create is not eu1's")
	_, err = eu1.signCreate("eu1", "proj_acme", now, body)
	assert.Error(t, err, "a cell cannot sign a create")
	_, err = cp.signCreate("eu1", "", now, body)
	assert.Error(t, err, "a create names its project")

	for _, c := range []struct {
		header string
		want   int
	}{{"", http.StatusForbidden}, {us, http.StatusForbidden}, {v, http.StatusOK}} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(string(body)))
		if c.header != "" {
			r.Header.Set(CreateHeader, c.header)
		}
		require.True(t, isProjectCreate(r))
		rec := httptest.NewRecorder()
		r2, ok := admitCreate(rec, r, eu1)
		if c.want != http.StatusOK {
			assert.False(t, ok)
			assert.Equal(t, c.want, rec.Code)
			continue
		}
		require.True(t, ok)
		assert.Empty(t, r2.Header.Get(CreateHeader), "the header goes no further")
		assert.Equal(t, "proj_acme", CreateID(r2.Context()), "the handler creates under the reserved id")
		got, _ := io.ReadAll(r2.Body)
		assert.Equal(t, body, got, "the body is read again downstream")
	}
	assert.False(t, isProjectCreate(httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)))
	assert.False(t, isProjectCreate(httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj_1/users", nil)))
}

// A cell reached at its own base (NEXTGEN_CELL_BASES), with no cell prefix
// in the path, serves the control plane's signed create itself. Routed as a
// request that entered there, it went back to the control plane, which sent
// it to the cell again until the deadline.
func TestSignedCreateWithoutPrefixIsServedByTheCell(t *testing.T) {
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	// No route to anywhere: a relay would fail the test instead of looping.
	us1 := Config{Self: "us1", Cells: []string{"eu1", "us1"}, HopKey: cp.hopKey("us1"), Base: "http://127.0.0.1:1"}
	body := []byte(`{"name":"acme","residency":"us"}`)
	signed, err := cp.signCreate("us1", "proj_acme", time.Now(), body)
	require.NoError(t, err)

	served := false
	h := wrap(us1, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served = true
		got, _ := io.ReadAll(r.Body)
		assert.Equal(t, string(body), string(got))
		assert.Empty(t, r.Header.Get(CreateHeader))
		w.WriteHeader(http.StatusCreated)
	}))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(string(body)))
	r.Header.Set(CreateHeader, signed)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	assert.True(t, served, "served by the cell, not relayed")
	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "us1", rec.Header().Get(servedByHeader))
}

// TestNoHopSecretTrustsNothing: a cell without a hop secret or key takes no
// signed create or client IP, whoever computed a key from the empty secret.
func TestNoHopSecretTrustsNothing(t *testing.T) {
	bare := Config{Self: "eu1"}
	forged := func(purpose string) string {
		m := hmac.New(sha256.New, nil)
		m.Write([]byte("cell-hop:eu1"))
		return sign(m.Sum(nil), purpose)
	}
	now := time.Now()
	ts := strconv.FormatInt(now.Unix(), 10)
	body := []byte(`{"name":"x"}`)
	create := "eu1.proj_x." + ts + "." + forged("cell-create:eu1.proj_x."+ts+"."+bodyHash(body))
	if _, err := bare.VerifyCreate(create, now, body); err == nil {
		t.Fatal("a create signed with the empty secret's key was taken")
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set(clientIPHeader, "203.0.113.7 "+ts+" "+forged("client-ip:eu1.203.0.113.7."+ts))
	if got := bare.trustClientIP(r, "eu1", now); got.Header.Get("X-Forwarded-For") == "203.0.113.7" {
		t.Fatal("a client IP signed with the empty secret's key was taken")
	}
	if bare.hopKey("us1") != nil || bare.hopKey("eu1") != nil {
		t.Fatal("a key without a secret")
	}
}

// TestACellRelaysAnEdgeCreateToItsOwnControlPlane: with the control plane as
// a server of its own (no lead), a create the edge sent to a cell is the
// control plane's to place, not a 403.
func TestACellRelaysAnEdgeCreateToItsOwnControlPlane(t *testing.T) {
	var got string
	cp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path
		w.WriteHeader(http.StatusCreated)
	}))
	defer cp.Close()
	served := false
	h := wrap(Config{Self: "us1", Secret: []byte("hop-secret"), Base: cp.URL},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served = true }))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(`{"name":"acme"}`)))

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "/cp/api/v1/projects", got)
	assert.False(t, served)
}

// TestACellRefusesInTheAPIsCodes: what the cell's router refuses itself, a
// create sent at the cell's own prefix without the control plane's signature
// or a request with two Authorization values, is answered with a code of the
// API's catalogue, so a client decodes it; the router's own code is the
// reason.
func TestACellRefusesInTheAPIsCodes(t *testing.T) {
	served := false
	h := wrap(Config{Self: "us1", Secret: []byte("hop-secret"), Base: "http://127.0.0.1:1"},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served = true }))
	create := httptest.NewRequest(http.MethodPost, "/us1/api/v1/projects", strings.NewReader(`{"name":"acme"}`))
	same := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_1/users", nil)
	same.Header.Add("Authorization", "Bearer a")
	same.Header.Add("Authorization", "Bearer a")
	two := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_1/users", nil)
	two.Header.Add("Authorization", "Bearer zsk_proj_1.a")
	two.Header.Add("Authorization", "Bearer pat_b")
	for _, c := range []struct {
		name         string
		r            *http.Request
		status       int
		code, reason string
	}{
		{"unsigned create", create, http.StatusForbidden, "proj.cell_forbidden", "cell.create_forbidden"},
		{"one Authorization twice", same, http.StatusBadRequest, "req.invalid", "cell.authorization"},
		{"two Authorization values", two, http.StatusBadRequest, "req.invalid", "cell.authorization"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, c.r)
		var body struct {
			Code    string            `json:"code"`
			Details map[string]string `json:"details"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body), c.name)
		assert.Equal(t, c.status, w.Code, c.name)
		assert.Equal(t, c.code, body.Code, c.name)
		assert.Equal(t, c.reason, body.Details["reason"], c.name)
	}
	assert.False(t, served)
}
