package middleware_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/middleware"
)

type mintedID struct{}

func (mintedID) New(prefix string) (string, error) { return prefix + "_minted", nil }

func TestRequestContextMiddlewareRequestID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		idHeader string
		sent     []string
		want     string
	}{
		{name: "no header configured", sent: []string{"sfo1::fra1::2vxlh-1792820352212-3ce3eb4ad630"}, want: "req_minted"},
		{name: "Vercel's ID after its regions", idHeader: "x-vercel-id", sent: []string{"sfo1::fra1::2vxlh-1792820352212-3ce3eb4ad630"}, want: "req_2vxlh-1792820352212-3ce3eb4ad630"},
		{name: "an ID without hops", idHeader: "x-vercel-id", sent: []string{"2vxlh-1792820352212-3ce3eb4ad630"}, want: "req_2vxlh-1792820352212-3ce3eb4ad630"},
		{name: "the header missing", idHeader: "x-vercel-id", want: "req_minted"},
		{name: "nothing after the hops", idHeader: "x-vercel-id", sent: []string{"sfo1::fra1::"}, want: "req_minted"},
		{name: "text that is no ID", idHeader: "x-vercel-id", sent: []string{"<script>alert(1)</script>"}, want: "req_minted"},
		{name: "an ID too long to be one", idHeader: "x-vercel-id", sent: []string{strings.Repeat("a", 129)}, want: "req_minted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var gotContext, gotRequestContext string
			handler := middleware.WithRequestContextMiddleware(mintedID{}, tt.idHeader,
				http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					gotContext, _ = middleware.GetRequestIDContext(r.Context())
					rc, ok := middleware.GetRequestContext(r.Context())
					require.True(t, ok)
					gotRequestContext = rc.RequestID
				}))
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			for _, value := range tt.sent {
				r.Header.Add("X-Vercel-Id", value)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)

			// One ID everywhere: logs read the context, events the request
			// context, clients the header.
			assert.Equal(t, tt.want, gotContext)
			assert.Equal(t, tt.want, gotRequestContext)
			assert.Equal(t, tt.want, rec.Header().Get("X-Request-Id"))
		})
	}
}

// countedID mints a new ID each time it is asked.
type countedID struct{ minted atomic.Int32 }

func (c *countedID) New(prefix string) (string, error) {
	return fmt.Sprintf("%s_%d", prefix, c.minted.Add(1)), nil
}

// A request the server sends itself, on the context of the request it
// serves, keeps that request's ID: what it logs and records is found by the
// ID of the request that caused it. The MCP endpoint sends a tool call's
// request to the API so.
func TestRequestContextMiddlewareKeepsTheIDOfTheRequestItServes(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		idHeader string
		sent     string
		want     string
	}{
		"an ID the server minted": {want: "req_1"},
		"an ID a proxy gave":      {idHeader: "x-vercel-id", sent: "fra1::2vxlh-1792820352212-3ce3eb4ad630", want: "req_2vxlh-1792820352212-3ce3eb4ad630"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ids := &countedID{}
			var inner string
			api := middleware.WithRequestContextMiddleware(ids, tt.idHeader, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				inner, _ = middleware.GetRequestIDContext(r.Context())
			}))
			var outer string
			endpoint := middleware.WithRequestContextMiddleware(ids, tt.idHeader, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				outer, _ = middleware.GetRequestIDContext(r.Context())
				// The request it sends carries no header of the proxy's.
				sent := httptest.NewRequest(http.MethodDelete, "/users/user_1", nil).WithContext(r.Context())
				api.ServeHTTP(httptest.NewRecorder(), sent)
			}))
			r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			if tt.sent != "" {
				r.Header.Set("X-Vercel-Id", tt.sent)
			}

			endpoint.ServeHTTP(httptest.NewRecorder(), r)

			assert.Equal(t, tt.want, outer)
			assert.Equal(t, outer, inner)
		})
	}

	// Two requests from the network are two requests.
	ids := &countedID{}
	var seen []string
	handler := middleware.WithRequestContextMiddleware(ids, "", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		id, _ := middleware.GetRequestIDContext(r.Context())
		seen = append(seen, id)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, []string{"req_1", "req_2"}, seen)
}
