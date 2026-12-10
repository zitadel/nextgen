package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	authorizationModelColumns    = `project_id, id, model, created_at`
	createAuthorizationModelStmt = `INSERT INTO zitadel_nextgen.authorization_models (project_id, id, model)` +
		` VALUES ($1, $2, $3) RETURNING created_at`
	getAuthorizationModelStmt = `SELECT ` + authorizationModelColumns +
		` FROM zitadel_nextgen.authorization_models WHERE project_id = $1 AND id = $2`
	findAuthorizationModelStmt = `SELECT ` + authorizationModelColumns +
		` FROM zitadel_nextgen.authorization_models WHERE project_id = $1 AND model = $2` +
		` ORDER BY created_at DESC, id DESC LIMIT 1`

	relationColumns   = `project_id, object_type, object_id, relation, subject_type, subject_id, subject_relation, created_at`
	writeRelationStmt = `INSERT INTO zitadel_nextgen.relation_tuples` +
		` (project_id, object_type, object_id, relation, subject_type, subject_id, subject_relation)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`
	deleteRelationStmt = `DELETE FROM zitadel_nextgen.relation_tuples` +
		` WHERE project_id = $1 AND object_type = $2 AND object_id = $3 AND relation = $4` +
		` AND subject_type = $5 AND subject_id = $6 AND subject_relation = $7`
	hasRelationStmt = `SELECT EXISTS (SELECT 1 FROM zitadel_nextgen.relation_tuples` +
		` WHERE project_id = $1 AND object_type = $2 AND object_id = $3 AND relation = $4` +
		` AND subject_type = $5 AND subject_id = $6 AND subject_relation = $7)`
	hasTeamRelationStmt = `SELECT EXISTS (SELECT 1 FROM zitadel_nextgen.relation_tuples r` +
		` JOIN zitadel_nextgen.team_memberships m` +
		` ON m.project_id = r.project_id AND m.team_id = r.subject_id AND m.status = 'active'` +
		` WHERE r.project_id = $1 AND r.object_type = $2 AND r.object_id = $3 AND r.relation = $4` +
		` AND r.subject_type = 'team' AND r.subject_relation = 'member' AND m.user_id = $5)`
	relatedObjectsStmt = `SELECT subject_id FROM zitadel_nextgen.relation_tuples` +
		` WHERE project_id = $1 AND object_type = $2 AND object_id = $3 AND relation = $4` +
		` AND subject_type = $5 AND subject_relation = '' ORDER BY subject_id LIMIT $6`
	isActiveTeamMemberStmt = `SELECT EXISTS (SELECT 1 FROM zitadel_nextgen.team_memberships` +
		` WHERE project_id = $1 AND team_id = $2 AND user_id = $3 AND status = 'active')`
	countRelationsUsingTypeStmt = `SELECT count(*) FROM zitadel_nextgen.relation_tuples` +
		` WHERE project_id = $1 AND (object_type = $2 OR subject_type = $2)`
	countRelationsUsingRelationStmt = `SELECT count(*) FROM zitadel_nextgen.relation_tuples` +
		` WHERE project_id = $1 AND object_type = $2 AND relation = $3`
)

type authorizationStatements struct{ statement }

func newAuthorizationStatements(client queryExecutor) authorizationStatements {
	return authorizationStatements{statement{client: client}}
}

