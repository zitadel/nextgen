package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/compare"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	v2user "github.com/zitadel/nextgen/internal/storage/user"
)

var userSchema = v2user.NewSchema(v2user.SchemaSQL{})

const (
	createUserHeaderStmt = `INSERT INTO users (project_id, schema_url, id, lifecycle_owner_team_id, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`

	createUserAttributeStmt = `INSERT INTO user_attributes (project_id, user_id, key, value, unique_team_id, value_hash, search_text)
VALUES (?, ?, ?, ?, ?, ?, ?)`

	createUserMembershipStmt = `INSERT INTO team_memberships (project_id, team_id, user_id, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)`

	userColumns = `project_id, schema_url, id, lifecycle_owner_team_id, status, created_at, updated_at`

	userQuery = `SELECT ` + userColumns + ` FROM users`

	// userPageOpen and userPageOpenEnd frame the window that numbers the page's
	// rows: writeUserPageOpen puts the page's own order between them, so the
	// numbering does not rest on the window seeing rows in input order.
	userPageOpen    = `WITH page AS (SELECT _p.*, ROW_NUMBER() OVER (`
	userPageOpenEnd = `) AS _ord FROM (`
	userPageClose   = `) _p) SELECT p.project_id, p.schema_url, p.id, p.lifecycle_owner_team_id, p.status, p.created_at, p.updated_at, `

	userPageAllAttrsExpr = `COALESCE((SELECT json_group_array(json_array(ua.key, json(ua.value))) FROM user_attributes ua` +
		` WHERE ua.project_id = p.project_id AND ua.user_id = p.id), '[]')`
	userPageKeyedAttrsOpen = `COALESCE((SELECT json_group_array(json_array(ua.key, json(ua.value))) FROM user_attributes ua` +
		` WHERE ua.project_id = p.project_id AND ua.user_id = p.id AND ua.key IN (SELECT value FROM json_each(`
	userPageKeyedAttrsClose = `))), '[]')`

	userPageOwnerCols = `, ot.id, ot.name, ot.status, ot.created_at, ot.updated_at`
	userPageFrom      = ` FROM page p`
	userPageOwnerJoin = ` LEFT JOIN teams ot ON ot.project_id = p.project_id AND ot.id = p.lifecycle_owner_team_id`
	userPageOrder     = ` ORDER BY p._ord`

	// userSearchIndexArm opens one range of a user search across projects,
	// which carries the project and property its rows answer for.
	userSearchIndexArm = `SELECT * FROM (SELECT project_id, key, user_id, search_text FROM user_attributes WHERE search_text IS NOT NULL AND project_id = `

	// userSearchQuery and userSearchJoin frame the one range of
	// idx_user_attributes_search a search arm reads; see the postgres peer.
	userSearchQuery = `SELECT project_id, schema_url, id, lifecycle_owner_team_id, status, created_at, updated_at, ` + v2user.SearchTextColumn + `
FROM users
JOIN (SELECT project_id AS ` + v2user.SearchProjectIDColumn + `, user_id AS ` + v2user.SearchUserIDColumn + `, search_text AS ` + v2user.SearchTextColumn + `
      FROM user_attributes
      WHERE search_text IS NOT NULL AND project_id = `
	userSearchJoin = `) ua ON ua.` + v2user.SearchProjectIDColumn + ` = users.project_id AND ua.` + v2user.SearchUserIDColumn + ` = users.id`

	userAttributesByIDsQuery = `SELECT user_id, key, value FROM user_attributes
WHERE project_id = ? AND user_id IN (SELECT value FROM json_each(?))`

	userAttributesByIDsAndKeysQuery = userAttributesByIDsQuery + `
AND key IN (SELECT value FROM json_each(?))`

	// userTeamsByIDsQuery hydrates the team memberships of one page of users
	// (ADR 059), ordered so each user's rows arrive together and by team name.
	// The cap is applied in Go — see the note on the postgres query for why a
	// per-user window function is not used.
	userTeamsByIDsQuery = `SELECT m.user_id, m.team_id, t.name, m.status, m.created_at, m.updated_at,
  COALESCE(t.personal_owner_user_id = m.user_id, 0)
FROM team_memberships m
JOIN teams t ON t.project_id = m.project_id AND t.id = m.team_id
WHERE m.project_id = ?
  AND m.user_id IN (SELECT value FROM json_each(?))
  AND m.status IN (SELECT value FROM json_each(?))
ORDER BY m.user_id, t.name, m.team_id`

	// ownerTeamsByIDsQuery hydrates the lifecycle owner teams of one page of
	// users (ADR 059), keyed on the distinct owner ids the page returned.
	ownerTeamsByIDsQuery = `SELECT id, name, status, created_at, updated_at
FROM teams
WHERE project_id = ? AND id IN (SELECT value FROM json_each(?))`

	// patchUserHeaderStmt rewrites the header row. The updated_at predicate is
	// the optimistic guard: a row that moved past the value the merge was
	// computed against matches nothing, and the caller retries from a fresh
	// read.
	patchUserHeaderStmt = `UPDATE users SET updated_at = ?, schema_url = ?
WHERE project_id = ? AND id = ? AND updated_at = ?`

	selectUserUniqueAttrScopesStmt = `SELECT key, unique_team_id FROM user_attributes WHERE project_id = ? AND user_id = ? AND value_hash IS NOT NULL`

	deleteUserAttributesStmt = `DELETE FROM user_attributes WHERE project_id = ? AND user_id = ?`

	deactivateUserStmt = `UPDATE users SET status = ?, updated_at = ?
WHERE project_id = ? AND id = ?`

	deactivateUserMembershipsStmt = `UPDATE team_memberships SET status = ?, updated_at = ?
WHERE project_id = ? AND user_id = ? AND status <> ?`

	deleteUserMembershipsStmt = `DELETE FROM team_memberships WHERE project_id = ? AND user_id = ?`

	deleteUserStmt = `DELETE FROM users WHERE project_id = ? AND id = ?`

	userExistsStmt = `SELECT EXISTS (SELECT 1 FROM users WHERE project_id = ? AND id = ?)`
	userActiveStmt = `SELECT EXISTS (SELECT 1 FROM users WHERE project_id = ? AND id = ? AND status = 'active')`

	// userLoginGroupsStmt is the Postgres statement of the same name; the
	// identifiers arrive as one JSON object of object type to attribute.
	userLoginGroupsStmt = `
SELECT object_type, has_password, has_passkey, sso_connections, missing_identifier, COUNT(*)
FROM (
    SELECT js.object_type AS object_type,
        EXISTS (SELECT 1 FROM user_passwords p
                WHERE p.project_id = u.project_id AND p.user_id = u.id) AS has_password,
        EXISTS (SELECT 1 FROM user_passkeys k
                WHERE k.project_id = u.project_id AND k.user_id = u.id) AS has_passkey,
        COALESCE((SELECT json_group_array(slug) FROM (
                    SELECT DISTINCT c.slug AS slug
                    FROM idp_identity_links l
                    JOIN idp_connections c
                      ON c.project_id = l.project_id AND c.id = l.connection_id
                    WHERE l.project_id = u.project_id AND l.user_id = u.id
                    ORDER BY c.slug)), '[]') AS sso_connections,
        (i.identifier IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM user_attributes a
            WHERE a.project_id = u.project_id AND a.user_id = u.id
              AND a.key = i.identifier AND a.value <> '""')) AS missing_identifier
    FROM users u
    JOIN json_schemas js ON js.project_id = u.project_id AND js.url = u.schema_url
    LEFT JOIN (
        SELECT key AS object_type, value AS identifier FROM json_each(?) WHERE value <> ''
    ) i ON i.object_type = js.object_type
    WHERE u.project_id = ? AND u.status = 'active'
      -- No flow can serve a schema without an object type.
      AND js.object_type IS NOT NULL
) per_user
WHERE has_password OR has_passkey OR sso_connections <> '[]'
GROUP BY object_type, has_password, has_passkey, sso_connections, missing_identifier
ORDER BY object_type, has_password, has_passkey, sso_connections, missing_identifier
`

	// No FOR SHARE or FOR UPDATE: the write lock is held from BEGIN IMMEDIATE
	// (see lockProjectStmt). The select only reports an unknown user, for
	// LockUser, LockUserForDelete and LockUserForTeamCreate alike.
	lockUserStmt = `SELECT id FROM users WHERE project_id = ? AND id = ?`

	// SQLite runs one writer at a time, so reading in the delete's
	// transaction is enough: nothing else writes until it commits.
	userSessionIDsStmt = `SELECT id FROM sessions WHERE project_id = ? AND user_id = ? ORDER BY id`
	userTeamIDsStmt    = `SELECT team_id, status FROM team_memberships WHERE project_id = ? AND user_id = ? ORDER BY team_id`
)

