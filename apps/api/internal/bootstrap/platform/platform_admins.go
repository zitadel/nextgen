package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ReconcilePlatformAdmins makes the deployment's platform admins match its
// configuration (ADR 075 §4). It grants platform.operator to every listed user
// that exists in the platform project and warns about listed ids that do not.
// It revokes the operator assignments configuration granted earlier to users
// no longer listed, and leaves assignments granted any other way alone. Each
// change writes its role_assignment.created or role_assignment.deleted event in the same
// transaction.
//
// It runs at every seeding, possibly on several replicas at once: a grant
// another replica already wrote, or a revocation it already made, counts as
// done.
//
// An empty platformProjectID is a deployment without a platform project, which
// configuration validation only allows with no operators listed.
func ReconcilePlatformAdmins(ctx context.Context, pool service.StatementPool, platformProjectID string, userIDs []string) error {
	if platformProjectID == "" {
		return nil
	}
	listed := make(map[string]bool, len(userIDs))
	for _, id := range userIDs {
		listed[id] = true
	}

	current, err := pool.Statements().ListActiveAuthzAssignmentsByRelation(ctx, platformProjectID, domain.AuthzObjectTypePlatform, domain.AuthzRelationPlatformAdmin)
	if err != nil {
		return fmt.Errorf("list platform admins: %w", err)
	}
	held := make(map[string]bool, len(current))
	for _, a := range current {
		held[a.PrincipalID] = true
		if listed[a.PrincipalID] && !grantedByConfig(a) {
			// The API granted it before configuration listed the user:
			// configuration takes the row over, so the API, which only
			// removes rows it granted, cannot remove a listed admin.
			if err := takeOverOperator(ctx, pool, a); err != nil {
				return fmt.Errorf("take over platform admin %q: %w", a.PrincipalID, err)
			}
			slog.Info("platform admins: now configured", slog.String("user_id", a.PrincipalID))
			continue
		}
		if listed[a.PrincipalID] || !grantedByConfig(a) {
			continue
		}
		if err := revokeOperator(ctx, pool, a); err != nil {
			return fmt.Errorf("revoke platform admin %q: %w", a.PrincipalID, err)
		}
		slog.Info("platform admins: revoked, no longer configured", slog.String("user_id", a.PrincipalID))
	}

	for _, id := range userIDs {
		if held[id] {
			continue
		}
		held[id] = true
		exists, err := userExists(ctx, pool.Statements(), platformProjectID, id)
		if err != nil {
			return fmt.Errorf("look up platform admin %q: %w", id, err)
		}
		if !exists {
			slog.Warn("platform admins: no such user in the platform project, not granted",
				slog.String("user_id", id), slog.String("project_id", platformProjectID))
			continue
		}
		if err := grantOperator(ctx, pool, platformProjectID, id); err != nil {
			return fmt.Errorf("grant platform admin %q: %w", id, err)
		}
		slog.Info("platform admins: granted", slog.String("user_id", id))
	}
	return nil
}

// grantedByConfig reports whether configuration wrote the assignment, and so
// owns revoking it.
func grantedByConfig(a *domain.AuthzAssignment) bool {
	return a.GrantorType != nil && *a.GrantorType == domain.AuthzGrantorTypeConfig
}

func userExists(ctx context.Context, stmts service.AllStatements, projectID, userID string) (bool, error) {
	_, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), service.UserQueryOptions{})
	if errors.Is(err, new(database.NoRowFoundError)) {
		return false, nil
	}
	return err == nil, err
}

func grantOperator(ctx context.Context, pool service.StatementPool, platformProjectID, userID string) error {
	err := pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		a := domain.NewPlatformAdminAssignment(platformProjectID, userID)
		if err := tx.Statements().CreateAuthzAssignment(ctx, a); err != nil {
			return err
		}
		return emitOperatorEvent(ctx, tx.Statements(), domain.EventTypeRoleAssignmentCreated, a, domain.RoleAssignmentCreatedPayload{
			PrincipalType: a.PrincipalType.String(),
			PrincipalID:   a.PrincipalID,
			Role:          a.Relation,
		})
	})
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		return nil
	}
	return err
}

// takeOverOperator replaces a platform admin row the API granted with the
// one configuration writes, in one transaction, with both events.
func takeOverOperator(ctx context.Context, pool service.StatementPool, a *domain.AuthzAssignment) error {
	err := pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		stmts := tx.Statements()
		err := stmts.RevokeAuthzAssignment(ctx, a.ProjectID, a.ID)
		if errors.Is(err, new(database.NoRowFoundError)) {
			// Revoked meanwhile: the grant below still makes them one.
		} else if err != nil {
			return err
		} else if err := emitOperatorEvent(ctx, stmts, domain.EventTypeRoleAssignmentDeleted, a, domain.RoleAssignmentDeletedPayload{
			PrincipalType: a.PrincipalType.String(),
			PrincipalID:   a.PrincipalID,
			Role:          a.Relation,
		}); err != nil {
			return err
		}
		configured := domain.NewPlatformAdminAssignment(a.ProjectID, a.PrincipalID)
		if err := stmts.CreateAuthzAssignment(ctx, configured); err != nil {
			return err
		}
		return emitOperatorEvent(ctx, stmts, domain.EventTypeRoleAssignmentCreated, configured, domain.RoleAssignmentCreatedPayload{
			PrincipalType: configured.PrincipalType.String(),
			PrincipalID:   configured.PrincipalID,
			Role:          configured.Relation,
		})
	})
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		// Another replica took it over first.
		return nil
	}
	return err
}

func revokeOperator(ctx context.Context, pool service.StatementPool, a *domain.AuthzAssignment) error {
	return pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		err := tx.Statements().RevokeAuthzAssignment(ctx, a.ProjectID, a.ID)
		if errors.Is(err, new(database.NoRowFoundError)) {
			return nil
		}
		if err != nil {
			return err
		}
		return emitOperatorEvent(ctx, tx.Statements(), domain.EventTypeRoleAssignmentDeleted, a, domain.RoleAssignmentDeletedPayload{
			PrincipalType: a.PrincipalType.String(),
			PrincipalID:   a.PrincipalID,
			Role:          a.Relation,
		})
	})
}

// emitOperatorEvent writes the grant's event in the platform project, with the
// system as its actor: configuration, not a request, made the change.
func emitOperatorEvent(ctx context.Context, stmts service.AllStatements, typ domain.EventType, a *domain.AuthzAssignment, payload any) error {
	return audit.EmitSystem(ctx, stmts, audit.EmitSpec{
		Type:       typ,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  a.ProjectID,
		EntityType: "authz_assignment",
		EntityID:   a.ID,
		UserID:     a.PrincipalUserID(),
		Payload:    payload,
	})
}
