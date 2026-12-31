package crypto

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/mitchellh/mapstructure"
	"github.com/zitadel/passwap"
	"github.com/zitadel/passwap/argon2"
	"github.com/zitadel/passwap/bcrypt"
	"github.com/zitadel/passwap/drupal7"
	"github.com/zitadel/passwap/md5"
	"github.com/zitadel/passwap/md5plain"
	"github.com/zitadel/passwap/md5salted"
	"github.com/zitadel/passwap/pbkdf2"
	"github.com/zitadel/passwap/phpass"
	"github.com/zitadel/passwap/scrypt"
	"github.com/zitadel/passwap/sha2"
	"github.com/zitadel/passwap/verifier"
	xbcrypt "golang.org/x/crypto/bcrypt"

	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
)

var (
	ErrAlgorithmNotSupported = errors.New("the algorithm is not supported")
	ErrBoundsError           = errors.New("the hash parameters are not within the configured limits")
	ErrInvalidHash           = errors.New("the hash is invalid")
	// ErrPasswordTooLong is returned when the hashing algorithm cannot take
	// the whole password: bcrypt stops at 72 bytes.
	ErrPasswordTooLong = errors.New("the password is too long for the hashing algorithm")
	// ErrHashMismatch is returned by VerifyHash when the hash was read and the
	// password does not match it, as opposed to a hash that cannot be read.
	ErrHashMismatch = errors.New("the password does not match the hash")
	// ErrRehashFailed is returned by VerifyAndRehash when the password matched
	// but the new hash could not be written, such as a password longer than
	// bcrypt takes.
	ErrRehashFailed = errors.New("the password matched but could not be rehashed")
)

// MaxPasswordBytes is the longest password that is checked against a hash. It
// holds the 200 characters a user may set, of up to four bytes each. SHA-crypt
// and the methods built on MD5 hash the whole password again in every round, so
// the limits do not bound a check without it.
const MaxPasswordBytes = 800

// bcryptPasswordBytes is the longest password bcrypt hashes.
const bcryptPasswordBytes = 72

type PasswapHasher struct {
	// swapper is not embedded: its Verify hashes again on every outdated match
	// and reports a failed rehash as a failed verify.
	swapper      *passwap.Swapper
	prefixes     []string
	hexSupported bool
	// verifiers is the swapper's list, hasher first: Swapper keeps its own
	// unexported, and VerifyHash walks it without hashing.
	verifiers []verifier.Verifier
	// ceilings is [HashLimitsConfig.ceilings]. A hasher built by hand has none.
	ceilings []verifier.Verifier

	// limiter is the factory's, shared by every hasher it built, so a
	// project's own hashing method draws on the same budget as the default.
	// A hasher built by hand has none and runs unbounded.
	limiter *hashLimiter
	// hashMemory is what one hash with this hasher's own parameters costs,
	// computed once: a hasher is built per call for a project with a policy.
	hashMemory int64
	// passwordByteLimit is the method's own limit, 0 for a method without one.
	passwordByteLimit int
}

// PasswordByteLimit implements [PasswordHasher]: 72 for bcrypt, and
// [MaxPasswordBytes] for a method that has no limit of its own.
func (h *PasswapHasher) PasswordByteLimit() int {
	if h.passwordByteLimit == 0 {
		return MaxPasswordBytes
	}
	return h.passwordByteLimit
}

func (h *PasswapHasher) Hash(ctx context.Context, password string) (string, error) {
	release, err := h.limiter.acquire(ctx, h.hashMemory)
	if err != nil {
		return "", err
	}
	defer release()
	return h.hash(password)
}

// hash writes a new hash inside a slot the caller already holds.
func (h *PasswapHasher) hash(password string) (string, error) {
	encoded, err := h.swapper.Hash(password)
	if errors.Is(err, xbcrypt.ErrPasswordTooLong) {
		return "", fmt.Errorf("%w: %w", ErrPasswordTooLong, err)
	}
	return encoded, err
}

// VerifyHash checks target against encoded. It never computes a new hash, so
// it suits callers that do not store one back, such as the password history.
// An encoded hash that costs more than the limits allow is [ErrBoundsError].
func (h *PasswapHasher) VerifyHash(ctx context.Context, encoded string, target string) error {
	if err := h.checkCost(encoded, target); err != nil {
		return err
	}
	release, err := h.limiter.acquire(ctx, h.verifyMemory(encoded))
	if err != nil {
		return err
	}
	defer release()
	_, err = h.verify(encoded, target)
	return err
}

