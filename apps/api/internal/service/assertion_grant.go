package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// AssertionGrantService issues access tokens on identity assertions (ID-JAG)
// of a project's trusted issuers: the JWT bearer grant (RFC 7523 §2.1). The
// caller checks the assertion itself: its signature with the issuer's keys,
// its type, audience, client and times. This service checks what needs the
// database: that the issuer is trusted, that the jti is used once, and who
// the user is.
type AssertionGrantService struct {
	db   StatementPool
	keys KeyService
	now  func() time.Time
}

// NewAssertionGrantService builds the service.
func NewAssertionGrantService(db StatementPool, keys KeyService) *AssertionGrantService {
	return &AssertionGrantService{db: db, keys: keys, now: time.Now}
}

// TrustedAssertionIssuer is an issuer whose identity assertions a project
// accepts: a team's enabled trusted issuer, while the team is active.
type TrustedAssertionIssuer struct {
	Issuer string
	// TeamID is the team that trusts the issuer: its active members are
	// the people the issuer's assertions can name.
	TeamID string
}

// Trusted is the trusted issuer of projectID whose issuer is issuer,
// compared whole, or nil when the project trusts no such issuer: none is
// one, or the one it was is turned off or its team is not active.
func (s *AssertionGrantService) Trusted(ctx context.Context, projectID, issuer string) (_ *TrustedAssertionIssuer, err error) {
	ctx, end := startSpan(ctx, "AssertionGrantService.Trusted")
	defer end(&err)

	if issuer == "" {
		return nil, nil
	}
	trusted, err := s.db.Statements().GetActiveTrustedIssuerByIssuer(ctx, projectID, issuer)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, assertionGrantError(err, "failed to read the project's trusted issuers")
	}
	return &TrustedAssertionIssuer{Issuer: trusted.Issuer, TeamID: trusted.TeamID}, nil
}

// AssertionGrantInput is a checked assertion of a trusted issuer and what
// the client asked for with it.
type AssertionGrantInput struct {
	ProjectID string
	// Issuer is the iss of the token: the project's issuer the assertion was
	// addressed to.
	Issuer string
	// Trusted is the issuer that signed the assertion, as [Trusted] found it.
	Trusted *TrustedAssertionIssuer
	// Email is the assertion's email: the person is the one active member
	// of the trusted issuer's team with that email.
	Email string
	// JTI is the assertion's jti, and ExpiresAt its exp: the jti is
	// remembered until the assertion could no longer pass anyway.
	JTI       string
	ExpiresAt time.Time
	ClientID  string
	// Resource is the API the token is for and Scopes the scopes it holds.
	Resource string
	Scopes   []string
}

// ErrAssertionReplayed refuses an assertion whose jti its issuer used before.
var ErrAssertionReplayed = errors.New("the assertion was used before")

// ErrAssertionExpired refuses an assertion that expired, by this server's
// clock, before its jti could be used.
var ErrAssertionExpired = errors.New("the assertion expired")

// Grant answers a checked assertion with an access token under a new id_jag
// delegation, and no refresh token: the client asks for another assertion
// instead. The token names no session; its delegation is what ends it. The
// jti is used up first, in a transaction of its own, so an assertion is
// used once whatever happens after. A jti used before is
// [ErrAssertionReplayed]; nobody to act for is [domain.ErrUserNotFound].
//
// The delegation is created while the team, its trusted issuer and the
// member's membership are held, so turning the issuer off, deactivating the
// team or removing the member either waits for the grant and then revokes
// its delegation, or is seen by it and refuses it.
func (s *AssertionGrantService) Grant(ctx context.Context, input AssertionGrantInput) (_ IssuedTokens, err error) {
	ctx, end := startSpan(ctx, "AssertionGrantService.Grant")
	defer end(&err)

	if input.ProjectID == "" || input.Issuer == "" || input.Trusted == nil || input.JTI == "" ||
		input.ClientID == "" || input.Resource == "" {
		return IssuedTokens{}, domain.ErrInternal(nil).WithMessage("an assertion grant needs a checked assertion")
	}
	now := s.now()
	// The store forgets a jti once it is past its expires_at by now, so the
	// assertion is checked against the same now: one the store could have
	// forgotten is refused here. The jti is kept a skew longer still, for
	// the clocks of other instances.
	if !now.Before(input.ExpiresAt.Add(domain.AssertionClockSkew)) {
		return IssuedTokens{}, ErrAssertionExpired
	}
	// The jti is hashed, so text of any length is stored in a fixed width.
	sum := sha256.Sum256([]byte(input.JTI))
	fresh, err := s.db.Statements().UseAssertionJTI(ctx, input.ProjectID, input.Trusted.Issuer, hex.EncodeToString(sum[:]),
		input.ExpiresAt.Add(2*domain.AssertionClockSkew), now)
	if err != nil {
		return IssuedTokens{}, assertionGrantError(err, "failed to use the assertion's jti")
	}
	if !fresh {
		return IssuedTokens{}, ErrAssertionReplayed
	}

	userID, err := s.member(ctx, input)
	if err != nil {
		return IssuedTokens{}, err
	}
	signer, err := s.keys.GetProjectSigner(ctx, input.ProjectID, domain.SigningKeyPurposeToken, (&jose.SignerOptions{}).WithType(AccessTokenType))
	if err != nil {
		return IssuedTokens{}, err
	}
	scopes := slices.Clip(append([]string{}, input.Scopes...))
	delegation := &domain.Delegation{
		ProjectID: input.ProjectID,
		Type:      domain.DelegationTypeIDJAG,
		UserID:    userID,
		ClientID:  input.ClientID,
		TeamID:    input.Trusted.TeamID,
		// The person allows it themselves, by the trust their team put in
		// the issuer: nobody else grants it.
		Grantor:   userID,
		Resource:  input.Resource,
		Scopes:    scopes,
		Issuer:    input.Trusted.Issuer,
		ExpiresAt: now.Add(domain.AccessTokenTTL),
	}
	issued := IssuedTokens{Scopes: scopes}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := s.stillTrusted(ctx, stmts, input, userID); err != nil {
			return err
		}
		delegation.ID = ""
		if err := stmts.CreateDelegation(ctx, delegation); err != nil {
			return err
		}
		if err := emitDelegationCreated(ctx, stmts, delegation); err != nil {
			return err
		}
		var tokenID string
		issued.AccessToken, tokenID, issued.ExpiresIn, err = signAccessToken(stmts, signer, accessTokenGrant{
			Issuer:       input.Issuer,
			UserID:       userID,
			ClientID:     input.ClientID,
			Resource:     input.Resource,
			Scopes:       scopes,
			DelegationID: delegation.ID,
		}, nil, now)
		if err != nil {
			return err
		}
		return audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeAuthTokenIssued,
			Category:   domain.EventCategoryAuth,
			ProjectID:  input.ProjectID,
			EntityType: "token",
			EntityID:   tokenID,
			UserID:     userID,
			ClientID:   input.ClientID,
			Payload:    domain.AuthTokenIssuedPayload{Scopes: scopes, ClientID: input.ClientID},
		})
	})
	if err != nil {
		return IssuedTokens{}, assertionGrantError(err, "failed to grant on the assertion")
	}
	return issued, nil
}

