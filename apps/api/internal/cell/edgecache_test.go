package cell

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMayCacheIn(t *testing.T) {
	for _, c := range []struct {
		policy, project, here string
		want                  bool
	}{
		{edgeCacheGlobal, "EU", "", true},
		{edgeCacheGlobal, "EU", "US", true},
		{edgeCacheJurisdiction, "EU", "EU", true},
		{edgeCacheJurisdiction, "EU", "US", false},
		{edgeCacheJurisdiction, "EU", "", false}, // the CDN is in no jurisdiction
		{edgeCacheJurisdiction, "", "", false},
		{edgeCacheNone, "EU", "EU", false},
		{"", "EU", "EU", false},
		{"everywhere", "EU", "EU", false},
	} {
		assert.Equal(t, c.want, mayCacheIn(c.policy, c.project, c.here), "%+v", c)
	}
}

func TestPrivateCacheControl(t *testing.T) {
	for in, want := range map[string]string{
		"public, max-age=300":                    "private, max-age=300",
		"public, max-age=60, s-maxage=600":       "private, max-age=60",
		"no-store":                               "no-store",
		"private, max-age=10":                    "private, max-age=10",
		"max-age=5, S-MAXAGE=9, must-revalidate": "private, max-age=5, must-revalidate",
	} {
		assert.Equal(t, want, privateCacheControl(in), in)
	}
}

func TestLimitEdgeCaching(t *testing.T) {
	jwks := func() http.Header {
		return http.Header{"Cache-Control": {"public, max-age=300, s-maxage=300"}, "Vercel-Cdn-Cache-Control": {"max-age=60"}}
	}
	anon := httptest.NewRequest(http.MethodGet, "/oauth/proj_1/jwks", nil)

	h := jwks()
	limitEdgeCaching(anon, h, edgeCacheGlobal, "EU")
	assert.Equal(t, "public, max-age=300, s-maxage=300", h.Get("Cache-Control"), "a global project's public answer stays shareable")
	assert.Empty(t, h.Get("CDN-Cache-Control"))
	assert.Equal(t, edgeCacheGlobal, h.Get(edgeCacheHeader))
	assert.Equal(t, "EU", h.Get(jurisdictionHeader))

	for _, policy := range []string{edgeCacheJurisdiction, edgeCacheNone, ""} {
		h := jwks()
		limitEdgeCaching(anon, h, policy, "EU")
		assert.Equal(t, "private, max-age=300", h.Get("Cache-Control"), policy)
		assert.Equal(t, "no-store", h.Get("CDN-Cache-Control"), policy)
		assert.Empty(t, h.Get("Vercel-CDN-Cache-Control"), policy)
	}

	withCookie := httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_1/sessions/me", nil)
	withCookie.Header.Set("Cookie", "s=1")
	h = jwks()
	limitEdgeCaching(withCookie, h, edgeCacheGlobal, "EU")
	assert.Equal(t, "no-store", h.Get("CDN-Cache-Control"), "an answer to a session is nobody else's")
	h = http.Header{}
	limitEdgeCaching(anon, h, edgeCacheNone, "EU")
	assert.Equal(t, "private, no-store", h.Get("Cache-Control"), "a cache that reads only Cache-Control keeps it neither")
	assert.Equal(t, "no-store", h.Get("CDN-Cache-Control"))
	h = http.Header{}
	limitEdgeCaching(anon, h, edgeCacheGlobal, "EU")
	assert.Empty(t, h.Get("Cache-Control"), "a global project's public answer keeps what it says")
	h = http.Header{"Set-Cookie": {"s=1"}, "Cache-Control": {"public, max-age=60"}}
	limitEdgeCaching(anon, h, edgeCacheGlobal, "EU")
	assert.Equal(t, "private, max-age=60", h.Get("Cache-Control"), "an answer that sets a cookie is nobody else's")
}

// TestRelayHoldsTheAnswerToItsPolicy: a cell relaying another cell's answer
// keeps it shareable only when the home cell stamped "global" on it.
func TestRelayHoldsTheAnswerToItsPolicy(t *testing.T) {
	stamp := ""
	home := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if stamp != "" {
			w.Header().Set(edgeCacheHeader, stamp)
			w.Header().Set(jurisdictionHeader, "US")
		}
		w.Header().Set("Cache-Control", "public, max-age=300, s-maxage=300")
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer home.Close()
	cfg := Config{Self: "eu1", Cells: []string{"eu1", "us1"}, Base: home.URL}
	for policy, shareable := range map[string]bool{"": false, edgeCacheNone: false, edgeCacheJurisdiction: false, edgeCacheGlobal: true} {
		stamp = policy
		rec := httptest.NewRecorder()
		relay(rec, httptest.NewRequest(http.MethodGet, "/oauth/proj_us/jwks", nil), cfg, "us1", "", true)
		if shareable {
			assert.Equal(t, "public, max-age=300, s-maxage=300", rec.Header().Get("Cache-Control"), policy)
			assert.Empty(t, rec.Header().Get("CDN-Cache-Control"), policy)
		} else {
			assert.Equal(t, "private, max-age=300", rec.Header().Get("Cache-Control"), policy)
			assert.Equal(t, "no-store", rec.Header().Get("CDN-Cache-Control"), policy)
		}
	}
}

func TestThePolicyIsStampedBeforeTheAnswer(t *testing.T) {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/oauth/proj_1/jwks", nil)
	w := &answerWriter{ResponseWriter: rec, before: func(h http.Header) { limitEdgeCaching(r, h, edgeCacheJurisdiction, "EU") }}
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte("x"))
	assert.Equal(t, "private, max-age=300", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "no-store", rec.Header().Get("CDN-Cache-Control"))
	assert.Equal(t, edgeCacheJurisdiction, rec.Header().Get(edgeCacheHeader))
}