// VerifyAndRehash checks target against encoded like VerifyHash. On a match it
// also returns a new hash of target when encoded was not written by this
// hasher with its current parameters, and an empty string otherwise.
func (h *PasswapHasher) VerifyAndRehash(ctx context.Context, encoded string, target string) (updated string, err error) {
	if err := h.checkCost(encoded, target); err != nil {
		return "", err
	}
	// The rehash runs with this hasher's parameters inside the same call, so
	// the slot has to fit whichever of the two hashes is larger.
	release, err := h.limiter.acquire(ctx, max(h.verifyMemory(encoded), h.hashMemory))
	if err != nil {
		return "", err
	}
	defer release()
	outdated, err := h.verify(encoded, target)
	if err != nil || !outdated {
		return "", err
	}
	updated, err = h.hash(target)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrRehashFailed, err)
	}
	return updated, nil
}

// checkCost refuses an encoded hash that costs more to verify than the limits
// allow, and a password longer than [MaxPasswordBytes]. A hash that costs less
// is verified, since a match replaces it.
func (h *PasswapHasher) checkCost(encoded, target string) error {
	if len(target) > MaxPasswordBytes {
		return fmt.Errorf("%w: it is longer than %d bytes", ErrHashMismatch, MaxPasswordBytes)
	}
	for _, v := range h.ceilings {
		_, err := v.Validate(encoded)
		if bounds, ok := errors.AsType[*verifier.BoundsError](err); ok && bounds.Actual > bounds.Max {
			return aboveMaximum(bounds.Algorithm, bounds.Param, bounds.Actual, bounds.Max)
		}
	}
	return nil
}

func aboveMaximum(algorithm, param string, value, maximum int) error {
	return fmt.Errorf("%w: %s %s is %d, above the maximum of %d", ErrBoundsError, algorithm, param, value, maximum)
}

// verifyMemory is what verifying encoded is estimated to need. Without a
// limiter there is nothing to estimate for.
func (h *PasswapHasher) verifyMemory(encoded string) int64 {
	if h.limiter == nil {
		return 0
	}
	return encodedMemory(encoded, h.limiter.limits)
}

// verify follows passwap.Swapper.Verify without the hash it computes there:
// Swapper returns a failed rehash as its only error, which would turn a
// matching password into a failed one.
func (h *PasswapHasher) verify(encoded string, target string) (outdated bool, err error) {
	var skipped []error
	for i, v := range h.verifiers {
		result, err := v.Verify(encoded, target)
		switch result {
		case verifier.OK:
			// verifiers[0] is the hasher, so a match there was written with the
			// current method and parameters. A match by any other verifier
			// means another method wrote the hash.
			return i > 0, nil
		case verifier.NeedUpdate:
			return true, nil
		case verifier.Fail:
			if err != nil {
				return false, fmt.Errorf("passwap: %w", err)
			}
			return false, fmt.Errorf("%w: %w", ErrHashMismatch, passwap.ErrPasswordMismatch)
		case verifier.Skip:
			// A later verifier may still read the hash, so every one gets a turn.
			if err != nil {
				skipped = append(skipped, err)
			}
		}
	}
	return false, errors.Join(append(skipped, passwap.ErrNoVerifier)...)
}

// ValidateHash checks that encoded is parseable by a configured verifier
// and that its cost parameters are within configured bounds.
// Use when accepting pre-encoded hashes from untrusted sources (import, create with hash).
func (h *PasswapHasher) ValidateHash(encoded string) error {
	if encoded == "" {
		return nil
	}
	err := h.swapper.Validate(encoded)
	if err == nil {
		return nil
	}
	if errors.Is(err, passwap.ErrNoVerifier) {
		return ErrAlgorithmNotSupported
	}
	if _, ok := errors.AsType[*verifier.BoundsError](err); ok {
		return ErrBoundsError
	}
	return ErrInvalidHash
}

func (h *PasswapHasher) EncodingSupported(encodedHash string) bool {
	for _, prefix := range h.prefixes {
		if strings.HasPrefix(encodedHash, prefix) {
			return true
		}
	}
	if h.hexSupported {
		_, err := hex.DecodeString(encodedHash)
		if err == nil {
			return true
		}
	}
	return false
}

type HashName string

