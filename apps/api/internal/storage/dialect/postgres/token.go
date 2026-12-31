package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const createTokenStmt = `INSERT INTO zitadel_nextgen.tokens (
	project_id, token_id, user_id, token_type,
	session_id, oidc_session_id, saml_session_id,
	scope, expires_at, created_at, name, secret_hash, client_id
) VALUES (
	$1, $2, $3, $4::zitadel_nextgen.token_types,
	$5, $6, $7,
	$8, $9, now(), $10, $11, $12
) RETURNING created_at`

const deleteByIDTokenStmt = `DELETE FROM zitadel_nextgen.tokens WHERE project_id = $1 AND token_id = $2`

const deleteBySessionIDTokenStmt = `DELETE FROM zitadel_nextgen.tokens WHERE project_id = $1 AND session_id = $2`

const deleteUnexpiredByUserIDAndTypeTokenStmt = `DELETE FROM zitadel_nextgen.tokens
	WHERE project_id = $1 AND user_id = $2 AND token_type = $3::zitadel_nextgen.token_types
	AND (expires_at IS NULL OR expires_at > $4)`

// deleteTokensExpiredBeforeStmt names its rows by ctid, as
// deleteRefreshGrantsExpiredBeforeStmt does.
const deleteTokensExpiredBeforeStmt = `DELETE FROM zitadel_nextgen.tokens WHERE ctid = ANY(ARRAY(` +
	`SELECT ctid FROM zitadel_nextgen.tokens WHERE expires_at < $1 ORDER BY expires_at LIMIT $2))`

const tokenQuery = `SELECT project_id, token_id, user_id, token_type,
	session_id, oidc_session_id, saml_session_id,
	scope, expires_at, created_at, name, secret_hash, client_id
FROM zitadel_nextgen.tokens`

const getTokenForVerificationStmt = `SELECT t.project_id, t.token_id, t.user_id, t.token_type,
	t.session_id, t.oidc_session_id, t.saml_session_id,
	t.scope, t.expires_at, t.created_at, t.name, t.secret_hash, t.client_id,
	COALESCE(u.status = 'active', FALSE)
FROM zitadel_nextgen.tokens t
LEFT JOIN zitadel_nextgen.users u
	ON u.project_id = t.project_id AND u.id = t.user_id
WHERE t.project_id = $1 AND t.token_id = $2`

const getTokenWithSessionStmt = `SELECT t.project_id, t.token_id, t.user_id, t.token_type,
	t.session_id, t.oidc_session_id, t.saml_session_id,
	t.scope, t.expires_at, t.created_at, t.name, t.secret_hash, t.client_id,
	s.id, s.token_id, s.expires_at,
	COALESCE(u.status = 'active', FALSE)
FROM zitadel_nextgen.tokens t
LEFT JOIN zitadel_nextgen.sessions s
	ON s.project_id = t.project_id AND s.id = t.session_id
LEFT JOIN zitadel_nextgen.users u
	ON u.project_id = t.project_id AND u.id = t.user_id
WHERE t.project_id = $1 AND t.token_id = $2
	AND EXISTS (SELECT 1 FROM zitadel_nextgen.projects p WHERE p.id = t.project_id AND p.deleted_at IS NULL)`

// tokenProjectNotDeleted refuses a deleted project's tokens, which stay until
// its purge.
const tokenProjectNotDeleted = `EXISTS (SELECT 1 FROM zitadel_nextgen.projects p WHERE p.id = tokens.project_id AND p.deleted_at IS NULL)`

type tokenStatements struct{ statement }

func newTokenStatements(client queryExecutor) tokenStatements {
	return tokenStatements{
		client: client,
	}
}

// CreateToken implements [service.TokenStatements].
//
// TokenID uses ensureManagedID (keep-if-set) so Spanner-style abort retries of
// an outer Transaction that share the same *Token remain idempotent on id mint.
func (ts tokenStatements) CreateToken(ctx context.Context, token *domain.Token) error {
	if err := token.ValidatePersisted(); err != nil {
		return err
	}
	if err := ensureManagedID(&token.TokenID, domain.TokenPrefix); err != nil {
		return err
	}

	scope := token.Scope
	if scope == nil {
		scope = []string{}
	}

	err := ts.client.QueryRow(ctx, createTokenStmt,
		token.ProjectID,
		token.TokenID,
		tokenUserIDArg(token.UserID, token.Type),
		token.Type.String(),
		tokenSessionIDArg(token.SessionID),
		tokenSessionIDArg(token.OIDCSessionID),
		tokenSessionIDArg(token.SAMLSessionID),
		scope,
		token.ExpiresAt,
		tokenOptionalString(&token.Name),
		tokenOptionalHash(token.SecretHash),
		tokenOptionalString(&token.ClientID),
	).Scan(&token.CreatedAt)
	if err != nil {
		return wrapError(err)
	}
	return nil
}

