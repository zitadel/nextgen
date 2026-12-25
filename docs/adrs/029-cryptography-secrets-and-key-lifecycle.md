# ADR 029: Cryptography, secrets and key lifecycle

> **Status:** Proposed
> **Date:** 2026-06-24
> **Context:** cryptography, secrets and key lifecycle

## Context

Currently, there is not a unified architecture for generation, storage,
rotation, and publication of cryptographic materials. This ADR will define:
project/preview secret handling, KMS/envelope encryption boundaries, signing key
(JWKS) lifecycle and rotation, password hashing policy and rehash/migration
strategy, and crypto-agility/FIPS constraints. Without this, key rotation
mistakes, secret sprawl, and inconsistent hashing will threaten production
security and availability.

## Hashing Decisions

### Verify only data at rest

#### Passwords and secrets

Passwords and secrets generated or provided to authenticate against us should
not be stored in plain text in the database. Since these values should never
leave the system, it is sufficient to store a hash of the values.

For password hashing we use the [`passwap`](https://github.com/zitadel/passwap)
package. It provides all functionality to hash and migrate hashes of passwords.

A project admin should be able to configure which hashing method should be used.
This is so that a tenant can have specific requirements such as FIPS.

By default, we should use [`argon2id`](https://datatracker.ietf.org/doc/html/rfc9106)
for password/secret hashing.

The project's choice governs **hashing only**. Verification stays
deployment-wide: the server keeps reading every hash it could read before, so
choosing a method, or later changing it, never invalidates a stored password.
A policy change rewrites no stored password by itself. A password moves to the
new method on its owner's next successful sign-in, or when its owner sets a new
one.

The deployment restricts what a project may choose:

- The algorithm must be one the server can both hash with and verify.
- The cost parameters must fall inside the configured limits, the same limits an
  imported hash has to clear. The default limits end where one hash takes about
  a second of one CPU and 128 MiB, since all projects hash in the same
  processes.
- The parameter set must be exact. An algorithm's cost is the whole of its
  strength, so a missing parameter is not filled in from a default, and a
  parameter belonging to another algorithm is refused rather than ignored.

Those same limits are where a compliance profile (see [NIST](#nist)) will narrow
the choice, so the per-project mechanism does not need to know about it.

The server bounds how much hashing runs at once, per process
(`password_hasher.concurrency`; each replica or serverless instance has its own
bound). Each hash or verification takes a share of one memory budget, by
default half of the container's memory limit: its own estimated memory, floored
at `memory_budget / max_operations` so cheap algorithms are capped in number
too, and clamped at the budget so a larger hash runs alone rather than never. A
hash that gets no share within `max_wait` is refused with
`429 Too Many Requests` and `Retry-After`; the refusal is never recorded as a
failed attempt, because it says nothing about the password. A verification is
charged from the stored hash's own parameters. A stored hash above the limits is
not verified, so lowering a limit means a new password for the people whose hash
it leaves out; one below them still is, and moves to the project's method. A
password of more than 256 bytes is refused without a hash, since some methods
hash all of it in every round. A default hasher above the limits stops the
server from starting. A startup warning names a configuration whose default
hasher or limits admit a hash larger than the budget.

#### Tokens

(Generated) Tokens should never be stored in the database. If a field is
required for revocation, this can be achieved by storing the token id (E.g.:
`jti`) or the signature of the token. Since the token id itself is not a secret,
it does not need to be hashed. Since the signature of a token is already a
cryptographic output, additional hashing is not required.

### Signatures

To ensure integrity of some data we add a signature (e.g. for tokens). A
signature is created using an asymmetric signing key. That way the private key
never has to be exposed.

## Encryption Decisions

### Data at rest

Secret values which might need to be sent to other systems (e.g. IdP secrets,
API keys, tokens, etc.) cannot be stored as a simple hash. But we cannot store
them in plain text. For these values we use encryption. More specifically, we use
AES-GCM to encrypt these values.

### Third party secrets

We will need to store secrets required for communication with other parties.
E.g.: IdP secrets, API keys, etc. These keys should be stored encrypted in the
database. For that encryption, also AES-GCM will be used.

### Tokens

As an identity platform, we will need to issue tokens. These tokens can be in
multiple formats according to multiple protocols (OIDC, SAML, etc.). Unless a
protocol states otherwise, we use a [JWE](https://datatracker.ietf.org/doc/html/rfc7516)
as an authorization token where the client does not need to introspect the claims.
When the client does need to introspect the token (without extra network calls),
we default to a [JWT](https://datatracker.ietf.org/doc/html/rfc7519).

Authorization tokens should always be signed using an asymmetric key. For more
info on keys, see [the signing/encryption keys decision](#signingencryption-keys).

### Signing/encryption keys

The application uses different keys for different use-cases:

```mermaid
graph TD
%% Nodes
    MasterKey["AES-256 Master Key"]
    KEK["AES Project Key Encryption Key (KEK)"]
    TokenSigningKeys["Token Signing Keys"]
    SecretEncryptionKey["AES Secret Encryption Key"]
    TokenEncryptionKey["AES Token Encryption Key"]
    CookieEncryptionKey["AES Cookie Encryption Key"]
    ThirdPartySecrets["Third-Party Secrets"]
    OpaqueTokens["Opaque tokens"]
    Cookies["Flow cookies"]
%% Hierarchy Relationships
    MasterKey --> KEK
    KEK --> TokenSigningKeys
    KEK --> SecretEncryptionKey
    KEK --> TokenEncryptionKey
    KEK --> CookieEncryptionKey
    SecretEncryptionKey --> ThirdPartySecrets
    TokenEncryptionKey --> OpaqueTokens
    CookieEncryptionKey --> Cookies
 ```

Every project gets one key encryption key (KEK), wrapped by the master key. The
KEK encrypts nothing but the project's other keys; each of those has a single
purpose and encrypts data directly. A purpose-scoped key can therefore be
rotated without re-encrypting everything else the project stores.

#### Storage

We need to store encryption/signing keys for multiple use-cases in the database.
Storing these keys falls under the [data at rest decision](#data-at-rest)
(envelope encryption).

#### Scope

To ensure isolation we create a separate set of keys per project. By creating
key sets per project, it is cryptographically not possible for one customer to
read encrypted data of another customer. Since all signing keys are asymmetric,
data encrypted/signed with previous keys can still be verified. The private keys
never leave our system. The public signing keys can be requested in the form of
a [JWK](https://datatracker.ietf.org/doc/html/rfc7517).

#### Rotation

All signing keys will be periodically and automatically rotated. This happens by
default every 30 days. This is also configurable. This is done so that it is
possible to isolate possibly forged tokens within a window of time in case of a
breach.

Rotating the master key is something which has to be managed by an outside
process since the key should also be provided from outside the application. The
rotation process can be managed by a tool like cert-manager in k8s.

#### Master key

Since encryption keys need to be stored in the database and storage needs to be
according to the [data at rest decision](#data-at-rest), they also need to be
encrypted. To do this, a master-key has to be provided by config. This can be
done via a cli argument or a config parameter/environment variable. If no
master-key is provided, the application will create one and write it to the
host's file system. This auto-creation is mainly for testing and developing the
system. A production system should specify its own master-key.

To ensure master-key rotation:

- It is possible to specify multiple master-keys with one marked for encryption.
  The other keys will be used for decryption only.
- Every wrapped value names the master key that wrapped it (the JWE `kid`), so
  the server knows which configured key unwraps it.

The master key is an AES-256 key wrapping with `A256KW`, see the
[amendment of 2026-12-04](#amendment-2026-12-04-the-master-key-is-symmetric-and-post-quantum).
It was an RSA key at first, and this section required it to be asymmetric;
rotation never depended on that.

For easy integration with systems like k8s, the master key is a file or a
config value a secret store can provide and rotate.

## NIST

A growing number of customers require NIST compliance. We should provide this
out of the box. A customer will be able to enable NIST compliance per project.
This can be done either in the configuration file/environment variables to
set it up right out of the gate or using the console ui or the api when a
customer wants to set it up later.

By enabling NIST compliance, certain features and policies will be enabled or
disabled by default. For example, password hashing and encryption primitives will
be restricted to those allowed by the selected compliance profile (e.g., FIPS-approved
algorithms); the exact rules will be validated at implementation time.

## Amendment (2026-12-04): the master key is symmetric and post-quantum

The master key was an RSA private key wrapping with `RSA-OAEP-256`, and the
[master key section](#master-key) required it to be asymmetric. It is now an
AES-256 key, given as a symmetric JSON Web Key (`{"kty":"oct","k":...}`),
wrapping with `A256KW` and sealing with `A256GCM`.

Why:

- **Asymmetry bought nothing.** The server that wraps a project KEK is the one
  that unwraps it; the public half is never published or used by anyone else.
  Rotation works through the `kid` every wrapped value carries and the
  decrypt-only keys beside the one that encrypts, not through the key type.
- **RSA is the only primitive in the envelope a quantum computer breaks.**
  Shor's algorithm recovers an RSA private key; AES-256 keeps a 128-bit margin
  against Grover's. A database backup taken today would expose every project
  KEK once RSA falls ("harvest now, decrypt later"). Everything below the
  master key is already AES-256-GCM.
- **No new dependency.** `A256KW` is in go-jose and FIPS 140-3 approved
  (NIST SP 800-38F key wrap), unlike the post-quantum KEMs, which are neither
  in JOSE for key wrapping nor needed here.

What stays:

- RSA master keys are still accepted, so existing deployments keep decrypting.
  The server logs a warning at startup while an RSA key is the one that
  encrypts. Moving is an ordinary rotation: configure an AES key for
  encryption, keep the RSA key for decryption until the re-wrap has run, and
  keep it offline until every backup taken before the re-wrap finished has
  expired, since restoring one needs it; only then destroy it. The re-wrap
  keeps each project KEK, so an RSA-wrapped copy taken before it (a backup, a
  dump) stays exposed, and so does what that KEK encrypts later until the KEKs
  themselves are replaced, which nothing does yet. No re-wrap or replacement
  changes a copy already taken: whoever recovers the old KEK from it can still
  decrypt the ciphertext in it. See
  [Rotating from an RSA master key](../operations/encryption-keys.md#rotating-from-an-rsa-master-key).
- Generated development keys, the hosted cloud's secret setup and the
  integration tests mint AES keys.
- Keeping the master key in a KMS (with the server holding only a wrapped data
  key) is a later step; it does not change the envelope below the master key.

Post-quantum inventory of the other internal primitives, for the record:
opaque and refresh tokens, flow cookies, third-party secrets and project keys
are AES-256-GCM; passwords and secrets are hashed (argon2id, PBKDF2, bcrypt);
CSRF and proof-of-work tokens are HMAC-SHA-256. None depends on a primitive a
quantum computer breaks. Token signatures (EdDSA today) and passkeys are
public and standards-bound; their move to ML-DSA is separate work that depends
on clients and standards, not only on this server.
