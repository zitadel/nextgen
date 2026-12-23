package service_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// refResolverStub implements service.UserRefResolver and records the
// resolution inputs so tests can assert which users were hydrated.
type refResolverStub struct {
	resolveFunc  func(context.Context, string, []string) (map[string]domain.UserRef, error)
	gotProjectID string
	gotUserIDs   []string
}

func (s *refResolverStub) ResolveUserRefs(ctx context.Context, projectID string, userIDs []string) (map[string]domain.UserRef, error) {
	s.gotProjectID, s.gotUserIDs = projectID, userIDs
	if s.resolveFunc == nil {
		panic("unexpected refs.ResolveUserRefs call")
	}
	return s.resolveFunc(ctx, projectID, userIDs)
}

// ResolveRefsForUsers satisfies the widened port; the session service
// resolves by id only, so any call here is a test failure.
func (s *refResolverStub) ResolveRefsForUsers(context.Context, string, []*domain.User) (map[string]domain.UserRef, error) {
	panic("unexpected refs.ResolveRefsForUsers call")
}

func sessionConfigForTest() service.SessionConfig {
	return service.SessionConfig{DefaultTTL: time.Hour, MaxTTL: 24 * time.Hour}
}

func newMockedSessionService(t *testing.T, refs service.UserRefResolver, cfg service.SessionConfig) (service.SessionService, *servicemocks.MockAllStatements) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().
		Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).
		AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	statements.EXPECT().InsertEvents(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	return service.NewSessionService(pool, refs, cfg), statements
}

func TestSessionService_Create(t *testing.T) {
	userAgent := &domain.UserAgent{
		ID: "ua-1",
		IP: "192.0.2.1",
		Info: map[string]any{
			"user_agent": "test",
		},
	}
	createdSession := &domain.Session{ID: "sess"}

	for _, tt := range []struct {
		name    string
		input   service.CreateSessionInput
		repoErr error
		wantID  string
		wantErr error
	}{
		{
			name: "returns created session",
			input: service.CreateSessionInput{
				ProjectID: "proj",
				UserAgent: userAgent,
			},
			wantID: createdSession.ID,
		},
		{
			name: "wraps repository error",
			input: service.CreateSessionInput{
				ProjectID: "proj",
			},
			repoErr: errors.New("boom"),
			wantErr: domain.ErrInternal(nil),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, statements := newMockedSessionService(t, &refResolverStub{}, sessionConfigForTest())
			statements.EXPECT().
				CreateSession(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, gotSession *domain.Session) error {
					if gotSession.ProjectID != tt.input.ProjectID {
						t.Fatalf("Create session.ProjectID = %q, want %q", gotSession.ProjectID, tt.input.ProjectID)
					}
					// NewSession clones the user agent, so compare by value, not identity.
					if !reflect.DeepEqual(gotSession.UserAgent, tt.input.UserAgent) {
						t.Fatalf("Create session.UserAgent = %+v, want %+v", gotSession.UserAgent, tt.input.UserAgent)
					}
					if gotSession.TimeToLive != domain.SessionAnonymousTTL {
						t.Fatalf("Create session.TimeToLive = %v, want %v", gotSession.TimeToLive, domain.SessionAnonymousTTL)
					}
					gotSession.ID = tt.wantID
					return tt.repoErr
				})

			got, err := svc.Create(t.Context(), tt.input)
			if tt.wantErr != nil {
				assertSessionResult(t, "Create", got, err, nil, tt.wantErr)
				return
			}
			if err != nil {
				t.Fatalf("Create returned error: %v", err)
			}
			if got == nil {
				t.Fatalf("Create returned nil session")
			}
			if got.ID != tt.wantID {
				t.Fatalf("Create session.ID = %q, want %q", got.ID, tt.wantID)
			}
		})
	}
}

