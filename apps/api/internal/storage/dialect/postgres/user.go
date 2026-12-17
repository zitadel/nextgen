package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/compare"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	v2user "github.com/zitadel/nextgen/internal/storage/user"
)

var userSchema = v2user.NewSchema(v2user.SchemaSQL{TablePrefix: "zitadel_nextgen."})

const (
	teamMembershipsTable = "zitadel_nextgen.team_memberships"

	userInsertSQL = `
WITH _input_data AS (
    SELECT *,
           unique_scope_txt::zitadel_nextgen.uniqueness_scope AS unique_scope
    FROM unnest(
        $6::text[],
        $7::jsonb[],
        $8::bytea[],
        $9::text[],
        $11::text[]
    ) AS t(key, value, value_hash, unique_scope_txt, search_text)
),
_user_header AS (
    INSERT INTO zitadel_nextgen.users (project_id, schema_url, id, lifecycle_owner_team_id, status)
    VALUES ($1, $2, $3, $4, 'active')
    RETURNING project_id, id
),
_attributes AS (
    INSERT INTO zitadel_nextgen.user_attributes (
        project_id, user_id, key, value, unique_team_id, value_hash, search_text
    )
    SELECT h.project_id, h.id, d.key, d.value,
           CASE WHEN d.value_hash IS NULL THEN NULL
                WHEN d.unique_scope = 'project'::zitadel_nextgen.uniqueness_scope THEN ''
                ELSE COALESCE($5::text, '')
           END,
           d.value_hash,
           d.search_text
    FROM _input_data d CROSS JOIN _user_header h
),
_membership AS (
    INSERT INTO zitadel_nextgen.team_memberships (project_id, team_id, user_id, status)
    SELECT h.project_id, $10::text, h.id, 'active'
    FROM _user_header h
    WHERE $10::text IS NOT NULL AND $10::text <> ''
)
SELECT 1;
`

	// patchUserHeaderStmt rewrites the header row. The updated_at predicate is
	// the optimistic guard: a row that moved past the value the merge was
	// computed against matches nothing, and the caller retries from a fresh
	// read.
	patchUserHeaderStmt = `
UPDATE zitadel_nextgen.users
SET updated_at = NOW(), schema_url = $1
WHERE project_id = $2 AND id = $3 AND updated_at = $4
`

	selectUserUniqueAttrScopesStmt = `
SELECT key, unique_team_id FROM zitadel_nextgen.user_attributes
WHERE project_id = $1 AND user_id = $2 AND value_hash IS NOT NULL
`

	deleteUserAttributesStmt = `
DELETE FROM zitadel_nextgen.user_attributes
WHERE project_id = $1 AND user_id = $2
`

	// patchUserAttributesSQL bulk-inserts the full post-merge attribute set,
	// mirroring the tail of userInsertSQL. It runs after the delete statement
	// above, so the whole patch is a full rewrite of the user's rows;
	// diff-based reconciliation (see migration/sql/user_examples/patch.sql) is
	// the upgrade path if attribute counts ever make that churn matter. Team
	// scopes come per-attribute ($6), resolved by the service from the
	// pre-rewrite rows so an existing claim keeps the scope create gave it.
	patchUserAttributesSQL = `
INSERT INTO zitadel_nextgen.user_attributes (
    project_id, user_id, key, value, unique_team_id, value_hash, search_text
)
SELECT $1, $2, d.key, d.value,
       CASE WHEN d.value_hash IS NOT NULL THEN d.unique_team_id END,
       d.value_hash,
       d.search_text
FROM unnest(
    $3::text[],
    $4::jsonb[],
    $5::bytea[],
    $6::text[],
    $7::text[]
) AS d(key, value, value_hash, unique_team_id, search_text)
`

	userColumns = `project_id, schema_url, id, lifecycle_owner_team_id, status, created_at, updated_at`

	userQuery = `SELECT ` + userColumns + ` FROM zitadel_nextgen.users`

	// userPageOpen and userPageOpenEnd frame the window that numbers the page's
	// rows: writeUserPageOpen puts the page's own order between them, so the
	// numbering does not rest on the window seeing rows in input order.
	userPageOpen    = `WITH page AS MATERIALIZED (SELECT _p.*, ROW_NUMBER() OVER (`
	userPageOpenEnd = `) AS _ord FROM (`
	userPageClose   = `) _p) SELECT p.project_id, p.schema_url, p.id, p.lifecycle_owner_team_id, p.status, p.created_at, p.updated_at, `

	userPageAllAttrsExpr = `COALESCE((SELECT json_agg(json_build_array(ua.key, ua.value)) FROM ` + userAttributesTable + ` ua` +
		` WHERE ua.project_id = p.project_id AND ua.user_id = p.id), '[]'::json)`
	userPageKeyedAttrsOpen = `COALESCE((SELECT json_agg(json_build_array(ua.key, ua.value)) FROM ` + userAttributesTable + ` ua` +
		` WHERE ua.project_id = p.project_id AND ua.user_id = p.id AND ua.key = ANY(`
	userPageKeyedAttrsClose = `::text[])), '[]'::json)`

	// userPageTeamsOpen renders each membership's timestamps as RFC 3339 in UTC:
	// json_build_object would write a timestamptz in the session's TimeZone, and
	// decoding the JSON bypasses the pool's UTC scan location.
	userPageTeamsOpen = `, COALESCE((SELECT json_agg(json_build_object('team_id', sub.team_id, 'team_name', sub.name, 'status', sub.status, 'created_at', to_char(sub.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), 'updated_at', to_char(sub.updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), 'personal', sub.personal) ORDER BY sub.name, sub.team_id) FROM (SELECT m.team_id, t.name, m.status, m.created_at, m.updated_at, COALESCE(t.personal_owner_user_id = m.user_id, false) AS personal FROM zitadel_nextgen.team_memberships m JOIN zitadel_nextgen.teams t ON t.project_id = m.project_id AND t.id = m.team_id WHERE m.project_id = p.project_id AND m.user_id = p.id AND m.status = ANY(`
	userPageTeamsMid  = `::text[]) ORDER BY t.name, m.team_id LIMIT `
	userPageTeamsEnd  = `) sub), '[]'::json)`

	userPageOwnerCols = `, ot.id, ot.name, ot.status, ot.created_at, ot.updated_at`
	userPageFrom      = ` FROM page p`
	userPageOwnerJoin = ` LEFT JOIN zitadel_nextgen.teams ot ON ot.project_id = p.project_id AND ot.id = p.lifecycle_owner_team_id`
	userPageOrder     = ` ORDER BY p._ord`

	// userSearchIndexArm opens one range of a user search across projects,
	// which carries the project and property its rows answer for.
	userSearchIndexArm = `(SELECT project_id, key, user_id, search_text FROM ` + userAttributesTable + ` WHERE search_text IS NOT NULL AND project_id = `

	// userSearchQuery and userSearchJoin frame the one range of
	// idx_user_attributes_search a search arm reads: the arm's key and the
	// bounds of the term go between them. The subquery renames its columns
	// (see the v2user search columns), so the users filter, the cursor and the
	// order after the join name columns of either side unqualified. It states
	// the project itself, so the range does not depend on the planner carrying
	// the users filter over.
	userSearchQuery = `SELECT project_id, schema_url, id, lifecycle_owner_team_id, status, created_at, updated_at, ` + v2user.SearchTextColumn + `
FROM zitadel_nextgen.users
JOIN (SELECT project_id AS ` + v2user.SearchProjectIDColumn + `, user_id AS ` + v2user.SearchUserIDColumn + `, search_text AS ` + v2user.SearchTextColumn + `
      FROM zitadel_nextgen.user_attributes
      WHERE search_text IS NOT NULL AND project_id = `
	userSearchJoin = `) ua ON ua.` + v2user.SearchProjectIDColumn + ` = zitadel_nextgen.users.project_id AND ua.` + v2user.SearchUserIDColumn + ` = zitadel_nextgen.users.id`

	userAttributesTable = "zitadel_nextgen.user_attributes"

	// userTeamsByIDsQuery hydrates the team memberships of one page of users
	// (ADR 059), ordered so each user's rows arrive together and by team name.
	//
	// The cap is applied in Go rather than by a per-user ROW_NUMBER window,
	// which would bound the read to cap+1 rows per user: the Spanner emulator
	// rejects analytic functions, and stmttest asserts all three dialects
	// behave alike, so the portable shape wins over the tighter one.
	userTeamsByIDsQuery = `
SELECT m.user_id, m.team_id, t.name, m.status, m.created_at, m.updated_at,
  COALESCE(t.personal_owner_user_id = m.user_id, false)
FROM zitadel_nextgen.team_memberships m
JOIN zitadel_nextgen.teams t
  ON t.project_id = m.project_id AND t.id = m.team_id
WHERE m.project_id = $1
  AND m.user_id = ANY ($2::text[])
  AND m.status = ANY ($3::text[])
ORDER BY m.user_id, t.name, m.team_id
`

	// ownerTeamsByIDsQuery hydrates the lifecycle owner teams of one page of
	// users (ADR 059), keyed on the distinct owner ids the page returned.
	ownerTeamsByIDsQuery = `
SELECT id, name, status, created_at, updated_at
FROM zitadel_nextgen.teams
WHERE project_id = $1 AND id = ANY ($2::text[])
`

	userAttributesByIDsQuery = `
SELECT user_id, key, value
FROM zitadel_nextgen.user_attributes
WHERE project_id = $1
  AND user_id = ANY ($2::text[])
  AND (cardinality($3::text[]) = 0 OR key = ANY ($3::text[]))
`

	// userLoginGroupsStmt groups a project's active users by what the login
	// sees of them, from the primary keys and the (project_id, user_id)
	// prefixes of the three credential tables and of user_attributes. A user's
	// links are the slugs of their connections, as one sorted JSON array. The
	// identifiers arrive as two parallel arrays; the COLLATE "C" matches the
	// columns they are compared with.
	userLoginGroupsStmt = `
SELECT object_type, has_password, has_passkey, sso_connections, missing_identifier, COUNT(*)
FROM (
    SELECT js.object_type AS object_type,
        EXISTS (SELECT 1 FROM zitadel_nextgen.user_passwords p
                WHERE p.project_id = u.project_id AND p.user_id = u.id) AS has_password,
        EXISTS (SELECT 1 FROM zitadel_nextgen.user_passkeys k
                WHERE k.project_id = u.project_id AND k.user_id = u.id) AS has_passkey,
        COALESCE((SELECT jsonb_agg(DISTINCT c.slug ORDER BY c.slug)::text
                  FROM zitadel_nextgen.idp_identity_links l
                  JOIN zitadel_nextgen.idp_connections c
                    ON c.project_id = l.project_id AND c.id = l.connection_id
                  WHERE l.project_id = u.project_id AND l.user_id = u.id), '[]') AS sso_connections,
        (i.identifier IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM zitadel_nextgen.user_attributes a
            WHERE a.project_id = u.project_id AND a.user_id = u.id
              AND a.key = i.identifier AND a.value <> '""'::jsonb)) AS missing_identifier
    FROM zitadel_nextgen.users u
    JOIN zitadel_nextgen.json_schemas js ON js.project_id = u.project_id AND js.url = u.schema_url
    LEFT JOIN (
        SELECT t.object_type COLLATE "C" AS object_type, t.identifier COLLATE "C" AS identifier
        FROM unnest($2::text[], $3::text[]) AS t(object_type, identifier)
        WHERE t.identifier <> ''
    ) i ON i.object_type = js.object_type
    WHERE u.project_id = $1 AND u.status = 'active'
      -- No flow can serve a schema without an object type.
      AND js.object_type IS NOT NULL
) per_user
WHERE has_password OR has_passkey OR sso_connections <> '[]'
GROUP BY object_type, has_password, has_passkey, sso_connections, missing_identifier
ORDER BY object_type, has_password, has_passkey, sso_connections, missing_identifier
`

	deactivateUserStmt = `
UPDATE zitadel_nextgen.users
SET status = $1, updated_at = NOW()
WHERE project_id = $2 AND id = $3
`

	deactivateUserMembershipsStmt = `
UPDATE zitadel_nextgen.team_memberships
SET status = $1, updated_at = NOW()
WHERE project_id = $2 AND user_id = $3 AND status <> $1
`

	deleteUserMembershipsStmt = `
DELETE FROM zitadel_nextgen.team_memberships
WHERE project_id = $1 AND user_id = $2
`

	// FOR SHARE conflicts with the row lock an UPDATE or DELETE of the user
	// takes, and with the stronger locking reads (LockUserForDelete, the
	// password writes). It does not conflict with a plain read or with
	// another FOR SHARE, so two adds of the same user do not wait for each
	// other. A plain SELECT would not wait at READ COMMITTED. After a wait the row is read
	// again, so a user deleted meanwhile matches no row.
	lockUserStmt = `SELECT id FROM zitadel_nextgen.users WHERE project_id = $1 AND id = $2 FOR SHARE`
	// FOR UPDATE also conflicts with the lock a foreign key check takes, so
	// no session or membership naming the user is written until the delete
	// commits.
	lockUserForDeleteStmt = `SELECT id FROM zitadel_nextgen.users WHERE project_id = $1 AND id = $2 FOR UPDATE`
	// FOR NO KEY UPDATE conflicts with itself, so a person's team creates
	// take turns, and not with the FOR KEY SHARE a foreign key check takes,
	// so sessions and memberships naming the user are still written.
	lockUserForTeamCreateStmt = `SELECT id FROM zitadel_nextgen.users WHERE project_id = $1 AND id = $2 FOR NO KEY UPDATE`
	lockUserSessionsStmt      = `SELECT id FROM zitadel_nextgen.sessions WHERE project_id = $1 AND user_id = $2 ORDER BY id FOR UPDATE`
	// Lock every membership row, including already-removed ones: a concurrent
	// AddMember can reactivate a removed membership, and that status-only
	// update must wait for this lock so DeleteUserByID either records the
	// removal or sees the membership already gone.
	lockUserTeamsStmt = `SELECT team_id, status FROM zitadel_nextgen.team_memberships WHERE project_id = $1 AND user_id = $2 ORDER BY team_id FOR UPDATE`

	deleteUserStmt = `
DELETE FROM zitadel_nextgen.users
WHERE project_id = $1 AND id = $2
`

	userExistsStmt = `
SELECT EXISTS (
    SELECT 1 FROM zitadel_nextgen.users
    WHERE project_id = $1 AND id = $2
)
`

	userActiveStmt = `
SELECT EXISTS (
    SELECT 1 FROM zitadel_nextgen.users
    WHERE project_id = $1 AND id = $2 AND status = 'active'
)
`
)

