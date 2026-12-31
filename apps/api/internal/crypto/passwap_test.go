package crypto

import (
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/passwap/argon2"
	"github.com/zitadel/passwap/bcrypt"
	"github.com/zitadel/passwap/drupal7"
	"github.com/zitadel/passwap/md5"
	"github.com/zitadel/passwap/md5salted"
	"github.com/zitadel/passwap/pbkdf2"
	"github.com/zitadel/passwap/scrypt"
	"github.com/zitadel/passwap/sha2"
)

func TestPasswordHasher_EncodingSupported(t *testing.T) {
	tests := []struct {
		name        string
		encodedHash string
		want        bool
	}{
		{
			name:        "empty string, false",
			encodedHash: "",
			want:        false,
		},
		{
			name:        "scrypt, false",
			encodedHash: "$scrypt$ln=16,r=8,p=1$cmFuZG9tc2FsdGlzaGFyZA$Rh+NnJNo1I6nRwaNqbDm6kmADswD1+7FTKZ7Ln9D8nQ",
			want:        false,
		},
		{
			name:        "bcrypt, true",
			encodedHash: "$2y$12$hXUrnqdq1RIIYZ2HPytIIe5lXdIvbhqrTvdPsSF7o.jFh817Z6lwm",
			want:        true,
		},
		{
			name:        "argo2i, true",
			encodedHash: "$argon2i$v=19$m=4096,t=3,p=1$cmFuZG9tc2FsdGlzaGFyZA$YMvo8AUoNtnKYGqeODruCjHdiEbl1pKL2MsYy9VgU/E",
			want:        true,
		},
		{
			name:        "argo2id, true",
			encodedHash: "$argon2d$v=19$m=4096,t=3,p=1$cmFuZG9tc2FsdGlzaGFyZA$CB0Du96aj3fQVcVSqb0LIA6Z6fpStjzjVkaC3RlpK9A",
			want:        true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &PasswapHasher{
				prefixes: []string{bcrypt.Prefix, argon2.Prefix},
			}
			got := h.EncodingSupported(tt.encodedHash)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPasswordHashConfig_PasswordHasher(t *testing.T) {
	type fields struct {
		Verifiers []HashName
		Hasher    HasherConfig
	}
	tests := []struct {
		name         string
		fields       fields
		wantPrefixes []string
		wantErr      bool
	}{
		{
			name: "invalid verifier",
			fields: fields{
				Verifiers: []HashName{
					HashNameArgon2,
					HashNameBcrypt,
					HashNameMd5,
					HashNameMd5Salted,
					HashNamePHPass,
					HashNameScrypt,
					HashNameSha2,
					"foobar",
				},
				Hasher: HasherConfig{
					Algorithm: HashNameBcrypt,
					Params: map[string]any{
						"cost": 5,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "invalid hasher",
			fields: fields{
				Verifiers: []HashName{
					HashNameArgon2,
					HashNameBcrypt,
					HashNameMd5,
					HashNameScrypt,
				},
				Hasher: HasherConfig{
					Algorithm: "foobar",
					Params: map[string]any{
						"cost": 5,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "missing algorithm",
			fields: fields{
				Hasher: HasherConfig{},
			},
			wantErr: true,
		},
		{
			name: "invalid md5",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameMd5,
				},
			},
			wantErr: true,
		},
		{
			name: "invalid md5plain",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameMd5Plain,
				},
			},
			wantErr: true,
		},
		{
			name: "invalid md5salted",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameMd5Salted,
				},
			},
			wantErr: true,
		},
		{
			name: "invalid phpass",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNamePHPass,
				},
			},
			wantErr: true,
		},
		{
			name: "invalid argon2",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameArgon2,
					Params: map[string]any{
						"time":    3,
						"memory":  32768,
						"threads": 4,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "argon2i, error",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameArgon2i,
					Params: map[string]any{
						"time":    3,
						"threads": 4,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "argon2i, ok",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameArgon2i,
					Params: map[string]any{
						"time":    3,
						"memory":  32768,
						"threads": 4,
					},
				},
				Verifiers: []HashName{HashNameBcrypt, HashNameMd5, HashNameScrypt, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{argon2.Prefix, bcrypt.Prefix, md5.Prefix, scrypt.Prefix, scrypt.Prefix_Linux, md5salted.Prefix},
		},
		{
			name: "argon2id, error",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameArgon2id,
					Params: map[string]any{
						"time":    3,
						"threads": 4,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "argon2id, ok",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameArgon2id,
					Params: map[string]any{
						"time":    3,
						"memory":  32768,
						"threads": 4,
					},
				},
				Verifiers: []HashName{HashNameBcrypt, HashNameMd5, HashNameScrypt, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{argon2.Prefix, bcrypt.Prefix, md5.Prefix, scrypt.Prefix, scrypt.Prefix_Linux, md5salted.Prefix},
		},
		{
			name: "bcrypt, error",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameBcrypt,
					Params: map[string]any{
						"foo": 3,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "bcrypt, ok",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameBcrypt,
					Params: map[string]any{
						"cost": 3,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameMd5, HashNameScrypt, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{bcrypt.Prefix, argon2.Prefix, md5.Prefix, scrypt.Prefix, scrypt.Prefix_Linux, md5salted.Prefix},
		},
		{
			name: "drupal7 verifier",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameBcrypt,
					Params: map[string]any{
						"cost": 3,
					},
				},
				Verifiers: []HashName{HashNameDrupal7},
			},
			wantPrefixes: []string{bcrypt.Prefix, drupal7.Identifier},
		},
		{
			name: "scrypt, error",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameScrypt,
					Params: map[string]any{
						"cost": "bar",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "scrypt, ok",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameScrypt,
					Params: map[string]any{
						"cost": 3,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{scrypt.Prefix, scrypt.Prefix_Linux, argon2.Prefix, bcrypt.Prefix, md5.Prefix, md5salted.Prefix},
		},
		{
			name: "pbkdf2, parse error",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNamePBKDF2,
					Params: map[string]any{
						"cost": "bar",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "pbkdf2, hash mode error",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNamePBKDF2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   "foo",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "pbkdf2, sha1",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNamePBKDF2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   HashModeSHA1,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{pbkdf2.Prefix, argon2.Prefix, bcrypt.Prefix, md5.Prefix, md5salted.Prefix},
		},
		{
			name: "pbkdf2, sha224",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNamePBKDF2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   HashModeSHA224,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{pbkdf2.Prefix, argon2.Prefix, bcrypt.Prefix, md5.Prefix, md5salted.Prefix},
		},
		{
			name: "pbkdf2, sha256",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNamePBKDF2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   HashModeSHA256,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{pbkdf2.Prefix, argon2.Prefix, bcrypt.Prefix, md5.Prefix, md5salted.Prefix},
		},
		{
			name: "pbkdf2, sha384",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNamePBKDF2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   HashModeSHA384,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{pbkdf2.Prefix, argon2.Prefix, bcrypt.Prefix, md5.Prefix, md5salted.Prefix},
		},
		{
			name: "pbkdf2, sha512",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNamePBKDF2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   HashModeSHA512,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5, HashNameMd5Plain, HashNameMd5Salted},
			},
			wantPrefixes: []string{pbkdf2.Prefix, argon2.Prefix, bcrypt.Prefix, md5.Prefix, md5salted.Prefix},
		},
		{
			name: "sha2, parse error",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameSha2,
					Params: map[string]any{
						"cost": "bar",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "pbkdf2, hash mode error",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameSha2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   "foo",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "sha2, sha256",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameSha2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   HashModeSHA256,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5, HashNameMd5Plain},
			},
			wantPrefixes: []string{sha2.Sha256Identifier, sha2.Sha512Identifier, argon2.Prefix, bcrypt.Prefix, md5.Prefix},
		},
		{
			name: "sha2, sha512",
			fields: fields{
				Hasher: HasherConfig{
					Algorithm: HashNameSha2,
					Params: map[string]any{
						"Rounds": 12,
						"Hash":   HashModeSHA512,
					},
				},
				Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5, HashNameMd5Plain},
			},
			wantPrefixes: []string{sha2.Sha256Identifier, sha2.Sha512Identifier, argon2.Prefix, bcrypt.Prefix, md5.Prefix},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &HashConfig{
				Verifiers: tt.fields.Verifiers,
				Hasher:    tt.fields.Hasher,
			}
			got, err := c.NewHasher()
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tt.wantPrefixes != nil {
				require.NotNil(t, got)
				assert.Equal(t, tt.wantPrefixes, got.prefixes)
				encoded, err := got.Hash(t.Context(), "password")
				require.NoError(t, err)
				assert.NotEmpty(t, encoded)
			}
		})
	}
}

// TestPasswordHasher_Argon2idRehashesBcrypt verifies the ADR 029 default:
// new passwords hash with argon2id, while pre-existing bcrypt hashes still
// verify and are transparently rehashed to argon2id on the next verification.
func TestPasswordHasher_Argon2idRehashesBcrypt(t *testing.T) {
	const password = "Passw0rd!"

	// A hasher configured with argon2id as the target hasher and bcrypt as a legacy verifier.
	cfg := &HashConfig{
		Verifiers: []HashName{HashNameBcrypt},
		Hasher: HasherConfig{
			Algorithm: HashNameArgon2id,
			Params: map[string]any{
				"time":    3,
				"memory":  64 * 1024,
				"threads": 4,
			},
		},
		Limits: HashLimitsConfig{
			Bcrypt: BcryptLimitsConfig{MinCost: 10, MaxCost: 16},
		},
	}
	hasher, err := cfg.NewHasher()
	require.NoError(t, err)

	// New passwords are hashed with argon2id.
	fresh, err := hasher.Hash(t.Context(), password)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(fresh, argon2.Prefix), "new hash should use argon2id, got %q", fresh)

	// Simulate a pre-existing bcrypt hash (e.g. migrated from a bcrypt default).
	legacy, err := bcrypt.New(10, nil).Hash(password)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(legacy, bcrypt.Prefix))

	// The legacy bcrypt hash still verifies...
	updated, err := hasher.VerifyAndRehash(t.Context(), legacy, password)
	require.NoError(t, err)
	// ...and passwap returns a rehashed argon2id encoding to persist.
	require.NotEmpty(t, updated, "expected a rehash to be returned for a legacy bcrypt hash")
	assert.True(t, strings.HasPrefix(updated, argon2.Prefix), "rehash should be argon2id, got %q", updated)

	// A wrong password against the legacy hash still fails.
	_, err = hasher.VerifyAndRehash(t.Context(), legacy, "wrong")
	assert.ErrorIs(t, err, ErrHashMismatch)

	// Verifying an already-argon2id hash needs no rehash.
	updated, err = hasher.VerifyAndRehash(t.Context(), fresh, password)
	require.NoError(t, err)
	assert.Empty(t, updated, "argon2id hash at target params should not be rehashed")

	// An argon2id hash at other params is rehashed to the target params.
	outdated, err := argon2.NewArgon2id(argon2.Params{Time: 1, Memory: 32 * 1024, Threads: 1, KeyLen: 32, SaltLen: 16}, nil).Hash(password)
	require.NoError(t, err)
	updated, err = hasher.VerifyAndRehash(t.Context(), outdated, password)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(updated, argon2.Prefix), "rehash should be argon2id, got %q", updated)
	again, err := hasher.VerifyAndRehash(t.Context(), updated, password)
	require.NoError(t, err)
	assert.Empty(t, again, "the rehash should be written at the target params")
}

