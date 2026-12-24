package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/oidc/v3/pkg/op"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// ---- Interface -------------------------------------------------------------

type KeyService interface {
	SaveEncryptionKey(ctx context.Context, stmts AllStatements, key *domain.EncryptionKey) error
	GetEncryptionKey(ctx context.Context, keyID string, algorithm jose.ContentEncryption) (*domain.EncryptionKey, error)
	GetCrypter(ctx context.Context, keyID string, algorithm jose.ContentEncryption) (op.Crypto, error)
	GetProjectEncryptionKey(ctx context.Context, projectID string, purpose domain.EncryptionKeyPurpose) (*domain.EncryptionKey, error)
	GetProjectCrypter(ctx context.Context, projectID string, purpose domain.EncryptionKeyPurpose) (op.Crypto, error)
	SaveSigningKey(ctx context.Context, stmts AllStatements, key *domain.SigningKey) error
	GetProjectSigningKey(ctx context.Context, projectID string, purpose domain.SigningKeyPurpose) (*domain.SigningKey, error)
	// GetProjectSigner returns a signer of the project's active key for
	// purpose. opts may be nil.
	GetProjectSigner(ctx context.Context, projectID string, purpose domain.SigningKeyPurpose, opts *jose.SignerOptions) (jose.Signer, error)
	GetProjectPublicSigningKeys(ctx context.Context, projectID string, purpose domain.SigningKeyPurpose) ([]jose.JSONWebKey, error)
	GetMasterKeyCrypter(ctx context.Context) (op.Crypto, error)
	MigrateToLatestMasterKey(ctx context.Context) error
}

// ---- Implementation -------------------------------------------------------------

type keyService struct {
	db                        *DB
	masterKeys                domain.MasterKeys
	crypterCache              cache.Cache[CrypterCacheKey, op.Crypto]
	encryptionKeyCache        cache.Cache[CrypterCacheKey, domain.EncryptionKey]
	projectEncryptionKeyCache cache.Cache[ProjectEncryptionKeyCacheKey, domain.EncryptionKey]
	signingKeyCache           cache.Cache[SigningKeyCacheKey, domain.SigningKey]
	publicSigningKeyCache     cache.Cache[SigningKeyCacheKey, []jose.JSONWebKey]
}

// KeyServiceOption configures a KeyService.
type KeyServiceOption func(*keyService)

// WithEncryptionKeyCache caches encryption key rows, still wrapped, by
// (id, algorithm), sparing direct GetEncryptionKey callers (such as
// RefreshService.Open) a database lookup on warm keys.
//
// Nothing invalidates an entry. That is safe only because a row's one change,
// the re-wrap in MigrateToLatestMasterKey, leaves the old master key loaded
// until a restart, which also empties the cache. Whoever adds a key state
// change (revoke, disable) must invalidate entries here.
func WithEncryptionKeyCache(c cache.Cache[CrypterCacheKey, domain.EncryptionKey]) KeyServiceOption {
	return func(s *keyService) { s.encryptionKeyCache = c }
}

// WithProjectEncryptionKeyCache caches each project's active encryption key
// per purpose, avoiding a database lookup on every GetProjectCrypter call.
func WithProjectEncryptionKeyCache(c cache.Cache[ProjectEncryptionKeyCacheKey, domain.EncryptionKey]) KeyServiceOption {
	return func(s *keyService) { s.projectEncryptionKeyCache = c }
}