type userStatements struct{ statement }

func newUserStatements(client queryExecutor) userStatements {
	return userStatements{client: client}
}

// CreateUser implements [service.UserStatements].
func (us userStatements) CreateUser(ctx context.Context, user *domain.CreateUser) error {
	if err := ensureManagedID(&user.ID, domain.PrefixUser); err != nil {
		return err
	}
	if len(user.Attributes) == 0 {
		return fmt.Errorf("user create requires attributes")
	}
	teamScope := user.AttributeTeamScope()
	now := nowUnixNano()

	return withTransaction(ctx, us.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, createUserHeaderStmt,
			user.ProjectID, user.SchemaURL, user.ID, user.LifecycleOwnerTeamID,
			domain.UserStatusActive.String(), now, now,
		); err != nil {
			return wrapError(err)
		}

		if err := insertUserAttributes(ctx, tx, user.ProjectID, user.ID, user.Attributes,
			user.Attributes.UniqueTeamScopes(nil, teamScope)); err != nil {
			return err
		}

		initialTeamID := ""
		if user.InitialMembershipTeamID != nil {
			initialTeamID = *user.InitialMembershipTeamID
		}
		if initialTeamID != "" {
			if _, err := tx.Exec(ctx, createUserMembershipStmt,
				user.ProjectID, initialTeamID, user.ID,
				domain.MembershipStatusActive.String(), now, now,
			); err != nil {
				return wrapError(err)
			}
		}
		rsi := newResourceScopeStatements(tx)
		edges := newAuthzMembershipEdgeStatements(tx)
		return authz.UserCreated(ctx, &rsi, &edges, user.ProjectID, user.ID, initialTeamID)
	})
}