const (
	HashNameArgon2    HashName = "argon2"    // used for the common argon2 verifier
	HashNameArgon2i   HashName = "argon2i"   // hash only
	HashNameArgon2id  HashName = "argon2id"  // hash only
	HashNameBcrypt    HashName = "bcrypt"    // hash and verify
	HashNameMd5       HashName = "md5"       // verify only, as hashing with md5 is insecure and deprecated
	HashNameMd5Plain  HashName = "md5plain"  // verify only, as hashing with md5 is insecure and deprecated
	HashNameMd5Salted HashName = "md5salted" // verify only, as hashing with md5 is insecure and deprecated
	HashNamePHPass    HashName = "phpass"    // verify only, as hashing with md5 is insecure and deprecated
	HashNameSha2      HashName = "sha2"      // hash and verify
	HashNameScrypt    HashName = "scrypt"    // hash and verify
	HashNamePBKDF2    HashName = "pbkdf2"    // hash and verify
	HashNameDrupal7   HashName = "drupal7"   // verify only, Drupal 7 legacy hashes
)

type HashMode string

// HashMode defines a underlying [hash.Hash] implementation
// for algorithms like pbkdf2
const (
	HashModeSHA1   HashMode = "sha1"
	HashModeSHA224 HashMode = "sha224"
	HashModeSHA256 HashMode = "sha256"
	HashModeSHA384 HashMode = "sha384"
	HashModeSHA512 HashMode = "sha512"
)

type HashConfig struct {
	Verifiers   []HashName
	Hasher      HasherConfig
	Limits      HashLimitsConfig
	Concurrency HashConcurrencyConfig
}

type HashLimitsConfig struct {
	Bcrypt  BcryptLimitsConfig
	Argon2  Argon2LimitsConfig
	Scrypt  ScryptLimitsConfig
	PBKDF2  PBKDF2LimitsConfig
	Sha2    Sha2LimitsConfig
	PHPass  PHPassLimitsConfig
	Drupal7 Drupal7LimitsConfig
}

type BcryptLimitsConfig struct {
	MinCost int `mapstructure:"min_cost"`
	MaxCost int `mapstructure:"max_cost"`
}

func (l BcryptLimitsConfig) validationOpts() *bcrypt.ValidationOpts {
	return &bcrypt.ValidationOpts{
		MinCost: l.MinCost,
		MaxCost: l.MaxCost,
	}
}

type Argon2LimitsConfig struct {
	MinTime    uint32 `mapstructure:"min_time"`
	MaxTime    uint32 `mapstructure:"max_time"`
	MinMemory  uint32 `mapstructure:"min_memory"`
	MaxMemory  uint32 `mapstructure:"max_memory"`
	MinThreads uint8  `mapstructure:"min_threads"`
	MaxThreads uint8  `mapstructure:"max_threads"`
}

func (l Argon2LimitsConfig) validationOpts() *argon2.ValidationOpts {
	return &argon2.ValidationOpts{
		MinTime:    l.MinTime,
		MaxTime:    l.MaxTime,
		MinMemory:  l.MinMemory,
		MaxMemory:  l.MaxMemory,
		MinThreads: l.MinThreads,
		MaxThreads: l.MaxThreads,
	}
}

type ScryptLimitsConfig struct {
	MinLN int `mapstructure:"min_ln"`
	MaxLN int `mapstructure:"max_ln"`
	MinR  int `mapstructure:"min_r"`
	MaxR  int `mapstructure:"max_r"`
	MinP  int `mapstructure:"min_p"`
	MaxP  int `mapstructure:"max_p"`
}

func (l ScryptLimitsConfig) validationOpts() *scrypt.ValidationOpts {
	return &scrypt.ValidationOpts{
		MinLN: l.MinLN,
		MaxLN: l.MaxLN,
		MinR:  l.MinR,
		MaxR:  l.MaxR,
		MinP:  l.MinP,
		MaxP:  l.MaxP,
	}
}

type PBKDF2LimitsConfig struct {
	MinRounds uint32 `mapstructure:"min_rounds"`
	MaxRounds uint32 `mapstructure:"max_rounds"`
}

func (l PBKDF2LimitsConfig) validationOpts() *pbkdf2.ValidationOpts {
	return &pbkdf2.ValidationOpts{
		MinRounds: l.MinRounds,
		MaxRounds: l.MaxRounds,
	}
}

type Sha2LimitsConfig struct {
	MinSha256Rounds int `mapstructure:"min_sha256_rounds"`
	MaxSha256Rounds int `mapstructure:"max_sha256_rounds"`
	MinSha512Rounds int `mapstructure:"min_sha512_rounds"`
	MaxSha512Rounds int `mapstructure:"max_sha512_rounds"`
}

func (l Sha2LimitsConfig) validationOpts() *sha2.ValidationOpts {
	return &sha2.ValidationOpts{
		MinSha256Rounds: l.MinSha256Rounds,
		MaxSha256Rounds: l.MaxSha256Rounds,
		MinSha512Rounds: l.MinSha512Rounds,
		MaxSha512Rounds: l.MaxSha512Rounds,
	}
}

