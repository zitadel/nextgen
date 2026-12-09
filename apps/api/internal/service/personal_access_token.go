package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// PersonalAccessTokenService creates, lists, revokes and verifies the
// personal access tokens of the people homed in the platform project
// (ADR 095).
type PersonalAccessTokenService interface {
	// Create stores a PAT for the person input names and returns its record
	// and the token, which nothing returns again.
	Create(ctx context.Context, input CreatePersonalAccessTokenInput) (*domain.Token, string, error)
	// List pages through the PATs of the person input names, newest first.
	List(ctx context.Context, input ListPersonalAccessTokensInput) (*database.ListResult[*domain.Token], error)
	// Revoke deletes the PAT tokenID of userID, homed in projectID. Another
	// person's PAT, or none, is [domain.ErrPersonalAccessTokenNotFound].
	Revoke(ctx context.Context, projectID, userID, tokenID string) error
	// Verify checks a presented PAT: that it is well formed, that its record
	// is a PAT of the platform project with this secret and is unexpired,
	// and that its owner is active. It answers the record. A PAT it refuses
	// is [domain.ErrInvalidToken] or [domain.ErrTokenRevoked]; any other
	// error is a server fault.
	Verify(ctx context.Context, bearer string) (*domain.Token, error)
}

// CreatePersonalAccessTokenInput is what a person asks a PAT for, with what
// the credential they ask with may give (domain.NewPersonalAccessTokenInput).
type CreatePersonalAccessTokenInput struct {
	// ProjectID is the project the person is homed in. Only the platform
	// project's people hold PATs.
	ProjectID string
	UserID    string
	Name      string
	Scopes    []string
	ExpiresAt time.Time
	// Ceiling and Limited are the scopes of the token the request came with;
	// a Console session is not limited.
	Ceiling []string
	Limited bool
	// ClientID is the client of that token; empty for a Console session.
	ClientID string
	// SessionID is the session the request came with: the Console session,
	// or the one a token issued for the person was issued in. Every request
	// must name one, and it must have signed in no earlier than the person's
	// current password was set ([domain.SignedInWithPassword]). A request
	// that is not Limited must also have signed in recently
	// ([domain.SignedInRecently]); a token issued for the person is held to
	// its create scope instead, which the person ticked at consent.
	SessionID string
}

// ListPersonalAccessTokensInput pages through one person's PATs.
type ListPersonalAccessTokensInput struct {
	// ProjectID is the project the person is homed in.
	ProjectID string
	UserID    string
	PageToken string
	Limit     int
}

type personalAccessTokenService struct {
	pool StatementPool
	// platformProjectID is the project whose people hold PATs and where their
	// records are. Empty refuses every PAT.
	platformProjectID string
	// allowed are the scopes a PAT may hold: those a token issued for a
	// person can be used with.
	allowed func() ([]string, error)
	now     func() time.Time
}

// NewPersonalAccessTokenService serves the PATs of platformProjectID's people.
// allowed lists the scopes a PAT may be created with.
func NewPersonalAccessTokenService(pool StatementPool, platformProjectID string, allowed func() ([]string, error)) PersonalAccessTokenService {
	return &personalAccessTokenService{
		pool:              pool,
		platformProjectID: platformProjectID,
		allowed:           allowed,
		now:               time.Now,
	}
}