func NewKeyService(
	db *DB,
	masterKeys domain.MasterKeys,
	crypterCache cache.Cache[CrypterCacheKey, op.Crypto],
	signingKeyCache cache.Cache[SigningKeyCacheKey, domain.SigningKey],
	publicSigningKeyCache cache.Cache[SigningKeyCacheKey, []jose.JSONWebKey],
	opts ...KeyServiceOption,
) KeyService {
	s := &keyService{
		db:                        db,
		masterKeys:                masterKeys,
		crypterCache:              crypterCache,
		encryptionKeyCache:        cache.Disabled[CrypterCacheKey, domain.EncryptionKey]{},
		projectEncryptionKeyCache: cache.Disabled[ProjectEncryptionKeyCacheKey, domain.EncryptionKey]{},
		signingKeyCache:           signingKeyCache,
		publicSigningKeyCache:     publicSigningKeyCache,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

type CrypterCacheKey struct {
	KeyID     string
	Algorithm jose.ContentEncryption
}

type ProjectEncryptionKeyCacheKey struct {
	ProjectID string
	Purpose   domain.EncryptionKeyPurpose
}

type SigningKeyCacheKey struct {
	ProjectID string
	Purpose   domain.SigningKeyPurpose
}

// ------------------------------------------------------
// ENCRYPTION KEYS
// ------------------------------------------------------

func (s *keyService) SaveEncryptionKey(ctx context.Context, stmts AllStatements, key *domain.EncryptionKey) (err error) {
	ctx, end := startSpan(ctx, "KeyService.SaveEncryptionKey")
	defer end(&err)

	if err := stmts.CreateEncryptionKey(ctx, key); err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		return domain.ErrInternal(err).
			WithMessage("failed to create encryption key in the database").
			WithDetails(map[string]any{"purpose": key.Purpose})
	}
	return nil
}

func (s *keyService) GetEncryptionKey(ctx context.Context, keyID string, algorithm jose.ContentEncryption) (_ *domain.EncryptionKey, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetEncryptionKey")
	defer end(&err)

	cacheKey := CrypterCacheKey{KeyID: keyID, Algorithm: algorithm}
	if cached, ok := s.encryptionKeyCache.Get(cacheKey); ok {
		setCacheHit(ctx, true)
		return new(cached), nil
	}

	key, keks, err := s.db.Statements().GetEncryptionKeyWithKEKs(ctx, keyID, algorithm)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrEncryptionKeyNotFound()
		}
		// Every credential is decrypted through here, so a key store that is
		// unavailable keeps its code and the request answers 503, not 500.
		if mapped := mapStorageError(err); mapped != err {
			return nil, mapped
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get encryption key from the database")
	}
	s.cacheEncryptionKeys(key, keks)
	return key, nil
}

func (s *keyService) cacheEncryptionKeys(target *domain.EncryptionKey, keks []*domain.EncryptionKey) {
	if target != nil {
		s.encryptionKeyCache.Add(CrypterCacheKey{KeyID: target.ID, Algorithm: target.Algorithm}, *target)
	}
	for _, k := range keks {
		if k != nil {
			s.encryptionKeyCache.Add(CrypterCacheKey{KeyID: k.ID, Algorithm: k.Algorithm}, *k)
		}
	}
}

// GetCrypter returns the crypter for the given key id, reading the key and
// unwrapping it only on a cache miss.
//
// This is the per-request path: every authenticated request decrypts its bearer
// credential through here, so a hit has to cost neither a read nor an unwrap.
func (s *keyService) GetCrypter(ctx context.Context, keyID string, algorithm jose.ContentEncryption) (_ op.Crypto, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetCrypter")
	defer end(&err)

	return s.getCrypterBody(ctx, keyID, algorithm, nil)
}

func (s *keyService) getCrypter(ctx context.Context, keyID string, algorithm jose.ContentEncryption, prefetched map[CrypterCacheKey]*domain.EncryptionKey) (_ op.Crypto, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetCrypter")
	defer end(&err)

	return s.getCrypterBody(ctx, keyID, algorithm, prefetched)
}

func (s *keyService) getCrypterBody(ctx context.Context, keyID string, algorithm jose.ContentEncryption, prefetched map[CrypterCacheKey]*domain.EncryptionKey) (op.Crypto, error) {
	cacheKey := CrypterCacheKey{KeyID: keyID, Algorithm: algorithm}
	crypter, ok := s.crypterCache.Get(cacheKey)
	setCacheHit(ctx, ok)
	if ok {
		return crypter, nil
	}

	if key, ok := prefetched[cacheKey]; ok {
		return s.getCrypterOfKey(ctx, key, prefetched)
	}
	if cached, ok := s.encryptionKeyCache.Get(cacheKey); ok {
		return s.getCrypterOfKey(ctx, new(cached), prefetched)
	}

	key, keks, err := s.loadEncryptionKeyWithKEKs(ctx, keyID, algorithm)
	if err != nil {
		return nil, err
	}
	s.cacheEncryptionKeys(key, keks)
	return s.getCrypterOfKey(ctx, key, indexEncryptionKeys(keks))
}

