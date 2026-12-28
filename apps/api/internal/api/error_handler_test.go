package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-faster/jx"
	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/ogen-go/ogen/validate"
	"github.com/stretchr/testify/require"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
	"github.com/zitadel/nextgen/internal/errorpage"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/sloggcp"
	"go.uber.org/mock/gomock"
)

// newErrorHandlerTestServer builds the generated server around a zero-value
// Handler. Every request in these tests fails before reaching a handler
// method (security check or parameter decode), so no services are needed.
func newErrorHandlerTestServer(t *testing.T, tokenService service.TokenService) *api.Server {
	t.Helper()
	srv, err := api.NewServer(&Handler{}, NewSecurityHandler(tokenService), api.WithErrorHandler(OgenErrorHandler(0)))
	require.NoError(t, err)
	return srv
}

// eventsWritten receives what a request buffer writes.
type eventsWritten chan *domain.Event

func (c eventsWritten) InsertEvents(_ context.Context, events []*domain.Event) error {
	for _, ev := range events {
		c <- ev
	}
	return nil
}

// TestASecretRefusedOnAnotherProjectIsAnEventOfItsOwn drives the refusal
// through the path router, the generated server and the event middleware.
func TestASecretRefusedOnAnotherProjectIsAnEventOfItsOwn(t *testing.T) {
	t.Parallel()
	tokens := mocks.NewMockTokenService(gomock.NewController(t))
	bearer := sealedFixture("proj_local_own")
	tokens.EXPECT().IntrospectToken(gomock.Any(), bearer).Return(&domain.Token{
		ProjectID: "proj_local_own",
		TokenID:   "token-1",
		Type:      domain.TokenTypeProjectToken,
		Scope:     []string{"project.write", "project.read"},
	}, nil)
	ins := make(eventsWritten, 1)
	buf := audit.NewRequestBuffer(ins, audit.RequestBufferConfig{BatchSize: 1, Capacity: 1})
	t.Cleanup(buf.Close)
	srv := newErrorHandlerTestServer(t, tokens)

	req := httptest.NewRequest(http.MethodGet, "/projects/proj_local_other", nil)
	req.Header.Set("Authorization", "Bearer "+bearer)
	// A session cookie beside the secret is not tried.
	req.AddCookie(&http.Cookie{Name: "zitadel_session", Value: "raw-cookie"})
	req = req.WithContext(middleware.WithOperationIDContext(req.Context(), ""))
	rec := httptest.NewRecorder()
	audit.WithRequestEventMiddleware(buf, withPathProjects(srv, "", "", ProjectPlacement{Cell: domain.DefaultCellID})).ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	ev := <-ins
	require.Equal(t, "proj_local_own", ev.ProjectID)
	require.Equal(t, "token-1", ev.TokenID)
	require.Equal(t, domain.EventActorTypeService, *ev.ActorType)
	require.Contains(t, string(ev.Payload), `"operation_id":"getProject"`)
	require.Contains(t, string(ev.Payload), `"status":403`)
	raw, err := json.Marshal(ev)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "proj_local_other")
}

func TestOgenErrorHandlerMissingSessionCookie(t *testing.T) {
	t.Parallel()
	// The security handler is never invoked when the cookie is absent, so no
	// verifier is needed.
	srv := newErrorHandlerTestServer(t, nil)

	tests := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/projects/proj_1/sessions/me"},
		{http.MethodDelete, "/projects/proj_1/sessions/me"},
		{http.MethodGet, "/projects/proj_1/users/me"},
	}
	for _, tc := range tests {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))

			require.Equal(t, http.StatusUnauthorized, rec.Code)
			// Exact match: proves the stable code and that no internal
			// diagnostics (parent, location) leak into the response.
			require.JSONEq(t,
				`{"code":"auth.unauthorized","message":"Missing or invalid session token."}`,
				rec.Body.String(),
			)
		})
	}
}

func TestOgenErrorHandlerInvalidSessionCookie(t *testing.T) {
	t.Parallel()
	mock := gomock.NewController(t)
	tokenService := mocks.NewMockTokenService(mock)
	tokenService.EXPECT().IntrospectToken(gomock.Any(), rawCookie).Return(nil, domain.ErrInvalidToken())

	srv := newErrorHandlerTestServer(t, tokenService)

	req := httptest.NewRequest(http.MethodGet, "/projects/proj_1/sessions/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawCookie})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.JSONEq(t,
		`{"code":"auth.unauthorized","message":"Missing or invalid session token."}`,
		rec.Body.String(),
	)
}

func TestOgenErrorHandlerSecurityErrorNormalizedMessage(t *testing.T) {
	t.Parallel()
	srv := newErrorHandlerTestServer(t, nil)

	// querySessions requires oauth2; without credentials the security check
	// fails before body and parameter decode and before any handler method runs.
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/projects/proj_1/sessions/query", nil))

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.JSONEq(t,
		`{"code":"auth.unauthorized","message":"The request lacks valid authentication credentials."}`,
		rec.Body.String(),
	)
}

func TestOgenErrorHandlerGrantSecurityStaysCredentialNeutral(t *testing.T) {
	t.Parallel()

	const want = `{"code":"auth.unauthorized","message":"The request lacks valid authentication credentials."}`
	require.False(t, sessionCookieOperations[api.QueryRoleAssignmentsOperation])

	t.Run("missing credentials", func(t *testing.T) {
		t.Parallel()
		srv := newErrorHandlerTestServer(t, nil)
		tests := []struct {
			name string
			req  *http.Request
		}{
			{
				name: "create",
				req:  httptest.NewRequest(http.MethodPost, "/projects/proj_1/role_assignments", strings.NewReader(`{"principal_type":"user","principal_id":"user_1","role":"viewer"}`)),
			},
			{
				name: "get",
				req:  httptest.NewRequest(http.MethodGet, "/projects/proj_1/role_assignments/asgn_1", nil),
			},
			{
				name: "delete",
				req:  httptest.NewRequest(http.MethodDelete, "/projects/proj_1/role_assignments/asgn_1", nil),
			},
			{
				name: "query",
				req:  httptest.NewRequest(http.MethodPost, "/projects/proj_1/role_assignments/query", strings.NewReader(`{}`)),
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if tc.req.Method == http.MethodPost {
					tc.req.Header.Set("Content-Type", "application/json")
				}
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, tc.req)
				require.Equal(t, http.StatusUnauthorized, rec.Code)
				require.JSONEq(t, want, rec.Body.String())
			})
		}
	})

	t.Run("invalid bearer", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name string
			req  *http.Request
		}{
			{
				name: "create",
				req:  httptest.NewRequest(http.MethodPost, "/projects/proj_1/role_assignments", strings.NewReader(`{"principal_type":"user","principal_id":"user_1","role":"viewer"}`)),
			},
			{
				name: "query",
				req:  httptest.NewRequest(http.MethodPost, "/projects/proj_1/role_assignments/query", strings.NewReader(`{}`)),
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				mock := gomock.NewController(t)
				tokenService := mocks.NewMockTokenService(mock)
				tokenService.EXPECT().IntrospectToken(gomock.Any(), rawCookie).Return(nil, domain.ErrInvalidToken())
				srv := newErrorHandlerTestServer(t, tokenService)

				tc.req.Header.Set("Content-Type", "application/json")
				tc.req.Header.Set("Authorization", "Bearer "+rawCookie)
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, tc.req)

				require.Equal(t, http.StatusUnauthorized, rec.Code)
				require.JSONEq(t, want, rec.Body.String())
			})
		}
	})
}

func TestOgenErrorHandlerQueryUsersSecurityStaysCredentialNeutral(t *testing.T) {
	t.Parallel()

	const want = `{"code":"auth.unauthorized","message":"The request lacks valid authentication credentials."}`
	require.False(t, sessionCookieOperations[api.QueryUsersOperation])

	t.Run("missing credentials", func(t *testing.T) {
		t.Parallel()
		srv := newErrorHandlerTestServer(t, nil)
		req := httptest.NewRequest(http.MethodPost, "/projects/proj_1/users/query", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
		require.JSONEq(t, want, rec.Body.String())
	})

	t.Run("invalid bearer", func(t *testing.T) {
		t.Parallel()
		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), rawCookie).Return(nil, domain.ErrInvalidToken())
		srv := newErrorHandlerTestServer(t, tokenService)

		req := httptest.NewRequest(http.MethodPost, "/projects/proj_1/users/query", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+rawCookie)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		require.Equal(t, http.StatusUnauthorized, rec.Code)
		require.JSONEq(t, want, rec.Body.String())
	})
}