func TestSessionService_Exchange(t *testing.T) {
	cfg := sessionConfigForTest()
	idempotencyKey := "retry-1"
	exchangedSession := &domain.Session{ProjectID: "proj", ID: "sess"}
	overrideTTL := 2 * time.Hour
	invalidZero := time.Duration(0)
	invalidAboveMax := cfg.MaxTTL + time.Second

	for _, tt := range []struct {
		name       string
		input      service.ExchangeInput
		wantTTL    time.Duration
		repoResult *domain.Session
		repoErr    error
		want       *domain.Session
		wantErr    error
	}{
		{
			name: "returns exchanged session with default ttl",
			input: service.ExchangeInput{
				ProjectID:      "proj",
				HandoffToken:   "handoff-token",
				IdempotencyKey: &idempotencyKey,
			},
			wantTTL:    cfg.DefaultTTL,
			repoResult: exchangedSession,
			want:       exchangedSession,
		},
		{
			name: "passes explicit ttl",
			input: service.ExchangeInput{
				ProjectID:    "proj",
				HandoffToken: "handoff-token",
				TTL:          &overrideTTL,
			},
			wantTTL:    overrideTTL,
			repoResult: exchangedSession,
			want:       exchangedSession,
		},
		{
			name: "rejects zero ttl",
			input: service.ExchangeInput{
				ProjectID:    "proj",
				HandoffToken: "handoff-token",
				TTL:          &invalidZero,
			},
			wantErr: domain.ErrSessionInvalidTTL(),
		},
		{
			name: "rejects ttl above max",
			input: service.ExchangeInput{
				ProjectID:    "proj",
				HandoffToken: "handoff-token",
				TTL:          &invalidAboveMax,
			},
			wantErr: domain.ErrSessionInvalidTTL(),
		},
		{
			name: "passes through invalid handoff token",
			input: service.ExchangeInput{
				ProjectID:    "proj",
				HandoffToken: "handoff-token",
			},
			repoErr: domain.ErrSessionInvalidHandoffToken(),
			wantErr: domain.ErrSessionInvalidHandoffToken(),
		},
		{
			name: "passes through exchange conflict",
			input: service.ExchangeInput{
				ProjectID:    "proj",
				HandoffToken: "handoff-token",
			},
			repoErr: domain.ErrSessionExchangeConflict(),
			wantErr: domain.ErrSessionExchangeConflict(),
		},
		{
			name: "wraps unexpected repository error",
			input: service.ExchangeInput{
				ProjectID:    "proj",
				HandoffToken: "handoff-token",
			},
			repoErr: errors.New("boom"),
			wantErr: domain.ErrInternal(nil),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, statements := newMockedSessionService(t, &refResolverStub{}, cfg)
			if tt.repoResult != nil || tt.repoErr != nil {
				statements.EXPECT().
					ExchangeSession(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					DoAndReturn(func(_ context.Context, projectID, handoffToken string, gotIdempotencyKey *string, gotTTL time.Duration, _ *domain.Session) (*domain.Session, string, error) {
						if projectID != tt.input.ProjectID {
							t.Fatalf("Exchange projectID = %q, want %q", projectID, tt.input.ProjectID)
						}
						if handoffToken != tt.input.HandoffToken {
							t.Fatalf("Exchange handoffToken = %q, want %q", handoffToken, tt.input.HandoffToken)
						}
						if gotIdempotencyKey != tt.input.IdempotencyKey {
							t.Fatalf("Exchange idempotencyKey = %p, want %p", gotIdempotencyKey, tt.input.IdempotencyKey)
						}
						if tt.wantErr == nil && gotTTL != tt.wantTTL {
							t.Fatalf("Exchange ttl = %v, want %v", gotTTL, tt.wantTTL)
						}
						return tt.repoResult, "", tt.repoErr
					})
			}

			got, err := svc.Exchange(t.Context(), tt.input)
			assertSessionResult(t, "Exchange", got, err, tt.want, tt.wantErr)
		})
	}
}

