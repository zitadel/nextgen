# Encryption keys (master key / project KEK)

How the server protects secrets at rest: what a master key is, how it is generated, how it is configured, and how it is
rotated.

Design rationale lives in
[ADR 029](../adrs/029-cryptography-secrets-and-key-lifecycle.md) and
[ADR 039](../adrs/039-signing-key-rotation-and-incident-response.md). This document describes the shipped
implementation.

## The envelope

Zitadel uses envelope encryption. Three layers of keys:

```mermaid
graph TD
    MasterKey["Master key<br>AES-256 key (JWK)<br>from config / file"]
    KEK["Project KEK<br>32 random bytes, AES-256-GCM<br>row in encryption_keys"]
    PurposeKeys["Purpose-scoped keys — per project<br>token / secret / cookie encryption,<br>token signing"]
    Data["Encrypted data<br>tokens, third-party secrets, cookies, …"]
    MasterKey -- " wraps (JWE, A256KW + A256GCM) " --> KEK
    KEK -- " wraps (JWE, A256GCM) " --> PurposeKeys
    PurposeKeys -- " encrypt (AES-256-GCM) " --> Data
```

|            | Master key                                                  | Project KEK                                          | Purpose-scoped keys                             |
|------------|-------------------------------------------------------------|------------------------------------------------------|-------------------------------------------------|
| Type       | 32 random bytes (AES-256) as a JWK; legacy: RSA private key | 32 random bytes (AES-256)                            | 32 random bytes (AES-256), or EdDSA for signing |
| Scope      | Global, one per deployment (plus decrypt-only predecessors) | One active key per project                           | One active key per purpose, per project         |
| Lives in   | Config file or a file on disk                               | `encryption_keys` table, wrapped                     | `encryption_keys` / `signing_keys`, wrapped     |
| Created by | The operator (or auto-generated for local dev)              | The server, at project creation                      | The server, at project creation                 |
| Rotated by | The operator, by adding a new key to config                 | Re-wrapped on master key rotation; not on a schedule | Not rotated on a schedule                       |

Neither the master key nor the project KEK encrypts application data directly — the master key only wraps project KEKs,
and a project KEK only wraps that project's purpose-scoped keys. Because each class of data has its own key, a
purpose-scoped key can be rotated without re-encrypting anything the other keys protect. No key below the master key
ever leaves the database in plaintext; each exists in plaintext only in memory, after a successful unwrap.

## Key identity is part of the ciphertext

A wrapped key is a JWE compact serialization whose protected header carries the wrapping key's ID as `kid`:

```
eyJhbGciOiJBMjU2S1ciLCJlbmMiOiJBMjU2R0NNIiwia2lkIjoibWFzdGVyLWtleSJ9...
```

On decrypt the server reads `kid` from the header and looks up exactly that key (`domain.MasterKeys.GetByKeyID`) instead
of trying every configured key. Two consequences that matter operationally:

- **The master key ID must stay stable.** The ID is the YAML map key under
  `server.master_keys`, or — for keys discovered in the master key directory — the *file name*. Renaming a config entry
  or a key file makes every project KEK wrapped by it unresolvable, even though the key material is unchanged.