// dualSchemeRequests is one request per operation that accepts either the
// session cookie or a bearer, for the tests pinning that a bad or anonymous
// cookie on them stays a credential-neutral 401.
var dualSchemeRequests = []struct {
	name   string
	method string
	path   string
	body   string
}{
	{"role assignment create", http.MethodPost, "/projects/proj_1/role_assignments", `{"principal_type":"user","principal_id":"user_1","role":"viewer"}`},
	{"role assignment get", http.MethodGet, "/projects/proj_1/role_assignments/asgn_1", ""},
	{"role assignment delete", http.MethodDelete, "/projects/proj_1/role_assignments/asgn_1", ""},
	{"role assignment query", http.MethodPost, "/projects/proj_1/role_assignments/query", `{}`},
	{"users query", http.MethodPost, "/projects/proj_1/users/query", `{}`},
	{"teams query", http.MethodPost, "/projects/proj_1/teams/query", `{}`},
	{"team get", http.MethodGet, "/projects/proj_1/teams/team_1", ""},
	{"user create", http.MethodPost, "/projects/proj_1/users", `{}`},
	{"user get", http.MethodGet, "/projects/proj_1/users/user_1", ""},
	{"user passkeys", http.MethodGet, "/projects/proj_1/users/user_1/passkeys", ""},
	{"user patch", http.MethodPatch, "/projects/proj_1/users/user_1", `{"attributes":{"nickname":"x"}}`},
	{"user delete", http.MethodDelete, "/projects/proj_1/users/user_1", ""},
	{"team create", http.MethodPost, "/projects/proj_1/teams", `{"name":"x"}`},
	{"team update", http.MethodPatch, "/projects/proj_1/teams/team_1", `{"name":"x"}`},
	{"schemas list", http.MethodGet, "/projects/proj_1/schemas", ""},
	{"schema get", http.MethodGet, "/projects/proj_1/schemas/schema_1", ""},
	{"flow definitions list", http.MethodGet, "/projects/proj_1/flow_definitions", ""},
	{"flow definition get", http.MethodGet, "/projects/proj_1/flow_definitions/fdef_1", ""},
	{"branding list", http.MethodGet, "/projects/proj_1/branding", ""},
	{"branding get", http.MethodGet, "/projects/proj_1/branding/brand_1", ""},
	{"connections query", http.MethodPost, "/projects/proj_1/connections/query", `{}`},
	{"connection get", http.MethodGet, "/projects/proj_1/connections/idp_1", ""},
	{"releases list", http.MethodGet, "/projects/proj_1/releases", ""},
	{"release get", http.MethodGet, "/projects/proj_1/releases/rel_1", ""},
	{"deployments list", http.MethodGet, "/projects/proj_1/deployments", ""},
	{"deployment get", http.MethodGet, "/projects/proj_1/deployments/dep_1", ""},
	{"deployment create", http.MethodPost, "/projects/proj_1/deployments", `{"release_id":"rel_1","targets":["primary"]}`},
	{"deployment rollback", http.MethodPost, "/projects/proj_1/deployments/dep_1/rollback", `{}`},
	{"release revoke", http.MethodPost, "/projects/proj_1/releases/rel_1/revoke", ""},
}

func TestOgenErrorHandlerDualSchemeInvalidCookieStaysCredentialNeutral(t *testing.T) {
	t.Parallel()

	const want = `{"code":"auth.unauthorized","message":"The request lacks valid authentication credentials."}`
	for _, op := range []api.OperationName{
		api.CreateRoleAssignmentOperation,
		api.GetRoleAssignmentOperation,
		api.DeleteRoleAssignmentOperation,
		api.QueryRoleAssignmentsOperation,
		api.QueryUsersOperation,
		api.QueryTeamsOperation,
		api.SearchOperation,
		api.SearchProjectOperation,
		api.GetTeamOperation,
		api.CreateUserOperation,
		api.GetUserOperation,
		api.UpdateUserOperation,
		api.DeleteUserOperation,
		api.CreateTeamOperation,
		api.UpdateTeamOperation,
		api.ListSchemasOperation,
		api.GetSchemaOperation,
		api.ListFlowDefinitionsOperation,
		api.GetFlowDefinitionOperation,
		api.ListBrandingOperation,
		api.GetBrandingOperation,
		api.QueryConnectionsOperation,
		api.GetConnectionOperation,
		api.ListReleasesOperation,
		api.GetReleaseOperation,
		api.ListDeploymentsOperation,
		api.GetDeploymentOperation,
		api.CreateDeploymentOperation,
		api.RollbackDeploymentOperation,
		api.RevokeReleaseOperation,
	} {
		require.False(t, sessionCookieOperations[op], "%s must stay off the session-only 401 rewrite", op)
	}

	for _, tc := range dualSchemeRequests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), rawCookie).Return(nil, domain.ErrInvalidToken())
			srv := newErrorHandlerTestServer(t, tokenService)

			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawCookie})
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.JSONEq(t, want, rec.Body.String())
		})
	}
}

func TestOgenErrorHandlerAnonymousSessionOnDualSchemeStays401(t *testing.T) {
	t.Parallel()

	const want = `{"code":"auth.unauthorized","message":"The request lacks valid authentication credentials."}`

	for _, tc := range dualSchemeRequests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			token := &domain.Token{
				ProjectID: "project-1",
				TokenID:   "token-1",
				Type:      domain.TokenTypeSessionToken,
				SessionID: new("session-1"),
			}
			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), rawCookie).Return(token, nil)
			srv := newErrorHandlerTestServer(t, tokenService)

			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawCookie})
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.JSONEq(t, want, rec.Body.String())
		})
	}
}

func TestDomainErrorDetailsOmitsDiagnostics(t *testing.T) {
	t.Parallel()

	details := domainErrorDetails(domain.ErrInternal(errors.New("pq: secret driver detail")))

	require.Equal(t, api.ErrorCode("internal"), details.Code)
	require.Equal(t, "An unexpected error occurred.", details.Message)
	require.False(t, details.Details.Set, "parent/location diagnostics must not be serialized")
}

// A transaction that exhausted its abort retries is transient, so the caller
// needs a status that says "retry", not the 500 it used to get.
func TestErrorResponseUnavailableIs503(t *testing.T) {
	t.Parallel()

	got := errorResponse(domain.ErrUnavailable().WithParent(errors.New("transaction aborted")))

	require.Equal(t, http.StatusServiceUnavailable, got.StatusCode)
	require.Equal(t, api.ErrorCode("unavailable"), got.Response.Code)
}

func TestErrorResponseInternalStays500(t *testing.T) {
	t.Parallel()

	got := errorResponse(domain.ErrInternal(errors.New("boom")))

	require.Equal(t, http.StatusInternalServerError, got.StatusCode,
		"only transient failures may claim 503")
}

func TestDomainErrorDetails_requestInvalidField(t *testing.T) {
	t.Parallel()

	details := domainErrorDetails(
		domain.ErrRequestInvalid().
			WithMessage(`invalid value for field "age"`).
			WithDetails(domain.RequestInvalidFieldDetails{Field: "age"}),
	)

	require.Equal(t, api.ErrorCode("req.invalid"), details.Code)
	require.Equal(t, `invalid value for field "age"`, details.Message)
	require.True(t, details.Details.Set)
	require.JSONEq(t, `{"field":"age"}`, string(details.Details.Value["details"]))
	_, hasParent := details.Details.Value["parent"]
	require.False(t, hasParent, "parent must stay off when FullErrorInResponse is false")
}

func TestDomainErrorDetails_fullErrorInResponseComposesWithProducerDetails(t *testing.T) {
	// Mutates package-global FullErrorInResponse; must not run parallel with
	// other tests that assume the default (false).
	prev := FullErrorInResponse.Load()
	FullErrorInResponse.Store(true)
	t.Cleanup(func() { FullErrorInResponse.Store(prev) })

	details := domainErrorDetails(
		domain.ErrRequestInvalid().
			WithMessage(`invalid value for field "age"`).
			WithDetails(domain.RequestInvalidFieldDetails{Field: "age"}).
			WithParent(errors.New("json: cannot unmarshal number")),
	)

	require.True(t, details.Details.Set)
	require.JSONEq(t, `{"field":"age"}`, string(details.Details.Value["details"]))
	require.Contains(t, string(details.Details.Value["parent"]), "json: cannot unmarshal number")
}