type userStatements struct{ statement }

func newUserStatements(client queryExecutor) userStatements {
	return userStatements{
		client: client,
	}
}

// CreateUser implements [service.UserStatements].
func (us userStatements) CreateUser(ctx context.Context, user *domain.CreateUser) error {
	if err := ensureManagedID(&user.ID, domain.PrefixUser); err != nil {
		return err
	}
	if len(user.Attributes) == 0 {
		return fmt.Errorf("user create requires attributes")
	}
	keys, values, hashes, scopes, searchTexts, err := userAttributeArrays(user.Attributes)
	if err != nil {
		return err
	}

	teamScope := user.AttributeTeamScope()
	args := []any{
		user.ProjectID, user.SchemaURL, user.ID, user.LifecycleOwnerTeamID,
		teamScope,
		keys, values, hashes, scopes,
	}

	initialTeamID := ""
	if user.InitialMembershipTeamID != nil {
		initialTeamID = *user.InitialMembershipTeamID
	}
	var membershipTeamID any
	if initialTeamID != "" {
		membershipTeamID = initialTeamID
	}
	args = append(args, membershipTeamID, searchTexts)

	return withTransaction(ctx, us.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, userInsertSQL, args...); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		edges := newAuthzMembershipEdgeStatements(tx)
		return authz.UserCreated(ctx, &rsi, &edges, user.ProjectID, user.ID, initialTeamID)
	})
}