// A stored hash above the limits is refused before it costs anything. A
// cheaper one than they allow is verified and replaced.
func TestPasswapHasher_StoredHashOutsideTheLimits(t *testing.T) {
	const password = "Passw0rd!"
	hasher, err := (&HashConfig{
		Verifiers: []HashName{HashNameArgon2, HashNameScrypt},
		Hasher:    HasherConfig{Algorithm: HashNameBcrypt, Params: map[string]any{"cost": 5}},
		Limits: HashLimitsConfig{ // none for argon2
			Bcrypt: BcryptLimitsConfig{MinCost: 5, MaxCost: 6},
			Scrypt: ScryptLimitsConfig{MinLN: 5, MaxLN: 6, MinR: 8, MaxR: 8, MinP: 1, MaxP: 1},
		},
	}).NewHasher()
	require.NoError(t, err)
	stored := func(h interface{ Hash(string) (string, error) }) string {
		encoded, err := h.Hash(password)
		require.NoError(t, err)
		return encoded
	}

	for encoded, want := range map[string]string{
		stored(bcrypt.New(7, nil)): "bcrypt cost is 7, above the maximum of 6",
		// One parameter below its limit and a later one above.
		stored(scrypt.New(scrypt.Params{LN: 4, R: 8, P: 2, KeyLen: 32, SaltLen: 16}, nil)): "scrypt P is 2, above the maximum of 1",
	} {
		err := hasher.VerifyHash(t.Context(), encoded, password)
		assert.ErrorIs(t, err, ErrBoundsError)
		assert.ErrorContains(t, err, want)
		_, err = hasher.VerifyAndRehash(t.Context(), encoded, password)
		assert.ErrorIs(t, err, ErrBoundsError)
	}

	for name, encoded := range map[string]string{
		"at the limit":                  stored(bcrypt.New(6, nil)),
		"below the limits":              stored(bcrypt.New(4, nil)),
		"one parameter below its limit": stored(scrypt.New(scrypt.Params{LN: 4, R: 8, P: 1, KeyLen: 32, SaltLen: 16}, nil)),
		"no limit set":                  stored(argon2.NewArgon2id(argon2.Params{Time: 1, Memory: 8 * 1024, Threads: 1, KeyLen: 32, SaltLen: 16}, nil)),
	} {
		assert.NoError(t, hasher.VerifyHash(t.Context(), encoded, password), name)
		updated, err := hasher.VerifyAndRehash(t.Context(), encoded, password)
		assert.NoError(t, err, name)
		assert.NotEmpty(t, updated, name)
	}
}

