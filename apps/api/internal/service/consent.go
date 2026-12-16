package service

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"slices"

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
	// RevokeMine deletes one of the person's consents and ends every refresh
	// grant its client holds for them. A consent the person does not have is
	// [domain.ErrConsentNotFound].
	RevokeMine(ctx context.Context, input RevokeMyConsentInput) error
	// RevokeAllMine ends every grant, unredeemed code and consent of the
	// person, a first-party client's that never asked for consent included
	// (ADR 082, amendment of 2026-12-03). A person with none is no error.
	RevokeAllMine(ctx context.Context, input RevokeAllMyConsentsInput) error
	// RevokeAllOfUser does what RevokeAllMine does, for an administrator who
	// ends another person's grants (ADR 082, amendment of 2026-12-03). The
	// caller has checked that they may; the event names the reason
	// admin_revoked.
	RevokeAllOfUser(ctx context.Context, input RevokeAllUserConsentsInput) error
}

// RevokeAllUserConsentsInput names the person whose grants an administrator
// ends.
type RevokeAllUserConsentsInput struct {
	ProjectID string
	UserID    string
}

// RevokeAllMyConsentsInput names the person.
type RevokeAllMyConsentsInput struct {
	ProjectID string
	UserID    string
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
	next := ""
	if len(page) > limit {
		page = page[:limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(page[len(page)-1].ID))
	}
	if err := s.nameClients(ctx, input.ProjectID, page); err != nil {
		return nil, "", err
	}
	return page, next, nil
}

// nameClients sets ClientName on each consent of page whose client an
// application of projectID stores, in one read for the whole page. A client no
// application holds keeps none. A client the request's release pins names from
// that release's application revision, in one more read for the page; a client
// it does not pin keeps the newest revision's name.
func (s *consentService) nameClients(ctx context.Context, projectID string, page []*domain.Consent) (err error) {
	ctx, end := startSpan(ctx, "ConsentService.nameClients")
	defer end(&err)

	var clientIDs []string
	for _, consent := range page {
		clientIDs = append(clientIDs, consent.ClientID)
	}
	slices.Sort(clientIDs)
	clientIDs = slices.Compact(clientIDs)
	if len(clientIDs) == 0 {
		return nil
	}
	stored, err := s.db.Statements().ListStoredClients(ctx, projectID, clientIDs)
	if err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		return domain.ErrInternal(err).WithMessage("failed to read the clients of the consents")
	}
	names := make(map[string]string, len(stored))
	for _, client := range stored {
		document, err := domain.ParseApplicationDocument(client.Document)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to parse stored application")
		}
		i := slices.IndexFunc(document.Clients, func(entry domain.ApplicationClientDocument) bool { return entry.Slug == client.Slug })
		if i < 0 {
			continue
		}
		names[client.ClientID] = cmp.Or(document.Clients[i].Name, document.Name)
	}
	pinned, err := s.pinnedClientNames(ctx, projectID, clientIDs)
	if err != nil {
		return err
	}
	for clientID, name := range pinned {
		names[clientID] = name
	}
	for _, consent := range page {
		consent.ClientName = names[consent.ClientID]
	}
	return nil
}

// pinnedClientNames returns the name of each of clientIDs the request's release
// pins through an application revision, read in one statement. It is empty when
// the request carries no release or the release pins no application.
func (s *consentService) pinnedClientNames(ctx context.Context, projectID string, clientIDs []string) (map[string]string, error) {
	resolution := RuntimeResolutionFromContext(ctx)
	if resolution == nil || resolution.Release == nil {
		return nil, nil
	}
	pins := resolution.Release.Pins(domain.ReleasePointerKindApplication)
	if len(pins) == 0 {
		return nil, nil
	}
	revisionIDs := make([]string, 0, len(pins))
	for _, pin := range pins {
		revisionIDs = append(revisionIDs, pin.RevisionID)
	}
	applications, err := s.db.Statements().ListApplicationRevisionsByID(ctx, projectID, revisionIDs)
	if err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return nil, mapped
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to read the applications the release pins")
	}
	wanted := make(map[string]bool, len(clientIDs))
	for _, clientID := range clientIDs {
		wanted[clientID] = true
	}
	names := make(map[string]string)
	for _, application := range applications {
		document, err := domain.ParseApplicationDocument(application.Document)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to parse the application the release pins")
		}
		for _, entry := range document.Clients {
			if entry.ClientID == nil || !wanted[*entry.ClientID] {
				continue
			}
			names[*entry.ClientID] = cmp.Or(entry.Name, document.Name)
		}
	}
	return names, nil
}