// bodyFieldPaths turns ogen's nested validation failures into the dotted
// paths the decode error names, without any of the leaf error text.
func TestBodyFieldPathsOfAValidationFailure(t *testing.T) {
	t.Parallel()

	nested := &validate.Error{Fields: []validate.FieldError{
		{Name: "connection", Error: &validate.Error{Fields: []validate.FieldError{
			{Name: "slug", Error: errors.New("pattern mismatch")},
			{Name: "oidc", Error: &validate.Error{Fields: []validate.FieldError{
				{Name: "client_secret", Error: errors.New("secret value leaks here")},
			}}},
		}}},
	}}
	wrapped := &ogenerrors.DecodeRequestError{Err: fmt.Errorf("validate: %w", nested)}

	require.Equal(t, []string{"connection.slug", "connection.oidc.client_secret"}, bodyFieldPaths("", wrapped))
	require.Nil(t, bodyFieldPaths("", &ogenerrors.DecodeRequestError{Err: errors.New("unexpected end of JSON input")}))
}

// asOgenDecodes fails a body as ogen's request decoder does: decoding wrapped
// in the body's error and joined with the closers' (none failed), validation
// after it wrapped as "validate", and either wrapped in the request's error.
func asOgenDecodes(t *testing.T, body string, into interface {
	Decode(*jx.Decoder) error
	Validate() error
},
) error {
	t.Helper()
	err := into.Decode(jx.DecodeStr(body))
	if err != nil {
		err = errors.Join(&ogenerrors.DecodeBodyError{ContentType: "application/json", Body: []byte(body), Err: err}, nil)
	} else if err = into.Validate(); err != nil {
		err = fmt.Errorf("validate: %w", err)
	}
	require.Error(t, err, "%s decodes and validates", body)
	return &ogenerrors.DecodeRequestError{Err: err}
}

// A body that would not decode is refused naming the field it got wrong,
// whatever it got wrong, so a client that sent it without reading its schema
// (an agent, from a tool that lists the body without one) can fix it.
func TestBodyFieldPathsNameWhatABodyGotWrong(t *testing.T) {
	t.Parallel()
	application := func() interface {
		Decode(*jx.Decoder) error
		Validate() error
	} {
		return &api.CreateApplicationRequest{}
	}
	for _, tt := range []struct {
		name string
		body string
		want []string
	}{
		{name: "a value of the wrong type", body: `{"application":{"slug":"shop","name":5,"clients":[]}}`, want: []string{"application.name"}},
		{name: "an object where a string goes", body: `{"application":{"slug":"shop","name":{"a":1},"clients":[]}}`, want: []string{"application.name"}},
		{name: "a field missing below the top", body: `{"application":{"slug":"shop"}}`, want: []string{"application.name", "application.clients"}},
		{name: "a field the body has no property for", body: `{"application":{"slug":"shop","name":"Shop","clients":[],"nmae":"Shop"}}`, want: []string{"application.nmae"}},
		{name: "a wrong value inside a list", body: `{"application":{"slug":"shop","name":"Shop","clients":[{"slug":5}]}}`, want: []string{"application.clients.slug"}},
		{name: "a field missing at the top", body: `{}`, want: []string{"application"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, bodyFieldPaths("", asOgenDecodes(t, tt.body, application())))
		})
	}

	t.Run("a value of the wrong type at the top", func(t *testing.T) {
		t.Parallel()
		require.Equal(t, []string{"limit"}, bodyFieldPaths("", asOgenDecodes(t, `{"limit":"ten"}`, &api.QueryUsersRequest{})))
	})
	t.Run("a value validation refuses after decoding", func(t *testing.T) {
		t.Parallel()
		require.Equal(t, []string{"limit"}, bodyFieldPaths("", asOgenDecodes(t, `{"limit":1000}`, &api.QueryUsersRequest{})))
	})
	t.Run("nothing, for a body that is no JSON", func(t *testing.T) {
		t.Parallel()
		require.Nil(t, bodyFieldPaths("", asOgenDecodes(t, `{"application":`, application())))
	})
	t.Run("a name and never a value", func(t *testing.T) {
		t.Parallel()
		err := asOgenDecodes(t, `{"application":{"slug":"shop","name":["s3cr3t-value-xyz"],"clients":[]}}`, application())
		require.Contains(t, err.Error(), "decode field", "ogen's own text says where it failed")
		require.Equal(t, []string{"application.name"}, bodyFieldPaths("", err))
	})
	t.Run("not a key too long to be a name", func(t *testing.T) {
		t.Parallel()
		key := strings.Repeat("k", maxFieldName+1)
		err := asOgenDecodes(t, `{"application":{"slug":"shop","name":"Shop","clients":[],"`+key+`":1}}`, application())
		require.Equal(t, []string{"application"}, bodyFieldPaths("", err))
	})
}

// A body whose oneOf could not pick its variant is refused naming the
// discriminator the operation's document reads, at the top of the body or
// below it, wherever its value was missing, no string or no variant's.
func TestInvalidRequestFieldsNameTheDiscriminator(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		operation string
		body      string
		into      interface {
			Decode(*jx.Decoder) error
			Validate() error
		}
		want []string
	}{
		{name: "an empty body", operation: "evaluatePolicy", body: `{}`, into: &api.EvaluatePolicyRequest{}, want: []string{"policy"}},
		{name: "no variant's value", operation: "evaluatePolicy", body: `{"policy":"s3cr3t-value-xyz"}`, into: &api.EvaluatePolicyRequest{}, want: []string{"policy"}},
		{name: "a value that is no string", operation: "evaluatePolicy", body: `{"policy":5}`, into: &api.EvaluatePolicyRequest{}, want: []string{"policy"}},
		{name: "another operation's discriminator", operation: "createInvitation", body: `{}`, into: &api.CreateInvitationRequest{}, want: []string{"type"}},
		{name: "a discriminator below the top, in a list", operation: "buildRelease", body: `{"bundle":{"schemas":[{"title":"x"}]}}`, into: &api.BuildReleaseRequest{}, want: []string{"bundle.schemas.kind"}},
		{name: "nothing invented for an operation whose document names none", operation: "", body: `{}`, into: &api.EvaluatePolicyRequest{}, want: nil},
		{name: "not the discriminator of a body that is no JSON", operation: "evaluatePolicy", body: `{"policy":"sign_up","input":`, into: &api.EvaluatePolicyRequest{}, want: nil},
		{name: "not the discriminator of a body cut short below the top", operation: "buildRelease", body: `{"bundle":{"schemas":[{"kind":"user","title":`, into: &api.BuildReleaseRequest{}, want: []string{"bundle.schemas"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := asOgenDecodes(t, tt.body, tt.into)
			var decode *ogenerrors.DecodeRequestError
			require.ErrorAs(t, err, &decode)
			decode.OperationContext.ID = tt.operation
			require.Equal(t, tt.want, invalidRequestFields(err))
		})
	}
}

// The document names every discriminator a request body declares, at the
// path bodyFieldPaths spells it with.
func TestBodyDiscriminatorsReadTheDocument(t *testing.T) {
	t.Parallel()
	found := bodyDiscriminators()
	require.Equal(t, map[string]string{"": "policy", "facts.completed_factors.payload": "method"}, found["evaluatePolicy"])
	require.Equal(t, map[string]string{"": "policy"}, found["publishPolicy"])
	require.Equal(t, map[string]string{"": "kind"}, found["publishSchema"])
	require.Equal(t, map[string]string{"": "type"}, found["createInvitation"])
	require.Equal(t, map[string]string{"bundle.schemas": "kind", "bundle.policies": "policy"}, found["buildRelease"])
}

// unmappedClientCodes are the codes errorResponse answers with 500 only because
// no mapper lists them, though they are not server faults: they can be caused
// by client input or a caller's mistake. A service span keeps status Unset for
// them. Map such a code to its 4xx when it reaches a handler, then drop it here.
var unmappedClientCodes = map[string]bool{
	"att.sso_state_invalid":            true,
	"auth.csrf_invalid":                true,
	"authreq.code_invalid":             true,
	"authreq.code_not_issued":          true,
	"authreq.code_verifier_invalid":    true,
	"authreq.code_verifier_missing":    true,
	"authreq.code_verifier_unexpected": true,
	"authreq.redirect_uri_mismatch":    true,
	"authreq.resource_mismatch":        true,
	"claim.session_expired":            true,
	"claim.session_not_active":         true,
	"claim.session_wrong_project":      true,
	"clientdoc.invalid":                true,
	"clientdoc.not_admitted":           true,
	"clientdoc.unavailable":            true,
	"enc_key.no_replacement_key":       true,
	"enc_key.not_found":                true,
	"conn.endpoint_cleartext":          true,
	"conn.endpoints_partial":           true,
	"conn.protocol_block_missing":      true,
	"conn.scopes_missing_openid":       true,
	"refresh.scope_not_granted":        true,
	"refresh.token_invalid":            true,
	"tkn.invalid":                      true,
	"tkn.invalid_tknid":                true,
	"tkn.revoked":                      true,
	"user.password_invalid":            true,
}

