package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

const testPlatformProject = "proj_platform"

// operatorScope is the Console session of a user homed in the platform
// project, as HandleSessionCookie mints it (ADR 075).
var operatorScope = ScopeContext{
	ProjectID:         testPlatformProject,
	PrincipalType:     domain.AuthzPrincipalTypeUser,
	PrincipalID:       "user_op",
	PlatformProjectID: testPlatformProject,
}

func TestHandleSessionCookie_PlatformProject(t *testing.T) {
	t.Parallel()

	scopeOf := func(t *testing.T, handler *SecurityHandler, tokens *servicemocks.MockTokenService, homeProjectID string) ScopeContext {
		t.Helper()
		tokens.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(&domain.Token{
			ProjectID: homeProjectID,
			TokenID:   "token-1",
			UserID:    "user-1",
			Type:      domain.TokenTypeSessionToken,
			SessionID: new("session-1"),
		}, nil)
		ctx, err := handler.HandleSessionCookie(safeRequestContext(t), api.GetMySessionOperation, api.SessionCookie{APIKey: "raw-cookie"})
		require.NoError(t, err)
		scope, ok := GetScopeContext(ctx)
		require.True(t, ok)
		return scope
	}

	t.Run("a session homed in the platform project carries it", func(t *testing.T) {
		t.Parallel()
		tokens := servicemocks.NewMockTokenService(gomock.NewController(t))
		handler := NewSecurityHandler(tokens).WithPlatformProject(testPlatformProject)
		assert.Equal(t, testPlatformProject, scopeOf(t, handler, tokens, testPlatformProject).PlatformProjectID)
	})

	t.Run("a session homed anywhere else does not", func(t *testing.T) {
		t.Parallel()
		tokens := servicemocks.NewMockTokenService(gomock.NewController(t))
		handler := NewSecurityHandler(tokens).WithPlatformProject(testPlatformProject)
		assert.Empty(t, scopeOf(t, handler, tokens, "proj_customer").PlatformProjectID)
	})

	t.Run("without a platform project nobody does", func(t *testing.T) {
		t.Parallel()
		tokens := servicemocks.NewMockTokenService(gomock.NewController(t))
		assert.Empty(t, scopeOf(t, NewSecurityHandler(tokens), tokens, testPlatformProject).PlatformProjectID)
	})

	t.Run("a project secret of the platform project never does", func(t *testing.T) {
		t.Parallel()
		tokens := servicemocks.NewMockTokenService(gomock.NewController(t))
		tokens.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(&domain.Token{
			ProjectID: testPlatformProject,
			TokenID:   "token-1",
			Type:      domain.TokenTypeProjectToken,
			Scope:     []string{"project.write", "project.read"},
		}, nil)
		handler := NewSecurityHandler(tokens).WithPlatformProject(testPlatformProject)
		ctx, err := handler.HandleOAuth2(t.Context(), api.QueryProjectsOperation, api.OAuth2{Token: "raw-bearer"})
		require.NoError(t, err)
		scope, ok := GetScopeContext(ctx)
		require.True(t, ok)
		assert.Empty(t, scope.PlatformProjectID)
	})
}