func (s *keyService) loadEncryptionKeyWithKEKs(ctx context.Context, keyID string, algorithm jose.ContentEncryption) (_ *domain.EncryptionKey, _ []*domain.EncryptionKey, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetEncryptionKey")
	defer end(&err)

	key, keks, err := s.db.Statements().GetEncryptionKeyWithKEKs(ctx, keyID, algorithm)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil, domain.ErrEncryptionKeyNotFound()
		}
		if mapped := mapStorageError(err); mapped != err {
			return nil, nil, mapped
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to get encryption key from the database")
	}
	return key, keks, nil
}

func indexEncryptionKeys(keys []*domain.EncryptionKey) map[CrypterCacheKey]*domain.EncryptionKey {
	if len(keys) == 0 {
		return nil
	}
	m := make(map[CrypterCacheKey]*domain.EncryptionKey, len(keys))
	for _, k := range keys {
		if k != nil {
			m[CrypterCacheKey{KeyID: k.ID, Algorithm: k.Algorithm}] = k
		}
	}
	return m
}

func (s *keyService) GetProjectEncryptionKey(ctx context.Context, projectID string, purpose domain.EncryptionKeyPurpose) (_ *domain.EncryptionKey, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetProjectEncryptionKey")
	defer end(&err)

	key, _, err := s.getProjectEncryptionKeyBody(ctx, projectID, purpose)
	return key, err
}

func (s *keyService) getProjectEncryptionKey(ctx context.Context, projectID string, purpose domain.EncryptionKeyPurpose) (_ *domain.EncryptionKey, _ []*domain.EncryptionKey, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetProjectEncryptionKey")
	defer end(&err)

	return s.getProjectEncryptionKeyBody(ctx, projectID, purpose)
}

func (s *keyService) getProjectEncryptionKeyBody(ctx context.Context, projectID string, purpose domain.EncryptionKeyPurpose) (*domain.EncryptionKey, []*domain.EncryptionKey, error) {
	cacheKey := ProjectEncryptionKeyCacheKey{ProjectID: projectID, Purpose: purpose}
	cachedKey, ok := s.projectEncryptionKeyCache.Get(cacheKey)
	setCacheHit(ctx, ok)
	if ok {
		return new(cachedKey), nil, nil
	}

	key, keks, err := s.db.Statements().GetProjectEncryptionKeyWithKEKs(ctx, projectID, purpose)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil, domain.ErrEncryptionKeyNotFound()
		}
		return nil, nil, domain.ErrInternal(err).WithMessage("failed to get encryption key from the database")
	}

	s.projectEncryptionKeyCache.Add(cacheKey, *key)
	s.cacheEncryptionKeys(key, keks)
	return key, keks, nil
}

func (s *keyService) GetProjectCrypter(ctx context.Context, projectID string, purpose domain.EncryptionKeyPurpose) (_ op.Crypto, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetProjectCrypter")
	defer end(&err)

	key, keks, err := s.getProjectEncryptionKey(ctx, projectID, purpose)
	if err != nil {
		return nil, err
	}
	crypter, ok := s.crypterCache.Get(CrypterCacheKey{KeyID: key.ID, Algorithm: key.Algorithm})
	setCacheHit(ctx, ok)
	if ok {
		return crypter, nil
	}
	return s.getCrypterOfKey(ctx, key, indexEncryptionKeys(keks))
}

// setCacheHit records on the span in ctx whether the crypter cache answered.
// Only on a recording span: building the attribute allocates, and this runs on
// every request.
func setCacheHit(ctx context.Context, hit bool) {
	if span := trace.SpanFromContext(ctx); span.IsRecording() {
		span.SetAttributes(attribute.Bool("cache.hit", hit))
	}
}

