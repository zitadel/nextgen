package domain_test

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
)

func TestToken_ValidatePersisted(t *testing.T) {
	t.Parallel()

	sess := "sess_1"
	oidc := "oidc_1"
	saml := "saml_1"

	t.Run("session_token", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, (&domain.Token{
			Type: domain.TokenTypeSessionToken, SessionID: &sess,
		}).ValidatePersisted())
		require.Error(t, (&domain.Token{Type: domain.TokenTypeSessionToken}).ValidatePersisted())
		require.Error(t, (&domain.Token{
			Type: domain.TokenTypeSessionToken, SessionID: &sess, OIDCSessionID: &oidc,
		}).ValidatePersisted())
	})

	t.Run("oidc_access_token", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, (&domain.Token{
			Type: domain.TokenTypeOIDCAccessToken, OIDCSessionID: &oidc,
		}).ValidatePersisted())
		require.Error(t, (&domain.Token{
			Type: domain.TokenTypeOIDCAccessToken, SessionID: &sess,
		}).ValidatePersisted())
	})

	t.Run("saml_assertion", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, (&domain.Token{
			Type: domain.TokenTypeSAMLAssertion, SAMLSessionID: &saml,
		}).ValidatePersisted())
		require.Error(t, (&domain.Token{
			Type: domain.TokenTypeSAMLAssertion, SessionID: &sess,
		}).ValidatePersisted())
	})

	t.Run("personal_access_token", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, (&domain.Token{Type: domain.TokenTypePersonalAccessToken, UserID: "user_1", SecretHash: domaintest.Hashed(t, "hash")}).ValidatePersisted())
		require.Error(t, (&domain.Token{
			Type: domain.TokenTypePersonalAccessToken, UserID: "user_1", SecretHash: domaintest.Hashed(t, "hash"), SessionID: &sess,
		}).ValidatePersisted())
		require.Error(t, (&domain.Token{Type: domain.TokenTypePersonalAccessToken, SecretHash: domaintest.Hashed(t, "hash")}).ValidatePersisted(), "a PAT is a person's")
		require.Error(t, (&domain.Token{Type: domain.TokenTypePersonalAccessToken, UserID: "user_1"}).ValidatePersisted(), "a PAT is found by the hash of its secret")
	})

	t.Run("not_persistable", func(t *testing.T) {
		t.Parallel()
		require.ErrorIs(t, (&domain.Token{Type: domain.TokenTypeFlow}).ValidatePersisted(), domain.ErrInvalidTokenType)
	})
}

// jweWithHeader is a compact JWE whose protected header is header verbatim;
// the remaining segments are never read when the header is refused.
func jweWithHeader(header string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(header)) + ".key.iv.ciphertext.tag"
}

