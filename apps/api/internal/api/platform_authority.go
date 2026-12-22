package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// platformAnswerFor bounds how long a cell may keep an answer (ADR 103 §6).
const platformAnswerFor = 10 * time.Second

// LocalPlatformAuthority answers ADR 103 §3's question from this server's
// own database: the `all` server asks it about every platform credential,
// and the platform will answer its cells with it. It verifies the credential
// as the security handler always has (the same verifiers, the same
// refusals), then reads what the person holds on the project
// (service.AuthzResolverStatements.GetAuthzGrantSet).
type LocalPlatformAuthority struct {
	// security holds the verifiers and the deployment's platform project and
	// audiences: the handler this authority answers for, or, for a cell's
	// question, one configured the same way.
	security *SecurityHandler
	pool     service.Statementer[service.AllStatements]
	// builtinCell is the platform's built-in cell, where a person's project
	// goes when their team names no residency. Set, a question about a
	// person that names no project is answered with where they create
	// (Principal.DefaultResidency, Answer.Residencies): the platform
	// answering its cells.
	builtinCell string
}

// WithPlacement has the authority answer a cell's question about a person
// that names no project with where the person creates a project (ADR 103
// §11): builtinCell is the platform's built-in cell.
func (a *LocalPlatformAuthority) WithPlacement(builtinCell string) *LocalPlatformAuthority {
	a.builtinCell = builtinCell
	return a
}

// NewLocalPlatformAuthority answers with security's verifiers and pool's
// statements. security is read on every question, so a verifier set on it
// later counts.
func NewLocalPlatformAuthority(security *SecurityHandler, pool service.Statementer[service.AllStatements]) *LocalPlatformAuthority {
	return &LocalPlatformAuthority{security: security, pool: pool}
}

var _ cell.PlatformAuthority = (*LocalPlatformAuthority)(nil)

// platformCredential is a platform credential as this server verified it:
// what the security handler puts in the request beside the principal, which
// a cell, asking over HTTP, never has.
type platformCredential struct {
	kind credentialKind
	// token is the token handlers read who calls from (sessionTokenKey): a
	// session's, a PAT's record, an access token's session, or a secret's
	// payload.
	token *domain.Token
	// status is the session's live state, joined onto its token's lookup.
	status *service.SessionTokenStatus
	// accessToken is the verified access token, for an access token.
	accessToken *service.AccessToken
}

// Authorize implements [cell.PlatformAuthority].
func (a *LocalPlatformAuthority) Authorize(ctx context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	credential, err := a.verify(ctx, req)
	if err != nil {
		return nil, err
	}
	return a.answer(ctx, credential, req.ProjectID)
}

// verify checks req's credential as the security handler checks it, up to
// what depends on the operation (its scopes, the CSRF check), which the
// asking server judges. Only a platform credential is answered.
func (a *LocalPlatformAuthority) verify(ctx context.Context, req cell.AuthorizeRequest) (*platformCredential, error) {
	s := a.security
	kind, err := s.credentialSorter().classifyCredential(req.Credential, req.ProjectID)
	if err != nil || !kind.platform() {
		return nil, refusedCredential("not a credential of the platform")
	}
	switch kind {
	case credentialPlatformPAT:
		if s.personalAccessTokens == nil || s.platformProjectID == "" {
			return nil, refusedCredential("personal access tokens are not taken")
		}
		token, err := s.personalAccessTokens.Verify(ctx, req.Credential)
		if err != nil {
			return nil, platformVerifyFailure(err)
		}
		if token.ProjectID != s.platformProjectID {
			return nil, refusedCredential("the personal access token is not the platform's")
		}
		return &platformCredential{kind: kind, token: token}, nil
	case credentialPlatformAccessToken:
		if s.accessTokens == nil {
			return nil, refusedCredential("access tokens are not taken")
		}
		token, err := s.accessTokens.Verify(ctx, req.Credential)
		if err != nil {
			return nil, platformVerifyFailure(err)
		}
		if !s.issuedForEndpoint(req.Endpoint, req.ProjectID, token.Audience) {
			return nil, refusedCredential("the access token was not issued for this endpoint")
		}
		return &platformCredential{kind: kind, token: token.SessionToken(), accessToken: token}, nil
	default: // credentialPlatformSealed
		var (
			token  *domain.Token
			status *service.SessionTokenStatus
		)
		if introspector, ok := s.tokenService.(service.SessionTokenIntrospector); ok {
			token, status, err = introspector.IntrospectSessionToken(ctx, req.Credential)
		} else {
			token, err = s.tokenService.IntrospectToken(ctx, req.Credential)
		}
		if err != nil {
			return nil, platformVerifyFailure(err)
		}
		// A sealed credential of the platform is one of its sessions, or a
		// secret of the platform project; the asking server holds each to the
		// scheme it came in (HandleSessionCookie, HandleOAuth2).
		if !token.Type.IsProjectSecret() && domain.ValidateSessionToken(token) != nil {
			return nil, refusedCredential("the sealed token is no session and no secret")
		}
		return &platformCredential{kind: kind, token: token, status: status}, nil
	}
}

