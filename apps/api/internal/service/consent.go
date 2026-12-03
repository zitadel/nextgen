package service

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ConsentService lists and revokes a person's own consents (ADR 082 §8,
// amendment of 2026-12-02).
type ConsentService interface {
	// ListMine returns a page of the person's consents, the last answered
	// first, and the token of the next page, empty after the last.
	ListMine(ctx context.Context, input ListMyConsentsInput) (consents []*domain.Consent, nextPage string, err error)
	// RevokeMine deletes one of the person's consents and ends every refresh
	// grant its client holds for them. A consent the person does not have is
	// [domain.ErrConsentNotFound].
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
}

// NewConsentService builds the service over db.
func NewConsentService(db StatementPool) ConsentService {
	return &consentService{db: db}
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

// RevokeMine implements [ConsentService].
func (s *consentService) RevokeMine(ctx context.Context, input RevokeMyConsentInput) (err error) {
	ctx, end := startSpan(ctx, "ConsentService.RevokeMine")
	defer end(&err)

	if _, err := s.db.Statements().RevokeConsent(ctx, input.ProjectID, input.UserID, input.ConsentID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrConsentNotFound()
		}
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		return domain.ErrInternal(err).WithMessage("failed to revoke the consent")
	}
	return nil
}

// endConsentsAction revokes every consent of a person, as revokeMyConsent
// revokes one: each client's refresh grants and unredeemed codes for them
// end with it. It runs where the person's password is replaced for them
// (ADR 082, amendment of 2026-12-02): the reset that gives back an account
// someone else may have held.
type endConsentsAction struct {
	ProjectID string
	UserID    string
}

func (a *endConsentsAction) Prepare(context.Context) error { return nil }

func (a *endConsentsAction) Apply(ctx context.Context, stmts AllStatements) error {
	consents, err := stmts.ListUserConsents(ctx, a.ProjectID, a.UserID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to list the consents to end")
	}
	for _, consent := range consents {
		if _, err := stmts.RevokeConsent(ctx, a.ProjectID, a.UserID, consent.ID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				continue
			}
			return domain.ErrInternal(err).WithMessage("failed to end a consent")
		}
	}
	return nil
}
