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

// DelegationService reads and revokes a project's delegations: who acts for
// whom, under which consent or token exchange (agent-authority contracts
// §2).
type DelegationService interface {
	// List returns a page of the project's delegations that match the
	// input's filter, in id order, and the token of the next page, empty
	// after the last.
	List(ctx context.Context, input ListDelegationsInput) (delegations []*domain.Delegation, nextPage string, err error)
	// Get returns the delegation, revoked, expired or not. One the project
	// does not have is [domain.ErrDelegationNotFound].
	Get(ctx context.Context, projectID, delegationID string) (*domain.Delegation, error)
	// Revoke ends the delegation and every delegation whose parent chain
	// leads to it, with the tokens issued under them: a consent among them
	// goes with its client's refresh grants and unredeemed codes for the
	// user. It writes authz.delegation.revoked for each it ended, and
	// returns the delegation as it is afterwards. Revoking one that is
	// already revoked changes nothing.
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

	var revoked *domain.Delegation
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if _, err := stmts.GetDelegation(ctx, projectID, delegationID); err != nil {
			return err
		}
		if err := revokeDelegationChain(ctx, stmts, projectID, delegationID, domain.DelegationRevokedReasonAdmin, s.now().UTC()); err != nil {
			return err
		}
		revoked, err = stmts.GetDelegation(ctx, projectID, delegationID)
		return err
	})
	if err != nil {
		return nil, delegationError(err, "failed to revoke the delegation")
	}
	return revoked, nil
}

// revokeDelegationChain revokes the delegation id and every delegation its
// chain leads to, ends what each consent among them let the client hold,
// and writes authz.delegation.revoked for each it revoked. A chain already
// revoked writes nothing.
func revokeDelegationChain(ctx context.Context, stmts AllStatements, projectID, id, reason string, now time.Time) error {
	revoked, err := stmts.RevokeDelegations(ctx, projectID, id, now, reason)
	if err != nil {
		return err
	}
	for _, delegation := range revoked {
		if delegation.Type == domain.DelegationTypeConsent {
			if err := endConsentOf(ctx, stmts, delegation); err != nil {
				return err
			}
		}
		payload := domain.AuthzDelegationRevokedPayload{Reason: delegation.RevokedReason}
		if delegation.ID == id {
			payload.RevokedChildren = len(revoked) - 1
		}
		if err := emitDelegationEvent(ctx, stmts, domain.EventTypeAuthzDelegationRevoked, delegation, payload); err != nil {
			return err
		}
	}
	return nil
}

// endConsentOf deletes the consent a consent delegation is, with its
// client's refresh grants and unredeemed codes for the user, when the
// consent still names that delegation. A consent answered again since names
// a new delegation, and stands.
func endConsentOf(ctx context.Context, stmts AllStatements, delegation *domain.Delegation) error {
	consent, err := stmts.GetConsent(ctx, delegation.ProjectID, delegation.UserID, delegation.ClientID, delegation.Resource)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil
	}
	if err != nil {
		return err
	}
	if consent.DelegationID != delegation.ID {
		return nil
	}
	_, err = stmts.RevokeConsent(ctx, consent.ProjectID, consent.UserID, consent.ID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil
	}
	return err
}

// revokeUserDelegations revokes every active delegation of a user, as
// ending all of their grants does, and writes authz.delegation.revoked for
// each. The caller ends the user's consents and grants itself.
func revokeUserDelegations(ctx context.Context, stmts AllStatements, projectID, userID, reason string, now time.Time) error {
	revoked, err := stmts.RevokeUserDelegations(ctx, projectID, userID, now, reason)
	if err != nil {
		return err
	}
	for _, delegation := range revoked {
		if err := emitDelegationEvent(ctx, stmts, domain.EventTypeAuthzDelegationRevoked, delegation, domain.AuthzDelegationRevokedPayload{Reason: delegation.RevokedReason}); err != nil {
			return err
		}
	}
	return nil
}