// answer is the Answer for a verified credential on projectID: who it is,
// and, for a person on a project other than the platform's, what they hold
// there.
func (a *LocalPlatformAuthority) answer(ctx context.Context, credential *platformCredential, projectID string) (*cell.Answer, error) {
	principal := credential.principal()
	answer := &cell.Answer{
		Principal: principal,
		Grants:    []cell.Grant{},
		ExpiresAt: time.Now().Add(platformAnswerFor),
	}
	if expires := credential.expiresAt(); expires != nil {
		at := *expires
		answer.CredentialExpiresAt = &at
		if expires.Before(answer.ExpiresAt) {
			answer.ExpiresAt = at
		}
	}
	if principal.UserID == "" {
		return answer, nil
	}
	// The platform project is the platform's own: its checks read its rows
	// where they are, so it has no grant set (only the platform serves it).
	onProject := projectID
	if projectID == a.security.platformProjectID {
		onProject = ""
	}
	set, err := a.pool.Statements().GetAuthzGrantSet(ctx, domain.AuthzGrantSetParams{
		ProjectID:         onProject,
		HomeProjectID:     principal.HomeProjectID,
		UserID:            principal.UserID,
		PlatformProjectID: a.security.platformProjectID,
	})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("the platform could not read the person's roles")
	}
	answer.Principal.Active = set.Active
	if projectID == "" && a.builtinCell != "" {
		if err := a.placement(ctx, answer); err != nil {
			return nil, err
		}
	}
	if onProject == "" {
		return answer, nil
	}
	for _, g := range set.Grants {
		answer.Grants = append(answer.Grants, cell.Grant{
			Relation: g.Relation, Path: cell.GrantPath(g.Path), ExpiresAt: g.ExpiresAt,
			Scope: string(g.ScopeKind), ScopeID: g.ScopeID,
		})
	}
	return answer, nil
}

// placement adds to answer where its person creates a project: their
// personal team's default residency, or the built-in cell; the teams a
// create may name instead, with theirs; and the cells a create may name.
func (a *LocalPlatformAuthority) placement(ctx context.Context, answer *cell.Answer) error {
	stmts := a.pool.Statements()
	teams, err := service.NewPlatformAccess(a.security.platformProjectID).HoldableTeams(ctx, stmts, answer.Principal.UserID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("the platform could not read the person's teams")
	}
	for _, team := range teams {
		residency := team.DefaultResidency
		if residency == "" {
			residency = a.builtinCell
		}
		answer.Principal.Teams = append(answer.Principal.Teams, cell.Team{ID: team.ID, Admin: team.Admin, DefaultResidency: residency})
	}
	answer.Principal.DefaultResidency = a.builtinCell
	team, err := stmts.GetPersonalTeamForUser(ctx, a.security.platformProjectID, answer.Principal.UserID)
	switch {
	case err == nil && team.DefaultResidency != "":
		answer.Principal.DefaultResidency = team.DefaultResidency
	case err != nil:
		// No personal team: the create goes to the built-in cell, whose claim
		// then refuses it as a claim does.
		if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
			return domain.ErrInternal(err).WithMessage("the platform could not read the person's team")
		}
	}
	cells, err := stmts.ListCells(ctx)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("the platform could not read its cells")
	}
	for _, c := range cells {
		if c.State == cell.CellActive {
			answer.Residencies = append(answer.Residencies, c.ID)
		}
	}
	return nil
}

// principal is who the credential stands for, as the Answer names it.
func (c *platformCredential) principal() cell.Principal {
	p := cell.Principal{
		UserID:        c.token.UserID,
		HomeProjectID: c.token.ProjectID,
		TokenID:       c.token.TokenID,
		TokenType:     c.token.Type.String(),
		Scopes:        c.token.Scope,
	}
	if c.token.SessionID != nil {
		p.SessionID = *c.token.SessionID
	}
	switch c.kind {
	case credentialPlatformAccessToken:
		// The access token, not its session, is the event's token.
		p.TokenID = c.accessToken.TokenID
		p.TokenType = domain.TokenTypeOIDCAccessToken.String()
		p.ClientID = c.accessToken.ClientID
		p.Scopes = c.accessToken.Scopes
		p.Ceiling = cell.CeilingScopes
	case credentialPlatformPAT:
		p.Ceiling = cell.CeilingScopes
	}
	return p
}

// expiresAt is when the credential stops being accepted, nil for never.
func (c *platformCredential) expiresAt() *time.Time {
	if c.kind == credentialPlatformAccessToken {
		// A signed token carries its exp, which a cell reads itself.
		return nil
	}
	return c.token.ExpiresAt
}

// refusedCredential is the platform's "no", with why.
func refusedCredential(why string) error {
	return fmt.Errorf("%w: %s", cell.ErrRefused, why)
}

// platformVerifyFailure is introspectionFailure for the platform's answer:
// a rejected credential is a refusal, anything else a server that could not
// decide.
func platformVerifyFailure(err error) error {
	if isRejectedToken(err) {
		return fmt.Errorf("%w: %w", cell.ErrRefused, err)
	}
	if e, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(e) {
		return err
	}
	return domain.ErrInternal(err)
}

// issuedForEndpoint is issuedFor for the endpoint and project a question
// names. A cell serves only projects' own MCP endpoints, so a question about
// its endpoint takes a token issued for the platform's endpoint or for that
// project's.
func (s SecurityHandler) issuedForEndpoint(endpoint cell.Endpoint, projectID string, audiences []string) bool {
	if s.audience != "" && slices.Contains(audiences, s.audience) {
		return true
	}
	if endpoint != cell.EndpointMCP || s.endpointAudience == "" {
		return false
	}
	return slices.Contains(audiences, s.endpointAudience) ||
		(projectID != "" && slices.Contains(audiences, ProjectEndpointAudience(s.endpointAudience, projectID)))
}