// RevokeMine implements [ConsentService].
func (s *consentService) RevokeMine(ctx context.Context, input RevokeMyConsentInput) (err error) {
	ctx, end := startSpan(ctx, "ConsentService.RevokeMine")
	defer end(&err)

	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		revoked, err := tx.Statements().RevokeConsent(ctx, input.ProjectID, input.UserID, input.ConsentID)
		if err != nil {
			return err
		}
		// The consent goes with its client's grants and unredeemed codes for
		// the person, so the revoke is recorded like the one that ends every
		// app's: one auth.token.revoked for the person, naming the client.
		// It is written whether or not a grant ended, since the consent did.
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthTokenRevoked,
			Category:   domain.EventCategoryAuth,
			ProjectID:  input.ProjectID,
			EntityType: refreshGrantEntity,
			UserID:     input.UserID,
			ClientID:   revoked.ClientID,
			Payload:    domain.AuthTokenRevokedPayload{Reason: domain.AuthTokenRevokedReasonAppDisconnected},
		})
	})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrConsentNotFound()
		}
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		if _, ok := errors.AsType[domain.Error](err); ok {
			return err
		}
		return domain.ErrInternal(err).WithMessage("failed to revoke the consent")
	}
	return nil
}

// endUserGrantsAction ends every grant, unredeemed code and consent of a
// person, whichever client holds it. It runs where the person's password is
// replaced for them (ADR 082, amendments of 2026-12-02 and 2026-12-03): the
// reset that gives back an account someone else may have held, who may have
// connected a client of their own, consented or first-party.
type endUserGrantsAction struct {
	ProjectID string
	UserID    string
}

func (a *endUserGrantsAction) Prepare(context.Context) error { return nil }

func (a *endUserGrantsAction) Apply(ctx context.Context, stmts AllStatements) error {
	return endUserGrants(ctx, stmts, a.ProjectID, a.UserID, domain.AuthTokenRevokedReasonPasswordSet)
}

// endUserGrants ends every grant, unredeemed code and consent of a person
// and writes one auth.token.revoked with reason and the number of grants
// that ended, so a person who fears someone got in leaves a trail. Ending
// no grant writes nothing, except when an administrator ends them: that
// acts on someone else's account, and may delete consents and codes while
// no grant ends, so it is recorded whatever it ended.
func endUserGrants(ctx context.Context, stmts AllStatements, projectID, userID, reason string) error {
	ended, err := stmts.EndUserGrants(ctx, projectID, userID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to end the person's grants")
	}
	if ended == 0 && reason != domain.AuthTokenRevokedReasonAdminRevoked {
		return nil
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthTokenRevoked,
		Category:   domain.EventCategoryAuth,
		ProjectID:  projectID,
		EntityType: refreshGrantEntity,
		UserID:     userID,
		Payload:    domain.AuthTokenRevokedPayload{Reason: reason, Count: ended},
	})
}

// RevokeAllMine implements [ConsentService].
func (s *consentService) RevokeAllMine(ctx context.Context, input RevokeAllMyConsentsInput) (err error) {
	ctx, end := startSpan(ctx, "ConsentService.RevokeAllMine")
	defer end(&err)

	return s.endAllGrants(ctx, input.ProjectID, input.UserID, domain.AuthTokenRevokedReasonAppsDisconnected)
}

// RevokeAllOfUser implements [ConsentService].
func (s *consentService) RevokeAllOfUser(ctx context.Context, input RevokeAllUserConsentsInput) (err error) {
	ctx, end := startSpan(ctx, "ConsentService.RevokeAllOfUser")
	defer end(&err)

	return s.endAllGrants(ctx, input.ProjectID, input.UserID, domain.AuthTokenRevokedReasonAdminRevoked)
}

// endAllGrants runs endUserGrants in a transaction of its own.
func (s *consentService) endAllGrants(ctx context.Context, projectID, userID, reason string) error {
	err := s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		return endUserGrants(ctx, tx.Statements(), projectID, userID, reason)
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return domain.ErrUnavailable().WithParent(err)
		}
		if _, ok := errors.AsType[domain.Error](err); ok {
			return err
		}
		return domain.ErrInternal(err).WithMessage("failed to end the grants")
	}
	return nil
}