// DeleteTokenByID implements [service.TokenStatements].
func (ts tokenStatements) DeleteTokenByID(ctx context.Context, projectID, tokenID string) (bool, error) {
	tag, err := ts.client.Exec(ctx, deleteByIDTokenStmt, projectID, tokenID)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// DeleteTokensBySessionID implements [service.TokenStatements].
func (ts tokenStatements) DeleteTokensBySessionID(ctx context.Context, projectID, sessionID string) error {
	_, err := ts.client.Exec(ctx, deleteBySessionIDTokenStmt, projectID, sessionID)
	return wrapError(err)
}

// DeletePersonalAccessTokensByUserID implements [service.TokenStatements].
func (ts tokenStatements) DeletePersonalAccessTokensByUserID(ctx context.Context, projectID, userID string, now time.Time) (int64, error) {
	tag, err := ts.client.Exec(ctx, deleteUnexpiredByUserIDAndTypeTokenStmt,
		projectID, userID, domain.TokenTypePersonalAccessToken.String(), now)
	if err != nil {
		return 0, wrapError(err)
	}
	return tag.RowsAffected(), nil
}

// DeleteTokensExpiredBefore implements [service.TokenStatements].
func (ts tokenStatements) DeleteTokensExpiredBefore(ctx context.Context, before time.Time, limit uint32) (int64, error) {
	tag, err := ts.client.Exec(ctx, deleteTokensExpiredBeforeStmt, before, limit)
	return tag.RowsAffected(), wrapError(err)
}

// GetTokenByID implements [service.TokenStatements].
func (ts tokenStatements) GetTokenByID(ctx context.Context, projectID, tokenID string) (*domain.Token, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, tokenQuery, &database.ListOptions[domain.TokenField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TokenFieldProjectID), projectID),
			database.Equal(database.Col(domain.TokenFieldTokenID), tokenID),
		),
	}, tokenSchema, tokenProjectNotDeleted); err != nil {
		return nil, err
	}

	rows, err := ts.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	token, err := pgx.CollectExactlyOneRow(rows, ts.scanToken)
	if err != nil {
		return nil, wrapError(err)
	}
	return token, nil
}

// ListTokens implements [service.TokenStatements].
func (ts tokenStatements) ListTokens(ctx context.Context, filter *database.ListOptions[domain.TokenField]) (*database.ListResult[*domain.Token], error) {
	tokens, nextCursor, err := pagination.Page(filter.Pagination, tokenSchema, func(limit uint32) ([]*domain.Token, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileRead(&compiler, tokenQuery, filter, tokenSchema); err != nil {
			return nil, err
		}

		rows, err := ts.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}

		tokens, err := pgx.CollectRows(rows, ts.scanToken)
		if err != nil {
			return nil, wrapError(err)
		}

		return tokens, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Token]{
		Items:      tokens,
		NextCursor: nextCursor,
	}, nil
}

// GetTokenForVerification implements [service.TokenStatements].
func (ts tokenStatements) GetTokenForVerification(ctx context.Context, projectID, tokenID string) (*domain.Token, bool, error) {
	rows, err := ts.client.Query(ctx, getTokenForVerificationStmt, projectID, tokenID)
	if err != nil {
		return nil, false, wrapError(err)
	}
	type result struct {
		token       *domain.Token
		ownerActive bool
	}
	got, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (result, error) {
		var ownerActive bool
		token, err := ts.scanTokenWith(row, &ownerActive)
		return result{token: token, ownerActive: ownerActive}, err
	})
	if err != nil {
		return nil, false, wrapError(err)
	}
	return got.token, got.ownerActive, nil
}

// GetTokenWithSession implements [service.TokenStatements].
func (ts tokenStatements) GetTokenWithSession(ctx context.Context, projectID, tokenID string) (*domain.Token, service.SessionTokenStatus, error) {
	rows, err := ts.client.Query(ctx, getTokenWithSessionStmt, projectID, tokenID)
	if err != nil {
		return nil, service.SessionTokenStatus{}, wrapError(err)
	}
	type result struct {
		token  *domain.Token
		status service.SessionTokenStatus
	}
	got, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (result, error) {
		var (
			sessionID        *string
			sessionTokenID   *string
			sessionExpiresAt *time.Time
			userActive       bool
		)
		token, err := ts.scanTokenWith(row, &sessionID, &sessionTokenID, &sessionExpiresAt, &userActive)
		if err != nil {
			return result{}, err
		}
		var status service.SessionTokenStatus
		if sessionID != nil {
			status.Exists = true
			if sessionTokenID != nil {
				status.CurrentTokenID = *sessionTokenID
			}
			if sessionExpiresAt != nil {
				status.ExpiresAt = *sessionExpiresAt
			}
			status.UserActive = userActive
		}
		return result{token: token, status: status}, nil
	})
	if err != nil {
		return nil, service.SessionTokenStatus{}, wrapError(err)
	}
	return got.token, got.status, nil
}

func (ts tokenStatements) scanToken(row pgx.CollectableRow) (*domain.Token, error) {
	return ts.scanTokenWith(row)
}