// insertUserAttributes writes one attribute row per entry, with the team
// scope and value hash set for a unique-scoped value and the search text for
// one a search reads. uniqueTeams is index-aligned with attrs (see
// [domain.CreateAttributes.UniqueTeamScopes]).
func insertUserAttributes(ctx context.Context, tx queryExecutor, projectID, userID string, attrs domain.CreateAttributes, uniqueTeams []string) error {
	for i, a := range attrs {
		raw, err := json.Marshal(a.Value)
		if err != nil {
			return fmt.Errorf("marshal attribute %q: %w", a.Key, err)
		}
		var team, hash, searchText any
		if a.UniqueScope != domain.AttributeUniquenessUnspecified {
			sum := a.ValueHash
			team, hash = uniqueTeams[i], sum[:]
		}
		if a.SearchText != nil {
			searchText = *a.SearchText
		}
		if _, err := tx.Exec(ctx, createUserAttributeStmt,
			projectID, userID, string(a.Key), string(raw), team, hash, searchText,
		); err != nil {
			return wrapError(err)
		}
	}
	return nil
}

// GetUserUniqueAttributeScopes implements [service.UserStatements].
func (us userStatements) GetUserUniqueAttributeScopes(ctx context.Context, projectID, userID string) (map[domain.AttributeKey]string, error) {
	rows, err := us.client.Query(ctx, selectUserUniqueAttrScopesStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()

	scopes := make(map[domain.AttributeKey]string)
	for rows.Next() {
		var key, team string
		if err := rows.Scan(&key, &team); err != nil {
			return nil, err
		}
		scopes[domain.AttributeKey(key)] = team
	}
	return scopes, wrapError(rows.Err())
}

// GetTakenUniqueAttributeKeys implements [service.UserStatements].
func (us userStatements) GetTakenUniqueAttributeKeys(ctx context.Context, projectID, userID string, claims []service.UniqueAttributeClaim) ([]domain.AttributeKey, error) {
	if len(claims) == 0 {
		return nil, nil
	}
	var compiler statementCompiler
	compiler.WriteString("SELECT key FROM user_attributes WHERE project_id = ")
	compiler.WriteArg(projectID)
	compiler.WriteString(" AND user_id <> ")
	compiler.WriteArg(userID)
	compiler.WriteString(" AND (")
	for i, claim := range claims {
		if i > 0 {
			compiler.WriteString(" OR ")
		}
		compiler.WriteString("(unique_team_id = ")
		compiler.WriteArg(claim.TeamID)
		compiler.WriteString(" AND key = ")
		compiler.WriteArg(claim.Key)
		compiler.WriteString(" AND value_hash = ")
		compiler.WriteArg(claim.ValueHash[:])
		compiler.WriteString(")")
	}
	compiler.WriteString(")")
	rows, err := us.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()

	var keys []domain.AttributeKey
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, domain.AttributeKey(key))
	}
	return keys, wrapError(rows.Err())
}

// PatchUser implements [service.UserStatements] as a full rewrite of the
// user's attribute rows; a unique value colliding with another user's claim
// still surfaces as a UniqueError.
func (us userStatements) PatchUser(ctx context.Context, user *domain.PatchUser) error {
	if len(user.Attributes) == 0 {
		return fmt.Errorf("user patch requires attributes")
	}
	if len(user.UniqueTeamScopes) != len(user.Attributes) {
		return fmt.Errorf("user patch requires one unique team scope per attribute")
	}
	return withTransaction(ctx, us.client, func(ctx context.Context, tx queryExecutor) error {
		n, err := execAffected(ctx, tx, patchUserHeaderStmt,
			nowUnixNano(), user.SchemaURL, user.ProjectID, user.UserID, user.ExpectedUpdatedAt.UnixNano(),
		)
		if err != nil {
			return err
		}
		if n == 0 {
			return database.NewNoRowFoundError(nil)
		}
		if _, err := tx.Exec(ctx, deleteUserAttributesStmt, user.ProjectID, user.UserID); err != nil {
			return wrapError(err)
		}
		return insertUserAttributes(ctx, tx, user.ProjectID, user.UserID, user.Attributes,
			user.UniqueTeamScopes)
	})
}

// GetUser implements [service.UserStatements].
// By-id lookup is compileRead-shaped (#839): it skips the #838 list tripwire
// and reads the user's attributes inline in the same statement so a single-user
// GetUser implements [service.UserStatements]. It reads the user header,
// attributes, and any requested lifecycle owner team in one round trip.
func (us userStatements) GetUser(ctx context.Context, filter database.Filter[domain.UserField], opts service.UserQueryOptions) (*domain.User, error) {
	if opts.Search != nil {
		result, err := us.ListUsers(service.WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.UserField]{Filter: filter}, opts)
		if err != nil {
			return nil, err
		}
		switch len(result.Items) {
		case 0:
			return nil, database.NewNoRowFoundError(nil)
		case 1:
			return result.Items[0], nil
		default:
			return nil, database.NewMultipleRowsFoundError(nil)
		}
	}

	var compiler statementCompiler
	writeUserPageOpen(&compiler, database.OrderBy[domain.UserField]{})
	compiler.WriteString(userQuery)
	if _, err := writeUserQueryBody(&compiler, filter, opts); err != nil {
		return nil, err
	}
	compileLimit(&compiler, 2)
	if err := writeUserPageHydration(&compiler, opts); err != nil {
		return nil, err
	}

	rows, err := us.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	users, err := collectRows(rows, makeHydratedUserScanner(opts))
	if err != nil {
		return nil, wrapError(err)
	}
	switch len(users) {
	case 0:
		return nil, database.NewNoRowFoundError(nil)
	case 1:
		user := users[0]
		if opts.IncludeTeams {
			group := v2user.ProjectGroup{
				ProjectID: user.ProjectID,
				IDs:       []string{user.ID},
				ByID:      map[string]*domain.User{user.ID: user},
			}
			if err := us.hydrateUserGroupTeams(ctx, group, opts); err != nil {
				return nil, err
			}
		}
		return user, nil
	default:
		return nil, database.NewMultipleRowsFoundError(nil)
	}
}

