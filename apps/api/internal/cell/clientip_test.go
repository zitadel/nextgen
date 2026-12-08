package cell

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRelayCarriesTheCallersAddress(t *testing.T) {
	secret := []byte("hop-secret")
	eu1 := Config{Self: "eu1", Cells: []string{"eu1", "us1"}, Secret: secret}
	us1 := Config{Self: "us1", HopKey: eu1.hopKey("us1")}
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: secret}
	now := time.Now()
	in := func(v string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/x", nil)
		r.Header.Set("X-Forwarded-For", "34.1.2.3") // the relaying function
		r.Header.Set(ClientIPHeader, v)
		return r
	}

	v := eu1.signClientIP("us1", "203.0.113.9", now)
	got := us1.trustClientIP(in(v), "us1", now)
	assert.Equal(t, "203.0.113.9", got.Header.Get("X-Forwarded-For"))
	assert.Empty(t, got.Header.Get(ClientIPHeader))

	toCP := eu1.signClientIP(ControlPlanePath, "203.0.113.9", now)
	assert.Equal(t, "203.0.113.9", cp.trustClientIP(in(toCP), ControlPlanePath, now).Header.Get("X-Forwarded-For"))

	for name, r := range map[string]*http.Request{
		"for another receiver": in(eu1.signClientIP("eu1", "203.0.113.9", now)),
		"old":                  in(eu1.signClientIP("us1", "203.0.113.9", now.Add(-time.Minute))),
		"made up":              in("198.51.100.1 " + "1 x"),
	} {
		got := us1.trustClientIP(r, "us1", now)
		assert.Equal(t, "34.1.2.3", got.Header.Get("X-Forwarded-For"), name)
		assert.Empty(t, got.Header.Get(ClientIPHeader), name)
	}
}

// TestOnlyASignedRelayCountsAsOne: a relay is believed only with its
// signature for the receiver; a caller that sends the header itself is
// routed as it entered.
func TestOnlyASignedRelayCountsAsOne(t *testing.T) {
	secret := []byte("hop-secret")
	eu1 := Config{Self: "eu1", Cells: []string{"eu1", "us1"}, Secret: secret}
	us1 := Config{Self: "us1", HopKey: eu1.hopKey("us1")}
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: secret}
	now := time.Now()
	with := func(v string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/x", nil)
		r.Header.Set(RelayedHeader, v)
		return r
	}
	assert.True(t, us1.relayedTo(with(eu1.signRelayed("us1", now)), "us1", now))
	assert.True(t, cp.relayedTo(with(eu1.signRelayed(ControlPlanePath, now)), ControlPlanePath, now))
	for name, v := range map[string]string{
		"bare":                 "1",
		"for another receiver": eu1.signRelayed("eu1", now),
		"old":                  eu1.signRelayed("us1", now.Add(-time.Minute)),
		"without a secret":     Config{Self: "eu1"}.signRelayed("us1", now),
	} {
		assert.False(t, us1.relayedTo(with(v), "us1", now), name)
	}
}

// TestACellSendsNoSecretToACellTheCallerNames: an older secret names its
// cell; one of another cell is refused, never relayed where it points.
func TestACellSendsNoSecretToACellTheCallerNames(t *testing.T) {
	called := false
	h := wrap(Config{Self: "eu1", Base: "http://127.0.0.1:1", Secret: []byte("hop-secret")},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	r := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	r.Header.Set("Authorization", "Bearer zsk_us1_a.b.c.d.e")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	assert.Equal(t, http.StatusMisdirectedRequest, w.Code)
	assert.False(t, called)
}

// TestRelayCarriesTheCallersHostAndFetchMetadata: a cell relaying a browser's
// request to another cell sends the host the caller asked, signed for the
// receiver, and the fetch metadata, so the receiver's CSRF origin check sees
// the request as the browser sent it. On Vercel the receiver's base has the
// deployment's host, not the branch's or the custom domain's, so Origin
// compared with that Host fails.
func TestRelayCarriesTheCallersHostAndFetchMetadata(t *testing.T) {
	secret := []byte("hop-secret")
	var got *http.Request
	home := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	defer home.Close()
	eu1 := Config{Self: "eu1", Cells: []string{"eu1", "us1"}, Base: home.URL, Secret: secret}
	r := httptest.NewRequest(http.MethodPost, "https://branch.example.com/api/v1/projects/proj_us/teams/query", strings.NewReader("{}"))
	r.Header.Set("Origin", "https://branch.example.com")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Sec-Fetch-Mode", "cors")
	relay(httptest.NewRecorder(), r, eu1, "us1", "", true)
	if !assert.NotNil(t, got) {
		return
	}
	assert.Equal(t, "same-origin", got.Header.Get("Sec-Fetch-Site"))
	assert.Equal(t, "cors", got.Header.Get("Sec-Fetch-Mode"))

	us1 := Config{Self: "us1", HopKey: eu1.hopKey("us1")}
	host, ok := us1.trustedHost(got, "us1", time.Now())
	assert.True(t, ok)
	assert.Equal(t, "branch.example.com", host)
	_, ok = Config{Self: "eu1", HopKey: eu1.hopKey("eu1")}.trustedHost(got, "eu1", time.Now())
	assert.False(t, ok, "signed for us1 only")
}

// TestARelayedRequestTakesTheCallersHost: the receiving cell serves a signed
// relay for the host the caller asked, and ignores a host header it cannot
// verify.
func TestARelayedRequestTakesTheCallersHost(t *testing.T) {
	secret := []byte("hop-secret")
	eu1 := Config{Self: "eu1", Cells: []string{"eu1", "us1"}, Secret: secret}
	us1 := Config{Self: "us1", Cells: []string{"eu1", "us1"}, Base: "http://127.0.0.1:1", Secret: secret}
	for name, tc := range map[string]struct {
		host string
		want string
	}{
		"signed":         {eu1.signHost("us1", "branch.example.com", time.Now()), "branch.example.com"},
		"for another":    {eu1.signHost("eu1", "branch.example.com", time.Now()), "cell-us.example.com"},
		"made up":        {"evil.example.com 1 x", "cell-us.example.com"},
		"without a host": {"", "cell-us.example.com"},
	} {
		host := ""
		h := wrap(us1, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			host = r.Host
			assert.Empty(t, r.Header.Get(HostHeader), name)
		}))
		r := httptest.NewRequest(http.MethodPost, "https://cell-us.example.com/api/v1/projects/proj_x/teams/query", strings.NewReader("{}"))
		r.Header.Set(RelayedHeader, eu1.signRelayed("us1", time.Now()))
		if tc.host != "" {
			r.Header.Set(HostHeader, tc.host)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		assert.Equal(t, tc.want, host, name)
	}
}