// CreateAuthorizationModel implements [service.AuthorizationStatements].
func (s authorizationStatements) CreateAuthorizationModel(ctx context.Context, m *domain.AuthorizationModel) error {
	if err := ensureManagedID(&m.ID, domain.PrefixAuthorizationModel); err != nil {
		return err
	}
	if err := s.client.QueryRow(ctx, createAuthorizationModelStmt, m.ProjectID, m.ID, m.Model).Scan(&m.CreatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// GetAuthorizationModel implements [service.AuthorizationStatements].
func (s authorizationStatements) GetAuthorizationModel(ctx context.Context, projectID, id string) (*domain.AuthorizationModel, error) {
	return s.model(ctx, getAuthorizationModelStmt, projectID, id)
}

// FindAuthorizationModel implements [service.AuthorizationStatements].
func (s authorizationStatements) FindAuthorizationModel(ctx context.Context, projectID, model string) (*domain.AuthorizationModel, error) {
	return s.model(ctx, findAuthorizationModelStmt, projectID, model)
}

func (s authorizationStatements) model(ctx context.Context, query string, args ...any) (*domain.AuthorizationModel, error) {
	rows, err := s.client.Query(ctx, query, args...)
	if err != nil {
		return nil, wrapError(err)
	}
	m, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (*domain.AuthorizationModel, error) {
		var m domain.AuthorizationModel
		if err := row.Scan(&m.ProjectID, &m.ID, &m.Model, &m.CreatedAt); err != nil {
			return nil, err
		}
		return &m, nil
	})
	return m, wrapError(err)
}

func tupleArgs(t domain.RelationTuple) []any {
	return []any{t.ProjectID, t.ObjectType, t.ObjectID, t.Relation, t.SubjectType, t.SubjectID, t.SubjectRelation}
}

// WriteRelation implements [service.AuthorizationStatements].
func (s authorizationStatements) WriteRelation(ctx context.Context, t *domain.RelationTuple) (bool, error) {
	tag, err := s.client.Exec(ctx, writeRelationStmt, tupleArgs(*t)...)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// DeleteRelation implements [service.AuthorizationStatements].
func (s authorizationStatements) DeleteRelation(ctx context.Context, t domain.RelationTuple) (bool, error) {
	tag, err := s.client.Exec(ctx, deleteRelationStmt, tupleArgs(t)...)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// HasRelation implements [service.AuthorizationStatements].
func (s authorizationStatements) HasRelation(ctx context.Context, t domain.RelationTuple) (bool, error) {
	return s.exists(ctx, hasRelationStmt, tupleArgs(t)...)
}

// HasTeamRelation implements [service.AuthorizationStatements].
func (s authorizationStatements) HasTeamRelation(ctx context.Context, projectID, objectType, objectID, relation, userID string) (bool, error) {
	return s.exists(ctx, hasTeamRelationStmt, projectID, objectType, objectID, relation, userID)
}

// IsActiveTeamMember implements [service.AuthorizationStatements].
func (s authorizationStatements) IsActiveTeamMember(ctx context.Context, projectID, teamID, userID string) (bool, error) {
	return s.exists(ctx, isActiveTeamMemberStmt, projectID, teamID, userID)
}

func (s authorizationStatements) exists(ctx context.Context, query string, args ...any) (bool, error) {
	var found bool
	if err := s.client.QueryRow(ctx, query, args...).Scan(&found); err != nil {
		return false, wrapError(err)
	}
	return found, nil
}

// RelatedObjects implements [service.AuthorizationStatements].
func (s authorizationStatements) RelatedObjects(ctx context.Context, projectID, objectType, objectID, relation, targetType string, limit int) ([]string, error) {
	rows, err := s.client.Query(ctx, relatedObjectsStmt, projectID, objectType, objectID, relation, targetType, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return ids, wrapError(err)
}

// CountRelationsUsingType implements [service.AuthorizationStatements].
func (s authorizationStatements) CountRelationsUsingType(ctx context.Context, projectID, objectType string) (int, error) {
	return s.count(ctx, countRelationsUsingTypeStmt, projectID, objectType)
}

// CountRelationsUsingRelation implements [service.AuthorizationStatements].
func (s authorizationStatements) CountRelationsUsingRelation(ctx context.Context, projectID, objectType, relation string) (int, error) {
	return s.count(ctx, countRelationsUsingRelationStmt, projectID, objectType, relation)
}

func (s authorizationStatements) count(ctx context.Context, query string, args ...any) (int, error) {
	var n int
	if err := s.client.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		return 0, wrapError(err)
	}
	return n, nil
}

// QueryRelations implements [service.AuthorizationStatements].
func (s authorizationStatements) QueryRelations(ctx context.Context, projectID string, f domain.RelationFilter) ([]*domain.RelationTuple, error) {
	var c statementCompiler
	compileRelationQuery(&c, projectID, f)
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	tuples, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*domain.RelationTuple, error) {
		var t domain.RelationTuple
		if err := row.Scan(&t.ProjectID, &t.ObjectType, &t.ObjectID, &t.Relation, &t.SubjectType, &t.SubjectID, &t.SubjectRelation, &t.CreatedAt); err != nil {
			return nil, err
		}
		return &t, nil
	})
	return tuples, wrapError(err)
}

// compileRelationQuery writes the query of QueryRelations: the filter's
// fields that are set, the keyset after the cursor, key order and limit.
func compileRelationQuery(c *statementCompiler, projectID string, f domain.RelationFilter) {
	c.WriteString(`SELECT ` + relationColumns + ` FROM zitadel_nextgen.relation_tuples WHERE project_id = `)
	c.WriteArg(projectID)
	for _, field := range []struct{ column, value string }{
		{"object_type", f.ObjectType},
		{"object_id", f.ObjectID},
		{"relation", f.Relation},
		{"subject_type", f.SubjectType},
		{"subject_id", f.SubjectID},
		{"subject_relation", f.SubjectRelation},
	} {
		if field.value == "" {
			continue
		}
		c.WriteString(" AND " + field.column + " = ")
		c.WriteArg(field.value)
	}
	if a := f.After; a != nil {
		c.WriteString(" AND (object_type, object_id, relation, subject_type, subject_id, subject_relation) > (")
		for i, value := range []string{a.ObjectType, a.ObjectID, a.Relation, a.SubjectType, a.SubjectID, a.SubjectRelation} {
			if i > 0 {
				c.WriteString(", ")
			}
			c.WriteArg(value)
		}
		c.WriteString(")")
	}
	c.WriteString(" ORDER BY object_type, object_id, relation, subject_type, subject_id, subject_relation LIMIT ")
	c.WriteArg(f.Limit)
}

var _ service.AuthorizationStatements = (*authorizationStatements)(nil)
