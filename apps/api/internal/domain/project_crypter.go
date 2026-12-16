package domain

import (
	"fmt"

	"github.com/go-jose/go-jose/v4"

	"github.com/zitadel/nextgen/internal/crypto"
)

// JWEHeaderProject is the JWE protected header field that names the project
// whose key sealed the value (ADR 103 §5). A cell reads it before it
// decrypts anything, to sort a credential: the platform's, the path's
// project's, or another project's. The content encryption authenticates the
// protected header (RFC 7516 §5.1, step 14), so the field cannot be changed
// without the value failing to decrypt.
const JWEHeaderProject = "zitadel_project"

// projectCrypter seals and opens values with one of a project's purpose keys:
// AES-256-GCM key wrap (A256GCMKW) and AES-256-GCM content encryption, the
// key's id as kid, and the project's id in [JWEHeaderProject].
type projectCrypter struct {
	key       []byte
	keyID     string
	projectID string
}

// NewProjectCrypter returns the crypter of a project's purpose key: key is
// the unwrapped key, keyID its id and projectID the project it belongs to,
// which every value it seals names in its protected header.
func NewProjectCrypter(key [32]byte, keyID, projectID string) crypto.Crypter {
	return &projectCrypter{key: key[:], keyID: keyID, projectID: projectID}
}

// Encrypt implements [crypto.Encrypter]. A compact JWE has only a protected
// header, so go-jose puts the extra header there.
func (c *projectCrypter) Encrypt(plain string) (string, error) {
	opts := new(jose.EncrypterOptions)
	if c.projectID != "" {
		opts = opts.WithHeader(JWEHeaderProject, c.projectID)
	}
	encrypter, err := jose.NewEncrypter(jose.A256GCM, jose.Recipient{
		Algorithm: jose.A256GCMKW,
		Key:       c.key,
		KeyID:     c.keyID,
	}, opts)
	if err != nil {
		return "", fmt.Errorf("failed to create encrypter: %w", err)
	}
	encrypted, err := encrypter.Encrypt([]byte(plain))
	if err != nil {
		return "", fmt.Errorf("failed to encrypt: %w", err)
	}
	serialized, err := encrypted.CompactSerialize()
	if err != nil {
		return "", fmt.Errorf("failed to serialize encrypted value: %w", err)
	}
	return serialized, nil
}

// Decrypt implements [crypto.Decrypter]. It opens what this key sealed,
// whether or not it names a project: values a project stored before the
// header existed (its secrets, its wrapped keys) still open. A token is held
// to the header by [ParseAndValidateToken].
func (c *projectCrypter) Decrypt(encrypted string) (string, error) {
	jwe, err := jose.ParseEncryptedCompact(encrypted, []jose.KeyAlgorithm{jose.A256GCMKW}, []jose.ContentEncryption{jose.A256GCM})
	if err != nil {
		return "", fmt.Errorf("failed to parse encrypted value: %w", err)
	}
	decrypted, err := jwe.Decrypt(c.key)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt value: %w", err)
	}
	return string(decrypted), nil
}
