package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegionForwardHopSignature(t *testing.T) {
	f := &regionForwarder{local: "N", secret: []byte("k")}
	out := httptest.NewRequest("POST", "https://x.example/api/v1/sessions/exchange?project_id=p", nil)
	hop := f.signHop(out, "203.0.113.7")

	in := httptest.NewRequest("POST", "/api/v1/sessions/exchange?project_id=p", nil)
	from, ip, ok := (&regionForwarder{local: "E", secret: []byte("k")}).verifyHop(in, hop)
	assert.True(t, ok)
	assert.Equal(t, "N", from)
	assert.Equal(t, "203.0.113.7", ip)

	_, _, ok = (&regionForwarder{local: "E", secret: []byte("other")}).verifyHop(in, hop)
	assert.False(t, ok, "a hop signed with another key is not trusted")
	other := httptest.NewRequest("POST", "/api/v1/sessions/exchange?project_id=q", nil)
	_, _, ok = (&regionForwarder{local: "E", secret: []byte("k")}).verifyHop(other, hop)
	assert.False(t, ok, "a hop is bound to its request")
}

func TestRegionForwardReadsStay(t *testing.T) {
	code, _ := targetRegion(httptest.NewRequest("GET", "/api/v1/users?project_id=proj_01M8YXXEYMNE057VYHHB3S0BFB", nil))
	assert.Empty(t, code)
}
