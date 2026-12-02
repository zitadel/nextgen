# ADR 095: Personal Access Tokens

> **Status:** Proposed
> **Date:** 2026-12-02
> **Amends:** [ADR 036](036-api-credential-planes.md), amendment of
> 2026-11-25 (how its four PAT conditions are met),
> [ADR 048](048-wide-events-internal-audit-primitive.md) §5 (the
> `pat_shared` row)
> **Related:** [ADR 094](094-project-permission-model.md) §5 and §12 step 7,
> [ADR 053](053-cross-project-principals.md) §9,
> [ADR 082](082-oauth-and-oidc-server.md) §7,
> [ADR 092](092-mcp-server.md) §6,
> [ADR 033](033-internal-permission-management.md) §3,
> [identity model](../design/api/identity-model.md#principals),
> [#288](https://github.com/zitadel/nextgen/issues/288),
> [#3482](https://github.com/zitadel/nextgen/issues/3482)

## Context

An agent with no person at the keyboard (a CI job, a scheduled task, a coding
agent in a cloud container) can reach the management API and the MCP endpoint
only with a project secret. A project secret stands for every scope, cannot
be narrowed, names no person in events, and reaches only its own project.

A person's OAuth token (ADR 082) has none of those faults, but it lives five
minutes and ends with the session it was issued in. Refreshing it needs a
client that holds a refresh token and a person who consented.

ADR 036's amendment of 2026-11-25 admits personal access tokens as a bridge,
on four conditions: a required expiry, the owner as the event's actor,
revocation, and never a client's identity. ADR 094 §5 says a PAT acts as its
owner, capped by its scopes, and waits for its own record. This is that
record.

The identity model draft gives PATs to principals, and turns `sk_proj` and
`sk_team` into PATs with an owner type. It predates the 2026-11-25
amendment. Where the two differ, this ADR follows the amendment.

## Decision

### 1. A PAT is a person's credential on the platform

- Its owner is a person homed in the platform project: someone who signs in to
  the Console. A customer project's own users hold none.
- Its record is in the platform project, beside the person's sessions.
  Nothing about a PAT is stored in a workload project.
- It reaches a project only through its owner's grants there: owning teams,
  grants, team grants, the operator path. So one PAT works across every
  project its owner works on.
- It is not a principal. The resolver sees the owner, `(user, <owner id>)`.
  A PAT has no grants of its own and copies none (ADR 033 §3), so ADR 053
  §9's "platform-homed automation" is still not available. A PAT is the
  person, held to less.

### 2. What it may do

- **Scopes.** A PAT is created with one or more scopes. Each must be one a
  person's token can be used for (`PersonScopes`, the list the MCP endpoint
  advertises). Its scopes never change.
- **Ceiling, never grant.** The scopes cap what the owner's grants allow at
  the moment of each call. A PAT whose owner loses a role loses what that role
  gave, on the next call.
- **The same operations as a person's token.** The API takes a PAT on exactly
  the operations it takes a person's OAuth token on (today the Console
  session's set, after ADR 094 §5 the management class). Each scope an
  operation names must be among the PAT's, and a refusal names the missing
  scope.
- **Through the MCP endpoint** a PAT is a person's credential, not a
  machine's: the tool list is cut to its scopes, and a destructive call from a
  client that cannot answer the question is refused (ADR 092 §6, ADR 094 §5's
  first stage).

### 3. Lifetime

- `expires_at` is required, and at most 90 days after creation.
- It cannot be extended. A person replaces a PAT by creating another and
  revoking the old one.
- A PAT also stops working when it is revoked, when its owner is deleted (the
  record goes with the user), and while its owner is not `active`
  (suspended, deactivated, pending purge). The owner's status is read on
  every call.

### 4. Shown once, never stored

- A PAT is `zpat_` followed by a JWE sealed with the platform project's token
  key. The JWE carries the record's id (`jti`), the owner, the scopes and the
  expiry: the same format, and the same verify path, as a project secret.
- The `zpat_` prefix lets secret scanners and the server tell a PAT from
  other bearers without decrypting it.
- The create response returns it once (`x-zitadel-returns-secret`). The
  server stores the record (`tokens`, type `personal_access_token`) and a
  name, never the token, its hash or any part of it. A list returns the
  records.
- Every call reads the record, so revocation takes effect on the next call.

### 5. Who creates, lists and revokes

- **Created only from a Console session**, by its owner, for themselves.
  Neither a person's OAuth token nor a PAT may create one:
  - A PAT outlives the consent and the session it was made in. A client
    granted a person's token through consent could otherwise turn five
    minutes into ninety days.
  - Consent grants all requested scopes or none until scope choice ships, and
    MCP clients ask for every scope the endpoint lists. So a "create PAT"
    scope that the consent screen never preselects cannot be enforced yet.
  - A PAT that could create PATs would let a leaked one outlive its own
    expiry.
- **Listed and revoked by the owner** with any credential of theirs that
  carries the scope: a Console session, a person's token, or a PAT (a PAT may
  revoke itself). Listing asks `personal_access_token.read`, revoking
  `personal_access_token.delete`. Revoking a PAT that is not the caller's
  answers as for one that does not exist.
- Nobody else manages a person's PATs in this ADR. Deactivating or deleting
  the person ends all of them at once; that is the administrator's and the
  operator's lever until a "manage another person's PATs" operation is
  decided.

### 6. Events

- Creating a PAT records `auth.token.issued` on the token, with the owner as
  actor and the PAT's scopes, type, name and expiry in its payload.
- Revoking one records `auth.token.revoked`, with whoever revoked it as actor.
- Every event of a call made with a PAT names the owner as `actor_id`, the
  owner's kind (`human`) as `actor_type`, the PAT's id as `token_id`, and
  `pat_shared` as `delegation_type`. So "what did this PAT do" is a filter on
  `token_id`, and "what did PATs do" one on `delegation_type`.
- ADR 048 §5's row for `pat_shared` names a `client_id` from an
  `on_behalf_of_app`. A PAT is never bound to an application (ADR 036), so
  that `client_id` stays empty.

### 7. Where this sits in ADR 094's sequence

This is ADR 094 §12 step 7. It may land before steps 2 to 6: it opens no
operation a person's token does not already reach, and holds a PAT to the same
scope rule. What it changes is how long a stolen credential works, bounded by
§3 and by revocation.

### 8. Machine identities, not built here

An agent or service acting as itself still needs, besides this ADR: a
`client` principal type in the catalog (the `agent` type renamed, identity
model), with an owner, a user or a team, and suspension when that owner goes;
grants and team memberships keyed by principal type
(`team_memberships.user_id` today); a credential that is not a person's (a
client key, a client secret, or workload identity federation, #3482); the
`act` claim when it acts for its owner, and never more than its owner then
(ADR 082 §7); `service` as its events' `actor_type`; and the obligations ADR
053 §9 lists for platform-homed automation: storage, issuance, rotation,
revocation, introspection mapping, resolver behaviour and tests in every
dialect. None of it is built by this ADR.

## Consequences

### Positive

- A CI job or a remote agent can hold a credential that names a person, is
  capped by scopes, expires and can be revoked.
- No new verify path: a PAT is introspected as a project secret is, then
  authorized as a person's token is.
- The project secret can shrink to an application's sign-in calls and local
  development once people have moved (ADR 094, related decisions).

### Negative / Risks

- A leaked PAT works for up to 90 days unless it is revoked. Its scopes and
  its owner's grants bound it, and its events name it.
- Every call with a PAT reads the token record and the owner's status: two
  reads where a project secret needs one.
- A PAT is a JWE of a few hundred bytes, longer than an opaque secret.
- Creating a PAT needs the Console, so until it has a screen for it, the only
  caller is a browser with a Console session.

## Rejected alternatives

### An opaque random secret, stored hashed

The usual shape (`ghp_…`). It needs a hash column and index on `tokens` in
three dialects, and a second verify path. A JWE stores nothing secret either,
and its verify path exists.

### A PAT per project

A person works on many projects through teams and grants, and a project's own
users are not the people who manage it. A per-project PAT would also put a
person's credential in a customer's project.

### Creating a PAT with a person's OAuth token under a scope never preselected

Right once a person can choose scopes on the consent screen. Until then every
MCP client would be granted it with the rest. Revisit with scope choice, for
`zitadel login` users who want a PAT from the command line.

### A PAT without expiry, or with a year

ADR 036 makes expiry a condition. A year is common, but a PAT is a bridge to
workload identity and machine identities, and 90 days bounds a leak.

### Its own principal with a copy of the owner's grants

ADR 033 §3 forbids copying an owner's permissions to an agent, and the copy
would outlive a role the owner lost.

## Documentation impact

- ADR 036: the operator row and the 2026-11-25 table point here.
- ADR 094 §5: the PAT column is admitted by this ADR.
- The API reference for the three operations; the guide for an agent's
  credential.
- `docs/design/api/identity-model.md`: PATs belong to a person, per this ADR.
- `apps/cli/skills/zitadel-cli/SKILL.md`, once the CLI uses a PAT.
