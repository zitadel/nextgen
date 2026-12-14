package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	sessionFieldCreatedAt            = "created_at"
	sessionFieldUserID               = "user_id"
	sessionFieldState                = "state"
	sessionFieldLifecycleOwnerTeamID = "lifecycle_owner_team_id"

	sessionStateBuilding = "building"
	sessionStateActive   = "active"
	sessionStateExpired  = "expired"
)

type SessionService interface {
	Create(ctx context.Context, input CreateSessionInput) (*domain.Session, error)
	Exchange(ctx context.Context, input ExchangeInput) (*domain.Session, error)
	// Get retrieves a session by ID within a project. When the input sets
	// WithUserIdentity, the linked user's resolved reference (ADR 058 §3) is
	// hydrated onto Session.User (absent users degrade to a session without
	// a ref). errors: domain.ErrSessionNotFound, domain.ErrInternal
	Get(ctx context.Context, input GetSessionInput) (*domain.Session, error)
	// List returns the project's sessions matching the input's filters,
	// errors: domain.ErrProjectMissingID, domain.ErrRequestInvalid, domain.ErrNotImplemented, domain.ErrInternal
	List(ctx context.Context, input ListSessionInput) (*ListSessionsResponse, error)
	Delete(ctx context.Context, input DeleteSessionInput) error
}

type CreateSessionInput struct {
	ProjectID string
	UserAgent *domain.UserAgent
}

type ExchangeInput struct {
	ProjectID      string
	HandoffToken   string
	IdempotencyKey *string
	// TTL is optional; nil uses the configured default.
	TTL *time.Duration
}

type GetSessionInput struct {
	ProjectID string
	SessionID string
	// WithUserIdentity resolves the linked user's reference (ADR 058 §3)
	// onto Session.User. Set by reads that render the signed-in identity.
	WithUserIdentity bool
}

type ListSessionInput struct {
	// ProjectID restricts results to that single project. Handlers set it from
	// the caller's scope. Required.
	ProjectID string
	Limit     int
	PageToken string
	Sorting   *Sorting // optional; defaults to createdAt desc (newest first)
	Filters   []Filter
}

// ListSessionsResponse is the output for listing sessions.
type ListSessionsResponse struct {
	Sessions      []*domain.Session
	NextPageToken string
}

type DeleteSessionInput struct {
	ProjectID string
	SessionID string
}

type sessionService struct {
	v2Pool StatementPool
	refs   UserRefResolver
	cfg    SessionConfig
}

func (s *sessionService) Create(ctx context.Context, input CreateSessionInput) (_ *domain.Session, err error) {
	ctx, end := startSpan(ctx, "SessionService.Create")
	defer end(&err)

	session, err := domain.NewSession(input.ProjectID, input.UserAgent)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("Failed to create the session.")
	}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().CreateSession(ctx, session); err != nil {
			return err
		}
		if err := emitSessionEstablished(ctx, tx.Statements(), session); err != nil {
			return err
		}
		// CreateSession mints a session token; emit the peer when TokenID is set.
		if session.TokenID != "" {
			return emitAuthTokenIssued(ctx, tx.Statements(), session.ProjectID, session.TokenID, &session.ID, session.UserID, nil, "")
		}
		return nil
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("Failed to create the session.")
	}
	return session, nil
}