// userAttributeArrays flattens attribute rows into the parallel arrays the
// bulk insert statements unnest. searchTexts holds nil for an attribute no
// search reads.
func userAttributeArrays(attrs domain.CreateAttributes) (keys []domain.AttributeKey, values, hashes [][]byte, scopes []string, searchTexts []*string, err error) {
	keys = make([]domain.AttributeKey, len(attrs))
	values = make([][]byte, len(attrs))
	hashes = make([][]byte, len(attrs))
	scopes = make([]string, len(attrs))
	searchTexts = make([]*string, len(attrs))

	for i, a := range attrs {
		raw, err := json.Marshal(a.Value)
		if err != nil {
			return nil, nil, nil, nil, nil, fmt.Errorf("marshal attribute %q: %w", a.Key, err)
		}
		keys[i] = a.Key
		values[i] = raw
		if a.UniqueScope == domain.AttributeUniquenessUnspecified {
			hashes[i] = nil
		} else {
			sum := a.ValueHash
			hashes[i] = append([]byte(nil), sum[:]...)
		}
		scopes[i] = uniquenessScopeLiteral(a.UniqueScope)
		searchTexts[i] = a.SearchText
	}
	return keys, values, hashes, scopes, searchTexts, nil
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
	keys, values, hashes, _, searchTexts, err := userAttributeArrays(user.Attributes)
	if err != nil {
		return err
	}

	return withTransaction(ctx, us.client, func(ctx context.Context, tx queryExecutor) error {
		tag, err := tx.Exec(ctx, patchUserHeaderStmt,
			user.SchemaURL, user.ProjectID, user.UserID, user.ExpectedUpdatedAt,
		)
		if err != nil {
			return wrapError(err)
		}
		if tag.RowsAffected() == 0 {
			return wrapError(pgx.ErrNoRows)
		}
		if _, err := tx.Exec(ctx, deleteUserAttributesStmt, user.ProjectID, user.UserID); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, patchUserAttributesSQL,
			user.ProjectID, user.UserID,
			keys, values, hashes, user.UniqueTeamScopes, searchTexts,
		); err != nil {
			return wrapError(err)
		}
		return nil
	})
}