// serverFaultStatus is the status each server-fault code is answered with.
// A code missing here is answered with a 500.
var serverFaultStatus = map[string]int{
	domain.ErrNotImplemented().Code:      http.StatusNotImplemented,
	domain.ErrUnavailable().Code:         http.StatusServiceUnavailable,
	domain.ErrPlatformUnavailable().Code: http.StatusServiceUnavailable,
}

// TestErrorResponse_serverFaultsAre5xx keeps the HTTP status and
// domain.IsServerFault, which a service span reads, from drifting apart: every
// code in the generated error catalog that gets a 5xx must be a server fault,
// or be listed in unmappedClientCodes.
func TestErrorResponse_serverFaultsAre5xx(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("../../api/openapi/components/schemas/errors/*.yaml")
	require.NoError(t, err)
	require.NotEmpty(t, files, "the generated error catalog is missing")
	constRe := regexp.MustCompile(`(?m)^\s+const: (\S+)$`)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		m := constRe.FindSubmatch(raw)
		require.NotNil(t, m, "no code in %s", file)
		code := string(m[1])

		// The parent carries another server-fault code, so a status read from
		// the parent instead of the body code fails here.
		e := domain.Error{Code: code, Parent: domain.ErrUnavailable()}
		resp := errorResponse(e)
		is5xx := resp.StatusCode >= http.StatusInternalServerError
		switch {
		case domain.IsServerFault(e):
			require.Equal(t, api.ErrorCode(code), resp.Response.Code)
			want, ok := serverFaultStatus[code]
			if !ok {
				want = http.StatusInternalServerError
			}
			require.Equal(t, want, resp.StatusCode, "%s is a server fault answered with the wrong status", code)
		case unmappedClientCodes[code]:
			require.True(t, is5xx, "%s is mapped now: remove it from unmappedClientCodes", code)
		default:
			require.False(t, is5xx, "%s gets a 5xx: add it to the server faults in internal/domain/error.go, or map it to a 4xx", code)
		}
	}
}

// A CSRF refusal is logged as the error the check returned, not a fresh one
// built in the error handler, so its cause and origin stay on the line. The
// body keeps the stable code and message.
func TestOgenErrorHandlerLogsTheCSRFErrorItWasGiven(t *testing.T) {
	records := recordLogs(t)
	err := &ogenerrors.SecurityError{
		Security: "SessionCookie",
		Err:      domain.ErrAuthCSRFInvalid().WithParent(errors.New("origin mismatch")),
	}
	rec := httptest.NewRecorder()
	OgenErrorHandler(0)(t.Context(), rec, httptest.NewRequest(http.MethodPost, "/projects/proj_1/teams", nil), err)

	require.Equal(t, http.StatusForbidden, rec.Code)
	want := domain.ErrAuthCSRFInvalid()
	require.JSONEq(t, fmt.Sprintf(`{"code":%q,"message":%q}`, want.Code, want.Message), rec.Body.String())
	require.Len(t, records(), 1)
	require.Equal(t, "origin mismatch", records()[0]["error"].(map[string]any)["parent"])
}

// A security handler that cannot reach a decision (the CSRF request state is
// missing because WithCSRFRequest is not wired) is a server fault: 500, not
// the 401 a refused credential gets.
func TestOgenErrorHandlerSecurityInternalErrorIs500(t *testing.T) {
	t.Parallel()
	err := &ogenerrors.SecurityError{
		Security: "SessionCookie",
		Err:      domain.ErrInternal(errors.New("WithCSRFRequest is not wired")),
	}
	rec := httptest.NewRecorder()
	OgenErrorHandler(0)(t.Context(), rec, httptest.NewRequest(http.MethodPost, "/projects/proj_1/teams", nil), err)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.JSONEq(t, `{"code":"internal","message":"An unexpected error occurred."}`, rec.Body.String())
}

// Attributes failing the user schema keep their own code inside the server,
// but answer as request validation does: req.invalid with the stable message
// and the failing field paths, never the validator text.
func TestErrorResponseUserAttributesInvalidIsRequestInvalid(t *testing.T) {
	t.Parallel()

	_, validationErr := domain.NewCreateUser(domain.CreateUserParams{
		ProjectID:  "proj_1",
		SchemaURL:  "https://example.test/schema.json",
		Schema:     []byte(`{"type": "object", "required": ["country"], "properties": {"age": {"type": "integer"}, "country": {"type": "string"}}}`),
		Attributes: map[string]any{"age": "secret-value"},
	})
	require.ErrorIs(t, validationErr, domain.ErrUserAttributesInvalid(nil))

	got := errorResponse(userAttributesRequestInvalid(validationErr))

	require.Equal(t, http.StatusBadRequest, got.StatusCode)
	require.Equal(t, api.ErrorCode(domain.ErrRequestInvalid().Code), got.Response.Code)
	require.Equal(t, domain.ErrRequestInvalid().Message, got.Response.Message)
	body, err := got.Response.MarshalJSON()
	require.NoError(t, err)
	require.JSONEq(t, `{"code":"req.invalid","message":`+fmt.Sprintf("%q", domain.ErrRequestInvalid().Message)+
		`,"details":{"details":{"fields":["attributes.age","attributes.country"]}}}`, string(body))
	require.NotContains(t, string(body), "secret-value")

	// Outside the /users endpoints no request body carries attributes, so a
	// flow answers the failure as before.
	flow := errorResponse(validationErr)
	require.Equal(t, http.StatusBadRequest, flow.StatusCode)
	require.Equal(t, api.ErrorCode(domain.ErrUserInvalid().Code), flow.Response.Code)
	require.Equal(t, "user is not valid according to schema", flow.Response.Message)
	require.False(t, flow.Response.Details.Set)
}

// The domain names attributes by key; the API names them by their path from
// the request body, and a failure on the document itself names attributes.
func TestErrorResponseUserAttributesAreNamedByBodyPath(t *testing.T) {
	t.Parallel()

	conflict := errorResponse(domain.ErrUserAlreadyExists().WithDetails(domain.UserAttributesDetails{Keys: []domain.AttributeKey{"email"}}))
	require.Equal(t, http.StatusConflict, conflict.StatusCode)
	require.Equal(t, api.ErrorCode(domain.ErrUserAlreadyExists().Code), conflict.Response.Code)
	require.JSONEq(t, `{"fields":["attributes.email"]}`, string(conflict.Response.Details.Value["details"]))

	invalid := errorResponse(userAttributesRequestInvalid(domain.ErrUserAttributesInvalid(nil).
		WithDetails(domain.UserAttributesDetails{Keys: []domain.AttributeKey{"", "address.zip"}})))
	require.Equal(t, http.StatusBadRequest, invalid.StatusCode)
	require.JSONEq(t, `{"fields":["attributes","attributes.address.zip"]}`, string(invalid.Response.Details.Value["details"]))
}

// A schema failure that names no attributes has no fields to report, so it is
// answered as a schema failure, never as req.invalid with an empty list.
func TestErrorResponseUserAttributesInvalidWithoutKeysStaysUserInvalid(t *testing.T) {
	t.Parallel()

	got := errorResponse(userAttributesRequestInvalid(domain.ErrUserAttributesInvalid(nil)))
	require.Equal(t, http.StatusBadRequest, got.StatusCode)
	require.Equal(t, api.ErrorCode(domain.ErrUserInvalid().Code), got.Response.Code)
	require.False(t, got.Response.Details.Set)
}

