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

// delegationEntity is the entity type of the authz.delegation.* events.
const delegationEntity = "delegation"

// DelegationService reads and revokes a project's delegations: which client
// acts for which user, on which identity assertion.
type DelegationService interface {
	// Query returns a page of the project's delegations that match the
	// request's filters, in the request's order, and the token of the next
	// page, empty after the last.
	Query(ctx context.Context, req QueryDelegationsRequest) (*QueryDelegationsResponse, error)
	// Get returns the delegation, revoked, expired or not. One the project
	// does not have is [domain.ErrDelegationNotFound].
	Get(ctx context.Context, projectID, delegationID string) (*domain.Delegation, error)
	// Revoke ends the delegation and the tokens issued under it, writes
	// authz.delegation.revoked, and returns the delegation as it is
	// afterwards. Revoking one that is already revoked changes nothing.
	Revoke(ctx context.Context, projectID, delegationID string) (*domain.Delegation, error)
}

// QueryDelegationsRequest is a page of a project's delegations.
type QueryDelegationsRequest struct {
	ProjectID string
	Limit     int
	PageToken string
	Sorting   *Sorting
	Filters   []Filter
}

// QueryDelegationsResponse is a page of delegations and the token of the
// next.
type QueryDelegationsResponse struct {
	Delegations   []*domain.Delegation
	NextPageToken string
}

// The wire names of the delegation fields a query filters and sorts by.
const (
	delegationFieldID        = "id"
	delegationFieldUserID    = "user_id"
	delegationFieldClientID  = "client_id"
	delegationFieldTeamID    = "team_id"
	delegationFieldResource  = "resource"
	delegationFieldType      = "type"
	delegationFieldIssuer    = "issuer"
	delegationFieldActive    = "active"
	delegationFieldCreatedAt = "created_at"
	delegationFieldExpiresAt = "expires_at"
)

type delegationService struct {
	db  StatementPool
	now func() time.Time
}

// NewDelegationService reads and revokes delegations in db.
func NewDelegationService(db StatementPool) DelegationService {
	return &delegationService{db: db, now: time.Now}
}

// Query implements [DelegationService].
func (s *delegationService) Query(ctx context.Context, req QueryDelegationsRequest) (_ *QueryDelegationsResponse, err error) {
	ctx, end := startSpan(ctx, "DelegationService.Query")
	defer end(&err)

	if req.ProjectID == "" {
		return nil, domain.ErrRequestInvalid().WithDetails("project_id is required")
	}
	now := s.now().UTC()
	filters := []database.Filter[domain.DelegationField]{
		database.Equal(database.Col(domain.DelegationFieldProjectID), req.ProjectID),
	}
	for _, f := range req.Filters {
		filter, err := delegationFilter(f, now)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}
	orderBy, err := listOrderBy(req.Sorting, domain.DelegationFieldCreatedAt, database.OrderAsc, delegationSortField, domain.DelegationFieldID)
	if err != nil {
		return nil, err
	}
	var cursor []byte
	if req.PageToken != "" {
		cursor = []byte(req.PageToken)
	}
	result, err := s.db.Statements().ListDelegations(ctx, &database.ListOptions[domain.DelegationField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.DelegationField]{
			Limit:   uint32(normalizeLimit(req.Limit)),
			OrderBy: orderBy,
			Cursor:  cursor,
		},
	})
	if err != nil {
		return nil, mapListError(err, "failed to list the delegations")
	}
	return &QueryDelegationsResponse{Delegations: result.Items, NextPageToken: string(result.NextCursor)}, nil
}

// delegationFilter maps one filter of a query. active is the one field
// without a column: a delegation not revoked and not expired at now.
func delegationFilter(f Filter, now time.Time) (database.Filter[domain.DelegationField], error) {
	var col domain.DelegationField
	switch f.Field {
	case delegationFieldActive:
		// The CLI sends every filter value as text, so "true" and "false"
		// are taken as well as JSON booleans.
		active, ok := f.Value.(bool)
		if text, isText := f.Value.(string); isText && (text == "true" || text == "false") {
			active, ok = text == "true", true
		}
		if !ok {
			return nil, domain.ErrRequestInvalid().WithDetails("active filter value must be true or false")
		}
		if f.Operation != filterOpEquals {
			return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for active", f.Operation))
		}
		live := database.And[domain.DelegationField](
			database.Equal(database.Col(domain.DelegationFieldRevokedAt), nil),
			database.GreaterThan(database.Col(domain.DelegationFieldExpiresAt), now),
		)
		if active {
			return live, nil
		}
		return database.Not[domain.DelegationField](live), nil
	case delegationFieldCreatedAt:
		return createdAtFilter(f.Operation, database.Col(domain.DelegationFieldCreatedAt), f.Value)
	case delegationFieldExpiresAt:
		return timestampFilter(delegationFieldExpiresAt, f.Operation, database.Col(domain.DelegationFieldExpiresAt), f.Value)
	case delegationFieldType:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		if !domain.DelegationType(value).Valid() {
			return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown delegation type %q", value))
		}
		return stringEqualsFilter(f.Operation, database.Col(domain.DelegationFieldType), value)
	case delegationFieldUserID:
		col = domain.DelegationFieldUserID
	case delegationFieldClientID:
		col = domain.DelegationFieldClientID
	case delegationFieldTeamID:
		col = domain.DelegationFieldTeamID
	case delegationFieldResource:
		col = domain.DelegationFieldResource
	case delegationFieldIssuer:
		col = domain.DelegationFieldIssuer
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", f.Field))
	}
	value, err := stringFilterValue(f)
	if err != nil {
		return nil, err
	}
	return stringEqualsFilter(f.Operation, database.Col(col), value)
}