// GetUserUniqueAttributeScopes implements [service.UserStatements].
func (us userStatements) GetUserUniqueAttributeScopes(ctx context.Context, projectID, userID string) (map[domain.AttributeKey]string, error) {
	rows, err := us.client.Query(ctx, selectUserUniqueAttrScopesStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	scopes := make(map[domain.AttributeKey]string)
	_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
		var (
			key  domain.AttributeKey
			team string
		)
		if err := row.Scan(&key, &team); err != nil {
			return struct{}{}, err
		}
		scopes[key] = team
		return struct{}{}, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return scopes, nil
}

// GetTakenUniqueAttributeKeys implements [service.UserStatements].
func (us userStatements) GetTakenUniqueAttributeKeys(ctx context.Context, projectID, userID string, claims []service.UniqueAttributeClaim) ([]domain.AttributeKey, error) {
	if len(claims) == 0 {
		return nil, nil
	}
	var compiler statementCompiler
	compiler.WriteString("SELECT key FROM ")
	compiler.WriteString(userAttributesTable)
	compiler.WriteString(" WHERE project_id = ")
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
	keys, err := pgx.CollectRows(rows, pgx.RowTo[domain.AttributeKey])
	if err != nil {
		return nil, wrapError(err)
	}
	return keys, nil
}

// GetUser implements [service.UserStatements].
// By-id lookup is compileRead-shaped (#839): it skips the #838 list tripwire
// GetUser implements [service.UserStatements]. It reads the user header,
// attributes, and any requested teams or lifecycle owner team in one round trip.
func (us userStatements) GetUser(ctx context.Context, filter database.Filter[domain.UserField], opts service.UserQueryOptions) (*domain.User, error) {
	if opts.Search != nil {
		result, err := us.ListUsers(service.WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.UserField]{Filter: filter}, opts)
		if err != nil {
			return nil, err
		}
		switch len(result.Items) {
		case 0:
			return nil, wrapError(pgx.ErrNoRows)
		case 1:
			return result.Items[0], nil
		default:
			return nil, wrapError(pgx.ErrTooManyRows)
		}
	}

	var compiler statementCompiler
	writeUserPageOpen(&compiler, database.OrderBy[domain.UserField]{})
	compiler.WriteString(userQuery)
	if _, err := writeUserQueryBody(&compiler, filter, opts); err != nil {
		return nil, err
	}
	compileLimit(&compiler, 2)
	writeUserPageHydration(&compiler, opts)

	rows, err := us.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	users, err := pgx.CollectRows(rows, makeHydratedUserScanner(opts))
	if err != nil {
		return nil, wrapError(err)
	}
	switch len(users) {
	case 0:
		return nil, wrapError(pgx.ErrNoRows)
	case 1:
		return users[0], nil
	default:
		return nil, wrapError(pgx.ErrTooManyRows)
	}
}