// getCrypterOfKey unwraps key and caches the result. It deliberately does not
// consult the cache: every caller has already looked this key up and missed, so
// a second lookup here would record a second miss for one request -- and a
// fourth for a key wrapped by a project KEK, which resolves through here twice.
// The hit rate this cache exists to report would understate itself.
func (s *keyService) getCrypterOfKey(ctx context.Context, key *domain.EncryptionKey, prefetched map[CrypterCacheKey]*domain.EncryptionKey) (op.Crypto, error) {
	jweHeader, err := domain.DecodeJWEHeader(key.Key)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to decode decryption key")
	}

	// A key wrapped directly by a master key carries that master key's ID; every
	// other key is wrapped by the project KEK and resolved recursively.
	//
	// Both arms resolve the wrapping key and then fall through to the one unwrap
	// and the one Add below. Returning early from either would leave that key
	// uncached, and the master key arm is the expensive one -- unwrapping under
	// it is the RSA private-key operation this cache exists to avoid.
	start := time.Now()
	var kek crypto.Crypter
	kind := metrics.KeyKindProject
	if masterKey := s.masterKeys.GetByKeyID(jweHeader.KeyID); masterKey != nil {
		kek, kind = masterKey, metrics.KeyKindMaster
	} else {
		// A database read (spared when prefetched with the target key) and a
		// recursion, both of which the cache above spares every caller after
		// the first.
		resolved, err := s.getCrypter(ctx, jweHeader.KeyID, jweHeader.EncryptionAlgorithm, prefetched)
		if err != nil {
			return nil, err
		}
		kek = resolved
	}

	// kind "master" is the RSA unwrap under a master key, "project" the
	// unwrap under a project KEK.
	unwrapCtx, end := startSpan(ctx, "KeyService.unwrapKey")
	trace.SpanFromContext(unwrapCtx).SetAttributes(metrics.KeyKindKey.String(string(kind)))
	crypter, err := key.Crypter(kek)
	end(&err)
	if err != nil {
		return nil, err
	}
	// Timed from the top: the uncached KEK read and recursion are what the
	// cache saves. A failed resolution is not recorded.
	metrics.RecordKeyChainResolution(ctx, kind, time.Since(start))

	s.crypterCache.Add(CrypterCacheKey{KeyID: key.ID, Algorithm: key.Algorithm}, crypter)
	return crypter, nil
}

// ------------------------------------------------------
// SIGNING KEYS
// ------------------------------------------------------

func (s *keyService) SaveSigningKey(ctx context.Context, stmts AllStatements, key *domain.SigningKey) (err error) {
	ctx, end := startSpan(ctx, "KeyService.SaveSigningKey")
	defer end(&err)

	if err := stmts.CreateSigningKey(ctx, key); err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return mapped
		}
		return domain.ErrInternal(err).
			WithMessage("failed to create signing key in the database").
			WithDetails(map[string]any{"purpose": key.Purpose})
	}
	return nil
}

func (s *keyService) GetProjectSigningKey(ctx context.Context, projectID string, purpose domain.SigningKeyPurpose) (_ *domain.SigningKey, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetProjectSigningKey")
	defer end(&err)

	cacheKey := SigningKeyCacheKey{ProjectID: projectID, Purpose: purpose}
	cachedKey, ok := s.signingKeyCache.Get(cacheKey)
	setCacheHit(ctx, ok)
	if ok {
		return new(cachedKey), nil
	}

	key, err := s.db.Statements().GetSigningKey(ctx, database.And(
		database.Equal(database.Col(domain.SigningKeyFieldProjectID), projectID),
		database.Equal(database.Col(domain.SigningKeyFieldState), domain.KeyStateActive),
		database.Equal(database.Col(domain.SigningKeyFieldPurpose), purpose),
	))
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrSigningKeyNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get signing key from the database")
	}

	s.signingKeyCache.Add(cacheKey, *key)
	return key, nil
}

func (s *keyService) GetProjectSigner(ctx context.Context, projectID string, purpose domain.SigningKeyPurpose, opts *jose.SignerOptions) (_ jose.Signer, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetProjectSigner")
	defer end(&err)

	key, err := s.GetProjectSigningKey(ctx, projectID, purpose)
	if err != nil {
		return nil, err
	}
	jweHeader, err := domain.DecodeJWEHeader(key.Key)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to decode signing key")
	}

	kek, err := s.GetCrypter(ctx, jweHeader.KeyID, jweHeader.EncryptionAlgorithm)
	if err != nil {
		return nil, err
	}
	return key.Signer(kek, opts)
}

