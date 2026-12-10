package service

import (
	"context"
	"encoding/base64"
	"errors"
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
	// List returns a page of the project's delegations that match the
	// input's filter, in id order, and the token of the next page, empty
	// after the last.
	List(ctx context.Context, input ListDelegationsInput) (delegations []*domain.Delegation, nextPage string, err error)
	// Get returns the delegation, revoked, expired or not. One the project
	// does not have is [domain.ErrDelegationNotFound].
	Get(ctx context.Context, projectID, delegationID string) (*domain.Delegation, error)
	// Revoke ends the delegation and the tokens issued under it, writes
	// authz.delegation.revoked, and returns the delegation as it is
	// afterwards. Revoking one that is already revoked changes nothing.
	Revoke(ctx context.Context, projectID, delegationID string) (*domain.Delegation, error)
}

// ListDelegationsInput is a page of a project's delegations.
type ListDelegationsInput struct {
	Filter    domain.DelegationFilter
	Limit     int
	PageToken string
}

// delegationPageLimits are the default and largest page of List.
const (
	defaultDelegationPage = 20
	maxDelegationPage     = 100
)

type delegationService struct {
	db  StatementPool
	now func() time.Time
}

// NewDelegationService reads and revokes delegations in db.
func NewDelegationService(db StatementPool) DelegationService {
	return &delegationService{db: db, now: time.Now}
}

// List implements [DelegationService].
func (s *delegationService) List(ctx context.Context, input ListDelegationsInput) (_ []*domain.Delegation, _ string, err error) {
	ctx, end := startSpan(ctx, "DelegationService.List")
	defer end(&err)

	limit := input.Limit
	switch {
	case limit <= 0:
		limit = defaultDelegationPage
	case limit > maxDelegationPage:
		limit = maxDelegationPage
	}
	after := ""
	if input.PageToken != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(input.PageToken)
		if err != nil || !domain.PrefixDelegation.Matches(string(decoded)) {
			return nil, "", domain.ErrDelegationInvalid().WithMessage("page_token is not one this list returned")
		}
		after = string(decoded)
	}
	filter := input.Filter
	filter.Now = s.now().UTC()
	// One more than the page says whether another follows.
	delegations, err := s.db.Statements().ListDelegations(ctx, filter, after, limit+1)
	if err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return nil, "", mapped
		}
		return nil, "", domain.ErrInternal(err).WithMessage("failed to list the delegations")
	}
	if len(delegations) <= limit {
		return delegations, "", nil
	}
	delegations = delegations[:limit]
	return delegations, base64.RawURLEncoding.EncodeToString([]byte(delegations[limit-1].ID)), nil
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

// revokeIssuerDelegations revokes the active delegations granted on
// assertions of issuer, the reason issuer_disabled, and writes
// authz.delegation.revoked for each. Turning off or replacing a trusted
// issuer calls it in its own transaction.
func revokeIssuerDelegations(ctx context.Context, stmts AllStatements, projectID, issuer string, now time.Time) error {
	revoked, err := stmts.RevokeIssuerDelegations(ctx, projectID, issuer, now, domain.DelegationRevokedReasonIssuerDisabled)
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
// was just revoked.
func emitDelegationRevoked(ctx context.Context, stmts AllStatements, delegation *domain.Delegation) error {
	return emitDelegationEvent(ctx, stmts, domain.EventTypeAuthzDelegationRevoked, delegation,
		domain.AuthzDelegationRevokedPayload{Reason: delegation.RevokedReason})
}

// emitDelegationEvent writes an authz.delegation.* event of delegation,
// whose envelope names the user acted for, who acts, the delegation and its
// grantor.
func emitDelegationEvent(ctx context.Context, stmts AllStatements, eventType domain.EventType, delegation *domain.Delegation, payload any) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:           eventType,
		Category:       domain.EventCategoryAuthz,
		ProjectID:      delegation.ProjectID,
		EntityType:     delegationEntity,
		EntityID:       delegation.ID,
		UserID:         delegation.UserID,
		ClientID:       delegation.ClientID,
		DelegationID:   delegation.ID,
		Grantor:        delegation.Grantor,
		DelegationType: delegation.Type.EventDelegationType(),
		Payload:        payload,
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
