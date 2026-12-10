package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	authorizationModelColumns    = `project_id, id, model, created_at`
	createAuthorizationModelStmt = `INSERT INTO authorization_models (project_id, id, model, created_at) VALUES (?, ?, ?, ?)`
	getAuthorizationModelStmt    = `SELECT ` + authorizationModelColumns +
		` FROM authorization_models WHERE project_id = ? AND id = ?`
	findAuthorizationModelStmt = `SELECT ` + authorizationModelColumns +
		` FROM authorization_models WHERE project_id = ? AND model = ?` +
		` ORDER BY created_at DESC, id DESC LIMIT 1`

	relationColumns   = `project_id, object_type, object_id, relation, subject_type, subject_id, subject_relation, created_at`
	writeRelationStmt = `INSERT INTO relation_tuples` +
		` (project_id, object_type, object_id, relation, subject_type, subject_id, subject_relation, created_at)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`
	deleteRelationStmt = `DELETE FROM relation_tuples` +
		` WHERE project_id = ? AND object_type = ? AND object_id = ? AND relation = ?` +
		` AND subject_type = ? AND subject_id = ? AND subject_relation = ?`
	hasRelationStmt = `SELECT EXISTS (SELECT 1 FROM relation_tuples` +
		` WHERE project_id = ? AND object_type = ? AND object_id = ? AND relation = ?` +
		` AND subject_type = ? AND subject_id = ? AND subject_relation = ?)`
	hasTeamRelationStmt = `SELECT EXISTS (SELECT 1 FROM relation_tuples r` +
		` JOIN team_memberships m` +
		` ON m.project_id = r.project_id AND m.team_id = r.subject_id AND m.status = 'active'` +
		` WHERE r.project_id = ? AND r.object_type = ? AND r.object_id = ? AND r.relation = ?` +
		` AND r.subject_type = 'team' AND r.subject_relation = 'member' AND m.user_id = ?)`
	relatedObjectsStmt = `SELECT subject_id FROM relation_tuples` +
		` WHERE project_id = ? AND object_type = ? AND object_id = ? AND relation = ?` +
		` AND subject_type = ? AND subject_relation = '' ORDER BY subject_id LIMIT ?`
	isActiveTeamMemberStmt = `SELECT EXISTS (SELECT 1 FROM team_memberships` +
		` WHERE project_id = ? AND team_id = ? AND user_id = ? AND status = 'active')`
	countRelationsUsingTypeStmt = `SELECT count(*) FROM relation_tuples` +
		` WHERE project_id = ? AND (object_type = ? OR subject_type = ?)`
	countRelationsUsingRelationStmt = `SELECT count(*) FROM relation_tuples` +
		` WHERE project_id = ? AND object_type = ? AND relation = ?`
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
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createAuthorizationModelStmt, m.ProjectID, m.ID, m.Model, now); err != nil {
		return wrapError(err)
	}
	m.CreatedAt = timeFromUnixNano(now)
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
	m, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (*domain.AuthorizationModel, error) {
		var (
			m       domain.AuthorizationModel
			created int64
		)
		if err := rows.Scan(&m.ProjectID, &m.ID, &m.Model, &created); err != nil {
			return nil, err
		}
		m.CreatedAt = timeFromUnixNano(created)
		return &m, nil
	})
	return m, wrapError(err)
}

func tupleArgs(t domain.RelationTuple) []any {
	return []any{t.ProjectID, t.ObjectType, t.ObjectID, t.Relation, t.SubjectType, t.SubjectID, t.SubjectRelation}
}

// WriteRelation implements [service.AuthorizationStatements].
func (s authorizationStatements) WriteRelation(ctx context.Context, t *domain.RelationTuple) (bool, error) {
	n, err := execAffected(ctx, s.client, writeRelationStmt, append(tupleArgs(*t), nowUnixNano())...)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// DeleteRelation implements [service.AuthorizationStatements].
func (s authorizationStatements) DeleteRelation(ctx context.Context, t domain.RelationTuple) (bool, error) {
	n, err := execAffected(ctx, s.client, deleteRelationStmt, tupleArgs(t)...)
	if err != nil {
		return false, err
	}
	return n > 0, nil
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
	ids, err := collectRows(rows, func(rows *sql.Rows) (string, error) {
		var id string
		return id, rows.Scan(&id)
	})
	return ids, wrapError(err)
}

// CountRelationsUsingType implements [service.AuthorizationStatements].
func (s authorizationStatements) CountRelationsUsingType(ctx context.Context, projectID, objectType string) (int, error) {
	return s.count(ctx, countRelationsUsingTypeStmt, projectID, objectType, objectType)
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
	tuples, err := collectRows(rows, func(rows *sql.Rows) (*domain.RelationTuple, error) {
		var (
			t       domain.RelationTuple
			created int64
		)
		if err := rows.Scan(&t.ProjectID, &t.ObjectType, &t.ObjectID, &t.Relation, &t.SubjectType, &t.SubjectID, &t.SubjectRelation, &created); err != nil {
			return nil, err
		}
		t.CreatedAt = timeFromUnixNano(created)
		return &t, nil
	})
	return tuples, wrapError(err)
}

// compileRelationQuery writes the query of QueryRelations: the filter's
// fields that are set, the keyset after the cursor, key order and limit.
func compileRelationQuery(c *statementCompiler, projectID string, f domain.RelationFilter) {
	c.WriteString(`SELECT ` + relationColumns + ` FROM relation_tuples WHERE project_id = `)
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