func TestPasswapHasher_PasswordTooLongToCheck(t *testing.T) {
	hasher, err := (&HashConfig{
		Verifiers: []HashName{HashNameSha2},
		Hasher:    HasherConfig{Algorithm: HashNameBcrypt, Params: map[string]any{"cost": 4}},
	}).NewHasher()
	require.NoError(t, err)

	for length, want := range map[int]error{64: nil, MaxPasswordBytes + 1: ErrHashMismatch} {
		password := strings.Repeat("p", length)
		encoded, err := sha2.New256(1000, nil).Hash(password)
		require.NoError(t, err)

		assert.ErrorIs(t, hasher.VerifyHash(t.Context(), encoded, password), want, length)
		_, err = hasher.VerifyAndRehash(t.Context(), encoded, password)
		assert.ErrorIs(t, err, want, length)
	}
}

func TestHashConfig_NewHasherFactory_HasherAboveTheLimits(t *testing.T) {
	limits := HashLimitsConfig{Bcrypt: BcryptLimitsConfig{MinCost: 5, MaxCost: 6}}
	for _, tt := range []struct {
		algorithm HashName
		params    map[string]any
		want      string
	}{
		{HashNameBcrypt, map[string]any{"cost": 4}, ""}, // cheaper than a project may choose
		{HashNameBcrypt, map[string]any{"cost": 6}, ""},
		{HashNameBcrypt, map[string]any{"cost": 7}, "bcrypt cost is 7, above the maximum of 6"},
		// Without a configured maximum the library's own holds.
		{HashNameArgon2id, map[string]any{"time": 10, "memory": 512 * 1024, "threads": 16}, ""},
		{HashNameArgon2id, map[string]any{"time": 11, "memory": 512 * 1024, "threads": 16}, "argon2id time is 11, above the maximum of 10"},
		{HashNameArgon2id, map[string]any{"time": 10, "memory": 512*1024 + 1, "threads": 16}, "argon2id memory is 524289, above the maximum of 524288"},
		{HashNameArgon2id, map[string]any{"time": 10, "memory": 512 * 1024, "threads": 17}, "argon2id threads is 17, above the maximum of 16"},
		{HashNameScrypt, map[string]any{"cost": 20}, ""},
		{HashNameScrypt, map[string]any{"cost": 21}, "scrypt cost is 21, above the maximum of 20"},
		{HashNamePBKDF2, map[string]any{"rounds": 10_000_000, "hash": "sha256"}, ""},
		{HashNamePBKDF2, map[string]any{"rounds": 10_000_001, "hash": "sha256"}, "pbkdf2 rounds is 10000001, above the maximum of 10000000"},
		{HashNameSha2, map[string]any{"rounds": 999_999_999, "hash": "sha256"}, ""},
		{HashNameSha2, map[string]any{"rounds": 999_999_999, "hash": "sha512"}, ""},
	} {
		_, err := (&HashConfig{
			Hasher: HasherConfig{Algorithm: tt.algorithm, Params: tt.params},
			Limits: limits,
		}).NewHasherFactory()
		if tt.want == "" {
			assert.NoError(t, err, "%s %v", tt.algorithm, tt.params)
			continue
		}
		assert.ErrorIs(t, err, ErrBoundsError)
		assert.ErrorContains(t, err, tt.want)
	}
}