func writeUserQueryBody(compiler *statementCompiler, readFilter database.Filter[domain.UserField], opts service.UserQueryOptions) (bool, error) {
	if opts.UniqueAttributesOnly {
		for i, a := range opts.Attributes {
			hash, err := domain.UniqueValueHash(a.Value)
			if err != nil {
				return false, fmt.Errorf("hash attribute %q: %w", a.Key, err)
			}
			// A join, not IN: Postgres 16 and older run a correlated IN once
			// per users row. The subquery renames its columns so the
			// unqualified users filter stays unambiguous; the planner pushes
			// the outer project_id equality into it. A user holds one row per
			// key, so the join keeps one row per user and LIMIT counts users.
			alias := fmt.Sprintf("ua%d", i)
			compiler.WriteString(" JOIN (SELECT project_id AS ua_project_id, user_id AS ua_user_id FROM ")
			compiler.WriteString(userAttributesTable)
			compiler.WriteString(" WHERE key = ")
			compiler.WriteArg(a.Key)
			compiler.WriteString(" AND value_hash = ")
			compiler.WriteArg(hash[:])
			if opts.UniqueTeamID != nil {
				compiler.WriteString(" AND unique_team_id = ")
				compiler.WriteArg(*opts.UniqueTeamID)
			}
			compiler.WriteString(") " + alias + " ON " + alias + ".ua_project_id = zitadel_nextgen.users.project_id AND " + alias + ".ua_user_id = zitadel_nextgen.users.id")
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
			compiler.WriteString("EXISTS (SELECT 1 FROM ")
			compiler.WriteString(userAttributesTable)
			compiler.WriteString(" a WHERE a.project_id = zitadel_nextgen.users.project_id AND a.user_id = zitadel_nextgen.users.id AND a.key = ")
			compiler.WriteArg(a.Key)
			compiler.WriteString(" AND a.value = ")
			compiler.WriteArg(string(raw))
			compiler.WriteString("::jsonb AND jsonb_typeof(a.value) IN ('string', 'number', 'boolean'))")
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

	users, nextCursor, err := pagination.Page(filter.Pagination, userSchema, func(limit uint32) ([]*domain.User, error) {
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
		maybeWriteAuthzListPredicate(ctx, &compiler, &hasWhere, "zitadel_nextgen.users", "id")

		compileOrderBy(&compiler, filter.Pagination.OrderBy, userSchema)
		compileLimit(&compiler, limit)
		writeUserPageHydration(&compiler, opts)

		rows, err := us.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		items, err := pgx.CollectRows(rows, makeHydratedUserScanner(opts))
		if err != nil {
			return nil, wrapError(err)
		}
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	if opts.Search != nil {
		if err := us.hydrateUsers(ctx, users, opts); err != nil {
			return nil, err
		}
	}

	return &database.ListResult[*domain.User]{
		Items:      users,
		NextCursor: nextCursor,
	}, nil
}

// SearchUserIndex implements [service.UserStatements]: one UNION ALL of one
// range of idx_user_attributes_search per arm, each with its own ORDER BY and
// LIMIT, so each is one range of the index read to the limit, and nothing else
// is read.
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
		compiler.WriteArg(r.Key)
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
		var projectID string
		var key domain.AttributeKey
		var hit domain.UserSearchHit
		if err := rows.Scan(&projectID, &key, &hit.UserID, &hit.MatchedText); err != nil {
			return nil, wrapError(err)
		}
		arm := arms[v2user.SearchIndexArm{ProjectID: projectID, Key: key}]
		ranges[arm].Hits = append(ranges[arm].Hits, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return v2user.MarkSearchIndexFull(ranges, limit), nil
}

// searchUsers runs a search read (see [service.UserSearch]): one statement
// per arm, each a range of idx_user_attributes_search joined to its users and
// read in index order, so LIMIT stops it after a page however many users
// match. The arms' pages are merged into the one order they share.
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
		compiler.WriteArg(arm.Key)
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
		maybeWriteAuthzListPredicate(ctx, &compiler, &hasWhere, "zitadel_nextgen.users", "id")

		compileOrderBy(&compiler, page.OrderBy, userSchema)
		compileLimit(&compiler, limit)

		rows, err := us.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		found, err := pgx.CollectRows(rows, scanUserSearchHeader)
		if err != nil {
			return nil, wrapError(err)
		}
		pages = append(pages, found)
	}
	return v2user.MergeSearchPages(pages, limit), nil
}

// writeMembershipConjunct requires an active membership of teamID, when set.
func writeMembershipConjunct(c *statementCompiler, hasWhere *bool, teamID *string) {
	if teamID == nil {
		return
	}
	writeConjunct(c, hasWhere)
	c.WriteString("EXISTS (SELECT 1 FROM ")
	c.WriteString(teamMembershipsTable)
	c.WriteString(" m WHERE m.project_id = zitadel_nextgen.users.project_id AND m.user_id = zitadel_nextgen.users.id AND m.team_id = ")
	c.WriteArg(*teamID)
	c.WriteString(" AND m.status = ")
	c.WriteArg(domain.MembershipStatusActive.String())
	c.WriteString(")")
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
		tag, err := tx.Exec(ctx, deactivateUserStmt, domain.UserStatusDeactivated.String(), projectID, userID)
		if err != nil {
			return wrapError(err)
		}
		if tag.RowsAffected() == 0 {
			return wrapError(pgx.ErrNoRows)
		}
		if _, err = tx.Exec(ctx, deactivateUserMembershipsStmt, domain.MembershipStatusRemoved.String(), projectID, userID); err != nil {
			return wrapError(err)
		}
		edges := newAuthzMembershipEdgeStatements(tx)
		return authz.UserDeactivated(ctx, &edges, projectID, userID)
	})
}

