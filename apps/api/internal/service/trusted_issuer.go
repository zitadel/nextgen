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

// TrustedIssuerService keeps the teams' trusted issuers: issuers of identity
// assertions, such as a Claude organization's, whose assertions get tokens
// for the team's members by the ID-JAG grant.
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

// Set writes the team's trusted issuer. An issuer another team of the
// project has enabled is refused while this one is enabled too. Turning the
// issuer off, or replacing it, revokes the team's active delegations in the
// same transaction. Writes of one team run one after the other: the team row
// is locked for the write, so the second reads what the first wrote.
func (s *TrustedIssuerService) Set(ctx context.Context, in SetTeamTrustedIssuerInput) (_ *domain.TeamTrustedIssuer, err error) {
	ctx, end := startSpan(ctx, "TrustedIssuerService.Set")
	defer end(&err)

	if err := validTrustedIssuer(in.Issuer); err != nil {
		return nil, err
	}
	trusted := &domain.TeamTrustedIssuer{ProjectID: in.ProjectID, TeamID: in.TeamID, Issuer: in.Issuer, Enabled: in.Enabled}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.LockTeamTrustedIssuer(ctx, in.ProjectID, in.TeamID); err != nil {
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
		now := s.now()
		trusted.UpdatedAt = now
		if err := stmts.PutTeamTrustedIssuer(ctx, trusted); err != nil {
			if _, ok := errors.AsType[*database.UniqueError](err); ok {
				return domain.ErrTeamTrustedIssuerTaken().WithParent(err)
			}
			return err
		}
		payload := domain.TeamTrustedIssuerUpdatedPayload{Issuer: in.Issuer, Enabled: in.Enabled}
		if existing != nil {
			payload.PreviousIssuer = existing.Issuer
		}
		// What the team trusted before and trusts no longer ends what it
		// granted: an issuer turned off, or replaced by another.
		if existing != nil && existing.Enabled && (!in.Enabled || existing.Issuer != in.Issuer) {
			if err := revokeTeamDelegations(ctx, stmts, in.ProjectID, in.TeamID, "", now, domain.DelegationRevokedReasonIssuerDisabled); err != nil {
				return err
			}
		}
		return audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeTeamTrustedIssuerUpdated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  in.ProjectID,
			EntityType: "team",
			EntityID:   in.TeamID,
			Payload:    payload,
		})
	})
	if err != nil {
		return nil, err
	}
	return trusted, nil
}

// Get reads the team's trusted issuer. A team without one, deactivated
// teams and unknown ones included, is [domain.ErrTeamTrustedIssuerNotFound]:
// a team's deactivation deletes its trusted issuer.
func (s *TrustedIssuerService) Get(ctx context.Context, projectID, teamID string) (_ *domain.TeamTrustedIssuer, err error) {
	ctx, end := startSpan(ctx, "TrustedIssuerService.Get")
	defer end(&err)

	trusted, err := s.db.Statements().GetTeamTrustedIssuer(ctx, projectID, teamID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrTeamTrustedIssuerNotFound().WithParent(err)
	}
	return trusted, err
}

// endTeamTrust is what deactivating a team ends of its trust: its trusted
// issuer, deleted so the issuer is free for another team, and the
// delegations granted on that issuer's assertions.
func endTeamTrust(ctx context.Context, stmts AllStatements, projectID, teamID string, now time.Time) error {
	if _, err := stmts.DeleteTeamTrustedIssuer(ctx, projectID, teamID); err != nil {
		return err
	}
	return revokeTeamDelegations(ctx, stmts, projectID, teamID, "", now, domain.DelegationRevokedReasonTeamDeactivated)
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