func (s *keyService) GetProjectPublicSigningKeys(ctx context.Context, projectID string, purpose domain.SigningKeyPurpose) (_ []jose.JSONWebKey, err error) {
	ctx, end := startSpan(ctx, "KeyService.GetProjectPublicSigningKeys")
	defer end(&err)

	cacheKey := SigningKeyCacheKey{ProjectID: projectID, Purpose: purpose}
	cached, ok := s.publicSigningKeyCache.Get(cacheKey)
	setCacheHit(ctx, ok)
	if ok {
		return slices.Clone(cached), nil
	}

	// Every key that is not removed, retired ones included: nothing rotates
	// keys yet, so the purge of ADR 039 §1 that ends a retired key's grace
	// period has to move it to removed for it to leave the set.
	keys, err := s.db.Statements().ListSigningKeys(ctx, database.And(
		database.Equal(database.Col(domain.SigningKeyFieldProjectID), projectID),
		database.Equal(database.Col(domain.SigningKeyFieldPurpose), purpose),
		database.Not(database.Equal(database.Col(domain.SigningKeyFieldState), domain.KeyStateRemoved)),
	))
	if err != nil {
		if mapped := mapStorageError(err); mapped != err {
			return nil, mapped
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to list signing keys from the database")
	}
	// Oldest first, so the set is the same bytes on every read.
	slices.SortFunc(keys, func(a, b *domain.SigningKey) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	public := make([]jose.JSONWebKey, 0, len(keys))
	for _, key := range keys {
		jwk, err := s.publicSigningKey(ctx, key)
		if err != nil {
			if domain.IsServerFault(err) {
				return nil, err
			}
			// The server cannot read a key it stored: whatever the
			// reason, that is its own fault, not the caller's.
			return nil, domain.ErrInternal(err).
				WithMessage("failed to read the public half of a signing key").
				WithDetails(map[string]any{"keyID": key.ID})
		}
		public = append(public, jwk)
	}

	if len(public) > 0 {
		s.publicSigningKeyCache.Add(cacheKey, slices.Clone(public))
	}
	return public, nil
}

func (s *keyService) publicSigningKey(ctx context.Context, key *domain.SigningKey) (jose.JSONWebKey, error) {
	jweHeader, err := domain.DecodeJWEHeader(key.Key)
	if err != nil {
		return jose.JSONWebKey{}, err
	}
	kek, err := s.GetCrypter(ctx, jweHeader.KeyID, jweHeader.EncryptionAlgorithm)
	if err != nil {
		return jose.JSONWebKey{}, err
	}
	return key.PublicKey(kek)
}

// ------------------------------------------------------
// MASTER KEYS
// ------------------------------------------------------

func (s *keyService) GetMasterKeyCrypter(ctx context.Context) (_ op.Crypto, err error) {
	_, end := startSpan(ctx, "KeyService.GetMasterKeyCrypter")
	defer end(&err)

	return s.masterKeys, nil
}

func (s *keyService) MigrateToLatestMasterKey(ctx context.Context) (err error) {
	ctx, end := startSpan(ctx, "KeyService.MigrateToLatestMasterKey")
	defer end(&err)

	// Only a rotation has anything to move: a key wrapped by a master key that
	// is not configured cannot be unwrapped, so with one master key a scan
	// over every project's keys could re-wrap none of them.
	if !s.masterKeys.Rotating() {
		return nil
	}
	logger := getLoggingContext(ctx, "key")
	logger.Info("migrate keys to latest master key")

	opts := &database.ListOptions[domain.EncryptionKeyField]{
		Pagination: database.Page[domain.EncryptionKeyField]{
			Limit: 100,
			OrderBy: database.OrderBy[domain.EncryptionKeyField]{
				Columns: []database.Column[domain.EncryptionKeyField]{
					database.Col(domain.EncryptionKeyFieldID),
				},
			},
		},
	}

	keys, err := s.db.Statements().ListEncryptionKeys(ctx, opts)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to get keys from database")
	}

	var errs []error
	rewrapped := 0

	for key, err := range keys.Iterate(func(cursor []byte) (*database.ListResult[*domain.EncryptionKey], error) {
		opts.Pagination.Cursor = cursor
		return s.db.Statements().ListEncryptionKeys(ctx, opts)
	}) {
		if err != nil {
			errs = append(errs, domain.ErrInternal(err).WithMessage("failed to list keys from database"))
			break
		}

		jweHeader, err := domain.DecodeJWEHeader(key.Key)
		if err != nil {
			errs = append(errs, domain.ErrInternal(fmt.Errorf("key %s: %w", key.ID, err)).
				WithMessage("failed to decode JWE header").
				WithDetails(map[string]any{"keyID": key.ID}))
			continue
		}

		masterKey := s.masterKeys.GetByKeyID(jweHeader.KeyID)
		if masterKey == nil {
			if key.Purpose != domain.EncryptionKeyPurposeKEK || key.IsRemoved() {
				// the key is wrapped by a project KEK rather than a master key,
				// so master key rotation does not touch it
				continue
			}
			// A project KEK is always wrapped by a master key. One that none
			// of the configured master keys wrapped is left behind by this
			// scan, so it must not end in the "done" line an operator waits
			// for before removing the key being rotated out.
			errs = append(errs, domain.ErrInternal(fmt.Errorf("project KEK %s is wrapped by master key %q, which is not configured", key.ID, jweHeader.KeyID)).
				WithMessage("failed to migrate key").
				WithDetails(map[string]any{"keyID": key.ID, "masterKeyID": jweHeader.KeyID}))
			continue
		}

		if masterKey.ID == s.masterKeys.EncryptionKey.ID {
			// already wrapped by the latest master key, nothing to migrate
			continue
		}

		if err = key.MigrateToNewMasterKey(masterKey, new(s.masterKeys.EncryptionKey)); err != nil {
			errs = append(errs, domain.ErrInternal(fmt.Errorf("key %s, wrapped by master key %q: %w", key.ID, masterKey.ID, err)).
				WithMessage("failed to migrate key").
				WithDetails(map[string]any{"keyID": key.ID}))
			continue
		}

		if err = s.db.Statements().UpdateKey(ctx, key.ID, key.Key); err != nil {
			errs = append(errs, domain.ErrInternal(fmt.Errorf("key %s: %w", key.ID, err)).
				WithMessage("failed to save migrated key to the database"))
			continue
		}
		s.encryptionKeyCache.Add(CrypterCacheKey{KeyID: key.ID, Algorithm: key.Algorithm}, *key)
		rewrapped++
	}

	cellKeys, cellErrs := s.rewrapCellSigningKeys(ctx)
	errs = append(errs, cellErrs...)
	rewrapped += cellKeys

	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	// Info, not Debug: an operator waits for this line before removing the
	// master key being rotated out.
	logger.Info("master key migration done", slog.Int("rewrapped", rewrapped))
	return nil
}

// rewrapCellSigningKeys re-wraps the cell's own signing keys (ADR 103 §7),
// which a master key wraps as it does a project KEK. A cell whose key no
// configured master key unwraps cannot sign, and so cannot ask the platform
// anything: such a key is an error, unless it is retired and never read again.
func (s *keyService) rewrapCellSigningKeys(ctx context.Context) (rewrapped int, errs []error) {
	keys, err := s.db.Statements().ListEveryCellSigningKey(ctx)
	if err != nil {
		return 0, []error{domain.ErrInternal(err).WithMessage("failed to list the cell's signing keys from the database")}
	}
	for _, key := range keys {
		// The cause names the key: the log leaves the details out.
		fail := func(message string, cause error) {
			errs = append(errs, domain.ErrInternal(fmt.Errorf("signing key %s of cell %s: %w", key.KeyID, key.CellID, cause)).
				WithMessage(message).
				WithDetails(map[string]any{"cellID": key.CellID, "keyID": key.KeyID}))
		}
		header, err := domain.DecodeJWEHeader(key.Key)
		if err != nil {
			fail("failed to decode the JWE header of a cell's signing key", err)
			continue
		}
		masterKey := s.masterKeys.GetByKeyID(header.KeyID)
		switch {
		case masterKey == nil && key.State == domain.CellSigningKeyRetired:
			continue
		case masterKey == nil:
			fail("failed to migrate a cell's signing key", fmt.Errorf("it is wrapped by master key %q, which is not configured", header.KeyID))
			continue
		case masterKey.ID == s.masterKeys.EncryptionKey.ID:
			continue
		}
		if err := key.MigrateToNewMasterKey(masterKey, new(s.masterKeys.EncryptionKey)); err != nil {
			fail("failed to migrate a cell's signing key", fmt.Errorf("wrapped by master key %q: %w", masterKey.ID, err))
			continue
		}
		if err := s.db.Statements().UpdateCellSigningKey(ctx, key.CellID, key.KeyID, key.Key); err != nil {
			fail("failed to save a migrated cell signing key to the database", err)
			continue
		}
		rewrapped++
	}
	return rewrapped, errs
}
