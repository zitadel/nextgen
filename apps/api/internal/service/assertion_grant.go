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
// of the issuers a project's Cross App Access connections trust: the JWT bearer grant
// (RFC 7523 §2.1). The caller checks the assertion itself: its signature
// with the issuer's keys, its type, audience, client and times. This service
// checks what needs the database: that a connection trusts the issuer, that
// the jti is used once, and who the user is.
type AssertionGrantService struct {
	db   StatementPool
	keys KeyService
	now  func() time.Time
	// root is the deployment's root account, which no connection matches
	// (ADR 098 §2); the zero value is none.
	root domain.RootAccount
}

// NewAssertionGrantService builds the service. root is the deployment's root
// account: an assertion naming its email gets no token, whatever the
// connection's domains (ADR 098 §2); the zero value is none.
func NewAssertionGrantService(db StatementPool, keys KeyService, root domain.RootAccount) *AssertionGrantService {
	return &AssertionGrantService{db: db, keys: keys, now: time.Now, root: root}
}

// TrustedAssertionIssuer is an issuer whose identity assertions a project
// accepts: that of a Cross App Access connection turned on.
type TrustedAssertionIssuer struct {
	Issuer string
	// Connection is the Cross App Access connection that trusts the issuer, at its
	// newest revision: its domains are those of the users an assertion may
	// name.
	Connection *domain.IDJAGConnection
}

// Trusted is the Cross App Access connection of projectID that trusts issuer,
// compared whole, or nil when the project trusts no such issuer: no
// connection turned on names it, or two do. Connections turned off are
// skipped, so after two creates raced past the uniqueness check, turning
// one off makes the other trusted again.
func (s *AssertionGrantService) Trusted(ctx context.Context, projectID, issuer string) (_ *TrustedAssertionIssuer, err error) {
	ctx, end := startSpan(ctx, "AssertionGrantService.Trusted")
	defer end(&err)

	if issuer == "" {
		return nil, nil
	}
	connections, err := idjagConnections(ctx, s.db.Statements(), projectID)
	if err != nil {
		return nil, assertionGrantError(err, "failed to read the project's Cross App Access connections")
	}
	var trusted *domain.IDJAGConnection
	for _, connection := range connections {
		if connection.Issuer != issuer || !connection.Enabled {
			continue
		}
		if trusted != nil {
			// The issuer leads to no one connection, so it is trusted
			// by neither.
			return nil, nil
		}
		trusted = connection
	}
	if trusted == nil {
		return nil, nil
	}
	return &TrustedAssertionIssuer{Issuer: trusted.Issuer, Connection: trusted}, nil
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
	// Email is the assertion's email: the person is the one active user of
	// the project with that email, at one of the connection's domains.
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
// The delegation is created while the connection is held, so a new revision
// of it either waits for the grant and then revokes its delegation, or is
// seen by it and refuses it.
func (s *AssertionGrantService) Grant(ctx context.Context, input AssertionGrantInput) (_ IssuedTokens, err error) {
	ctx, end := startSpan(ctx, "AssertionGrantService.Grant")
	defer end(&err)

	if input.ProjectID == "" || input.Issuer == "" || input.Trusted == nil || input.Trusted.Connection == nil || input.JTI == "" ||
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
		ProjectID:       input.ProjectID,
		Type:            domain.DelegationTypeIDJAG,
		UserID:          userID,
		ClientID:        input.ClientID,
		IDPConnectionID: input.Trusted.Connection.ID,
		// The person allows it themselves, through the issuer the project
		// trusts to name them: nobody else grants it.
		Grantor:   userID,
		Resource:  input.Resource,
		Scopes:    scopes,
		Issuer:    input.Trusted.Issuer,
		ExpiresAt: now.Add(domain.AccessTokenTTL),
	}
	issued := IssuedTokens{Scopes: scopes}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := s.stillTrusted(ctx, stmts, input); err != nil {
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

// member is the one active user of the project whose unique email is the
// assertion's, at one of the connection's domains. Nobody is created, and
// an email two users share names nobody.
func (s *AssertionGrantService) member(ctx context.Context, input AssertionGrantInput) (string, error) {
	if input.Email == "" || !input.Trusted.Connection.Covers(input.Email) {
		return "", domain.ErrUserNotFound()
	}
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
	})
	if err != nil {
		return "", assertionGrantError(err, "failed to find the assertion's user")
	}
	if len(listed.Items) != 1 || s.root.Is(input.ProjectID, listed.Items[0].ID) {
		return "", domain.ErrUserNotFound()
	}
	return listed.Items[0].ID, nil
}

// stillTrusted holds the connection for the rest of the transaction
// ([IDPConnectionStatements.ShareIDPConnection], which a new revision waits
// for) and reads it again: it is still a Cross App Access connection turned on, of
// the same issuer, and covers the assertion's email. Anything changed is
// [domain.ErrUserNotFound]: nobody to act for.
func (s *AssertionGrantService) stillTrusted(ctx context.Context, stmts AllStatements, input AssertionGrantInput) error {
	connectionID := input.Trusted.Connection.ID
	err := stmts.ShareIDPConnection(ctx, input.ProjectID, connectionID)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return domain.ErrUserNotFound()
	}
	if err != nil {
		return err
	}
	current, err := stmts.GetIDPConnection(ctx, idpConnectionBy(input.ProjectID, domain.IDPConnectionFieldID, connectionID))
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return domain.ErrUserNotFound()
	}
	if err != nil {
		return err
	}
	connection, err := domain.ParseIDJAGConnection(current.ID, current.Document)
	if err != nil {
		return err
	}
	if connection == nil || !connection.Enabled || connection.Issuer != input.Trusted.Issuer || !connection.Covers(input.Email) {
		return domain.ErrUserNotFound()
	}
	return nil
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
			IDPID:     delegation.IDPConnectionID,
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
