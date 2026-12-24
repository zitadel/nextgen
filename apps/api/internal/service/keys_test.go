package service_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/op"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/cache"
	nextgencrypto "github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	zmetrics "github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func newMockedKeyService(t testing.TB) (
	svc service.KeyService,
	statements *servicemocks.MockAllStatements,
	masterKeys domain.MasterKeys,
) {
	t.Helper()
	crypters, _ := newKeyCaches(t)
	return newMockedKeyServiceWithCrypterCache(t, crypters)
}

// newMockedKeyServiceWithCrypterCache is newMockedKeyService with the crypter
// cache chosen by the caller, which is how the benchmark measures a service
// that caches nothing against one that does.
func newMockedKeyServiceWithCrypterCache(t testing.TB, crypters cache.Cache[service.CrypterCacheKey, op.Crypto]) (
	svc service.KeyService,
	statements *servicemocks.MockAllStatements,
	masterKeys domain.MasterKeys,
) {
	t.Helper()

	ctrl := gomock.NewController(t)

	pool := servicemocks.NewMockPool(ctrl)
	statements = servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	material := make([]byte, domain.MasterKeySize)
	_, err := rand.Read(material)
	require.NoError(t, err)
	masterKey, err := domain.NewAESMasterKey("master-key", material, true)
	require.NoError(t, err)

	pmasterKeys, err := domain.NewMasterKeys([]domain.MasterKey{masterKey})
	require.NoError(t, err)

	_, signingKeys := newKeyCaches(t)
	publicSigningKeys, err := cache.NewMeteredExpirableLRU[service.SigningKeyCacheKey, []jose.JSONWebKey](cache.NamePublicSigningKey, testKeyCacheSize, time.Minute)
	require.NoError(t, err)
	svc = service.NewKeyService(service.NewPool(pool), *pmasterKeys, crypters, signingKeys, publicSigningKeys)
	return svc, statements, *pmasterKeys
}

func newActiveKEK(t *testing.T, projectID string, masterKey op.Crypto) *domain.EncryptionKey {
	t.Helper()
	kek, err := domain.NewEncryptionKey(projectID, domain.EncryptionKeyPurposeKEK, jose.A256GCM, masterKey)
	require.NoError(t, err)
	kek.ID = "encryption_key_test"
	kek.Activate(nil)
	return kek
}

func newTokenEncryptionKey(t *testing.T, id, projectID string, encrypter nextgencrypto.Encrypter) *domain.EncryptionKey {
	t.Helper()
	var raw [32]byte
	_, err := rand.Read(raw[:])
	require.NoError(t, err)
	encryptedKey, err := encrypter.Encrypt(string(raw[:]))
	require.NoError(t, err)
	return &domain.EncryptionKey{
		ID:        id,
		ProjectID: projectID,
		Key:       encryptedKey,
		Algorithm: jose.A256GCM,
		State:     domain.KeyStateActive,
		Purpose:   "token encryption", // TODO: using a free text purpose now, but this needs to change in the future
	}
}

func TestKeyService_GetCrypter(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		t.Run("project kek (wrapped by the master key)", func(t *testing.T) {
			t.Parallel()

			// ARRANGE
			svc, statements, masterKey := newMockedKeyService(t)

			kek, err := domain.NewEncryptionKey("project-1", domain.EncryptionKeyPurposeKEK, jose.A256GCM, masterKey)
			require.NoError(t, err)
			kek.ID = "encryption_key_test"
			kekCrypter, err := kek.Crypter(masterKey)
			require.NoError(t, err)

			const payload = "secret-payload"
			encrypted, err := kekCrypter.Encrypt(payload)
			require.NoError(t, err)

			statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, kek.Algorithm).Return(kek, nil, nil)

			// ACT
			got, err := svc.GetCrypter(t.Context(), kek.ID, kek.Algorithm)
			require.NoError(t, err)
			require.NotNil(t, got)

			// ASSERT
			decrypted, err := got.Decrypt(encrypted)
			assert.NoError(t, err)
			assert.Equal(t, payload, decrypted, "the key received from the service should be able to decrypt the initial payload")
		})

		t.Run("token encryption key (recursive)", func(t *testing.T) {
			t.Parallel()

			// ARRANGE
			svc, statements, masterKey := newMockedKeyService(t)

			kek := newActiveKEK(t, "proj-1", masterKey)
			kekCrypter, err := kek.Crypter(masterKey)
			require.NoError(t, err)

			tokenKey := newTokenEncryptionKey(t, "tek_child_1", "proj-1", kekCrypter)
			tokenKeyCrypter, err := tokenKey.Crypter(kekCrypter)
			require.NoError(t, err)

			const payload = "secret-payload"
			encrypted, err := tokenKeyCrypter.Encrypt(payload)
			require.NoError(t, err)

			statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), tokenKey.ID, jose.A256GCM).Return(tokenKey, []*domain.EncryptionKey{kek}, nil)

			// ACT
			crypter, err := svc.GetCrypter(t.Context(), tokenKey.ID, jose.A256GCM)
			require.NoError(t, err)
			require.NotNil(t, crypter)

			// ASSERT
			decrypted, err := crypter.Decrypt(encrypted)
			require.NoError(t, err)
			assert.Equal(t, payload, decrypted, "the key received from the service should be able to decrypt the initial payload")
		})
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()

		t.Run("not found", func(t *testing.T) {
			t.Parallel()

			// ARRANGE
			svc, statements, _ := newMockedKeyService(t)
			statements.EXPECT().
				GetEncryptionKeyWithKEKs(gomock.Any(), "enc_key_missing", jose.A256GCM).
				Return(nil, nil, database.NewNoRowFoundError(nil))

			// ACT
			_, err := svc.GetEncryptionKey(t.Context(), "enc_key_missing", jose.A256GCM)
			require.Error(t, err)

			// ASSERT
			var de domain.Error
			require.ErrorAs(t, err, &de)
			assert.Equal(t, domain.ErrEncryptionKeyNotFound().Code, de.Code)
		})

		// Every credential is decrypted through this read, so the class of a
		// storage failure decides what an authenticated request answers: an
		// unavailable store is a 503, only an unclassified failure is internal.
		for _, tc := range []struct {
			name     string
			storeErr error
			wantCode string
		}{
			{"unavailable", database.NewUnavailableError(errors.New("retry budget spent")), domain.ErrUnavailable().Code},
			{"unclassified", errors.New("connection refused"), domain.ErrInternal(nil).Code},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// ARRANGE
				svc, statements, _ := newMockedKeyService(t)
				statements.EXPECT().
					GetEncryptionKeyWithKEKs(gomock.Any(), "enc_key_1", jose.A256GCM).
					Return(nil, nil, tc.storeErr)

				// ACT
				_, err := svc.GetEncryptionKey(t.Context(), "enc_key_1", jose.A256GCM)

				// ASSERT
				var de domain.Error
				require.ErrorAs(t, err, &de)
				assert.Equal(t, tc.wantCode, de.Code)
				assert.ErrorIs(t, err, tc.storeErr)
			})
		}
	})
}