func (s *sessionService) Exchange(ctx context.Context, input ExchangeInput) (_ *domain.Session, err error) {
	ctx, end := startSpan(ctx, "SessionService.Exchange")
	defer end(&err)

	ttl, err := domain.ResolveSessionTTL(input.TTL, s.cfg.DefaultTTL, s.cfg.MaxTTL)
	if err != nil {
		return nil, err
	}
	var session *domain.Session
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		var err error
		var revokedTokenID string
		session, revokedTokenID, err = tx.Statements().ExchangeSession(ctx, input.ProjectID, input.HandoffToken, input.IdempotencyKey, ttl)
		if err != nil {
			return err
		}
		// The exchange is a service call that names no flow: it reaches its
		// flow and its chain through the attempt it consumed. Bound before
		// the first emit, so its domain events and its request event carry
		// them alike.
		audit.BindFlow(ctx, session.FlowID)
		audit.JoinCorrelation(ctx, session.CorrelationID)
		if revokedTokenID != "" {
			sid := session.ID
			if err := audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
				Type:       domain.EventTypeAuthTokenRevoked,
				Category:   domain.EventCategoryAuth,
				ProjectID:  session.ProjectID,
				EntityType: "token",
				EntityID:   revokedTokenID,
				UserID:     stringValue(session.UserID),
				SessionID:  &sid,
				Payload:    domain.AuthTokenRevokedPayload{},
			}); err != nil {
				return err
			}
		}
		if err := emitSessionEstablished(ctx, tx.Statements(), session); err != nil {
			return err
		}
		if session.TokenID != "" {
			// Session mint uses empty scopes today; pass through honestly.
			if err := emitAuthTokenIssued(ctx, tx.Statements(), session.ProjectID, session.TokenID, &session.ID, session.UserID, nil, ""); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, domain.ErrSessionExchangeConflict()) || errors.Is(err, domain.ErrSessionInvalidHandoffToken()) {
			return nil, err
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("Failed to exchange the session.")
	}
	return session, nil
}

func (s *sessionService) Get(ctx context.Context, input GetSessionInput) (_ *domain.Session, err error) {
	ctx, end := startSpan(ctx, "SessionService.Get")
	defer end(&err)

	session, err := s.v2Pool.Statements().GetSessionByID(ctx, input.ProjectID, input.SessionID)
	if err != nil {
		if errors.Is(err, domain.ErrSessionNotFound()) {
			return nil, err
		}
		return nil, domain.ErrInternal(err).WithMessage("Failed to get the session.")
	}
	if !input.WithUserIdentity || session.UserID == nil {
		return session, nil
	}
	refs, err := s.refs.ResolveUserRefs(ctx, input.ProjectID, []string{*session.UserID})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("Failed to resolve the session user.")
	}
	// A session may outlive its user; the ref is then absent and the
	// session renders with its user id only.
	if ref, ok := refs[*session.UserID]; ok {
		session.User = &ref
	}
	return session, nil
}

func (s *sessionService) List(ctx context.Context, input ListSessionInput) (_ *ListSessionsResponse, err error) {
	ctx, end := startSpan(ctx, "SessionService.List")
	defer end(&err)

	if input.ProjectID == "" {
		return nil, domain.ErrProjectMissingID()
	}

	// One expiry cutoff for all state predicates in this request. Session state
	// is computed from a clock, never stored, so other readers still disagree
	// near expiry: the next page binds a fresh now, and serialization
	// recomputes State() later.
	now := time.Now().UTC()
	filters := make([]database.Filter[domain.SessionField], 0, len(input.Filters)+1)
	filters = append(filters, database.Equal(database.Col(domain.SessionFieldProjectID), input.ProjectID))
	for _, f := range input.Filters {
		filter, err := sessionFilter(f, now)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	// Newest first by default.
	orderBy, err := listOrderBy(input.Sorting, domain.SessionFieldCreatedAt, database.OrderDesc, sessionSortField, domain.SessionFieldID)
	if err != nil {
		return nil, err
	}

	result, err := s.v2Pool.Statements().ListSessions(ctx, &database.ListOptions[domain.SessionField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.SessionField]{
			Limit:   uint32(normalizeLimit(input.Limit)),
			OrderBy: orderBy,
			Cursor:  []byte(input.PageToken),
		},
	})
	if err != nil {
		return nil, mapListError(err, "failed to list sessions")
	}

	if err := s.resolvePageUserRefs(ctx, input.ProjectID, result.Items); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("Failed to resolve the sessions' users.")
	}

	return &ListSessionsResponse{
		Sessions:      result.Items,
		NextPageToken: string(result.NextCursor),
	}, nil
}