// exchangeEvents runs a handoff exchange that storage answers with session, and
// returns the events it wrote, by type.
func exchangeEvents(t *testing.T, ctx context.Context, session *domain.Session) map[domain.EventType]*domain.Event {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		})
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	statements.EXPECT().ExchangeSession(gomock.Any(), session.ProjectID, "handoff-token", gomock.Any(), gomock.Any(), gomock.Any()).
		Return(session, "", nil)
	written := map[domain.EventType]*domain.Event{}
	statements.EXPECT().InsertEvents(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, evs []*domain.Event) error {
			for _, ev := range evs {
				written[ev.EventType] = ev
			}
			return nil
		}).Times(1)
	svc := service.NewSessionService(pool, &refResolverStub{}, sessionConfigForTest())

	_, err := svc.Exchange(ctx, service.ExchangeInput{ProjectID: session.ProjectID, HandoffToken: "handoff-token"})
	require.NoError(t, err)
	for _, eventType := range []domain.EventType{domain.EventTypeSessionEstablished, domain.EventTypeAuthTokenIssued} {
		require.NotNil(t, written[eventType], "the exchange wrote no %s", eventType)
	}
	return written
}

// The exchange is a service call that names no flow. Its session, its token
// and its request event join the sign-in through the flow of the attempt the
// exchange consumed, which storage hands back on the session.
func TestSessionService_Exchange_StampsTheAttemptsFlow(t *testing.T) {
	userID := "user_1"
	ctx := audit.WithActorSlot(t.Context())
	written := exchangeEvents(t, ctx, &domain.Session{ProjectID: "proj", ID: "sess_1", TokenID: "tkn_1", UserID: &userID, FlowID: "flow_1"})

	for eventType, ev := range written {
		require.NotNil(t, ev.FlowID, "%s has no flow_id", eventType)
		assert.Equal(t, "flow_1", *ev.FlowID, "%s", eventType)
	}
	assert.Equal(t, "flow_1", middleware.CorrelationFromContext(ctx).Flow(), "the exchange's request event has no flow_id")
}

// The exchange is the app's call, made with its key. Both events it writes
// carry that key in token_id, where every event carries the credential its
// request presented; the token it mints is the token event's entity.
func TestSessionService_Exchange_KeepsTheCallersToken(t *testing.T) {
	userID := "user_1"
	caller := domain.EventActorTypeService
	ctx := audit.WithActorContext(t.Context(), audit.ActorContext{
		ProjectID: "proj", TokenID: "tkn_caller", ActorType: &caller, Authenticated: true,
	})
	written := exchangeEvents(t, ctx, &domain.Session{ProjectID: "proj", ID: "sess_1", TokenID: "tkn_minted", UserID: &userID, FlowID: "flow_1"})

	for eventType, ev := range written {
		assert.Equal(t, "tkn_caller", ev.TokenID, "%s token_id", eventType)
	}
	minted := written[domain.EventTypeAuthTokenIssued].EntityID
	require.NotNil(t, minted, "the token event names no token")
	assert.Equal(t, "tkn_minted", *minted)
}

func TestSessionService_Get(t *testing.T) {
	foundSession := &domain.Session{ProjectID: "proj", ID: "sess"}

	for _, tt := range []struct {
		name       string
		input      service.GetSessionInput
		repoResult *domain.Session
		repoErr    error
		want       *domain.Session
		wantErr    error
	}{
		{
			name: "returns session",
			input: service.GetSessionInput{
				ProjectID: "proj",
				SessionID: "sess",
			},
			repoResult: foundSession,
			want:       foundSession,
		},
		{
			name: "passes through not found",
			input: service.GetSessionInput{
				ProjectID: "proj",
				SessionID: "sess",
			},
			repoErr: domain.ErrSessionNotFound(),
			wantErr: domain.ErrSessionNotFound(),
		},
		{
			name: "wraps unexpected repository error",
			input: service.GetSessionInput{
				ProjectID: "proj",
				SessionID: "sess",
			},
			repoErr: errors.New("boom"),
			wantErr: domain.ErrInternal(nil),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, statements := newMockedSessionService(t, &refResolverStub{}, sessionConfigForTest())
			statements.EXPECT().
				GetSessionByID(gomock.Any(), gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, projectID, sessionID string) (*domain.Session, error) {
					if projectID != tt.input.ProjectID {
						t.Fatalf("Get projectID = %q, want %q", projectID, tt.input.ProjectID)
					}
					if sessionID != tt.input.SessionID {
						t.Fatalf("Get sessionID = %q, want %q", sessionID, tt.input.SessionID)
					}
					return tt.repoResult, tt.repoErr
				})

			got, err := svc.Get(t.Context(), tt.input)
			assertSessionResult(t, "Get", got, err, tt.want, tt.wantErr)
		})
	}
}