// spanTree renders the spans under parent, one per line, indented by depth and
// in start order, each with its attributes.
func spanTree(spans tracetest.SpanStubs, parent trace.SpanID) []string {
	var lines []string
	var walk func(parent trace.SpanID, indent string)
	walk = func(parent trace.SpanID, indent string) {
		var children tracetest.SpanStubs
		for _, s := range spans {
			if s.Parent.SpanID() == parent {
				children = append(children, s)
			}
		}
		slices.SortStableFunc(children, func(a, b tracetest.SpanStub) int { return a.StartTime.Compare(b.StartTime) })
		for _, s := range children {
			line := indent + s.Name
			for _, a := range s.Attributes {
				line += fmt.Sprintf(" %s=%s", a.Key, a.Value.Emit())
			}
			lines = append(lines, line)
			walk(s.SpanContext.SpanID(), indent+"  ")
		}
	}
	walk(parent, "")
	return lines
}

// A cold token key resolves in two levels: its own read and unwrap under the
// project KEK, and below that the KEK's read and its unwrap under the master
// key (the RSA operation). A warm key is one cache hit with nothing below it.
func TestKeyService_GetCrypter_spans(t *testing.T) {
	svc, statements, masterKey := newMockedKeyService(t)
	kek := newActiveKEK(t, "proj-1", masterKey)
	kekCrypter, err := kek.Crypter(masterKey)
	require.NoError(t, err)
	tokenKey := newTokenEncryptionKey(t, "tek_child_1", "proj-1", kekCrypter)
	statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), tokenKey.ID, jose.A256GCM).Return(tokenKey, []*domain.EncryptionKey{kek}, nil)

	for _, call := range []struct {
		name string
		want []string
	}{
		{name: "cold", want: []string{
			"KeyService.GetCrypter cache.hit=false",
			"  KeyService.GetEncryptionKey",
			"  KeyService.GetCrypter cache.hit=false",
			"    KeyService.unwrapKey key.kind=master",
			"  KeyService.unwrapKey key.kind=project",
		}},
		{name: "warm", want: []string{
			"KeyService.GetCrypter cache.hit=true",
		}},
	} {
		ctx := sampledRequest(t)
		_, err := svc.GetCrypter(ctx, tokenKey.ID, jose.A256GCM)
		require.NoError(t, err)

		assert.Equal(t, call.want, spanTree(service.SpanExporter.GetSpans(), trace.SpanContextFromContext(ctx).SpanID()), call.name)
	}
}

// With no project-encryption-key cache configured, the active key is read on
// every call and only its unwrap is cached.
func TestKeyService_GetProjectCrypter_spans(t *testing.T) {
	svc, statements, masterKey := newMockedKeyService(t)
	tokenKey, err := domain.NewEncryptionKey("proj-1", domain.EncryptionKeyPurposeToken, jose.A256GCM, masterKey)
	require.NoError(t, err)
	tokenKey.ID = "encryption_key_token"
	statements.EXPECT().GetProjectEncryptionKeyWithKEKs(gomock.Any(), "proj-1", domain.EncryptionKeyPurposeToken).Return(tokenKey, nil, nil).Times(2)

	for _, call := range []struct {
		name string
		want []string
	}{
		{name: "cold", want: []string{
			"KeyService.GetProjectCrypter cache.hit=false",
			"  KeyService.GetProjectEncryptionKey cache.hit=false",
			"  KeyService.unwrapKey key.kind=master",
		}},
		{name: "warm", want: []string{
			"KeyService.GetProjectCrypter cache.hit=true",
			"  KeyService.GetProjectEncryptionKey cache.hit=false",
		}},
	} {
		ctx := sampledRequest(t)
		_, err := svc.GetProjectCrypter(ctx, "proj-1", domain.EncryptionKeyPurposeToken)
		require.NoError(t, err)

		assert.Equal(t, call.want, spanTree(service.SpanExporter.GetSpans(), trace.SpanContextFromContext(ctx).SpanID()), call.name)
	}
}

func TestKeyService_GetProjectCrypter(t *testing.T) {
	t.Parallel()
	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		// ARRANGE
		svc, statements, masterKey := newMockedKeyService(t)

		kek := newActiveKEK(t, "proj-1", masterKey)
		kekCrypter, err := kek.Crypter(masterKey)
		require.NoError(t, err)
		require.NotNil(t, kekCrypter)

		const payload = "secret-payload"
		encrypted, err := kekCrypter.Encrypt(payload)
		require.NoError(t, err)

		statements.EXPECT().GetProjectEncryptionKeyWithKEKs(gomock.Any(), "proj-1", domain.EncryptionKeyPurposeToken).Return(kek, nil, nil)

		// ACT
		gotCrypter, err := svc.GetProjectCrypter(t.Context(), "proj-1", domain.EncryptionKeyPurposeToken)
		require.NoError(t, err)
		require.NotNil(t, gotCrypter)

		// ASSERT
		decrypted, err := gotCrypter.Decrypt(encrypted)
		assert.Equal(t, payload, decrypted)
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()

		t.Run("not found", func(t *testing.T) {
			t.Parallel()

			// ARRANGE
			svc, statements, _ := newMockedKeyService(t)

			statements.EXPECT().
				GetProjectEncryptionKeyWithKEKs(gomock.Any(), "proj-1", domain.EncryptionKeyPurposeToken).
				Return(nil, nil, database.NewNoRowFoundError(nil))

			// ACT
			_, err := svc.GetProjectCrypter(t.Context(), "proj-1", domain.EncryptionKeyPurposeToken)
			require.Error(t, err)

			// ASSERT
			var de domain.Error
			require.ErrorAs(t, err, &de)
			assert.Equal(t, domain.ErrEncryptionKeyNotFound().Code, de.Code)
		})

		t.Run("internal", func(t *testing.T) {
			t.Parallel()

			// ARRANGE
			svc, statements, _ := newMockedKeyService(t)
			sentinel := errors.New("connection refused")

			statements.EXPECT().
				GetProjectEncryptionKeyWithKEKs(gomock.Any(), "proj-1", domain.EncryptionKeyPurposeToken).
				Return(nil, nil, sentinel)

			// ACT
			_, err := svc.GetProjectEncryptionKey(t.Context(), "proj-1", domain.EncryptionKeyPurposeToken)
			require.Error(t, err)

			// ASSERT
			var de domain.Error
			require.ErrorAs(t, err, &de)
			assert.ErrorIs(t, de.Parent, sentinel)
		})
	})
}