func TestCheckProjectAccess_PlatformAdmin(t *testing.T) {
	t.Parallel()

	request := func(t *testing.T, scope ScopeContext) context.Context {
		t.Helper()
		return WithScopeContext(audit.WithActorSlot(t.Context()), scope)
	}

	t.Run("an operator is allowed where no grant reaches, and the request is marked", func(t *testing.T) {
		t.Parallel()
		var asked []domain.AuthzPlatformCheckParams
		stmts := stubAuthzStmts{allowCheck: new(false), foothold: new(false), operator: true, operatorAsked: &asked}
		ctx := request(t, operatorScope)

		require.NoError(t, requireProjectAccess(ctx, stmts, "proj_customer", projectAccess, opWrite))
		assert.Equal(t, []domain.AuthzPlatformCheckParams{{
			PlatformProjectID: testPlatformProject,
			UserID:            "user_op",
			ObjectType:        "project",
			Relation:          "editor",
		}}, asked)

		ev := audit.FromContext(ctx, domain.EventTypeRoleAssignmentCreated, domain.EventCategoryAdmin)
		assert.JSONEq(t, `{"authorization":{"path":"platform_admin","actor_home_project_id":"proj_platform"}}`, string(ev.Metadata))
	})

	t.Run("a deleted project is not found, and its events stay readable", func(t *testing.T) {
		t.Parallel()
		stmts := stubAuthzStmts{allowCheck: new(false), foothold: new(false), operator: true, deleted: []string{"proj_deleted"}}
		ctx := request(t, operatorScope)

		assertDomainCode(t, requireProjectAccess(ctx, stmts, "proj_deleted", projectAccess, opRead), domain.ErrProjectNotFound().Code)
		assertDomainCode(t, requireProjectAccess(ctx, stmts, "proj_deleted", projectAccess, opDelete), domain.ErrProjectNotFound().Code)
		_, _, err := requireProjectListAccess(ctx, stmts, "proj_deleted", userAccess, domain.ResourceKindUser)
		assertDomainCode(t, err, userAccess.readMiss().Code)
		_, err = checkEventsAccess(ctx, stmts, "proj_deleted")
		require.NoError(t, err)
	})

	t.Run("the mark reaches events without the request middleware's slot", func(t *testing.T) {
		t.Parallel()
		stmts := stubAuthzStmts{allowCheck: new(false), foothold: new(false), operator: true}
		// The security handler stamps the actor; no request middleware ran.
		ctx := WithScopeContext(audit.WithActorContext(t.Context(), audit.ActorContext{ProjectID: testPlatformProject}), operatorScope)

		require.NoError(t, requireProjectAccess(ctx, stmts, "proj_customer", projectAccess, opWrite))
		ev := audit.FromContext(ctx, domain.EventTypeProjectUpdated, domain.EventCategoryEntity)
		assert.JSONEq(t, `{"authorization":{"path":"platform_admin","actor_home_project_id":"proj_platform"}}`, string(ev.Metadata))
	})

	t.Run("a grant is not marked", func(t *testing.T) {
		t.Parallel()
		stmts := stubAuthzStmts{allowCheck: new(true), foothold: new(true), operator: true}
		ctx := request(t, operatorScope)

		require.NoError(t, requireProjectAccess(ctx, stmts, "proj_customer", projectAccess, opRead))
		assert.Nil(t, audit.AuthorizationFromContext(ctx))
	})

	t.Run("anyone else keeps the ordinary miss", func(t *testing.T) {
		t.Parallel()
		stmts := stubAuthzStmts{allowCheck: new(false), foothold: new(false)}
		ctx := request(t, operatorScope)

		err := requireProjectAccess(ctx, stmts, "proj_customer", projectAccess, opRead)
		assertDomainCode(t, err, domain.ErrProjectNotFound().Code)
		assert.Nil(t, audit.AuthorizationFromContext(ctx))
	})

	t.Run("a session homed elsewhere never reaches the operator path", func(t *testing.T) {
		t.Parallel()
		var asked []domain.AuthzPlatformCheckParams
		stmts := stubAuthzStmts{allowCheck: new(false), foothold: new(false), operator: true, operatorAsked: &asked}
		customer := operatorScope
		customer.ProjectID = "proj_other"
		customer.PlatformProjectID = ""

		err := requireProjectAccess(request(t, customer), stmts, "proj_customer", projectAccess, opRead)
		assertDomainCode(t, err, domain.ErrProjectNotFound().Code)
		assert.Empty(t, asked)
	})
}

// insertedEvents receives what a request buffer writes.
type insertedEvents chan *domain.Event

func (c insertedEvents) InsertEvents(_ context.Context, events []*domain.Event) error {
	for _, ev := range events {
		c <- ev
	}
	return nil
}