func TestSessionService_Get_UserIdentity(t *testing.T) {
	userID := "user-1"
	adaRef := domain.UserRef{
		UserID:             userID,
		Identifier:         "ada@example.com",
		IdentifierProperty: "email",
		Display:            "Ada Lovelace",
	}

	for _, tt := range []struct {
		name          string
		sessionUserID *string
		refs          map[string]domain.UserRef
		refErr        error
		wantUser      *domain.UserRef
		wantErr       error
	}{
		{
			name:          "resolves the linked user's ref",
			sessionUserID: &userID,
			refs:          map[string]domain.UserRef{userID: adaRef},
			wantUser:      &adaRef,
		},
		{
			name:          "skips anonymous sessions",
			sessionUserID: nil,
		},
		{
			// Missing users are absent from the resolution result (ADR 058
			// §4); the session renders with its user id only.
			name:          "tolerates a session that outlived its user",
			sessionUserID: &userID,
			refs:          map[string]domain.UserRef{},
		},
		{
			name:          "wraps resolution error",
			sessionUserID: &userID,
			refErr:        errors.New("boom"),
			wantErr:       domain.ErrInternal(nil),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			refs := &refResolverStub{}
			if tt.sessionUserID != nil {
				refs.resolveFunc = func(context.Context, string, []string) (map[string]domain.UserRef, error) {
					return tt.refs, tt.refErr
				}
			}

			svc, statements := newMockedSessionService(t, refs, sessionConfigForTest())
			statements.EXPECT().
				GetSessionByID(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(&domain.Session{ProjectID: "proj", ID: "sess", UserID: tt.sessionUserID}, nil)

			input := service.GetSessionInput{ProjectID: "proj", SessionID: "sess", WithUserIdentity: true}
			got, err := svc.Get(t.Context(), input)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Get err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Get returned error: %v", err)
			}
			if tt.wantUser == nil {
				if got.User != nil {
					t.Fatalf("Get session.User = %v, want nil", got.User)
				}
			} else if got.User == nil || *got.User != *tt.wantUser {
				t.Fatalf("Get session.User = %v, want %v", got.User, tt.wantUser)
			}
			if tt.sessionUserID == nil {
				return
			}
			if refs.gotProjectID != "proj" || !slices.Equal(refs.gotUserIDs, []string{userID}) {
				t.Fatalf("refs resolved with (%q, %v), want (%q, %v)", refs.gotProjectID, refs.gotUserIDs, "proj", []string{userID})
			}
		})
	}
}

func assertSessionResult(t *testing.T, operation string, got *domain.Session, err error, want *domain.Session, wantErr error) {
	t.Helper()

	if wantErr != nil {
		if !errors.Is(err, wantErr) {
			t.Fatalf("%s err = %v, want %v", operation, err, wantErr)
		}
		if got != nil {
			t.Fatalf("%s = %v, want nil on error", operation, got)
		}
		return
	}

	if err != nil {
		t.Fatalf("%s returned error: %v", operation, err)
	}
	if got != want {
		t.Fatalf("%s = %v, want %v", operation, got, want)
	}
}