// member is the one active, active-member user of the trusted issuer's team
// whose unique email is the assertion's. Nobody is created, and an email two
// users share names nobody.
func (s *AssertionGrantService) member(ctx context.Context, input AssertionGrantInput) (string, error) {
	if input.Email == "" {
		return "", domain.ErrUserNotFound()
	}
	teamID := input.Trusted.TeamID
	// Limit 2: one is the answer, a second makes it ambiguous. The grant
	// resolves for the assertion, not for a caller's view of the users.
	listed, err := s.db.Statements().ListUsers(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.UserField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID),
			database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
		),
		Pagination: database.Page[domain.UserField]{
			Limit: 2,
			OrderBy: database.OrderBy[domain.UserField]{
				Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
				Direction: database.OrderAsc,
			},
		},
	}, UserQueryOptions{
		AttributeKeys:        []string{"email"},
		Attributes:           []domain.Attribute{{Key: "email", Value: input.Email}},
		UniqueAttributesOnly: true,
		MembershipTeamID:     &teamID,
	})
	if err != nil {
		return "", assertionGrantError(err, "failed to find the assertion's user")
	}
	if len(listed.Items) != 1 {
		return "", domain.ErrUserNotFound()
	}
	return listed.Items[0].ID, nil
}

// stillTrusted holds, for the rest of the transaction, what the grant stands
// on and checks it again: the team is active ([TeamStatements.LockActiveTeam],
// which an issuer write and a deactivation wait for), it still trusts the
// issuer and has it on, and the user is still an active member
// ([TrustedIssuerStatements.LockActiveTeamMember], which a removal waits
// for). Anything changed is [domain.ErrUserNotFound]: nobody to act for.
func (s *AssertionGrantService) stillTrusted(ctx context.Context, stmts AllStatements, input AssertionGrantInput, userID string) error {
	gone := func(err error) error {
		if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
			return domain.ErrUserNotFound()
		}
		return err
	}
	if err := stmts.LockActiveTeam(ctx, input.ProjectID, input.Trusted.TeamID); err != nil {
		return gone(err)
	}
	trusted, err := stmts.GetTeamTrustedIssuer(ctx, input.ProjectID, input.Trusted.TeamID)
	if err != nil {
		return gone(err)
	}
	if !trusted.Enabled || trusted.Issuer != input.Trusted.Issuer {
		return domain.ErrUserNotFound()
	}
	return gone(stmts.LockActiveTeamMember(ctx, input.ProjectID, input.Trusted.TeamID, userID))
}

// emitDelegationCreated records that a delegation was given.
func emitDelegationCreated(ctx context.Context, stmts AllStatements, delegation *domain.Delegation) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthzDelegationCreated,
		Category:   domain.EventCategoryAuthz,
		ProjectID:  delegation.ProjectID,
		EntityType: delegationEntity,
		EntityID:   delegation.ID,
		UserID:     delegation.UserID,
		ClientID:   delegation.ClientID,
		Payload: domain.AuthzDelegationCreatedPayload{
			Type:      delegation.Type,
			ClientID:  delegation.ClientID,
			Grantor:   delegation.Grantor,
			Resource:  delegation.Resource,
			Scopes:    delegation.Scopes,
			Issuer:    delegation.Issuer,
			TeamID:    delegation.TeamID,
			ExpiresAt: delegation.ExpiresAt,
		},
	})
}

// assertionGrantError keeps a domain error, such as nobody to act for, and
// makes anything else a fault: 503 for a store that did not answer, 500
// otherwise.
func assertionGrantError(err error, message string) error {
	if mapped := mapStorageError(err); mapped != err {
		return mapped
	}
	if _, ok := errors.AsType[domain.Error](err); ok {
		return err
	}
	return domain.ErrInternal(err).WithMessage(message)
}
