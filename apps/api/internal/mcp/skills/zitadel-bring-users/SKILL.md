---
name: zitadel-bring-users
description: >-
  Move an app's existing users into a Zitadel project with importUsers, with
  their password hashes so they keep their passwords: recipes for Clerk,
  Auth0, Supabase, Firebase, Cognito, NextAuth and an app's own users table,
  the hash formats Zitadel reads, and what to do when there are no hashes.
  Read it before the first importUsers of a task.
---

# Bring an app's users into Zitadel

`importUsers` creates or updates up to 500 users per call, each with its
attributes, an optional password hash and optional identity provider links.
A user keeps their old password: the first sign-in that matches it stores a
new hash with the project's own method. A user without a hash signs in
another way (see "Without hashes").

```mermaid
flowchart TD
  A[Find where the app's users are] --> B{Does the export carry password hashes?}
  B -- yes --> C[Turn each hash into a format Zitadel reads]
  C --> D["importUsers with password.encoded_hash, 500 users a call"]
  B -- no --> E[importUsers without a password]
  D --> F{Every user created, updated or unchanged?}
  E --> F
  F -- no --> G[Fix the failed users and send them again]
  G --> F
  F -- yes --> H[Users sign in with their old password, rehashed at once]
  E --> I[Users sign in through the app's vouch, or reset by email]
```

You need the project's admin role and the `user.write` scope, or the
project's secret.

## 1. Before the first call

- **The source is an application.** `source` is the slug of an application
  of the project, the app the users come from. Each user is linked to
  `app:<source>` by the id they had there, so a second import of the same
  users updates them instead of making copies. Create the application first
  if the project has none for this app (`skill://zitadel-login-config/SKILL.md`).
