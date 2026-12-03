# ADR 095: Personal Access Tokens

> **Status:** Proposed
> **Date:** 2026-12-02
> **Amends:** [ADR 036](036-api-credential-planes.md), amendment of
> 2026-11-25 (how its four PAT conditions are met),
> [ADR 048](048-wide-events-internal-audit-primitive.md) §5 (the
> `pat_shared` row)
> **Related:** [ADR 094](094-project-permission-model.md) §5 and §12 step 7,
> [ADR 053](053-cross-project-principals.md) §9,
> [ADR 082](082-oauth-and-oidc-server.md) §7 and §8,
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
amendment. Where the two differ, this ADR follows the amendment. Its "one
hash, one verify path" for secrets is what §4 builds.

The user decided on 2026-12-02 that the CLI, the API and MCP matter more
than the Console for creating one, and that the lifetime limit becomes a
policy later.

## Decision

### 1. A PAT is a person's credential on the platform

- Its owner is a person homed in the platform project: someone who signs in
  to the Console. A customer project's own users hold none.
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
  advertises), except `personal_access_token.create` (§5). Its scopes never
  change.
- **Ceiling, never grant.** The scopes cap what the owner's grants allow at
  the moment of each call. A PAT whose owner loses a role loses what that role
  gave, on the next call.
- **The same operations as a person's token.** The API takes a PAT on exactly
  the operations it takes a person's OAuth token on (today the Console
  session's set, after ADR 094 §5 the management class), except creating a
  PAT (§5). Each scope an operation names must be among the PAT's, and a
  refusal names the missing scope.
- **Through the MCP endpoint** a PAT is a person's credential, not a
  machine's: the tool list is cut to its scopes, and a destructive call from a
  client that cannot answer the question is refused (ADR 092 §6, ADR 094 §5's
  first stage).

### 3. Lifetime

- `expires_at` is required, and at most 90 days after creation. The limit is
  one constant now and is meant to become a policy setting later; raising it
  then breaks nobody, lowering it would.
- It cannot be extended. A person replaces a PAT by creating another and
  revoking the old one.
- A PAT also stops working when it is revoked, when its owner's password is
  set (below), when its owner revokes their consent to the client that
  created it (below), when its owner is deleted (the record goes with the
  user), and while its owner is not `active` (suspended, deactivated, pending
  purge).