// newMasterKey builds an AES-256 master key, the default since master keys
// went post-quantum.
func newMasterKey(t *testing.T, id string, useForEncryption bool) domain.MasterKey {
	t.Helper()
	material := make([]byte, domain.MasterKeySize)
	_, err := rand.Read(material)
	require.NoError(t, err)
	key, err := domain.NewAESMasterKey(id, material, useForEncryption)
	require.NoError(t, err)
	return key
}

// newRSAMasterKey builds a legacy RSA master key, which deployments rotate
// away from. A 2048-bit key keeps the test fast while remaining large enough
// to wrap a 256-bit content key.
func newRSAMasterKey(t *testing.T, id string, useForEncryption bool) domain.MasterKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	return domain.NewMasterKey(id, *key, useForEncryption)
}

// rewrapFailure is what the log says of a key a migration left behind.
type rewrapFailure struct {
	KeyType     string `json:"key_type"`
	KeyID       string `json:"key_id"`
	MasterKeyID string `json:"master_key_id"`
	Err         string `json:"err"`
}

// captureRewrapFailures returns a context whose log the returned func reads
// the failures from.
func captureRewrapFailures(t *testing.T) (context.Context, func() []rewrapFailure) {
	t.Helper()
	var records bytes.Buffer
	ctx := zlog.WithLoggingContext(t.Context(), slog.New(slog.NewJSONHandler(&records, nil)))
	return ctx, func() (failures []rewrapFailure) {
		for line := range strings.Lines(records.String()) {
			var record struct {
				Msg string        `json:"msg"`
				Svc rewrapFailure `json:"svc"`
			}
			if strings.Contains(line, `"failed to re-wrap key"`) {
				require.NoError(t, json.Unmarshal([]byte(line), &record), line)
				failures = append(failures, record.Svc)
			}
		}
		return failures
	}
}

// newMigrationKeyService wires a key service around the given master keys.
func newMigrationKeyService(t *testing.T, masterKeys ...domain.MasterKey) (service.KeyService, *servicemocks.MockAllStatements) {
	t.Helper()
	svc, statements := newCellMigrationKeyService(t, masterKeys...)
	statements.EXPECT().ListEveryCellSigningKey(gomock.Any()).Return(nil, nil).AnyTimes()
	return svc, statements
}

// newCellMigrationKeyService is newMigrationKeyService for a test that says
// which signing keys the cell has.
func newCellMigrationKeyService(t *testing.T, masterKeys ...domain.MasterKey) (service.KeyService, *servicemocks.MockAllStatements) {
	t.Helper()

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()

	// The migration writes its batches in a transaction, so the same statements
	// have to be reachable through the transactional statementer. The
	// assertions stay on UpdateKey either way.
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		},
	).AnyTimes()

	allMasterKeys, err := domain.NewMasterKeys(masterKeys)
	require.NoError(t, err)

	crypters, signingKeys := newKeyCaches(t)
	return service.NewKeyService(service.NewPool(pool), *allMasterKeys, crypters, signingKeys, cache.Disabled[service.SigningKeyCacheKey, []jose.JSONWebKey]{}), statements
}

// lookupsByCache sums the lookup counter per cache name, which is the only
// thing that tells the two key caches apart in the shared series.
func lookupsByCache(t *testing.T, reader sdkmetric.Reader) map[string]int64 {
	t.Helper()

	var collected metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &collected))

	byCache := map[string]int64{}
	for _, scope := range collected.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != zmetrics.CacheLookups {
				continue
			}
			for _, point := range m.Data.(metricdata.Sum[int64]).DataPoints {
				name, ok := point.Attributes.Value("cache")
				require.True(t, ok)
				byCache[name.Emit()] += point.Value
			}
		}
	}
	return byCache
}

// The wiring, not the instruments: that both key caches report, and that they
// report under the names an operator will filter on. What a cache records is
// the metrics package's own test; which name it records under is only knowable
// here.
func TestKeyCaches_ReportUnderTheirOwnNames(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := zmetrics.WithMeterProvider(provider)

	crypters, err := cache.NewMeteredLRU[service.CrypterCacheKey, op.Crypto](cache.NameCrypter, 8, meter)
	require.NoError(t, err)
	signingKeys, err := cache.NewMeteredLRU[service.SigningKeyCacheKey, domain.SigningKey](cache.NameSigningKey, 8, meter)
	require.NoError(t, err)

	// One miss on each, so an undifferentiated counter would read as two on one.
	_, _ = crypters.Get(service.CrypterCacheKey{KeyID: "absent", Algorithm: jose.A256GCM})
	_, _ = signingKeys.Get(service.SigningKeyCacheKey{ProjectID: "absent", Purpose: domain.SigningKeyPurposeToken})

	assert.Equal(t, map[string]int64{"crypter": 1, "signing_key": 1}, lookupsByCache(t, reader))
}

// lookupsByResult splits the lookup counter into hits and misses, which is the
// shape the advertised hit rate is computed from.
func lookupsByResult(t *testing.T, reader sdkmetric.Reader) map[string]int64 {
	t.Helper()

	var collected metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &collected))

	byResult := map[string]int64{}
	for _, scope := range collected.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != zmetrics.CacheLookups {
				continue
			}
			for _, point := range m.Data.(metricdata.Sum[int64]).DataPoints {
				result, ok := point.Attributes.Value("result")
				require.True(t, ok)
				byResult[result.Emit()] += point.Value
			}
		}
	}
	return byResult
}

