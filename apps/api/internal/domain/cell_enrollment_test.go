package domain_test

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// A cell that cannot read its signing key does not start, and the line that
// says so holds the error's message only.
func TestCellSigningKeyPrivateKeyNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	masterKeys := func(ids ...string) *domain.MasterKeys {
		keys := make([]domain.MasterKey, len(ids))
		for i, id := range ids {
			material := make([]byte, domain.MasterKeySize)
			_, err := rand.Read(material)
			require.NoError(t, err)
			keys[i], err = domain.NewAESMasterKey(id, material, i == 0)
			require.NoError(t, err)
		}
		configured, err := domain.NewMasterKeys(keys)
		require.NoError(t, err)
		return configured
	}
	key, _, err := domain.NewCellSigningKey("us1", masterKeys("gone"), time.Now())
	require.NoError(t, err)

	t.Run("a master key that is not configured", func(t *testing.T) {
		t.Parallel()
		_, err := key.PrivateKey(masterKeys("new", "old"))
		assert.EqualError(t, err, "failed to decrypt the signing key "+key.KeyID+` of cell us1: it is wrapped by master key "gone", which is not configured`)
	})

	t.Run("another key under the master key's id", func(t *testing.T) {
		t.Parallel()
		_, err := key.PrivateKey(masterKeys("gone"))
		assert.EqualError(t, err, "failed to decrypt the signing key "+key.KeyID+` of cell us1: master key "gone": failed to decrypt data`)
	})
}