func (s *personalAccessTokenService) Create(ctx context.Context, input CreatePersonalAccessTokenInput) (_ *domain.Token, _ string, err error) {
	ctx, end := startSpan(ctx, "PersonalAccessTokenService.Create")
	defer end(&err)

	if s.platformProjectID == "" || input.ProjectID != s.platformProjectID {
		return nil, "", domain.ErrPersonalAccessTokenOwnerNotPlatform()
	}
	allowed, err := s.allowed()
	if err != nil {
		return nil, "", domain.ErrInternal(err).WithMessage("failed to read the scopes a personal access token may hold")
	}
	record, secret, err := domain.NewPersonalAccessToken(domain.NewPersonalAccessTokenInput{
		ProjectID: input.ProjectID,
		UserID:    input.UserID,
		Name:      input.Name,
		Scopes:    input.Scopes,
		ExpiresAt: input.ExpiresAt,
		Allowed:   allowed,
		Ceiling:   input.Ceiling,
		Limited:   input.Limited,
		ClientID:  input.ClientID,
	}, s.now())
	if err != nil {
		return nil, "", err
	}

	err = s.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		// Read with the write, so a password set that commits first is seen:
		// SQLite's one writer and Spanner's serializable transactions then
		// leave no gap. Postgres reads committed data without a lock on the
		// user, so there a set that commits between this read and the commit
		// below still lets the token through.
		if err := s.signedIn(ctx, tx.Statements(), input); err != nil {
			return err
		}
		if err := s.underTheCap(ctx, tx.Statements(), record.UserID); err != nil {
			return err
		}
		if err := tx.Statements().CreateToken(ctx, record); err != nil {
			return err
		}
		owner := record.UserID
		actorType := domain.EventActorTypeHuman
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthTokenIssued,
			Category:   domain.EventCategoryAuth,
			ProjectID:  record.ProjectID,
			EntityType: "token",
			EntityID:   record.TokenID,
			UserID:     owner,
			ActorID:    &owner,
			ActorType:  &actorType,
			ClientID:   record.ClientID,
			Payload: domain.AuthTokenIssuedPayload{
				Scopes:    record.Scope,
				ClientID:  record.ClientID,
				Type:      domain.TokenTypePersonalAccessToken.String(),
				ExpiresAt: record.ExpiresAt,
			},
		})
	})
	if err != nil {
		return nil, "", personalAccessTokenStorageError(err, "failed to store the personal access token")
	}
	return record, domain.PersonalAccessTokenString(record.TokenID, secret), nil
}

// signedIn refuses a PAT to a credential whose sign-in does not hold
// (ADR 095 §3, §5). Whatever the credential, its session must be the
// person's own and must have signed in no earlier than their current
// password was set: a session, or a token issued in one, from before a new
// password creates nothing. A Console session must also have signed in
// within [domain.PersonalAccessTokenSignInWindow]; a token issued for the
// person is held to its create scope instead. A credential with no session
// is refused the same way, so nothing creates a PAT unheld.
//
// The session is read where it is stored: the token a request presents says
// when the session began, not when its person last signed in.
func (s *personalAccessTokenService) signedIn(ctx context.Context, stmts AllStatements, input CreatePersonalAccessTokenInput) error {
	if input.SessionID == "" {
		return domain.PersonalAccessTokenSignInRequired(domain.SignInTooOld)
	}
	session, err := stmts.GetSessionByID(ctx, input.ProjectID, input.SessionID)
	if errors.Is(err, domain.ErrSessionNotFound()) {
		return domain.PersonalAccessTokenSignInRequired(domain.SignInTooOld)
	}
	if err != nil {
		return signInReadFault(err, "failed to read the session that creates the personal access token")
	}
	if session.UserID == nil || *session.UserID != input.UserID {
		return domain.PersonalAccessTokenSignInRequired(domain.SignInTooOld)
	}
	if !input.Limited && !domain.SignedInRecently(session, s.now()) {
		return domain.PersonalAccessTokenSignInRequired(domain.SignInTooOld)
	}
	password, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), input.ProjectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), input.UserID),
	))
	if _, none := errors.AsType[*database.NoRowFoundError](err); none {
		// A person with no password has none a sign-in could predate.
		return nil
	}
	if err != nil {
		return signInReadFault(err, "failed to read when the person's password was set")
	}
	if !domain.SignedInWithPassword(session, password.CreatedAt) {
		return domain.PersonalAccessTokenSignInRequired(domain.SignInBeforePassword)
	}
	return nil
}

// signInReadFault keeps a failed read a failure: an unavailable store
// answers 503 and anything else 500, never a refusal. The cause stays in the
// chain, which is what lets Spanner replay an aborted transaction.
func signInReadFault(err error, message string) error {
	if _, unavailable := errors.AsType[*database.UnavailableError](err); unavailable {
		return domain.ErrUnavailable().WithParent(err)
	}
	return domain.ErrInternal(err).WithMessage(message)
}

