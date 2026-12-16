package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ensureDependencies creates project, optional team, and json_schema rows required by users FKs.
// Each create that actually inserts a row writes its Path B event with a system actor, matching
// bootstrap/platform.
func ensureDependencies(ctx context.Context, pool service.StatementPool, h Header) error {
	if err := ensureProject(ctx, pool, h.ProjectID); err != nil {
		return err
	}
	if h.TeamID != "" {
		if err := ensureTeam(ctx, pool, h.ProjectID, h.TeamID); err != nil {
			return err
		}
	}
	return ensureJSONSchema(ctx, pool, h.ProjectID, h.SchemaURL)
}

func ensureProject(ctx context.Context, pool service.StatementPool, projectID string) error {
	// The bootstrap header carries no project name, so derive a placeholder
	// name from the project ID to satisfy the NOT NULL name column.
	project := &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{},
	}
	err := pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		if err := tx.Statements().CreateProject(ctx, project); err != nil {
			return err
		}
		// A project of a cell goes into the registry of projects as one the
		// API creates does (ADR 102 §1); the platform project, and an id that
		// names no cell, have no entry.
		if _, ok := domain.ProjectCell(project.ID); ok {
			entry, err := domain.NewProjectRegistryEntry(project)
			if err != nil {
				return err
			}
			if err := tx.Statements().PutProjectRegistryEntry(ctx, entry); err != nil {
				return err
			}
		}
		return audit.EmitSystem(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeProjectCreated,
			Category:   domain.EventCategoryEntity,
			ProjectID:  project.ID,
			EntityType: "project",
			EntityID:   project.ID,
			Payload: domain.ProjectPayload{
				Name:    project.Name,
				Origins: project.Origins,
			},
		})
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil
		}
		return fmt.Errorf("ensure project %q: %w", projectID, err)
	}
	return nil
}

func ensureTeam(ctx context.Context, pool service.StatementPool, projectID, teamID string) error {
	// Team names are unique per project too, so a UniqueError from the insert
	// below does not prove the team exists.
	_, err := pool.Statements().GetTeamByID(ctx, projectID, teamID)
	if err == nil {
		return nil
	}
	// Only a missing row means we still have to create it.
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return fmt.Errorf("get team %q: %w", teamID, err)
	}
	// The bootstrap header carries no team name, so derive a placeholder
	// name from the team ID to satisfy the NOT NULL name column.
	team := &domain.Team{
		ProjectID: projectID,
		ID:        teamID,
		Name:      "team-" + teamID,
	}
	err = pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		if err := tx.Statements().CreateTeam(ctx, team); err != nil {
			return err
		}
		return audit.EmitSystem(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeTeamCreated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  team.ProjectID,
			EntityType: "team",
			EntityID:   team.ID,
			Payload:    domain.TeamPayload{Name: team.Name},
		})
	})
	if err != nil {
		// Another replica may have created the team since the read above. A
		// violation of the name index leaves it missing, so read again instead
		// of reading the constraint name, which not every dialect reports.
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			if _, getErr := pool.Statements().GetTeamByID(ctx, projectID, teamID); getErr == nil {
				return nil
			}
		}
		return fmt.Errorf("ensure team %q: %w", teamID, err)
	}
	return nil
}

func ensureJSONSchema(ctx context.Context, pool service.StatementPool, projectID, schemaURL string) error {
	// The placeholder document is empty, so it declares no kind and is not a
	// user schema — listing by kind must not surface it.
	schema := &domain.JSONSchema{
		ProjectID: projectID,
		URL:       schemaURL,
		Kind:      domain.JSONSchemaKindUnknown,
		Schema:    []byte("{}"),
	}
	err := pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		if err := tx.Statements().CreateJSONSchema(ctx, schema); err != nil {
			return err
		}
		return audit.EmitSystem(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeSchemaCreated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  schema.ProjectID,
			EntityType: "json_schema",
			EntityID:   schema.URL,
			Payload:    domain.SchemaCreatedPayloadSnapshot(schema),
		})
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil
		}
		return fmt.Errorf("ensure json_schema %q: %w", schemaURL, err)
	}
	return nil
}

func checkDialectSupported(dialect string) error {
	return nil
}