type PHPassLimitsConfig struct {
	MinRounds int `mapstructure:"min_rounds"`
	MaxRounds int `mapstructure:"max_rounds"`
}

func (l PHPassLimitsConfig) validationOpts() *phpass.ValidationOpts {
	return &phpass.ValidationOpts{
		MinRounds: l.MinRounds,
		MaxRounds: l.MaxRounds,
	}
}

type Drupal7LimitsConfig struct {
	MinIterations int `mapstructure:"min_iterations"`
	MaxIterations int `mapstructure:"max_iterations"`
}

func (l Drupal7LimitsConfig) validationOpts() *drupal7.ValidationOpts {
	return &drupal7.ValidationOpts{
		MinIterations: l.MinIterations,
		MaxIterations: l.MaxIterations,
	}
}

// withMaximums replaces a maximum of zero with the library's own, which is what
// a verifier then applies. It covers the algorithms a hasher can write.
func (l HashLimitsConfig) withMaximums() HashLimitsConfig {
	l.Bcrypt.MaxCost = cmp.Or(l.Bcrypt.MaxCost, bcrypt.DefaultValidationOpts.MaxCost)
	l.Argon2.MaxTime = cmp.Or(l.Argon2.MaxTime, argon2.DefaultValidationOpts.MaxTime)
	l.Argon2.MaxMemory = cmp.Or(l.Argon2.MaxMemory, argon2.DefaultValidationOpts.MaxMemory)
	l.Argon2.MaxThreads = cmp.Or(l.Argon2.MaxThreads, argon2.DefaultValidationOpts.MaxThreads)
	l.Scrypt.MaxLN = cmp.Or(l.Scrypt.MaxLN, scrypt.DefaultValidationOpts.MaxLN)
	l.Scrypt.MaxR = cmp.Or(l.Scrypt.MaxR, scrypt.DefaultValidationOpts.MaxR)
	l.Scrypt.MaxP = cmp.Or(l.Scrypt.MaxP, scrypt.DefaultValidationOpts.MaxP)
	l.PBKDF2.MaxRounds = cmp.Or(l.PBKDF2.MaxRounds, pbkdf2.DefaultValidationOpts.MaxRounds)
	l.Sha2.MaxSha256Rounds = cmp.Or(l.Sha2.MaxSha256Rounds, sha2.DefaultValidationOpts.MaxSha256Rounds)
	l.Sha2.MaxSha512Rounds = cmp.Or(l.Sha2.MaxSha512Rounds, sha2.DefaultValidationOpts.MaxSha512Rounds)
	return l
}

func (c *HashConfig) NewHasher() (*PasswapHasher, error) {
	factory, err := c.NewHasherFactory()
	if err != nil {
		return nil, err
	}
	return factory.Default(), nil
}

type HasherFactory struct {
	verifiers      []verifier.Verifier
	verifierPrefix []string
	limits         HashLimitsConfig
	ceilings       []verifier.Verifier
	hexSupported   bool
	limiter        *hashLimiter
	defaultHasher  *PasswapHasher
}

// NewHasherFactory builds the deployment's hashers. opts carry the meter
// provider the hashing limiter reports through; without one it records
// nothing. A default hasher above the limits is an error: nobody could sign in
// with a password it wrote.
func (c *HashConfig) NewHasherFactory(opts ...metrics.Option) (*HasherFactory, error) {
	verifiers, vPrefixes, err := c.buildVerifiers()
	if err != nil {
		return nil, fmt.Errorf("password hash config invalid: %w", err)
	}
	limiter, err := c.Concurrency.newLimiter(c.Limits, opts)
	if err != nil {
		return nil, fmt.Errorf("password hash config invalid: %w", err)
	}
	factory := &HasherFactory{
		verifiers:      verifiers,
		verifierPrefix: vPrefixes,
		limits:         c.Limits,
		ceilings:       c.Limits.ceilings(),
		hexSupported:   slices.Contains(c.Verifiers, HashNameMd5Plain),
		limiter:        limiter,
	}
	factory.defaultHasher, err = factory.New(c.Hasher)
	if err != nil {
		return nil, err
	}
	if err := checkLimits(c.Limits.withMaximums(), c.Hasher, checkMaximums); err != nil {
		return nil, err
	}
	if largest := c.largestHash(); largest > limiter.budget {
		slog.Warn("password hashing admits a hash larger than the memory budget; such a hash runs alone",
			"largest_hash_bytes", largest, "memory_budget_bytes", limiter.budget)
	}
	return factory, nil
}

