package service

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// AssertionGrantService issues access tokens on identity assertions of a
// project's trusted issuers: the JWT bearer grant with an ID-JAG
// (agent-authority contracts §2, §10). The issuers a project trusts are the
// issuers of its enabled team connections and its teams' trusted issuers.
// The caller checks the assertion itself: its signature with the issuer's
// keys, its type, audience, client and times. This service checks what
// needs the database: that the issuer is trusted, that the jti is used
// once, and who the user is.
type AssertionGrantService struct {
	db          StatementPool
	keys        KeyService
	connections *TeamConnectionService
	trusted     *TrustedIssuerService
	subjects    *TeamSubjectService
	now         func() time.Time
}

// NewAssertionGrantService builds the service. connections and trusted find
// the issuers a project trusts; subjects finds the user an assertion names.
func NewAssertionGrantService(db StatementPool, keys KeyService, connections *TeamConnectionService, trusted *TrustedIssuerService, subjects *TeamSubjectService) *AssertionGrantService {
	return &AssertionGrantService{db: db, keys: keys, connections: connections, trusted: trusted, subjects: subjects, now: time.Now}
}

// TrustedAssertionIssuer is an issuer whose identity assertions a project
// accepts: a team connection's, or a team's trusted issuer.
type TrustedAssertionIssuer struct {
	Issuer string
	// TeamID is the team the issuer belongs to.
	TeamID string
	// ConnectionID is the team connection whose provider the issuer is;
	// empty for a team's trusted issuer, which signs people in by their
	// email among the team's members.
	ConnectionID string
}

// Connection reports whether the issuer is a team connection's.
func (t *TrustedAssertionIssuer) Connection() bool { return t.ConnectionID != "" }

// Trusted is the trusted issuer of projectID whose issuer is issuer,
// compared whole, or nil when the project trusts no such issuer: none is
// one, or the one it was is turned off or its team is not active.
func (s *AssertionGrantService) Trusted(ctx context.Context, projectID, issuer string) (_ *TrustedAssertionIssuer, err error) {
	ctx, end := startSpan(ctx, "AssertionGrantService.Trusted")
	defer end(&err)

	if issuer == "" {
		return nil, nil
	}
	// The platform project trusts its teams' trusted issuers alone, never
	// a team connection's provider (agent-authority contracts §2).
	if projectID != domain.PlatformProjectID {
		connection, err := s.connections.ByIssuer(ctx, projectID, issuer)
		switch {
		case err == nil:
			return &TrustedAssertionIssuer{Issuer: issuer, TeamID: connection.TeamID, ConnectionID: connection.ConnectionID}, nil
		case !errors.Is(err, domain.ErrTeamConnectionNotFound()):
			return nil, agentTokenError(err, "failed to read the project's team connections")
		}
	}
	trusted, err := s.trusted.ByIssuer(ctx, projectID, issuer)
	if err != nil {
		return nil, agentTokenError(err, "failed to read the project's trusted issuers")
	}
	if trusted == nil {
		return nil, nil
	}
	team, err := s.db.Statements().GetTeamByID(ctx, projectID, trusted.TeamID)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, agentTokenError(err, "failed to read the trusted issuer's team")
	}
	if team.Status != domain.TeamStatusActive {
		return nil, nil
	}
	return &TrustedAssertionIssuer{Issuer: issuer, TeamID: trusted.TeamID}, nil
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
	// Subject is the assertion's sub, and Email and EmailVerified what it
	// says of the person's email.
	Subject       string
	Email         string
	EmailVerified bool
	// JTI is the assertion's jti, and ExpiresAt its exp: the jti is
	// remembered until the assertion could no longer pass anyway.
	JTI       string
	ExpiresAt time.Time
	ClientID  string
	// Resource is the API the token is for, Scopes the scopes it holds and
	// Lifetime how long it lives, zero for the default.
	Resource string
	Scopes   []string
	Lifetime time.Duration
	// LoginConfigVersion is the login config version live at the issuer
	// when the assertion was taken: undoing it ends the delegation.
	LoginConfigVersion string
}

// ErrAssertionReplayed refuses an assertion whose jti its issuer used before.
var ErrAssertionReplayed = errors.New("the assertion was used before")