// Asked for less than its minimum, the library writes its default or its
// minimum instead, and that has to be within the limits too.
func TestHashConfig_NewHasherFactory_HasherWritesAboveTheLimits(t *testing.T) {
	limits := HashLimitsConfig{
		Bcrypt: BcryptLimitsConfig{MaxCost: 9},
		Sha2:   Sha2LimitsConfig{MaxSha256Rounds: 4_999, MaxSha512Rounds: 999},
	}
	for want, hasher := range map[string]HasherConfig{
		"bcrypt cost is 10, above the maximum of 9":      {Algorithm: HashNameBcrypt, Params: map[string]any{"cost": 0}},
		"sha2 rounds is 5000, above the maximum of 4999": {Algorithm: HashNameSha2, Params: map[string]any{"rounds": 0, "hash": "sha256"}},
		"sha2 rounds is 1000, above the maximum of 999":  {Algorithm: HashNameSha2, Params: map[string]any{"rounds": 1, "hash": "sha512"}},
	} {
		_, err := (&HashConfig{Hasher: hasher, Limits: limits}).NewHasherFactory()
		assert.ErrorIs(t, err, ErrBoundsError)
		assert.ErrorContains(t, err, want)
	}
}

func TestHasher_ValidateEncodedHash(t *testing.T) {
	cfg := &HashConfig{
		Hasher: HasherConfig{
			Algorithm: HashNameBcrypt,
			Params: map[string]any{
				"cost": 12,
			},
		},
		Limits: HashLimitsConfig{
			Bcrypt: BcryptLimitsConfig{MinCost: 10, MaxCost: 16},
		},
	}
	hasher, err := cfg.NewHasher()
	require.NoError(t, err)

	tests := []struct {
		name    string
		hash    string
		wantErr error
	}{
		{
			name: "valid hash, ok",
			hash: func() string {
				valid, err := hasher.Hash(t.Context(), "password")
				require.NoError(t, err)
				return valid
			}(),
			wantErr: nil,
		},
		{
			name:    "out of upper limit, bounds error",
			hash:    "$2a$31$aaaaaaaaaaaaaaaaaaaaaa$aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			wantErr: ErrBoundsError,
		},
		{
			name:    "invalid hash, invalid error",
			hash:    "$unknown$hash",
			wantErr: ErrInvalidHash,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err = hasher.ValidateHash(tt.hash)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestHasherConfig_decodeParams(t *testing.T) {
	type dst struct {
		A int
		B uint32
	}
	tests := []struct {
		name    string
		params  map[string]any
		want    dst
		wantErr bool
	}{
		{
			name: "unused",
			params: map[string]any{
				"a": 1,
				"b": 2,
				"c": 3,
			},
			want: dst{
				A: 1,
				B: 2,
			},
		},
		{
			name: "unset",
			params: map[string]any{
				"a": 1,
			},
			wantErr: true,
		},
		{
			name: "wrong type",
			params: map[string]any{
				"a": 1,
				"b": "2",
			},
			want: dst{
				A: 1,
				B: 2,
			},
			wantErr: false, // https://github.com/zitadel/zitadel/issues/6913
		},
		{
			name: "ok",
			params: map[string]any{
				"a": 1,
				"b": 2,
			},
			want: dst{
				A: 1,
				B: 2,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &HasherConfig{
				Params: tt.params,
			}
			var got dst
			err := c.decodeParams(&got)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHasherConfig_argon2Params(t *testing.T) {
	type fields struct {
		Params map[string]any
	}
	type args struct {
		p argon2.Params
	}
	tests := []struct {
		name    string
		fields  fields
		args    args
		want    argon2.Params
		wantErr bool
	}{
		{
			name: "decode error",
			fields: fields{
				Params: map[string]any{
					"foo": "bar",
				},
			},
			args: args{
				p: argon2.RecommendedIDParams,
			},
			wantErr: true,
		},
		{
			name: "ok",
			fields: fields{
				Params: map[string]any{
					"time":    2,
					"memory":  256,
					"threads": 8,
				},
			},
			args: args{
				p: argon2.RecommendedIDParams,
			},
			want: argon2.Params{
				Time:    2,
				Memory:  256,
				Threads: 8,
				KeyLen:  32,
				SaltLen: 16,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &HasherConfig{
				Params: tt.fields.Params,
			}
			got, err := c.argon2Params(tt.args.p)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHasherConfig_bcryptCost(t *testing.T) {
	type fields struct {
		Params map[string]any
	}
	tests := []struct {
		name    string
		fields  fields
		want    int
		wantErr bool
	}{
		{
			name: "decode error",
			fields: fields{
				Params: map[string]any{
					"foo": "bar",
				},
			},
			wantErr: true,
		},
		{
			name: "ok",
			fields: fields{
				Params: map[string]any{
					"cost": 12,
				},
			},
			want: 12,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &HasherConfig{
				Params: tt.fields.Params,
			}
			got, err := c.bcryptCost()
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHasherConfig_scryptParams(t *testing.T) {
	type fields struct {
		Params map[string]any
	}
	tests := []struct {
		name    string
		fields  fields
		want    scrypt.Params
		wantErr bool
	}{
		{
			name: "decode error",
			fields: fields{
				Params: map[string]any{
					"foo": "bar",
				},
			},
			wantErr: true,
		},
		{
			name: "ok",
			fields: fields{
				Params: map[string]any{
					"cost": 2,
				},
			},
			want: scrypt.Params{
				LN:      2,
				R:       8,
				P:       1,
				KeyLen:  32,
				SaltLen: 16,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &HasherConfig{
				Params: tt.fields.Params,
			}
			got, err := c.scryptParams()
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHasherConfig_pbkdf2Params(t *testing.T) {
	type fields struct {
		Params map[string]any
	}
	tests := []struct {
		name     string
		fields   fields
		wantP    pbkdf2.Params
		wantHash HashMode
		wantErr  bool
	}{
		{
			name: "decode error",
			fields: fields{
				Params: map[string]any{
					"foo": "bar",
				},
			},
			wantErr: true,
		},
		{
			name: "sha1",
			fields: fields{
				Params: map[string]any{
					"Rounds": 12,
					"Hash":   "sha1",
				},
			},
			wantP: pbkdf2.Params{
				Rounds:  12,
				KeyLen:  sha1.Size,
				SaltLen: 16,
			},
			wantHash: HashModeSHA1,
		},
		{
			name: "sha224",
			fields: fields{
				Params: map[string]any{
					"Rounds": 12,
					"Hash":   "sha224",
				},
			},
			wantP: pbkdf2.Params{
				Rounds:  12,
				KeyLen:  sha256.Size224,
				SaltLen: 16,
			},
			wantHash: HashModeSHA224,
		},
		{
			name: "sha256",
			fields: fields{
				Params: map[string]any{
					"Rounds": 12,
					"Hash":   "sha256",
				},
			},
			wantP: pbkdf2.Params{
				Rounds:  12,
				KeyLen:  sha256.Size,
				SaltLen: 16,
			},
			wantHash: HashModeSHA256,
		},
		{
			name: "sha384",
			fields: fields{
				Params: map[string]any{
					"Rounds": 12,
					"Hash":   "sha384",
				},
			},
			wantP: pbkdf2.Params{
				Rounds:  12,
				KeyLen:  sha512.Size384,
				SaltLen: 16,
			},
			wantHash: HashModeSHA384,
		},
		{
			name: "sha512",
			fields: fields{
				Params: map[string]any{
					"Rounds": 12,
					"Hash":   "sha512",
				},
			},
			wantP: pbkdf2.Params{
				Rounds:  12,
				KeyLen:  sha512.Size,
				SaltLen: 16,
			},
			wantHash: HashModeSHA512,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &HasherConfig{
				Params: tt.fields.Params,
			}
			gotP, gotHash, err := c.pbkdf2Params()
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantP, gotP)
			assert.Equal(t, tt.wantHash, gotHash)
		})
	}
}

func TestHasherConfig_sha2Params(t *testing.T) {
	type fields struct {
		Params map[string]any
	}
	tests := []struct {
		name       string
		fields     fields
		want512    bool
		wantRounds int
		wantErr    bool
	}{
		{
			name: "decode error",
			fields: fields{
				Params: map[string]any{
					"foo": "bar",
				},
			},
			wantErr: true,
		},
		{
			name: "sha1",
			fields: fields{
				Params: map[string]any{
					"Rounds": 12,
					"Hash":   "sha1",
				},
			},
			wantErr: true,
		},
		{
			name: "sha224",
			fields: fields{
				Params: map[string]any{
					"Rounds": 12,
					"Hash":   "sha224",
				},
			},
			wantErr: true,
		},
		{
			name: "sha256",
			fields: fields{
				Params: map[string]any{
					"Rounds": 5000,
					"Hash":   "sha256",
				},
			},
			want512:    false,
			wantRounds: 5000,
		},
		{
			name: "sha384",
			fields: fields{
				Params: map[string]any{
					"Rounds": 12,
					"Hash":   "sha384",
				},
			},
			wantErr: true,
		},
		{
			name: "sha512",
			fields: fields{
				Params: map[string]any{
					"Rounds": 15000,
					"Hash":   "sha512",
				},
			},
			want512:    true,
			wantRounds: 15000,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &HasherConfig{
				Params: tt.fields.Params,
			}
			got512, gotRounds, err := c.sha2Params()
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want512, got512)
			assert.Equal(t, tt.wantRounds, gotRounds)
		})
	}
}

// A deployment configures one hashing method and a set of verifiers; a project
// may pick a different method, and the factory is what keeps the two apart --
// the verifier set travels with every hasher it builds, so nothing a project
// chooses can make an existing hash unreadable.
func TestHasherFactory(t *testing.T) {
	const password = "Passw0rd!"

	newFactory := func(t *testing.T) *HasherFactory {
		t.Helper()
		cfg := HashConfig{
			Verifiers: []HashName{HashNameArgon2, HashNameBcrypt, HashNameMd5},
			Hasher: HasherConfig{
				Algorithm: HashNameArgon2id,
				Params:    map[string]any{"Time": 1, "Memory": 32 * 1024, "Threads": 1},
			},
			Limits: HashLimitsConfig{
				Bcrypt: BcryptLimitsConfig{MinCost: 10, MaxCost: 14},
				Argon2: Argon2LimitsConfig{
					MinTime: 1, MaxTime: 8,
					MinMemory: 32 * 1024, MaxMemory: 256 * 1024,
					MinThreads: 1, MaxThreads: 8,
				},
			},
		}
		factory, err := cfg.NewHasherFactory()
		require.NoError(t, err)
		return factory
	}

	t.Run("the default is the configured hasher", func(t *testing.T) {
		encoded, err := newFactory(t).Default().Hash(t.Context(), password)
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(encoded, argon2.Prefix), "got %q", encoded)
	})

	t.Run("a built hasher writes with its own algorithm", func(t *testing.T) {
		factory := newFactory(t)
		hasher, err := factory.New(HasherConfig{
			Algorithm: HashNameBcrypt,
			Params:    map[string]any{"Cost": 12},
		})
		require.NoError(t, err)

		encoded, err := hasher.Hash(t.Context(), password)
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(encoded, bcrypt.Prefix), "got %q", encoded)
	})

	// The point of sharing one verifier set: a password written under one
	// project's method has to stay readable to the deployment, which is the
	// same thing as staying readable to every other project.
	t.Run("every hasher verifies what any other wrote", func(t *testing.T) {
		factory := newFactory(t)
		bcryptHasher, err := factory.New(HasherConfig{
			Algorithm: HashNameBcrypt,
			Params:    map[string]any{"Cost": 12},
		})
		require.NoError(t, err)

		writtenWithBcrypt, err := bcryptHasher.Hash(t.Context(), password)
		require.NoError(t, err)
		writtenWithArgon2, err := factory.Default().Hash(t.Context(), password)
		require.NoError(t, err)

		assert.NoError(t, factory.Default().VerifyHash(t.Context(), writtenWithBcrypt, password))
		assert.NoError(t, bcryptHasher.VerifyHash(t.Context(), writtenWithArgon2, password))

		// The default need not be a configured verifier, and passwords it wrote
		// still have to verify once a project picks another method.
		unlisted, err := (&HashConfig{
			Verifiers: []HashName{HashNameBcrypt},
			Hasher:    HasherConfig{Algorithm: HashNameArgon2id, Params: map[string]any{"Time": 1, "Memory": 32 * 1024, "Threads": 1}},
		}).NewHasherFactory()
		require.NoError(t, err)
		unlistedBcrypt, err := unlisted.New(HasherConfig{Algorithm: HashNameBcrypt, Params: map[string]any{"Cost": 10}})
		require.NoError(t, err)
		fromDefault, err := unlisted.Default().Hash(t.Context(), password)
		require.NoError(t, err)
		updated, err := unlistedBcrypt.VerifyAndRehash(t.Context(), fromDefault, password)
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(updated, bcrypt.Prefix), "got %q", updated)
		assert.True(t, unlistedBcrypt.EncodingSupported(fromDefault))
	})

	// A mismatch is told apart from a hash the verifier cannot read, so a
	// caller comparing against kept passwords can fail closed on the latter.
	t.Run("VerifyHash tells a mismatch from an unreadable hash", func(t *testing.T) {
		factory := newFactory(t)
		encoded, err := factory.Default().Hash(t.Context(), password)
		require.NoError(t, err)

		assert.ErrorIs(t, factory.Default().VerifyHash(t.Context(), encoded, password+"x"), ErrHashMismatch)
		err = factory.Default().VerifyHash(t.Context(), "$unknown$hash", password)
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrHashMismatch)
		err = factory.Default().VerifyHash(t.Context(), "$2a$10$short", password)
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrHashMismatch)
	})

	t.Run("Check refuses a method the deployment would not take back", func(t *testing.T) {
		factory := newFactory(t)

		tests := map[string]struct {
			cfg  HasherConfig
			want error
		}{
			"cost under the limit": {
				cfg:  HasherConfig{Algorithm: HashNameBcrypt, Params: map[string]any{"Cost": 4}},
				want: ErrBoundsError,
			},
			"cost over the limit": {
				cfg:  HasherConfig{Algorithm: HashNameBcrypt, Params: map[string]any{"Cost": 20}},
				want: ErrBoundsError,
			},
			"argon2 memory over the limit": {
				cfg: HasherConfig{
					Algorithm: HashNameArgon2id,
					Params:    map[string]any{"Time": 1, "Memory": 1024 * 1024, "Threads": 1},
				},
				want: ErrBoundsError,
			},
			// scrypt hashes fine, but this deployment configured no scrypt
			// verifier, so a password written with it could never be read back.
			"algorithm the deployment cannot verify": {
				cfg:  HasherConfig{Algorithm: HashNameScrypt, Params: map[string]any{"Cost": 15}},
				want: ErrAlgorithmNotSupported,
			},
		}
		for name, tc := range tests {
			t.Run(name, func(t *testing.T) {
				err := factory.Check(tc.cfg)
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.want)
			})
		}
	})

	t.Run("Check accepts a method inside the limits", func(t *testing.T) {
		factory := newFactory(t)
		assert.NoError(t, factory.Check(HasherConfig{
			Algorithm: HashNameBcrypt,
			Params:    map[string]any{"Cost": 12},
		}))
	})

	// An algorithm that only verifies has no hasher to build, whichever way it
	// is asked for.
	t.Run("refuses a verify-only algorithm", func(t *testing.T) {
		factory := newFactory(t)
		_, err := factory.New(HasherConfig{Algorithm: HashNameMd5})
		assert.Error(t, err)
		assert.Error(t, factory.Check(HasherConfig{Algorithm: HashNameMd5}))
	})

	// The deployment's own hasher is not held to the limits: those bound what
	// may be read in, and an operator who configures a cost is not asking to be
	// second-guessed by the bounds they also configured.
	t.Run("builds a default outside its own limits", func(t *testing.T) {
		cfg := HashConfig{
			Verifiers: []HashName{HashNameBcrypt},
			Hasher: HasherConfig{
				Algorithm: HashNameBcrypt,
				Params:    map[string]any{"Cost": 4},
			},
			Limits: HashLimitsConfig{Bcrypt: BcryptLimitsConfig{MinCost: 10, MaxCost: 14}},
		}
		factory, err := cfg.NewHasherFactory()
		require.NoError(t, err)
		encoded, err := factory.Default().Hash(t.Context(), password)
		require.NoError(t, err)
		assert.NotEmpty(t, encoded)
	})
}

func TestPasswapHasher_HashRejectsWhatBcryptCannotTake(t *testing.T) {
	config := &HashConfig{
		Verifiers: []HashName{HashNameArgon2},
		Hasher: HasherConfig{
			Algorithm: HashNameBcrypt,
			Params:    map[string]any{"cost": 4},
		},
	}
	h, err := config.NewHasher()
	require.NoError(t, err)

	_, err = h.Hash(t.Context(), strings.Repeat("a", 72))
	require.NoError(t, err, "72 bytes fit")

	_, err = h.Hash(t.Context(), strings.Repeat("a", 73))
	assert.ErrorIs(t, err, ErrPasswordTooLong)

	// The password matched, so a failed rehash must not read as a mismatch.
	encoded, err := argon2.NewArgon2id(argon2.RecommendedIDParams, nil).Hash(strings.Repeat("a", 73))
	require.NoError(t, err)
	_, err = h.VerifyAndRehash(t.Context(), encoded, strings.Repeat("a", 73))
	assert.ErrorIs(t, err, ErrRehashFailed)
	assert.NotErrorIs(t, err, ErrHashMismatch)
}

func TestPasswapHasher_PasswordByteLimit(t *testing.T) {
	config := &HashConfig{
		Verifiers: []HashName{HashNameArgon2, HashNameBcrypt},
		Hasher: HasherConfig{
			Algorithm: HashNameArgon2id,
			Params:    map[string]any{"time": 1, "memory": 8 * 1024, "threads": 1},
		},
	}
	factory, err := config.NewHasherFactory()
	require.NoError(t, err)
	assert.Equal(t, MaxPasswordBytes, factory.Default().PasswordByteLimit())

	bcrypt, err := factory.New(HasherConfig{Algorithm: HashNameBcrypt, Params: map[string]any{"cost": 4}})
	require.NoError(t, err)
	limit := bcrypt.PasswordByteLimit()
	_, err = bcrypt.Hash(t.Context(), strings.Repeat("a", limit))
	require.NoError(t, err)
	_, err = bcrypt.Hash(t.Context(), strings.Repeat("a", limit+1))
	assert.ErrorIs(t, err, ErrPasswordTooLong)
}
