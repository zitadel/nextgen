# System Permission Catalog

> The canonical list of Zitadel-owned (system catalog) permissions for internal
> API resources. Implements [ADR 032 §1](../../adrs/032-permission-catalogs.md#1-one-model-two-catalogs)
> and [ADR 033 §1](../../adrs/033-internal-permission-management.md#1-system-catalog).
> For scope resolution, [`url-architecture.md`](url-architecture.md).
> For the permission-check invariant, [`authz.md`](authz.md).
> For canonical permission names, this document is the source of truth; endpoint
> inventory lives in [`resource-map.md`](resource-map.md).

## Decisions (locked for this draft)

- **Naming:** flat `{resource}.{verb}`, singular resource (OpenFGA-shaped type
  name). Scope (which project/team) comes from the grant / credential, not
  from nesting in the permission string.
- **Delimiter:** `.` (already used in OpenAPI), not Auth0-style `verb:resource`.
- **`read` covers get + list** for every resource in this draft, including
  users. A later split (e.g. directory / non-PII roster vs full PII detail) is
  explicitly deferred — see [§ Open questions](#open-questions).
- **Project-scoped configuration resources are separate permissions.** Branding,
  domains, features, allowed origins, signing keys, and event destinations use
  `branding.*`, `domain.*`, `feature.*`, `origin.*`, `signing_key.*`,
  and `destination.*`. Their project grant supplies scope; `project.read` /
  `project.write` do not imply them.
- **Compound resource types use `_`.** Multi-word types match the API/FGA name
  (`team_membership`, `flow_definition`). No dot nesting (`team.membership.*`) —
  that would imply `team.write` covers child ops.
- **Users and team memberships are separate resources.** Old names like
  `team.users.read` nested *where* into the permission. The replacement is
  flat `user.*` and `team_membership.*` evaluated at the team (or project)
  grant boundary — see [§ Nested name replacements](#nested-name-replacements).
- **Create vs write split** — only on [provisioning-boundary](#create-vs-write)
  resources (plus `grant`) where grant boundaries already depend on it.
  Elsewhere `write` means create *and* update — there is no separate `.create`
  (matches OpenAPI `*.write`; `delete` stays separate where an endpoint exists).

## Naming convention

```
{resource}.{verb}
```

- **resource** — singular, matching the resource type, not the URL collection.
- **verb** — one of the standard verbs below, or a resource-specific action verb.
- **No nesting** for parent/child or scope. Flat permission + grant scope.

### Standard verbs

| Verb | Meaning |
|---|---|
| `create` | Create a new resource (`POST` on a collection). |
| `read` | Read a single resource or list resources of this type. |
| `write` | Meaning depends on the resource's [verb-model class](#create-vs-write). On **provisioning-boundary** / **soft-split** resources: mutate an **existing** resource only — does **not** imply `create` or `delete`. On **manage**-class and **runtime** resources: OpenAPI `*.write` semantics — create *and* update / start *and* mutate (no separate `.create`). `write` never implies `delete`; delete is always its own permission when an endpoint exists. For singleton project-scoped config, the first write may establish config if none exists — still `write`. |
| `delete` | Remove / tombstone a resource. |

Resource-specific action verbs are added only when a standard verb is
insufficient (e.g. `user.set_password`).

### Create vs write

Split **`create`** from **`write`** only where a real grant boundary separates
“bring a new entity into existence” from “edit an existing one” — **provisioning
boundaries**. Collapsing them on those resources breaks load-bearing RBAC (see
default bundles and `sk_team_`).

**OpenAPI reality:** several resources still declare a single `.write` scope
meaning “create and manage.” The catalog names below are the **target** model;
see [§ Drift notes](#drift-notes).

| Class | Meaning |
|---|---|
| **provisioning-boundary** | `create` ≠ `write` is **normative now** — bundles or credential classes already depend on it. |
| **soft split** | `create` vs `write` is useful for custom grants; default bundles may grant both. |
| **manage** | Full lifecycle *class* for resources with no create/write split: default grants cover `read`, `write` (create + update), and `delete` where a delete endpoint exists. **Grantable permission strings stay `write` and `delete` — there is no `manage` verb.** Holding `write` alone does not authorize delete; admins who should remove resources need `*.delete` too (bundles usually grant both). Split `create` from `write` only if a real RBAC boundary emerges. |
| **action-verbs** | No generic `write`; use `create`, `delete`, and resource-specific verbs. |
| **read-write-only** | No create/delete lifecycle (e.g. billing subscription state). |
| **job-lifecycle** | `create` + `read` only (async job). |
| **read-only** | No mutations in this catalog. |
| **runtime** | Auth/session plane; catalog names for consistency; not admin provisioning RBAC. |

| Resource | Class | Why |
|---|---|---|
| `project` | provisioning-boundary | Editing settings (`write`) vs removal (`delete`); `team_admin` has no `project.*`. `create` gates the authenticated / on-prem creation path; cloud self-service uses the anonymous `POST /projects` bootstrap + claim (outside this permission). See [open questions](#open-questions). |
| `team` | provisioning-boundary | **`team_admin` has `team.write` but not `team.create`** — only `project_admin` creates teams (new tenant boundary). |
| `user` | provisioning-boundary | Onboarding/SCIM (`create`) vs profile edits (`write`). Plus a **credential-tier** split: `user.set_password` (account-takeover-grade) is separate from `user.write`. Stock admin bundles grant all three; custom grants can hold `user.write` alone. |
| `team_membership` | provisioning-boundary | Invites/direct add (`create`) vs role change (`write`). **`sk_team_` grants `.write` but not `.create`/`.delete`.** |
| `role_assignment` | soft split | New role assignment (`create`) vs change an existing one (`write`) — delegation control. |
| `signing_key` | action-verbs | `create`, `read`, `delete` — **no `signing_key.rotate`.** Rotation is create-a-successor ([ADR 039](../../adrs/039-signing-key-rotation-and-incident-response.md)), not in-place secret replacement. Emergency replacement creates the successor before deleting the compromised key. |
| `billing` | read-write-only | Tier/subscription/payment — no `billing.create`. |
| `branding` | manage | Immutable revisions: `write` publishes a revision; no update or delete. Already matches OpenAPI. |
| `policy` | manage | Operation policies (ADR 066), immutable revisions: `write` publishes a revision; no update or delete. |
| `oauth_settings` | manage | A project's OAuth settings, immutable revisions: `write` publishes a revision through a release (the only writer); no update or delete. |
| `domain`, `origin`, `destination` | manage | Project-scoped collections; `write` = create + update; `delete` separate. Class covers the full set; grant `write` and/or `delete`, never a `manage` permission. |
| `feature` | read-write-only | Project feature configuration has no independent create/delete lifecycle. |
| `import` | job-lifecycle | Start job (`create`); poll status (`read`). |
| `events` | read-only | Unified audit stream (`GET /events`); replaces retired `event` / `audit_event` split (ADR 049). |
| `session`, `auth_attempt` | runtime | App-plane `*.write` only (no separate `*.create` — OpenAPI `*.write` covers start + mutate). Operator: `session.read` / `session.delete`. |
| `application`, `idp`, `app_group`, `schema`, `flow_definition` | manage | No create/write split — `write` = create + update; `delete` where exposed. Matches OpenAPI. Class implies the full CRUD *set*; permissions remain `read` / `write` / `delete` (no `*.manage`). |

---

## Permission catalog

### Projects

> **Verb model:** provisioning-boundary — `create` ≠ `write` is normative.

| Permission | Endpoints | Notes |
|---|---|---|
| `project.create` | `POST /projects` (authenticated / on-prem path) | Two creation modes share this URL. **Cloud self-service:** anonymous `POST /projects` (`security: []`) + claim flow — no catalog permission (see [`../platform/claim-flow.md`](../platform/claim-flow.md)). **On-prem / admin-provisioned:** authenticated `POST /projects` gated by `project.create`, no claim — the platform project + default team are seeded at install ([`hierarchy.md`](hierarchy.md#self-hosted-exposes-the-same-api-shape-as-cloud)). How one endpoint reconciles both gatings is an [open question](#open-questions). |
| `project.read` | `POST /projects/query`, `GET /projects/{id}` | Project resource only. Does not imply project-scoped configuration permissions. Listing is `POST /projects/query` — there is no `GET /projects`. **Drift ([ADR 036](../../adrs/036-api-credential-planes.md)):** target *operator* read after credential planes split. Today origin-scoped / preview secrets are minted with only `project.read`, while operator `GET`/`query` stay gated by `project.write` — do not treat this row as today's safe preview-secret gate. |
| `project.write` | `PATCH /projects/{id}` | Project attributes only. Does not imply `branding.*`, `domain.*`, `feature.*`, `origin.*`, `signing_key.*`, or `destination.*`. |
| `project.delete` | `DELETE /projects/{id}` | Needs admin access on the project. Takes the full project secret (`project.write`; the `project.delete` scope is not checked), the only credential of an unclaimed project, a Console session, or a person's token with this scope, which `project.write` does not stand for. Answers `202`: the project and its credentials are gone at once, its rows are removed in the background, and the roles its users and teams hold on other projects are revoked; refused with `proj.team_owns_project` while one of its teams owns another project. The platform project cannot be deleted ([ADR 101](../../adrs/101-project-in-the-path-and-the-platform-tree.md)). |

Project-scoped configuration resources remain scoped through the project grant,
but require their own permissions below. Bundles provide convenient aggregate
access without making `project.*` an inheritance mechanism.

### Project-scoped configuration

These permissions are independent even where the URL remains nested below a
project. Branding is shipped as flat `/branding` (see
[`resource-map.md`](resource-map.md#branding)); the other endpoint mappings are
the target catalog for the planned paths in
[`resource-map.md`](resource-map.md#projects).

| Permission | Endpoints / intended operations | Notes |
|---|---|---|
| `branding.read` | `GET /branding`, `GET /branding/{branding_id}` | Read/list immutable branding revisions. |
| `branding.write` | `POST /branding` | Publish a new immutable revision; no separate create/delete permission. |
| `policy.read` | `GET /policies/revisions/{revision_id}` | Read operation policy revisions. |
| `policy.write` | `POST /policies` | Publish a new immutable policy revision. |
| `oauth_settings.read` | `GET /oauth_settings/{oauth_settings_id}` | Read an OAuth settings revision. |
| `oauth_settings.write` | `POST /releases/build` with `oauth` in the bundle | Publish a new immutable OAuth settings revision; a release is the only writer. |
| `domain.read` | Read/list `/projects/{id}/domains` | Domain context known to Zitadel; does not imply DNS/TLS infrastructure management. |
| `domain.write` | Add/update a domain | Create + manage. |
| `domain.delete` | Remove a domain | |
| `feature.read` | Read `/projects/{id}/features` | |
| `feature.write` | Change project feature configuration | No create/delete lifecycle. |
| `origin.read` | Reserved — no standalone v1 list endpoint; origins surface on project GET | |
| `origin.write` | Add/update an allowed origin | Create + manage. |
| `origin.delete` | Remove an allowed origin | |
| `signing_key.create` | Create a successor signing key | **Rotation = create successor** (no `signing_key.rotate`). Manual or sweep-driven; activation follows [ADR 039](../../adrs/039-signing-key-rotation-and-incident-response.md). Not in-place secret replacement. |
| `signing_key.read` | Read/list `/projects/{id}/signing_keys` | Public/status metadata only; never exposes private key material. |
| `signing_key.delete` | Delete a signing key | Includes emergency removal after a successor exists. Keep `create`/`delete`; do not fold rotation into a single rotate verb. |
| `destination.read` | Read/list `/projects/{id}/destinations` | Where the project's events are sent; a webhook is one `type` of destination ([ADR 049](../../adrs/049-events-api-retention-export.md#amendment-2026-12-30-a-projects-own-export-is-a-destination)). |
| `destination.write` | Create/update a destination | Create + manage. Lets the project's events out. |
| `destination.delete` | Remove a destination | |

Some configuration may continue to be delivered through `zitadel push` rather
than resource-specific REST endpoints; the pushed operation must still require
the corresponding resource permission.

### Teams

> **Verb model:** provisioning-boundary — `team_admin` has `team.write` but not `team.create`.

| Permission | Endpoints | Notes |
|---|---|---|
| `team.create` | `POST /teams` | |
| `team.read` | `POST /teams/query`, `GET /teams/{id}`, `POST /users/query` with `expand: ["lifecycle_owner_team"]` | Team resource only. Does **not** imply `team_membership.*` or `user.*`. Required on top of `user.read` to resolve `metadata.lifecycle_owner_team_id` into the team itself — the id alone is served unconditionally. **Drift ([ADR 036](../../adrs/036-api-credential-planes.md)):** granular scopes are not minted yet, so an operator project secret satisfies this interim — preview secrets do not. Tighten when #420 lands. **Sessions ([#1300](https://github.com/zitadel/nextgen/issues/1300)):** a Console session carries no scopes, so on `POST /users/query` alone the resolver answers instead: the session needs `viewer` on the target project, the finest read role the system catalog has ([ADR 054](../../adrs/054-customer-collaboration-grants.md) §5). A partial foothold still lists, but gets 403 on the expansion. The other endpoints in this row keep requiring the scope. |
| `team.write` | `PATCH /teams/{id}` | Team attributes only. Does **not** imply `team_membership.*`, invitations, or billing. **Personal team:** the platform user a personal team is created for is its admin (`team.admin`, [ADR 099](../../adrs/099-roles-at-every-level.md) §2), which replaces [ADR 054](../../adrs/054-customer-collaboration-grants.md) §2's `team.owner`. Other users and teams there are outside the grant's scope and answer 404 like unknown ids ([#2112](https://github.com/zitadel/nextgen/issues/2112)); lists answer with a partial view. |
| `team.delete` | `DELETE /teams/{id}` | Deactivates and tombstones the team, cascading to memberships and lifecycle-owned users (ADR 024). Deactivating a team that holds a role on another project through a team grant also needs the caller to hold at least that role there; one that owns a project is refused with `team.owns_project`, one whose cascade would leave a team that holds a project without an active admin with `proj.last_owner`; deactivating a team ends the roles held on it, and on the platform project one that owns an active account's lifecycle is an operator's ([ADR 094](../../adrs/094-project-permission-model.md) §7). |

### Users

> **Verb model:** provisioning-boundary — split normative for custom grants;
> `team_admin` / `project_admin` include `user.create` / `user.write` /
> `user.set_password` / `user.delete`. **Credential-tier split:** admin
> credential ops (set/reset password) are a separate permission, not part of
> `user.write`.

| Permission | Endpoints | Notes |
|---|---|---|
| `user.create` | `POST /users` | With `team_id`, the new membership confers the team's roles, so the caller must also pass `team_membership.create`'s rule on that team ([ADR 094](../../adrs/094-project-permission-model.md) §7). |
| `user.read` | `POST /users/query`, `GET /users/{id}`, `GET /users/{id}/identity_links`, `GET /users/{id}/passkeys`, `GET /users/{id}/password` | Get + list; full representation for now. Listing is `POST /users/query` — there is no `GET /users`. `project_id` is optional and defaults to the credential's project; a session may name another project it holds a grant on (#1300), a project secret only its own. |
| `user.write` | `PATCH /users/{id}`, non-credential action verbs (e.g. `verify_email`) | Profile / attribute edits. Does **not** include setting another user's password — see `user.set_password`. `PATCH /users/{id}` takes the full project secret (`project.write`; the `user.write` scope is not checked) or a Console session, and needs editor access on the user's project. An editor can change any user's other attributes there and move a user to another schema of the project. A change to the attribute the schema designates with `x-identifier`, or a move to a schema that designates another, asks `admin`, and for a user of the platform project the cover check: the caller holds, on every project, at least each role the user holds there, and `platform#admin` when the user does. On the platform project only a platform admin changes another user's identifier, from their own console session signed in within the last 15 minutes ([ADR 098](../../adrs/098-root-account-and-platform-admins.md) §3) ([ADR 094](../../adrs/094-project-permission-model.md) §4). |
| `user.set_password` | `PUT /users/{id}/password`, `POST /users/{id}/passkeys/registrations`, `POST /users/{id}/passkeys/registrations/{registration_id}` | **Credential-tier, account-takeover-grade.** Admin sets/resets *another* user's password. Asks `admin` on the user's project, the cover check for a user of the platform project, and on the reserved platform project a platform admin, who sets a password there only from their own console session signed in within the last 15 minutes ([ADR 098](../../adrs/098-root-account-and-platform-admins.md) §3); the Console cookie calls only the password write, not the passkey registrations ([ADR 094](../../adrs/094-project-permission-model.md) §4, §5). Held separately so a profile-editor / help-desk role can hold `user.write` without it. OpenAPI tags this endpoint `user.write` today (see [Drift notes](#drift-notes)). Reserve `user.reset_mfa` / similar for future admin factor-reset endpoints. |
| `user.delete` | `DELETE /users/{id}` | Takes the full project secret (`project.write`; the `user.delete` scope is not checked) or a Console session, and needs admin access on the user's project, and the cover check for a user of the platform project, where another user's deletion is a platform admin's. On the platform project only a platform admin deletes another user ([ADR 094](../../adrs/094-project-permission-model.md) §4). |

`/me` and `/me/memberships` are self-access and do not require system
permissions — they are gated by the session/credential itself. That includes
`GET /users/me/schema` (the schema the caller's own record is validated
against) and `GET /users/me/teams` (the caller's own roster). A user changing
their **own** password/factors is self-service (`/me`-gated), **not**
`user.set_password`.

A token issued for a person reads their own as their session does, capped by
the scope of what each read returns: `user.read` for `GET /users/me`, its
`passkeys`, `identity_links` and `password`; `project.read` for
`GET /users/me/projects`; `team.read` for `/teams`; `schema.read` for
`/schema`; `session.read` for `/sessions`, which lists their own sessions
([ADR 094 §6](../../adrs/094-project-permission-model.md#6-a-persons-own-reads-take-their-token)).
The scope is a ceiling, not a permission: no Check is asked. A project secret
is no person and reads none of them. `PATCH /users/me` and the `/sessions/me`
operations stay with the session cookie.

**Factor lifecycle** (passkey / OTP / recovery-code enroll, verify, remove) is
**not** a `user.*` permission — factor mutations flow through `auth_attempts`
(self-service / nonce-gated); see
[`authn-and-auth-flows.md`](authn-and-auth-flows.md). Do not add a
`user.manage_factors` catalog permission.

### Team memberships

> **Verb model:** provisioning-boundary — invites → `create`; role edits → `write`; `sk_team_` excludes `.create`/`.delete`.

| Permission | Endpoints | Notes |
|---|---|---|
| `team_membership.create` | `POST /teams/{team_id}/memberships` | Adds an existing user of the team's project. The handler asks `admin` on the project: a membership can carry admin. It also takes `admin` on the team itself (`team.admin`, [ADR 099](../../adrs/099-roles-at-every-level.md) §1). For a team of the platform project, the membership confers every role the team's grants hold, so the caller must also hold at least each of them; to a team that holds a project, only its admins or a platform admin add one (`team_admins_only`, ADR 099 §2). Membership itself confers nothing on the projects the team holds ([ADR 094](../../adrs/094-project-permission-model.md) §7). |
| `team_membership.read` | `GET /teams/{id}/memberships`, `GET /team_memberships/{id}`, `GET /users/{id}/teams`, `GET /users/{id}` with `team_id`, `POST /users/query` with `expand: ["teams"]` or a `team_id` filter | Required on top of `user.read` for the user-side membership reads: reading users is not reading memberships. The `team_id` filter is gated with the expansion — it answers "who is in this team" a page at a time, which is the same read. **Drift ([ADR 036](../../adrs/036-api-credential-planes.md)):** granular scopes are not minted yet and memberships have no RSI kind, so an operator project secret satisfies this interim — preview secrets do not. Tighten when #420 lands. **Sessions ([#1300](https://github.com/zitadel/nextgen/issues/1300)):** a Console session carries no scopes, so on `POST /users/query`, `GET /users/{id}` with `team_id` and `GET /users/{id}/teams` the resolver answers instead: the session needs `viewer` on the target project, the finest read role the system catalog has ([ADR 054](../../adrs/054-customer-collaboration-grants.md) §5). A partial foothold still lists, but gets 403 on the expansion. The other endpoints in this row keep requiring the scope. |
| `team_membership.write` | `GET`, `PUT` and `DELETE /platform/teams/{team_id}/memberships/{user_id}/role` (`GET` takes `team_membership.read`) | A member's role on one of the platform's teams: `admin`, `editor` or `viewer`, which holds on every project the team holds; a customer project's teams hold none ([ADR 099](../../adrs/099-roles-at-every-level.md) §1). Only an active member holds one. Held to `team_membership.create`'s rule: the team's admins, the admins of its project and platform admins give it. Taking `admin` from a team's last active admin is refused with `team.last_admin`, and for a team that holds a project with `proj.last_owner`. Replaces old `team.roles.assign`. |
| `team_membership.delete` | `DELETE /teams/{team_id}/memberships/{user_id}` | The handler asks `admin` on the project, and holds removal to `team_membership.create`'s rule, since it ends the roles the team gave ([ADR 094](../../adrs/094-project-permission-model.md) §7). Removing a member ends the roles they hold on the team. Refused with `proj.last_owner` for the last active admin of a team that holds a project. |

### Team invitations (MVP: folded)

Invitations are **pre-membership** state: send, list, resend, revoke before the
invitee accepts. Accepting an invite creates a `team_membership` (usually
self-service via the invite token, not an admin permission).

For MVP, invitation management folds into `team_membership.create` (send /
direct add) and `team_membership.delete` (revoke pending or remove member).
Split to `invitation.*` later if a role should invite without
`team_membership.write` (e.g. HR can invite, only admins change roles).

**`sk_team_` note:** the team credential allowlist grants
`team_membership.read` and `.write` only — not `.create` or `.delete`. Roster
add/remove and invitation send/revoke require a user token (e.g. `team_admin`
bundle), not a team machine token. Intentional unless product revisits.

Planned nested path: `/teams/{id}/invitations` (see [`resource-map.md`](resource-map.md)).

### Billing (platform project — explicit, not folded)

> **Verb model:** read-write-only — no `billing.create`.

Billing applies only to teams in the **platform project** (paying developer
accounts). It is **not** folded into `team.write` — finance/governance should
not require full team mutation.

HTTP surface is still placeholder (`/teams/{id}/billing` in resource-map only).
Planned permissions once specified:

| Permission | Intended operations | Notes |
|---|---|---|
| `billing.read` | View tier, subscription status, seat usage, invoices/receipts | From platform docs: Free / Pro / Enterprise tiers, seat counts. |
| `billing.write` | Change plan/tier, payment method, billing contact | Gated to team owner (see [`platform/secret.md`](../platform/secret.md) capability matrix). Claim attaches the billing relationship. |

Until endpoints exist, treat `billing.*` as reserved catalog names — do not
grant them via `team.write`.

### Platform (deployment-wide)

| Permission | Intended operations | Notes |
|---|---|---|
| `platform.admin` | Every operation `project.admin` allows, on every project of the deployment; `GET /users/me/projects` lists every project | [ADR 075](../../adrs/075-platform-operators.md), [ADR 098](../../adrs/098-root-account-and-platform-admins.md) §3. Users of the platform project only, never a team or a secret; granted by the `platform.operators` configuration (the root account's row included) or by another platform admin through `POST /platform/admins`. Not a role on the platform project: the platform project has no roles of its own ([ADR 099](../../adrs/099-roles-at-every-level.md) §3). |
| `platform.read` | `GET /platform/admins` | Lists the platform admins, the root account first; a platform admin only. The writes `POST /platform/admins` and `DELETE /platform/admins/{user_id}` take no scope: only the person's own console session, signed in within the last 15 minutes, calls them ([ADR 098](../../adrs/098-root-account-and-platform-admins.md) §3). The same session is asked of a platform admin to set a platform-project user's password or change their identifier, their own included; the platform project's sign-in configuration stays open to a platform admin's token for now. |

### Applications

> **Verb model:** manage — `write` = create + update (no `application.create`); `delete` separate. No `application.manage` permission. Update is a revise: an application is a chain of immutable revisions, so `write` publishes one rather than editing in place.

| Permission | Endpoints | Notes |
|---|---|---|
| `application.read` | `GET /applications/{application_id}`, `GET /applications/revisions/{revision_id}`; `POST /applications/query` (#2789) and `GET /applications/{application_id}/revisions` **not yet exposed** | Never returns a client secret. A release pins an application revision, which the revision get reads (ADR 063 §4); they carry the same scope as the get. |
| `application.write` | `POST /applications`, `POST /applications/{application_id}/client_secret/rotate` | Create + revise: the `slug` in the submitted document decides whether it creates a registered application or appends a revision to an existing one in the project. A new client's secret is returned once. Replacing a client's secret is an update of the application, as a retry with the same `Idempotency-Key` already was: it asks the editor relation on the project, as a publish does, and returns the new secret once. Its `revoke` ends the previous secrets, a removal under `.write` for the same reason. |
| `application.delete` | `DELETE /applications/{application_id}` | **Not yet exposed** — target shape. |

### Identity providers

> **Verb model:** manage — `write` = create + update (no `connection.create`); `delete` separate. No `connection.manage` permission. Update is a revise: a connection is a chain of immutable revisions, so `write` publishes one rather than editing in place.

| Permission | Endpoints | Notes                                                                                                                                                         |
|---|---|---------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `connection.read` | `POST /connections/query`, `GET /connections/{connection_id}`, `GET /connections/{connection_id}/revisions`, `GET /connections/revisions/{revision_id}` | Get + list; list is project-scoped. Config files reference a connection by `slug`; the query resolves one with `equals` on `slug`, as teams resolve a name. Revision reads carry the same scope as the get. |
| `connection.write` | `POST /connections` | Create + revise: the `slug` in the submitted document decides whether it creates a connection or appends a revision to an existing connection in the project. A Cross App Access connection lets an issuer's identity assertions get tokens for the project's users: on the platform project, only operators hold this write. |
| `connection.delete` | `DELETE /connections/{connection_id}` | **Not yet exposed** — target shape.                                                                                                                           |

### App groups

> **Verb model:** manage — `write` = create + update (no `app_group.create`); `delete` separate. No `app_group.manage` permission.

| Permission | Endpoints | Notes |
|---|---|---|
| `app_group.read` | `GET /app_groups/{id}` | |
| `app_group.write` | `POST /app_groups`, `PATCH /app_groups/{id}` | Create + manage. |
| `app_group.delete` | `DELETE /app_groups/{id}` | |

### Role assignments (access bindings)

> **Verb model:** soft split — `create` vs `write` useful for delegation; default bundles give full CRUD.

A **role assignment** gives a user or a team a role (`viewer`, `editor` or
`admin`) on a project: the platform's record of who may act on it, read back as
the project's members (ADR 099). This is the `/role_assignments` management
resource. It is neither OAuth `grant_type` on `/oauth/token` nor the
authorization a project gives its own users inside it, which keeps its own words.

| Permission | Endpoints | Notes |
|---|---|---|
| `role_assignment.create` | `POST /role_assignments` | Give a user or team a role on a project. |
| `role_assignment.read` | `GET /role_assignments/{role_assignment_id}` | |
| `role_assignment.write` | `PATCH /role_assignments/{role_assignment_id}` | Update an existing binding (e.g. a role change). |
| `role_assignment.delete` | `DELETE /role_assignments/{role_assignment_id}` | Revoke access. |

### Delegations

> **Verb model:** read + delete only: a delegation is created by the token
> endpoint's JWT bearer grant (ID-JAG), never through the API.

A **delegation** is one client's authority to act for one user, given by an
identity assertion of a Cross App Access connection's issuer. Both operations ask the admin
role on the project: who acts for whom is the project's record of authority.

| Permission | Endpoints | Notes |
|---|---|---|
| `delegation.read` | `POST /delegations/query`, `GET /delegations/{delegation_id}` | Admin role, not viewer. |
| `delegation.delete` | `POST /delegations/{delegation_id}/revoke` | Revoke; the row stays, revoked. |

### Schemas (user schemas)

> **Verb model:** manage — `write` = create + update (no `schema.create`); matches OpenAPI `schema.write`. `delete` separate where exposed. No `schema.manage` permission.

User profile / directory schema definitions. URL stays `/schemas`; permission
prefix is `schema.*` for now. Rename to `user_schema.*` is optional if another
schema type appears — same compound-type rule as `team_membership`. Endpoints
are in [`resource-map.md`](resource-map.md#user-schemas); create, list, and get
exist today (`schema.write` covers create) — `PATCH`/`DELETE /schemas/{schema_id}` are
not yet exposed.

| Permission | Endpoints | Notes |
|---|---|---|
| `schema.read` | `GET /schemas`, `GET /schemas/{schema_id}` | Get + list; list is project-scoped. |
| `schema.write` | `POST /schemas`, `PATCH /schemas/{schema_id}` | Create + manage. `POST /schemas` exists (OpenAPI `schema.write`); `PATCH` **not yet exposed**. |
| `schema.delete` | `DELETE /schemas/{schema_id}` | **Not yet exposed** — target shape. |

### Flow definitions

> **Verb model:** manage — `write` = create, and every create publishes a new revision; `delete` has no endpoint. No `flow_definition.manage` permission.

| Permission | Endpoints | Notes |
|---|---|---|
| `flow_definition.read` | `GET /flow_definitions`, `GET /flow_definitions/{flow_definition_id}` | Get + list. Validate / simulate read-only probes are **planned**, not yet exposed. |
| `flow_definition.write` | `POST /flow_definitions` | Publishes a new revision. A revision's status is fixed at creation, so there are no lifecycle verbs. |
| `flow_definition.delete` | — | `DELETE /flow_definitions/{flow_definition_id}` was removed in [#530](https://github.com/zitadel/nextgen/issues/530); the scope stays until retirement is decided ([#536](https://github.com/zitadel/nextgen/issues/536)). |

### Sessions

> **Verb model:** runtime — app-plane mutations vs operator admin. **`session.write`**
> covers both anonymous shell creation and handoff exchange (OpenAPI:
> `session.write` on both). **`session.read`** / **`session.delete`** are
> operator management (list/get/revoke).
>
> **Held by:** runtime-plane `session.write` belongs to the first-party app /
> flow-engine backend (`sk_proj_`), **not** admin bundles, `sk_team_`, or browser
> nonces. `session.read` / `session.delete` are admin grants: each session records
> the IP and user agent its user signed in from, so no viewer bundle holds them.
>
> **Relations of its own ([ADR 094](../../adrs/094-project-permission-model.md) §2–§3):**
> `session` is the catalog's first type below a project.
> `define reader: user or admin from project` and
> `define revoker: user or admin from project`, where `project` and `user` are
> implied by the session's own row and never assigned. A session is read and
> ended by its own user, by an admin of its project (an owning team's member
> included) and by operators; a viewer or an editor is refused.

| Permission | Endpoints | Notes |
|---|---|---|
| `session.read` | `POST /sessions/query`, `GET /sessions/{id}`, `GET /users/me/sessions` | List: `admin` on the project. Get: `session#reader`. `GET /users/me/sessions` is self-access: a person's own sessions, the scope capping their token. |
| `session.write` | `POST /sessions`, `POST /sessions/exchange` | App plane: optional anonymous shell; handoff exchange (create or upgrade authenticated session). |
| `session.delete` | `DELETE /sessions/{id}` | Revoke: `session#revoker`. |

### Auth attempts

> **Verb model:** runtime — `auth_attempt.write` covers start + all mutations
> (OpenAPI: `auth_attempt.write`). No `auth_attempt.create`.
>
> **Held by:** `auth_attempt.write` belongs to the first-party app / flow-engine
> backend (`sk_proj_`) or is nonce-gated in the auth flow — **not** admin
> bundles or `sk_team_`. `auth_attempt.read` is the operator/debug grant.

| Permission | Endpoints | Notes |
|---|---|---|
| `auth_attempt.read` | `GET /auth_attempts/{id}` | Operator/debug read. |
| `auth_attempt.write` | `POST /auth_attempts`, `POST …/challenges`, `POST …/verify`, `POST …/handoff`, `POST /sign_ins`, `POST /sign_ins/{attempt_id}/verify`, `POST /sign_ups` | App plane. Session materialization is `session.write` (`POST /sessions/exchange`). |

### Events

> **Verb model:** read-only. Unified `/events` surface (ADR 049) — the earlier
> split between identity `event.read` and admin `audit_event.read` /
> `/audit_events` is **retired**.

| Permission | Endpoints | Notes |
|---|---|---|
| `events.read` | `GET /events/{event_id}`, `GET /events` | All audit categories (`request`, `auth`, `session`, `admin`, `entity`, `signal`). Filter with `category` / `event_type`. The IP and user agent a request came from (`metadata.client.ip`, `metadata.client.user_agent`), and those of the visitor a sign-in call named (`metadata.visitor`), are answered only to an admin of the project, as a session's are ([ADR 094](../../adrs/094-project-permission-model.md), escalation path 6). |

### Imports

> **Verb model:** job-lifecycle — `create` + `read` only.

| Permission | Endpoints | Notes |
|---|---|---|
| `import.create` | `POST /imports` | |
| `import.read` | `GET /imports/{id}`, `GET /imports/{id}/errors` | |

---

## Nested name replacements

Old design/credential docs nested parent or scope into the permission name.
Replacements:

| Old name | Replacement | Still accurate? |
|---|---|---|
| `team.users.read` | `user.read` | **Yes.** Nesting only encoded “users in this team”; where stays on the grant/`sk_team_` boundary. Users are a flat resource (`/users`), not a team nested path. Because the boundary is no longer in the permission string, `sk_team_` grants must carry a resolver-enforced team scope (see [`credentials.md`](credentials.md#sk_team_-narrow-permission-model--locked)). |
| `team.users.write` | `user.write` (and usually `user.create` / `user.delete` as needed) | **Yes.** Same flattening; create/delete should be granted explicitly when needed. Same team-scope compensating requirement as `user.read`. |
| `team.memberships.read` / `.write` | `team_membership.read` / `team_membership.write` | **Yes.** Compound type, not dot nesting. |
| `team.roles.assign` | `team_membership.write` | **Yes.** Role assignment is a membership mutation. |
| `team.events.read` | `events.read` | **Yes.** Filter to the team via grant/credential scope. |
| `team.scim.sync` | TBD (`scim.sync` or similar) | **Parked** — SCIM interop exists (`/scim/v2/*` in resource-map); no management-permission mapping yet. |
| `origins.write`, `signing_keys.*` | `origin.write`, `signing_key.*` | **Yes.** Flat resource permissions; the project grant carries scope. |
| `apps.write` / `idps.write` | `application.write` / `connection.write` | **Yes.** Plural → singular; `apps` also becomes `application`. |
| `projects.settings.write` | `project.write` | **Yes.** No separate “settings” resource. |

---

## Default bundles

Bundles are optional RBAC-style convenience aliases. They are not required —
grants can reference individual permissions directly.

### `project_admin`

Full control over a project and its project-scoped resources.

```
project.create, project.read, project.write, project.delete,
branding.read, branding.write,
policy.read, policy.write,
oauth_settings.read, oauth_settings.write,
domain.read, domain.write, domain.delete,
feature.read, feature.write,
origin.read, origin.write, origin.delete,
signing_key.create, signing_key.read, signing_key.delete,
destination.read, destination.write, destination.delete,
team.create, team.read, team.write, team.delete,
user.create, user.read, user.write, user.set_password, user.delete,
team_membership.create, team_membership.read, team_membership.write, team_membership.delete,
application.read, application.write, application.delete,
connection.read, connection.write, connection.delete,
app_group.read, app_group.write, app_group.delete,
role_assignment.create, role_assignment.read, role_assignment.write, role_assignment.delete,
schema.read, schema.write, schema.delete,
flow_definition.read, flow_definition.write, flow_definition.delete,
session.read, session.delete,
auth_attempt.read,
events.read,
import.create, import.read
```

> Runtime-plane **`*.write`** (`session.write`, `auth_attempt.write`) are **not**
> included: app-plane / nonce-gated auth-flow operations, not admin provisioning
> grants (see [Create vs write](#create-vs-write) → *runtime*, and the
> origin-bound browser nonce below). Operator reads/revokes stay:
> `session.read`, `session.delete`, `auth_attempt.read`.

### `project_viewer`

Read-only access to all project resources.

```
project.read,
branding.read,
policy.read,
oauth_settings.read,
domain.read,
feature.read,
origin.read,
signing_key.read,
destination.read,
team.read,
user.read,
team_membership.read,
application.read,
connection.read,
app_group.read,
role_assignment.read,
schema.read,
flow_definition.read,
auth_attempt.read,
events.read,
import.read
```

`session.read` is not in this bundle: a viewer reads no session, its own
excepted ([ADR 094](../../adrs/094-project-permission-model.md) §3).

### `team_admin`

Manage a team's own resources (scoped to the team grant boundary). Illustrates
[provisioning-boundary](#create-vs-write) splits: includes `team.write` but
**not** `team.create`; full `team_membership.*` and user CRUD including
`user.set_password`.

```
team.read, team.write,
user.create, user.read, user.write, user.set_password, user.delete,
team_membership.create, team_membership.read, team_membership.write, team_membership.delete,
events.read
```

### `team_member`

**Audience:** org **staff** inside a customer-project team (legacy org-member
analogue) — not shop end-customers / app users. `user.read` here is roster
visibility within the team grant, appropriate for operators collaborating in
that tenant, not for end-user product roles.

Basic team-scoped access:

```
team.read,
user.read,
team_membership.read,
events.read
```

---

## Credential-class constraints

Permission grants are further constrained by credential class. The resolver
enforces these before evaluating grants.

### `sk_proj_…`

May hold any system permission within the granted project scope. This is a
project-scoped **service token** (opaque `sk_*` bearer), not a user-managed
PAT. Bootstrap minting (create/claim) is outside this catalog; a first-class
`api_key` management resource is [parked](#open-questions).

### `sk_team_…` — LOCKED

Hard allowlist (see [`credentials.md`](credentials.md#sk_team_-narrow-permission-model--locked)).
Anything not listed under **MAY** is denied; **MUST NEVER** emphasizes
high-risk names (not a second allow path).

```
MAY:
  team.read                          (own team only — resolver-enforced team
                                      scope)
  user.read, user.write              (within this team only; profile edits only,
                                      NOT user.set_password)
  team_membership.read, team_membership.write
                                     (not .create / .delete — roster changes
                                      are human/owner operations; see Invitations)
  events.read                        (filtered to this team)

MUST NEVER:
  user.set_password                  (account takeover — human/owner op only)
  project.*
  branding.*
  domain.*
  feature.*
  origin.*
  signing_key.*
  destination.*
  team.create, team.write, team.delete
                                     (team administration stays human/team_admin;
                                      own-team team.read is under MAY)
  billing.*
  connection.*
  application.*
  app_group.*
  role_assignment.*
  schema.*
  flow_definition.*
  session.*
  auth_attempt.*
  import.*
  platform.*                         (cross-project — note: the platform itself is a project)
```

### Origin-bound browser nonce

Only the operations the nonce was minted for. No system catalog permissions
are grantable — browser nonces gate auth flow operations, not management.

---

## Drift notes

This catalog is the **target** permission model. This PR aligns OpenAPI's
plural scope names and missing scope declarations with it.
[`authz.md`](authz.md) and [`credentials.md`](credentials.md) are also aligned.
The remaining behavioral and endpoint gaps below are follow-up work.

**Verb model.** OpenAPI scopes for several resources use only `.read` and
`.write`, where `.write` means “create and update,” plus a separate `.delete`
where exposed. This catalog keeps that model for **manage**-class resources
(`application`, `idp`, `app_group`, `schema`, `flow_definition`, `branding`, `domain`,
`origin`, `destination`): no separate `.create`, and **no grantable
`manage` verb** — the class name means the resource’s full lifecycle
(`write` + `delete` where an endpoint exists); grants still name `write` or
`delete` explicitly (`write` alone does not authorize delete). It splits
`create` from `write` only on
[provisioning-boundary](#create-vs-write) resources (`user`, `team`, `project`,
`team_membership`) plus `role_assignment`. The verb-model follow-up's net-new scopes are
therefore `*.create` / `*.delete` on that provisioning set (not on `schema`,
which stays `schema.read` / `schema.write`). `signing_key` independently uses
`create` / `read` / `delete` (rotation = create successor; no `.rotate`). That
delta is smaller than a full-CRUD-everywhere model. `user.set_password` also
splits credential-tier ops out of `user.write`:
`PUT /users/{id}/password` is `user.write` in OpenAPI today and would move to
`user.set_password`.

**`project.read` vs preview secrets.** Catalog `project.read` is the target
operator read after [ADR 036](../../adrs/036-api-credential-planes.md) splits
credential planes. Until then, preview / origin-scoped secrets carry
`project.read` while operator project get/query remain `project.write` — see
the `project.read` row Notes.

**Project-scoped configuration.** OpenAPI already declares and uses
`branding.read` / `branding.write`. The current authorization compatibility
layer also lets legacy `project.write` reach branding; the target catalog does
not define that implication. This PR declares `domain.*`, `feature.*`,
`origin.*`, `signing_key.*`, and `destination.*` in OpenAPI so clients can
request the final names. Their resource-specific endpoints and enforcement
remain planned; declaring a scope does not make an absent endpoint available.
`destination.*` was declared as `webhook.*` until 2026-12-30.

**Role assignments.** OpenAPI names `role_assignment.create`,
`role_assignment.read` and `role_assignment.delete` on the role assignment
operations, which used the project's scopes before. `role_assignment.write`
waits for `PATCH /role_assignments/{role_assignment_id}`. They were called
`grant.*` until ADR 099 renamed platform grants to role assignments.

**Removals that stay on a `.write` scope.** An operation that removes names
its resource's own `.delete` scope, and `check-openapi-rules` holds that.
Three do not, each where its gate asks `editor` (the `open` rows of
`authz_contract_internal_test.go`):

- `deleteVariable` stays on `variable.write`. A `null` in `setVariables`
  removes a variable under the same scope, and whoever may overwrite a value
  can already destroy it, so a second scope would protect nothing.
- `removeProjectPreview` and `revokeRelease` stay on `deployment.write` and
  `release.write`. One ends a preview early and keeps its deployments; the
  other marks a release revoked and keeps it.

**Project invitations take the role assignment scopes.** An invitation to a project
([ADR 086](../../adrs/086-invitations.md)) ends in a role assignment, and its gate asks
what assigning a role asks. So `createInvitation` names `role_assignment.create`,
`listInvitations` and `getInvitation` name `role_assignment.read`, and
`cancelInvitation` names `role_assignment.delete`. They named `project.write` until a
person's token reached them: a client allowed to change a project could
then have created an `admin` invitation. Unlike `deleteVariable` above, the
write does not stand in for the removal: `createInvitation` with
`replaces_invitation_id` deletes the original, so of a person's token it
asks `role_assignment.delete` too, and `role_assignment.read` when it sends no `metadata` and so
answers with the original's. Team invitations stay open question 8.

`variable`, `deployment` and `release` have no rows in this catalog yet.

**Undeclared resource types.** Many other catalog resources have no OpenAPI scope
entries yet (e.g. `billing`; of `team_membership`, `.write` is not declared). `/schemas`
now appears in [`resource-map.md`](resource-map.md#user-schemas) but exposes only
create/list/get — `schema.write` covers create today, while update and
`schema.delete` remain target behavior without `PATCH`/`DELETE` endpoints.

### OpenAPI alignment completed in this PR

| Previous name / gap | Current OpenAPI | Outcome |
|---|---|---|
| `flow_definitions.*` | `flow_definition.read`, `.write`, `.delete` | Renamed in declarations, endpoint security, generated code, and authorization checks. |
| Mixed `sessions.*` / `session.*` | `session.read`, `.write`, `.delete` | Singular throughout. `session.write` covers both `POST /sessions` and `POST /sessions/exchange`. |
| `auth_attempts.*` | `auth_attempt.read`, `.write` | Singular throughout. `auth_attempt.write` covers start and challenge/handoff mutations. |
| Session and auth-attempt endpoint scopes were undeclared | `session.*`, `auth_attempt.*` declared | Endpoint references and OAuth declarations now agree. Exchange remains `session.write`, not `auth_attempt.write`. |
| Planned project configuration scopes were undeclared | `domain.*`, `feature.*`, `origin.*`, `signing_key.*`, `destination.*` (first as `webhook.*`) declared | Final names are requestable; endpoint implementation remains separate work. |

**Declared ≠ enforced, for a secret.** Naming a scope in `oauth2.yaml` and on
an operation's `security` block records the contract; for a project secret or a
preview secret it does not by itself gate the request. A token issued for a
person is the exception: `SecurityHandler.HandleOAuth2` refuses it with `403
auth.scope_insufficient` on an operation that names a scope it was not issued
with, by the generated per-operation requirement list (`oauth2ScopesOAuth2`), and
its scopes are a ceiling on the person's grants, never a grant
([ADR 092 §8](../../adrs/092-mcp-server.md#8-a-persons-token-on-the-same-endpoint)).
For such a token `project.read` covers the project reads that name
`project.write` (see "`project.read` vs preview secrets" above).
For a secret, `SecurityHandler.HandleOAuth2` (`internal/api/security.go`) verifies the bearer and
stores the token's scopes in the request context, but ignores that list. Enforcement happens only where
a handler calls `requireProjectAccess` — currently schemas, flow definitions, users,
teams, branding, and project management. Session and auth-attempt handlers do **not**
check `session.*` / `auth_attempt.*` today, so those names are declarations awaiting
enforcement. Two related consequences:

- Runtime enforcement still routes through the legacy `project.write` umbrella (see
  [`authz.md`](authz.md#permission-resolution)), so the no-inheritance rule above is
  not yet observable at runtime.
- Wiring per-operation scope checks (whether in `HandleOAuth2` or per handler) belongs
  with the verb-model follow-up, since both change enforcement rather than naming.

---

## Open questions

1. **Directory vs PII for users** — deferred. A future `user.list` (roster /
   non-PII) vs `user.read` (full detail) split is attractive for B2B
   directories; not in this draft. Until then `user.read` covers get + list.
2. **SCIM sync** — former `team.scim.sync`. SCIM is a hosted interop surface
   (`/scim/v2/Users`, `/scim/v2/Groups` in resource-map) with no
   **management-permission** mapping yet. Park until `scim.sync` (or similar) is
   defined.
3. **API key management resource** — park. Opaque `sk_proj_` / `sk_team_`
   service tokens remain (bootstrap at project create/claim; see
   [`credentials.md`](credentials.md)). Do **not** lock `api_key.*` permissions,
   default-bundle grants, or `sk_team_` allowlist entries until product decides
   first-class key CRUD vs OAuth2 client-credentials vs secret-rotate-only.
   URL sketches in resource-map / credentials stay design inventory, not catalog
   contract.
4. **Project configuration endpoint shapes** — permission names are locked
   independently from `project.*`; exact REST operations for domains, features,
   allowed origins, signing keys, and destinations still need specification.
5. **`app_group` product decomposition** — flagged OPEN in resource-map.md.
   Catalog names may change if app_groups are restructured.
6. **`schema.*` vs `user_schema.*`** — only user schemas exist today; URL is
   `/schemas`. Rename permission prefix if a second schema kind appears.
7. **Billing** — `billing.read` / `billing.write` reserved for platform-project
   teams; endpoints not specified yet (see [Billing](#billing-platform-project--explicit-not-folded)).
8. **Team invitations** — folded into `team_membership.create` / `.delete` for
   MVP; promote to `invitation.*` if invite-without-membership-admin is
   needed. Project invitations are decided: they take the role assignment scopes (see
   [Drift notes](#drift-notes)).
9. **Project creation gating across deployments** — `POST /projects` is
   anonymous bootstrap + claim in cloud (self-service signup, `security: []`),
   but authenticated `project.create` with no claim on-prem / when an admin
   provisions an additional project. [`hierarchy.md`](hierarchy.md#self-hosted-exposes-the-same-api-shape-as-cloud)
   LOCKs "same API shape, SDK does not branch on deployment mode" and
   anticipates self-hosted growing to multiple projects. Resolve how one
   endpoint applies `project.create` when a credential is present vs allows the
   anonymous path — e.g. contextual auth (credential ⇒ enforce `project.create`;
   anonymous ⇒ unclaimed project), or a uniform bootstrap where claim is
   auto-completed on-prem. Ties to the reserved-vs-real status of
   `project.create`.

## See also

- [`authz.md`](authz.md) — the permission-check invariant
- [`credentials.md`](credentials.md) — credential classes and `sk_team_` allowlist
- [`resource-map.md`](resource-map.md) — endpoint surface
- [ADR 032](../../adrs/032-permission-catalogs.md) — shared catalog architecture
- [ADR 033](../../adrs/033-internal-permission-management.md) — system catalog decision
