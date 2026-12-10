package domain

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/nextgen/internal/crypto"
)

const (
	PrefixSigningKey ResourcePrefix = "sig_key"
)

func ErrSigningKeyNotFound() Error {
	return newError(PrefixSigningKey.ErrorCodePrefix("not_found"), "signing key not found", nil, nil)
}

type SigningKeyPurpose string

const (
	SigningKeyPurposeToken SigningKeyPurpose = "token"
)

type SigningKey struct {
	ID        string
	ProjectID string
	Purpose   SigningKeyPurpose
	Key       string
	// PublicJWK is the key's public half as a JSON Web Key without its id,
	// stored in the clear beside the sealed seed (D95): whatever reads the
	// row verifies a signature without a key to unseal the seed with, so a
	// cell checks the platform's access tokens in its copy of the control
	// plane's database. Empty on a key stored before D95 until the server
	// fills it in (KeyService.FillPublicSigningKeys).
	PublicJWK   string
	Algorithm   jose.SignatureAlgorithm
	State       KeyState
	CreatedAt   time.Time
	ActivatedAt *time.Time
	RetiredAt   *time.Time
}

func NewSigningKey(
	projectID string,
	purpose SigningKeyPurpose,
	algorithm jose.SignatureAlgorithm,
	kek crypto.Crypter,
) (*SigningKey, error) {
	seed := make([]byte, ed25519.SeedSize)
	_, err := rand.Read(seed)
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to generate new signing key")
	}

	encryptedKey, err := kek.Encrypt(string(seed))
	if err != nil {
		return nil, ErrInternal(err).WithMessage("failed to encrypt signing key")
	}
	public, err := publicJWK(ed25519.NewKeyFromSeed(seed), algorithm)
	if err != nil {
		return nil, err
	}

	return &SigningKey{
		ProjectID: projectID,
		Key:       encryptedKey,
		PublicJWK: public,
		Algorithm: algorithm,
		State:     KeyStateNotActiveYet,
		Purpose:   purpose,
	}, nil
}

// publicJWK spells private's public half as PublicJWK keeps it.
func publicJWK(private ed25519.PrivateKey, algorithm jose.SignatureAlgorithm) (string, error) {
	raw, err := (&jose.JSONWebKey{Key: private.Public(), Algorithm: string(algorithm), Use: "sig"}).MarshalJSON()
	if err != nil {
		return "", ErrInternal(err).WithMessage("failed to encode the public half of a signing key")
	}
	return string(raw), nil
}

// FillPublicJWK sets PublicJWK from the seed kek unseals, for a key stored
// before D95.
func (k *SigningKey) FillPublicJWK(kek crypto.Crypter) error {
	private, err := k.privateKey(kek)
	if err != nil {
		return err
	}
	public, err := publicJWK(private, k.Algorithm)
	if err != nil {
		return err
	}
	k.PublicJWK = public
	return nil
}

// StoredPublicKey is the key's public half read from PublicJWK, with no key
// to unseal anything; ok is false on a key whose PublicJWK is not filled in.
func (k *SigningKey) StoredPublicKey() (_ jose.JSONWebKey, ok bool, err error) {
	if k.PublicJWK == "" {
		return jose.JSONWebKey{}, false, nil
	}
	var jwk jose.JSONWebKey
	if err := jwk.UnmarshalJSON([]byte(k.PublicJWK)); err != nil {
		return jose.JSONWebKey{}, false, ErrInternal(err).WithMessage("failed to read the public half of a signing key")
	}
	if !jwk.IsPublic() {
		return jose.JSONWebKey{}, false, ErrInternal(nil).WithMessage("a signing key's stored public half is not public")
	}
	jwk.KeyID = k.ID
	jwk.Algorithm = string(k.Algorithm)
	jwk.Use = "sig"
	return jwk, true, nil
}

func (k *SigningKey) Activate(currentKey *SigningKey) {
	now := time.Now().UTC()
	if currentKey != nil {
		currentKey.State = KeyStateExpired
		currentKey.RetiredAt = new(now)
	}
	k.State = KeyStateActive
	k.ActivatedAt = new(now)
}

func (k *SigningKey) IsActive() bool {
	return k.State == KeyStateActive
}
func (k *SigningKey) IsRemoved() bool {
	return k.State == KeyStateRemoved
}

// Signer signs with the key, decrypted by kek. opts may be nil; its headers
// are added to every signature's protected header.
func (k *SigningKey) Signer(kek crypto.Crypter, opts *jose.SignerOptions) (jose.Signer, error) {
	private, err := k.privateKey(kek)
	if err != nil {
		return nil, err
	}
	return jose.NewSigner(
		jose.SigningKey{
			Algorithm: k.Algorithm,
			Key: &jose.JSONWebKey{
				Key:   private,
				KeyID: k.ID,
			},
		},
		opts,
	)
}

func (k *SigningKey) PublicKey(kek crypto.Crypter) (jose.JSONWebKey, error) {
	private, err := k.privateKey(kek)
	if err != nil {
		return jose.JSONWebKey{}, err
	}
	return jose.JSONWebKey{
		Key:       private.Public(),
		KeyID:     k.ID,
		Algorithm: string(k.Algorithm),
		Use:       "sig",
	}, nil
}

func (k *SigningKey) privateKey(kek crypto.Crypter) (ed25519.PrivateKey, error) {
	decrypted, err := kek.Decrypt(k.Key)
	if err != nil {
		return nil, ErrDecryptionFailed(err)
	}
	if len(decrypted) != ed25519.SeedSize {
		return nil, ErrDecryptionFailed(nil).WithDetails(fmt.Sprintf("signing key seed is not %d bytes", ed25519.SeedSize))
	}
	return ed25519.NewKeyFromSeed([]byte(decrypted)), nil
}

type SigningKeyField uint8

const (
	SigningKeyFieldUnspecified SigningKeyField = iota
	SigningKeyFieldID
	SigningKeyFieldProjectID
	SigningKeyFieldKey
	SigningKeyFieldAlgorithm
	SigningKeyFieldState
	SigningKeyFieldCreatedAt
	SigningKeyFieldActivatedAt
	SigningKeyFieldRetiredAt
	SigningKeyFieldPurpose
)
