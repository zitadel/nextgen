package cphttp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
)

type authorityFunc func(ctx context.Context, req cell.AuthorizeRequest) (*cell.Answer, error)

func (f authorityFunc) Authorize(ctx context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	return f(ctx, req)
}

func ask(t *testing.T, authority cell.PlatformAuthority) (*cell.Answer, error) {
	t.Helper()
	server := httptest.NewServer(cphttp.Handler(authority))
	t.Cleanup(server.Close)
	return cphttp.NewClient(server.URL, server.Client()).Authorize(t.Context(), cell.AuthorizeRequest{
		Credential: "pat_x", ProjectID: "proj_1", Endpoint: cell.EndpointAPI, ClientAddress: "192.0.2.1",
	})
}

func TestTheAnswerCrossesTheWire(t *testing.T) {
	expires := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	want := &cell.Answer{
		Principal: cell.Principal{UserID: "user_1", HomeProjectID: "proj_platform", Active: true, TokenID: "tkn_1", TokenType: "pat", Scopes: []string{"user.read"}, Ceiling: cell.CeilingScopes},
		Grants: []cell.Grant{
			{Relation: "admin", Path: cell.GrantPathDirect},
			{Relation: "viewer", Path: cell.GrantPathTeam, ExpiresAt: &expires, Scope: "team", ScopeID: "team_1"},
		},
		ExpiresAt: expires,
	}
	var asked cell.AuthorizeRequest
	got, err := ask(t, authorityFunc(func(_ context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
		asked = req
		return want, nil
	}))
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, cell.AuthorizeRequest{Credential: "pat_x", ProjectID: "proj_1", Endpoint: cell.EndpointAPI, ClientAddress: "192.0.2.1"}, asked)
}

func TestOnlyTheRefusalIsARefusal(t *testing.T) {
	t.Run("a refusal", func(t *testing.T) {
		_, err := ask(t, authorityFunc(func(context.Context, cell.AuthorizeRequest) (*cell.Answer, error) {
			return nil, cell.ErrRefused
		}))
		require.ErrorIs(t, err, cell.ErrRefused)
	})

	for name, fault := range map[string]error{
		"a server fault":            domain.ErrInternal(errors.New("database down")),
		"an unavailable dependency": domain.ErrUnavailable(),
		"an unclassified error":     errors.New("boom"),
		// A domain refusal the authority failed to translate is still no
		// "no" of the platform's: only cell.ErrRefused is.
		"a domain 401 that is not ErrRefused": domain.ErrTokenRevoked(),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ask(t, authorityFunc(func(context.Context, cell.AuthorizeRequest) (*cell.Answer, error) {
				return nil, fault
			}))
			require.Error(t, err)
			assert.NotErrorIs(t, err, cell.ErrRefused)
			assert.ErrorIs(t, err, domain.ErrPlatformUnavailable())
			assert.True(t, domain.IsServerFault(err))
		})
	}

	statuses := map[string]func(w http.ResponseWriter){
		"a 401 without the refusal's code": func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":"something.else"}`))
		},
		"a 401 that is no envelope": func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`<html>`))
		},
		"a 403": func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":"auth.unauthenticated"}`))
		},
		"a 502 of a proxy": func(w http.ResponseWriter) { w.WriteHeader(http.StatusBadGateway) },
		"a 200 that is no answer": func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`not json`))
		},
	}
	for name, respond := range statuses {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { respond(w) }))
			t.Cleanup(server.Close)
			_, err := cphttp.NewClient(server.URL, server.Client()).Authorize(t.Context(), cell.AuthorizeRequest{Credential: "x", Endpoint: cell.EndpointAPI})
			require.Error(t, err)
			assert.NotErrorIs(t, err, cell.ErrRefused)
			assert.True(t, domain.IsServerFault(err))
		})
	}

	t.Run("a platform that is not there", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		url := server.URL
		server.Close()
		_, err := cphttp.NewClient(url, nil).Authorize(t.Context(), cell.AuthorizeRequest{Credential: "x", Endpoint: cell.EndpointAPI})
		require.Error(t, err)
		assert.NotErrorIs(t, err, cell.ErrRefused)
		assert.True(t, domain.IsServerFault(err))
	})
}

func TestTheHandlerRefusesAQuestionItCannotRead(t *testing.T) {
	called := false
	server := httptest.NewServer(cphttp.Handler(authorityFunc(func(context.Context, cell.AuthorizeRequest) (*cell.Answer, error) {
		called = true
		return &cell.Answer{}, nil
	})))
	t.Cleanup(server.Close)
	for name, body := range map[string]string{
		"no credential":    `{"endpoint":"api"}`,
		"another endpoint": `{"credential":"x","endpoint":"console"}`,
		"an unknown field": `{"credential":"x","endpoint":"api","admin":true}`,
		"no JSON":          `credential=x`,
	} {
		t.Run(name, func(t *testing.T) {
			resp, err := server.Client().Post(server.URL+cell.PathAuthorize, "application/json", strings.NewReader(body))
			require.NoError(t, err)
			_ = resp.Body.Close()
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		})
	}
	resp, err := server.Client().Get(server.URL + cell.PathAuthorize)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	assert.False(t, called)
}
