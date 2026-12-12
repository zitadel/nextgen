package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// PlatformAdminService lists, grants and revokes platform admins (ADR 098 §3,
// ADR 099 §1): users of the platform project holding admin on the platform.
// Who may call it, and with which credential, is the handler's to decide.
type PlatformAdminService struct {
	db                *DB
	platformProjectID string
	root              domain.RootAccount
}

// NewPlatformAdminService builds the service for the deployment's platform
// project and its root account, which may be the zero value.
func NewPlatformAdminService(db *DB, platformProjectID string, root domain.RootAccount) *PlatformAdminService {
	return &PlatformAdminService{db: db, platformProjectID: platformProjectID, root: root}
}

// List returns every platform admin, the root account first, then by when
// they became one. A user holds one row; a second (configuration and the API
// both granted) is shown once, as configuration's.
func (s *PlatformAdminService) List(ctx context.Context) (_ []*domain.PlatformAdmin, err error) {
	ctx, end := startSpan(ctx, "PlatformAdminService.List")
	defer end(&err)

	rows, err := s.db.Statements().ListActiveAuthzAssignmentsByRelation(ctx, s.platformProjectID, domain.AuthzObjectTypePlatform, domain.AuthzRelationPlatformAdmin)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list platform admins")
	}
	byUser := make(map[string]*domain.PlatformAdmin, len(rows))
	var admins []*domain.PlatformAdmin
	for _, a := range rows {
		if a.PrincipalType != domain.AuthzPrincipalTypeUser {
			continue
		}
		admin := s.platformAdmin(a)
		if seen, ok := byUser[a.PrincipalID]; ok {
			if admin.FromConfig && !seen.FromConfig {
				*seen = *admin
			}
			continue
		}
		byUser[a.PrincipalID] = admin
		admins = append(admins, admin)
	}
	slices.SortStableFunc(admins, func(a, b *domain.PlatformAdmin) int {
		switch {
		case a.Root == b.Root:
			return 0
		case a.Root:
			return -1
		default:
			return 1
		}
	})
	return admins, nil
}

func (s *PlatformAdminService) platformAdmin(a *domain.AuthzAssignment) *domain.PlatformAdmin {
	return &domain.PlatformAdmin{
		UserID:           a.PrincipalID,
		Root:             s.root.Is(s.platformProjectID, a.PrincipalID),
		FromConfig:       a.GrantorType != nil && *a.GrantorType == domain.AuthzGrantorTypeConfig,
		RoleAssignmentID: a.ID,
		CreatedAt:        a.CreatedAt,
	}
}

// Create makes userID, an active user of the platform project, a platform
// admin, and reports whether this call made them one. A user who already is
// one is answered as they are, with no event. The root account's row is
// configuration's, so Create never writes one for it.
func (s *PlatformAdminService) Create(ctx context.Context, userID string) (_ *domain.PlatformAdmin, created bool, err error) {
	ctx, end := startSpan(ctx, "PlatformAdminService.Create")
	defer end(&err)

	userID = strings.TrimSpace(userID)
	if !domain.PrefixUser.Matches(userID) {
		return nil, false, domain.ErrPlatformAdminInvalid().WithDetails("user_id must be a user id (user_...)")
	}
	if s.root.Is(s.platformProjectID, userID) {
		return nil, false, domain.ErrPlatformAdminFromConfiguration()
	}
	var admin *domain.PlatformAdmin
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// Held until the commit: a deactivation or deletion of the user that
		// overlaps waits, then sees the row (and a deletion revokes it).
		if err := stmts.LockUser(ctx, s.platformProjectID, userID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrPlatformAdminUserNotFound()
			}
			return err
		}
		user, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), s.platformProjectID),
			database.Equal(database.Col(domain.UserFieldID), userID),
		), UserQueryOptions{})
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrPlatformAdminUserNotFound()
			}
			return err
		}
		if user.Metadata.Status != domain.UserStatusActive {
			return domain.ErrPlatformAdminUserNotActive()
		}
		if held, err := s.held(ctx, stmts, userID); err != nil || held != nil {
			admin = held
			return err
		}
		a := domain.NewPlatformAdminAssignment(s.platformProjectID, userID)
		// Granted through the API: no grantor columns, which a schema check
		// keeps for delegations. Who granted it is the event's actor.
		a.GrantorType = nil
		if err := stmts.CreateAuthzAssignment(ctx, a); err != nil {
			return err
		}
		admin = s.platformAdmin(a)
		created = true
		return emitManagedGrant(ctx, stmts, domain.EventTypeRoleAssignmentCreated, a, domain.RoleAssignmentCreatedPayload{
			PrincipalType: a.PrincipalType.String(),
			PrincipalID:   a.PrincipalID,
			Role:          a.Relation,
		})
	})
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		// Another request granted it first.
		admin, err := s.get(ctx, userID)
		return admin, false, err
	}
	if err != nil {
		return nil, false, platformAdminError(err, "failed to grant platform admin")
	}
	return admin, created, nil
}

