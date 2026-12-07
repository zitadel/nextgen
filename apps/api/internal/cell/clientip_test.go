package cell

import (
	"net/http"
	"net/http/httptest"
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