// rememberConsentDelegation gives consent the delegation it is: the one it
// named before while that stands, with its scopes, session and expiry
// renewed, or a new one, which writes authz.delegation.created.
func rememberConsentDelegation(ctx context.Context, stmts AllStatements, consent *domain.Consent, loginConfigVersion string, now time.Time) error {
	previous, err := stmts.GetConsent(ctx, consent.ProjectID, consent.UserID, consent.ClientID, consent.Resource)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		previous, err = nil, nil
	}
	if err != nil {
		return err
	}
	delegation := &domain.Delegation{
		ProjectID: consent.ProjectID,
		Type:      domain.DelegationTypeConsent,
		UserID:    consent.UserID,
		ClientID:  consent.ClientID,
		Grantor:   consent.UserID,
		Resource:  consent.Resource,
		Scopes:    consent.Scopes,
		SessionID: consent.SessionID,
		ExpiresAt: consent.ExpiresAt,

		LoginConfigVersion: loginConfigVersion,
	}
	if previous != nil && previous.DelegationID != "" {
		stored, err := stmts.GetDelegation(ctx, consent.ProjectID, previous.DelegationID)
		if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok && err != nil {
			return err
		}
		if err == nil && stored.Active(now) {
			delegation.ID = stored.ID
			if err := stmts.UpdateDelegation(ctx, delegation); err == nil {
				consent.DelegationID = delegation.ID
				return nil
			} else if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
				return err
			}
			delegation.ID = ""
		}
	}
	if err := stmts.CreateDelegation(ctx, delegation); err != nil {
		return err
	}
	consent.DelegationID = delegation.ID
	return emitDelegationCreated(ctx, stmts, delegation)
}

// emitDelegationCreated writes authz.delegation.created for delegation.
func emitDelegationCreated(ctx context.Context, stmts AllStatements, delegation *domain.Delegation) error {
	return emitDelegationEvent(ctx, stmts, domain.EventTypeAuthzDelegationCreated, delegation, domain.AuthzDelegationCreatedPayload{
		Type:      delegation.Type,
		Resource:  delegation.Resource,
		Scopes:    nonNilScopes(delegation.Scopes),
		ParentID:  delegation.ParentID,
		Issuer:    delegation.Issuer,
		ExpiresAt: delegation.ExpiresAt,
	})
}

// emitDelegationEvent writes an authz.delegation.* event of delegation,
// whose envelope names the user acted for, who acts, the delegation and its
// grantor (agent-authority contracts §5).
func emitDelegationEvent(ctx context.Context, stmts AllStatements, eventType domain.EventType, delegation *domain.Delegation, payload any) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:           eventType,
		Category:       domain.EventCategoryAuthz,
		ProjectID:      delegation.ProjectID,
		EntityType:     delegationEntity,
		EntityID:       delegation.ID,
		UserID:         delegation.UserID,
		SessionID:      optionalString(delegation.SessionID),
		ClientID:       delegation.ClientID,
		DelegationID:   delegation.ID,
		Grantor:        delegation.Grantor,
		DelegationType: delegation.Type.EventDelegationType(),
		Payload:        payload,
	})
}

func nonNilScopes(scopes []string) []string {
	if scopes == nil {
		return []string{}
	}
	return scopes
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

// consentDelegation is the delegation of the consent userID gave clientID
// for resource, when there is one and it stands at now; nil when the client
// acts on no consent. A token issued to the client for the user names it,
// so the token ends when the consent is revoked (agent-authority contracts
// §2).
func consentDelegation(ctx context.Context, stmts AllStatements, projectID, userID, clientID, resource string, now time.Time) (*domain.Delegation, error) {
	consent, err := stmts.GetConsent(ctx, projectID, userID, clientID, resource)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if consent.DelegationID == "" {
		return nil, nil
	}
	delegation, err := stmts.GetDelegation(ctx, projectID, consent.DelegationID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !delegation.Active(now) {
		return nil, nil
	}
	return delegation, nil
}

// withDelegation names delegation, when there is one, on an event about a
// token issued under it (ADR 048 §5).
func withDelegation(spec audit.EmitSpec, delegation *domain.Delegation) audit.EmitSpec {
	if delegation == nil {
		return spec
	}
	spec.DelegationID = delegation.ID
	spec.Grantor = delegation.Grantor
	spec.DelegationType = delegation.Type.EventDelegationType()
	return spec
}

// delegationIDOf is delegation's id, empty for none.
func delegationIDOf(delegation *domain.Delegation) string {
	if delegation == nil {
		return ""
	}
	return delegation.ID
}