// A credential IntrospectToken refuses is a 401; an introspection the server
// could not finish keeps the status of its fault: 503 for a token store that is
// unavailable, 501 for one that does not implement the read, and 500 for the
// rest, an unclassified error included. Answering any of them with 401 would
// tell every SDK its session is dead, and they clear the session cookie on a
// 401.
func TestOgenErrorHandlerIntrospectionFailure(t *testing.T) {
	t.Parallel()

	const (
		internal          = `{"code":"internal","message":"An unexpected error occurred."}`
		unavailable       = `{"code":"unavailable","message":"The service could not complete the request right now. Try again."}`
		notImplemented    = `{"code":"not_implemented","message":"This feature is not implemented yet."}`
		sessionRefused    = `{"code":"auth.unauthorized","message":"Missing or invalid session token."}`
		credentialRefused = `{"code":"auth.unauthorized","message":"The request lacks valid authentication credentials."}`
	)
	storeDown := domain.ErrInternal(errors.New("connection refused")).WithMessage("failed to read token record")
	storeUnavailable := domain.ErrUnavailable().WithParent(errors.New("retry budget spent"))
	keyUnwrapFailed := domain.ErrDecryptionFailed(errors.New("bad master key"))
	unclassified := errors.New("connection refused")

	for _, tc := range []struct {
		name       string
		method     string
		path       string
		bearer     bool
		err        error
		wantStatus int
		wantBody   string
	}{
		{"session me, token store down", http.MethodGet, "/projects/proj_1/sessions/me", false, storeDown, http.StatusInternalServerError, internal},
		{"session me, token store unavailable", http.MethodGet, "/projects/proj_1/sessions/me", false, storeUnavailable, http.StatusServiceUnavailable, unavailable},
		{"session me, token store not implemented", http.MethodGet, "/projects/proj_1/sessions/me", false, domain.ErrNotImplemented(), http.StatusNotImplemented, notImplemented},
		{"session me, key unwrap failed", http.MethodGet, "/projects/proj_1/sessions/me", false, keyUnwrapFailed, http.StatusInternalServerError, internal},
		{"session me, unclassified error", http.MethodGet, "/projects/proj_1/sessions/me", false, unclassified, http.StatusInternalServerError, internal},
		{"session me, revoked token", http.MethodGet, "/projects/proj_1/sessions/me", false, domain.ErrTokenRevoked(), http.StatusUnauthorized, sessionRefused},
		{"session me, invalid token", http.MethodGet, "/projects/proj_1/sessions/me", false, domain.ErrInvalidToken(), http.StatusUnauthorized, sessionRefused},
		{"user me, token store down", http.MethodGet, "/projects/proj_1/users/me", false, storeDown, http.StatusInternalServerError, internal},
		{"dual-scheme cookie, token store down", http.MethodGet, "/projects/proj_1/teams/team_1", false, storeDown, http.StatusInternalServerError, internal},
		{"dual-scheme cookie, token store unavailable", http.MethodGet, "/projects/proj_1/teams/team_1", false, storeUnavailable, http.StatusServiceUnavailable, unavailable},
		{"dual-scheme cookie, revoked token", http.MethodGet, "/projects/proj_1/teams/team_1", false, domain.ErrTokenRevoked(), http.StatusUnauthorized, credentialRefused},
		{"bearer, token store down", http.MethodGet, "/projects/proj_1/teams/team_1", true, storeDown, http.StatusInternalServerError, internal},
		{"bearer, token store unavailable", http.MethodGet, "/projects/proj_1/teams/team_1", true, storeUnavailable, http.StatusServiceUnavailable, unavailable},
		{"bearer, token store not implemented", http.MethodGet, "/projects/proj_1/teams/team_1", true, domain.ErrNotImplemented(), http.StatusNotImplemented, notImplemented},
		{"bearer, unclassified error", http.MethodGet, "/projects/proj_1/teams/team_1", true, unclassified, http.StatusInternalServerError, internal},
		{"bearer, revoked token", http.MethodGet, "/projects/proj_1/teams/team_1", true, domain.ErrTokenRevoked(), http.StatusUnauthorized, credentialRefused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), rawBearer).Return(nil, tc.err)
			srv := newErrorHandlerTestServer(t, tokenService)

			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.bearer {
				req.Header.Set("Authorization", "Bearer "+rawBearer)
			} else {
				req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawBearer})
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			require.Equal(t, tc.wantStatus, rec.Code)
			require.JSONEq(t, tc.wantBody, rec.Body.String())
		})
	}
}

// A credential whose JWE header names a key the server could never have
// sealed with is refused as a credential (401), never looked up. The key store
// here fails every lookup the way Postgres does for a kid with a NUL byte
// (SQLSTATE 22021), so a header that reached the lookup would answer 500 and
// let an anonymous request make every authenticated endpoint report an outage.
func TestOgenErrorHandlerMalformedCredentialHeader(t *testing.T) {
	t.Parallel()

	const (
		internal          = `{"code":"internal","message":"An unexpected error occurred."}`
		sessionRefused    = `{"code":"auth.unauthorized","message":"Missing or invalid session token."}`
		credentialRefused = `{"code":"auth.unauthorized","message":"The request lacks valid authentication credentials."}`
		mintedKid         = "enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"
	)

	for _, tc := range []struct {
		name       string
		header     string
		wantStatus int
	}{
		{"nul byte in kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"a\u0000b"}`, http.StatusUnauthorized},
		{"invalid utf-8 in kid", "{\"alg\":\"A256GCMKW\",\"enc\":\"A256GCM\",\"kid\":\"enc_key_\xff\xfe\"}", http.StatusUnauthorized},
		{"over-long kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"enc_key_` + strings.Repeat("A", 4096) + `"}`, http.StatusUnauthorized},
		{"unknown kid format", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"key-1"}`, http.StatusUnauthorized},
		{"unsupported enc", `{"alg":"A256GCMKW","enc":"A128CBC-HS256","kid":"` + mintedKid + `"}`, http.StatusUnauthorized},
		{"unsupported alg", `{"alg":"dir","enc":"A256GCM","kid":"` + mintedKid + `"}`, http.StatusUnauthorized},
		{"well-formed header, key store down", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"` + mintedKid + `"}`, http.StatusInternalServerError},
	} {
		// Each names its project (ADR 104 §5), so it is refused for its key.
		header := strings.Replace(tc.header, "{", `{"zitadel_project":"proj_1",`, 1)
		credential := base64.RawURLEncoding.EncodeToString([]byte(header)) + ".key.iv.ciphertext.tag"

		for _, scheme := range []struct {
			name    string
			path    string
			bearer  bool
			refused string
		}{
			{"session me", "/projects/proj_1/sessions/me", false, sessionRefused},
			{"bearer", "/projects/proj_1/teams/team_1", true, credentialRefused},
		} {
			t.Run(scheme.name+", "+tc.name, func(t *testing.T) {
				t.Parallel()
				mock := gomock.NewController(t)
				keys := mocks.NewMockKeyService(mock)
				keys.EXPECT().GetCrypter(gomock.Any(), gomock.Any(), gomock.Any()).
					Return(nil, domain.ErrInternal(errors.New("invalid byte sequence for encoding \"UTF8\": 0x00 (SQLSTATE 22021)"))).
					AnyTimes()
				srv := newErrorHandlerTestServer(t, service.NewTokenService(keys, nil))

				req := httptest.NewRequest(http.MethodGet, scheme.path, nil)
				if scheme.bearer {
					req.Header.Set("Authorization", "Bearer "+credential)
				} else {
					req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: credential})
				}
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, req)

				want := scheme.refused
				if tc.wantStatus == http.StatusInternalServerError {
					want = internal
				}
				require.Equal(t, tc.wantStatus, rec.Code)
				require.JSONEq(t, want, rec.Body.String())
			})
		}
	}
}

// errorStubHandler answers GET /livez with err, or panics with panicValue.
type errorStubHandler struct {
	api.UnimplementedHandler
	err        error
	panicValue any
}

func (h errorStubHandler) GetLive(context.Context) (api.GetLiveRes, error) {
	if h.panicValue != nil {
		panic(h.panicValue)
	}
	return nil, h.err
}

// serveAndRecordLogs serves req the way the production chain does (WithRecover
// around the generated server, ogen's operation id middleware, a request
// logger that carries the request id, as WithLogging sets it) and returns the
// response and every record logged while serving it (see recordLogs). Not
// parallel: it changes globals.
// It also returns the operation id the holder ends with, which the request
// line reads.
func serveAndRecordLogs(t *testing.T, h api.Handler, tokenService service.TokenService, req *http.Request) (*httptest.ResponseRecorder, []map[string]any, string) {
	t.Helper()
	records := recordLogs(t)

	srv, err := api.NewServer(h, NewSecurityHandler(tokenService),
		api.WithErrorHandler(OgenErrorHandler(0)),
		api.WithMiddleware(middleware.AddOperationIdToContext()),
	)
	require.NoError(t, err)

	ctx := middleware.WithRequestIDContext(req.Context(), "req_1")
	ctx = zlog.WithLoggingContext(ctx, slog.Default().With("request_id", "req_1"))
	ctx = middleware.WithOperationIDContext(ctx, "")
	rec := httptest.NewRecorder()
	WithRecover(srv).ServeHTTP(rec, req.WithContext(ctx))
	operationID, _ := middleware.GetOperationIDContext(ctx)
	return rec, records(), operationID
}