func writeUserQueryBody(compiler *statementCompiler, readFilter database.Filter[domain.UserField], opts service.UserQueryOptions) (bool, error) {
	if opts.UniqueAttributesOnly {
		for i, a := range opts.Attributes {
			hash, err := domain.UniqueValueHash(a.Value)
			if err != nil {
				return false, fmt.Errorf("hash attribute %q: %w", a.Key, err)
			}
			// A join, not IN: under a filter on an indexed users column
			// (schema_url) SQLite walks those users and probes the attributes
			// per row. The subquery renames its columns so the unqualified
			// users filter stays unambiguous; SQLite pushes the outer
			// project_id equality into it. A user holds one row per key, so
			// the join keeps one row per user and LIMIT counts users.
			alias := fmt.Sprintf("ua%d", i)
			compiler.WriteString(" JOIN (SELECT project_id AS ua_project_id, user_id AS ua_user_id FROM user_attributes WHERE key = ")
			compiler.WriteArg(string(a.Key))
			compiler.WriteString(" AND value_hash = ")
			compiler.WriteArg(hash[:])
			if opts.UniqueTeamID != nil {
				compiler.WriteString(" AND unique_team_id = ")
				compiler.WriteArg(*opts.UniqueTeamID)
			}
			compiler.WriteString(") " + alias + " ON " + alias + ".ua_project_id = users.project_id AND " + alias + ".ua_user_id = users.id")
		}
	}

	hasWhere := false
	if readFilter != nil {
		writeConjunct(compiler, &hasWhere)
		compileFilter(compiler, readFilter, userSchema)
	}
	if !opts.UniqueAttributesOnly {
		for _, a := range opts.Attributes {
			writeConjunct(compiler, &hasWhere)
			raw, err := json.Marshal(a.Value)
			if err != nil {
				return false, fmt.Errorf("marshal attribute %q: %w", a.Key, err)
			}
			compiler.WriteString("EXISTS (SELECT 1 FROM user_attributes a WHERE a.project_id = users.project_id AND a.user_id = users.id AND a.key = ")
			compiler.WriteArg(string(a.Key))
			compiler.WriteString(" AND a.value = ")
			compiler.WriteArg(string(raw))
			compiler.WriteString(")")
		}
	}
	writeMembershipConjunct(compiler, &hasWhere, opts.MembershipTeamID)
	return hasWhere, nil
}