func (ts tokenStatements) scanTokenWith(row pgx.CollectableRow, extra ...any) (*domain.Token, error) {
	token := new(domain.Token)
	var (
		userID                           *string
		sessionID, oidcSessionID, samlID *string
		scope                            []string
		expiresAt                        *time.Time
		name, clientID                   *string
	)
	if err := row.Scan(append([]any{
		&token.ProjectID,
		&token.TokenID,
		&userID,
		&token.Type,
		&sessionID,
		&oidcSessionID,
		&samlID,
		&scope,
		&expiresAt,
		&token.CreatedAt,
		&name,
		&token.SecretHash,
		&clientID,
	}, extra...)...); err != nil {
		return nil, err
	}
	if userID != nil {
		token.UserID = *userID
	}
	token.SessionID = sessionID
	token.OIDCSessionID = oidcSessionID
	token.SAMLSessionID = samlID
	if scope == nil {
		token.Scope = []string{}
	} else {
		token.Scope = scope
	}
	token.ExpiresAt = expiresAt
	if name != nil {
		token.Name = *name
	}
	if clientID != nil {
		token.ClientID = *clientID
	}
	return token, nil
}

// tokenUserIDArg keeps an absent user NULL rather than "": the column carries a
// foreign key to users, and project credentials authenticate software, not a
// user, so they have none at all.
func tokenUserIDArg(userID string, _ domain.TokenType) any {
	if userID == "" {
		return nil
	}
	return userID
}

func tokenSessionIDArg(sessionID *string) any {
	if sessionID == nil || *sessionID == "" {
		return nil
	}
	return *sessionID
}

// tokenOptionalHash binds hash, or NULL when there is none, as
// tokenOptionalString does for a string.
func tokenOptionalHash(hash domain.Hashed) any {
	if hash.IsZero() {
		return nil
	}
	return hash
}

func tokenOptionalString(id *string) any {
	if id == nil || *id == "" {
		return nil
	}
	return *id
}

func coerceTokenType(v any) (any, error) {
	switch t := v.(type) {
	case domain.TokenType:
		return t.String(), nil
	case string:
		parsed, err := domain.TokenTypeString(t)
		if err != nil {
			return nil, err
		}
		return parsed.String(), nil
	default:
		return nil, database.ErrCoerceExpectedType("token type", v)
	}
}

var _ service.TokenStatements = (*tokenStatements)(nil)

var tokenSchema = database.NewSchema(map[domain.TokenField]database.FieldBinding[domain.Token]{
	domain.TokenFieldProjectID: {
		SQLName:  "project_id",
		Accessor: func(t *domain.Token) any { return t.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.TokenFieldTokenID: {
		SQLName:  "token_id",
		Accessor: func(t *domain.Token) any { return t.TokenID },
		Coerce:   database.CoerceString,
	},
	domain.TokenFieldUserID: {
		SQLName: "user_id",
		// user_id is NULL for anonymous session tokens; "" is never stored.
		Accessor: func(t *domain.Token) any {
			if t.UserID == "" {
				return nil
			}
			return t.UserID
		},
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.TokenFieldType: {
		SQLName:  "token_type",
		Accessor: func(t *domain.Token) any { return t.Type.String() },
		Coerce:   coerceTokenType,
	},
	domain.TokenFieldSessionID: {
		SQLName:  "session_id",
		Accessor: func(t *domain.Token) any { return tokenOptionalString(t.SessionID) },
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.TokenFieldOIDCSessionID: {
		SQLName:  "oidc_session_id",
		Accessor: func(t *domain.Token) any { return tokenOptionalString(t.OIDCSessionID) },
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.TokenFieldSAMLSessionID: {
		SQLName:  "saml_session_id",
		Accessor: func(t *domain.Token) any { return tokenOptionalString(t.SAMLSessionID) },
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.TokenFieldScope: {
		SQLName:  "scope",
		Accessor: func(t *domain.Token) any { return t.Scope },
		Coerce:   database.CoerceSliceAsAny(database.CoerceStringValue),
	},
	domain.TokenFieldExpiresAt: {
		SQLName:  "expires_at",
		Accessor: func(t *domain.Token) any { return database.NullableValue(t.ExpiresAt) },
		Coerce:   database.CoerceTime,
		Nullable: true,
	},
	domain.TokenFieldName: {
		SQLName: "name",
		// name is NULL for every token but a personal access token.
		Accessor: func(t *domain.Token) any {
			if t.Name == "" {
				return nil
			}
			return t.Name
		},
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.TokenFieldSecretHash: {
		SQLName: "secret_hash",
		// No accessor: a cursor is JSON a client holds, and a hash never goes
		// into it, so the column cannot back an order (EnsureOrderable).
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.TokenFieldClientID: {
		SQLName: "client_id",
		Accessor: func(t *domain.Token) any {
			if t.ClientID == "" {
				return nil
			}
			return t.ClientID
		},
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.TokenFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(t *domain.Token) any { return t.CreatedAt },
		Coerce:   database.CoerceTime,
	},
})