- **Setting the owner's password ends their PATs**, in the transaction that
  stores the password (decided 2026-12-02, see Risks). A person, or an
  administrator for them, sets a new password when they fear someone else
  got in, and a PAT created in the meantime must not outlive that.
  - Every password set for a user who exists goes through one action
    (`SetPasswordUserAction`), and that action ends them. The person's own
    change and the reset through a login flow are not built; they will set
    the password through the same action and so end PATs without further
    work.
  - **On a default deployment nothing triggers it yet.** `setUserPassword`
    is the only operation that replaces a password, and it takes a project
    secret only: no session, no person's token and no PAT. The reserved
    platform project mints no secret unless someone deliberately creates one
    (ADR 053 §9). So until the change or the reset exists, or ADR 094 opens
    `setUserPassword` to a person's credential, a PAT's owner ends it by
    revoking it, and the rule protects a deployment that holds a platform
    secret.
  - The delete runs only for the platform project's people, who alone hold
    PATs (§1); a password set in any other project costs no statement. On
    Spanner it forces an index on a token's user (`idx_tokens_user`), so it
    locks that person's rows and not the project's other tokens.
  - Ends nothing: creating a user with a password, in a flow or by the
    bootstrap import (they hold no PAT yet), and storing the rehash of an
    outdated hash at sign-in (the password is the same).
  - It ends the PATs that have not expired; expired records stay for the
    purge. It records one `auth.token.revoked` for all of them (§6).
  - **No credential from before the password set creates a PAT.** Ending the
    PATs alone is undone a moment later from the same session, so the rule
    has a second half: creating one is refused, with
    `tkn.pat_sign_in_required` and the reason `password_set_after_sign_in`,
    when the session the credential stands in last proved a credential
    before the person's current password was set. That is the Console
    session itself, and for a person's token the session it was issued in,
    however often the token was refreshed. The person signs in again, and
    both paths create one. The session and the token go on doing everything
    else: a password set ends neither today.
    - The same refusal code as the window's (§5), with a `reason` in its
      details: the caller's remedy is the same, a new sign-in.
    - A sign-in may read up to five seconds earlier than its password and
      still count: a registration writes both in one transaction, and the
      two times come from different clocks.
    - The check runs in the transaction that stores the PAT. On SQLite and
      Spanner a password set that commits first is then always seen. On
      Postgres a set that commits between the check and the creation's
      commit still lets the PAT through; closing that needs a lock on the
      person's row that the password write waits for, and is not built.
  - **This breaks a CI job or an agent that uses one of the person's PATs.**
    That is the price of the rule, and the same as for a revocation: the next
    call answers `401`, and the person creates a new PAT (from a session,
    after a recent sign-in, §5).
  - **An account with no password** (passkeys only, or an identity provider)
    has no such event today: no operation removes a passkey or a link to an
    identity provider (#884). Its owner ends PATs by revoking them, an
    administrator by deactivating the account. When those operations exist,
    removing a passkey and removing a link each end the person's PATs the
    same way, whether or not it was the last one: taking a way of signing in
    away is what a person does about a lost device or a taken-over provider
    account. Adding a passkey or a link does not: it is routine, and it is
    also what an intruder does, so ending PATs on it would protect nobody and
    break jobs. Giving such an account a password is a password set, and
    ends them.
- **Revoking a consent ends the PATs its client created** (decided
  2026-12-03). `revokeMyConsent` (ADR 082, amendment of 2026-12-02) ends,
  in its transaction, every PAT of the person whose record names the
  consent's client, as it ends the client's refresh grants: by client, so
  revoking any one of the client's consents ends all of them. A person who
  stops trusting an app would otherwise leave it holding a credential that
  works for up to 90 days.
  - It ends the PATs that have not expired and records one
    `auth.token.revoked` for them (§6). A PAT created from a Console session
    names no client, and one created by another client names that one:
    neither ends.
  - A password set for the person revokes every consent of theirs, after it
    has ended all their PATs in the same transaction, so the consents find
    none left and record no second event.
  - It runs only in the project whose people hold PATs (§1); revoking a
    consent anywhere else costs no statement.
  - An access token the client already holds lives out its few minutes
    (ADR 082) and can still create a PAT in that time; only the session
    revokes a consent, and nothing ends that token sooner.
- A person holds at most 50 PATs that have not expired; creating one more is
  refused until they revoke one. Expired records stay until a purge, which
  is a follow-up, and are not counted.
- **PATs are off until a server switches them on**:
  `personal_access_tokens.enabled`, off by default as `oauth.enabled` is.
  Off, their three operations answer `not_implemented` and no `zpat_`
  bearer is taken.

### 4. An opaque secret, stored as a hash

- A PAT reads `zpat_<id>_<secret><checksum>`:
  - `<id>` is its record's ID without the `tkn_` prefix, so the server finds
    the record without a search;
  - `<secret>` is 43 base62 characters from the system's random source, 256
    bits;
  - `<checksum>` is 6 base62 characters of the CRC-32 of everything before
    it, so a scanner recognises a PAT and a mistyped one is refused without a
    lookup.
- The record (`tokens`, type `personal_access_token`) stores the SHA-256 of
  the secret, never the PAT or the secret. The random secret needs no slow
  hash. A verification compares the hashes in constant time.
- The create response returns the PAT once (`x-zitadel-returns-secret`). A
  list answers the records.
- **What a call costs.** Every call reads the record by its key, then the
  owner's status: two point reads, so a revocation takes effect on the next
  call. No key is involved, so replacing the platform project's keys leaves
  every PAT working, and a copy of the table holds nothing a caller can use.

### 5. Who creates, lists and revokes

- **Created by the owner, for themselves, through the API**, from the CLI,
  an MCP client or the Console. A Console session may, and so may a
  person's OAuth token that carries `personal_access_token.create`.
- **A session creates one only after a recent sign-in** (decided 2026-12-02,
  see Risks): the person proved a credential in that session within the last
  15 minutes. Later the request answers `403` `tkn.pat_sign_in_required`,
  whose details name the window (`max_age_seconds`), and the person signs in
  again. It is no `401`: the session is still good, and an SDK clears its
  cookie on one.
  - **What counts is the newest verification of a credential factor** of the
    session (password, passkey or identity provider), read from the session's
    record on the call. A sign-in sets it, and so does a step-up that
    verifies a credential again. The identifier alone is no credential.
  - **Not the session's age, nor its token's.** A sign-in against an existing
    session exchanges into a new token without any new proof when the
    session's factors already complete it, so both can be renewed by whoever
    holds the session. For the same reason a step-up attempt now keeps the
    verification time of each factor it inherits from its session; it used
    to stamp them as verified at its own creation.
  - **A person's OAuth token is not held to the window.** Its gate is the
    create scope, ticked on the consent step, which is asked as a sign-in
    flow completes. The token may be refreshed for as long as its grant
    lives, which is what the CLI needs.
  - The window is one constant, like the lifetime, and may become a policy
    setting with it.
- **The create scope is never preselected** on the consent step (ADR 082
  §8 ticks reads only), so a person ticks it on purpose for a client they
  trust to hand out a credential in their name. **Nor is it granted without
  the consent step**: a first-party client, asked no consent otherwise, is
  shown the step when its request names this scope.
- **A PAT holds no scope the token that created it lacks.** A person's token
  with `user.read` and `personal_access_token.create` creates a PAT with
  `user.read` at most. A Console session carries no scopes, so it may give
  any of §2's.
- **A PAT never creates a PAT**, and never holds
  `personal_access_token.create`: a leaked one cannot outlive its own expiry.
- **The client is recorded.** The record and its `auth.token.issued` event
  name the client of the token that created it (`client_id`), and a list
  answers it. A Console session's PAT names none.
- **A PAT outlives the session that made it, not its client's consent.** It
  is meant to outlive the session and the client's tokens: that is why it
  exists. Its own expiry and revocation end it, and the list shows which
  client made each. Revoking the person's consent to that client ends it
  too (§3), as it ends the client's refresh grants.
- **The CLI signs in as the server's own client.** `zitadel login` presents
  `<platform issuer>/cli-client.json` as its client ID (ADR 082 §9). The
  platform issuer serves that document and answers that one URL from
  memory without fetching it, so the CLI signs in to a local or
  self-hosted server with no outside host and no domain to agree on. It is
  a public client with a loopback redirect and PKCE, never first-party, so
  the person sees the consent step. It is served where the platform issuer
  admits client documents (`oauth.client_documents`), on no other
  project's issuer, and its host is not held to
  `oauth.client_document_hosts`, which names whose documents may be
  fetched. Every other URL on the server's origin still names no client.
- **Signing out forgets the sign-in on the device.** The server has no
  revocation endpoint and no operation that ends a grant yet, so
  `zitadel logout` deletes the stored tokens and the refresh token lives
  until it expires; when either exists, logout calls it.
- **Asking the person through the MCP endpoint follows ADR 094 §5.**
  Creating a PAT is a marked call with a scope of its own, so that scope is
  the gate: the endpoint asks where the client can answer, and a client that
  cannot is served because its token carries the scope. It does so now,
  ahead of ADR 094 §12 step 5, for this one operation, which the spec marks
  `x-zitadel-asks`: a PAT leaves the audience of the token that created it
  (see Risks), so the person is asked where they can be.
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
  actor, the creating client as `client_id`, and the PAT's scopes, type and
  expiry in its payload. Its name stays out of the event, as user text does.
- Revoking one records `auth.token.revoked`, with whoever revoked it as actor.
- A password set that ends a person's PATs (§3) records one
  `auth.token.revoked` for all of them, in the same transaction, when it
  ended at least one: the owner as `user_id`, whoever set the password as
  actor, no `entity_id`, and a payload with `reason` (`password_set`), `type`
  (`personal_access_token`) and `count`, the number of unexpired PATs that
  ended. So "why did the job's token stop working" is answered by one event
  beside the `auth.factor.password.set`.
- A revoked consent that ends the PATs its client created (§3) records the
  same event with `reason` `consent_revoked`, and the consent's client as
  `client_id`, as the `auth.token.revoked` of a refresh grant names the
  grant's client.
- Every event of a call made with a PAT names the owner as `actor_id`, the
  owner's kind (`human`) as `actor_type`, the PAT's id as `token_id`, and
  `pat_shared` as `delegation_type`. So "what did this PAT do" is a filter on
  `token_id`, and "what did PATs do" one on `delegation_type`.
- ADR 048 §5's row for `pat_shared` names a `client_id` from an
  `on_behalf_of_app`. A PAT is never a client's identity (ADR 036), so the
  events of its calls carry no `client_id`; the client that created it is on
  its record and its `auth.token.issued`.

### 7. Where this sits in ADR 094's sequence

This is ADR 094 §12 step 7. It may land before steps 2 to 6: a PAT reaches
no operation a person's token does not already reach, and is held to the
same scope rule. It does open something new, which is why it is off by
default (§3): on a server with `oauth.enabled` off, no person's bearer
reached the API before, and with PATs on one does. What it changes beyond
that is how long a stolen credential works, bounded by §3 and by revocation,
and which audience it works in (Risks).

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

### 9. Defaults now, settings for the policy work later

Customers will not all want the same answers here, so the rules above that
are a matter of taste are fixed defaults for now and open points for the
policy work ([ADR 066](066-operation-policies.md)). No further fixed rule is
added until then. PATs exist only for the platform project's people, so
today each of these is a setting of the deployment; it becomes a customer's
policy only if PATs are opened to customer projects.

| Open point | Today's default |
| --- | --- |
| What a password set ends | The person's PATs, and the ability of every earlier credential to create one (§3). Sessions are not ended; the person's consents, and with them the clients' OAuth grants, end by ADR 082's amendment of 2026-12-02. |
| What revoking a consent ends | The client's refresh grants and unredeemed codes (ADR 082), and every unexpired PAT the client created for the person (§3). The person's sessions, the client's access tokens and the person's other PATs are not ended. |
| How recent a sign-in must be for a session to create a PAT | 15 minutes (§5). |
| Whether a person's OAuth token is held to that window | No. Every authorization runs a sign-in flow: the server answers none from a live session alone. The draft that remembers a consent (#3574) never remembers the create scope and always shows the step for it. |
| Whether a PAT may set another user's password | Not possible: `setUserPassword` takes a project secret only, and stays so when ADR 094 §4 lands. A question for ADR 094 §12 step 5, which opens operations to a person's credentials; the default is no. |

## Consequences

### Positive

- A CI job or a remote agent can hold a credential that names a person, is
  capped by scopes, expires and can be revoked, and an agent the person
  trusts can make one for itself.
- A PAT is authorized as a person's token is, by the same gate.
- The project secret can shrink to an application's sign-in calls and local
  development once people have moved (ADR 094, related decisions).

### Negative / Risks

- A leaked PAT works for up to 90 days unless it is revoked. Its scopes and
  its owner's grants bound it, and its events name it.
- A person who ticks the create scope for a client lets that client hand out
  90-day credentials in their name, within the scopes they gave it.
- **A PAT leaves the audience of the token that created it.** A token
  issued for the MCP endpoint is refused on the API directly. Through the
  endpoint it creates a PAT, and the PAT answers on the API directly, where
  the endpoint's questions before a destructive call do not reach. That a
  PAT is an API credential is its point, so it is not bound to an audience;
  the ticked create scope accepts this, and the endpoint asks before the
  creation where the client can (§5).
- **A hijacked Console session could become up to 90 days of access that
  recovery does not end.** As first built, any platform session could create
  a PAT with every scope of §2 without signing in again, and a password
  change left the PAT working: a hijacked session mints one, the owner
  recovers the account, and the PAT still works. Two of three options are
  built (decided 2026-12-02), before PATs are switched on anywhere:
  - a person's PATs end when their password is set (§3): a reset is what a
    person does when they fear a takeover;
  - a session creates one only after a recent sign-in (§5), which a hijacked
    session lacks.

  What stays open:
  - a password set ends the person's PATs and stops every earlier
    credential from creating one; it does not end the sessions or the OAuth
    grants themselves (§9);
  - on Postgres a creation that races a password set can still commit after
    it (§3);
  - the rule cannot be triggered on a default deployment yet (§3);
  - **telling the owner when one is created**, by email or in the Console,
    which follows once the server sends such notices at all;
  - the Console has no page that shows a person's PATs; the owner sees and
    ends them with `listMyPersonalAccessTokens` and
    `revokeMyPersonalAccessToken`;
  - signing out leaves PATs working, by design: a PAT is meant to outlive
    the session that made it;
  - an account without a password has no event that ends its PATs (§3);
  - within the window after a sign-in, a session someone else also holds can
    still create one. The window bounds that to 15 minutes; the notice above
    is what would show it.
- **A password set breaks the person's automation.** Every job that uses one
  of their PATs is refused from its next call (§3). The event names how many
  ended; nothing tells the job's owner beforehand.
- Every call with a PAT reads the token record and the owner's status.
- `tokens` gains three nullable columns that only PATs fill, and keeps the
  rows of expired PATs until a purge, a follow-up.

## Rejected alternatives

### A JWE sealed with the platform project's token key

The format and verify path of a project secret. It works only while that
key, or an older one kept for it, can still open the PAT, so replacing the
key would end or keep every PAT at once. A hashed secret does not depend on a
key.

### Creating a PAT from a Console session only

The safest gate, but the Console has no page for it, and the CLI, the API and
MCP are where agents work. The never-preselected scope and the scope ceiling
keep the consent meaningful instead.

### Only the CLI's own client creates a PAT

It would exclude MCP clients and other tools the person consented to, which
the agent-native goal wants. A client is recorded instead.

### A PAT per project

A person works on many projects through teams and grants, and a project's own
users are not the people who manage it. A per-project PAT would also put a
person's credential in a customer's project.

### A PAT without expiry, or with a year

ADR 036 makes expiry a condition. A year is common, but a PAT is a bridge to
workload identity and machine identities, and 90 days bounds a leak until
the limit is a policy.

### Its own principal with a copy of the owner's grants

ADR 033 §3 forbids copying an owner's permissions to an agent, and the copy
would outlive a role the owner lost.

## Documentation impact

- ADR 036: the operator row and the 2026-11-25 table point here.
- ADR 094 §5: the PAT column is admitted by this ADR.
- The API reference for the three operations and for `setUserPassword`,
  which now says what it ends; the guide for an agent's credential.
- `docs/design/api/events-catalog.md`: the `auth.token.revoked` of a password
  set and of a revoked consent, and its payload.
- ADR 082's amendment of 2026-12-02: what revoking a consent ends.
- `docs/design/api/identity-model.md`: PATs belong to a person, per this ADR.
- `apps/cli/skills/zitadel-cli/SKILL.md`, once the CLI creates or uses a PAT.