// Delete ends userID's platform admin. Configuration's rows, the root
// account's included, are configuration's to remove. A user who is no
// platform admin answers platform.admin_not_found.
func (s *PlatformAdminService) Delete(ctx context.Context, userID string) (err error) {
	ctx, end := startSpan(ctx, "PlatformAdminService.Delete")
	defer end(&err)

	if s.root.Is(s.platformProjectID, userID) {
		return domain.ErrPlatformAdminFromConfiguration()
	}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		rows, err := s.rowsOf(ctx, stmts, userID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return domain.ErrPlatformAdminNotFound()
		}
		for _, a := range rows {
			if a.GrantorType != nil && *a.GrantorType == domain.AuthzGrantorTypeConfig {
				return domain.ErrPlatformAdminFromConfiguration()
			}
		}
		for _, a := range rows {
			if err := revokeManagedGrant(ctx, stmts, s.platformProjectID, a); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return platformAdminError(err, "failed to revoke platform admin")
	}
	return nil
}

func (s *PlatformAdminService) get(ctx context.Context, userID string) (*domain.PlatformAdmin, error) {
	held, err := s.held(ctx, s.db.Statements(), userID)
	if err != nil {
		return nil, platformAdminError(err, "failed to read platform admin")
	}
	if held == nil {
		return nil, domain.ErrPlatformAdminNotFound()
	}
	return held, nil
}

// held is userID's platform admin, or nil.
func (s *PlatformAdminService) held(ctx context.Context, stmts AllStatements, userID string) (*domain.PlatformAdmin, error) {
	rows, err := s.rowsOf(ctx, stmts, userID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	admin := s.platformAdmin(rows[0])
	for _, a := range rows[1:] {
		if next := s.platformAdmin(a); next.FromConfig {
			admin = next
		}
	}
	return admin, nil
}

// rowsOf lists userID's unrevoked platform admin rows.
func (s *PlatformAdminService) rowsOf(ctx context.Context, stmts AllStatements, userID string) ([]*domain.AuthzAssignment, error) {
	held, err := stmts.ListAuthzAssignments(ctx, s.platformProjectID, domain.AuthzPrincipalTypeUser, userID, false)
	if err != nil {
		return nil, err
	}
	var rows []*domain.AuthzAssignment
	for _, a := range held {
		if a.RevokedAt == nil && a.CatalogID == domain.SystemCatalogID &&
			a.ObjectType == domain.AuthzObjectTypePlatform && a.Relation == domain.AuthzRelationPlatformAdmin {
			rows = append(rows, a)
		}
	}
	return rows, nil
}

func platformAdminError(err error, message string) error {
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	if _, unavailable := errors.AsType[*database.UnavailableError](err); unavailable {
		return domain.ErrUnavailable().WithParent(err)
	}
	return domain.ErrInternal(err).WithMessage(message)
}
