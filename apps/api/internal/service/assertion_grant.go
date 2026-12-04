package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// AssertionGrantService issues access tokens on identity assertions of
// trusted issuers: the JWT bearer grant (RFC 7523 §2.1, ADR 082, amendment
// of 2026-12-04). The caller has checked the assertion: its issuer, its
// signature, its audience, its client and its times. This service checks
// the rest, which needs the database: that the assertion is used once, and
// that the person it names may be signed in.
type AssertionGrantService interface {
	// Grant answers a checked assertion with an access token and no refresh
	// token, writing auth.token.issued. A jti the issuer used before is
	// [ErrAssertionReplayed]; a person who may not be signed in is an
	// [*AssertionUserRefusedError]. The jti is used up by either refusal.
	Grant(ctx context.Context, input AssertionGrantInput) (IssuedTokens, error)
}

// AssertionGrantInput is a checked assertion and what it is asked for.
type AssertionGrantInput struct {
	// ProjectID is the project whose issuer accepts the assertion.
	ProjectID string
	// Issuer is that issuer, which the access token names.
	Issuer string
	// AssertionIssuer is the trusted issuer that signed the assertion.
	AssertionIssuer string
	// TeamIDs are the teams of ProjectID the issuer's connection maps
	// people into: only an active member of one of them is signed in.
	TeamIDs []string
	// Email is the assertion's email: the person is the project's user with
	// that email, compared case-insensitively.
	Email string
	// JTI is the assertion's jti, and ExpiresAt its exp.
	JTI       string
	ExpiresAt time.Time
	// ClientID is the client the assertion was issued to.
	ClientID string
	// Resource is the API the token is for, and Scopes the scopes it holds.
	Resource string
	Scopes   []string
}

// ErrAssertionReplayed refuses an assertion whose jti its issuer used before.
var ErrAssertionReplayed = errors.New("the assertion was used before")

// AssertionUserRefusedError refuses an assertion that names a person who may
// not be signed in. Cause says why, in words the client may show the person.
type AssertionUserRefusedError struct{ Cause string }

func (e *AssertionUserRefusedError) Error() string { return e.Cause }

type assertionGrantService struct {
	db   StatementPool
	keys KeyService
	now  func() time.Time
}

func NewAssertionGrantService(db StatementPool, keys KeyService) AssertionGrantService {
	return &assertionGrantService{db: db, keys: keys, now: time.Now}
}

// Grant implements [AssertionGrantService].
func (s *assertionGrantService) Grant(ctx context.Context, input AssertionGrantInput) (_ IssuedTokens, err error) {
	ctx, end := startSpan(ctx, "AssertionGrantService.Grant")
	defer end(&err)

	switch {
	case input.ProjectID == "", input.Issuer == "", input.AssertionIssuer == "", len(input.TeamIDs) == 0,
		input.Email == "", input.JTI == "", input.ClientID == "", input.Resource == "":
		return IssuedTokens{}, domain.ErrInternal(nil).WithMessage("an assertion grant needs a checked assertion")
	}
	signer, err := s.keys.GetProjectSigner(ctx, input.ProjectID, domain.SigningKeyPurposeToken, (&jose.SignerOptions{}).WithType("at+jwt"))
	if err != nil {
		return IssuedTokens{}, err
	}
	var (
		issued  IssuedTokens
		refusal error
	)
	// Two first assertions of one person race to give the grant: the one
	// that loses meets the other's grant on its second attempt.
	for attempt := 0; ; attempt++ {
		err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
			issued, refusal = IssuedTokens{}, nil
			var err error
			issued, refusal, err = grantOnAssertion(ctx, tx.Statements(), signer, input, s.now())
			return err
		})
		if _, ok := errors.AsType[*database.UniqueError](err); ok && attempt == 0 {
			continue
		}
		break
	}
	if err != nil {
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return IssuedTokens{}, domain.ErrUnavailable().WithParent(err)
		}
		if _, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(err) {
			return IssuedTokens{}, err
		}
		return IssuedTokens{}, domain.ErrInternal(err).WithMessage("failed to grant on the assertion")
	}
	if refusal != nil {
		return IssuedTokens{}, refusal
	}
	return issued, nil
}