// largestHash is the most memory one hash may take under this configuration:
// the default hasher's own cost, or the largest stored hash the limits admit.
// When it does not fit the budget the hash still runs, alone, so the
// configuration works; but the budget then is not the bound the operator
// thinks it is, and the hasher or the limits are where to fix that.
func (c *HashConfig) largestHash() int64 {
	worst := c.Hasher.hashMemory()
	if slices.Contains(c.Verifiers, HashNameArgon2) {
		worst = max(worst, c.Limits.worstArgon2Memory())
	}
	if slices.Contains(c.Verifiers, HashNameScrypt) {
		worst = max(worst, c.Limits.worstScryptMemory())
	}
	return worst
}

func (f *HasherFactory) Default() *PasswapHasher {
	return f.defaultHasher
}

func (f *HasherFactory) New(cfg HasherConfig) (*PasswapHasher, error) {
	hasher, prefixes, err := cfg.buildHasher(f.limits)
	if err != nil {
		return nil, fmt.Errorf("password hash config invalid: %w", err)
	}
	verifiers, verifierPrefixes := f.verifiers, f.verifierPrefix
	if f.defaultHasher != nil {
		// Every password stored without a project policy was written by the
		// default, which need not be a configured verifier. The default was
		// built before defaultHasher was set, so its prefixes are its own plus
		// the configured verifiers'.
		verifiers = append(slices.Clone(verifiers), f.defaultHasher.verifiers[0])
		verifierPrefixes = f.defaultHasher.prefixes
	}
	var passwordByteLimit int
	if cfg.Algorithm == HashNameBcrypt {
		passwordByteLimit = bcryptPasswordBytes
	}
	return &PasswapHasher{
		passwordByteLimit: passwordByteLimit,
		swapper:           passwap.NewSwapper(hasher, verifiers...),
		prefixes:          append(prefixes, verifierPrefixes...),
		hexSupported:      f.hexSupported,
		verifiers:         append([]verifier.Verifier{hasher}, verifiers...),
		ceilings:          f.ceilings,
		limiter:           f.limiter,
		hashMemory:        cfg.hashMemory(),
	}, nil
}

func (f *HasherFactory) Check(cfg HasherConfig) error {
	_, prefixes, err := cfg.buildHasher(f.limits)
	if err != nil {
		return fmt.Errorf("password hash config invalid: %w", err)
	}
	for _, prefix := range prefixes {
		if !slices.Contains(f.verifierPrefix, prefix) {
			return fmt.Errorf("password hash config invalid: %w: %q writes %q, which no configured verifier reads",
				ErrAlgorithmNotSupported, cfg.Algorithm, prefix)
		}
	}
	return checkLimits(f.limits, cfg, checkBounds)
}

// bound is one cost parameter measured against the deployment's limits.
type bound struct {
	name     string
	value    int
	min, max int
}

// checkLimits runs check on the bounds the verifiers apply, ahead of the hashing
// that would otherwise be needed to reach them. The pairs come from the same
// [HashLimitsConfig] fields the verifiers are built from, so the two cannot
// disagree about what is in range.
func checkLimits(limits HashLimitsConfig, cfg HasherConfig, check func(HashName, ...bound) error) error {
	switch cfg.Algorithm {
	case HashNameArgon2i, HashNameArgon2id:
		p, err := cfg.argon2Params(argon2.Params{})
		if err != nil {
			return err
		}
		return check(cfg.Algorithm,
			bound{"time", int(p.Time), int(limits.Argon2.MinTime), int(limits.Argon2.MaxTime)},
			bound{"memory", int(p.Memory), int(limits.Argon2.MinMemory), int(limits.Argon2.MaxMemory)},
			bound{"threads", int(p.Threads), int(limits.Argon2.MinThreads), int(limits.Argon2.MaxThreads)},
		)
	case HashNameBcrypt:
		cost, err := cfg.bcryptCost()
		if err != nil {
			return err
		}
		return check(cfg.Algorithm,
			bound{"cost", cost, limits.Bcrypt.MinCost, limits.Bcrypt.MaxCost},
			bound{"cost", writtenBcryptCost(cost), limits.Bcrypt.MinCost, limits.Bcrypt.MaxCost},
		)
	case HashNameScrypt:
		// r and p are not the caller's to set -- they come from passwap's
		// recommended parameters -- but a deployment whose limits exclude them
		// could not read the result back, so they are checked all the same.
		p, err := cfg.scryptParams()
		if err != nil {
			return err
		}
		return check(cfg.Algorithm,
			bound{"cost", p.LN, limits.Scrypt.MinLN, limits.Scrypt.MaxLN},
			bound{"r", p.R, limits.Scrypt.MinR, limits.Scrypt.MaxR},
			bound{"p", p.P, limits.Scrypt.MinP, limits.Scrypt.MaxP},
		)
	case HashNamePBKDF2:
		p, _, err := cfg.pbkdf2Params()
		if err != nil {
			return err
		}
		return check(cfg.Algorithm,
			bound{"rounds", int(p.Rounds), int(limits.PBKDF2.MinRounds), int(limits.PBKDF2.MaxRounds)},
		)
	case HashNameSha2:
		use512, rounds, err := cfg.sha2Params()
		if err != nil {
			return err
		}
		if use512 {
			return check(cfg.Algorithm,
				bound{"rounds", rounds, limits.Sha2.MinSha512Rounds, limits.Sha2.MaxSha512Rounds},
				bound{"rounds", writtenSha2Rounds(rounds), limits.Sha2.MinSha512Rounds, limits.Sha2.MaxSha512Rounds},
			)
		}
		return check(cfg.Algorithm,
			bound{"rounds", rounds, limits.Sha2.MinSha256Rounds, limits.Sha2.MaxSha256Rounds},
			bound{"rounds", writtenSha2Rounds(rounds), limits.Sha2.MinSha256Rounds, limits.Sha2.MaxSha256Rounds},
		)
	default:
		// buildHasher ran first and rejects everything else, so reaching here
		// means an algorithm gained a hasher without gaining limits with it.
		return fmt.Errorf("password hash config invalid: %w: %q has no configured limits",
			ErrAlgorithmNotSupported, cfg.Algorithm)
	}
}