// One cache request is one lookup. The resolve path used to consult the cache
// again after its caller had already missed, so a cold read recorded two misses
// for one request, and four for a key wrapped by a project KEK. That does not
// break a lookup, it quietly halves the hit rate the cache is there to report.
func TestKeyCaches_RecordOneLookupPerRequest(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	crypters, err := cache.NewMeteredLRU[service.CrypterCacheKey, op.Crypto](cache.NameCrypter, 8, zmetrics.WithMeterProvider(provider))
	require.NoError(t, err)

	svc, statements, masterKey := newMockedKeyServiceWithCrypterCache(t, crypters)
	kek, err := domain.NewEncryptionKey("project-1", domain.EncryptionKeyPurposeKEK, jose.A256GCM, masterKey)
	require.NoError(t, err)
	kek.ID = "encryption_key_counted"

	// Read once, so the row is fetched exactly once however many lookups happen.
	statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, kek.Algorithm).Return(kek, nil, nil).Times(1)

	_, err = svc.GetCrypter(t.Context(), kek.ID, kek.Algorithm)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{"miss": 1}, lookupsByResult(t, reader),
		"a cold request is one miss, not one per layer that resolves it")

	_, err = svc.GetCrypter(t.Context(), kek.ID, kek.Algorithm)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{"miss": 1, "hit": 1}, lookupsByResult(t, reader))
}

// newKeyCaches gives each service its own caches, so a hit in one test can
// never answer a read in another.
func newKeyCaches(t testing.TB) (cache.Cache[service.CrypterCacheKey, op.Crypto], cache.Cache[service.SigningKeyCacheKey, domain.SigningKey]) {
	t.Helper()
	crypters, err := cache.NewMeteredLRU[service.CrypterCacheKey, op.Crypto](cache.NameCrypter, testKeyCacheSize)
	require.NoError(t, err)
	signingKeys, err := cache.NewMeteredLRU[service.SigningKeyCacheKey, domain.SigningKey](cache.NameSigningKey, testKeyCacheSize)
	require.NoError(t, err)
	return crypters, signingKeys
}

// testKeyCacheSize is large enough that nothing a test writes is evicted before
// it is read back.
const testKeyCacheSize = 64

// nullCrypterCache stores nothing, so every lookup misses. It stands in for the
// behaviour before the cache existed.
type nullCrypterCache struct{}

func (nullCrypterCache) Add(service.CrypterCacheKey, op.Crypto) bool { return false }

func (nullCrypterCache) Get(service.CrypterCacheKey) (op.Crypto, bool) { return nil, false }

var _ cache.Cache[service.CrypterCacheKey, op.Crypto] = (*nullCrypterCache)(nil)

// newWrappedKEK returns a project KEK whose material is wrapped by the given
// crypter, together with the raw material for later verification.
func newWrappedKEK(t *testing.T, id string, masterKey nextgencrypto.Encrypter) (*domain.EncryptionKey, string) {
	t.Helper()

	var raw [32]byte
	_, err := rand.Read(raw[:])
	require.NoError(t, err)

	wrapped, err := masterKey.Encrypt(string(raw[:]))
	require.NoError(t, err)

	return &domain.EncryptionKey{
		ID:        id,
		Key:       wrapped,
		Algorithm: jose.A256GCM,
		State:     domain.KeyStateActive,
		Purpose:   domain.EncryptionKeyPurposeKEK,
	}, string(raw[:])
}

func listResult(keys ...*domain.EncryptionKey) *database.ListResult[*domain.EncryptionKey] {
	return &database.ListResult[*domain.EncryptionKey]{Items: keys}
}

// The point of the cache (#1100): the second resolution of the same key costs
// neither a read nor an unwrap. The read is asserted with Times(1); the unwrap
// is asserted by identity, because a re-resolved key would build a new crypter.
func TestKeyService_GetCrypter_CachesResolvedCrypter(t *testing.T) {
	t.Parallel()

	svc, statements, masterKey := newMockedKeyService(t)

	kek, err := domain.NewEncryptionKey("project-1", domain.EncryptionKeyPurposeKEK, jose.A256GCM, masterKey)
	require.NoError(t, err)
	kek.ID = "encryption_key_cached"

	statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, kek.Algorithm).Return(kek, nil, nil).Times(1)

	first, err := svc.GetCrypter(t.Context(), kek.ID, kek.Algorithm)
	require.NoError(t, err)
	second, err := svc.GetCrypter(t.Context(), kek.ID, kek.Algorithm)
	require.NoError(t, err)

	assert.Same(t, first, second, "the second call must return the crypter the first one resolved")
}

// A crypter cached for one algorithm must not answer for another: the entry is
// keyed by both, and the key row is read with both in the filter.
func TestKeyService_GetCrypter_KeyedByAlgorithmToo(t *testing.T) {
	t.Parallel()

	svc, statements, masterKey := newMockedKeyService(t)

	kek, err := domain.NewEncryptionKey("project-1", domain.EncryptionKeyPurposeKEK, jose.A256GCM, masterKey)
	require.NoError(t, err)
	kek.ID = "encryption_key_alg"

	statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, jose.A256GCM).Return(kek, nil, nil).Times(1)
	_, err = svc.GetCrypter(t.Context(), kek.ID, jose.A256GCM)
	require.NoError(t, err)

	// A miss, so it reads again -- here reporting that no such row exists.
	statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, jose.A128GCM).
		Return(nil, nil, database.NewNoRowFoundError(nil)).Times(1)
	_, err = svc.GetCrypter(t.Context(), kek.ID, jose.A128GCM)
	assert.ErrorIs(t, err, domain.ErrEncryptionKeyNotFound())
}

// #1100 requires that a rotated key is not served from cache. It is the active
// lookup that has to notice, not the crypter entry: a retired key still has to
// resolve by id, or everything it encrypted becomes unreadable. So rotation is
// observed where "which key is current" is answered -- GetProjectCrypter.
func TestKeyService_GetProjectCrypter_FollowsRotation(t *testing.T) {
	t.Parallel()

	svc, statements, masterKey := newMockedKeyService(t)

	retired, err := domain.NewEncryptionKey("project-1", domain.EncryptionKeyPurposeToken, jose.A256GCM, masterKey)
	require.NoError(t, err)
	retired.ID = "encryption_key_retired"

	rotated, err := domain.NewEncryptionKey("project-1", domain.EncryptionKeyPurposeToken, jose.A256GCM, masterKey)
	require.NoError(t, err)
	rotated.ID = "encryption_key_rotated"

	// Both resolve through the same service; only which one is active changes.
	gomock.InOrder(
		statements.EXPECT().GetProjectEncryptionKeyWithKEKs(gomock.Any(), "project-1", domain.EncryptionKeyPurposeToken).Return(retired, nil, nil),
		statements.EXPECT().GetProjectEncryptionKeyWithKEKs(gomock.Any(), "project-1", domain.EncryptionKeyPurposeToken).Return(rotated, nil, nil),
	)

	before, err := svc.GetProjectCrypter(t.Context(), "project-1", domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)
	after, err := svc.GetProjectCrypter(t.Context(), "project-1", domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)

	assert.NotSame(t, before, after,
		"the active key is read every time, so a rotation has to reach the caller")

	// And the retired key still resolves by id, which is what keeps everything
	// it encrypted readable.
	cached, err := svc.GetCrypter(t.Context(), retired.ID, retired.Algorithm)
	require.NoError(t, err)
	assert.Same(t, before, cached)
}