// endPersonalAccessTokens ends the personal access tokens of userID that
// have not expired, in the transaction of the change that calls for it, and
// records one auth.token.revoked that names why and how many (ADR 095 §3).
// The caller runs it only in the project whose people hold any. Ending none
// records nothing.
func endPersonalAccessTokens(ctx context.Context, stmts AllStatements, projectID, userID, reason string, now time.Time) error {
	ended, err := stmts.DeletePersonalAccessTokensByUserID(ctx, projectID, userID, now)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to end the user's personal access tokens")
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
		Payload: domain.AuthTokenRevokedPayload{
			Reason: reason,
			Type:   domain.TokenTypePersonalAccessToken.String(),
			Count:  ended,
		},
	})
}

// capWindow is how many of a person's newest PATs underTheCap reads. Every
// live one was created within the longest lifetime, so it is among them
// unless the person created this many since.
const capWindow = 10 * domain.PersonalAccessTokenMaxLive

// underTheCap refuses a PAT to a person who holds
// [domain.PersonalAccessTokenMaxLive] that have not expired. Expired ones
// stay until they are purged, so they are read and passed over, not counted.
func (s *personalAccessTokenService) underTheCap(ctx context.Context, stmts AllStatements, userID string) error {
	newest, err := stmts.ListTokens(ctx, &database.ListOptions[domain.TokenField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TokenFieldProjectID), s.platformProjectID),
			database.Equal(database.Col(domain.TokenFieldUserID), userID),
			database.Equal(database.Col(domain.TokenFieldType), domain.TokenTypePersonalAccessToken.String()),
		),
		Pagination: database.Page[domain.TokenField]{
			Limit: capWindow,
			OrderBy: database.OrderBy[domain.TokenField]{
				Columns:   []database.Column[domain.TokenField]{database.Col(domain.TokenFieldCreatedAt), database.Col(domain.TokenFieldTokenID)},
				Direction: database.OrderDesc,
			},
		},
	})
	if err != nil {
		return mapListError(err, "failed to count personal access tokens")
	}
	now, live := s.now(), 0
	for _, token := range newest.Items {
		if token.ExpiresAt != nil && token.ExpiresAt.After(now) {
			live++
		}
	}
	if live >= domain.PersonalAccessTokenMaxLive {
		return domain.ErrPersonalAccessTokenInvalid().WithMessage(fmt.Sprintf(
			"You hold %d personal access tokens that have not expired, the most a person may. Revoke one you no longer use, then create this one.",
			domain.PersonalAccessTokenMaxLive))
	}
	return nil
}

func (s *personalAccessTokenService) List(ctx context.Context, input ListPersonalAccessTokensInput) (_ *database.ListResult[*domain.Token], err error) {
	ctx, end := startSpan(ctx, "PersonalAccessTokenService.List")
	defer end(&err)

	if s.platformProjectID == "" || input.ProjectID != s.platformProjectID {
		return nil, domain.ErrPersonalAccessTokenOwnerNotPlatform()
	}
	result, err := s.pool.Statements().ListTokens(ctx, &database.ListOptions[domain.TokenField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TokenFieldProjectID), s.platformProjectID),
			database.Equal(database.Col(domain.TokenFieldUserID), input.UserID),
			database.Equal(database.Col(domain.TokenFieldType), domain.TokenTypePersonalAccessToken.String()),
		),
		Pagination: database.Page[domain.TokenField]{
			Limit:  uint32(normalizeLimit(input.Limit)),
			Cursor: []byte(input.PageToken),
			OrderBy: database.OrderBy[domain.TokenField]{
				Columns: []database.Column[domain.TokenField]{
					database.Col(domain.TokenFieldCreatedAt),
					// token_id breaks ties so the page is deterministic.
					database.Col(domain.TokenFieldTokenID),
				},
				Direction: database.OrderDesc,
			},
		},
	})
	if err != nil {
		return nil, mapListError(err, "failed to list personal access tokens")
	}
	return result, nil
}

