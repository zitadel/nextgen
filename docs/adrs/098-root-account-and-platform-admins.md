# ADR 098: The Root Account, Platform Admins Through the API, and What a Connection May Grant

> **Status:** Proposed
> **Date:** 2026-12-11
> **Context:** The first real Claude sign-in to the hosted cloud through the
> platform's `id_jag` connection (2026-12-11) worked, read-only, as the
> matched platform user. It raised who may see every project, how that is
> granted, and what a connection may grant on its own.
> **Amends:** [ADR 075](075-platform-operators.md) §1, §4 and §7 (operators
> are granted through the API, not configuration; the root account is
> configuration's only grant), [ADR 094](094-project-permission-model.md) §5
> (a credential class for operations only the person's own session may call)
> and §9 (`listPlatformOperators` gains writes), and the `id_jag` connection
> ([Path 4](../design/api/authn-and-auth-flows.md#path-4--claude-for-the-platform-id-jag-on-the-platform-issuer):
> match-only, no provisioning).
> **Related:** [ADR 024](024-user-team-lifecycle-ownership.md),
> [ADR 033](033-internal-permission-management.md) §3,
> [ADR 053](053-cross-project-principals.md) §9,
> [ADR 082](082-oauth-and-oidc-server.md) §7,
> [ADR 095](095-personal-access-tokens.md),
> [ADR 097](097-authentication-requirements.md)

## Context

Three facts on main (f54bf368) shape this decision.

**Root and operator are one account.** A deployment's bootstrap document
imports one user, `user_platformadmin`, with a password and the team
`team_platformadmin` ([runbook §2](../runbooks/cloud.md)). The cloud launcher
names that user the only operator (`NEXTGEN_PLATFORM_OPERATORS` defaults to
it), and the seed reconciles the list (`internal/bootstrap/platform/operators.go`).
Making a member of staff an operator means editing an environment variable and
redeploying. The change is an `authz.granted` event with grantor `config`,
naming no person.

**An operator can take over the root account.** The cover check returns as
soon as the caller is an operator (`internal/api/cover.go`), so any operator
can set the root account's password, enrol a passkey for it, change its email
or delete it. Operators also write the platform project's sign-in
configuration, which ADR 094 §5 already names as a way to sign in as any
linked user. There is no account an operator cannot become.

**A connection's match is an email.** The `id_jag` connection gets a token
for "the one active user of the platform project whose unique email is at the
connection's domains" (`AssertionGrantService.member`). Nothing records
whether that email was verified, and the match does not exclude the root
account. The token is the matched user's, with read scopes only, and it
reaches the operator path (`PlatformOperatorEligible` needs only a user homed
in the platform project). An operator signed in through Claude reads every
customer project today.

The owner decided on 2026-12-11:

- Who is a platform admin is managed **through the API** and **auditable as
  events**; an environment variable is the wrong place.
- The `id_jag` connection gets **JIT** user creation and **role mapping**.
- The bootstrapped **root account is separate** from platform admins.
- **No connection grants roles automatically**: not Claude, not any other
  source. Whatever a connection creates, links or grants is a setting someone
  turned on.

## Decision

### 1. Two roles

| | Root account | Platform admin (operator) |
|---|---|---|
| Purpose | Bootstrap and break-glass recovery | Running the deployment day to day |
| How many | One per database | Any number |
| Granted by | Deployment configuration: the user the bootstrap import created | The API, by an operator or the root account |
| Removed by | Configuration (§4) | The API |
| Reaches projects | No | Every project as `admin` (ADR 075 §1, unchanged) |
| Manages operators | Yes | Yes |
| Signs in through a connection | Never | As its connections' settings allow (§6) |

"Platform admin" is the product word for `platform.operator`. The relation,
its closure to `project.admin` and the resolver's operator path are
unchanged.

### 2. The root account

- **Configuration names it.** `platform.root_user_id` is the id of the user
  the bootstrap import created in the platform project; the cloud launcher
  sets it from the bootstrap document's `header.id`. Start-up fails when the
  configured id is not a user of the platform project. Resource ids are
  dialect-minted (ADR 047), so nobody can register a configured id first.
- **It is not a catalog relation.** Nothing stores a root row, and nothing
  can write one. Handlers ask "is the caller the root account" by comparing
  the principal with the configured id. The operator SQL, the oracle and the
  list predicate in all three dialects stay as they are.
- **It manages operators and nothing else.** It may call the operator
  operations of §3. It has no project reach. To act on a project, it grants
  itself operator, which is an ordinary event and shows in the operator
  list.
- **It holds nothing.** No team (the bootstrap document carries no
  `team_id`; `team_platformadmin` goes), no grants, no personal access
  tokens, no OAuth consents, no connection links.
- **Nothing in the API may change it except itself.** The root account sets
  its own password and enrols its own passkeys. Every other caller, operators
  included, is refused with `user.root_protected` at each of these
  chokepoints, enforced in code and covered by one contract test:
  - the cover check (writes to another user's attributes, identifiers and
    credentials);
  - `deleteUser`, deactivation and every status change;
  - password reset, recovery and email-code flows started for the account;
  - personal access token creation for it (ADR 095);
  - OAuth consent and token exchange naming it as the subject;
  - invitations, team memberships, grants and operator grants naming it;
  - the SSO link resolver, and every connection's match, link and JIT (§6).
- **Its use is loud.** Every root sign-in, failed or not, is an event in the
  platform project. Once a passkey is enrolled, the root account signs in
  with it.

### 3. Operators through the API

| Operation | Gate | Scope |
|---|---|---|
| `GET /platform` (`getPlatform`) | any signed-in caller; `404` without a platform project | `platform.read` |
| `GET /platform/operators` (`listPlatformOperators`) | operator or root | `platform.read` |
| `POST /platform/operators` (`createPlatformOperator`, `{ "user_id" }`) | operator or root | `platform.write` |
| `DELETE /platform/operators/{user_id}` (`deletePlatformOperator`) | operator or root | `platform.write` |

- **Any operator manages operators.** An operator can already become any
  other operator (the cover check, the platform project's sign-in), so
  limiting it to the root account would contain little and put the
  break-glass login into routine use.
- **Users only**, active, homed in the platform project. Never the root
  account, never a team, a secret or a client (ADR 075 §2 stands).
- **Own session only.** ADR 094 §5 gains a fourth credential class: the
  person's own first-party session, with a recent sign-in. The operator
  writes take it and nothing else: no consent token, token exchange, `id_jag`
  token, personal access token or CLI login token at first.
  `platform.write` is never issued to those tokens, and `platform.read` is
  left out of the scopes an assertion gets. When ADR 097's step-up ships,
  "recent sign-in" becomes its requirement.
- **Events.** A grant is `authz.granted` and a removal `authz.revoked` in the
  platform project, with the acting person as grantor (`grantor_type user`)
  and `authorization.path` `platform_operator` or the new `platform_root`.
  The new path value is a change to the generated
  `EventMetadataAuthorizationPath` enum.
- **The list shows the root account** as its first item, with `root: true`
  and `grantor: config`, so "who runs this deployment" has one answer.
- **Removal is immediate; what they did stays.** The operator path reads the
  assignment and the user's status on every check, so a removed operator's
  sessions and tokens lose project reach on their next request. Grants,
  secrets, connections and passwords they created while an operator remain.
  The runbook gets a review procedure: the platform project's events and
  every project's events filtered by actor and `authorization.path`.
- **No last-operator guard.** The root account can always add one.

### 4. Configuration

- `platform.operators` (`NEXTGEN_PLATFORM_OPERATORS`), its validation, the
  seed's reconcile, the launcher's default and `WithPlatformOperatorsNamed`
  are removed. Pre-1.x: existing rows granted by `config` are revoked when the
  cloud is reset.
- `platform.root_user_id` is the only authority configuration grants.
- **Recovering the root account** is a seed step: `seed --reset-root`
  re-applies the bootstrap document's password to the existing root account,
  ends its sessions and emits `user.root_reset`. Naming a different root id
  deactivates the previous root account in the same step.
- **A deployment with a platform project and no root account** (self-hosted
  `zitadel start` without a bootstrap document) has no operators, as today.
  There the platform project's admins stand in where an operator is asked
  for (ADR 094 §7). `operatorNamed()` becomes "a root account is
  configured", never "an operator row is live".

### 5. What a connection may grant

A connection is a trust policy. It grants nothing unless a setting says so,
every setting is off by default, and every change of a setting is a revision
of the connection and an event. These settings apply to every connection that
signs a person in or acts for one, starting with `id_jag`.

| Setting | Values (default first) | Effect |
|---|---|---|
| `create_users` | `false`, `true` | JIT: when no user holds the asserted email or the connection's link, create a platform user with that email, linked to the issuer and the asserted `sub`. |
| `link_existing` | `none`, `by_email` | `by_email` links an existing user whose email matches. It waits for a verified-email state on users, which main does not have; until then only `none` is offered. |
| `inactive_users` | `refuse`, `reactivate_linked` | When the matched or linked user is deactivated: refuse, or reactivate a user already linked to this issuer and `sub`. Never a second user beside the deactivated one. |
| `operator_reach` | `false`, `true` | Whether a token the connection issues reaches the operator path. Off: the token is the user's, without `PlatformProjectID`, so it reaches only what the user holds on each project. |
| `mappings` | none | §6. |

- **The root account is never matched, linked or created** by a connection,
  whatever its email.
- **Linked users match by link first.** Once linked, a user is found by the
  issuer and `sub`; the email is no longer the key.
- **Today's email match stays** for users who are not linked: read-only, as
  that user, and no mapped roles.

### 6. Mappings

- **A mapping rule** matches on what the assertion carries: the connection
  itself (its issuer is the Claude organization; `aud_tenant` is only the
  connection's own id), the email's domain, or an exact email. Group rules
  wait until the issuer sends groups.
- **A rule grants a team membership.** Never a role on the platform project,
  never the operator role, never the root account's team (it has none).
  Project roles reach the person through the team's grants. A rule count per
  connection is capped.
- **Only linked users are mapped:** users the connection created, or linked
  under `link_existing`.
- **Mapped memberships expire.** Each carries an expiry that every assertion
  renews, so a person removed from the issuer's organization loses mapped
  access without a sync. A rule removed or changed removes the memberships
  only it granted. Memberships made by anyone else are never touched.
- **Events:** a user created by JIT, a rule changed, a mapped membership
  added, renewed or removed, each naming the connection.

### 7. Writes from Claude

Tokens from an `id_jag` assertion stay read-only until approvals ship
(decided 2026-12-10). Nothing here changes that.

## Order of work

Each step leaves the system no less safe on its own, so the guards land
before the powers they bound.

1. **Protect the root account.** `platform.root_user_id`; the chokepoints of
   §2 with their contract test; connections never match it; the bootstrap
   document drops its team. The root account stays an operator for now.
2. **Connections grant nothing by default.** `operator_reach` on the
   connection, off; `platform.read` out of assertion scopes. Turning it on for
   Zitadel's own Claude connection is how its operators see every project
   through Claude.
3. **Operators through the API.** `getPlatform`, the operator list and
   writes, the own-session credential class, `platform_root` in the events
   enum; then remove `platform.operators` and its reconcile, and revoke the
   root account's own operator row (reset). Console page and CLI
   commands follow in the same step.
4. **Root recovery and loudness.** `seed --reset-root`, root sign-in events,
   passkey sign-in for the root account.
5. **JIT and links.** `create_users`, `inactive_users`, match by link.
6. **Mappings.** Rules, team targets, expiring memberships, events.
7. **Later.** `link_existing: by_email` once users have a verified-email
   state; group rules once the issuer sends groups; writes from Claude with
   approvals; step-up from ADR 097 for the own-session class.

## Consequences

### Positive

- Who runs a deployment is an API answer with a history of who granted whom.
- No platform admin can become the root account, and the root account is the
  way back when every admin is lost.
- An outside issuer cannot read every customer project unless someone chose
  that, visibly, on its connection.
- JIT and mapping cannot hand an existing account roles on an email match.

### Negative / Risks

- The root account's login is shared by whoever holds the vault entry; root
  actions name no person. The events say when it was used, not by whom.
- Any operator can still become any other operator. Separation of duties
  among operators is not addressed.
- The chokepoint list must grow with every new way to change a user; the
  contract test is what keeps it honest.
- Removing an operator does not undo what they did.

## Rejected alternatives

### Platform-project admins see every project

ADR 053 §9: that role is grantable by role assignment, invitation, team grant
and project secret, so every one of those would become a way to create a
global admin.

### Operators only from configuration

The current state. Granting needs a redeploy, and the event names no person.

### The root account implies operator

Its widest reach would never show in the operator list, the operator path
would need a root arm in three dialects, and AWS-style advice to keep root out
of daily work argues the other way.

### Only the root account manages operators

Operators can already become one another, and the break-glass login would be
used for every staff change.

### Mapping grants operator

Whoever administers the issuer's organization would decide who runs the
deployment, outside Zitadel's own events.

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
  and describe `platform.root_user_id`, `seed --reset-root` and the operator
  events.
- [`system-permission-catalog.md`](../design/api/system-permission-catalog.md)
  names "platform admin" as the product word for `platform.operator`.