// writtenBcryptCost is the cost of the hash that the library writes when it is
// asked for cost: one that is too low becomes its default.
func writtenBcryptCost(cost int) int {
	if cost < bcrypt.DefaultMinCost {
		return bcrypt.DefaultCost
	}
	return cost
}

// writtenSha2Rounds is [writtenBcryptCost] for SHA-crypt.
func writtenSha2Rounds(rounds int) int {
	if rounds == 0 {
		return sha2.RoundsDefault
	}
	return max(rounds, sha2.RoundsMin)
}

func checkBounds(algorithm HashName, bounds ...bound) error {
	for _, b := range bounds {
		if b.value < b.min || b.value > b.max {
			return fmt.Errorf("password hash config invalid: %w: %s %s is %d, outside the configured %d..%d",
				ErrBoundsError, algorithm, b.name, b.value, b.min, b.max)
		}
	}
	return nil
}

// checkMaximums is [checkBounds] for the deployment's own hasher, which may be
// as cheap as the operator likes.
func checkMaximums(algorithm HashName, bounds ...bound) error {
	for _, b := range bounds {
		if b.value > b.max {
			return fmt.Errorf("password hash config invalid: %w", aboveMaximum(string(algorithm), b.name, b.value, b.max))
		}
	}
	return nil
}

type prefixVerifier struct {
	prefixes []string
	verifier verifier.Verifier
}

type verifierFactory func(limits HashLimitsConfig) prefixVerifier

var knowVerifiers = map[HashName]verifierFactory{
	HashNameArgon2: func(l HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{argon2.Prefix},
			verifier: argon2.NewVerifier(l.Argon2.validationOpts()),
		}
	},
	HashNameBcrypt: func(l HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{bcrypt.Prefix},
			verifier: bcrypt.NewVerifier(l.Bcrypt.validationOpts()),
		}
	},
	HashNameMd5: func(_ HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{md5.Prefix},
			verifier: md5.NewVerifier(),
		}
	},
	HashNameMd5Plain: func(_ HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: nil,
			verifier: md5plain.NewVerifier(),
		}
	},
	HashNameScrypt: func(l HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{scrypt.Prefix, scrypt.Prefix_Linux},
			verifier: scrypt.NewVerifier(l.Scrypt.validationOpts()),
		}
	},
	HashNamePBKDF2: func(l HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{pbkdf2.Prefix},
			verifier: pbkdf2.NewVerifier(l.PBKDF2.validationOpts()),
		}
	},
	HashNameMd5Salted: func(_ HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{md5salted.Prefix},
			verifier: md5salted.NewVerifier(),
		}
	},
	HashNameSha2: func(l HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{sha2.Sha256Identifier, sha2.Sha512Identifier},
			verifier: sha2.NewVerifier(l.Sha2.validationOpts()),
		}
	},
	HashNamePHPass: func(l HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{phpass.IdentifierP, phpass.IdentifierH},
			verifier: phpass.NewVerifier(l.PHPass.validationOpts()),
		}
	},
	HashNameDrupal7: func(l HashLimitsConfig) prefixVerifier {
		return prefixVerifier{
			prefixes: []string{drupal7.Identifier},
			verifier: drupal7.NewVerifier(l.Drupal7.validationOpts()),
		}
	},
}