// resolvePageUserRefs hydrates the page's user references with one batch
// resolution (ADR 058 §4 — list endpoints must not resolve per row).
// Sessions whose user is gone keep a nil ref and render by user id.
func (s *sessionService) resolvePageUserRefs(ctx context.Context, projectID string, sessions []*domain.Session) error {
	userIDs := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session.UserID != nil {
			userIDs = append(userIDs, *session.UserID)
		}
	}
	if len(userIDs) == 0 {
		return nil
	}
	refs, err := s.refs.ResolveUserRefs(ctx, projectID, userIDs)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.UserID == nil {
			continue
		}
		if ref, ok := refs[*session.UserID]; ok {
			session.User = &ref
		}
	}
	return nil
}

// sessionSortField maps an API sort field name to its [domain.SessionField].
func sessionSortField(field string) (domain.SessionField, error) {
	switch field {
	case sessionFieldCreatedAt:
		return domain.SessionFieldCreatedAt, nil
	case sessionFieldUserID:
		return domain.SessionFieldUserID, nil
	default:
		return domain.SessionFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}

// sessionFilter maps an API filter predicate to a storage filter. Operations
// the filter layer cannot express return [domain.ErrNotImplemented]; invalid
// field/operation/value combinations return [domain.ErrRequestInvalid].
func sessionFilter(f Filter, now time.Time) (database.Filter[domain.SessionField], error) {
	switch f.Field {
	case sessionFieldUserID:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return stringFilter(f.Operation, database.Col(domain.SessionFieldUserID), value)
	case sessionFieldCreatedAt:
		return createdAtFilter(f.Operation, database.Col(domain.SessionFieldCreatedAt), f.Value)
	case sessionFieldState:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return sessionStateFilter(f.Operation, value, now)
	case sessionFieldLifecycleOwnerTeamID:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return sessionLifecycleOwnerTeamFilter(f.Operation, value)
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", f.Field))
	}
}

// sessionLifecycleOwnerTeamFilter expresses lifecycle ownership, which is not
// stored on the session: a session belongs to the team that owns its bound
// user's lifecycle (ADR 024, ADR 060). A session whose user is self-owned, and
// a session with no user at all, belong to no team.
//
// It does not reuse [stringFilter]: the storage binding is a correlated
// sub-query taking exactly one team id, so the substring operations that
// helper maps onto LIKE have nothing to match against.
func sessionLifecycleOwnerTeamFilter(op, teamID string) (database.Filter[domain.SessionField], error) {
	switch op {
	case filterOpEquals:
		return database.CorrelatedEqual(database.Col(domain.SessionFieldLifecycleOwnerTeamID), teamID), nil
	case filterOpNotEquals:
		// todo (muhlemmer): update when the operation is supported
		return nil, domain.ErrNotImplemented().WithDetails(fmt.Sprintf("operation %q is not supported", op))
	case filterOpContains, filterOpNotContains, filterOpLessThan, filterOpGreaterThan, filterOpLessThanOrEqual, filterOpGreaterThanOrEqual:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for this field", op))
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown operation %q", op))
	}
}

// sessionStateFilter expresses [domain.Session.State], which is computed and
// not stored, over stored data:
// expired = expires_at < now(),
// building = expires_at >= now() and no verified factors,
// active = expires_at >= now() and at least one verified factor,
// matching State()'s len(Factors) test. An unexpired session with factors but
// no user (password-only exchange) is active, not building.
func sessionStateFilter(op, state string, now time.Time) (database.Filter[domain.SessionField], error) {
	switch op {
	case filterOpEquals:
	case filterOpNotEquals:
		// todo (grvijayan): update when the operation is supported
		return nil, domain.ErrNotImplemented().WithDetails(fmt.Sprintf("operation %q is not supported", op))
	case filterOpContains, filterOpNotContains, filterOpLessThan, filterOpGreaterThan, filterOpLessThanOrEqual, filterOpGreaterThanOrEqual:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for this field", op))
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown operation %q", op))
	}

	expiresAt := database.Col(domain.SessionFieldExpiresAt)

	switch state {
	case sessionStateExpired:
		return database.LessThan(expiresAt, now), nil
	case sessionStateBuilding, sessionStateActive:
		unexpiredSessions := database.GreaterThanOrEqual(expiresAt, now)
		hasVerifiedFactors := database.Col(domain.SessionFieldHasVerifiedFactors)
		return database.And(unexpiredSessions, database.Equal(hasVerifiedFactors, state == sessionStateActive)), nil
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown state %q", state))
	}
}

func (s *sessionService) Delete(ctx context.Context, input DeleteSessionInput) (err error) {
	ctx, end := startSpan(ctx, "SessionService.Delete")
	defer end(&err)

	return s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		// Read before the delete: the events name the user whose session ends.
		var userID string
		session, err := tx.Statements().GetSessionByID(ctx, input.ProjectID, input.SessionID)
		switch {
		case err == nil:
			userID = stringValue(session.UserID)
		case !errors.Is(err, domain.ErrSessionNotFound()):
			return domain.ErrInternal(err).WithMessage("Failed to delete the session.")
		}

		err = tx.Statements().DeleteSessionByID(ctx, input.ProjectID, input.SessionID)
		if err != nil && !errors.Is(err, domain.ErrSessionNotFound()) {
			return domain.ErrInternal(err).WithMessage("Failed to delete the session.")
		}
		sessionMissing := errors.Is(err, domain.ErrSessionNotFound())

		if err := tx.Statements().DeleteTokensBySessionID(ctx, input.ProjectID, input.SessionID); err != nil {
			return domain.ErrInternal(err).WithMessage("Failed to revoke session tokens.")
		}
		// The refresh grants given in the session outlive it: signing out
		// does not stop an agent the person connected (ADR 082, amendment
		// of 2026-12-03).
		if sessionMissing {
			return nil
		}

		sid := input.SessionID
		// DeleteTokensBySessionID does not return deleted token ids; emit one
		// peer with session_id set and empty entity_id (compound revoke).
		if err := audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthTokenRevoked,
			Category:   domain.EventCategoryAuth,
			ProjectID:  input.ProjectID,
			EntityType: "token",
			UserID:     userID,
			SessionID:  &sid,
			Payload:    domain.AuthTokenRevokedPayload{},
		}); err != nil {
			return err
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeSessionDeleted,
			Category:   domain.EventCategorySession,
			ProjectID:  input.ProjectID,
			EntityType: "session",
			EntityID:   input.SessionID,
			UserID:     userID,
			SessionID:  &sid,
			Payload:    domain.SessionDeletedPayload{Reason: domain.SessionDeletedReasonRevoked},
		})
	})
}