// recordLogs points slog.Default, which every logger lookup without a request
// logger falls back to, at a JSON recorder, and returns a function reading
// back every record logged so far. Not parallel: it changes globals.
func recordLogs(t *testing.T) func() []map[string]any {
	t.Helper()
	defaultLogger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(defaultLogger) })

	var logs bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))

	return func() []map[string]any {
		var records []map[string]any
		for line := range bytes.Lines(logs.Bytes()) {
			var record map[string]any
			require.NoError(t, json.Unmarshal(line, &record))
			records = append(records, record)
		}
		return records
	}
}

// enableErrorOrigins turns on location and stack capture for the errors the
// test builds, and turns it off again afterwards.
func enableErrorOrigins(t *testing.T) {
	t.Helper()
	errreport.EnableLocation(true)
	errreport.EnableStack(true)
	t.Cleanup(func() {
		errreport.EnableLocation(false)
		errreport.EnableStack(false)
	})
}

// A handler error answered with a 5xx is logged once, at Error, with the
// request and operation it failed and where it was raised.
func TestOgenErrorHandlerLogsServerFaultOnce(t *testing.T) {
	enableErrorOrigins(t)
	rec, records, operationID := serveAndRecordLogs(t, errorStubHandler{err: errors.New("disk on fire")}, nil,
		httptest.NewRequest(http.MethodGet, "/livez", nil))

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Len(t, records, 1)
	record := records[0]
	require.Equal(t, "ERROR", record["level"])
	require.Equal(t, "api error", record["msg"])
	require.Equal(t, "getLive", operationID)
	require.Equal(t, "req_1", record["request_id"])
	logged, ok := record["error"].(map[string]any)
	require.True(t, ok, "error must be logged as a group: %v", record["error"])
	require.Equal(t, "internal", logged["code"])
	require.Equal(t, "An unexpected error occurred.", logged["message"])
	require.Equal(t, "disk on fire", logged["parent"])
	require.NotEmpty(t, logged["reportLocation"])
	require.NotEmpty(t, logged["stackTrace"])
}

// A handler error answered with a 4xx is logged once, at Info, with its code,
// message and cause but without the location and stack it captured.
func TestOgenErrorHandlerLogsClientErrorAtInfo(t *testing.T) {
	enableErrorOrigins(t)
	err := domain.ErrProjectNotFound().WithParent(errors.New("no rows in result set"))
	rec, records, _ := serveAndRecordLogs(t, errorStubHandler{err: err}, nil,
		httptest.NewRequest(http.MethodGet, "/livez", nil))

	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Len(t, records, 1)
	require.Equal(t, "INFO", records[0]["level"])
	requireBriefError(t, records[0], err.Code, err.Message, "no rows in result set")
}

// requireBriefError asserts the record logs the error without its location
// and stack, as every line below Error level does.
func requireBriefError(t *testing.T, record map[string]any, code, message, parent string) {
	t.Helper()
	logged, ok := record["error"].(map[string]any)
	require.True(t, ok, "error must be logged as a group: %v", record["error"])
	require.Equal(t, code, logged["code"])
	require.Equal(t, message, logged["message"])
	require.Contains(t, logged["parent"], parent)
	require.NotContains(t, logged, "stackTrace")
}

