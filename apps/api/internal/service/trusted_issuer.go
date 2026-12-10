package service

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// maxIssuerLength bounds a trusted issuer's URL.
const maxIssuerLength = 512

// TrustedIssuerService keeps the teams' trusted issuers (agent-authority
// contracts §10): issuers of identity assertions, such as a Claude
// organization's, whose assertions reach the project's APIs for the team's
// members by the ID-JAG grant.
type TrustedIssuerService struct {
	db  *DB
	now func() time.Time
}

// NewTrustedIssuerService builds the service.
func NewTrustedIssuerService(db *DB) *TrustedIssuerService {
	return &TrustedIssuerService{db: db, now: func() time.Time { return time.Now().UTC() }}
}

// SetTeamTrustedIssuerInput is a team's trusted issuer, as setTeamTrustedIssuer
// writes it.
type SetTeamTrustedIssuerInput struct {
	ProjectID string
	TeamID    string
	Issuer    string
	Enabled   bool
}

// Set writes the team's trusted issuer. An issuer the project already trusts,
// as another team's trusted issuer or a team connection's issuer, is
// refused. Turning the issuer off, or replacing it, revokes the active
// id_jag delegations of the issuer it trusted, in the same transaction.
func (s *TrustedIssuerService) Set(ctx context.Context, in SetTeamTrustedIssuerInput) (_ *domain.TeamTrustedIssuer, err error) {
	ctx, end := startSpan(ctx, "TrustedIssuerService.Set")
	defer end(&err)

	if err := validTrustedIssuer(in.Issuer); err != nil {
		return nil, err
	}
	trusted := &domain.TeamTrustedIssuer{ProjectID: in.ProjectID, TeamID: in.TeamID, Issuer: in.Issuer, Enabled: in.Enabled}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.LockActiveTeam(ctx, in.ProjectID, in.TeamID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrTeamNotFound().WithParent(err)
			}
			return err
		}
		existing, err := stmts.GetTeamTrustedIssuer(ctx, in.ProjectID, in.TeamID)
		if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
			existing, err = nil, nil
		}
		if err != nil {
			return err
		}
		if existing != nil && existing.Issuer == in.Issuer && existing.Enabled == in.Enabled {
			*trusted = *existing
			return nil
		}
		connections, err := stmts.ListTeamConnectionsByIssuer(ctx, in.ProjectID, in.Issuer)
		if err != nil {
			return err
		}
		if len(connections) > 0 {
			return domain.ErrTeamTrustedIssuerTaken()
		}
		now := s.now()
		trusted.UpdatedAt = now
		if err := stmts.PutTeamTrustedIssuer(ctx, trusted); err != nil {
			if _, ok := errors.AsType[*database.UniqueError](err); ok {
				return domain.ErrTeamTrustedIssuerTaken().WithParent(err)
			}
			return err
		}
		// What the team trusted before and trusts no longer ends what it
		// granted: an issuer turned off, or replaced by another.
		if existing != nil && existing.Enabled && (!in.Enabled || existing.Issuer != in.Issuer) {
			if err := revokeIssuerDelegations(ctx, stmts, in.ProjectID, existing.Issuer, now); err != nil {
				return err
			}
		}
		return audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeTeamTrustedIssuerUpdated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  in.ProjectID,
			EntityType: "team",
			EntityID:   in.TeamID,
			Payload:    domain.TeamTrustedIssuerUpdatedPayload{Issuer: in.Issuer, Enabled: in.Enabled},
		})
	})
	if err != nil {
		return nil, err
	}
	return trusted, nil
}

// Get reads the team's trusted issuer.
func (s *TrustedIssuerService) Get(ctx context.Context, projectID, teamID string) (_ *domain.TeamTrustedIssuer, err error) {
	ctx, end := startSpan(ctx, "TrustedIssuerService.Get")
	defer end(&err)

	stmts := s.db.Statements()
	if _, err := stmts.GetTeamByID(ctx, projectID, teamID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrTeamNotFound().WithParent(err)
		}
		return nil, err
	}
	trusted, err := stmts.GetTeamTrustedIssuer(ctx, projectID, teamID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrTeamTrustedIssuerNotFound().WithParent(err)
	}
	return trusted, err
}

// ByIssuer is the enabled trusted issuer whose issuer is issuer, or nil when
// no team trusts it or its team turned it off.
func (s *TrustedIssuerService) ByIssuer(ctx context.Context, projectID, issuer string) (_ *domain.TeamTrustedIssuer, err error) {
	ctx, end := startSpan(ctx, "TrustedIssuerService.ByIssuer")
	defer end(&err)

	trusted, err := s.db.Statements().GetTeamTrustedIssuerByIssuer(ctx, projectID, issuer)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !trusted.Enabled {
		return nil, nil
	}
	return trusted, nil
}

// validTrustedIssuer checks that issuer is a plain https URL: an assertion's
// iss is matched against it as an exact string, and its discovery document
// is fetched below it.
func validTrustedIssuer(issuer string) error {
	invalid := domain.ErrTeamTrustedIssuerInvalid(map[string]string{"field": "issuer"})
	if issuer == "" || len(issuer) > maxIssuerLength || strings.TrimSpace(issuer) != issuer {
		return invalid
	}
	u, err := url.Parse(issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return invalid
	}
	return nil
}

// revokeIssuerDelegations revokes the active id_jag delegations granted on
// assertions of issuer, the reason issuer_disabled, and writes
// authz.delegation.revoked for each. Turning off a trusted issuer or a team
// connection calls it in its own transaction (agent-authority contracts §2).
func revokeIssuerDelegations(ctx context.Context, stmts AllStatements, projectID, issuer string, now time.Time) error {
	revoked, err := stmts.RevokeIssuerDelegations(ctx, projectID, issuer, now, domain.DelegationRevokedReasonIssuerDisabled)
	if err != nil {
		return err
	}
	for _, delegation := range revoked {
		payload := domain.AuthzDelegationRevokedPayload{Reason: delegation.RevokedReason}
		if err := emitDelegationEvent(ctx, stmts, domain.EventTypeAuthzDelegationRevoked, delegation, payload); err != nil {
			return err
		}
	}
	return nil
}