// endOtherSessionsAction ends every session of a person except KeepSessionID,
// with its tokens, and records each one as a revoke does. It runs where the
// person changes their own password, so every browser that signed in with the
// old one ends, and the one that made the change stays signed in. An empty
// KeepSessionID ends every session, as a request holding no session of its own
// has none to keep. A sign-in begun with the old password can finish after the
// change. It cannot make changes that need a recent sign-in. This is accepted.
// The full fix is a session-wide rule that ignores sign-ins older than the
// password. It is future work, in the session exchange and
// endOtherSessionsAction.
type endOtherSessionsAction struct {
	ProjectID     string
	UserID        string
	KeepSessionID string
}

// Prepare implements [UserAction]. It has nothing to check ahead of the write.
//
// @returns nil; the action reads and writes only inside its transaction.
func (a *endOtherSessionsAction) Prepare(context.Context) error { return nil }

// Apply implements [UserAction]. It ends each other session in the caller's
// transaction, and writes auth.token.revoked and session.deleted for each one.
//
// @param ctx the request context, carrying the transaction's trace span.
// @param stmts the statements of the transaction the action runs in.
// @returns an internal error when a session cannot be read or ended.
func (a *endOtherSessionsAction) Apply(ctx context.Context, stmts AllStatements) error {
	sessions, err := stmts.ListSessions(ctx, &database.ListOptions[domain.SessionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.SessionFieldProjectID), a.ProjectID),
			database.Equal(database.Col(domain.SessionFieldUserID), a.UserID),
		),
	})
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read the person's sessions")
	}
	for _, session := range sessions.Items {
		if session.ID == a.KeepSessionID {
			continue
		}
		err := stmts.DeleteSessionByID(ctx, a.ProjectID, session.ID)
		if err != nil && !errors.Is(err, domain.ErrSessionNotFound()) {
			return domain.ErrInternal(err).WithMessage("failed to end the person's sessions")
		}
		if err := stmts.DeleteTokensBySessionID(ctx, a.ProjectID, session.ID); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to end the person's session tokens")
		}
		// Gone since the list was read, as sessionService.Delete finds it: it
		// ended nothing here, so nothing is recorded for it.
		if errors.Is(err, domain.ErrSessionNotFound()) {
			continue
		}
		if err := a.emitEnded(ctx, stmts, session.ID); err != nil {
			return err
		}
	}
	return nil
}