func TestSessionService_List(t *testing.T) {
	t.Parallel()

	createdAt := time.Now().UTC().Truncate(time.Second)

	tests := []struct {
		name         string
		input        service.ListSessionInput
		result       *database.ListResult[*domain.Session]
		statementErr error
		wantErr      error
		checkOpts    func(t *testing.T, opts *database.ListOptions[domain.SessionField])
		checkResp    func(t *testing.T, resp *service.ListSessionsResponse)
	}{
		{
			name:  "defaults to newest first",
			input: service.ListSessionInput{ProjectID: "proj_a"},
			result: &database.ListResult[*domain.Session]{
				Items:      []*domain.Session{{ID: "sess_b"}, {ID: "sess_a"}},
				NextCursor: []byte("next"),
			},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
				assert.Empty(t, opts.Pagination.Cursor)
				assert.Equal(t, database.OrderDesc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.SessionField]{
					database.Col(domain.SessionFieldCreatedAt),
					database.Col(domain.SessionFieldID),
				}, opts.Pagination.OrderBy.Columns)
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.SessionFieldProjectID), "proj_a"),
				), opts.Filter)
			},
			checkResp: func(t *testing.T, resp *service.ListSessionsResponse) {
				assert.Len(t, resp.Sessions, 2)
				assert.Equal(t, "next", resp.NextPageToken)
			},
		},
		{
			name:   "limit clamped to max",
			input:  service.ListSessionInput{ProjectID: "proj_a", Limit: 500},
			result: &database.ListResult[*domain.Session]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, uint32(100), opts.Pagination.Limit)
			},
		},
		{
			name:   "zero limit uses default",
			input:  service.ListSessionInput{ProjectID: "proj_a", Limit: 0},
			result: &database.ListResult[*domain.Session]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
			},
		},
		{
			name: "sort direction respected",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Sorting:   &service.Sorting{Field: "created_at", Direction: "asc"},
			},
			result: &database.ListResult[*domain.Session]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
			},
		},
		{
			name: "sort by user_id appends id tiebreaker",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Sorting:   &service.Sorting{Field: "user_id", Direction: "desc"},
			},
			result: &database.ListResult[*domain.Session]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, database.OrderDesc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.SessionField]{
					database.Col(domain.SessionFieldUserID),
					database.Col(domain.SessionFieldID),
				}, opts.Pagination.OrderBy.Columns)
			},
		},
		{
			name: "filter by user_id",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "user_id", Operation: "equals", Value: "usr_1"}},
			},
			result: &database.ListResult[*domain.Session]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.SessionFieldProjectID), "proj_a"),
					database.StringEqual(database.Col(domain.SessionFieldUserID), "usr_1"),
				), opts.Filter)
			},
		},
		{
			name: "filter by lifecycle_owner_team_id builds the correlated ownership predicate",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "lifecycle_owner_team_id", Operation: "equals", Value: "team_1"}},
			},
			result: &database.ListResult[*domain.Session]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.SessionFieldProjectID), "proj_a"),
					database.CorrelatedEqual(database.Col(domain.SessionFieldLifecycleOwnerTeamID), "team_1"),
				), opts.Filter)
			},
		},
		{
			name: "filter greater_than createdAt parses RFC3339",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "created_at", Operation: "greater_than", Value: createdAt.Format(time.RFC3339)}},
			},
			result: &database.ListResult[*domain.Session]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, database.And(
					database.Equal(database.Col(domain.SessionFieldProjectID), "proj_a"),
					database.GreaterThan(database.Col(domain.SessionFieldCreatedAt), createdAt),
				), opts.Filter)
			},
		},
		{
			name:   "page token passed through as cursor",
			input:  service.ListSessionInput{ProjectID: "proj_a", PageToken: "tok"},
			result: &database.ListResult[*domain.Session]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.SessionField]) {
				assert.Equal(t, []byte("tok"), opts.Pagination.Cursor)
			},
		},
		{
			name:         "statement error is wrapped",
			input:        service.ListSessionInput{ProjectID: "proj_a"},
			statementErr: errors.New("boom"),
			wantErr:      domain.ErrInternal(nil),
		},
		{
			name:         "invalid cursor maps to request invalid",
			input:        service.ListSessionInput{ProjectID: "proj_a", PageToken: "bad"},
			statementErr: database.ErrInvalidCursor(),
			wantErr:      domain.ErrRequestInvalid(),
		},
		{
			name:         "cursor order mismatch maps to request invalid",
			input:        service.ListSessionInput{ProjectID: "proj_a", PageToken: "bad"},
			statementErr: database.ErrCursorOrderMismatch(),
			wantErr:      domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, statements := newMockedSessionService(t, &refResolverStub{}, sessionConfigForTest())

			var gotOpts *database.ListOptions[domain.SessionField]
			statements.EXPECT().ListSessions(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, opts *database.ListOptions[domain.SessionField]) (*database.ListResult[*domain.Session], error) {
					gotOpts = opts
					return tc.result, tc.statementErr
				})

			resp, err := svc.List(context.Background(), tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.checkOpts != nil {
				tc.checkOpts(t, gotOpts)
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp)
			}
		})
	}
}