- **Attributes follow the schema.** `attributes` must validate against the
  user schema (`schema`; left out, the one the project's sign-up uses). Read it with
  `getLoginConfig` or `getSchema` and map the export's columns onto it.
  An email already used by another user fails that user.
- **Pass on what the source verified.** `email_verified: true` records the
  `email` attribute as proved, which mail such as a password reset needs.
  Set it only where the export says the email was verified.
- **Signed in as an agent, each call waits for a person.** `importUsers`
  gives people a way in, so called with your OAuth token it answers `403
  auth.approval_required` with an `approval_url`. Give the user that link;
  once they approve, send the **same call with the same arguments** again.
  Every batch of 500 is its own approval. For more than a few batches, write
  a script that calls `POST /api/v1/users/import` with the project's secret,
  which needs no approval, and let the user run it.
- **Never print, log or store a hash anywhere but the call.** Read the export
  from the user's disk, send it, and delete any file you wrote.

## 2. The call

```json
{
  "body": {
    "source": "shop",
    "users": [
      {
        "id": "user_2a8f",
        "attributes": { "email": "ana@example.com", "given_name": "Ana" },
        "email_verified": true,
        "password": { "encoded_hash": "$2a$10$..." },
        "identity_links": [ { "idp_id": "idp_01...", "subject": "1093..." } ]
      }
    ]
  }
}
```

The answer is `200` with one result per user, in order: `status` is
`created`, `updated`, `unchanged` or `failed`, with `user_id`, and `code`
and `message` when it failed. One user failing never stops the others: send
the failed ones again once fixed. A whole call fails only when it cannot
start, for example a `source` that names no application (`400 user.invalid`).

A user already linked to `app:<source>` by that `id` is **updated**: its
attributes are replaced by the ones sent, and a password is set only if it
has none yet, so a re-import never undoes a password the user changed.

`identity_links` names an identity provider of the project and the user's
subject there, such as their Google `sub`: the user can then sign in with
that provider at once.

## 3. Hash formats

`password.encoded_hash` takes these. A hash cheaper than the project's method
is fine: it is rehashed at the first sign-in. The maximums are the server's
defaults; a hash above one, or one that cannot be read, fails with
`user.password_hash_invalid`, and an unknown format with
`user.password_hash_unsupported`.

| Format | Looks like | Notes |
|---|---|---|
| bcrypt | `$2a$10$...`, `$2b$`, `$2y$` | cost up to 16 |
| argon2id, argon2i | `$argon2id$v=19$m=65536,t=3,p=4$<salt>$<hash>` | |
| scrypt | `$scrypt$ln=15,r=8,p=1$<salt>$<hash>` | ln up to 20, r 8 |
| PBKDF2 | `$pbkdf2-sha256$<rounds>$<salt>$<hash>` | also sha1, sha512; up to 5,000,000 rounds |
| SHA-crypt | `$5$rounds=5000$<salt>$<hash>`, `$6$...` | up to 1,000,000 rounds |
| MD5-crypt | `$1$<salt>$<hash>` | |
| salted MD5 | `$md5salted-suffix$<salt>$<base64 hash>`, `-prefix` | |
| phpass (WordPress before 6.8) | `$P$...`, `$H$...` | |
| Drupal 7 | `$S$...` | |
| Firebase scrypt | `$firebase-scrypt$mem_cost=14,rounds=8$<signer key>$<salt separator>$<salt>$<hash>` | see Firebase |

## 4. Recipes

### Clerk

Clerk's dashboard export (Settings, then Export users) is a CSV with
`password_digest` and `password_hasher` columns. Its API and CLI exports
carry no hashes, so ask the user for the dashboard CSV.

- `id` is the import `id`; `primary_email_address`, `first_name`,
  `last_name`, `username` map to attributes.
- `password_hasher` `bcrypt`: send `password_digest` as it is. Other values
  are hashes Clerk itself imported: `argon2id`, `argon2i` and `scrypt_firebase`
  map to the formats above; anything else, leave the password out.
- Users with an empty digest signed in another way: leave the password out.

### Auth0

The Management API's user export (a `users-exports` job) carries no hashes.
The hashes come only through a support ticket on a paid plan, as a file
Auth0 encrypts to the user's PGP key, one JSON object per line with `_id`,
`email`, `email_verified` and `passwordHash`.

- `passwordHash` is bcrypt (`$2b$10$...`): send it as it is.
- Use the `user_id` the app knows, such as `auth0|64f1...`, as `id`: it is
  the `sub` the app sees, and the id the app vouches with later. The hash
  file's `_id.$oid` is the part after `auth0|`: match the two files by it.
- Users from social connections (`google-oauth2|...`) carry no hash; link
  them with `identity_links` when the project has that provider.

### Supabase

The users are in the `auth.users` table of the project's Postgres. With the
database URL the user gives you:

```sql
select id, email, email_confirmed_at is not null as email_verified,
       encrypted_password, raw_user_meta_data
from auth.users
where deleted_at is null;
```

- `encrypted_password` is bcrypt (`$2a$10$...`): send it as it is; it is
  empty for users who never set a password.
- `auth.identities` (`provider`, `provider_id`, `user_id`) lists their social
  sign-ins, for `identity_links`.

### Firebase

`firebase auth:export users.json --format=json --project <project-id>` writes
every user with `localId`, `email`, `emailVerified`, `passwordHash` and
`salt`. The project's hash parameters are in the Firebase console:
Authentication, Users, the menu above the list, Password hash parameters.
They give `base64_signer_key`, `base64_salt_separator`, `rounds` and
`mem_cost`. Build each user's hash as

```
$firebase-scrypt$mem_cost=<mem_cost>,rounds=<rounds>$<base64_signer_key>$<base64_salt_separator>$<salt>$<passwordHash>
```

with the four values as base64, just as Firebase gives them. `localId` is the
import `id`. `providerUserInfo` lists social sign-ins, for `identity_links`.

### Cognito

Cognito never gives out password hashes. Import the users without a
password (`sub` as `id`; `ListUsers` or a CSV export for attributes), then
have them sign in through the app's vouch (see "Without hashes").

### NextAuth (Auth.js) or the app's own users table

Read the app's users table and find how it hashes: look at the sign-up code
for `bcrypt`, `argon2`, `scrypt` or `pbkdf2`.

- bcrypt and argon2 hashes are already in the formats above.
- Node's `crypto.scrypt` stores salt and key the app's own way: rebuild them
  as `$scrypt$ln=<log2 N>,r=<r>,p=<p>$<base64 salt>$<base64 key>`.
- Django's `pbkdf2_sha256$<rounds>$<salt>$<hash>` becomes
  `$pbkdf2-sha256$<rounds>$<base64 of the salt's bytes>$<hash>`.
- The `accounts` table of the NextAuth adapter (`provider`,
  `providerAccountId`) lists social sign-ins, for `identity_links`.
- Plain SHA-256 or MD5 without a salt, or a hash with a secret pepper, is
  not readable: leave the password out.

## 5. Without hashes

A user imported without a password cannot sign in with one yet. Two ways in:

- **The app vouches for them.** Until the app's own sign-in goes away, the
  app signs them in as before and vouches for them to Zitadel, which finds
  them by the `app:<source>` link this import made.
- **They set a new password by email**, once the project sends email.

Tell the user which of their users got no password, and why.

## 6. Check the result

- Every result `failed` names its `code`; `user.already_exists` is an email
  another user has, `user.invalid` a bad attribute, id or identity provider.
- `listUserIdentityLinks` on a user shows the `app:<source>` link.
- `listEvents` with `event_type=user.created` shows each import with
  `source: "import"`; the hash is never in an event.
- Ask the user to sign in once with an old password: it works, and the
  stored hash moves to the project's method.