// delegationSortField maps a sort field of a query.
func delegationSortField(field string) (domain.DelegationField, error) {
	switch field {
	case delegationFieldCreatedAt:
		return domain.DelegationFieldCreatedAt, nil
	case delegationFieldExpiresAt:
		return domain.DelegationFieldExpiresAt, nil
	case delegationFieldID:
		return domain.DelegationFieldID, nil
	default:
		return domain.DelegationFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}

// Get implements [DelegationService].
func (s *delegationService) Get(ctx context.Context, projectID, delegationID string) (_ *domain.Delegation, err error) {
	ctx, end := startSpan(ctx, "DelegationService.Get")
	defer end(&err)

	delegation, err := s.db.Statements().GetDelegation(ctx, projectID, delegationID)
	if err != nil {
		return nil, delegationError(err, "failed to read the delegation")
	}
	return delegation, nil
}

// Revoke implements [DelegationService].
func (s *delegationService) Revoke(ctx context.Context, projectID, delegationID string) (_ *domain.Delegation, err error) {
	ctx, end := startSpan(ctx, "DelegationService.Revoke")
	defer end(&err)

	var delegation *domain.Delegation
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		var revoked bool
		delegation, revoked, err = stmts.RevokeDelegation(ctx, projectID, delegationID, s.now().UTC(), domain.DelegationRevokedReasonAdmin)
		if err != nil || !revoked {
			return err
		}
		return emitDelegationRevoked(ctx, stmts, delegation)
	})
	if err != nil {
		return nil, delegationError(err, "failed to revoke the delegation")
	}
	return delegation, nil
}

// revokeTeamDelegations revokes the active delegations granted on
// assertions of the team's trusted issuer, of every member or, with userID,
// of that one, for reason, and writes authz.delegation.revoked for each. The
// callers that end what a team trusted run it in their own transaction:
// turning the issuer off or replacing it, deactivating the team, removing a
// member.
func revokeTeamDelegations(ctx context.Context, stmts AllStatements, projectID, teamID, userID string, now time.Time, reason string) error {
	revoked, err := stmts.RevokeTeamDelegations(ctx, projectID, teamID, userID, now, reason)
	if err != nil {
		return err
	}
	for _, delegation := range revoked {
		if err := emitDelegationRevoked(ctx, stmts, delegation); err != nil {
			return err
		}
	}
	return nil
}

// emitDelegationRevoked writes authz.delegation.revoked for delegation, which
// was just revoked. The envelope keeps the request's actor and client; the
// delegation's own are in the payload.
func emitDelegationRevoked(ctx context.Context, stmts AllStatements, delegation *domain.Delegation) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthzDelegationRevoked,
		Category:   domain.EventCategoryAuthz,
		ProjectID:  delegation.ProjectID,
		EntityType: delegationEntity,
		EntityID:   delegation.ID,
		UserID:     delegation.UserID,
		Payload: domain.AuthzDelegationRevokedPayload{
			Reason:   delegation.RevokedReason,
			ClientID: delegation.ClientID,
			Grantor:  delegation.Grantor,
			Issuer:   delegation.Issuer,
			TeamID:   delegation.TeamID,
		},
	})
}

// delegationError maps a storage failure of a delegation operation.
func delegationError(err error, message string) error {
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return domain.ErrDelegationNotFound()
	}
	if mapped := mapStorageError(err); mapped != err {
		return mapped
	}
	if _, ok := errors.AsType[domain.Error](err); ok {
		return err
	}
	return domain.ErrInternal(err).WithMessage(message)
}

var _ DelegationService = (*delegationService)(nil)