// requestEventMetadata is the metadata of the request.api event of a request
// whose handler does do.
func requestEventMetadata(t *testing.T, do func(ctx context.Context)) domain.EventMetadata {
	t.Helper()
	ins := make(insertedEvents, 1)
	buf := audit.NewRequestBuffer(ins, audit.RequestBufferConfig{BatchSize: 1, Capacity: 1})
	t.Cleanup(buf.Close)
	audit.WithRequestEventMiddleware(buf, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		do(audit.WithActorContext(r.Context(), audit.ActorContext{ProjectID: testPlatformProject}))
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	var meta domain.EventMetadata
	require.NoError(t, json.Unmarshal((<-ins).Metadata, &meta))
	return meta
}

// TestCheckAccess_NamesTheTargetProject: a request is an event of its caller's
// project, and names the one it acted on when that is another.
func TestCheckAccess_NamesTheTargetProject(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		stmts       stubAuthzStmts
		pathProject string
		projectID   string
		want        string
	}{
		{"by a grant", stubAuthzStmts{allowCheck: new(true), foothold: new(true)}, "proj_customer", "proj_customer", "proj_customer"},
		{"as a platform admin", stubAuthzStmts{allowCheck: new(false), foothold: new(false), operator: true}, "proj_customer", "proj_customer", "proj_customer"},
		{"refused, on a project the caller may know", stubAuthzStmts{allowCheck: new(false), foothold: new(true)}, "proj_customer", "proj_customer", "proj_customer"},
		{"not on a project hidden from the caller", stubAuthzStmts{allowCheck: new(false), foothold: new(false)}, "proj_customer", "proj_customer", ""},
		{"not on the caller's own project", stubAuthzStmts{allowCheck: new(true), foothold: new(true)}, testPlatformProject, testPlatformProject, ""},
		{"not on a project the path does not name", stubAuthzStmts{allowCheck: new(true), foothold: new(true)}, "", "proj_customer", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			meta := requestEventMetadata(t, func(ctx context.Context) {
				if tc.pathProject != "" {
					ctx = withPathProject(ctx, tc.pathProject)
				}
				_ = requireProjectAccess(WithScopeContext(ctx, operatorScope), tc.stmts, tc.projectID, projectAccess, opRead)
			})
			assert.Equal(t, tc.want, meta.TargetProjectID)
		})
	}
}

// gateStatements are a pool's statements that answer the access gate's
// questions with the stub, and no others.
type gateStatements struct {
	stubAuthzStmts
	otherStatements
}

type otherStatements struct{ service.AllStatements }

