# ADR 029: Cryptography, secrets and key lifecycle

> **Status:** Proposed
> **Date:** 2026-06-24
> **Context:** cryptography, secrets and key lifecycle
>
> **Amended 2026-12-08** ([§Keys per component](#amendment-2026-12-08-keys-per-component)):
> in a deployment with a control plane and cells, each component has keys of
> its own, never holds another's private keys, and signs what it tells
> another component with an Ed25519 key that the receiver verifies with the
> public half. See [ADR 097](097-platform-and-projects-storage-and-trust.md).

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
  imported hash has to clear.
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
charged from the stored hash's own parameters, which the limits above do not
bound, since stored and imported hashes predate them; they bound what a project
may configure and what an unreadable stored hash is charged. A startup warning
names a configuration whose default hasher or limits admit a hash larger than
the budget.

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
    MasterKey["RSA Master Key"]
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

- A master-key needs to be asymmetric
- It is possible to specify multiple master-keys with one marked for encryption.
  The other keys will be used for decryption only.

For easy integration with systems like k8s, the master key can be provided as an
x.509 certificate with private and public key inside. That way a cert-manager
could handle rotation.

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

## Amendment (2026-12-08): keys per component

> **Status:** Proposed. Implemented: a cell's platform side holds no master
> key, and signing keys keep their public half in the clear (decision D95).
> Not implemented: a master key per component in the hosted cloud, Ed25519
> signatures between components, secret scopes per component.

### Context

A deployment with data residency runs a control plane and cells
([ADR 097](097-platform-and-projects-storage-and-trust.md)). The key
hierarchy above was written for one server with one master key. In the
first build of cells:

- every component (the control plane and each cell) was given the same
  master key, so each could unwrap every other's project keys;
- a cell needed the platform's master key to check a platform session
  token (a JWE) and to read a signing key's public half;
- what one component tells another (a hop that names the person, a signed
  create or abandon, a claim question, the client's address and host, a
  hand-over of queued events) was signed with HMAC-SHA256, keyed per
  receiving cell from one shared hop secret. Whoever holds that secret can
  sign for every cell, and the hosted cloud gives it to every region's
  function.

### Decision

1. **A component is a server with a database of its own**: the control
   plane, or one cell. A single server is one component, and nothing in
   this amendment changes it.
2. **Each component has its own master key.** It wraps the key encryption
   keys of the projects in that component's database and nothing else. The
   control plane's wraps the platform project's; a cell's wraps its
   projects'. A component never holds another component's master key.
3. **Keys do not travel between components.** What one component must
   check of another's data is checked without the other's private keys: a
   platform session token is opaque and checked by its row, an access token
   by the public half stored in `signing_keys.public_key` (D95).
   Metadata the control plane seals for a cell's project (an invitation's)
   is sealed with the platform project's keys (D94).
4. **Components sign with Ed25519.** Each component has a signing key pair.
   The control plane signs hops, creates, abandons and claim questions with
   its private key, and each cell verifies with the control plane's public
   key. A cell signs what it sends (a relay to another cell, the client's
   address and host, a hand-over of queued events) with its own private
   key, verified with its public key. No symmetric secret is shared between
   components.
5. **What a signature covers.** A purpose tag (so a signature for one use is
   never accepted for another), the sender, the receiver, the time, and the
   request it belongs to: method, path, query and a hash of the body. A
   create also names the project id the control plane minted. A signature
   is valid for 30 seconds and carries a nonce the receiver remembers for
   that long, so it cannot be replayed.
6. **Public keys travel by configuration**, each with a key id. A component
   accepts every public key it is configured with, so a key is rotated by
   adding the new one everywhere, switching the signer, then removing the
   old one.
7. **Secrets are scoped per component.** A component's process receives
   only its own master key, its own database URLs, its own private signing
   key and the others' public keys. In the hosted cloud this needs an
   environment per region, not one environment for every function. It is a
   gate for production cells, not for previews.

### Consequences

- A compromised cell exposes its own projects' keys and data, not the
  platform's and not another cell's, once §7 holds in the hosted cloud.
- Until then the shared environment still gives every function every
  secret, and the HMAC hop secret lets any of them sign for any cell.
- Rotation of a master key or a signing key is per component, by the
  procedure in [Rotation](#rotation) and §6 above.