// DeleteUserByID implements [service.UserStatements].
func (us userStatements) DeleteUserByID(ctx context.Context, projectID, userID string) error {
	return withTransaction(ctx, us.client, func(ctx context.Context, tx queryExecutor) error {
		// Memberships before edges: this delete waits for a transaction that
		// holds a membership row, and the edge delete that follows then sees
		// the edge that transaction committed.
		if _, err := tx.Exec(ctx, deleteUserMembershipsStmt, projectID, userID); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		edges := newAuthzMembershipEdgeStatements(tx)
		if err := authz.UserDeleted(ctx, &rsi, &edges, projectID, userID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, deleteUserStmt, projectID, userID)
		if err != nil {
			return wrapError(err)
		}
		if tag.RowsAffected() == 0 {
			return wrapError(pgx.ErrNoRows)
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
	var locked string
	return wrapError(us.client.QueryRow(ctx, lockUserForDeleteStmt, projectID, userID).Scan(&locked))
}

// LockUserSignInMethods implements [service.UserStatements]. It takes the lock
// a password change takes, so two changes to how one user signs in do not run
// side by side.
func (us userStatements) LockUserSignInMethods(ctx context.Context, projectID, userID string) error {
	_, err := us.client.Exec(ctx, lockUserForPasswordStmt, projectID, userID)
	return wrapError(err)
}

// LockUserForTeamCreate implements [service.UserStatements].
func (us userStatements) LockUserForTeamCreate(ctx context.Context, projectID, userID string) error {
	var locked string
	return wrapError(us.client.QueryRow(ctx, lockUserForTeamCreateStmt, projectID, userID).Scan(&locked))
}

// LockUserAccess implements [service.UserStatements]. The caller holds the
// user row through LockUserForDelete.
func (us userStatements) LockUserAccess(ctx context.Context, projectID, userID string) (*domain.UserAccess, error) {
	access := &domain.UserAccess{}
	rows, err := us.client.Query(ctx, lockUserSessionsStmt, projectID, userID)
	if err != nil {
		return nil, wrapError(err)
	}
	if access.SessionIDs, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, wrapError(err)
	}
	rows, err = us.client.Query(ctx, lockUserTeamsStmt, projectID, userID)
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
	rows, err := us.client.Query(ctx, userExistsStmt, projectID, userID)
	if err != nil {
		return false, wrapError(err)
	}
	exists, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
	if err != nil {
		return false, wrapError(err)
	}
	return exists, nil
}

func (us userStatements) UserActive(ctx context.Context, projectID, userID string) (bool, error) {
	rows, err := us.client.Query(ctx, userActiveStmt, projectID, userID)
	if err != nil {
		return false, wrapError(err)
	}
	active, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
	if err != nil {
		return false, wrapError(err)
	}
	return active, nil
}

func (us userStatements) ListUserLoginGroups(ctx context.Context, projectID string, identifiers map[string]string) ([]domain.UserLoginGroup, error) {
	objectTypes := make([]string, 0, len(identifiers))
	for objectType := range identifiers {
		objectTypes = append(objectTypes, objectType)
	}
	slices.Sort(objectTypes)
	attributes := make([]string, len(objectTypes))
	for i, objectType := range objectTypes {
		attributes[i] = identifiers[objectType]
	}
	rows, err := us.client.Query(ctx, userLoginGroupsStmt, projectID, objectTypes, attributes)
	if err != nil {
		return nil, wrapError(err)
	}
	groups, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.UserLoginGroup, error) {
		var group domain.UserLoginGroup
		var connections string
		if err := row.Scan(&group.ObjectType, &group.HasPassword, &group.HasPasskey, &connections, &group.MissingIdentifier, &group.Count); err != nil {
			return group, err
		}
		if err := json.Unmarshal([]byte(connections), &group.SSOConnections); err != nil {
			return group, fmt.Errorf("read the connections of a login group: %w", err)
		}
		if len(group.SSOConnections) == 0 {
			group.SSOConnections = nil
		}
		return group, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return groups, nil
}

func (us userStatements) hydrateUsers(ctx context.Context, users []*domain.User, opts service.UserQueryOptions) error {
	if len(users) == 0 {
		return nil
	}

	attrKeys := opts.AttributeKeys
	if attrKeys == nil {
		attrKeys = []string{}
	}

	// Grouped once and reused: GroupByProject clears Attributes, so a second
	// pass would wipe the ones this call just hydrated.
	groups := v2user.GroupByProject(users)
	defer v2user.FillRepeats(groups)

	if !opts.SkipAttributes {
		for _, group := range groups {
			rows, err := us.client.Query(ctx, userAttributesByIDsQuery, group.ProjectID, group.IDs, attrKeys)
			if err != nil {
				return wrapError(err)
			}
			_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
				var userID string
				var key domain.AttributeKey
				var value []byte
				if err := row.Scan(&userID, &key, &value); err != nil {
					return struct{}{}, err
				}
				user, ok := group.ByID[userID]
				if !ok {
					return struct{}{}, nil
				}
				var val any
				if err := json.Unmarshal(value, &val); err != nil {
					return struct{}{}, fmt.Errorf("decode attribute value for %q: %w", key, err)
				}
				user.Attributes = append(user.Attributes, domain.Attribute{Key: key, Value: val})
				return struct{}{}, nil
			})
			if err != nil {
				return wrapError(err)
			}
		}
	}

	if opts.IncludeTeams {
		if err := us.hydrateUserTeams(ctx, groups, opts); err != nil {
			return err
		}
	}
	if opts.IncludeLifecycleOwnerTeam {
		return us.hydrateUserOwnerTeams(ctx, groups)
	}
	return nil
}

