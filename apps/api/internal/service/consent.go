package service

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ConsentService lists and revokes a person's own consents (ADR 082 §8,
// amendment of 2026-12-02).
type ConsentService interface {
	// ListMine returns a page of the person's consents, the last answered
	// first, and the token of the next page, empty after the last.
	ListMine(ctx context.Context, input ListMyConsentsInput) (consents []*domain.Consent, nextPage string, err error)
	// RevokeMine deletes one of the person's consents and, with it, ends
	// every refresh grant its client holds for them and every personal access
	// token the client created for them. A consent the person does not have
	// is [domain.ErrConsentNotFound].
	RevokeMine(ctx context.Context, input RevokeMyConsentInput) error
}

// ListMyConsentsInput names the person and the page.
type ListMyConsentsInput struct {
	ProjectID string
	UserID    string
	PageToken string
	Limit     int
}

// RevokeMyConsentInput names the person and the consent.
type RevokeMyConsentInput struct {
	ProjectID string
	UserID    string
	ConsentID string
}

type consentService struct {
	db StatementPool
	// tokenProjectID is the project whose people hold personal access
	// tokens (ADR 095 §1); empty for a deployment without one.
	tokenProjectID string
}

// NewConsentService builds the service over db. tokenProjectID is the
// project whose people hold personal access tokens: a consent revoked there
// ends the PATs its client created.
func NewConsentService(db StatementPool, tokenProjectID string) ConsentService {
	return &consentService{db: db, tokenProjectID: tokenProjectID}
}

// ListMine implements [ConsentService]. A person holds a consent per client
// and API they answered, a short list, so it is read whole and paged here: a
// page token is the ID of the last consent of the page before.
func (s *consentService) ListMine(ctx context.Context, input ListMyConsentsInput) (_ []*domain.Consent, _ string, err error) {
	ctx, end := startSpan(ctx, "ConsentService.ListMine")
	defer end(&err)

	consents, err := s.db.Statements().ListUserConsents(ctx, input.ProjectID, input.UserID)
	if err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return nil, "", mapped
		}
		return nil, "", domain.ErrInternal(err).WithMessage("failed to list the consents")
	}
	start := 0
	if input.PageToken != "" {
		after, err := base64.RawURLEncoding.DecodeString(input.PageToken)
		at := slices.IndexFunc(consents, func(consent *domain.Consent) bool { return consent.ID == string(after) })
		if err != nil || at < 0 {
			return nil, "", domain.ErrRequestInvalid().WithDetails("invalid page token")
		}
		start = at + 1
	}
	page := consents[start:]
	limit := normalizeLimit(input.Limit)
	if len(page) <= limit {
		return page, "", nil
	}
	page = page[:limit]
	return page, base64.RawURLEncoding.EncodeToString([]byte(page[len(page)-1].ID)), nil
}

// RevokeMine implements [ConsentService]. The consent and what ends with it
// end in one transaction.
func (s *consentService) RevokeMine(ctx context.Context, input RevokeMyConsentInput) (err error) {
	ctx, end := startSpan(ctx, "ConsentService.RevokeMine")
	defer end(&err)

	now := time.Now().UTC()
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		return revokeConsent(ctx, tx.Statements(), s.tokenProjectID, input.ProjectID, input.UserID, input.ConsentID, now)
	})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrConsentNotFound()
		}
		if e, ok := errors.AsType[domain.Error](err); ok {
			return e
		}
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		return domain.ErrInternal(err).WithMessage("failed to revoke the consent")
	}
	return nil
}

// revokeConsent deletes the consent id of userID, with its client's refresh
// grants and unredeemed codes for them (RevokeConsent), and ends the personal
// access tokens that client created for them. An unknown consent is the
// storage's [database.NoRowFoundError], left for the caller to read.
func revokeConsent(ctx context.Context, stmts AllStatements, tokenProjectID, projectID, userID, id string, now time.Time) error {
	revoked, err := stmts.RevokeConsent(ctx, projectID, userID, id)
	if err != nil {
		return err
	}
	if tokenProjectID == "" || projectID != tokenProjectID {
		return nil
	}
	return endClientPersonalAccessTokens(ctx, stmts, projectID, userID, revoked.ClientID, now)
}

// endClientPersonalAccessTokens ends the personal access tokens clientID
// created for userID that have not expired, in the transaction of the
// revoked consent, and records one auth.token.revoked that names the client,
// why and how many (ADR 095 §3, §6). Like the refresh grants, they end by
// client: any consent of the client ends all of them. The caller runs it only
// in the project whose people hold PATs (ADR 095 §1), so a consent of any
// other project costs no statement. A PAT a Console session created names no
// client and stays. Ending none records nothing.
func endClientPersonalAccessTokens(ctx context.Context, stmts AllStatements, projectID, userID, clientID string, now time.Time) error {
	if clientID == "" {
		return nil
	}
	ended, err := stmts.DeletePersonalAccessTokensByClientID(ctx, projectID, userID, clientID, now)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to end the personal access tokens the client created")
	}
	if ended == 0 {
		return nil
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthTokenRevoked,
		Category:   domain.EventCategoryAuth,
		ProjectID:  projectID,
		EntityType: "token",
		UserID:     userID,
		ClientID:   clientID,
		Payload: domain.AuthTokenRevokedPayload{
			Reason: domain.AuthTokenRevokedReasonConsentRevoked,
			Type:   domain.TokenTypePersonalAccessToken.String(),
			Count:  ended,
		},
	})
}

// endConsentsAction revokes every consent of a person, as revokeMyConsent
// revokes one: each client's refresh grants, unredeemed codes and personal
// access tokens for them end with it. It runs where the person's password is
// replaced for them (ADR 082, amendment of 2026-12-02): the reset that gives
// back an account someone else may have held. That password set has already
// ended every live PAT of the person, earlier in the same transaction, so
// the consents find none left to end and record nothing more.
type endConsentsAction struct {
	ProjectID string
	UserID    string
	// tokenProjectID is the project whose people hold personal access
	// tokens; empty ends none.
	tokenProjectID string
}

func (a *endConsentsAction) Prepare(context.Context) error { return nil }

func (a *endConsentsAction) Apply(ctx context.Context, stmts AllStatements) error {
	consents, err := stmts.ListUserConsents(ctx, a.ProjectID, a.UserID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to list the consents to end")
	}
	now := time.Now().UTC()
	for _, consent := range consents {
		if err := revokeConsent(ctx, stmts, a.tokenProjectID, a.ProjectID, a.UserID, consent.ID, now); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				continue
			}
			if e, ok := errors.AsType[domain.Error](err); ok {
				return e
			}
			return domain.ErrInternal(err).WithMessage("failed to end a consent")
		}
	}
	return nil
}