// storedKeyHeaderRefusals are JWE headers a client could present that name
// something no stored encryption key seals with.
var storedKeyHeaderRefusals = []struct {
	name   string
	header string
}{
	{"nul byte in kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"a\u0000b"}`},
	{"invalid utf-8 in kid", "{\"alg\":\"A256GCMKW\",\"enc\":\"A256GCM\",\"kid\":\"enc_key_\xff\xfe\"}"},
	{"over-long kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"enc_key_` + strings.Repeat("A", 4096) + `"}`},
	{"unknown kid format", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"key-1"}`},
	{"kid of another resource", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"sig_key_01JAAAAAAAAAAAAAAAAAAAAAAA"}`},
	{"newline in kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA\n"}`},
	{"tab in kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"enc_key_01JAAAAA\tAAAAAAAAAAAAAAAAA"}`},
	{"delete control in kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"enc_key_01JAAAAA\u007fAAAAAAAAAAAAAAAAA"}`},
	{"non-ascii kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"enc_key_01JAAAAA\u00e9AAAAAAAAAAAAAAAAA"}`},
	{"kid one past the length bound", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"enc_key_` + strings.Repeat("A", 65) + `"}`},
	{"prefix only kid", `{"alg":"A256GCMKW","enc":"A256GCM","kid":"enc_key_"}`},
	{"missing kid", `{"alg":"A256GCMKW","enc":"A256GCM"}`},
	{"unsupported enc", `{"alg":"A256GCMKW","enc":"A128CBC-HS256","kid":"enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"}`},
	{"missing enc", `{"alg":"A256GCMKW","kid":"enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"}`},
	{"unsupported alg", `{"alg":"dir","enc":"A256GCM","kid":"enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"}`},
	{"master key alg", `{"alg":"RSA-OAEP-256","enc":"A256GCM","kid":"enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"}`},
}

func TestDecodeStoredKeyJWEHeader(t *testing.T) {
	t.Parallel()

	for _, kid := range []string{
		"enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA",
		"enc_key_3f1c2d4e-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
		"enc_key_01jaaaaaaaaaaaaaaaaaaaaaaa",
		"enc_key_k7_Zq-9" + strings.Repeat("x", 57),
	} {
		t.Run("accepts opaque kid "+kid, func(t *testing.T) {
			t.Parallel()
			header, err := domain.DecodeStoredKeyJWEHeader(jweWithHeader(`{"alg":"A256GCMKW","enc":"A256GCM","kid":"` + kid + `"}`))
			require.NoError(t, err)
			require.Equal(t, kid, header.KeyID)
			require.Equal(t, jose.A256GCM, header.EncryptionAlgorithm)
		})
	}

	for _, tc := range storedKeyHeaderRefusals {
		t.Run("refuses "+tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.DecodeStoredKeyJWEHeader(jweWithHeader(tc.header))
			require.ErrorIs(t, err, domain.ErrInvalidToken())
		})
	}
}

func TestParseAndValidateToken(t *testing.T) {
	t.Parallel()

	const kid = "enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"
	crypter := domain.NewProjectCrypter([32]byte{1}, kid, "proj_1")

	t.Run("decrypts a token sealed by a stored key", func(t *testing.T) {
		t.Parallel()
		sealed, err := (&domain.Token{ProjectID: "proj_1", Type: domain.TokenTypePersonalAccessToken}).JWE(crypter)
		require.NoError(t, err)

		got, err := domain.ParseAndValidateToken(t.Context(), sealed,
			func(_ context.Context, keyID string, algorithm jose.ContentEncryption) (op.Decrypter, error) {
				require.Equal(t, kid, keyID)
				require.Equal(t, jose.A256GCM, algorithm)
				return crypter, nil
			})
		require.NoError(t, err)
		require.Equal(t, "proj_1", got.ProjectID)
	})

	t.Run("refuses a token that names no project for a project of a cell", func(t *testing.T) {
		t.Parallel()
		// Sealed by the same key, without the header: what a token sealed
		// before ADR 103 looked like. Only such a release's projects, whose
		// ids name no cell, hold one.
		headerless := op.NewAES256GCMCrypto([32]byte{1}, kid)
		sealed, err := (&domain.Token{ProjectID: "proj_eu1_01JAAAAAAAAAAAAAAAAAAAAAAA", Type: domain.TokenTypeProjectToken}).JWE(headerless)
		require.NoError(t, err)
		_, err = domain.ParseAndValidateToken(t.Context(), sealed,
			func(context.Context, string, jose.ContentEncryption) (op.Decrypter, error) { return headerless, nil })
		require.ErrorIs(t, err, domain.ErrInvalidToken())
	})

	t.Run("reads a token that names no project for a project created before cells", func(t *testing.T) {
		t.Parallel()
		const legacy = "proj_01JAAAAAAAAAAAAAAAAAAAAAAA"
		headerless := op.NewAES256GCMCrypto([32]byte{1}, kid)
		sealed, err := (&domain.Token{ProjectID: legacy, Type: domain.TokenTypeProjectToken}).JWE(headerless)
		require.NoError(t, err)
		got, err := domain.ParseAndValidateToken(t.Context(), sealed,
			func(context.Context, string, jose.ContentEncryption) (op.Decrypter, error) { return headerless, nil })
		require.NoError(t, err)
		require.Equal(t, legacy, got.ProjectID)
	})

	t.Run("refuses a token whose header names another project than its payload", func(t *testing.T) {
		t.Parallel()
		sealed, err := (&domain.Token{ProjectID: "proj_2", Type: domain.TokenTypeProjectToken}).JWE(crypter)
		require.NoError(t, err)
		_, err = domain.ParseAndValidateToken(t.Context(), sealed,
			func(context.Context, string, jose.ContentEncryption) (op.Decrypter, error) { return crypter, nil })
		require.ErrorIs(t, err, domain.ErrInvalidToken())
	})

	t.Run("a secret of a cell's project carries its cell and opens", func(t *testing.T) {
		t.Parallel()
		const project = "proj_us1_01JAAAAAAAAAAAAAAAAAAAAAAA"
		cellCrypter := domain.NewProjectCrypter([32]byte{1}, kid, project)
		for _, typ := range []domain.TokenType{domain.TokenTypeProjectToken, domain.TokenTypeProjectPreview} {
			sealed, err := (&domain.Token{ProjectID: project, Type: typ}).JWE(cellCrypter)
			require.NoError(t, err)
			require.True(t, strings.HasPrefix(sealed, "zs_us1_eyJ"), "%s: %s", typ, sealed)
			got, err := domain.ParseAndValidateToken(t.Context(), sealed,
				func(context.Context, string, jose.ContentEncryption) (op.Decrypter, error) { return cellCrypter, nil })
			require.NoError(t, err)
			require.Equal(t, project, got.ProjectID)

			// The same secret without its prefix, as one minted before it.
			_, unprefixed, _ := domain.SplitCellSecret(sealed)
			_, err = domain.ParseAndValidateToken(t.Context(), unprefixed,
				func(context.Context, string, jose.ContentEncryption) (op.Decrypter, error) { return cellCrypter, nil })
			require.NoError(t, err)
		}
	})

	t.Run("only secrets of a cell's project carry a prefix", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			project string
			typ     domain.TokenType
		}{
			{"proj_us1_01JAAAAAAAAAAAAAAAAAAAAAAA", domain.TokenTypeSessionToken},
			{"proj_us1_01JAAAAAAAAAAAAAAAAAAAAAAA", domain.TokenTypePersonalAccessToken},
			{"proj_platform", domain.TokenTypeProjectToken},
			{"proj_1", domain.TokenTypeProjectPreview},
			{"proj_" + domain.DefaultCellID + "_01JAAAAAAAAAAAAAAAAAAAAAAA", domain.TokenTypeProjectToken},
		} {
			sealed, err := (&domain.Token{ProjectID: tc.project, Type: tc.typ}).JWE(domain.NewProjectCrypter([32]byte{1}, kid, tc.project))
			require.NoError(t, err)
			require.True(t, strings.HasPrefix(sealed, "eyJ"), "%s of %s: %s", tc.typ, tc.project, sealed)
		}
	})

	t.Run("refuses a prefix that names another cell without looking up a key", func(t *testing.T) {
		t.Parallel()
		const project = "proj_us1_01JAAAAAAAAAAAAAAAAAAAAAAA"
		sealed, err := (&domain.Token{ProjectID: project, Type: domain.TokenTypeProjectToken}).JWE(domain.NewProjectCrypter([32]byte{1}, kid, project))
		require.NoError(t, err)
		_, rest, _ := domain.SplitCellSecret(sealed)
		for _, forged := range []string{"zs_eu1_" + rest, "zs_US1_" + rest, "zs_us1" + rest} {
			_, err = domain.ParseAndValidateToken(t.Context(), forged,
				func(context.Context, string, jose.ContentEncryption) (op.Decrypter, error) {
					t.Errorf("the key lookup must not see %q", forged[:8])
					return nil, domain.ErrInternal(nil)
				})
			require.ErrorIs(t, err, domain.ErrInvalidToken(), forged[:8])
		}
	})

	t.Run("refuses a prefix on a token that is no secret", func(t *testing.T) {
		t.Parallel()
		const project = "proj_us1_01JAAAAAAAAAAAAAAAAAAAAAAA"
		cellCrypter := domain.NewProjectCrypter([32]byte{1}, kid, project)
		sealed, err := (&domain.Token{ProjectID: project, Type: domain.TokenTypeSessionToken}).JWE(cellCrypter)
		require.NoError(t, err)
		_, err = domain.ParseAndValidateToken(t.Context(), "zs_us1_"+sealed,
			func(context.Context, string, jose.ContentEncryption) (op.Decrypter, error) { return cellCrypter, nil })
		require.ErrorIs(t, err, domain.ErrInvalidToken())
	})

	for _, tc := range storedKeyHeaderRefusals {
		t.Run("refuses "+tc.name+" without looking up a key", func(t *testing.T) {
			t.Parallel()
			_, err := domain.ParseAndValidateToken(t.Context(), jweWithHeader(tc.header),
				func(context.Context, string, jose.ContentEncryption) (op.Decrypter, error) {
					t.Error("the key lookup must not see a refused header")
					return nil, domain.ErrInternal(nil)
				})
			require.ErrorIs(t, err, domain.ErrInvalidToken())
		})
	}
}
