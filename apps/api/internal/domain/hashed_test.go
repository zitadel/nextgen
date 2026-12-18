package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/crypto"
	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
)

const hashedCanary = "argon2id$v=19$m=65536,t=3,p=4$canary-hash"

// The hash leaves the type on no path to a log line, an error message or a
// JSON document: every way a value can be printed prints Redacted.
func TestHashed_NeverPrintsItsHash(t *testing.T) {
	t.Parallel()
	h := hashFixture(hashedCanary)
	type holder struct {
		Hash Hashed
		Ptr  *Hashed
	}
	hold := holder{Hash: h, Ptr: &h}

	var logged bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logged, nil))
	logger.Info("text", slog.Any("hash", h), slog.Any("holder", hold))
	slog.New(slog.NewTextHandler(&logged, nil)).Info("text", "hash", h, "holder", hold)
	marshaled, err := json.Marshal(hold)
	require.NoError(t, err)

	for name, out := range map[string]string{
		"%v":            fmt.Sprintf("%v", h),
		"%s":            fmt.Sprintf("%s", h),
		"%q":            fmt.Sprintf("%q", h),
		"%x":            fmt.Sprintf("%x", h),
		"%+v of struct": fmt.Sprintf("%+v", hold),
		"%#v of struct": fmt.Sprintf("%#v", hold),
		"String":        h.String(),
		"error":         fmt.Errorf("failed with %v", h).Error(),
		"slog":          logged.String(),
		"json":          string(marshaled),
	} {
		assert.NotContains(t, out, "canary", name)
		assert.Contains(t, out, Redacted, name)
	}
}

// A missing hash prints empty, so a log line still tells it from a present one.
func TestHashed_ZeroPrintsEmpty(t *testing.T) {
	t.Parallel()
	var h Hashed
	assert.True(t, h.IsZero())
	assert.Empty(t, h.String())
	assert.Empty(t, fmt.Sprint(h))
}

func TestHashed_Equal(t *testing.T) {
	t.Parallel()
	assert.True(t, hashFixture("a").Equal(hashFixture("a")))
	assert.False(t, hashFixture("a").Equal(hashFixture("b")))
	assert.False(t, Hashed{}.Equal(Hashed{}), "a missing hash matches nothing")
	assert.False(t, hashFixture("a").Equal(Hashed{}))
}

func TestHashed_Matches(t *testing.T) {
	t.Parallel()
	h := HashOf("sk_secret")
	assert.True(t, h.Matches("sk_secret"))
	assert.False(t, h.Matches("sk_other"))
	assert.False(t, Hashed{}.Matches(""), "no hash matches not even the empty secret")
}

func TestHashed_Verify(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	verifier := cryptomock.NewMockHashVerifier(ctrl)
	verifier.EXPECT().VerifyHash(gomock.Any(), hashedCanary, "pw").Return(nil)
	verifier.EXPECT().VerifyHash(gomock.Any(), hashedCanary, "wrong").Return(crypto.ErrHashMismatch)

	h := hashFixture(hashedCanary)
	assert.NoError(t, h.Verify(t.Context(), "pw", verifier))
	assert.ErrorIs(t, h.Verify(t.Context(), "wrong", verifier), crypto.ErrHashMismatch)
}

// The storage layer binds the hash itself and scans it back.
func TestHashed_ValueAndScan(t *testing.T) {
	t.Parallel()
	v, err := hashFixture(hashedCanary).Value()
	require.NoError(t, err)
	assert.Equal(t, hashedCanary, v)

	v, err = Hashed{}.Value()
	require.NoError(t, err)
	assert.Equal(t, "", v, "no hash binds as the empty string, as the string fields did")

	for name, src := range map[string]any{"string": hashedCanary, "bytes": []byte(hashedCanary)} {
		var h Hashed
		require.NoError(t, h.Scan(src), name)
		assert.Equal(t, hashFixture(hashedCanary), h, name)
	}
	h := hashFixture("stale")
	require.NoError(t, h.Scan(nil))
	assert.True(t, h.IsZero(), "NULL scans as no hash")
	assert.Error(t, h.Scan(42), "a column that holds no text is refused")
}

// hashFixture is a stored hash h, for a test that needs one from a literal.
func hashFixture(h string) Hashed { return Hashed{hash: h} }

// A hash another system computed, in a format the project's hasher may no
// longer write, reaches the verifier as it was imported.
func TestImportedPasswordHash(t *testing.T) {
	t.Parallel()
	const legacy = "$2a$10$canaryLegacyBcryptHashForTheImportPath00000000000000"
	ctrl := gomock.NewController(t)
	verifier := cryptomock.NewMockHashVerifier(ctrl)
	verifier.EXPECT().VerifyHash(gomock.Any(), legacy, "pw").Return(nil)

	h := ImportedPasswordHash(legacy)
	assert.False(t, h.IsZero())
	assert.Equal(t, Redacted, h.String())
	assert.NoError(t, h.Verify(t.Context(), "pw", verifier))
}