// BenchmarkGetCrypter is the before-and-after #1100 asks for: Cached is the
// per-request path with the cache in place, Uncached is what it cost before,
// with the database read mocked out of both so the difference is the unwrap.
func BenchmarkGetCrypter(b *testing.B) {
	// Same service, same key, same mocked read in both arms: only the cache
	// differs, so the difference is the unwrap the cache removes.
	setup := func(b *testing.B, crypters cache.Cache[service.CrypterCacheKey, op.Crypto]) (service.KeyService, *domain.EncryptionKey) {
		svc, statements, masterKey := newMockedKeyServiceWithCrypterCache(b, crypters)
		kek, err := domain.NewEncryptionKey("project-1", domain.EncryptionKeyPurposeKEK, jose.A256GCM, masterKey)
		require.NoError(b, err)
		kek.ID = "encryption_key_bench"
		statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, kek.Algorithm).Return(kek, nil, nil).AnyTimes()
		return svc, kek
	}

	b.Run("Uncached", func(b *testing.B) {
		svc, kek := setup(b, nullCrypterCache{})

		b.ResetTimer()
		for b.Loop() {
			if _, err := svc.GetCrypter(b.Context(), kek.ID, kek.Algorithm); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Cached", func(b *testing.B) {
		crypters, err := cache.NewMeteredLRU[service.CrypterCacheKey, op.Crypto](cache.NameCrypter, testKeyCacheSize)
		require.NoError(b, err)
		svc, kek := setup(b, crypters)

		_, err = svc.GetCrypter(b.Context(), kek.ID, kek.Algorithm)
		require.NoError(b, err)

		b.ResetTimer()
		for b.Loop() {
			if _, err := svc.GetCrypter(b.Context(), kek.ID, kek.Algorithm); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestKeyService_MigrateToLatestMasterKey(t *testing.T) {
	t.Parallel()

	t.Run("re-wraps a key encrypted with an older master key", func(t *testing.T) {
		t.Parallel()

		// ARRANGE
		oldMasterKey := newMasterKey(t, "old-master-key", false)
		newMasterKey := newMasterKey(t, "new-master-key", true)
		svc, statements := newMigrationKeyService(t, oldMasterKey, newMasterKey)

		kek, raw := newWrappedKEK(t, "project-kek-1", &oldMasterKey)

		statements.EXPECT().
			ListEncryptionKeys(gomock.Any(), gomock.Any()).
			Return(listResult(kek), nil)

		var migratedKey string
		statements.EXPECT().
			UpdateKey(gomock.Any(), "project-kek-1", gomock.Any()).
			DoAndReturn(func(_ context.Context, _ string, key string) error {
				migratedKey = key
				return nil
			})

		// ACT
		err := svc.MigrateToLatestMasterKey(t.Context())
		require.NoError(t, err)

		// ASSERT: the key is now wrapped by the latest master key and still
		// decrypts to the original material.
		header, err := domain.DecodeJWEHeader(migratedKey)
		require.NoError(t, err)
		assert.Equal(t, "new-master-key", header.KeyID)

		decrypted, err := newMasterKey.Decrypt(migratedKey)
		require.NoError(t, err)
		assert.Equal(t, raw, decrypted)
	})

	t.Run("re-wraps a key from a legacy RSA master key to an AES one", func(t *testing.T) {
		t.Parallel()

		// ARRANGE
		rsaMasterKey := newRSAMasterKey(t, "rsa-master-key", false)
		aesMasterKey := newMasterKey(t, "aes-master-key", true)
		svc, statements := newMigrationKeyService(t, rsaMasterKey, aesMasterKey)

		kek, raw := newWrappedKEK(t, "project-kek-1", &rsaMasterKey)

		statements.EXPECT().
			ListEncryptionKeys(gomock.Any(), gomock.Any()).
			Return(listResult(kek), nil)

		var migratedKey string
		statements.EXPECT().
			UpdateKey(gomock.Any(), "project-kek-1", gomock.Any()).
			DoAndReturn(func(_ context.Context, _ string, key string) error {
				migratedKey = key
				return nil
			})

		// ACT
		require.NoError(t, svc.MigrateToLatestMasterKey(t.Context()))

		// ASSERT: wrapped with AES key wrap under the new key, same material.
		header, err := domain.DecodeJWEHeader(migratedKey)
		require.NoError(t, err)
		assert.Equal(t, "aes-master-key", header.KeyID)
		assert.Equal(t, jose.A256KW, header.KeyAlgorithm)

		decrypted, err := aesMasterKey.Decrypt(migratedKey)
		require.NoError(t, err)
		assert.Equal(t, raw, decrypted)
	})

	t.Run("skips a key already wrapped by the latest master key", func(t *testing.T) {
		t.Parallel()

		// ARRANGE
		oldMasterKey := newMasterKey(t, "old-master-key", false)
		newMasterKey := newMasterKey(t, "new-master-key", true)
		svc, statements := newMigrationKeyService(t, oldMasterKey, newMasterKey)

		kek, _ := newWrappedKEK(t, "kek-1", &newMasterKey)

		// No UpdateKey call is expected: the mock controller fails the test if
		// one happens.
		statements.EXPECT().
			ListEncryptionKeys(gomock.Any(), gomock.Any()).
			Return(listResult(kek), nil)

		// ACT + ASSERT
		require.NoError(t, svc.MigrateToLatestMasterKey(t.Context()))
	})

	t.Run("skips a key wrapped by a project kek", func(t *testing.T) {
		t.Parallel()

		// ARRANGE
		svc, statements := newMigrationKeyService(t,
			newMasterKey(t, "old-master-key", false), newMasterKey(t, "new-master-key", true))

		// Wrapped by a project KEK crypter, so its kid is not a master key.
		kekCrypter := op.NewAES256GCMCrypto([32]byte([]byte("MasterkeyNeedsToHave32Characters")), "some-kek-id")
		key, _ := newWrappedKEK(t, "tek-1", kekCrypter)
		key.Purpose = domain.EncryptionKeyPurposeToken

		statements.EXPECT().
			ListEncryptionKeys(gomock.Any(), gomock.Any()).
			Return(listResult(key), nil)

		// ACT + ASSERT: no UpdateKey call expected.
		require.NoError(t, svc.MigrateToLatestMasterKey(t.Context()))
	})

	// A project KEK under a master key that is no longer configured (say, a
	// second rotation replaced the previous key before the first finished)
	// is left behind, so the scan must fail rather than report it is done.
	t.Run("fails on a project kek wrapped by an unconfigured master key", func(t *testing.T) {
		t.Parallel()

		// ARRANGE
		oldMasterKey := newMasterKey(t, "old-master-key", false)
		goneMasterKey := newMasterKey(t, "gone-master-key", false)
		svc, statements := newMigrationKeyService(t, oldMasterKey, newMasterKey(t, "new-master-key", true))

		stranded, _ := newWrappedKEK(t, "kek-stranded", &goneMasterKey)
		migratable, _ := newWrappedKEK(t, "kek-old", &oldMasterKey)

		statements.EXPECT().
			ListEncryptionKeys(gomock.Any(), gomock.Any()).
			Return(listResult(stranded, migratable), nil)
		// The rest of the scan still runs.
		statements.EXPECT().
			UpdateKey(gomock.Any(), "kek-old", gomock.Any()).
			Return(nil)

		// ACT
		ctx, failures := captureRewrapFailures(t)
		err := svc.MigrateToLatestMasterKey(ctx)

		// ASSERT
		require.Error(t, err)
		assert.Equal(t, []rewrapFailure{{KeyType: "encryption", KeyID: "kek-stranded", MasterKeyID: "gone-master-key", Err: domain.ErrMasterKeyNotConfigured.Error()}}, failures())
	})

	// A key wrapped by a master key that is not configured cannot be
	// unwrapped, so with one master key nothing could be re-wrapped: the
	// service does not page through every project's keys to find that out.
	t.Run("does not look with one master key", func(t *testing.T) {
		t.Parallel()

		// ARRANGE: no ListEncryptionKeys call is expected, and the mock
		// controller fails the test if one happens.
		svc, _ := newMigrationKeyService(t, newMasterKey(t, "only-master-key", true))

		// ACT + ASSERT
		require.NoError(t, svc.MigrateToLatestMasterKey(t.Context()))
	})

	t.Run("migrates keys across paginated results", func(t *testing.T) {
		t.Parallel()

		// ARRANGE
		oldMasterKey := newMasterKey(t, "old-master-key", false)
		newMasterKey := newMasterKey(t, "new-master-key", true)
		svc, statements := newMigrationKeyService(t, oldMasterKey, newMasterKey)

		kek1, _ := newWrappedKEK(t, "kek-1", &oldMasterKey)
		kek2, _ := newWrappedKEK(t, "kek-2", &oldMasterKey)

		// First page carries a cursor so the service fetches a second page.
		gomock.InOrder(
			statements.EXPECT().
				ListEncryptionKeys(gomock.Any(), gomock.Any()).
				Return(&database.ListResult[*domain.EncryptionKey]{
					Items:      []*domain.EncryptionKey{kek1},
					NextCursor: []byte("cursor-1"),
				}, nil),
			statements.EXPECT().
				ListEncryptionKeys(gomock.Any(), gomock.Any()).
				Return(listResult(kek2), nil),
		)

		migrated := make(map[string]string)
		statements.EXPECT().
			UpdateKey(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, id string, key string) error {
				migrated[id] = key
				return nil
			}).
			Times(2)

		// ACT
		require.NoError(t, svc.MigrateToLatestMasterKey(t.Context()))

		// ASSERT: both keys, across both pages, were re-wrapped by the latest kek.
		require.Len(t, migrated, 2)
		for id, key := range migrated {
			header, err := domain.DecodeJWEHeader(key)
			require.NoErrorf(t, err, "key %s", id)
			assert.Equalf(t, "new-master-key", header.KeyID, "key %s", id)
		}
	})

	t.Run("returns an error when listing keys fails", func(t *testing.T) {
		t.Parallel()

		// ARRANGE
		svc, statements := newMigrationKeyService(t,
			newMasterKey(t, "old-master-key", false), newMasterKey(t, "new-master-key", true))
		sentinel := errors.New("connection refused")

		statements.EXPECT().
			ListEncryptionKeys(gomock.Any(), gomock.Any()).
			Return(nil, sentinel)

		// ACT
		err := svc.MigrateToLatestMasterKey(t.Context())

		// ASSERT
		require.Error(t, err)
		var de domain.Error
		require.ErrorAs(t, err, &de)
		assert.ErrorIs(t, de.Parent, sentinel)
	})
}

// A cell's own signing key is wrapped by a master key as a project KEK is, so
// the scan an operator waits for before removing the old master key covers it.
func TestKeyService_MigrateToLatestMasterKey_CellSigningKeys(t *testing.T) {
	t.Parallel()

	oldMasterKey := newMasterKey(t, "old-master-key", false)
	goneMasterKey := newMasterKey(t, "gone-master-key", false)
	latest := newMasterKey(t, "new-master-key", true)
	cellKey := func(t *testing.T, masterKey domain.MasterKey, state domain.CellSigningKeyState) (*domain.CellSigningKey, ed25519.PublicKey) {
		t.Helper()
		key, public, err := domain.NewCellSigningKey("us1", &masterKey, time.Now())
		require.NoError(t, err)
		key.State = state
		return key, public
	}

	t.Run("the cell signs once the old master key is removed", func(t *testing.T) {
		t.Parallel()
		svc, statements := newCellMigrationKeyService(t, oldMasterKey, latest)
		active, public := cellKey(t, oldMasterKey, domain.CellSigningKeyActive)
		pending, _ := cellKey(t, oldMasterKey, domain.CellSigningKeyPending)
		current, _ := cellKey(t, latest, domain.CellSigningKeyRetired)
		stored := []*domain.CellSigningKey{active, pending, current}
		statements.EXPECT().ListEncryptionKeys(gomock.Any(), gomock.Any()).Return(listResult(), nil)
		statements.EXPECT().ListEveryCellSigningKey(gomock.Any()).Return(stored, nil)
		saved := map[string]string{}
		statements.EXPECT().UpdateCellSigningKey(gomock.Any(), "us1", gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _, keyID, key string) error {
				saved[keyID] = key
				return nil
			}).Times(2)

		require.NoError(t, svc.MigrateToLatestMasterKey(t.Context()))

		require.Contains(t, saved, pending.KeyID)
		private, err := (&domain.CellSigningKey{Key: saved[active.KeyID]}).PrivateKey(&latest)
		require.NoError(t, err, "the new master key alone reads it")
		assert.Equal(t, public, private.Public(), "the key the platform knows")
	})

	t.Run("fails on a key in use wrapped by an unconfigured master key", func(t *testing.T) {
		t.Parallel()
		svc, statements := newCellMigrationKeyService(t, oldMasterKey, latest)
		stranded, _ := cellKey(t, goneMasterKey, domain.CellSigningKeyActive)
		migratable, _ := cellKey(t, oldMasterKey, domain.CellSigningKeyPending)
		statements.EXPECT().ListEncryptionKeys(gomock.Any(), gomock.Any()).Return(listResult(), nil)
		statements.EXPECT().ListEveryCellSigningKey(gomock.Any()).Return([]*domain.CellSigningKey{stranded, migratable}, nil)
		// The rest of the scan still runs.
		statements.EXPECT().UpdateCellSigningKey(gomock.Any(), "us1", migratable.KeyID, gomock.Any()).Return(nil)

		ctx, failures := captureRewrapFailures(t)
		require.Error(t, svc.MigrateToLatestMasterKey(ctx))
		assert.Equal(t, []rewrapFailure{{KeyType: "cell_signing", KeyID: stranded.KeyID, MasterKeyID: "gone-master-key", Err: domain.ErrMasterKeyNotConfigured.Error()}}, failures())
	})

	t.Run("leaves a retired key no configured master key reads", func(t *testing.T) {
		t.Parallel()
		svc, statements := newCellMigrationKeyService(t, oldMasterKey, latest)
		retired, _ := cellKey(t, goneMasterKey, domain.CellSigningKeyRetired)
		statements.EXPECT().ListEncryptionKeys(gomock.Any(), gomock.Any()).Return(listResult(), nil)
		statements.EXPECT().ListEveryCellSigningKey(gomock.Any()).Return([]*domain.CellSigningKey{retired}, nil)

		require.NoError(t, svc.MigrateToLatestMasterKey(t.Context()))
	})
}

func TestKeyService_GetProjectPublicSigningKeys(t *testing.T) {
	t.Parallel()

	t.Run("publishes the public half of every listed key", func(t *testing.T) {
		t.Parallel()
		svc, statements, masterKey := newMockedKeyService(t)
		kek := newActiveKEK(t, "proj-1", masterKey)
		kekCrypter, err := kek.Crypter(masterKey)
		require.NoError(t, err)

		var keys []*domain.SigningKey
		for _, id := range []string{"sig_key_active", "sig_key_queued"} {
			key, err := domain.NewSigningKey("proj-1", domain.SigningKeyPurposeToken, jose.EdDSA, kekCrypter)
			require.NoError(t, err)
			key.ID = id
			keys = append(keys, key)
		}
		// The project's keys of the purpose, every one but the removed.
		statements.EXPECT().ListSigningKeys(gomock.Any(), database.And(
			database.Equal(database.Col(domain.SigningKeyFieldProjectID), "proj-1"),
			database.Equal(database.Col(domain.SigningKeyFieldPurpose), domain.SigningKeyPurposeToken),
			database.Not(database.Equal(database.Col(domain.SigningKeyFieldState), domain.KeyStateRemoved)),
		)).Return(keys, nil)
		statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, kek.Algorithm).Return(kek, nil, nil)

		public, err := svc.GetProjectPublicSigningKeys(t.Context(), "proj-1", domain.SigningKeyPurposeToken)
		require.NoError(t, err)
		require.Len(t, public, 2)

		// Each published key verifies what its signer signs.
		for i, key := range keys {
			assert.Equal(t, key.ID, public[i].KeyID)
			assert.True(t, public[i].IsPublic())
			signer, err := key.Signer(kekCrypter, nil)
			require.NoError(t, err)
			jws, err := signer.Sign([]byte("payload"))
			require.NoError(t, err)
			_, err = jws.Verify(public[i])
			assert.NoError(t, err)
		}
	})

	t.Run("lists the keys oldest first, whatever order storage returns", func(t *testing.T) {
		t.Parallel()
		svc, statements, masterKey := newMockedKeyService(t)
		kek := newActiveKEK(t, "proj-1", masterKey)
		kekCrypter, err := kek.Crypter(masterKey)
		require.NoError(t, err)

		created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		var keys []*domain.SigningKey
		for _, k := range []struct {
			id  string
			age time.Duration
		}{{"sig_key_b", 0}, {"sig_key_new", -time.Hour}, {"sig_key_a", 0}} {
			key, err := domain.NewSigningKey("proj-1", domain.SigningKeyPurposeToken, jose.EdDSA, kekCrypter)
			require.NoError(t, err)
			key.ID = k.id
			key.CreatedAt = created.Add(-k.age)
			keys = append(keys, key)
		}
		statements.EXPECT().ListSigningKeys(gomock.Any(), gomock.Any()).Return(keys, nil)
		statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, kek.Algorithm).Return(kek, nil, nil)

		public, err := svc.GetProjectPublicSigningKeys(t.Context(), "proj-1", domain.SigningKeyPurposeToken)
		require.NoError(t, err)
		var ids []string
		for _, key := range public {
			ids = append(ids, key.KeyID)
		}
		assert.Equal(t, []string{"sig_key_a", "sig_key_b", "sig_key_new"}, ids)
	})

	t.Run("no keys is an empty list, and is not cached", func(t *testing.T) {
		t.Parallel()
		svc, statements, _ := newMockedKeyService(t)
		statements.EXPECT().ListSigningKeys(gomock.Any(), gomock.Any()).Return(nil, nil).Times(2)

		for range 2 {
			public, err := svc.GetProjectPublicSigningKeys(t.Context(), "proj-1", domain.SigningKeyPurposeToken)
			require.NoError(t, err)
			assert.Empty(t, public)
		}
	})

	t.Run("serves a project's set from the cache, decrypting no seed", func(t *testing.T) {
		t.Parallel()
		svc, statements, masterKey := newMockedKeyService(t)
		kek := newActiveKEK(t, "proj-1", masterKey)
		kekCrypter, err := kek.Crypter(masterKey)
		require.NoError(t, err)
		key, err := domain.NewSigningKey("proj-1", domain.SigningKeyPurposeToken, jose.EdDSA, kekCrypter)
		require.NoError(t, err)
		key.ID = "sig_key_active"
		// One read of the keys and of their KEK, for both calls.
		statements.EXPECT().ListSigningKeys(gomock.Any(), gomock.Any()).Return([]*domain.SigningKey{key}, nil).Times(1)
		statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, kek.Algorithm).Return(kek, nil, nil).Times(1)

		first, err := svc.GetProjectPublicSigningKeys(t.Context(), "proj-1", domain.SigningKeyPurposeToken)
		require.NoError(t, err)
		first[0].KeyID = "changed by the caller"
		second, err := svc.GetProjectPublicSigningKeys(t.Context(), "proj-1", domain.SigningKeyPurposeToken)
		require.NoError(t, err)
		require.Len(t, second, 1)
		assert.Equal(t, "sig_key_active", second[0].KeyID, "a caller cannot change the cached set")
	})

	t.Run("a storage failure is a fault", func(t *testing.T) {
		t.Parallel()
		svc, statements, _ := newMockedKeyService(t)
		statements.EXPECT().ListSigningKeys(gomock.Any(), gomock.Any()).Return(nil, errors.New("connection refused"))

		_, err := svc.GetProjectPublicSigningKeys(t.Context(), "proj-1", domain.SigningKeyPurposeToken)
		assert.True(t, domain.IsServerFault(err))
	})

	t.Run("a key the server cannot read is a fault", func(t *testing.T) {
		t.Parallel()
		svc, statements, masterKey := newMockedKeyService(t)
		kek := newActiveKEK(t, "proj-1", masterKey)
		kekCrypter, err := kek.Crypter(masterKey)
		require.NoError(t, err)
		key, err := domain.NewSigningKey("proj-1", domain.SigningKeyPurposeToken, jose.EdDSA, kekCrypter)
		require.NoError(t, err)

		statements.EXPECT().ListSigningKeys(gomock.Any(), gomock.Any()).Return([]*domain.SigningKey{key}, nil)
		statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), kek.ID, kek.Algorithm).Return(nil, nil, database.NewNoRowFoundError(nil))

		_, err = svc.GetProjectPublicSigningKeys(t.Context(), "proj-1", domain.SigningKeyPurposeToken)
		assert.True(t, domain.IsServerFault(err))
	})
}