// hydrateUserTeams loads the team memberships of an already-read page of users
// (ADR 059): one batched query per project group, keyed on the ids the page already
// returned. Joining memberships into the user query instead would multiply rows
// — LIMIT would count memberships rather than users, and the keyset cursor is
// marshalled from the last row's sort values, so fan-out corrupts it.
func (us userStatements) hydrateUserTeams(ctx context.Context, groups []v2user.ProjectGroup, opts service.UserQueryOptions) error {
	limit := opts.TeamsLimit
	if limit <= 0 {
		limit = service.DefaultUserTeamsLimit
	}

	for _, group := range groups {
		collector := v2user.NewTeamCollector(group, limit)
		rows, err := us.client.Query(ctx, userTeamsByIDsQuery, group.ProjectID, group.IDs, v2user.MembershipStatusStrings())
		if err != nil {
			return wrapError(err)
		}
		_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
			var (
				userID string
				team   domain.UserTeam
				status string
			)
			if err := row.Scan(&userID, &team.TeamID, &team.TeamName, &status, &team.CreatedAt, &team.UpdatedAt, &team.Personal); err != nil {
				return struct{}{}, err
			}
			team.ProjectID = group.ProjectID
			team.UserID = userID
			team.Status = domain.MembershipStatus(status)
			collector.Add(userID, team)
			return struct{}{}, nil
		})
		if err != nil {
			return wrapError(err)
		}
	}
	return nil
}

// hydrateUserOwnerTeams loads the lifecycle owner teams of an already-read page
// of users (ADR 059), keyed on the distinct owner ids the page returned. A
// group of self-owned users runs no query at all.
func (us userStatements) hydrateUserOwnerTeams(ctx context.Context, groups []v2user.ProjectGroup) error {
	for _, group := range groups {
		collector := v2user.NewOwnerTeamCollector(group)
		teamIDs := collector.TeamIDs()
		if len(teamIDs) == 0 {
			continue
		}

		rows, err := us.client.Query(ctx, ownerTeamsByIDsQuery, group.ProjectID, teamIDs)
		if err != nil {
			return wrapError(err)
		}
		_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
			var (
				team   domain.Team
				status string
			)
			if err := row.Scan(&team.ID, &team.Name, &status, &team.CreatedAt, &team.UpdatedAt); err != nil {
				return struct{}{}, err
			}
			team.ProjectID = group.ProjectID
			team.Status = domain.TeamStatus(status)
			collector.Add(team)
			return struct{}{}, nil
		})
		if err != nil {
			return wrapError(err)
		}
	}
	return nil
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