func TestSessionService_List_ValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   service.ListSessionInput
		wantErr error
	}{
		{
			name:    "missing project id is refused",
			input:   service.ListSessionInput{},
			wantErr: domain.ErrProjectMissingID(),
		},
		{
			name: "unknown filter field is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "token_id", Operation: "equals", Value: "x"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown sort field is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Sorting:   &service.Sorting{Field: "state"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown sort direction is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Sorting:   &service.Sorting{Field: "created_at", Direction: "sideways"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "missing sort direction is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Sorting:   &service.Sorting{Field: "created_at"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string user_id value is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "user_id", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "ordering operation on user_id is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "user_id", Operation: "less_than", Value: "usr_1"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unparseable createdAt value is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: "not-a-time"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown state value is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "state", Operation: "equals", Value: "revoked"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string state value is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "state", Operation: "equals", Value: 1}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "state not_equals not implemented",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "state", Operation: "not_equals", Value: "active"}},
			},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			name: "ordering operation on state is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "state", Operation: "greater_than", Value: "active"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown operation on state is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "state", Operation: "like", Value: "active"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string lifecycle_owner_team_id value is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "lifecycle_owner_team_id", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "lifecycle_owner_team_id not_equals not implemented",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "lifecycle_owner_team_id", Operation: "not_equals", Value: "team_1"}},
			},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			// The binding is a correlated sub-query taking one team id, so
			// there is nothing for a substring match to match against.
			name: "contains operation on lifecycle_owner_team_id is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "lifecycle_owner_team_id", Operation: "contains", Value: "team"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "ordering operation on lifecycle_owner_team_id is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "lifecycle_owner_team_id", Operation: "greater_than", Value: "team_1"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown operation on lifecycle_owner_team_id is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Filters:   []service.Filter{{Field: "lifecycle_owner_team_id", Operation: "like", Value: "team_1"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			// lifecycle_owner_team_id matches many sessions per team and
			// lives on another table, so it must never become a cursor column.
			name: "sort by lifecycle_owner_team_id is invalid",
			input: service.ListSessionInput{
				ProjectID: "proj_a",
				Sorting:   &service.Sorting{Field: "lifecycle_owner_team_id", Direction: "asc"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// The statement must never be reached: validation fails first, so no
			// ListSessions expectation is set and gomock would flag an unexpected call.
			svc, _ := newMockedSessionService(t, &refResolverStub{}, sessionConfigForTest())

			_, err := svc.List(context.Background(), tc.input)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

// Removing a passkey ends the person's sessions, which is
// endOtherSessionsAction.
func TestEndOtherSessionsAction(t *testing.T) {
	t.Parallel()

	const (
		project = "proj_1"
		user    = "user_1"
	)
	fixture := func(t *testing.T) (service.UserService, *servicemocks.MockAllStatements, *[]*domain.Event) {
		t.Helper()
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		pool.EXPECT().Statements().Return(stmts).AnyTimes()
		pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, pool)
		})
		stmts.EXPECT().LockUserSignInMethods(gomock.Any(), project, user).Return(nil)
		stmts.EXPECT().GetUserPasskey(gomock.Any(), gomock.Any()).Return(&domain.UserPasskey{ID: "upk_1"}, nil)
		stmts.EXPECT().DeleteUserPasskey(gomock.Any(), gomock.Any()).Return(nil)
		events := &[]*domain.Event{}
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			*events = append(*events, ev)
			return nil
		}).AnyTimes()
		svcPool := service.NewPool(pool)
		return service.NewUserService(svcPool, nil, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{}), stmts, events
	}
	input := service.DeletePasskeyInput{ProjectID: project, UserID: user, PasskeyID: "upk_1"}

	t.Run("with no session to keep, every session ends and each is recorded", func(t *testing.T) {
		t.Parallel()
		svc, stmts, events := fixture(t)
		gomock.InOrder(
			stmts.EXPECT().DeleteUserAuthAttempts(gomock.Any(), project, user).Return(nil),
			stmts.EXPECT().DeleteOtherUserSessions(gomock.Any(), project, user, "").Return([]string{"sess_1", "sess_2"}, nil),
		)

		require.NoError(t, svc.DeletePasskey(t.Context(), input))

		require.Len(t, *events, 5)
		assert.Equal(t, domain.EventTypeAuthFactorPasskeyRemoved, (*events)[0].EventType)
		for i, id := range []string{"sess_1", "sess_2"} {
			token := (*events)[1+2*i]
			deleted := (*events)[2+2*i]
			assert.Equal(t, domain.EventTypeAuthTokenRevoked, token.EventType)
			assert.JSONEq(t, `{"reason":"passkey_removed"}`, string(token.Payload))
			assert.Equal(t, domain.EventTypeSessionDeleted, deleted.EventType)
			assert.JSONEq(t, `{"reason":"revoked"}`, string(deleted.Payload))
			require.NotNil(t, deleted.SessionID)
			assert.Equal(t, id, *deleted.SessionID)
		}
	})

	t.Run("with no session left, only the removal is recorded", func(t *testing.T) {
		t.Parallel()
		svc, stmts, events := fixture(t)
		gomock.InOrder(
			stmts.EXPECT().DeleteUserAuthAttempts(gomock.Any(), project, user).Return(nil),
			stmts.EXPECT().DeleteOtherUserSessions(gomock.Any(), project, user, "").Return(nil, nil),
		)

		require.NoError(t, svc.DeletePasskey(t.Context(), input))

		require.Len(t, *events, 1)
	})

	t.Run("auth attempts that cannot be deleted fail the removal", func(t *testing.T) {
		t.Parallel()
		svc, stmts, _ := fixture(t)
		stmts.EXPECT().DeleteUserAuthAttempts(gomock.Any(), project, user).Return(errors.New("database is gone"))

		assert.ErrorIs(t, svc.DeletePasskey(t.Context(), input), domain.ErrInternal(nil))
	})

	t.Run("sessions that cannot be ended fail the removal", func(t *testing.T) {
		t.Parallel()
		svc, stmts, _ := fixture(t)
		gomock.InOrder(
			stmts.EXPECT().DeleteUserAuthAttempts(gomock.Any(), project, user).Return(nil),
			stmts.EXPECT().DeleteOtherUserSessions(gomock.Any(), project, user, "").Return(nil, errors.New("database is gone")),
		)

		assert.ErrorIs(t, svc.DeletePasskey(t.Context(), input), domain.ErrInternal(nil))
	})
}