// A body ogen cannot decode is logged as a body decode failure, without
// ogen's reason, which can quote the input. The client body keeps the stable
// message.
func TestOgenErrorHandlerLogsDecodeKind(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/projects", strings.NewReader(`{"name":`))
	req.Header.Set("Content-Type", "application/json")
	rec, records, operationID := serveAndRecordLogs(t, errorStubHandler{}, nil, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"code":"req.invalid","message":`+fmt.Sprintf("%q", domain.ErrRequestInvalid().Message)+`}`, rec.Body.String())
	require.Len(t, records, 1)
	require.Equal(t, "INFO", records[0]["level"])
	require.Equal(t, "createProject", operationID, "ogen fails before its middleware names the operation")
	logged := records[0]["error"].(map[string]any)
	require.Equal(t, "req.invalid", logged["code"])
	require.Equal(t, "decode body", logged["parent"])
}

// ogen's validation text can quote the rejected value, and a body can hold a
// secret: the log names the rejected field, never the value.
func TestOgenErrorHandlerLogOmitsRejectedValue(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/projects",
		strings.NewReader(`{"name":"p","origins":[{"pattern":"https://a.example","kind":"s3cr3t-value-xyz"}]}`))
	req.Header.Set("Content-Type", "application/json")
	rec, records, _ := serveAndRecordLogs(t, errorStubHandler{}, nil, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), `"fields":["origins.[0].kind"]`)
	require.Len(t, records, 1)
	logged, err := json.Marshal(records[0]["error"])
	require.NoError(t, err)
	require.NotContains(t, string(logged), "s3cr3t-value-xyz")
	require.Contains(t, string(logged), "origins.[0].kind")
}

// Details are for the client: the log line never carries them.
func TestOgenErrorHandlerLogOmitsDetails(t *testing.T) {
	err := domain.ErrUserAlreadyExists().WithDetails(domain.UserAttributesDetails{Keys: []domain.AttributeKey{"email"}})
	rec, records, _ := serveAndRecordLogs(t, errorStubHandler{err: err}, nil,
		httptest.NewRequest(http.MethodGet, "/livez", nil))

	require.Equal(t, http.StatusConflict, rec.Code)
	require.Contains(t, rec.Body.String(), "attributes.email")
	require.Len(t, records, 1)
	line, marshalErr := json.Marshal(records[0])
	require.NoError(t, marshalErr)
	require.NotContains(t, string(line), `"details"`)
	require.NotContains(t, string(line), "email")
}

// A security handler that could not decide is logged once, at Error, with
// the cause that kept it from deciding.
func TestOgenErrorHandlerLogsSecurityInternalErrorOnce(t *testing.T) {
	mock := gomock.NewController(t)
	tokenService := mocks.NewMockTokenService(mock)
	tokenService.EXPECT().IntrospectToken(gomock.Any(), rawBearer).
		Return(nil, domain.ErrInternal(errors.New("connection refused")).WithMessage("failed to read token record"))
	req := httptest.NewRequest(http.MethodGet, "/projects/proj_1/sessions/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawBearer})

	rec, records, operationID := serveAndRecordLogs(t, errorStubHandler{}, tokenService, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.JSONEq(t, `{"code":"internal","message":"An unexpected error occurred."}`, rec.Body.String())
	require.Len(t, records, 1)
	record := records[0]
	require.Equal(t, "ERROR", record["level"])
	require.Equal(t, "api error", record["msg"])
	require.Equal(t, "getMySession", operationID)
	logged := record["error"].(map[string]any)
	require.Equal(t, "internal", logged["code"])
	require.Equal(t, "failed to read token record", logged["message"])
	require.Equal(t, "connection refused", logged["parent"])
}

// A request the client gave up on is logged at Warn, not as a server fault,
// though it still answers 500, whatever error its going away caused. A
// canceled error on a live request stays an Error, and so does a request
// net/http ended at the server's write deadline. Only the Error line carries
// the location and stack.
func TestOgenErrorHandlerLogsClientCancelAtWarn(t *testing.T) {
	for _, tc := range []struct {
		name      string
		cause     error
		canceled  bool
		wantLevel string
	}{
		{"client gone while the body is written", fmt.Errorf("write response: %w", &net.OpError{Op: "write", Net: "tcp", Err: errors.New("broken pipe")}), true, "WARN"},
		{"canceled error on a live request", fmt.Errorf("query projects: %w", context.Canceled), false, "ERROR"},
		{"server write deadline", fmt.Errorf("write response: %w", &net.OpError{Op: "write", Net: "tcp", Err: os.ErrDeadlineExceeded}), true, "ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enableErrorOrigins(t)
			err := domain.ErrInternal(tc.cause)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			rec, records, _ := serveAndRecordLogs(t, errorStubHandler{err: err}, nil,
				httptest.NewRequestWithContext(ctx, http.MethodGet, "/livez", nil))

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			require.Len(t, records, 1)
			require.Equal(t, tc.wantLevel, records[0]["level"])
			if tc.wantLevel == "WARN" {
				requireBriefError(t, records[0], err.Code, err.Message, "broken pipe")
			} else {
				require.Contains(t, records[0]["error"], "stackTrace")
			}
		})
	}
}

// A line below Error level carries the location but no stack in any mode. A
// text or JSON handler reads the error through its log value; GCP error
// reporting builds a report from any `error` attribute and reads the stack
// through the error's interfaces, at every level. A 5xx keeps both.
func TestLogAPIErrorBriefLinesCarryNoStackInGCPMode(t *testing.T) {
	enableErrorOrigins(t)
	notFound := domain.ErrProjectNotFound().WithParent(errors.New("no rows in result set"))
	internal := domain.ErrInternal(errors.New("disk on fire"))

	t.Run("plain mode", func(t *testing.T) {
		logged := loggedErrorValue(t, logAPIErrorRecord(t, notFound)).Resolve()
		require.Equal(t, slog.KindGroup, logged.Kind())
		var keys []string
		for _, attr := range logged.Group() {
			keys = append(keys, attr.Key)
		}
		require.ElementsMatch(t, []string{"code", "message", "parent", "reportLocation"}, keys)
	})

	t.Run("gcp mode", func(t *testing.T) {
		errreport.GCPReporting(true)
		t.Cleanup(func() { errreport.GCPReporting(false) })

		brief := gcpReport(t, logAPIErrorRecord(t, notFound))
		require.Contains(t, brief, notFound.Message)
		require.NotContains(t, brief, "goroutine")
		require.NotContains(t, brief, "unsupported type")

		require.Contains(t, gcpReport(t, logAPIErrorRecord(t, internal)), "goroutine")
	})
}

// logAPIErrorRecord returns the record the API error sink writes, before any
// handler resolves its values.
func logAPIErrorRecord(t *testing.T, err domain.Error) slog.Record {
	t.Helper()
	var records []slog.Record
	errlog.Log(zlog.WithLoggingContext(t.Context(), slog.New(recordingHandler{records: &records})), err)
	require.Len(t, records, 1)
	return records[0]
}

func loggedErrorValue(t *testing.T, record slog.Record) slog.Value {
	t.Helper()
	var logged slog.Value
	record.Attrs(func(a slog.Attr) bool {
		if a.Key == zlog.ErrorAttributeKey {
			logged = a.Value
		}
		return true
	})
	return logged
}

// gcpReport is what the GCP error reporting handler writes for record.
func gcpReport(t *testing.T, record slog.Record) string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, sloggcp.NewErrorReportingHandler(&out, nil).Handle(t.Context(), record))
	return out.String()
}

// recordingHandler keeps every record as logged, before any handler
// resolves its values.
type recordingHandler struct{ records *[]slog.Record }

func (h recordingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h recordingHandler) Handle(_ context.Context, r slog.Record) error {
	*h.records = append(*h.records, r.Clone())
	return nil
}

func (h recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h recordingHandler) WithGroup(string) slog.Handler { return h }

// newRouterTestServer is newErrorHandlerTestServer with the answers to a path
// or method no operation takes, as the server mounts them (ADR 076).
func newRouterTestServer(t *testing.T, home *errorpage.Link) *api.Server {
	t.Helper()
	srv, err := api.NewServer(&Handler{}, NewSecurityHandler(nil),
		api.WithErrorHandler(OgenErrorHandler(0)),
		api.WithNotFound(OgenNotFound(home)),
		api.WithMethodNotAllowed(OgenMethodNotAllowed),
	)
	require.NoError(t, err)
	return srv
}

// A path no operation matches answers a program with the envelope, so a client
// can tell a path this server lacks from a server that is not a Zitadel API,
// and a person with the error page.
func TestOgenNotFound(t *testing.T) {
	t.Parallel()
	srv := newRouterTestServer(t, &errorpage.Link{Label: "Open the console", Href: "/ui/console/"})

	for _, accept := range []string{"", "*/*", "application/json"} {
		t.Run("accept "+accept, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "/no-such-path", nil)
			if accept != "" {
				req.Header.Set("Accept", accept)
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			require.Equal(t, http.StatusNotFound, rec.Code)
			require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			require.Equal(t, "Accept", rec.Header().Get("Vary"))
			require.JSONEq(t, `{"code":"req.not_found","message":"No API operation matches this path."}`, rec.Body.String())
		})
	}

	t.Run("a browser navigation", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/no-such-path", nil)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNotFound, rec.Code)
		require.Equal(t, "text/html; charset=utf-8", rec.Header().Get("Content-Type"))
		require.Equal(t, "Accept", rec.Header().Get("Vary"))
		require.Contains(t, rec.Body.String(), `<h1 class="error-title">Page not found</h1>`)
		require.Contains(t, rec.Body.String(), `href="/ui/console/"`)
	})

	t.Run("a form post", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/no-such-path", nil)
		req.Header.Set("Accept", "text/html")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNotFound, rec.Code)
		require.JSONEq(t, `{"code":"req.not_found","message":"No API operation matches this path."}`, rec.Body.String())
	})
}

// A path the API defines answers the envelope for a method its operations do
// not take, with the methods they do, while a CORS preflight keeps ogen's 204.
func TestOgenMethodNotAllowed(t *testing.T) {
	t.Parallel()
	srv := newRouterTestServer(t, nil)

	t.Run("wrong method", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodDelete, "/livez", nil)
		// A path the API defines is an API URL, browser or not.
		req.Header.Set("Accept", "text/html")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
		require.Equal(t, "GET", rec.Header().Get("Allow"))
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.JSONEq(t, `{"code":"req.method_not_allowed","message":"The operations at this path do not accept this method."}`, rec.Body.String())
	})

	t.Run("CORS preflight", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodOptions, "/livez", nil)
		req.Header.Set("Access-Control-Request-Method", "GET")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Equal(t, "GET", rec.Header().Get("Access-Control-Allow-Methods"))
		require.Empty(t, rec.Header().Get("Allow"))
		require.Empty(t, rec.Body.String())
	})
}

// A parameter that will not decode is named in details, as a body field is,
// so the req.invalid message never points at details that are not there.
func TestOgenErrorHandlerNamesTheInvalidParameter(t *testing.T) {
	t.Parallel()
	mock := gomock.NewController(t)
	tokenService := mocks.NewMockTokenService(mock)
	tokenService.EXPECT().IntrospectToken(gomock.Any(), rawBearer).
		Return(&domain.Token{Type: domain.TokenTypeProjectToken, ProjectID: "proj_1"}, nil)
	srv := newErrorHandlerTestServer(t, tokenService)

	req := httptest.NewRequest(http.MethodGet, "/projects/proj_1/users/123", nil)
	req.Header.Set("Authorization", "Bearer "+rawBearer)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t,
		`{"code":"req.invalid","message":"The request is invalid and fails base validation (missing required fields, wrong types, failed regex, etc.). Check the details for more information.","details":{"details":{"fields":["user_id"]}}}`,
		rec.Body.String(),
	)
}

// The log names the parameter that will not decode, never its value. Not
// parallel: serveAndRecordLogs changes globals.
func TestOgenErrorHandlerLogsTheInvalidParameterName(t *testing.T) {
	mock := gomock.NewController(t)
	tokenService := mocks.NewMockTokenService(mock)
	tokenService.EXPECT().IntrospectToken(gomock.Any(), rawBearer).
		Return(&domain.Token{Type: domain.TokenTypeProjectToken, ProjectID: "proj_1"}, nil)

	req := httptest.NewRequest(http.MethodGet, "/projects/proj_1/users/s3cr3t-value-xyz", nil)
	req.Header.Set("Authorization", "Bearer "+rawBearer)
	rec, records, _ := serveAndRecordLogs(t, errorStubHandler{}, tokenService, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), `"fields":["user_id"]`)
	require.Len(t, records, 1)
	logged := records[0]["error"].(map[string]any)
	require.Equal(t, "decode params: fields user_id", logged["parent"])
	line, err := json.Marshal(logged)
	require.NoError(t, err)
	require.NotContains(t, string(line), "s3cr3t-value-xyz")
}

func TestInvalidRequestFields(t *testing.T) {
	t.Parallel()

	param := &ogenerrors.DecodeParamsError{Err: &ogenerrors.DecodeParamError{
		Name: "user_id", In: "path", Err: errors.New(`pattern "^user_" does not match "123"`),
	}}
	require.Equal(t, []string{"user_id"}, invalidRequestFields(param))

	body := &ogenerrors.DecodeRequestError{Err: &validate.Error{Fields: []validate.FieldError{
		{Name: "attributes", Error: &validate.Error{Fields: []validate.FieldError{{Name: "email", Error: errors.New("required")}}}},
	}}}
	require.Equal(t, []string{"attributes.email"}, invalidRequestFields(body))

	require.Nil(t, invalidRequestFields(&ogenerrors.DecodeRequestError{Err: errors.New("unexpected end of JSON input")}))
}

// A busy hashing limiter is answered as "try again shortly", not as a fault of
// the server or of the client's input.
func TestErrorResponsePasswordHashingBusyIs429(t *testing.T) {
	t.Parallel()

	got := errorResponse(domain.ErrUserPasswordHashingBusy().WithParent(errors.New("no slot")))

	require.Equal(t, http.StatusTooManyRequests, got.StatusCode)
	require.Equal(t, api.ErrorCode("user.password_hashing_busy"), got.Response.Code)
	require.False(t, domain.IsServerFault(domain.ErrUserPasswordHashingBusy()), "a service span must not end in error for it")
}

// A token refused for a scope it lacks is told so in the bearer challenge
// (RFC 6750 §3.1), or in DPoP's when it came with a proof, beside the body. No other refusal carries that challenge.
func TestOgenErrorHandlerChallengesForAnInsufficientScope(t *testing.T) {
	t.Parallel()
	serve := func(err error) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		OgenErrorHandler(time.Second)(t.Context(), rec, httptest.NewRequest(http.MethodGet, "/", nil), err)
		return rec
	}

	rec := serve(&ogenerrors.SecurityError{Err: domain.ErrAuthScopeInsufficient()})
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, `Bearer error="insufficient_scope"`, rec.Header().Get("WWW-Authenticate"))
	require.Contains(t, rec.Body.String(), `"auth.scope_insufficient"`)

	bound := httptest.NewRecorder()
	OgenErrorHandler(time.Second)(withProof(t, dpoptest.NewKey(t), "token"), bound, httptest.NewRequest(http.MethodGet, "/", nil),
		&ogenerrors.SecurityError{Err: domain.ErrAuthScopeInsufficient()})
	require.Equal(t, http.StatusForbidden, bound.Code)
	require.Equal(t, []string{`DPoP error="insufficient_scope", error_description="the token lacks a scope the operation needs", algs="ES256 EdDSA"`},
		bound.Header().Values("WWW-Authenticate"), "in the scheme the token came in")

	for name, err := range map[string]error{
		"a failed CSRF check": &ogenerrors.SecurityError{Err: domain.ErrAuthCSRFInvalid()},
		"no credential":       &ogenerrors.SecurityError{Err: ogenerrors.ErrSecurityRequirementIsNotSatisfied},
		"a missing resource":  domain.ErrUserNotFound(),
	} {
		require.Empty(t, serve(err).Header().Get("WWW-Authenticate"), name)
	}
}

// A token refused for its proof, or for the key it is bound to, is told why
// in the challenge RFC 9449 §7.1 gives and in the body, on every operation: a
// client that signs proofs cannot fix one without the reason.
func TestOgenErrorHandlerChallengesForARefusedProof(t *testing.T) {
	t.Parallel()
	for _, operation := range []api.OperationName{api.QueryUsersOperation, api.GetMyUserOperation} {
		rec := httptest.NewRecorder()
		OgenErrorHandler(time.Second)(t.Context(), rec, httptest.NewRequest(http.MethodGet, "/", nil), &ogenerrors.SecurityError{
			Name:     operation,
			Security: "OAuth2",
			Err:      &dpop.Error{Code: dpop.CodeInvalidProof, Description: "the proof has no jti"},
		})
		require.Equal(t, http.StatusUnauthorized, rec.Code, operation)
		require.Equal(t, []string{
			"Bearer",
			`DPoP error="invalid_dpop_proof", error_description="the proof has no jti", algs="ES256 EdDSA"`,
		}, rec.Header().Values("WWW-Authenticate"), operation)
		require.Contains(t, rec.Body.String(), `"auth.unauthorized"`, operation)
		require.Contains(t, rec.Body.String(), "The access token was refused: the proof has no jti", operation)
	}
}

// The password-hashing busy 429 carries Retry-After: the wait in whole
// seconds, rounded and floored at minRetryAfter. A 503 carries a short one. The outermost domain code
// decides, so a wrapped busy error still gets it and a fault that wraps one
// does not.
func TestOgenErrorHandlerRetryAfter(t *testing.T) {
	t.Parallel()
	serve := func(wait time.Duration, err error) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		OgenErrorHandler(wait)(t.Context(), rec, httptest.NewRequest(http.MethodPut, "/", nil), err)
		return rec
	}
	busy := domain.ErrUserPasswordHashingBusy()

	t.Run("a busy 429 tells the wait in whole seconds, rounded and floored", func(t *testing.T) {
		t.Parallel()
		for wait, want := range map[time.Duration]string{
			10 * time.Second:        "10",
			1500 * time.Millisecond: "2",
			1200 * time.Millisecond: "1",
			0:                       "1",
			10 * time.Millisecond:   "1",
			400 * time.Millisecond:  "1",
		} {
			rec := serve(wait, busy)
			require.Equal(t, http.StatusTooManyRequests, rec.Code, wait)
			require.Equal(t, want, rec.Header().Get("Retry-After"), wait)
		}
	})

	t.Run("a wrapped busy error still gets it", func(t *testing.T) {
		t.Parallel()
		rec := serve(time.Second, fmt.Errorf("verify: %w", busy))
		require.Equal(t, http.StatusTooManyRequests, rec.Code)
		require.Equal(t, "1", rec.Header().Get("Retry-After"))
	})

	t.Run("a fault that wraps a busy error does not", func(t *testing.T) {
		t.Parallel()
		rec := serve(time.Second, domain.ErrInternal(busy))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		require.Empty(t, rec.Header().Get("Retry-After"))
	})

	t.Run("a 503 tells the client to retry shortly", func(t *testing.T) {
		t.Parallel()
		rec := serve(time.Second, domain.ErrUnavailable())
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		require.Equal(t, unavailableRetryAfter, rec.Header().Get("Retry-After"))
	})

	t.Run("other errors are left alone", func(t *testing.T) {
		t.Parallel()
		rec := serve(time.Second, domain.ErrRequestInvalid())
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Empty(t, rec.Header().Get("Retry-After"))
	})
}

// TestEveryErrorTheContractListsIsAnsweredWithItsStatus holds the contract to
// the server: every error code the contract lists under an HTTP status code is
// one the error mapping answers with that status. The generator writes the
// contract from the mapping's source, so this catches a mapping it read wrong.
func TestEveryErrorTheContractListsIsAnsweredWithItsStatus(t *testing.T) {
	var document struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Responses map[string]contractResponse `json:"responses"`
			Schemas   map[string]contractSchema   `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&document))

	checked := 0
	for path, methods := range document.Paths {
		for method, raw := range methods {
			var operation struct {
				OperationID string                      `json:"operationId"`
				Responses   map[string]contractResponse `json:"responses"`
			}
			if json.Unmarshal(raw, &operation) != nil || operation.OperationID == "" {
				continue
			}
			for key, response := range operation.Responses {
				status, err := strconv.Atoi(key)
				if err != nil || status < 400 {
					continue
				}
				if response.Ref != "" {
					response = document.Components.Responses[strings.TrimPrefix(response.Ref, "#/components/responses/")]
				}
				for _, code := range contractCodes(response, document.Components.Schemas) {
					answered, _, _ := apiError(domain.Error{Code: code, Message: "m"})
					require.Equal(t, status, answered, "%s %s (%s) lists %s under %d", method, path, operation.OperationID, code, status)
					checked++
				}
			}
		}
	}
	require.NotZero(t, checked, "the contract lists no error code under a status")
}