// ceilings validate an encoded hash of any algorithm against the maximums. The
// two algorithms with several cost parameters lose their minimums: Validate
// reports the first parameter outside, so one that is too low would hide a
// later one that is too high. They become one, since zero is the library's
// default.
func (l HashLimitsConfig) ceilings() []verifier.Verifier {
	l.Argon2.MinTime, l.Argon2.MinMemory, l.Argon2.MinThreads = 1, 1, 1
	l.Scrypt.MinLN, l.Scrypt.MinR, l.Scrypt.MinP = 1, 1, 1
	ceilings := make([]verifier.Verifier, 0, len(knowVerifiers))
	for _, build := range knowVerifiers {
		ceilings = append(ceilings, build(l).verifier)
	}
	return ceilings
}

func (c *HashConfig) buildVerifiers() (verifiers []verifier.Verifier, prefixes []string, err error) {
	verifiers = make([]verifier.Verifier, len(c.Verifiers))
	prefixes = make([]string, 0, len(c.Verifiers)+1)
	for i, name := range c.Verifiers {
		factory, ok := knowVerifiers[name]
		if !ok {
			return nil, nil, fmt.Errorf("invalid verifier %q", name)
		}
		v := factory(c.Limits)
		verifiers[i] = v.verifier
		prefixes = append(prefixes, v.prefixes...)
	}
	return verifiers, prefixes, nil
}

type HasherConfig struct {
	Algorithm HashName
	Params    map[string]any `mapstructure:",remain"`
}

func (c *HasherConfig) buildHasher(limits HashLimitsConfig) (hasher passwap.Hasher, prefixes []string, err error) {
	switch c.Algorithm {
	case HashNameArgon2i:
		return c.argon2i(limits)
	case HashNameArgon2id:
		return c.argon2id(limits)
	case HashNameBcrypt:
		return c.bcrypt(limits)
	case HashNameScrypt:
		return c.scrypt(limits)
	case HashNamePBKDF2:
		return c.pbkdf2(limits)
	case HashNameSha2:
		return c.sha2(limits)
	case "":
		return nil, nil, fmt.Errorf("missing hasher algorithm")
	case HashNameArgon2, HashNameMd5, HashNameMd5Plain, HashNameMd5Salted, HashNamePHPass, HashNameDrupal7:
		fallthrough
	default:
		return nil, nil, fmt.Errorf("invalid algorithm %q", c.Algorithm)
	}
}

// decodeParams uses a mapstructure decoder from the Params map to dst.
// The decoder fails when there are unused fields in dst.
// It uses weak input typing, to allow conversion of env strings to ints.
func (c *HasherConfig) decodeParams(dst any) error {
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		ErrorUnused:      false,
		ErrorUnset:       true,
		WeaklyTypedInput: true,
		Result:           dst,
	})
	if err != nil {
		return err
	}
	return decoder.Decode(c.Params)
}

// argon2Params decodes [HasherConfig.Params] into a [argon2.Params] used as defaults.
// p is passed a copy and therefore will not be modified.
func (c *HasherConfig) argon2Params(p argon2.Params) (argon2.Params, error) {
	var dst struct {
		Time    uint32 `mapstructure:"Time"`
		Memory  uint32 `mapstructure:"Memory"`
		Threads uint8  `mapstructure:"Threads"`
	}
	if err := c.decodeParams(&dst); err != nil {
		return argon2.Params{}, fmt.Errorf("decode argon2i params: %w", err)
	}
	p.Time = dst.Time
	p.Memory = dst.Memory
	p.Threads = dst.Threads
	return p, nil
}

func (c *HasherConfig) argon2i(limits HashLimitsConfig) (passwap.Hasher, []string, error) {
	p, err := c.argon2Params(argon2.RecommendedIParams)
	if err != nil {
		return nil, nil, err
	}
	return argon2.NewArgon2i(p, limits.Argon2.validationOpts()), []string{argon2.Prefix}, nil
}

func (c *HasherConfig) argon2id(limits HashLimitsConfig) (passwap.Hasher, []string, error) {
	p, err := c.argon2Params(argon2.RecommendedIDParams)
	if err != nil {
		return nil, nil, err
	}
	return argon2.NewArgon2id(p, limits.Argon2.validationOpts()), []string{argon2.Prefix}, nil
}

func (c *HasherConfig) bcryptCost() (int, error) {
	var dst = struct {
		Cost int `mapstructure:"Cost"`
	}{}
	if err := c.decodeParams(&dst); err != nil {
		return 0, fmt.Errorf("decode bcrypt params: %w", err)
	}
	return dst.Cost, nil
}