func writeUserPageHydration(compiler *statementCompiler, opts service.UserQueryOptions) {
	compiler.WriteString(userPageClose)
	switch {
	case opts.SkipAttributes:
		compiler.WriteString("'[]'::json")
	case len(opts.AttributeKeys) == 0:
		compiler.WriteString(userPageAllAttrsExpr)
	default:
		compiler.WriteString(userPageKeyedAttrsOpen)
		compiler.WriteArg(opts.AttributeKeys)
		compiler.WriteString(userPageKeyedAttrsClose)
	}
	if opts.IncludeTeams {
		limit := opts.TeamsLimit
		if limit <= 0 {
			limit = service.DefaultUserTeamsLimit
		}
		compiler.WriteString(userPageTeamsOpen)
		compiler.WriteArg(v2user.MembershipStatusStrings())
		compiler.WriteString(userPageTeamsMid)
		compiler.WriteArg(limit + 1)
		compiler.WriteString(userPageTeamsEnd)
	}
	if opts.IncludeLifecycleOwnerTeam {
		compiler.WriteString(userPageOwnerCols)
	}
	compiler.WriteString(userPageFrom)
	if opts.IncludeLifecycleOwnerTeam {
		compiler.WriteString(userPageOwnerJoin)
	}
	compiler.WriteString(userPageOrder)
}

type embeddedUserTeam struct {
	TeamID    string    `json:"team_id"`
	TeamName  string    `json:"team_name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Personal  bool      `json:"personal"`
}

func makeHydratedUserScanner(opts service.UserQueryOptions) func(pgx.CollectableRow) (*domain.User, error) {
	teamsLimit := opts.TeamsLimit
	if teamsLimit <= 0 {
		teamsLimit = service.DefaultUserTeamsLimit
	}
	return func(row pgx.CollectableRow) (*domain.User, error) {
		u := new(domain.User)
		var (
			rawAttrs                        []byte
			rawTeams                        []byte
			ownerID, ownerName, ownerStatus *string
			ownerCreatedAt, ownerUpdatedAt  *time.Time
		)
		more := make([]any, 0, 7)
		more = append(more, &rawAttrs)
		if opts.IncludeTeams {
			more = append(more, &rawTeams)
		}
		if opts.IncludeLifecycleOwnerTeam {
			more = append(more, &ownerID, &ownerName, &ownerStatus, &ownerCreatedAt, &ownerUpdatedAt)
		}
		if err := scanUserColumns(row, u, more...); err != nil {
			return nil, err
		}
		if !opts.SkipAttributes {
			attrs, err := v2user.DecodeAttributes(rawAttrs)
			if err != nil {
				return nil, err
			}
			u.Attributes = attrs
		}
		if opts.IncludeTeams {
			var decoded []embeddedUserTeam
			if len(rawTeams) > 0 {
				if err := json.Unmarshal(rawTeams, &decoded); err != nil {
					return nil, fmt.Errorf("decode user teams: %w", err)
				}
			}
			if len(decoded) > teamsLimit {
				u.TeamsTruncated = true
				decoded = decoded[:teamsLimit]
			}
			u.Teams = make([]domain.UserTeam, len(decoded))
			for i, t := range decoded {
				u.Teams[i] = domain.UserTeam{
					ProjectID: u.ProjectID,
					UserID:    u.ID,
					TeamID:    t.TeamID,
					TeamName:  t.TeamName,
					Status:    domain.MembershipStatus(t.Status),
					CreatedAt: t.CreatedAt,
					UpdatedAt: t.UpdatedAt,
					Personal:  t.Personal,
				}
			}
		}
		if opts.IncludeLifecycleOwnerTeam {
			u.LifecycleOwnerTeamLoaded = true
			if ownerID != nil {
				u.LifecycleOwnerTeam = &domain.Team{
					ProjectID: u.ProjectID,
					ID:        *ownerID,
					Name:      *ownerName,
					Status:    domain.TeamStatus(*ownerStatus),
					CreatedAt: *ownerCreatedAt,
					UpdatedAt: *ownerUpdatedAt,
				}
			}
		}
		return u, nil
	}
}

func scanUserHeader(row pgx.CollectableRow) (*domain.User, error) {
	u := new(domain.User)
	return u, scanUserColumns(row, u)
}

// scanUserSearchHeader scans a search read's row: the user header, then the
// text the user matched on.
func scanUserSearchHeader(row pgx.CollectableRow) (*domain.User, error) {
	u := new(domain.User)
	return u, scanUserColumns(row, u, &u.MatchedText)
}

// scanUserColumns scans the user header columns into u, then the columns a
// read selects after them into more.
func scanUserColumns(row pgx.CollectableRow, u *domain.User, more ...any) error {
	var (
		lifecycleOwnerTeamID *string
		status               string
	)
	if err := row.Scan(append([]any{
		&u.ProjectID,
		&u.SchemaURL,
		&u.ID,
		&lifecycleOwnerTeamID,
		&status,
		&u.Metadata.CreatedAt,
		&u.Metadata.UpdatedAt,
	}, more...)...); err != nil {
		return err
	}
	u.Metadata.Status = domain.UserStatus(status)
	u.LifecycleOwnerTeamID = lifecycleOwnerTeamID
	return nil
}

func uniquenessScopeLiteral(scope domain.AttributeUniqueness) string {
	switch scope {
	case domain.AttributeUniquenessUnspecified:
		return "unspecified"
	case domain.AttributeUniquenessTeam:
		return "team"
	case domain.AttributeUniquenessProject:
		return "project"
	default:
		return "unspecified"
	}
}

var _ service.UserStatements = (*userStatements)(nil)