// Grant answers a checked assertion with an access token under a new id_jag
// delegation, and no refresh token: the client asks for another assertion
// instead. The token names no session; its delegation is what ends it. The
// jti is used up first, in a transaction of its own, so an assertion is
// used once whatever happens after. A jti used before is
// [ErrAssertionReplayed]; no user for the assertion is
// [domain.ErrUserNotFound].
func (s *AssertionGrantService) Grant(ctx context.Context, input AssertionGrantInput) (_ IssuedTokens, err error) {
	ctx, end := startSpan(ctx, "AssertionGrantService.Grant")
	defer end(&err)

	if input.ProjectID == "" || input.Issuer == "" || input.Trusted == nil || input.JTI == "" || input.ClientID == "" || input.Resource == "" {
		return IssuedTokens{}, domain.ErrInternal(nil).WithMessage("an assertion grant needs a checked assertion")
	}
	now := s.now()
	// The jti is hashed, so text of any length is stored in a fixed width.
	sum := sha256.Sum256([]byte(input.JTI))
	fresh, err := s.db.Statements().UseAssertionJTI(ctx, input.ProjectID, input.Trusted.Issuer, hex.EncodeToString(sum[:]),
		input.ExpiresAt.Add(domain.AssertionClockSkew), now)
	if err != nil {
		return IssuedTokens{}, agentTokenError(err, "failed to use the assertion's jti")
	}
	if !fresh {
		return IssuedTokens{}, ErrAssertionReplayed
	}

	userID, err := s.user(ctx, input)
	if err != nil {
		return IssuedTokens{}, err
	}

	signer, err := s.keys.GetProjectSigner(ctx, input.ProjectID, domain.SigningKeyPurposeToken, (&jose.SignerOptions{}).WithType(AccessTokenType))
	if err != nil {
		return IssuedTokens{}, err
	}
	scopes := nonNilScopes(input.Scopes)
	delegation := &domain.Delegation{
		ProjectID: input.ProjectID,
		Type:      domain.DelegationTypeIDJAG,
		UserID:    userID,
		ClientID:  input.ClientID,
		Grantor:   userID,
		Resource:  input.Resource,
		Scopes:    scopes,
		ExpiresAt: now.Add(cmp.Or(input.Lifetime, domain.AccessTokenTTL)),
		Issuer:    input.Trusted.Issuer,
		IDPID:     input.Trusted.ConnectionID,

		LoginConfigVersion: input.LoginConfigVersion,
	}
	issued := IssuedTokens{Scopes: scopes}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		delegation.ID = ""
		if err := stmts.CreateDelegation(ctx, delegation); err != nil {
			return err
		}
		if err := emitDelegationCreated(ctx, stmts, delegation); err != nil {
			return err
		}
		appSub, err := appSubject(ctx, stmts, input.ProjectID, "", input.Resource, userID)
		if err != nil {
			return err
		}
		var tokenID string
		issued.AccessToken, tokenID, issued.ExpiresIn, err = signAccessToken(stmts, signer, accessTokenGrant{
			Issuer:       input.Issuer,
			UserID:       userID,
			ClientID:     input.ClientID,
			Resource:     input.Resource,
			Scopes:       scopes,
			Lifetime:     input.Lifetime,
			NotAfter:     delegation.ExpiresAt,
			DelegationID: delegation.ID,
			AppSubject:   appSub,
		}, nil, now)
		if err != nil {
			return err
		}
		return audit.Emit(ctx, stmts, withDelegation(audit.EmitSpec{
			Type:       domain.EventTypeAuthTokenIssued,
			Category:   domain.EventCategoryAuth,
			ProjectID:  input.ProjectID,
			EntityType: "token",
			EntityID:   tokenID,
			UserID:     userID,
			ClientID:   input.ClientID,
			Payload:    domain.AuthTokenIssuedPayload{Scopes: scopes, ClientID: input.ClientID, GrantType: "urn:ietf:params:oauth:grant-type:jwt-bearer"},
		}, delegation))
	})
	if err != nil {
		return IssuedTokens{}, agentTokenError(err, "failed to grant on the assertion")
	}
	return issued, nil
}

// user is the user the assertion names. A team connection's assertion is
// about the subject linked to its connection, or a user created for a
// verified email of its domains, by the rules of a sign-in through the
// connection. A trusted issuer's is about the one active member of its team
// whose email is the assertion's; nobody is created.
func (s *AssertionGrantService) user(ctx context.Context, input AssertionGrantInput) (string, error) {
	if input.Trusted.Connection() {
		resolved, err := s.subjects.Resolve(ctx, ResolveTeamSubjectInput{
			ProjectID:     input.ProjectID,
			Issuer:        input.Trusted.Issuer,
			Subject:       input.Subject,
			Email:         input.Email,
			EmailVerified: input.EmailVerified,
		})
		switch {
		case err == nil:
			return resolved.UserID, nil
		case errors.Is(err, domain.ErrUserNotFound()),
			errors.Is(err, domain.ErrTeamConnectionCreationRefused()),
			errors.Is(err, domain.ErrUserAlreadyExists()),
			errors.Is(err, domain.ErrTeamConnectionNotFound()):
			return "", domain.ErrUserNotFound().WithParent(err)
		}
		return "", agentTokenError(err, "failed to find the assertion's user")
	}
	if input.Email == "" {
		return "", domain.ErrUserNotFound()
	}
	resolved, err := s.subjects.ResolveMember(ctx, ResolveTeamMemberInput{
		ProjectID: input.ProjectID,
		TeamID:    input.Trusted.TeamID,
		Email:     input.Email,
	})
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound()) {
			return "", err
		}
		return "", agentTokenError(err, "failed to find the assertion's user")
	}
	return resolved.UserID, nil
}