// emitEnded writes the auth.token.revoked and session.deleted events of one
// session the action ended, with the reasons a password change gives.
//
// @param ctx the request context.
// @param stmts the statements of the transaction, which carry the event write.
// @param sessionID the ID of the session that ended.
// @returns the error of the first event that cannot be written.
func (a *endOtherSessionsAction) emitEnded(ctx context.Context, stmts AllStatements, sessionID string) error {
	sid := sessionID
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthTokenRevoked,
		Category:   domain.EventCategoryAuth,
		ProjectID:  a.ProjectID,
		EntityType: "token",
		UserID:     a.UserID,
		SessionID:  &sid,
		Payload:    domain.AuthTokenRevokedPayload{Reason: domain.AuthTokenRevokedReasonPasswordSet},
	}); err != nil {
		return err
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeSessionDeleted,
		Category:   domain.EventCategorySession,
		ProjectID:  a.ProjectID,
		EntityType: "session",
		EntityID:   sessionID,
		UserID:     a.UserID,
		SessionID:  &sid,
		Payload:    domain.SessionDeletedPayload{Reason: domain.SessionDeletedReasonRevoked},
	})
}

func emitSessionEstablished(ctx context.Context, stmts EventStatements, session *domain.Session) error {
	payload := domain.SessionEstablishedPayload{}
	if session.UserID != nil {
		payload.UserID = *session.UserID
	}
	sid := session.ID
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeSessionEstablished,
		Category:   domain.EventCategorySession,
		ProjectID:  session.ProjectID,
		EntityType: "session",
		EntityID:   session.ID,
		UserID:     payload.UserID,
		SessionID:  &sid,
		Payload:    payload,
	})
}

// The minted token is the event's entity; token_id stays the credential the
// request presented, if any. clientID is the client that redeemed an
// authorization code, or empty.
func emitAuthTokenIssued(ctx context.Context, stmts EventStatements, projectID, tokenID string, sessionID, userID *string, scopes []string, clientID string) error {
	spec := audit.EmitSpec{
		Type:       domain.EventTypeAuthTokenIssued,
		Category:   domain.EventCategoryAuth,
		ProjectID:  projectID,
		EntityType: "token",
		EntityID:   tokenID,
		UserID:     stringValue(userID),
		SessionID:  sessionID,
		ClientID:   clientID,
		Payload:    domain.AuthTokenIssuedPayload{Scopes: scopes, ClientID: clientID},
	}
	if userID != nil && *userID != "" {
		spec.ActorID = userID
		actorType := domain.EventActorTypeHuman
		spec.ActorType = &actorType
	}
	return audit.Emit(ctx, stmts, spec)
}

// stringValue is what p points to; empty for nil.
func stringValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func NewSessionService(v2Pool StatementPool, refs UserRefResolver, cfg SessionConfig) SessionService {
	return &sessionService{
		v2Pool: v2Pool,
		refs:   refs,
		cfg:    cfg,
	}
}

// SessionStatementsResolver adapts StatementPool to SessionResolver.
type SessionStatementsResolver struct {
	Pool StatementPool
}

func (r SessionStatementsResolver) Get(ctx context.Context, projectID, sessionID string) (*domain.Session, error) {
	return r.Pool.Statements().GetSessionByID(ctx, projectID, sessionID)
}