func TestKeyService_GetProjectCrypter_CachesActiveProjectKey(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()

	masterKey := newMasterKey(t, "master-1", true)
	masterKeys, err := domain.NewMasterKeys([]domain.MasterKey{masterKey})
	require.NoError(t, err)
	crypters, signingKeys := newKeyCaches(t)
	projKeys, err := cache.NewMeteredLRU[service.ProjectEncryptionKeyCacheKey, domain.EncryptionKey](
		cache.NameProjectEncryptionKey, testKeyCacheSize,
	)
	require.NoError(t, err)

	svc := service.NewKeyService(
		service.NewPool(pool),
		*masterKeys,
		crypters,
		signingKeys,
		cache.Disabled[service.SigningKeyCacheKey, []jose.JSONWebKey]{},
		service.WithProjectEncryptionKeyCache(projKeys),
	)

	kek := newActiveKEK(t, "proj-1", masterKeys)
	kek.ID = "encryption_key_proj_kek"

	// Only one DB lookup across two GetProjectCrypter calls.
	statements.EXPECT().GetProjectEncryptionKeyWithKEKs(gomock.Any(), "proj-1", domain.EncryptionKeyPurposeKEK).Return(kek, nil, nil).Times(1)

	first, err := svc.GetProjectCrypter(t.Context(), "proj-1", domain.EncryptionKeyPurposeKEK)
	require.NoError(t, err)
	second, err := svc.GetProjectCrypter(t.Context(), "proj-1", domain.EncryptionKeyPurposeKEK)
	require.NoError(t, err)
	assert.Same(t, first, second)
}