// contractResponse is a response of the bundled contract, as far as the error
// codes it lists go.
type contractResponse struct {
	Ref     string `json:"$ref"`
	Content map[string]struct {
		Schema contractSchema `json:"schema"`
	} `json:"content"`
}

// contractSchema is a schema of the bundled contract, as far as the error code
// it fixes goes.
type contractSchema struct {
	Ref        string           `json:"$ref"`
	OneOf      []contractSchema `json:"oneOf"`
	AllOf      []contractSchema `json:"allOf"`
	Properties struct {
		Code struct {
			Const string `json:"const"`
		} `json:"code"`
	} `json:"properties"`
}

// contractCodes is the error codes a response's body fixes: one for a schema
// that fixes a code, each of a oneOf's for a union, none for a body that
// leaves the code open.
func contractCodes(response contractResponse, schemas map[string]contractSchema) []string {
	var codes []string
	var walk func(schema contractSchema)
	walk = func(schema contractSchema) {
		if schema.Ref != "" {
			walk(schemas[strings.TrimPrefix(schema.Ref, "#/components/schemas/")])
			return
		}
		if schema.Properties.Code.Const != "" {
			codes = append(codes, schema.Properties.Code.Const)
		}
		for _, member := range schema.OneOf {
			walk(member)
		}
		for _, part := range schema.AllOf {
			walk(part)
		}
	}
	for _, media := range response.Content {
		walk(media.Schema)
	}
	return codes
}
