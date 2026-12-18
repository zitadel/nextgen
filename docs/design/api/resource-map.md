# Resource Map

> The full endpoint surface grouped by concern. Flat-by-ID where a resource has a globally-unique identifier; nested under a parent otherwise. For the rule, [`url-architecture.md`](url-architecture.md). For vocabulary, [`../glossary.md`](../glossary.md).

## How to read this page

API paths are shown without their prefix: `/projects` is served at `/api/v1/projects` ([ADR 077](../../adrs/077-api-path-prefix.md)), and until 1.0.0, deprecated, at `/projects` too. [Hosted protocol surfaces](#hosted-protocol-surfaces) and [Debug](#debug) paths are shown as served, at the root. Header-selected versioning (`Zitadel-Version`) is target design — the shipped API is unversioned (see [`conventions.md`](conventions.md#direction-not-shipped)).

Standard REST semantics apply: `POST` on the collection creates, `GET` on the collection lists (scope required — see [`url-architecture.md`](url-architecture.md#scope-resolution-as-a-first-class-invariant)), and `GET`/`PATCH` on the item reads/updates. `DELETE` on managed resources runs the resource's lifecycle semantics first (usually deactivate/tombstone); it is not a blind SQL hard-delete. Action verbs use slash form (`POST /users/{id}/verify_email`).

---

## Projects

A project is a tenant / deployment. One project is reserved as the **platform project** (server-side discovery of its ID is target design — see [`conventions.md`](conventions.md#direction-not-shipped)).

```http
/projects
/projects/{id}
/projects/{id}/domains
/projects/{id}/features
/projects/{id}/origins
/projects/{id}/origins/remove
/projects/{id}/signing_keys
/projects/{id}/api_keys
```

Branding is project-scoped but flat by revision id — see [Branding](#branding).

---

## Branding

Immutable per-project login-appearance revisions (ADR 040). Create publishes a
new revision; there is no update or delete. Flow responses resolve the latest
revision for the project.

```http
/branding
/branding/{branding_id}
```

Create/list are project-scoped (project id on the request, matching OpenAPI):

```http
POST /branding                  # publish a new revision
GET  /branding                  # list revisions for the project, newest first
GET  /branding/{branding_id}
```

Permission names in
[`system-permission-catalog.md`](system-permission-catalog.md#project-scoped-configuration).

---

## Teams

Teams live inside projects. A team in the platform project is a paying developer account; a team in a customer project is a B2B end-customer tenant. Same resource, different context.

```http
/teams/{id}
/teams/{id}/memberships         # list/create within a team
/teams/{id}/invitations
/teams/{id}/billing             # only meaningful for teams in the platform project
/teams/{id}/api_keys
```

Create takes an explicit `project_id`; the list takes an optional one,
defaulting to the credential's project like `POST /users/query`:

```http
POST /teams?project_id=…        # body: { name, ... }
POST /teams/query               # structured filters + cursor pagination (ADR 031)
GET  /users/{user_id}/teams     # the teams a user belongs to
```

`DELETE /teams/{id}` deactivates/tombstones the team, revokes team-scoped API
keys, and deactivates/removes memberships. Self-owned users survive. Users whose
lifecycle owner is the deleted team are deactivated according to policy.
See [ADR 024](../../adrs/024-user-team-lifecycle-ownership.md).

---

## Users

Users live inside projects. A user in the platform project is a developer/admin; a user in a customer project is an end-user. Users do not live inside teams; memberships attach users to teams.

```http
/users/{id}
/users/{id}/identity_links      # provider accounts a sign-in linked to the user
/users/{id}/password            # when the current password was set (PUT sets it)
/me                             # resolves to the calling user
/me/memberships                 # every team_membership the caller holds
/users/me/schema                # the schema the caller's own record is validated against
/users/me/teams                 # the caller's own team roster
```

Create takes an explicit scope; the list derives it from the credential:

```http
POST /users?project_id=…        # body: { schema, attributes: { email, ... } }
POST /users/query               # structured filters + cursor pagination (ADR 031)
```

There is no `GET /users`, matching projects and teams. `POST /users/query`
takes an optional `project_id`, defaulting to the credential's project (#1300).

`DELETE /users/{id}` deactivates/tombstones the user, revokes sessions, tokens,
and credentials, and deactivates memberships. Teams and resources the user
created or administered are preserved unless a resource-specific cleanup policy
says otherwise.

---

## Memberships

One membership kind: a user is a member of a team with roles and membership
status. Membership is team roster/status/provisioning state. FGA may consume it
as an authorization fact, but membership is not proof that the team owns the
user's identity lifecycle.

```http
# Target design — no membership endpoints are shipped yet.
# The shipped read surface is GET /users/{user_id}/teams.
/team_memberships/{id}
POST /team_memberships          # body: { team_id, user_id, roles: [...] }
DELETE /team_memberships/{id}
```

`DELETE /team_memberships/{id}` removes access to that team. It only
deprovisions the user if that membership is the configured lifecycle-owner
relationship and policy requires deprovisioning.

---

## User schemas

User profile / directory schema definitions — the field structure that user
records follow. Only user schemas exist today; the collection is project-scoped.

```http
/schemas
/schemas/{schema_id}
```

Create/list with explicit scope:

```http
POST /schemas                   # create a user schema
GET  /schemas?project_id=…&object_type=…
GET  /schemas/{schema_id}
```

`PATCH`/`DELETE /schemas/{schema_id}` are **not yet exposed** — create, list, and get
only. Permission names in
[`system-permission-catalog.md`](system-permission-catalog.md#schemas-user-schemas).

---

## Credentials (globally addressable)

> **Parked as a management resource** — see
> [`system-permission-catalog.md` open questions](system-permission-catalog.md#open-questions)
> and [`credentials.md`](credentials.md#api-keys-as-first-class-resources--parked).
> Opaque `sk_*` service tokens remain; first-class `/api_keys` CRUD is not catalog
> contract yet. URL inventory below is design sketch only.

```http
/api_keys/{id}
/api_keys/{id}/rotate
/api_keys/{id}/revoke
```

Listing under the owning scope (`/projects/{id}/api_keys`, `/teams/{id}/api_keys`)
was part of the same sketch. Detail in [`credentials.md`](credentials.md).

---

## Other identity resources

```http
/applications/{application_id}              # registered applications with their OAuth clients
/connections/{connection_id}
/role_assignments/{role_assignment_id}
/app_groups/{id}                # what used to be called "project" (the authz container)
```

> **OPEN:** product decomposition of `app_groups`. Today's "project" conflates "group of related apps" and "role/permission container" — these might be separable and cleaner as distinct resources. Flagged for product review, not blocking API design.

---

## Auth flows

Scope derived from payload; full walk-through in [`authn-and-auth-flows.md`](authn-and-auth-flows.md).

```http
POST /bootstrap/challenge                # { project_id, client_type }
POST /auth_attempts                      # { project_id, challenge_nonce, session_id? }
GET  /auth_attempts/{id}
POST /auth_attempts/{id}/challenges
POST /auth_attempts/{id}/challenges/{challenge_id}/verify
POST /auth_attempts/{id}/handoff
POST /sessions/exchange
```

---

## Sessions (durable, post-auth only)

```http
POST   /sessions                         # optional anonymous pre-auth shell
POST   /sessions/query                   # operator list — structured filters + cursor pagination
GET    /sessions/{id}                    # operator get
DELETE /sessions/{id}                    # operator revoke (not logout; idempotent 204)
GET    /sessions/me                      # end-user get (`sessionCookie` scheme)
DELETE /sessions/me                      # end-user logout (`sessionCookie` scheme)
```

Sessions carry factors + `assurance_levels[]`. Clients read and revoke
sessions; factor changes flow through `auth_attempts`. Detail in
[`../flowengine/session-api.md`](../flowengine/session-api.md).

---

## Flow engine runtime

The UI-orchestration layer that runs on top of auth_attempts. Detail in [`../flowengine/flow-engine.md`](../flowengine/flow-engine.md).

```http
POST /flows                      # start a flow run
GET  /flows/{flow_id}                 # read the current step
POST /flows/{flow_id}/submit          # submit the current step
```

Until 1.0.0 the three also answer, deprecated, at `/flow`, the collection's name before it became plural ([ADR 077 §4](../../adrs/077-api-path-prefix.md#4-the-root-keeps-answering-through-0x)).

Flow definition management:

```http
POST /flow_definitions          # publish a new revision
GET  /flow_definitions?project_id=…&name=…
GET  /flow_definitions/{flow_definition_id}
# planned: POST /flow_definitions/{flow_definition_id}/validate
# planned: POST /flow_definitions/{flow_definition_id}/simulate
```

A flow definition is an immutable revision ([ADR 035](../../adrs/035-configuration-environments.md)):
every `POST` assigns a new id, a repeated `name` is a new revision of that
flow, and the `name` filter lists one flow's revisions newest first. There
is no update or delete; retirement waits for releases
([#536](https://github.com/zitadel/nextgen/issues/536)).

---

## Events and audit

Unified wide-event audit stream. See [ADR 048](../../adrs/048-wide-events-internal-audit-primitive.md)
(internal model) and [ADR 049](../../adrs/049-events-api-retention-export.md) (API,
retention, export).

```http
GET /events/{event_id}?project_id=… # project-scoped get (events not in resource_scope_index)
GET /events?project_id=…
         &category=…          # request | auth | session | admin | entity | signal
         &event_type=…
         &actor_id=…
         &client_id=…
         &session_id=…
         &flow_id=…
         &request_id=…
         &fingerprint=…
         &entity_type=…
         &entity_id=…
         &team_id=…           # emit-time team scope filter
         &created_after=…
         &created_before=…
         &page_token=…
```

`GET /events/{event_id}` is **project-scoped**: resolve `project_id` from the
credential (or require it explicitly), authorize, then load
`(project_id, id)`. Events are **not** registered in `resource_scope_index`
(TTL audit volume). List/get authorization uses emit-time `team_id` stored on
the event, not recomputed membership. See [ADR 049](../../adrs/049-events-api-retention-export.md).

`category=admin` covers admin and configuration changes (formerly sketched as
`/audit_events`). `category=auth` and `category=session` cover sign-in, token,
and session lifecycle events.

---

## Webhooks

The URLs a project's events are sent to ([ADR 103](../../adrs/103-project-webhooks.md)).
The paths are flat and every operation names the project in `project_id`. A
webhook is not registered in `resource_scope_index`: the project decides
access. The server stores webhooks and does not deliver to them yet.

```http
POST   /projects/{project_id}/webhooks                             # returns the signing secret, this once
GET    /projects/{project_id}/webhooks                             # newest first
GET    /projects/{project_id}/webhooks/{webhook_id}
PATCH  /projects/{project_id}/webhooks/{webhook_id}                # url, description, event_types, enabled
DELETE /projects/{project_id}/webhooks/{webhook_id}                # removes the row
POST   /projects/{project_id}/webhooks/{webhook_id}/rotate_secret  # returns the new secret, this once
```

Permission names in
[`system-permission-catalog.md`](system-permission-catalog.md#project-scoped-configuration).

---

## Imports and bulk

```http
POST /imports                            # body: { type: "users" | "teams" | ..., ... }
GET  /imports/{id}
GET  /imports/{id}/errors
```

No generic `/batch`. Resource-specific bulk endpoints only when demand is real.

---

## Caller convenience

```http
# Target design — none of these are shipped yet.
GET /me
GET /me/memberships
GET /capabilities                        # split public/authenticated — direction, see conventions.md
```

---

## Hosted protocol surfaces

Legacy / interop protocols. The REST API above is the primary surface; these sit alongside.

```http
# OIDC
/.well-known/openid-configuration
/authorize                               # OIDC Adapter stores auth_request, drives auth_attempts internally
/token
/userinfo
/end_session

# SAML
/saml/sso
/saml/acs
/saml/metadata

# SCIM
/scim/v2/Users
/scim/v2/Groups
```

---

## Debug

Pre-platform, no auth.

```http
GET /debug/healthz
GET /debug/readyz
```

---

## Project context reference

Quick lookup for which project a given use case targets.

| Use case | Project context | Notes |
|---|---|---|
| A developer signs in to the console | Platform project | Would resolve via the planned `/capabilities` `defaults.project_id` (direction); today the console reads `GET /console/runtime.json`. |
| A paying team adds a developer | Platform project | `POST /team_memberships` with `team_id` pointing at the paying team. |
| A customer creates a project | Customer project (the new one) | `POST /projects` mints the resource; claim later attaches it to a platform-project team. |
| A customer adds a B2B tenant | Customer project | `POST /teams` with `project_id` = the customer project. |
| An end-user signs up in the customer's app | Customer project | `POST /users` with `project_id` = the customer project. |

---

## Search, bulk, aggregation — MVP scope

| Area | Status |
|---|---|
| **Search** | Typed filters on each resource's query endpoint ([ADR 031](../../adrs/031-openapi-querying.md)), and `search` (`POST /search`) for text across resource types in one project ([ADR 087](../../adrs/087-search.md)). A Stripe-style query DSL stays deferred. |
| **Bulk** | **LOCKED.** No generic `/batch`. Async `POST /imports` for migration; resource-specific bulk endpoints only when demand is real. |
| **Cross-project aggregation** | **LOCKED.** Drop at MVP. Aggregated endpoints are console-internal only until there's a clear customer-facing need. |

---

## Draft API specs

Draft request/response sketches for this design PR:

- [`../platform/api/claim-api.yaml`](../platform/api/claim-api.yaml) — projects, claim, team domain-match.
- [`../platform/api/config-api.yaml`](../platform/api/config-api.yaml) — `npx zitadel push` upload, capability manifest, drift.

The former flow-engine and session sketches (`flow-api.yaml`, `session-api.yaml`)
were deleted once the shipped spec under `api/openapi/endpoints/{flow,sessions}/`
took over as the contract of record.

auth_attempts, api_keys (flat), imports, capabilities: **TODO — not yet specified.**

events: partially specified via [ADR 049](../../adrs/049-events-api-retention-export.md);
OpenAPI sketch pending.

Implementation OpenAPI source remains under `api/openapi/**`; generated Go code
continues to come from that source, not from these design sketches.

> **OPEN:** OpenAPI server variable. `{region}` matches claim-api.yaml but reads awkwardly for single-node self-hosted. `{host}` is a candidate.

## See also

- [`../glossary.md`](../glossary.md)
- [`url-architecture.md`](url-architecture.md) — flat vs nested rule
- [ADR 077](../../adrs/077-api-path-prefix.md) — the `/api/v1/` prefix
- [`authn-and-auth-flows.md`](authn-and-auth-flows.md) — auth_attempts detail
- [`credentials.md`](credentials.md) — api_keys, `sk_*` tokens
- [`system-permission-catalog.md`](system-permission-catalog.md) — required permission names