// grantOnAssertion is one attempt at Grant, inside its transaction. A
// refusal returns a nil error, so the jti it used up commits.
func grantOnAssertion(ctx context.Context, stmts AllStatements, signer jose.Signer, input AssertionGrantInput, now time.Time) (IssuedTokens, error, error) {
	// The jti is hashed, so text of any length is stored in a fixed width,
	// and remembered until the assertion is refused on its exp anyway.
	sum := sha256.Sum256([]byte(input.JTI))
	fresh, err := stmts.UseAssertionJTI(ctx, input.ProjectID, input.AssertionIssuer, hex.EncodeToString(sum[:]),
		input.ExpiresAt.Add(domain.AssertionClockSkew), now)
	if err != nil {
		return IssuedTokens{}, nil, err
	}
	if !fresh {
		return IssuedTokens{}, ErrAssertionReplayed, nil
	}

	user, refusal, err := assertionUser(ctx, stmts, input)
	if err != nil || refusal != nil {
		return IssuedTokens{}, refusal, err
	}

	grant, err := assertionGrant(ctx, stmts, input, user.ID, now)
	if err != nil {
		return IssuedTokens{}, nil, err
	}
	accessToken, tokenID, expiresIn, err := signAccessToken(stmts, signer, accessTokenGrant{
		Issuer:   input.Issuer,
		UserID:   user.ID,
		GrantID:  grant.ID,
		ClientID: input.ClientID,
		Resource: input.Resource,
		Scopes:   input.Scopes,
		Lifetime: domain.AssertionAccessTokenTTL,
	}, nil, now)
	if err != nil {
		return IssuedTokens{}, nil, err
	}
	if err := emitAuthTokenIssued(ctx, stmts, input.ProjectID, tokenID, nil, &user.ID, input.Scopes, input.ClientID); err != nil {
		return IssuedTokens{}, nil, err
	}
	return IssuedTokens{AccessToken: accessToken, ExpiresIn: expiresIn, Scopes: input.Scopes}, nil, nil
}

// assertionUser is the person the assertion names, when they may be signed
// in: the one user of the project whose email is the assertion's, active,
// and an active member of an active team the issuer's connection maps into.
// No user is created; the email is never matched as part of another
// identifier.
func assertionUser(ctx context.Context, stmts AllStatements, input AssertionGrantInput) (*domain.User, error, error) {
	user, err := stmts.GetUser(ctx, database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID), UserQueryOptions{
		Attributes:           []domain.Attribute{{Key: domain.AttributeKey(assertionEmailKey), Value: input.Email}},
		UniqueAttributesOnly: true,
	})
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, &AssertionUserRefusedError{Cause: "no account has this email address"}, nil
	}
	if _, ok := errors.AsType[*database.MultipleRowsFoundError](err); ok {
		return nil, &AssertionUserRefusedError{Cause: "the email address does not name one account"}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	// The lookup compares unique values folded; the address is compared
	// whole here too, so a folding the lookup may do is never more.
	value, _ := user.Attributes.Get(domain.AttributeKey(assertionEmailKey))
	if stored, ok := value.(string); !ok || !strings.EqualFold(stored, input.Email) {
		return nil, &AssertionUserRefusedError{Cause: "no account has this email address"}, nil
	}
	if user.Metadata.Status != domain.UserStatusActive {
		return nil, &AssertionUserRefusedError{Cause: "the account is not active"}, nil
	}
	// The teams are few, and read in the mapping's order. A team that is
	// gone or not active gives nobody a way in; the first the person is an
	// active member of does.
	refusal := &AssertionUserRefusedError{Cause: "the account is not a member of a team this organization signs in to"}
	for _, teamID := range input.TeamIDs {
		team, err := stmts.GetTeam(ctx, database.And(
			database.Equal(database.Col(domain.TeamFieldProjectID), input.ProjectID),
			database.Equal(database.Col(domain.TeamFieldID), teamID),
		))
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if team.Status != domain.TeamStatusActive {
			refusal = &AssertionUserRefusedError{Cause: "the team this organization signs in to is not active"}
			continue
		}
		membership, err := stmts.GetTeamMembership(ctx, input.ProjectID, teamID, user.ID)
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if membership.Status == domain.MembershipStatusActive {
			return user, nil, nil
		}
		refusal = &AssertionUserRefusedError{Cause: "the account is not an active member of a team this organization signs in to"}
	}
	return nil, refusal, nil
}

// assertionEmailKey is the user property an assertion's email is matched
// against.
const assertionEmailKey = "email"

// assertionGrant is the grant the issuer's assertions gave the client for
// userID: the one there is, or a new one. A grant that would end within the
// token it is to carry ends, and a new one is given.
func assertionGrant(ctx context.Context, stmts AllStatements, input AssertionGrantInput, userID string, now time.Time) (*domain.RefreshGrant, error) {
	grant, err := stmts.GetAssertionGrant(ctx, input.ProjectID, userID, input.ClientID, input.AssertionIssuer)
	if err == nil && now.Add(domain.AssertionAccessTokenTTL).Before(grant.ExpiresAt) {
		return grant, nil
	}
	if err == nil {
		if err := endRefreshGrant(ctx, stmts, grant, ""); err != nil {
			return nil, err
		}
	} else if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return nil, err
	}
	grant = &domain.RefreshGrant{
		ProjectID:       input.ProjectID,
		ClientID:        input.ClientID,
		UserID:          userID,
		AssertionIssuer: input.AssertionIssuer,
		ExpiresAt:       now.Add(domain.RefreshGrantAbsoluteTTL),
	}
	if err := stmts.CreateRefreshGrant(ctx, grant); err != nil {
		return nil, err
	}
	return grant, nil
}