- **A master key may only be removed from config once no project KEK references it.** See
  [Rotation](#rotating-the-master-key).

What a project's own keys seal (the purpose keys its KEK wraps, and the tokens, cookies and secrets those seal) also
names the project in the protected header, as `zitadel_project` (`domain.JWEHeaderProject`). A server sorts a token by
it before decrypting anything, and refuses a token without it, except one of a project an earlier release created,
whose id names no cell
([ADR 103 §5](../adrs/103-cells-ask-the-platform-who-is-calling.md#5-how-a-cell-sorts-a-credential)). The content
encryption authenticates the protected header, so changing the field makes the value fail to decrypt. Values sealed
before the field existed still decrypt; only tokens are held to it.

The algorithms follow the key (`internal/domain/encryption_key.go`): an AES-256 master key wraps with `A256KW`, a
legacy RSA master key with `RSA-OAEP-256`, and both seal with `A256GCM`. EC/Ed25519 keys, and AES keys other than 256
bits, are rejected at startup.

### Why AES and not RSA

Everything below the master key is already AES-256, which a quantum computer does not break in any practical sense
(Grover's algorithm at best halves the effective key length, leaving 128 bits). RSA is the one asymmetric primitive in
the envelope, and a large enough quantum computer running Shor's algorithm would recover an RSA private key from its
public key. The master key never needed to be asymmetric: the server that wraps a project KEK is the server that unwraps
it, and the public half is never published. An attacker who stores a database backup today could decrypt every project
KEK in it once RSA falls ("harvest now, decrypt later"); with `A256KW` they cannot. So generated keys are AES-256, and a
server whose encryption key is still RSA logs at startup:

```
WARN the master key that wraps project keys is an RSA key, which a quantum computer could break; rotate to an
  AES-256 master key (docs/operations/encryption-keys.md, "Rotating from an RSA master key") master_key_id=...
```

RSA keys keep working for decryption, so a deployment moves with an ordinary
[rotation](#rotating-from-an-rsa-master-key).

## Generating a master key

### Automatic (local development only)

If `server.master_keys` is unset **and** the master key directory is empty, the server generates an AES-256 key on
first start, writes it as a JWK to
`<server.data_dir>/master-keys/master-key.jwk` with mode `0600`, and logs a warning:

```
WARN created server master key file (generated for local/dev only; configure server.master_keys for production)
  path=.../master-keys/master-key.jwk disable_with=--disable-master-key-generation
```

Set `server.generate_master_key: false` (or pass `--disable-master-key-generation`, which outranks the config file and
the environment) to refuse that instead: a start with no configured key and an empty key directory then fails with an
error naming the directory it searched. Do that anywhere a generated key would be wrong rather than convenient — most
sharply on ephemeral storage, where each instance would otherwise mint its own key and leave the previous instance's
project KEKs unwrappable.

`server.master_keys` cannot be set from the environment, because it is a map keyed by key id and environment variables
cannot populate map keys. Any `NEXTGEN_SERVER_MASTER_KEYS_*` variable is dropped; the server logs a warning naming the
variables it ignored, since a dropped variable is what leaves the server with no key and sends it down the generation
path.

The key is reused on subsequent starts as long as `server.data_dir` persists.
`server.data_dir` defaults to a `nextgen-data` directory next to the binary; in the Docker Compose quick start it is
backed by the `nextgen-server-data`
volume. If that directory is wiped, the key is gone and every project KEK — and therefore everything encrypted under
it — is unrecoverable.

### Manual (any shared or production deployment)

Generate 32 random bytes as a symmetric JSON Web Key with your own tooling and hand it to the server through managed
secrets:

```sh
# Creates the file owner-only (0600) in the same call, also where the directory
# carries a default ACL, and refuses to overwrite an existing file ("wx").
node -e 'require("node:fs").writeFileSync(process.argv[1], JSON.stringify({kty: "oct", alg: "A256KW",
  use: "enc", k: require("node:crypto").randomBytes(32).toString("base64url")}) + "\n",
  {flag: "wx", mode: 0o600})' master-key-2026-12.jwk
```

Accepted input formats (`internal/crypto.ParseMasterKey`):

- JWK — a symmetric key (`"kty":"oct"`) of exactly 32 bytes. This is the default and the recommended form.
- Legacy, RSA: PEM — PKCS#1 (`RSA PRIVATE KEY`), PKCS#8 (`PRIVATE KEY`), or OpenSSH (`OPENSSH PRIVATE KEY`) — or a
  private RSA JWK. Accepted so existing deployments keep decrypting; see
  [Rotating from an RSA master key](#rotating-from-an-rsa-master-key).

An RSA key must be unencrypted (no passphrase); the server does not prompt for one.

## Configuration

```yaml
server:
  data_dir: /var/lib/nextgen
  master_keys:
    # The map key IS the key ID written into every JWE header. Keep it stable.
    master-key-2026-12:
      use_for_encryption: true
      file: /etc/nextgen/keys/master-key-2026-12.jwk
    master-key-2026-07:
      # decrypt-only: a legacy RSA key that still unwraps project KEKs it
      # wrapped earlier, until the re-wrap has run
      private_key: |
        -----BEGIN PRIVATE KEY-----
        ...
        -----END PRIVATE KEY-----
```

| Field                | Required                      | Description                                                                    |
|----------------------|-------------------------------|--------------------------------------------------------------------------------|
| `file`               | one of `file` / `private_key` | Path to the key file: an AES-256 JWK, or a legacy RSA key (PEM or JWK)         |
| `private_key`        | one of `file` / `private_key` | The key inline, same formats. **Takes precedence over `file`** when both are set |
| `use_for_encryption` | see below                     | Marks the key used to wrap new and re-wrapped project KEKs                     |

Rules enforced at startup (`buildMasterKey` → `domain.NewMasterKeys`):

- At least one key must resolve, otherwise the server exits with
  `no root encryption key provided`.
- Each entry must supply `file` or `private_key`, otherwise
  `either a private key or file must be provided (<id>)`.
- With **exactly one** key, that key is used for encryption regardless of
  `use_for_encryption`.
- With **more than one** key, exactly one must set
  `use_for_encryption: true`; zero yields `no key is marked for encryption` and more than one yields
  `only one key can be marked for encryption`.

All other keys are decrypt-only.

`server.master_keys` is **YAML-only**. It is a map with operator-chosen keys, so it is not bound to `NEXTGEN_*`
environment variables the way scalar settings are — use a config file (mounted from a secret) for key material.

### Master-key-directory discovery

Independently of the config file, the server scans
`<server.data_dir>/master-keys/` on every start (`ensureServerMasterKey`, creating the directory with mode `0700` if
missing) and merges every file it finds into
`server.master_keys`, keyed by file name:

| Situation                               | Result                                                                                                                                                                        |
|-----------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Config has keys                         | Directory files are added as **decrypt-only** entries (they never get `use_for_encryption`). A directory file whose name equals a config entry's ID **overwrites** that entry |
| Config has no keys, directory has files | All files are loaded; the one with the newest mtime is marked for encryption                                                                                                  |
| Neither                                 | An AES-256 key is generated at `master-keys/master-key.jwk` and marked for encryption, unless `server.generate_master_key` is `false`, which fails the start instead          |

> **⚠ The merge is not skipped when `server.master_keys` is set.** Directory
> scanning happens on every start, even for a fully explicit configuration, and
> a same-named directory file **replaces the entire config entry** rather than
> filling in its blanks — the replacement carries only `file`, so an inline
> `private_key` and a `use_for_encryption: true` on that entry are both dropped.
>
> Two failure modes follow, and neither is reported as a configuration error:
>
> - **Wrong key material, silently.** A config entry named e.g. `master-key.jwk`
>   with an inline `private_key` is replaced by the key in
>   `<data_dir>/master-keys/master-key.jwk`. The key ID is unchanged, so `kid`
>   lookups still resolve — they just resolve to a different key, and every
>   unwrap fails at use with `enc_key.decrypt_failed`.
> - **Lost encryption marker.** If the overwritten entry was the one marked
>   `use_for_encryption` and other keys are configured, startup aborts with
>   `no key is marked for encryption`.
>
> Mitigations, in order of preference:
>
> 1. Point `server.data_dir` at a directory whose `master-keys/` subdirectory is
>    empty (and has never held a generated key) for any deployment that
>    configures `server.master_keys` explicitly.
> 2. Never name a config entry after a file that exists — or could later be
>    created — in the master key directory. In particular, avoid the IDs
>    `master-key.jwk`, which is the name the dev-mode generator uses, and
>    `master-key.pem`, which it used before master keys became AES.
> 3. Prefer IDs that cannot collide with a file name at all (e.g.
>    `master-key-2026-07`, no extension).
>
> Skipping the directory merge entirely when `server.master_keys` is
> non-empty would remove the hazard; until that changes, treat the master key
> directory and explicit key configuration as mutually exclusive.

## Project key lifecycle

A project's full key set is created when the project is created (`projectService.Create`) and inserted in the same
transaction as the project, so a project never exists without one:

| Key                   | Purpose value | Wrapped by      | Used for                                     |
|-----------------------|---------------|-----------------|----------------------------------------------|
| Key encryption key    | `kek`         | The master key  | Wrapping the project's other keys            |
| Token encryption key  | `token`       | The project KEK | Opaque tokens, project and preview secrets   |
| Secret encryption key | `secret`      | The project KEK | Third-party secrets (IdP secrets, API keys)  |
| Cookie encryption key | `cookie`      | The project KEK | Flow state cookies                           |
| Token signing key     | `token`       | The project KEK | Signing tokens (EdDSA, `signing_keys` table) |

Each key is 32 bytes from `crypto/rand` (the signing key is an EdDSA key pair), wrapped and activated at creation.

Storage (`encryption_keys` and `signing_keys` tables, migration `000012_crypto_keys.sql`):

| Column                                     | Notes                                                          |
|--------------------------------------------|----------------------------------------------------------------|
| `project_id`, `id`                         | Composite primary key; `project_id` cascades on project delete |
| `key`                                      | The wrapped key — JWE compact serialization, never plaintext   |
| `algorithm`                                | `A256GCM` (`EdDSA` for signing keys)                           |
| `state`                                    | `not_active_yet` / `active` / `expired` / `removed`            |
| `purpose`                                  | `kek`, `token`, `secret` or `cookie`                           |
| `created_at`, `activated_at`, `retired_at` | Lifecycle timestamps                                           |

One partial unique index per purpose (`uq_keks_active_per_project`,
`uq_token_encryption_keys_active_per_project`, and so on) enforces at most one
`active` key per purpose per project.

Read path — `keyService.GetProjectCrypter(ctx, projectID, purpose)`:

1. Load the project's `active` row for that purpose.
2. Decode the JWE header of `key` to get the wrapping `kid`.
3. If `kid` matches a configured master key, unwrap with it. Otherwise treat
   `kid` as another key **in the database** and resolve it recursively — this is what resolves a purpose-scoped key
   through its project KEK, and what allows deeper key hierarchies.
4. Verify the unwrapped key is exactly 32 bytes and build an AES-256-GCM crypter whose own key ID is the key's ID.

That key ID is what lands in the `kid` header of everything the key encrypts (tokens, third-party secrets), so the same
header-driven lookup works one layer down.

## Rotating the master key

Rotation is driven entirely by configuration; there is no API call or CLI command for it.

1. **Add** the new key to `server.master_keys` with
   `use_for_encryption: true`, and **keep** the previous key in the config with
   `use_for_encryption` unset (or absent).
2. **Restart** the server. From that moment new project KEKs are wrapped with the new key, and old ones still unwrap
   with the retained predecessor.
3. **Re-wrap runs automatically.** After the HTTP listener starts, a server with more than one master key configured
   runs `keyService.MigrateToLatestMasterKey` in the background (with one key there is nothing to re-wrap, and a
   start does not look): it pages through every row in `encryption_keys` (100 at a time, ordered by ID), and for each row
   whose `kid` points at a configured master key that is *not* the current encryption key, it unwraps with the old key,
   re-wraps with the new one, and updates the row. Rows already wrapped by the current key, and rows wrapped by a
   project KEK rather than a master key, are skipped. A project KEK whose `kid` names no configured master key (say,
   a second rotation replaced the previous key before the first one finished) cannot be re-wrapped: it is reported
   as an error naming the KEK and the missing key, and the scan does not log `master key migration done`.
4. **Confirm** completion in the logs:

   ```
   INFO  migrate keys to latest master key
   INFO  master key migration done rewrapped=<n>
   ```

   Each key that fails is logged as `failed to re-wrap key` with its `key_id` and the `master_key_id` that wraps it,
   followed by one `error during master key migration`. Failures are **not fatal** — the server
   keeps serving, and the migration is retried on the next start.
5. **Remove** the old key from configuration only after a clean migration run.

The plaintext key material is unchanged by rotation, so nothing encrypted *by* a project KEK or a purpose-scoped key has
to be re-encrypted. Only the small wrapped-key column is rewritten, which is why routine rotation is cheap.

A cell's own Ed25519 signing key, the one it signs its calls to the platform with
([ADR 103 §7](../adrs/103-cells-ask-the-platform-who-is-calling.md#7-cells-are-enrolled-and-every-call-is-signed)),
is wrapped by the master key too, in `cell_signing_keys`. The re-wrap covers it and counts it in `rewrapped`. A cell
that cannot unwrap its key cannot ask the platform anything, so a key in use whose `kid` names no configured master key
is reported as an error, as a project KEK is; a retired one, which is never read again, is left as it is. If it is the
key the cell signs with, the cell does not start and logs `failed to decrypt the cell's signing key` with `key_id` and
`master_key_id`. The signing key itself does not change, so the platform keeps accepting it.

### Rotating from an RSA master key

Deployments set up before master keys became AES-256 have an RSA master key. Moving to AES is an ordinary rotation with
an AES key as the new one; nothing else changes, and no data is re-encrypted.

Before you start: a server version older than AES master keys cannot load an AES key or unwrap a project KEK wrapped
with `A256KW`. Once the first KEK is re-wrapped, rolling back to such a version loses access to the database, even with
both keys configured. Rotate only when every version you might roll back to, and every server still serving the same
database, reads AES master keys.

1. Generate an AES-256 JWK ([Manual](#manual-any-shared-or-production-deployment)) under a new ID, e.g.
   `master-key-2026-12`.
2. Add it with `use_for_encryption: true`, keep the RSA key as decrypt-only, and restart. The startup warning about an
   RSA encryption key goes away.
3. The background re-wrap moves every project KEK from `RSA-OAEP-256` to `A256KW` (step 3 above). It runs once when a
   server starts, does not stop the server when it fails, and its `master key migration done` line covers only the
   server that logged it: a server still encrypting with RSA can create an RSA-wrapped KEK after that scan. So wait
   until every server of the deployment runs with the AES key for encryption, start one of them once more, and go on
   only when that start logs `master key migration done rewrapped=0` with no `error during master key migration`.
   With no RSA writer left, nothing can be wrapped with RSA after that scan.
4. Remove the RSA key from the server's configuration.
5. Keep the RSA key itself, offline, until every database backup taken before the re-wrap finished (step 3) has expired:
   a backup taken during the re-wrap can hold both RSA- and AES-wrapped keys, restoring it needs the RSA key, and without
   it the backup cannot be decrypted. Then destroy it and every copy (password manager, CI secrets,
   files).

The rotation removes RSA from every envelope from now on; it does not replace the project KEKs, which keep their key
material under the new wrapping. A copy of an RSA-wrapped KEK taken before the re-wrap finished (a backup, a database
dump) therefore stays exposed to "harvest now, decrypt later", and so does what that KEK encrypts later, for as long as
the copy exists. Expiring a backup does not revoke a copy someone already took. Replacing project KEKs is a separate
rotation the server does not do yet.

On a local data directory that the generator filled before this change, `master-keys/master-key.pem` keeps working as
it is: the server adopts every file in the directory and only generates a key when it is empty. Configure an AES key as
above to rotate it, or start the local database over. Because the server adopts every file there, step 4 means moving
`master-key.pem` out of `master-keys/` (to the offline storage of step 5) and restarting, not just editing the
configuration.

For the hosted cloud, `apps/cloud/setup-secrets.sh --force <environment>` mints an AES key and sets the RSA key as the
previous one (runbook, "Rotating the master key").

### Cautions

- **Do not remove a master key before the project KEKs it wrapped are migrated.** A KEK whose `kid` is no longer
  configured is skipped by the migration (it is indistinguishable from a key wrapped by another database key) and fails
  at use with `enc_key.decrypt_failed` / `enc_key.not_found`.
- **Do not rename a key ID as part of rotation.** Rotation means adding a *new*
  ID; changing an existing ID orphans its ciphertexts.
- **Keep retired keys until migration is verified**, then destroy them deliberately — a retained compromised master key
  is a live risk (ADR 039).
- **Back up the master key separately from the database.** A backup of the database alone is useless without the master
  key; a leak of both together exposes every project KEK.

For compromise handling — including the case where the master key *and* the database are both exposed, which requires
new keys and re-encryption of the data itself rather than just re-wrapping — follow
[ADR 039 §2](../adrs/039-signing-key-rotation-and-incident-response.md).

## Errors

| Code                         | Meaning                                              |
|------------------------------|------------------------------------------------------|
| `enc_key.not_found`          | No key row for the requested ID/project/state        |
| `enc_key.decrypt_failed`     | Unwrap failed, or the unwrapped key was not 32 bytes |
| `enc_key.encrypt_failed`     | Wrapping failed during rotation                      |
| `enc_key.unknown_alg`        | Key stored with an algorithm other than `A256GCM`    |
| `enc_key.no_replacement_key` | A key was retired without a successor                |

Startup errors from key configuration are plain `server: …` errors and abort the process.

## Where this lives in the code

| Concern                                                                      | Location                                                                              |
|------------------------------------------------------------------------------|---------------------------------------------------------------------------------------|
| `MasterKey` / `MasterKeys`, `EncryptionKey`, wrap/unwrap, rotation primitive | `internal/domain/encryption_key.go`                                                   |
| Master key parsing (AES JWK; legacy RSA PEM / OpenSSH / JWK)                 | `internal/crypto/key_parser.go` (`ParseMasterKey`)                                    |
| Config shape                                                                 | `cmd/server/config.go` (`MasterKeyConfig`)                                            |
| Master key directory handling and dev key generation                         | `cmd/server/runtime.go` (`ensureServerMasterKey`)                                     |
| Startup wiring and validation                                                | `cmd/server/server.go` (`buildMasterKey`)                                             |
| Key lookup by purpose, crypter construction, rotation job                    | `internal/service/keys.go`                                                            |
| Project key set creation                                                     | `internal/domain/project.go` (`GenerateNewKeySet`), `internal/service/project.go`     |
| Schema                                                                       | `internal/storage/dialect/postgres/migration/sql/000012_crypto_keys.sql`              |

## See also

- [Configuration reference](../quick-start/configuration.md#encryption-keys)
- [`nextgen.example.yaml`](nextgen.example.yaml)
- [ADR 029 — Cryptography, secrets and key lifecycle](../adrs/029-cryptography-secrets-and-key-lifecycle.md)
- [ADR 039 — Signing key rotation and incident response](../adrs/039-signing-key-rotation-and-incident-response.md)