// TestRequestEvent_NamesTheTargetProject drives requests of a platform admin's
// session through the router, the security handler and the event middleware.
func TestRequestEvent_NamesTheTargetProject(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, method, target, body string }{
		{"in the path", http.MethodGet, "/projects/proj_customer", ""},
		{"named to a search", http.MethodPost, "/platform/search?project_id=proj_customer", `{"query":"a","types":["user"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			tokens := servicemocks.NewMockTokenService(ctrl)
			tokens.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(&domain.Token{
				ProjectID: testPlatformProject,
				TokenID:   "token-1",
				UserID:    "user_op",
				Type:      domain.TokenTypeSessionToken,
				SessionID: new("session-1"),
			}, nil).AnyTimes()
			pool := servicemocks.NewMockPool(ctrl)
			pool.EXPECT().Statements().Return(gateStatements{allowCheck: new(false), foothold: new(false), operator: true}).AnyTimes()
			projects := servicemocks.NewMockProjectService(ctrl)
			projects.EXPECT().Get(gomock.Any(), "proj_customer", gomock.Any()).Return(&domain.Project{ID: "proj_customer"}, nil).AnyTimes()
			srv, err := api.NewServer(&Handler{pool: service.NewPool(pool), projectService: projects},
				NewSecurityHandler(tokens).WithPlatformProject(testPlatformProject),
				api.WithErrorHandler(OgenErrorHandler(0)))
			require.NoError(t, err)

			ins := make(insertedEvents, 1)
			buf := audit.NewRequestBuffer(ins, audit.RequestBufferConfig{BatchSize: 1, Capacity: 1})
			t.Cleanup(buf.Close)
			req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "raw-cookie"})
			rec := httptest.NewRecorder()
			audit.WithRequestEventMiddleware(buf, WithCSRFRequest(withPathProjects(srv, "", testPlatformProject))).ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			ev := <-ins
			assert.Equal(t, testPlatformProject, ev.ProjectID)
			var meta domain.EventMetadata
			require.NoError(t, json.Unmarshal(ev.Metadata, &meta))
			assert.Equal(t, "proj_customer", meta.TargetProjectID)
		})
	}
}

// operatorHandler is a Handler whose statements answer the platform admin
// question with operator, and whose project service is projects.
func operatorHandler(t *testing.T, operator *bool) (Handler, *servicemocks.MockProjectService) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	if operator != nil {
		stmts.EXPECT().CheckPlatformAdmin(gomock.Any(), domain.AuthzPlatformCheckParams{
			PlatformProjectID: testPlatformProject,
			UserID:            "user_op",
			ObjectType:        "project",
			Relation:          "viewer",
		}).Return(*operator, nil)
	}
	projects := servicemocks.NewMockProjectService(ctrl)
	return Handler{pool: service.NewPool(pool), projectService: projects}, projects
}

func TestListMyProjects_PlatformAdmin(t *testing.T) {
	t.Parallel()

	session := func(t *testing.T, scope ScopeContext) context.Context {
		t.Helper()
		ctx := context.WithValue(audit.WithActorSlot(t.Context()), sessionTokenKey{}, &domain.Token{
			Type:      domain.TokenTypeSessionToken,
			ProjectID: scope.ProjectID,
			UserID:    scope.PrincipalID,
			SessionID: new("sess_1"),
			TokenID:   "tkn_1",
		})
		return WithScopeContext(ctx, scope)
	}
	listsEveryProject := func(t *testing.T, projects *servicemocks.MockProjectService, every bool) {
		t.Helper()
		page := &service.ListProjectsResponse{Projects: []*domain.Project{{ID: "proj_a"}}}
		if every {
			projects.EXPECT().ListEveryProject(gomock.Any(), gomock.Any()).Return(page, nil)
			return
		}
		projects.EXPECT().ListAuthorized(gomock.Any(), gomock.Any()).Return(page, nil)
	}
	marked := func(t *testing.T, ctx context.Context) bool {
		t.Helper()
		return audit.AuthorizationFromContext(ctx) != nil
	}

	t.Run("an operator's projects are every project, and the request is marked", func(t *testing.T) {
		t.Parallel()
		h, projects := operatorHandler(t, new(true))
		listsEveryProject(t, projects, true)
		ctx := session(t, operatorScope)

		res, err := h.ListMyProjects(ctx, api.ListMyProjectsParams{})
		require.NoError(t, err)
		resp, ok := res.(*api.ListMyProjectsResponseHeaders)
		require.True(t, ok, "got %T", res)
		assert.Len(t, resp.Response.Projects, 1)
		assert.True(t, marked(t, ctx))
	})

	t.Run("anyone else gets the projects they hold grants on", func(t *testing.T) {
		t.Parallel()
		h, projects := operatorHandler(t, new(false))
		listsEveryProject(t, projects, false)
		ctx := session(t, operatorScope)

		_, err := h.ListMyProjects(ctx, api.ListMyProjectsParams{})
		require.NoError(t, err)
		assert.False(t, marked(t, ctx))
	})

	t.Run("a user homed elsewhere is answered without asking", func(t *testing.T) {
		t.Parallel()
		h, projects := operatorHandler(t, nil)
		listsEveryProject(t, projects, false)
		customer := operatorScope
		customer.ProjectID = "proj_customer"
		customer.PlatformProjectID = ""

		_, err := h.ListMyProjects(session(t, customer), api.ListMyProjectsParams{})
		require.NoError(t, err)
	})

	// The search belongs to the one listing, not to the operator's: it reaches
	// the service whichever way the user reaches their projects.
	for _, tc := range []struct {
		name     string
		operator bool
	}{
		{"name_contains narrows an operator's projects", true},
		{"name_contains narrows anyone else's projects", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, projects := operatorHandler(t, new(tc.operator))
			searched := func(_ context.Context, req service.ListAuthorizedProjectsRequest) (*service.ListProjectsResponse, error) {
				assert.Equal(t, "acme", req.NameContains)
				return &service.ListProjectsResponse{}, nil
			}
			if tc.operator {
				projects.EXPECT().ListEveryProject(gomock.Any(), gomock.Any()).DoAndReturn(searched)
			} else {
				projects.EXPECT().ListAuthorized(gomock.Any(), gomock.Any()).DoAndReturn(searched)
			}

			_, err := h.ListMyProjects(session(t, operatorScope), api.ListMyProjectsParams{
				NameContains: api.NewOptString("acme"),
			})
			require.NoError(t, err)
		})
	}
}
