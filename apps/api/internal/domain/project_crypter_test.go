package domain_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// protectedHeader decodes the protected header of a compact JWE.
func protectedHeader(t *testing.T, sealed string) map[string]any {
	t.Helper()
	parts := strings.Split(sealed, ".")
	require.Len(t, parts, 5, "a compact JWE has five parts")
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	require.NoError(t, err)
	header := map[string]any{}
	require.NoError(t, json.Unmarshal(raw, &header))
	return header
}

// withProtectedHeader returns sealed with its protected header replaced by
// header, every other part as it was.
func withProtectedHeader(t *testing.T, sealed string, header map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(header)
	require.NoError(t, err)
	parts := strings.Split(sealed, ".")
	parts[0] = base64.RawURLEncoding.EncodeToString(raw)
	return strings.Join(parts, ".")
}

func TestProjectCrypter_NamesItsProjectInTheProtectedHeader(t *testing.T) {
	t.Parallel()

	const kid = "enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"
	crypter := domain.NewProjectCrypter([32]byte{7}, kid, "proj_local_01JAAAAAAAAAAAAAAAAAAAAAAA")

	sealed, err := crypter.Encrypt("payload")
	require.NoError(t, err)

	header := protectedHeader(t, sealed)
	assert.Equal(t, "proj_local_01JAAAAAAAAAAAAAAAAAAAAAAA", header[domain.JWEHeaderProject])
	assert.Equal(t, kid, header["kid"])
	assert.Equal(t, "A256GCMKW", header["alg"])
	assert.Equal(t, "A256GCM", header["enc"])

	decoded, err := domain.DecodeStoredKeyJWEHeader(sealed)
	require.NoError(t, err)
	assert.Equal(t, "proj_local_01JAAAAAAAAAAAAAAAAAAAAAAA", decoded.Project)

	opened, err := crypter.Decrypt(sealed)
	require.NoError(t, err)
	assert.Equal(t, "payload", opened)
}

// TestProjectCrypter_TamperedHeaderDoesNotDecrypt pins that the project a
// token names cannot be swapped: the protected header is the content
// encryption's additional authenticated data (RFC 7516 §5.1, step 14), so a
// token whose header names another project, or none, no longer decrypts.
func TestProjectCrypter_TamperedHeaderDoesNotDecrypt(t *testing.T) {
	t.Parallel()

	crypter := domain.NewProjectCrypter([32]byte{7}, "enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA", "proj_local_a")
	sealed, err := crypter.Encrypt("payload")
	require.NoError(t, err)

	for name, change := range map[string]func(map[string]any){
		"another project": func(h map[string]any) { h[domain.JWEHeaderProject] = "proj_local_b" },
		"the platform":    func(h map[string]any) { h[domain.JWEHeaderProject] = domain.PlatformProjectID },
		"no project":      func(h map[string]any) { delete(h, domain.JWEHeaderProject) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			header := protectedHeader(t, sealed)
			change(header)
			tampered := withProtectedHeader(t, sealed, header)
			require.NotEqual(t, sealed, tampered)

			_, err := crypter.Decrypt(tampered)
			require.Error(t, err, "a changed protected header must fail authentication")
		})
	}
}

func TestEncryptionKey_CrypterNamesTheKeysProject(t *testing.T) {
	t.Parallel()

	master, err := domain.NewAESMasterKey("master", make([]byte, domain.MasterKeySize), true)
	require.NoError(t, err)
	key, err := domain.NewEncryptionKey("proj_local_01JAAAAAAAAAAAAAAAAAAAAAAA", domain.EncryptionKeyPurposeToken, "A256GCM", &master)
	require.NoError(t, err)
	key.ID = "enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"

	crypter, err := key.Crypter(&master)
	require.NoError(t, err)
	sealed, err := (&domain.Token{ProjectID: key.ProjectID, Type: domain.TokenTypeProjectToken}).JWE(crypter)
	require.NoError(t, err)
	assert.Equal(t, key.ProjectID, protectedHeader(t, sealed)[domain.JWEHeaderProject])
}