func TestKeyService_GetEncryptionKey_CachesWhenEnabled(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()

	masterKey := newMasterKey(t, "master-1", true)
	masterKeys, err := domain.NewMasterKeys([]domain.MasterKey{masterKey})
	require.NoError(t, err)
	crypters, signingKeys := newKeyCaches(t)
	encKeys, err := cache.NewMeteredLRU[service.CrypterCacheKey, domain.EncryptionKey](
		cache.NameEncryptionKey, testKeyCacheSize,
	)
	require.NoError(t, err)

	svc := service.NewKeyService(
		service.NewPool(pool),
		*masterKeys,
		crypters,
		signingKeys,
		cache.Disabled[service.SigningKeyCacheKey, []jose.JSONWebKey]{},
		service.WithEncryptionKeyCache(encKeys),
	)

	kek := newActiveKEK(t, "proj-1", masterKeys)
	kekCrypter, err := kek.Crypter(masterKeys)
	require.NoError(t, err)
	tokenKey := newTokenEncryptionKey(t, "enc_tok_1", "proj-1", kekCrypter)

	// One DB read populates both tokenKey and its KEK in the metadata cache,
	// so both a second GetEncryptionKey and a subsequent GetCrypter hit zero DB queries.
	statements.EXPECT().GetEncryptionKeyWithKEKs(gomock.Any(), tokenKey.ID, jose.A256GCM).
		Return(tokenKey, []*domain.EncryptionKey{kek}, nil).Times(1)

	got1, err := svc.GetEncryptionKey(t.Context(), tokenKey.ID, jose.A256GCM)
	require.NoError(t, err)
	got2, err := svc.GetEncryptionKey(t.Context(), tokenKey.ID, jose.A256GCM)
	require.NoError(t, err)
	assert.Equal(t, got1.ID, got2.ID)
	assert.NotSame(t, got1, got2, "returns a copy so callers cannot mutate cached metadata")

	crypter, err := svc.GetCrypter(t.Context(), tokenKey.ID, jose.A256GCM)
	require.NoError(t, err)
	require.NotNil(t, crypter)
}
