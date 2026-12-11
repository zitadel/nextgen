# ADR 098: The Root Account, Platform Admins Through the API, and What a Connection May Grant

> **Status:** Proposed
> **Date:** 2026-12-11
> **Context:** The first real Claude sign-in to the hosted cloud through the
> platform's `id_jag` connection (2026-12-11) worked, read-only, as the
> matched platform user. It raised who may see every project, how that is
> granted, and what a connection may grant on its own.
> **Amends:** [ADR 075](075-platform-operators.md) §1, §4 and §7 (operators are
> renamed platform admins and granted through the API, not configuration; the root account is
> configuration's only grant), [ADR 094](094-project-permission-model.md) §5
> (a credential class for operations only the person's own session may call)
> and §9 (`listPlatformOperators`, renamed `listPlatformAdmins`, gains writes), and the `id_jag` connection
> ([Path 4](../design/api/authn-and-auth-flows.md#path-4--claude-for-the-platform-id-jag-on-the-platform-issuer):
> match-only, no provisioning).
> **Related:** [ADR 024](024-user-team-lifecycle-ownership.md),
> [ADR 033](033-internal-permission-management.md) §3,
> [ADR 053](053-cross-project-principals.md) §9,
> [ADR 082](082-oauth-and-oidc-server.md) §7,
> [ADR 095](095-personal-access-tokens.md),
> [ADR 097](097-authentication-requirements.md)

> **Amendment (2026-12-11, proposed):** [ADR 099](099-roles-at-every-level.md): a deployment without a root account has no platform admins and nobody stands in for one (§4).

## Context

Three facts on main (f54bf368) shape this decision.

**Root and platform admin are one account.** A deployment's bootstrap document
imports a user, `user_platformadmin`, with a password and the team
`team_platformadmin` ([runbook §2](../runbooks/cloud.md)). The cloud launcher
names that user the only platform admin (`NEXTGEN_PLATFORM_OPERATORS` defaults to
it), and the seed reconciles the list (`internal/bootstrap/platform/admins.go`).
Making a member of staff a platform admin means editing an environment variable and
redeploying. The change is an `authz.granted` event with grantor `config`,
naming no person.

**A platform admin can take over the root account.** The cover check returns as
soon as the caller is a platform admin (`internal/api/cover.go`), so any platform admin
can set the root account's password, enrol a passkey for it, change its email
or delete it. Platform admins also write the platform project's sign-in
configuration, which ADR 094 §5 already names as a way to sign in as any
linked user. There is no account a platform admin cannot become.

**A connection's match is an email.** The `id_jag` connection gets a token
for "the one active user of the platform project whose unique email is at the
connection's domains" (`AssertionGrantService.member`). Nothing records
whether that email was verified, and the match does not exclude the root
account. The token is the matched user's, with read scopes only, and it
reaches the platform admin path (`PlatformOperatorEligible` needs only a user homed
in the platform project). A platform admin signed in through Claude reads every
customer project, as they do in the Console, and that stays so (§5).

The owner decided on 2026-12-11:

- Who is a platform admin is managed **through the API** and **auditable as
  events**; an environment variable is the wrong place.
- The `id_jag` connection gets **JIT** user creation and **role mapping**.
- The bootstrapped **root account is separate** from platform admins.
- **No connection grants roles automatically**: not Claude, not any other
  source. Whatever a connection creates, links or grants is a setting someone
  turned on. A connection does not take roles away either: a platform admin
  acting through Claude is still a platform admin.
- What needs more than the role, such as a write from Claude, asks for a
  **decision** (approvals, the decision API), not a connection setting.

## Decision

### 1. Two roles

| | Root account | Platform admin |
|---|---|---|
| Purpose | Bootstrap and break-glass recovery | Running the deployment day to day |
| How many | One per database | Any number |
| Granted by | Deployment configuration: a user the bootstrap import created | The API, by a platform admin or the root account |
| Removed by | Configuration (§4) | The API |
| Reaches projects | Never, and never becomes a platform admin | Every project as `admin` (ADR 075 §1, unchanged) |
| Manages platform admins | Yes | Yes |
| Signs in | Its own password or passkey only; never through a connection or recovery flow | As the platform project's sign-in and its connections' settings allow (§5) |

**Naming.** ADR 075 calls this role *operator*. It is renamed *platform
admin* everywhere: the catalog relation `platform.operator` becomes
`platform.admin`, the authorization path `platform_operator` becomes
`platform_admin`, and the code's operator names follow (`PlatformOperatorEligible`,
`operatorNamed()` and the rest) when step 2 lands. It is not the `admin` role on
the platform project: that role is granted like any project role and reaches
no other project (ADR 053 §9). Its closure to `project.admin` on every project
and the resolver's path are unchanged.

### 2. The root account

- **Configuration names it.** `platform.root_user_id` is the id of a user
  the bootstrap import created in the platform project; the cloud launcher
  sets it from the bootstrap document's `header.id`. The seed checks it after
  the import, and the server checks it again when it starts serving (a server
  started with `--seed=false` still checks): a configured id that is not a
  user of the platform project, or that the API created, fails start-up.
  `createUser` takes no caller-chosen id (ADR 047), so the API cannot create
  a configured id first.
- **It is not a catalog relation.** Nothing stores a root row, and nothing
  can write one. Handlers ask "is the caller the root account" by comparing
  the principal with the configured id. The platform admin SQL, the oracle and the
  list predicate in all three dialects stay as they are.
- **It manages platform admins and nothing else.** It may call the platform admin
  operations of §3. It is never a platform admin and has no project reach: root
  actions name no person, so a root with project reach would be an anonymous
  admin of every project on a shared login. Break-glass means the root
  account makes a named person a platform admin.
- **It holds nothing.** No team (the bootstrap document carries no
  `team_id`; `team_platformadmin` goes), no grants, no personal access
  tokens, no connection links, and no OAuth token of any kind with it as
  subject, first-party clients included.
- **Nothing in the API may change it except itself.** The root account sets
  its own password and enrols its own passkeys. Every other caller, platform admins
  included, is refused with `user.root_protected` at each of these
  chokepoints, enforced in code and covered by one contract test:
  - the cover check (writes to another user's attributes, identifiers and
    credentials);
  - `deleteUser`, deactivation and every status change;
  - personal access tokens and OAuth tokens for it (ADR 095, ADR 082);
  - invitations, team memberships, grants and platform admin grants naming it;
  - the SSO link resolver, and every connection's match, link and JIT (§5).
- **It signs in only by its own credentials.** A session for the root
  account is created only after its own password or passkey was checked in
  that session, whatever the project's flows, policies or identity providers
  say. Platform admins write the platform project's sign-in configuration, and
  nothing checks what a new flow or provider signs someone in as
  (`requirePlatformOperatorForSignIn`), so this check sits where the session
  is created, not in that configuration.
- **It has no recovery path but configuration.** No password reset, recovery
  or email-code flow starts for it, from any caller or none: those flows
  begin unauthenticated, and whoever reads its mailbox would become root.
  `seed --reset-root` (§4) is the only reset.
- **Its use is loud.** Every root sign-in, failed or not, is an event in the
  platform project. Once a passkey is enrolled, the root account signs in
  with it.

### 3. Platform admins through the API

| Operation | Gate | Scope |
|---|---|---|
| `GET /platform` (`getPlatform`) | any signed-in caller; `404` without a platform project | `platform.read` |
| `GET /platform/admins` (`listPlatformAdmins`) | platform admin or root | `platform.read` |
| `POST /platform/admins` (`createPlatformAdmin`, `{ "user_id" }`) | platform admin or root | `platform.write` |
| `DELETE /platform/admins/{user_id}` (`deletePlatformAdmin`) | platform admin or root | `platform.write` |

- **Any platform admin manages platform admins.** A platform admin can already become any
  other platform admin (the cover check, the platform project's sign-in), so
  limiting it to the root account would contain little and put the
  break-glass login into routine use.
- **Users only**, active, homed in the platform project. Never the root
  account, never a team, a secret or a client (ADR 075 §2 stands).
- **Never a stand-in.** Where no root account is configured, the platform
  project's admins stand in for a platform admin elsewhere (ADR 094 §7), but never
  for these operations: that role comes from role assignments, invitations
  and team grants, and none of them may mint a global admin.
- **Own session only.** ADR 094 §5 gains a fourth credential class: the
  person's own first-party session, signed in within the last 15 minutes
  (ADR 097's step-up replaces that once it ships). No consent token, token
  exchange, `id_jag` token, personal access token or CLI login token. The
  class covers the platform admin writes and every operation that leads to them in
  one hop: credential and identifier writes to another platform-project
  user, and writes to the platform project's sign-in configuration
  (identity providers, flows, policies, schemas). Otherwise a leaked
  platform admin token sets another platform admin's password and signs in as them.
  `platform.write` is never issued to those tokens, and `platform.read` is
  left out of the scopes an assertion gets.
- **Events.** A grant is `authz.granted` and a removal `authz.revoked` in the
  platform project, with the acting person as grantor (`grantor_type user`)
  and `authorization.path` `platform_admin` or the new `platform_root`.
  The new path value is a change to the generated
  `EventMetadataAuthorizationPath` enum.
- **The list shows the root account** as its first item, with `root: true`
  and `grantor: config`, so "who runs this deployment" has one answer.
- **Removal is immediate; what they did stays.** The platform admin path reads the
  assignment and the user's status on every check, so a removed platform admin's
  sessions and tokens lose project reach on their next request. Grants,
  secrets, connections and passwords they created while a platform admin remain.
  The runbook gets a review procedure: the platform project's events and
  every project's events filtered by actor and `authorization.path`.
- **No last-platform admin guard.** The root account can always add one.

### 4. Configuration

- `platform.operators` (`NEXTGEN_PLATFORM_OPERATORS`), its validation, the
  seed's reconcile, the launcher's default and `WithPlatformOperatorsNamed`
  are removed. Pre-1.x: existing rows granted by `config`, the root account's
  own included, are revoked when the cloud is reset.
- `platform.root_user_id` is the only authority configuration grants.
- **Recovering the root account** is a seed step: `seed --reset-root`
  re-applies the bootstrap document's password to the configured root
  account, removes its passkeys, ends its sessions and emits
  `user.root_reset`. Moving root to a new id takes the old id as an argument
  (`--previous-root <id>`), since nothing stores which user was root, and
  deactivates it in the same step.
- **What a reset cannot undo:** a platform admin can lock the root account out by
  a sign-in policy (ADR 097). The session check of §2 ignores flows and
  providers, not requirements; a reset clears the account, and the runbook
  says how to check the platform project's policies afterwards.
- **A deployment with a platform project and no root account** (self-hosted
  `zitadel start` without a bootstrap document) has no platform admins, as today.
  There the platform project's admins stand in where a platform admin is asked
  for (ADR 094 §7), except §3's operations. `operatorNamed()` becomes "a root
  account is configured", never "a platform admin row is live".

### 5. What a connection may grant

A connection is a trust policy. It grants nothing unless a setting says so,
every setting is off by default, and every change of a setting is a revision
of the connection and an event. These settings apply to every connection
that signs a person in or acts for one, starting with `id_jag`. Sign-in
connections already have `provisioning.creation`, on unless disabled
(`internal/idp/connection.go`); its default flips to off, and the settings
below reuse its names where they overlap.

| Setting | Values (default first) | Effect |
|---|---|---|
| `provisioning.creation` | `disabled`, `enabled` | JIT: when no user in any status holds the asserted email or the connection's link, create a self-owned platform user (ADR 024) with that email, linked to the connection. Capped per connection per day; reaching the cap is an event. |
| `link_existing` | `none`, `by_email` | `by_email` links an existing user whose email matches. It waits for a verified-email state on users, which main does not have; until then only `none` is offered. |
| `inactive_users` | `refuse` | A deactivated matched or linked user is refused, never replaced by a second user. Reactivation through a connection waits until a connection can deactivate (deprovisioning), and then reactivates only what that connection deactivated. |
| `mappings` | none | §6. |

- **A link is (issuer, `sub`).** A revision that changes the issuer drops the
  connection's links, so a new issuer inherits no account.
- **A person may link themselves.** A signed-in platform user links their own
  account to the connection's issuer and `sub` by completing one assertion
  round trip; an event records it. That is how existing staff become linked
  before verified email exists.
- **The connection's domains are reserved.** Platform sign-up and
  self-service email changes refuse an address at an `id_jag` connection's
  domains, so an outsider cannot take a staff email first.
- **The root account is never matched, linked or created** by a connection,
  whatever its email.
- **Linked users match by link first.** Once linked, a user is found by the
  link; the email is no longer the key.
- **Today's email match stays** for users who are not linked: read-only, as
  that user, and no mapped roles.
- **A token is its user's, whole.** A token the connection issues reaches
  what its user reaches, the platform admin path included, within the
  token's scopes. A connection has no setting that narrows a role its user
  holds: whether someone may act as a platform admin through Claude is
  decided by who is a platform admin (§3), and what an action through Claude
  needs beyond the role is decided per call (§7).

### 6. Mappings

- **A mapping rule** matches on what the assertion carries: the email's
  domain or an exact email, within the connection (its issuer is the Claude
  organization; `aud_tenant` is only the connection's own id). Every rule
  names a domain or an email. Group rules wait until the issuer sends groups.
- **A rule grants plain membership of a team**, never a team's managing
  role. Never a role on the platform project, never the platform admin role. Both
  ends are checked: a rule may not target a team that holds a role on the
  platform project, and a grant on the platform project to a team that a
  rule targets is refused. A rule count per connection is capped.
- **Only linked users are mapped:** users the connection created, linked
  themselves, or linked under `link_existing`.
- **Mapped memberships expire.** Team memberships gain `expires_at` and a
  grantor (today only assignments have an expiry); membership expansion
  honours the expiry in all three dialects and the oracle. A mapped
  membership lasts 30 days, and an assertion past half that renews it
  without an event. A person removed from the issuer's organization loses
  mapped access within 30 days without a sync. A rule removed or changed
  removes the memberships only it granted. Memberships made by anyone else
  are never touched.
- **Events:** a user created by JIT, a self-link, a rule changed, a mapped
  membership added or removed, each naming the connection.

### 7. Writes from Claude

Tokens from an `id_jag` assertion stay read-only until the decision API
(approvals) is on main (decided 2026-12-10). Then a call through Claude that
needs more than a read asks for a decision: the person approves it in their
own session, and the call goes through once. That, not a connection setting,
is where an action through Claude that is riskier than its role is bounded.

## Order of work

Each step leaves the system no less safe on its own, so the guards land
before the powers they bound. Reviewed by Fable on 2026-12-11.

1. **Protect the root account.** `platform.root_user_id` and its checks; the
   chokepoints of §2 with their contract test; the root session check; no
   recovery flow for root; root sign-in events; `seed --reset-root`; the
   bootstrap document drops its team; connections never match root. Root
   keeps its `config` platform admin row and `operatorNamed()` is unchanged until
   step 3.
2. **Platform admins through the API.** `getPlatform`, the platform admin list and
   writes, the own-session class with the one-hop operations, `platform.read`
   kept out of assertion scopes, `platform_root` in the events enum, the Console page and CLI commands, and the rename
   from operator to platform admin in the catalog, events and code.
3. **Configuration stops granting platform admins.** Once step 2 is usable: remove
   `platform.operators` and its reconcile, switch `operatorNamed()`, revoke
   the `config` rows (reset).
4. **JIT and links.** `provisioning.creation` off by default with its cap,
   `inactive_users`, links as (issuer, `sub`), self-link, domain
   reservation.
5. **Mappings.** Membership expiry and grantor columns first, then rules,
   the team checks at both ends, and their events.
6. **Later.** `link_existing: by_email` once users have a verified-email
   state; group rules once the issuer sends groups; reactivation with
   deprovisioning; writes from Claude through the decision API (§7); passkey-only root
   sign-in; ADR 097's step-up for the own-session class.

## Consequences

### Positive

- Who runs a deployment is an API answer with a history of who granted whom.
- No platform admin can become the root account, and the root account is the
  way back when every admin is lost.
- JIT and mapping cannot hand an existing account roles on an email match.

### Negative / Risks

- The root account's login is shared by whoever holds the vault entry; root
  actions name no person. The events say when it was used, not by whom.
- Any platform admin can still become any other platform admin. Separation of duties
  among platform admins is not addressed.
- The chokepoint list must grow with every new way to change a user; the
  contract test is what keeps it honest.
- Removing a platform admin does not undo what they did.
- Whoever holds the issuer's signing keys, or administers its organization,
  reads every customer project through a matched platform admin, read-only.
  Links by (issuer, `sub`) and the reserved domains (§5) narrow who can be
  matched; the decision API (§7) bounds anything beyond a read. Customers see
  platform admin reads no more than they do today (ADR 075 §5).
- A JIT account outlives the person's membership of the issuer's
  organization: mapped memberships expire, but the account, its own
  credentials and what others granted it stay until someone deactivates it.
- A platform admin can lock the root account out by sign-in policy; recovery then
  needs the policy fixed by another platform admin or through the database.

## Rejected alternatives

### Platform-project admins see every project

ADR 053 §9: that role is grantable by role assignment, invitation, team grant
and project secret, so every one of those would become a way to create a
global admin.

### Platform admins only from configuration

The current state. Granting needs a redeploy, and the event names no person.

### The root account implies platform admin, or grants it to itself

Root actions name no person: a root with project reach is an anonymous admin
of every project on a shared login. An implied arm would also need a root
branch in the platform admin SQL of three dialects.

### Only the root account manages platform admins

Platform admins can already become one another, and the break-glass login would be
used for every staff change.

### Mapping grants platform admin

Whoever administers the issuer's organization would decide who runs the
deployment, outside Zitadel's own events.

### A connection switch for platform admin reach

A `platform_admin_reach` setting on the connection, off by default, would
have kept a platform admin's token from Claude to the projects their own
roles cover (proposed as step 1, withdrawn the same day). It takes away a
role the person holds, so a platform admin is not one through Claude, and it
bounds the wrong thing: who may be a platform admin is §3's question, and
an action riskier than its role is the decision API's (§7).

### Mapping on an email match

An assertion for an email would grant roles to whichever account registered
that email first.

## Documentation impact

- ADR 075 and ADR 094 get amendment notes pointing here.
- [`authn-and-auth-flows.md`](../design/api/authn-and-auth-flows.md) Path 4
  and the Claude connection guide describe the settings of §5 as they ship.
- The [cloud runbook](../runbooks/cloud.md) §2, the
  [configuration reference](../quick-start/configuration.md) and the
  [events catalog](../design/api/events-catalog.md) drop `platform.operators`
  and describe `platform.root_user_id`, `seed --reset-root` and the platform admin
  events.
- [`system-permission-catalog.md`](../design/api/system-permission-catalog.md)
  names "platform admin" as the product word for `platform.admin`.