func (s *personalAccessTokenService) Revoke(ctx context.Context, projectID, userID, tokenID string) (err error) {
	ctx, end := startSpan(ctx, "PersonalAccessTokenService.Revoke")
	defer end(&err)

	if s.platformProjectID == "" || projectID != s.platformProjectID {
		return domain.ErrPersonalAccessTokenOwnerNotPlatform()
	}
	err = s.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		record, err := tx.Statements().GetTokenByID(ctx, s.platformProjectID, tokenID)
		if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
			return domain.ErrPersonalAccessTokenNotFound()
		}
		if err != nil {
			return err
		}
		// Someone else's PAT, or a token of another kind, answers as one that
		// does not exist, so the call tells nothing about it.
		if record.Type != domain.TokenTypePersonalAccessToken || record.UserID != userID {
			return domain.ErrPersonalAccessTokenNotFound()
		}
		deleted, err := tx.Statements().DeleteTokenByID(ctx, s.platformProjectID, tokenID)
		if err != nil {
			return err
		}
		if !deleted {
			return domain.ErrPersonalAccessTokenNotFound()
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthTokenRevoked,
			Category:   domain.EventCategoryAuth,
			ProjectID:  s.platformProjectID,
			EntityType: "token",
			EntityID:   tokenID,
			UserID:     record.UserID,
			Payload:    domain.AuthTokenRevokedPayload{},
		})
	})
	if err != nil {
		return personalAccessTokenStorageError(err, "failed to revoke the personal access token")
	}
	return nil
}

func (s *personalAccessTokenService) Verify(ctx context.Context, bearer string) (_ *domain.Token, err error) {
	ctx, end := startSpan(ctx, "PersonalAccessTokenService.Verify")
	defer end(&err)
	start := time.Now()
	defer func() {
		metrics.RecordCredentialValidation(ctx, credentialResult(err), time.Since(start))
	}()

	// A malformed PAT, or one with a wrong checksum, is refused before any
	// read.
	tokenID, secret, err := domain.ParsePersonalAccessToken(bearer)
	if err != nil {
		return nil, err
	}
	if s.platformProjectID == "" {
		return nil, domain.ErrInvalidToken()
	}
	record, err := s.pool.Statements().GetTokenByID(ctx, s.platformProjectID, tokenID)
	revocation := metrics.RevocationError
	defer func() { metrics.RecordRevocationCheck(ctx, revocation) }()
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		revocation = metrics.RevocationRevoked
		return nil, domain.ErrTokenRevoked()
	}
	if err != nil {
		return nil, verifierFault(err, "failed to read the personal access token")
	}
	// The record must be a PAT of a person with this very secret; the hashes
	// are compared in constant time (ADR 095 §4).
	if record.Type != domain.TokenTypePersonalAccessToken || record.UserID == "" ||
		!domain.PersonalAccessTokenSecretMatches(record, secret) {
		revocation = metrics.RevocationActive
		return nil, domain.ErrInvalidToken()
	}
	if record.ExpiresAt == nil || !record.Active(s.now()) {
		revocation = metrics.RevocationRevoked
		return nil, domain.ErrTokenRevoked()
	}
	revocation = metrics.RevocationActive
	owner, err := activeUser(ctx, s.pool.Statements(), record.ProjectID, record.UserID)
	if err != nil {
		return nil, verifierFault(err, "failed to read the personal access token's owner")
	}
	if owner == nil {
		return nil, domain.ErrTokenRevoked()
	}
	return record, nil
}

// personalAccessTokenStorageError keeps a domain error as it is and turns
// anything else into a server fault, an unavailable store into a 503.
func personalAccessTokenStorageError(err error, message string) error {
	if e, ok := errors.AsType[domain.Error](err); ok {
		return e
	}
	if mapped := mapStorageError(err); mapped != err {
		return mapped
	}
	return domain.ErrInternal(err).WithMessage(message)
}

var _ PersonalAccessTokenService = (*personalAccessTokenService)(nil)
