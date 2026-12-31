package postgres

import (
	"context"

	"github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	createEncryptionKeyStmt = `
	INSERT INTO zitadel_nextgen.encryption_keys (id, project_id, key, algorithm, state, activated_at, retired_at, purpose)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	RETURNING id, created_at
`
	encryptionKeyQuery = `
	SELECT id, project_id, key, algorithm, state, created_at, activated_at, retired_at, purpose
	FROM zitadel_nextgen.encryption_keys
`
	encryptionKeyWithKEKsStmt = `
	WITH target AS (
		SELECT id, project_id, key, algorithm, state, created_at, activated_at, retired_at, purpose
		FROM zitadel_nextgen.encryption_keys
		WHERE id = $1 AND algorithm = $2
	)
	SELECT id, project_id, key, algorithm, state, created_at, activated_at, retired_at, purpose, TRUE AS is_target
	FROM target
	UNION ALL
	SELECT k.id, k.project_id, k.key, k.algorithm, k.state, k.created_at, k.activated_at, k.retired_at, k.purpose, FALSE AS is_target
	FROM zitadel_nextgen.encryption_keys k
	JOIN target t ON k.project_id = t.project_id
	WHERE k.purpose = 'kek' AND k.id <> t.id
`
	projectEncryptionKeyWithKEKsStmt = `
	WITH target AS (
		SELECT id, project_id, key, algorithm, state, created_at, activated_at, retired_at, purpose
		FROM zitadel_nextgen.encryption_keys
		WHERE project_id = $1 AND state = 'active' AND purpose = $2
	)
	SELECT id, project_id, key, algorithm, state, created_at, activated_at, retired_at, purpose, TRUE AS is_target
	FROM target
	UNION ALL
	SELECT k.id, k.project_id, k.key, k.algorithm, k.state, k.created_at, k.activated_at, k.retired_at, k.purpose, FALSE AS is_target
	FROM zitadel_nextgen.encryption_keys k
	JOIN target t ON k.project_id = t.project_id
	WHERE k.purpose = 'kek' AND k.id <> t.id
`
	updateEncryptionKeyStmt = `UPDATE zitadel_nextgen.encryption_keys SET key = $2 WHERE id = $1`

	createSigningKeyStmt = `
	INSERT INTO zitadel_nextgen.signing_keys (id, project_id, key, algorithm, state, activated_at, retired_at, purpose)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	RETURNING id, created_at
`
	signingKeyQuery = `
	SELECT id, project_id, key, algorithm, state, created_at, activated_at, retired_at, purpose
	FROM zitadel_nextgen.signing_keys
`
)

type cryptoKeyStatements struct{ statement }

func newCryptoKeyStatements(client queryExecutor) cryptoKeyStatements {
	return cryptoKeyStatements{
		statement{
			client: client,
		},
	}
}

func (s cryptoKeyStatements) CreateEncryptionKey(ctx context.Context, key *domain.EncryptionKey) error {
	if err := ensureManagedID(&key.ID, domain.PrefixEncryptionKey); err != nil {
		return err
	}
	return s.client.QueryRow(ctx, createEncryptionKeyStmt,
		key.ID, key.ProjectID, key.Key, key.Algorithm, key.State, key.ActivatedAt, key.RetiredAt, key.Purpose,
	).Scan(&key.ID, &key.CreatedAt)
}

func (s cryptoKeyStatements) GetEncryptionKey(ctx context.Context, filter database.Filter[domain.EncryptionKeyField]) (*domain.EncryptionKey, error) {
	var compiler statementCompiler
	err := compileRead(
		&compiler,
		encryptionKeyQuery,
		&database.ListOptions[domain.EncryptionKeyField]{Filter: filter},
		encryptionKeySchema,
	)
	if err != nil {
		return nil, err
	}

	rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	key, err := pgx.CollectExactlyOneRow(rows, s.scanEncryptionKey)
	if err != nil {
		return nil, wrapError(err)
	}
	return key, nil
}

func (s cryptoKeyStatements) GetEncryptionKeyWithKEKs(ctx context.Context, keyID string, algorithm jose.ContentEncryption) (*domain.EncryptionKey, []*domain.EncryptionKey, error) {
	return s.collectEncryptionKeyWithKEKs(ctx, encryptionKeyWithKEKsStmt, keyID, algorithm)
}

func (s cryptoKeyStatements) GetProjectEncryptionKeyWithKEKs(ctx context.Context, projectID string, purpose domain.EncryptionKeyPurpose) (*domain.EncryptionKey, []*domain.EncryptionKey, error) {
	return s.collectEncryptionKeyWithKEKs(ctx, projectEncryptionKeyWithKEKsStmt, projectID, purpose)
}

func (s cryptoKeyStatements) collectEncryptionKeyWithKEKs(ctx context.Context, query string, args ...any) (*domain.EncryptionKey, []*domain.EncryptionKey, error) {
	rows, err := s.client.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, wrapError(errreport.WithOrigin(err, 1))
	}
	defer rows.Close()

	var (
		target *domain.EncryptionKey
		keks   []*domain.EncryptionKey
	)
	for rows.Next() {
		key := new(domain.EncryptionKey)
		var isTarget bool
		if err := rows.Scan(&key.ID, &key.ProjectID, &key.Key, &key.Algorithm, &key.State, &key.CreatedAt, &key.ActivatedAt, &key.RetiredAt, &key.Purpose, &isTarget); err != nil {
			return nil, nil, wrapError(errreport.WithOrigin(err, 1))
		}
		if isTarget {
			if target != nil {
				return nil, nil, wrapError(errreport.WithOrigin(pgx.ErrTooManyRows, 1))
			}
			target = key
		} else {
			keks = append(keks, key)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, wrapError(errreport.WithOrigin(err, 1))
	}
	if target == nil {
		return nil, nil, wrapError(errreport.WithOrigin(pgx.ErrNoRows, 1))
	}
	return target, keks, nil
}

func (s cryptoKeyStatements) CreateSigningKey(ctx context.Context, key *domain.SigningKey) error {
	if err := ensureManagedID(&key.ID, domain.PrefixSigningKey); err != nil {
		return err
	}
	return s.client.QueryRow(ctx, createSigningKeyStmt,
		key.ID, key.ProjectID, key.Key, key.Algorithm, key.State, key.ActivatedAt, key.RetiredAt, key.Purpose,
	).Scan(&key.ID, &key.CreatedAt)
}

func (s cryptoKeyStatements) GetSigningKey(ctx context.Context, filter database.Filter[domain.SigningKeyField]) (*domain.SigningKey, error) {
	var compiler statementCompiler
	err := compileRead(
		&compiler,
		signingKeyQuery,
		&database.ListOptions[domain.SigningKeyField]{Filter: filter},
		signingKeySchema,
	)
	if err != nil {
		return nil, err
	}

	rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	key, err := pgx.CollectExactlyOneRow(rows, s.scanSigningKey)
	if err != nil {
		return nil, wrapError(err)
	}
	return key, nil
}

// ListSigningKeys implements [service.CryptoKeyStatements].
func (s cryptoKeyStatements) ListSigningKeys(ctx context.Context, filter database.Filter[domain.SigningKeyField]) ([]*domain.SigningKey, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, signingKeyQuery, &database.ListOptions[domain.SigningKeyField]{Filter: filter}, signingKeySchema); err != nil {
		return nil, err
	}
	rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	keys, err := pgx.CollectRows(rows, s.scanSigningKey)
	if err != nil {
		return nil, wrapError(err)
	}
	return keys, nil
}

func (s cryptoKeyStatements) ListEncryptionKeys(ctx context.Context, opts *database.ListOptions[domain.EncryptionKeyField]) (*database.ListResult[*domain.EncryptionKey], error) {
	if opts == nil {
		opts = &database.ListOptions[domain.EncryptionKeyField]{}
	}
	keys, nextCursor, err := pagination.Page(opts.Pagination, encryptionKeySchema, func(limit uint32) ([]*domain.EncryptionKey, error) {
		opts := opts.WithLimit(limit)

		var compiler statementCompiler
		if err := compileRead(&compiler, encryptionKeyQuery, opts, encryptionKeySchema); err != nil {
			return nil, err
		}

		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}

		keys, err := pgx.CollectRows(rows, s.scanEncryptionKey)
		if err != nil {
			return nil, wrapError(err)
		}

		return keys, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.EncryptionKey]{
		Items:      keys,
		NextCursor: nextCursor,
	}, nil
}

func (s cryptoKeyStatements) UpdateKey(ctx context.Context, id string, key string) error {
	if _, err := s.client.Exec(ctx, updateEncryptionKeyStmt, id, key); err != nil {
		return wrapError(err)
	}
	return nil
}

func (s cryptoKeyStatements) scanEncryptionKey(row pgx.CollectableRow) (*domain.EncryptionKey, error) {
	key := new(domain.EncryptionKey)
	err := row.Scan(&key.ID, &key.ProjectID, &key.Key, &key.Algorithm, &key.State, &key.CreatedAt, &key.ActivatedAt, &key.RetiredAt, &key.Purpose)
	if err != nil {
		return nil, err
	}
	return key, nil
}

func (s cryptoKeyStatements) scanSigningKey(row pgx.CollectableRow) (*domain.SigningKey, error) {
	key := new(domain.SigningKey)
	err := row.Scan(&key.ID, &key.ProjectID, &key.Key, &key.Algorithm, &key.State, &key.CreatedAt, &key.ActivatedAt, &key.RetiredAt, &key.Purpose)
	if err != nil {
		return nil, err
	}
	return key, nil
}

var _ service.CryptoKeyStatements = (*cryptoKeyStatements)(nil)

var encryptionKeySchema = database.NewSchema(map[domain.EncryptionKeyField]database.FieldBinding[domain.EncryptionKey]{
	domain.EncryptionKeyFieldID: {
		SQLName:  "id",
		Accessor: func(k *domain.EncryptionKey) any { return k.ID },
		Coerce:   database.CoerceString,
	},
	domain.EncryptionKeyFieldProjectID: {
		SQLName:  "project_id",
		Accessor: func(k *domain.EncryptionKey) any { return k.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.EncryptionKeyFieldKey: {
		SQLName:  "key",
		Accessor: func(k *domain.EncryptionKey) any { return k.Key },
		Coerce:   database.CoerceString,
	},
	domain.EncryptionKeyFieldAlgorithm: {
		SQLName:  "algorithm",
		Accessor: func(k *domain.EncryptionKey) any { return k.Algorithm },
		Coerce:   database.CoerceString,
	},
	domain.EncryptionKeyFieldState: {
		SQLName:  "state",
		Accessor: func(k *domain.EncryptionKey) any { return k.State },
		Coerce:   database.CoerceString,
	},
	domain.EncryptionKeyFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(k *domain.EncryptionKey) any { return k.CreatedAt },
		Coerce:   database.CoerceTime,
	},
	domain.EncryptionKeyFieldActivatedAt: {
		SQLName:  "activated_at",
		Accessor: func(k *domain.EncryptionKey) any { return database.NullableValue(k.ActivatedAt) },
		Coerce:   database.CoerceTime,
		Nullable: true,
	},
	domain.EncryptionKeyFieldRetiredAt: {
		SQLName:  "retired_at",
		Accessor: func(k *domain.EncryptionKey) any { return database.NullableValue(k.RetiredAt) },
		Coerce:   database.CoerceTime,
		Nullable: true,
	},
	domain.EncryptionKeyFieldPurpose: {
		SQLName:  "purpose",
		Accessor: func(k *domain.EncryptionKey) any { return k.Purpose },
		Coerce:   database.CoerceString,
	},
})

var signingKeySchema = database.NewSchema(map[domain.SigningKeyField]database.FieldBinding[domain.SigningKey]{
	domain.SigningKeyFieldID: {
		SQLName:  "id",
		Accessor: func(k *domain.SigningKey) any { return k.ID },
		Coerce:   database.CoerceString,
	},
	domain.SigningKeyFieldProjectID: {
		SQLName:  "project_id",
		Accessor: func(k *domain.SigningKey) any { return k.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.SigningKeyFieldKey: {
		SQLName:  "key",
		Accessor: func(k *domain.SigningKey) any { return k.Key },
		Coerce:   database.CoerceString,
	},
	domain.SigningKeyFieldAlgorithm: {
		SQLName:  "algorithm",
		Accessor: func(k *domain.SigningKey) any { return k.Algorithm },
		Coerce:   database.CoerceString,
	},
	domain.SigningKeyFieldState: {
		SQLName:  "state",
		Accessor: func(k *domain.SigningKey) any { return k.State },
		Coerce:   database.CoerceString,
	},
	domain.SigningKeyFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(k *domain.SigningKey) any { return k.CreatedAt },
		Coerce:   database.CoerceTime,
	},
	domain.SigningKeyFieldActivatedAt: {
		SQLName:  "activated_at",
		Accessor: func(k *domain.SigningKey) any { return database.NullableValue(k.ActivatedAt) },
		Coerce:   database.CoerceTime,
		Nullable: true,
	},
	domain.SigningKeyFieldRetiredAt: {
		SQLName:  "retired_at",
		Accessor: func(k *domain.SigningKey) any { return database.NullableValue(k.RetiredAt) },
		Coerce:   database.CoerceTime,
		Nullable: true,
	},
	domain.SigningKeyFieldPurpose: {
		SQLName:  "purpose",
		Accessor: func(k *domain.SigningKey) any { return k.Purpose },
		Coerce:   database.CoerceString,
	},
})