func (c *HasherConfig) bcrypt(limits HashLimitsConfig) (passwap.Hasher, []string, error) {
	cost, err := c.bcryptCost()
	if err != nil {
		return nil, nil, err
	}
	return bcrypt.New(cost, limits.Bcrypt.validationOpts()), []string{bcrypt.Prefix}, nil
}

func (c *HasherConfig) scryptParams() (scrypt.Params, error) {
	var dst = struct {
		Cost int `mapstructure:"Cost"`
	}{}
	if err := c.decodeParams(&dst); err != nil {
		return scrypt.Params{}, fmt.Errorf("decode scrypt params: %w", err)
	}
	p := scrypt.RecommendedParams // copy
	p.LN = dst.Cost
	return p, nil
}

func (c *HasherConfig) scrypt(limits HashLimitsConfig) (passwap.Hasher, []string, error) {
	p, err := c.scryptParams()
	if err != nil {
		return nil, nil, err
	}
	return scrypt.New(p, limits.Scrypt.validationOpts()), []string{scrypt.Prefix, scrypt.Prefix_Linux}, nil
}

func (c *HasherConfig) pbkdf2Params() (p pbkdf2.Params, _ HashMode, _ error) {
	var dst = struct {
		Rounds uint32   `mapstructure:"Rounds"`
		Hash   HashMode `mapstructure:"Hash"`
	}{}
	if err := c.decodeParams(&dst); err != nil {
		return p, "", fmt.Errorf("decode pbkdf2 params: %w", err)
	}
	switch dst.Hash {
	case HashModeSHA1:
		p = pbkdf2.RecommendedSHA1Params
	case HashModeSHA224:
		p = pbkdf2.RecommendedSHA224Params
	case HashModeSHA256:
		p = pbkdf2.RecommendedSHA256Params
	case HashModeSHA384:
		p = pbkdf2.RecommendedSHA384Params
	case HashModeSHA512:
		p = pbkdf2.RecommendedSHA512Params
	}
	p.Rounds = dst.Rounds
	return p, dst.Hash, nil
}

func (c *HasherConfig) pbkdf2(limits HashLimitsConfig) (passwap.Hasher, []string, error) {
	p, hash, err := c.pbkdf2Params()
	if err != nil {
		return nil, nil, err
	}
	opts := limits.PBKDF2.validationOpts()
	prefix := []string{pbkdf2.Prefix}
	switch hash {
	case HashModeSHA1:
		return pbkdf2.NewSHA1(p, opts), prefix, nil
	case HashModeSHA224:
		return pbkdf2.NewSHA224(p, opts), prefix, nil
	case HashModeSHA256:
		return pbkdf2.NewSHA256(p, opts), prefix, nil
	case HashModeSHA384:
		return pbkdf2.NewSHA384(p, opts), prefix, nil
	case HashModeSHA512:
		return pbkdf2.NewSHA512(p, opts), prefix, nil
	default:
		return nil, nil, fmt.Errorf("unsupported pbkdf2 hash mode: %s", hash)
	}
}

func (c *HasherConfig) sha2Params() (use512 bool, rounds int, err error) {
	var dst = struct {
		Rounds uint32   `mapstructure:"Rounds"`
		Hash   HashMode `mapstructure:"Hash"`
	}{}
	if err := c.decodeParams(&dst); err != nil {
		return false, 0, fmt.Errorf("decode sha2 params: %w", err)
	}
	switch dst.Hash {
	case HashModeSHA256:
		use512 = false
	case HashModeSHA512:
		use512 = true
	case HashModeSHA1, HashModeSHA224, HashModeSHA384:
		fallthrough
	default:
		return false, 0, fmt.Errorf("cannot use %s with sha2", dst.Hash)
	}
	if dst.Rounds > sha2.RoundsMax {
		return false, 0, fmt.Errorf("rounds with sha2 cannot be larger than %d", sha2.RoundsMax)
	} else {
		rounds = int(dst.Rounds)
	}
	return use512, rounds, nil
}

func (c *HasherConfig) sha2(limits HashLimitsConfig) (passwap.Hasher, []string, error) {
	use512, rounds, err := c.sha2Params()
	if err != nil {
		return nil, nil, err
	}
	opts := limits.Sha2.validationOpts()
	if use512 {
		return sha2.New512(rounds, opts), []string{sha2.Sha256Identifier, sha2.Sha512Identifier}, nil
	}
	return sha2.New256(rounds, opts), []string{sha2.Sha256Identifier, sha2.Sha512Identifier}, nil
}