// ListUsers implements [service.UserStatements].
func (us userStatements) ListUsers(ctx context.Context, filter *database.ListOptions[domain.UserField], opts service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
	if err := authz.RequireManagementListFilter(ctx); err != nil {
		return nil, err
	}
	filter, err := v2user.ListOptions(filter, opts.Search != nil)
	if err != nil {
		return nil, err
	}

	readFilter, err := v2user.ApplyCursor(userSchema, filter.Filter, filter.Pagination)
	if err != nil {
		return nil, err
	}

	headers, nextCursor, err := pagination.Page(filter.Pagination, userSchema, func(limit uint32) ([]*domain.User, error) {
		if opts.Search != nil {
			return us.searchUsers(ctx, readFilter, filter.Pagination, opts, limit)
		}
		var compiler statementCompiler
		writeUserPageOpen(&compiler, filter.Pagination.OrderBy)
		compiler.WriteString(userQuery)
		hasWhere, err := writeUserQueryBody(&compiler, readFilter, opts)
		if err != nil {
			return nil, err
		}
		maybeWriteAuthzListPredicate(ctx, &compiler, &hasWhere, "users", "id")

		compileOrderBy(&compiler, filter.Pagination.OrderBy, userSchema)
		compileLimit(&compiler, limit)
		if err := writeUserPageHydration(&compiler, opts); err != nil {
			return nil, err
		}

		rows, err := us.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		items, err := collectRows(rows, makeHydratedUserScanner(opts))
		if err != nil {
			return nil, wrapError(err)
		}
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	if opts.Search != nil {
		if err := us.hydrateUsers(ctx, headers, opts); err != nil {
			return nil, err
		}
	} else if opts.IncludeTeams && len(headers) > 0 {
		for _, group := range groupUsersForTeams(headers) {
			if err := us.hydrateUserGroupTeams(ctx, group, opts); err != nil {
				return nil, err
			}
		}
	}

	return &database.ListResult[*domain.User]{
		Items:      headers,
		NextCursor: nextCursor,
	}, nil
}

func writeConjunct(c *statementCompiler, hasWhere *bool) {
	if *hasWhere {
		c.WriteString(" AND ")
		return
	}
	c.WriteString(" WHERE ")
	*hasWhere = true
}

// DeactivateUser implements [service.UserStatements].
func (us userStatements) DeactivateUser(ctx context.Context, projectID, userID string) error {
	return withTransaction(ctx, us.client, func(ctx context.Context, tx queryExecutor) error {
		now := nowUnixNano()
		n, err := execAffected(ctx, tx, deactivateUserStmt,
			domain.UserStatusDeactivated.String(), now, projectID, userID,
		)
		if err != nil {
			return err
		}
		if n == 0 {
			return database.NewNoRowFoundError(nil)
		}
		if _, err = tx.Exec(ctx, deactivateUserMembershipsStmt,
			domain.MembershipStatusRemoved.String(), now, projectID, userID,
			domain.MembershipStatusRemoved.String(),
		); err != nil {
			return wrapError(err)
		}
		edges := newAuthzMembershipEdgeStatements(tx)
		return authz.UserDeactivated(ctx, &edges, projectID, userID)
	})
}

// DeleteUserByID implements [service.UserStatements].
func (us userStatements) DeleteUserByID(ctx context.Context, projectID, userID string) error {
	return withTransaction(ctx, us.client, func(ctx context.Context, tx queryExecutor) error {
		// Memberships before edges, in the same order as the Postgres dialect.
		if _, err := tx.Exec(ctx, deleteUserMembershipsStmt, projectID, userID); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		edges := newAuthzMembershipEdgeStatements(tx)
		if err := authz.UserDeleted(ctx, &rsi, &edges, projectID, userID); err != nil {
			return err
		}
		n, err := execAffected(ctx, tx, deleteUserStmt, projectID, userID)
		if err != nil {
			return err
		}
		if n == 0 {
			return database.NewNoRowFoundError(nil)
		}
		return nil
	})
}

// LockUser implements [service.UserStatements].
func (us userStatements) LockUser(ctx context.Context, projectID, userID string) error {
	var locked string
	return wrapError(us.client.QueryRow(ctx, lockUserStmt, projectID, userID).Scan(&locked))
}

// LockUserForDelete implements [service.UserStatements].
func (us userStatements) LockUserForDelete(ctx context.Context, projectID, userID string) error {
	return us.LockUser(ctx, projectID, userID)
}

// LockUserSignInMethods implements [service.UserStatements]. A transaction
// already holds SQLite's one write lock from BEGIN IMMEDIATE, so there is
// nothing further to take.
func (us userStatements) LockUserSignInMethods(context.Context, string, string) error {
	return nil
}

// LockUserForTeamCreate implements [service.UserStatements].
func (us userStatements) LockUserForTeamCreate(ctx context.Context, projectID, userID string) error {
	return us.LockUser(ctx, projectID, userID)
}

// LockUserAccess implements [service.UserStatements]. The caller holds the
// user row through LockUserForDelete.
func (us userStatements) LockUserAccess(ctx context.Context, projectID, userID string) (*domain.UserAccess, error) {
	access := &domain.UserAccess{}
	ids := func(stmt string, into *[]string, args ...any) error {
		rows, err := us.client.Query(ctx, stmt, args...)
		if err != nil {
			return wrapError(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return wrapError(err)
			}
			*into = append(*into, id)
		}
		return wrapError(rows.Err())
	}
	if err := ids(userSessionIDsStmt, &access.SessionIDs, projectID, userID); err != nil {
		return nil, err
	}
	// Read every membership, including removed ones, then keep those that
	// still need a removal event — matching postgres LockUserAccess.
	rows, err := us.client.Query(ctx, userTeamIDsStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var teamID, status string
		if err := rows.Scan(&teamID, &status); err != nil {
			return nil, wrapError(err)
		}
		if status == domain.MembershipStatusRemoved.String() {
			continue
		}
		access.TeamIDs = append(access.TeamIDs, teamID)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return access, nil
}

func (us userStatements) UserExists(ctx context.Context, projectID, userID string) (bool, error) {
	var exists bool
	if err := us.client.QueryRow(ctx, userExistsStmt, projectID, userID).Scan(&exists); err != nil {
		return false, wrapError(err)
	}
	return exists, nil
}

func (us userStatements) UserActive(ctx context.Context, projectID, userID string) (bool, error) {
	var active bool
	if err := us.client.QueryRow(ctx, userActiveStmt, projectID, userID).Scan(&active); err != nil {
		return false, wrapError(err)
	}
	return active, nil
}

func (us userStatements) ListUserLoginGroups(ctx context.Context, projectID string, identifiers map[string]string) ([]domain.UserLoginGroup, error) {
	encoded, err := json.Marshal(identifiers)
	if err != nil {
		return nil, err
	}
	rows, err := us.client.Query(ctx, userLoginGroupsStmt, string(encoded), projectID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()

	var groups []domain.UserLoginGroup
	for rows.Next() {
		var group domain.UserLoginGroup
		var connections string
		if err := rows.Scan(&group.ObjectType, &group.HasPassword, &group.HasPasskey, &connections, &group.MissingIdentifier, &group.Count); err != nil {
			return nil, wrapError(err)
		}
		if err := json.Unmarshal([]byte(connections), &group.SSOConnections); err != nil {
			return nil, fmt.Errorf("read the connections of a login group: %w", err)
		}
		if len(group.SSOConnections) == 0 {
			group.SSOConnections = nil
		}
		groups = append(groups, group)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return groups, nil
}

func (us userStatements) hydrateUsers(ctx context.Context, users []*domain.User, opts service.UserQueryOptions) error {
	if len(users) == 0 {
		return nil
	}

	groups := v2user.GroupByProject(users)
	defer v2user.FillRepeats(groups)
	for _, group := range groups {
		if !opts.SkipAttributes {
			if err := us.hydrateUserGroup(ctx, group, opts); err != nil {
				return err
			}
		}
		if opts.IncludeTeams {
			if err := us.hydrateUserGroupTeams(ctx, group, opts); err != nil {
				return err
			}
		}
		if opts.IncludeLifecycleOwnerTeam {
			if err := us.hydrateUserGroupOwnerTeams(ctx, group); err != nil {
				return err
			}
		}
	}
	return nil
}

// hydrateUserGroupTeams loads the team memberships of an already-read page of users
// (ADR 059): one batched query keyed on the ids the page already returned.
// Joining memberships into the user query instead would multiply rows — LIMIT
// would count memberships rather than users, and the keyset cursor is
// marshalled from the last row's sort values, so fan-out corrupts it.
func (us userStatements) hydrateUserGroupTeams(ctx context.Context, group v2user.ProjectGroup, opts service.UserQueryOptions) error {
	limit := opts.TeamsLimit
	if limit <= 0 {
		limit = service.DefaultUserTeamsLimit
	}

	idsJSON, err := json.Marshal(group.IDs)
	if err != nil {
		return err
	}
	statusesJSON, err := json.Marshal(v2user.MembershipStatusStrings())
	if err != nil {
		return err
	}

	collector := v2user.NewTeamCollector(group, limit)
	rows, err := us.client.Query(ctx, userTeamsByIDsQuery, group.ProjectID, string(idsJSON), string(statusesJSON))
	if err != nil {
		return wrapError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			userID               string
			team                 domain.UserTeam
			status               string
			createdNano, updNano int64
		)
		// Timestamps come back as unix nanos here, the same way scanUserTeam
		// reads them for the paginated membership list.
		if err := rows.Scan(&userID, &team.TeamID, &team.TeamName, &status, &createdNano, &updNano, &team.Personal); err != nil {
			return err
		}
		team.ProjectID = group.ProjectID
		team.UserID = userID
		team.Status = domain.MembershipStatus(status)
		team.CreatedAt = timeFromUnixNano(createdNano)
		team.UpdatedAt = timeFromUnixNano(updNano)
		collector.Add(userID, team)
	}
	return wrapError(rows.Err())
}

// hydrateUserGroupOwnerTeams loads the lifecycle owner teams of an already-read
// page of users (ADR 059), keyed on the distinct owner ids the page returned.
// A page of self-owned users runs no query at all.
func (us userStatements) hydrateUserGroupOwnerTeams(ctx context.Context, group v2user.ProjectGroup) error {
	collector := v2user.NewOwnerTeamCollector(group)
	teamIDs := collector.TeamIDs()
	if len(teamIDs) == 0 {
		return nil
	}

	idsJSON, err := json.Marshal(teamIDs)
	if err != nil {
		return err
	}

	rows, err := us.client.Query(ctx, ownerTeamsByIDsQuery, group.ProjectID, string(idsJSON))
	if err != nil {
		return wrapError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			team                 domain.Team
			status               string
			createdNano, updNano int64
		)
		// Unix nanos here, the same way the membership hydrate reads them.
		if err := rows.Scan(&team.ID, &team.Name, &status, &createdNano, &updNano); err != nil {
			return err
		}
		team.ProjectID = group.ProjectID
		team.Status = domain.TeamStatus(status)
		team.CreatedAt = timeFromUnixNano(createdNano)
		team.UpdatedAt = timeFromUnixNano(updNano)
		collector.Add(team)
	}
	return wrapError(rows.Err())
}

func (us userStatements) hydrateUserGroup(ctx context.Context, group v2user.ProjectGroup, opts service.UserQueryOptions) error {
	idsJSON, err := json.Marshal(group.IDs)
	if err != nil {
		return err
	}
	var rows *sql.Rows
	if len(opts.AttributeKeys) > 0 {
		var keysJSON []byte
		keysJSON, err = json.Marshal(opts.AttributeKeys)
		if err != nil {
			return err
		}
		rows, err = us.client.Query(ctx, userAttributesByIDsAndKeysQuery, group.ProjectID, string(idsJSON), string(keysJSON))
	} else {
		rows, err = us.client.Query(ctx, userAttributesByIDsQuery, group.ProjectID, string(idsJSON))
	}
	if err != nil {
		return wrapError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var userID, key, valueJSON string
		if err := rows.Scan(&userID, &key, &valueJSON); err != nil {
			return err
		}
		var val any
		if err := json.Unmarshal([]byte(valueJSON), &val); err != nil {
			return fmt.Errorf("decode attribute value for %q: %w", key, err)
		}
		user, ok := group.ByID[userID]
		if !ok {
			continue
		}
		user.Attributes = append(user.Attributes, domain.Attribute{Key: domain.AttributeKey(key), Value: val})
	}
	return wrapError(rows.Err())
}

// writeUserPageOpen opens the page CTE with a window ordered like the inner
// query, so _ord, and the cursor read from the page's last row, follow the
// page's order by definition. The order names plain users columns only
// (EnsureOrderable refuses the computed ones), which the inner select carries.
func writeUserPageOpen(compiler *statementCompiler, orderBy database.OrderBy[domain.UserField]) {
	compiler.WriteString(userPageOpen)
	for i, column := range orderBy.Columns {
		if i == 0 {
			compiler.WriteString("ORDER BY ")
		} else {
			compiler.WriteString(", ")
		}
		compiler.WriteString("_p.")
		compiler.WriteString(userSchema.SQLName(column))
		if orderBy.Direction == database.OrderDesc {
			compiler.WriteString(" DESC")
		}
		compare.WriteNullsOrder(compiler, column, orderBy.Direction, userSchema)
	}
	compiler.WriteString(userPageOpenEnd)
}

func writeUserPageHydration(compiler *statementCompiler, opts service.UserQueryOptions) error {
	compiler.WriteString(userPageClose)
	switch {
	case opts.SkipAttributes:
		compiler.WriteString("'[]'")
	case len(opts.AttributeKeys) == 0:
		compiler.WriteString(userPageAllAttrsExpr)
	default:
		keysJSON, err := json.Marshal(opts.AttributeKeys)
		if err != nil {
			return err
		}
		compiler.WriteString(userPageKeyedAttrsOpen)
		compiler.WriteArg(string(keysJSON))
		compiler.WriteString(userPageKeyedAttrsClose)
	}
	if opts.IncludeLifecycleOwnerTeam {
		compiler.WriteString(userPageOwnerCols)
	}
	compiler.WriteString(userPageFrom)
	if opts.IncludeLifecycleOwnerTeam {
		compiler.WriteString(userPageOwnerJoin)
	}
	compiler.WriteString(userPageOrder)
	return nil
}

// groupUsersForTeams groups already-hydrated users by project without clearing
// Attributes (unlike v2user.GroupByProject).
func groupUsersForTeams(users []*domain.User) []v2user.ProjectGroup {
	byProject := make(map[string]*v2user.ProjectGroup, len(users))
	order := make([]string, 0, len(users))
	for _, u := range users {
		g, ok := byProject[u.ProjectID]
		if !ok {
			g = &v2user.ProjectGroup{
				ProjectID: u.ProjectID,
				ByID:      make(map[string]*domain.User),
			}
			byProject[u.ProjectID] = g
			order = append(order, u.ProjectID)
		}
		if _, seen := g.ByID[u.ID]; !seen {
			g.IDs = append(g.IDs, u.ID)
			g.ByID[u.ID] = u
		}
	}
	out := make([]v2user.ProjectGroup, 0, len(order))
	for _, id := range order {
		out = append(out, *byProject[id])
	}
	return out
}

func makeHydratedUserScanner(opts service.UserQueryOptions) func(*sql.Rows) (*domain.User, error) {
	return func(rows *sql.Rows) (*domain.User, error) {
		user := new(domain.User)
		var (
			rawAttrs                        string
			ownerID, ownerName, ownerStatus sql.NullString
			ownerCreatedNano, ownerUpdNano  sql.NullInt64
		)
		more := make([]any, 0, 6)
		more = append(more, &rawAttrs)
		if opts.IncludeLifecycleOwnerTeam {
			more = append(more, &ownerID, &ownerName, &ownerStatus, &ownerCreatedNano, &ownerUpdNano)
		}
		if err := scanUserColumns(rows, user, more...); err != nil {
			return nil, err
		}
		if !opts.SkipAttributes {
			attrs, err := v2user.DecodeAttributes([]byte(rawAttrs))
			if err != nil {
				return nil, err
			}
			user.Attributes = attrs
		}
		if opts.IncludeLifecycleOwnerTeam {
			user.LifecycleOwnerTeamLoaded = true
			if ownerID.Valid {
				user.LifecycleOwnerTeam = &domain.Team{
					ProjectID: user.ProjectID,
					ID:        ownerID.String,
					Name:      ownerName.String,
					Status:    domain.TeamStatus(ownerStatus.String),
					CreatedAt: timeFromUnixNano(ownerCreatedNano.Int64),
					UpdatedAt: timeFromUnixNano(ownerUpdNano.Int64),
				}
			}
		}
		return user, nil
	}
}

func scanUserHeader(rows *sql.Rows) (*domain.User, error) {
	user := new(domain.User)
	return user, scanUserColumns(rows, user)
}

// scanUserSearchHeader scans a search read's row: the user header, then the
// text the user matched on.
func scanUserSearchHeader(rows *sql.Rows) (*domain.User, error) {
	user := new(domain.User)
	return user, scanUserColumns(rows, user, &user.MatchedText)
}

// scanUserColumns scans the user header columns into user, then the columns a
// read selects after them into more.
func scanUserColumns(rows *sql.Rows, user *domain.User, more ...any) error {
	var (
		lifecycleOwner       sql.NullString
		status               string
		createdNano, updNano int64
	)
	if err := rows.Scan(append([]any{
		&user.ProjectID,
		&user.SchemaURL,
		&user.ID,
		&lifecycleOwner,
		&status,
		&createdNano,
		&updNano,
	}, more...)...); err != nil {
		return err
	}
	if lifecycleOwner.Valid {
		v := lifecycleOwner.String
		user.LifecycleOwnerTeamID = &v
	}
	user.Metadata.Status = domain.UserStatus(status)
	user.Metadata.CreatedAt = timeFromUnixNano(createdNano)
	user.Metadata.UpdatedAt = timeFromUnixNano(updNano)
	return nil
}

// SearchUserIndex implements [service.UserStatements]: one UNION ALL of one
// range of idx_user_attributes_search per arm, each with its own ORDER BY and
// LIMIT, so each is one range of the index read to the limit, and nothing else
// is read. SQLite takes ORDER BY and LIMIT only in a subquery of a
// compound select.
func (us userStatements) SearchUserIndex(ctx context.Context, ranges []domain.UserSearchRange, prefix string, limit int) ([]domain.UserSearchRange, error) {
	if err := authz.RequireUnfilteredBatch(ctx); err != nil {
		return nil, err
	}
	if len(ranges) == 0 {
		return ranges, nil
	}
	lower, upper, bounded := v2user.SearchBounds(prefix)
	var compiler statementCompiler
	for i, r := range ranges {
		if i > 0 {
			compiler.WriteString(" UNION ALL ")
		}
		compiler.WriteString(userSearchIndexArm)
		compiler.WriteArg(r.ProjectID)
		compiler.WriteString(" AND key = ")
		compiler.WriteArg(string(r.Key))
		compiler.WriteString(" AND search_text >= ")
		compiler.WriteArg(lower)
		if bounded {
			compiler.WriteString(" AND search_text < ")
			compiler.WriteArg(upper)
		}
		compiler.WriteString(" ORDER BY search_text, user_id")
		compileLimit(&compiler, uint32(limit))
		compiler.WriteString(")")
	}
	rows, err := us.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	arms := v2user.SearchIndexArms(ranges)
	for rows.Next() {
		var projectID, key string
		var hit domain.UserSearchHit
		if err := rows.Scan(&projectID, &key, &hit.UserID, &hit.MatchedText); err != nil {
			return nil, wrapError(err)
		}
		arm := arms[v2user.SearchIndexArm{ProjectID: projectID, Key: domain.AttributeKey(key)}]
		ranges[arm].Hits = append(ranges[arm].Hits, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return v2user.MarkSearchIndexFull(ranges, limit), nil
}

// searchUsers runs a search read (see [service.UserSearch]): one statement
// per arm, each a range of idx_user_attributes_search joined to its users and
// read in index order. The arms' pages are merged into the one order they
// share.
func (us userStatements) searchUsers(ctx context.Context, readFilter database.Filter[domain.UserField], page database.Page[domain.UserField], opts service.UserQueryOptions, limit uint32) ([]*domain.User, error) {
	if opts.UniqueAttributesOnly || len(opts.Attributes) > 0 {
		return nil, fmt.Errorf("user search cannot be combined with an attribute match")
	}
	search := opts.Search
	lower, upper, bounded := v2user.SearchBounds(search.Prefix)
	lower, err := v2user.SearchLower(lower, page)
	if err != nil {
		return nil, err
	}

	pages := make([][]*domain.User, 0, len(search.Arms))
	for _, arm := range search.Arms {
		var compiler statementCompiler
		compiler.WriteString(userSearchQuery)
		compiler.WriteArg(search.ProjectID)
		compiler.WriteString(" AND key = ")
		compiler.WriteArg(string(arm.Key))
		compiler.WriteString(" AND search_text >= ")
		compiler.WriteArg(lower)
		if bounded {
			compiler.WriteString(" AND search_text < ")
			compiler.WriteArg(upper)
		}
		compiler.WriteString(userSearchJoin)

		hasWhere := false
		if armFilter := database.And(readFilter, arm.Users); len(armFilter.Filters) > 0 {
			writeConjunct(&compiler, &hasWhere)
			compileFilter(&compiler, armFilter, userSchema)
		}
		writeMembershipConjunct(&compiler, &hasWhere, opts.MembershipTeamID)
		maybeWriteAuthzListPredicate(ctx, &compiler, &hasWhere, "users", "id")

		compileOrderBy(&compiler, page.OrderBy, userSchema)
		compileLimit(&compiler, limit)

		found, err := us.querySearchArm(ctx, &compiler)
		if err != nil {
			return nil, err
		}
		pages = append(pages, found)
	}
	return v2user.MergeSearchPages(pages, limit), nil
}

// querySearchArm runs one arm's statement. It is its own function so the rows
// close before the next arm's statement runs.
func (us userStatements) querySearchArm(ctx context.Context, compiler *statementCompiler) ([]*domain.User, error) {
	rows, err := us.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	found, err := collectRows(rows, scanUserSearchHeader)
	if err != nil {
		return nil, wrapError(err)
	}
	return found, nil
}

// writeMembershipConjunct requires an active membership of teamID, when set.
func writeMembershipConjunct(c *statementCompiler, hasWhere *bool, teamID *string) {
	if teamID == nil {
		return
	}
	writeConjunct(c, hasWhere)
	c.WriteString("EXISTS (SELECT 1 FROM team_memberships m WHERE m.project_id = users.project_id AND m.user_id = users.id AND m.team_id = ")
	c.WriteArg(*teamID)
	c.WriteString(" AND m.status = ")
	c.WriteArg(domain.MembershipStatusActive.String())
	c.WriteString(")")
}

var _ service.UserStatements = (*userStatements)(nil)
