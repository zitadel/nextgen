# Zitadel Design Glossary

> Canonical vocabulary for the next-generation design docs. All sub-areas (`api/`, `platform/`, `flowengine/`) reference this file rather than redefining terms. When in doubt, come back here.

## Conventions

- **LOCKED** — decided; proceeding unless someone finds a real problem.
- **RECOMMENDED** — leaning toward this, open to debate.
- **OPEN** — unresolved, needs input.
- **Prose note** — words that still appear informally in narrative (marketing, audience framing) and are not the canonical API term.

---

## 1. Layer hierarchy

Three layers. Long-form in [`api/hierarchy.md`](api/hierarchy.md).

| Term | Meaning |
|---|---|
| **Project** | A tenant. Owns branding, connections, origins (§4), a custom domain for hosted login (§6), feature flags, teams, users, apps, flows, sessions. One project is reserved as the **platform project** — Zitadel's own project, where the accounts that pay Zitadel live. **LOCKED rename** from today's "instance". |
| **Team** | A tenant-grouping inside any project. Two canonical shapes: (a) a team inside the **platform project** represents a paying customer / developer account; (b) a team inside a **customer project** represents a B2B end-customer tenant, or another group the product has, which its **team type** names (§4). Same resource, different project context. |
| **User** | An identity inside any project. A user inside the platform project is what used to be called a "platform_user" (a developer/admin). A user inside a customer project is an end-user. Team participation attaches users to teams; lifecycle ownership is explicit policy. |

A client never names the platform project by its id: the platform's operations live under `/api/v1/platform/…` and have operation ids of their own (`queryPlatformUsers` beside `queryUsers`, `getMyPlatformUser` beside `getMyUser`), the CLI reaches them with `zitadel platform …`, and `/api/v1/projects/<platform id>/…` answers 404 ([ADR 101](../adrs/101-project-in-the-path-and-the-platform-tree.md)). Responses still carry the id where a resource names its project. In the console the platform is the **root**: its screens are `/users`, `/teams` and the rest with no `?project=`, for someone who may act on it.

---

## 2. Lifecycle ownership

Every user has exactly one lifecycle owner inside its project. Long-form in [ADR 024](../adrs/024-user-team-lifecycle-ownership.md).

| Term | Meaning |
|---|---|
| **lifecycle_owner** | The configured local authority for a user's identity lifecycle: `self` or `team`. Separate from membership roles, authorization, and external provisioning source. |
| **self-owned user** | A user that owns its own lifecycle inside the project. Default for self-serve signup and user-created teams. The product may auto-create a personal team/workspace for UX, but team deletion does not delete this user. |
| **personal team** | The team sign-in makes for a person in the platform project the first time they sign in, recorded on the team (`personal_owner_user_id`); the owner's team list marks it `personal`. Their created and claimed projects go to it. Roles do not decide it: a team someone else adds them to, even as admin, is never their personal team. They stay its member and admin unless a platform admin changes that. For now it holds its owner alone: only a platform admin adds anyone else to it. Not the team that owns a user's lifecycle (**team-owned user**). |
| **team-owned user** | A managed user whose lifecycle belongs to a specific team by policy, common for enterprise invite, JIT, or SCIM-style provisioning. Team deletion or lifecycle-owner membership removal may deactivate the user according to policy. |
| **external provisioning source** | An upstream IdP or directory that is authoritative for attributes or provisioning events. It is source metadata, not a third lifecycle owner; the local user is still self-owned or team-owned. |

---

## 3. Credentials

One bearer-token model everywhere. Long-form in [`api/credentials.md`](api/credentials.md).

| Term | Meaning |
|---|---|
| **user token** | A user's interactive token. Scope resolved per-request against the membership table. |
| **`project_secret`** (`sk_proj_…`) | A credential that acts as its project's admin ([ADR 099](../adrs/099-roles-at-every-level.md) §4; formerly "the operator credential"): deploys, origins, variables, claim. Read from `.zitadel/secret` or `ZITADEL_PROJECT_SECRET`, never shipped in a browser bundle. Variants: `pre_claim: true` (anonymous, issued at `POST /projects`) and claimed (bound to a team at claim time). |
| **`publishable_key`** | The public-plane bearer a browser bundle ships with ([ADR 036](../adrs/036-api-credential-planes.md)): identifies the project, safe to publish, `ZITADEL_PUBLISHABLE_KEY`. Specified, not implemented. **RECOMMENDED** as the only public credential. |
| **`preview_secret`** | Today a read-only `sk_proj_…` minted beside the project secret and consumed by nothing. **OPEN:** either dropped, with previews deploying to a sandbox project under its own `project_secret`, or re-scoped to preview deploys only. It is never the publishable key. |
| **`sk_team_…`** | Team-scoped service token with a **narrow permission allowlist**. Cannot escalate to project administration. Same prefix regardless of whether the team lives in the platform project or a customer project. |
| **challenge nonce** | Server-minted, origin-bound, single-use nonce from `POST /bootstrap/challenge`. The `Origin` header is the real boundary. Whether it stays beside the publishable key is **OPEN**. |
| **handoff_token** | Single-use, TTL ≤ 60s, audience-bound token minted at the end of an auth_attempt, exchanged by the customer's backend for a real session. Idempotency-safe for retries. |
| **api_key** | Globally-addressable resource holding an `sk_*` secret. Secret returned exactly once. Rotate / revoke via verbs on the resource. |

A `_key` is public and a `_secret` never leaves a server; each credential is named like its `ZITADEL_*` environment variable (`ZITADEL_PUBLISHABLE_KEY`, `ZITADEL_PROJECT_SECRET`).

---

## 4. Resources

Core nouns used across the API. Full endpoint map in [`api/resource-map.md`](api/resource-map.md). The release, deployment, target, origin, preview and mode rows follow the releases-without-environments spike ([#1427](https://github.com/zitadel/nextgen/pull/1427)) and stay **RECOMMENDED** until its ADR amendments land.

| Term | Meaning |
|---|---|
| **project** | See §1. Top-level tenant. |
| **team** | See §1. Tenant-grouping inside a project. |
| **team type** | A kind of team a product has, such as `customer`, `workspace` or `department`, with fields of its own. A team **schema** describes it, and the team's `type` names it. A product's own word for a group, such as *workspace*, becomes a team type, never a resource. It gives no access, owns no users and turns on no policy. **LOCKED**, not built: every team has the same fields today ([#1170](https://github.com/zitadel/nextgen/issues/1170)). |
| **application** | Anything that uses Zitadel, agents included: the software, which holds its clients, SAML and SCIM configs and the APIs it serves; lives in a project. It is the whole product: its website, its CLI or its agent is a **client** of it, its REST API or its MCP server an **API**. Replaces *app*. See the [identity model](api/identity-model.md#applications). |
| **client** | The part of an application that asks for tokens: a website, a CLI, a job, an agent. It has its credentials and at most one OAuth config. A confidential client can be a principal, acting as itself or for a user, and the same client may sign people in too. |
| **API** | The part of an application that checks tokens: a REST API or an MCP server. An identifier, which is the `aud` of its tokens, and scopes; [ADR 082 §5](../adrs/082-oauth-and-oidc-server.md#5-protected-apis-and-scopes) calls it a *protected API*. **RECOMMENDED**: an application may hold an API and no client ([amendment](../adrs/082-oauth-and-oidc-server.md#amendment-2026-12-30-an-application-may-hold-only-apis)). |
| **app_group** | A bundle of related apps that share a role/grant container. **LOCKED rename** from today's "project" (the authz container — not the tenant). |
| **connection** | External identity provider the project federates **to**, revisioned. The API, CLI and events call it a connection; `idp` survives in `idp_hint`, the `/idp/{slug}/callback` path and the `idp` kind of a release pointer. Zitadel is the OIDC client of the provider, so the provider is upstream (see **upstream / downstream**). Its `protocol` (`oidc`, with the `oidc` block) is how users sign in with it. A connection may also carry an `id_jag` block for **Cross App Access**; without a `protocol` it has only that block and signs nobody in. |
| **team connection** | A **connection** that belongs to exactly one **team**. It is written through the API and is in no **release**. A connection without a team is a **project connection** and serves the whole **project**. Avoid: "Enterprise SSO connection", "organization IdP". |
| **team context** | The **team** an app names when it starts a sign-in. Avoid: "workspace", which is the app's own word for what it maps to a team. |
| **Enterprise SSO** | The feature name for sign-in through **team connections**. A product term only: no resource or field carries it. |
| **Cross App Access** | Industry name (Okta, Auth0, WorkOS: XAA) for what the IETF draft calls the Identity Assertion JWT Authorization Grant and MCP calls Enterprise-Managed Authorization. An issuer the project trusts, such as a company's Okta or a Claude organization, signs an identity assertion (**ID-JAG**) for a user, and a client trades it for a token with the JWT bearer grant (RFC 7523), each under its own **delegation**. Zitadel is the draft's resource authorization server, the issuer is its IdP authorization server. Configured as the `id_jag` block of a **connection**; use "Cross App Access" in UI and docs, `id_jag` in the API. |
| **upstream / downstream** | Which side of a protocol Zitadel is on. In short: **applications** are what trust Zitadel, **connections** are what Zitadel trusts. In copy say "application" and "connection" (in full "identity provider connection"), not "app", "client" or "provider" alone. **Upstream** is what Zitadel trusts, configured as a **connection**: with `oidc` Zitadel is the OIDC client (relying party) of the provider, with `id_jag` it is the resource authorization server that accepts the provider's ID-JAGs. **Downstream** is what trusts Zitadel, configured as an **application** and its **client**: Zitadel is the OAuth/OIDC server (OpenID Provider, [ADR 082](../adrs/082-oauth-and-oidc-server.md)). Issuing ID-JAGs for other applications, Zitadel as the IdP authorization server, would be downstream too, and is not built. Never call a connection a client, or an application's client a provider. |
| **destination** | Where a project sends its events, with a `type` such as `webhook` or `otlp`. No sign-in and no API call waits for it, and what it missed is sent again for as long as Zitadel keeps the event. **LOCKED**, not built: the permissions `destination.*` are reserved ([ADR 049](../adrs/049-events-api-retention-export.md#amendment-2026-12-30-a-projects-own-export-is-a-destination)). |
| **hook** | A call to the customer's backend that Zitadel waits for, because the answer changes what happens next. Always named by its moment: the **claims hook** runs while a token for an API is made, and when it fails, the token request fails, unless the API's entry calls its claims optional ([ADR 082 §6](../adrs/082-oauth-and-oidc-server.md#6-claims)). The claims hook is a field of its API and not a resource, so a slow backend holds up one API and not every sign-in. Not a webhook, which is a type of **destination**. **LOCKED**, not built. |
| **sink** | The event export of a whole deployment, to `stdout` or to a webhook, which its operator sets in the server's configuration (`events.export.sinks`). A project's own is a **destination**. |
| **user** | See §1. Identity inside a project. |
| **user type** | A kind of user, such as `employee` or `shopper`, with fields and ways to sign in of its own. A user **schema** describes it. **LOCKED**, not built: the user's `type` will name it, in place of the names the API has for it today (§9). |
| **schema** | The document that describes a user type or a team type. Always say which: user schema, team schema ([D8](decisions.md)). A change is a new revision. Inside the document the type's name is `objectType`, since `type` is a keyword of JSON Schema. |
| **session** | Durable post-auth container, carries verified factors and every currently satisfied `assurance_levels[]` value. Produced by a completed auth_attempt. Detail in [`flowengine/session-api.md`](flowengine/session-api.md). |
| **role** | `admin`, `editor` or `viewer`, the same three on the platform, on a team and on a project ([ADR 099](../adrs/099-roles-at-every-level.md)); given to a user (on a project also to a team's members). A role on something holds on what belongs to it. **admin**: everything on the object, including who holds its roles; **editor**: changes the object and what belongs to it, gives no roles; **viewer**: reads it. Inside an app_group, a customer's own named permission bundle. |
| **role assignment** | One given role: who, which role, on what, by whom, until when. `/role_assignments` in the API, `role_assignment.created` / `.deleted` events. Replaces *grant* for a role (§9). Long-form in [ADR 032](../adrs/032-permission-catalogs.md). |
| **platform admin** | A user of the platform project holding `admin` on the platform, and so on every team and project of the deployment. Configuration names some (`platform.root_user_id`, until ADR 098 step 3 also `platform.operators`); a platform admin makes more with `/platform/admins`. The platform project has no roles of its own: its admins are the platform admins. **platform editor / viewer**: that role on every team and project. Replaces *operator* (§9). |
| **root account** | The deployment's last-resort platform admin, named in `platform.root_user_id` and managed only by configuration ([ADR 098](../adrs/098-root-account-and-platform-admins.md) §2). Not a role. |
| **team admin / editor / viewer** | That role on one of the platform's teams, and so on every project the team holds. The creator of a team, and a personal team's owner, is its admin; the last active admin of a team that holds a project cannot leave or lose `admin`. A customer project's teams are its tenants and hold none of these. |
| **member** | A user who belongs to a team. Not a role: membership gives no access by itself ([ADR 099](../adrs/099-roles-at-every-level.md) §2); access comes from the roles given to the user or to the team's members. Replaces *contributor*. |
| **team_membership** | The team roster: who belongs to a team, with provisioning metadata and member status. It is neither lifecycle ownership nor a role. |
| **members** (of a project) | The read-only list of who holds a role on a project, and how (`GET /projects/{id}/members`). |
| **the project's team** | The team a project belongs to, set at claim. Its admins are the project's admins. Replaces *owning team* / *owner*. |
| **grant** | OAuth only: an authorization code grant, an ID-JAG grant, a consent. Not a role (§9). |
| **auth_attempt** | Ephemeral state machine driving a single authentication or credential-enrollment ceremony (ADR 056). Exposes *auth primitives* (challenges, verify, handoff). OIDC context is owned by the OIDC adapter (`auth_requests`), not by auth_attempt. Long-form in [`api/authn-and-auth-flows.md`](api/authn-and-auth-flows.md). |
| **handoff_token** | Short-lived, audience-bound token produced by `POST /auth_attempts/{id}/handoff`, consumed by `POST /sessions/exchange`. |
| **challenge** | A single challenge (password prompt, OTP, passkey assertion, passkey registration, OIDC redirect) issued inside an auth_attempt. |
| **bootstrap** | The `/bootstrap/*` endpoint family. Two distinct concepts share the prefix: *project bootstrap* (`POST /projects` for anonymous project creation — see [`platform/claim-flow.md`](platform/claim-flow.md)) and *challenge bootstrap* (`POST /bootstrap/challenge` for origin-bound browser nonces — see [`api/authn-and-auth-flows.md`](api/authn-and-auth-flows.md)). |
| **claim** | The transaction that attaches a team (in the platform project) and an accountable human to a customer project. Free. **RECOMMENDED:** it also switches the project's **mode** to `production`, re-checking every origin; there is no separate promote verb. See [`platform/claim-flow.md`](platform/claim-flow.md). |
| **release** | An immutable bundle of configuration revisions ([ADR 035](../adrs/035-configuration-environments.md)): `rel_…` in storage, its content digest (`sha256:…`) on the wire. Building one is not deploying it. |
| **deployment** | The operation that makes one release live on one or more targets: `dep_…`, immutable, append-only, one row per origin under it. A listed primary origin serves the project's newest primary deployment while that deployment names it, a caller with no `Origin` is served the same one, a preview URL serves its own newest deployment, and a rollback is another deployment. Replaces the environment's current-deployment pointer and the spike's separate `dpl_` deploy id. |
| **target** | What a deployment points at: `primary`, every primary origin of the project, or a list of preview URLs. The word has no other meaning; the CLI's server-and-project lookup is *environment resolution* (§6). |
| **origin** | One entry of a project's origin allowlist, `{pattern, kind}` with kind `primary` or `preview`. A `primary` pattern admits requests from the URLs it matches; a `preview` pattern only bounds which URLs a preview deploy may register. Project state, not `zitadel.json` content: `POST /projects/{id}/origins`, `zitadel origin add`. Not "domain": an origin carries scheme and port and is matched against the `Origin` header, and a **custom domain** (§6) is where Zitadel serves hosted login, not where the app runs. **RECOMMENDED rename** from `preview_origins` / "allowlist". |
| **preview** | A live preview URL with an expiry, registered by `zitadel preview`, admitting requests from that exact URL while it lives. `GET /previews`, `zitadel preview list`, `zitadel preview rm`. |
| **mode** | `sandbox` or `production`, on the project. `sandbox` allows loopback origins and an empty allowlist; `production` requires at least one origin and refuses loopback and wildcard primaries. **RECOMMENDED rename** from `class`. |

---

## 5. Authorization (FGA)

How a permission check is framed and resolved. Long-form in [ADR 032](../adrs/032-permission-catalogs.md)
(shared catalog/storage/resolver core), [ADR 033](../adrs/033-internal-permission-management.md)
(internal/system-catalog specifics), and [ADR 034](../adrs/034-external-permission-management.md)
(external/app-group-catalog specifics).

| Term | Meaning |
|---|---|
| **principal** | Whatever presents a credential to be checked in a permission decision: a user token, a client (an agent acts through its application's client), a service token (`sk_proj_…`, `sk_team_…`), or an origin-bound browser nonce. |
| **scope** | The resolved project/team/resource boundary a permission check runs against, produced by `resource_scope_index` before authorization runs. |
| **`resource_scope_index`** | A global lookup table mapping a globally-addressable resource id to its project/team scope, consulted by middleware before authorization runs. See [`api/url-architecture.md`](api/url-architecture.md). |
| **delegation** | Authority to act for a user: the user's consent to a client, a token exchange, or a platform admin's act-as that the user did not grant. It has one `delegation_id` that the consent, the tokens and every event share, and no token hides who acts. Distinct from silently inheriting everything the user could do; there is no impersonation. See [ADR 082 §7](../adrs/082-oauth-and-oidc-server.md#7-tokens) for the rule, and [ADR 033 §3](../adrs/033-internal-permission-management.md#3-delegation) for what the management API does with a delegated call. |

---

## 6. Config terms

From the configuration surface, flow engine, and branding. Long-form in [`platform/configuration-surface.md`](platform/configuration-surface.md), [`flowengine/flow-engine-guide.md`](flowengine/flow-engine-guide.md), and [`branding/README.md`](branding/README.md).

| Term | Meaning |
|---|---|
| **issuer** | Customer-owned origin where the auth UI and OIDC endpoints run: a `primary` **origin** (§4) of the project. Serves as token `iss` claim and magic-link hostname context. |
| **declared issuer** | **Retired.** Origins are project state (`zitadel origin add`), not `zitadel.json` content, because one repository ships to several projects. |
| **renderer** | Client-side surface turning Flow v1 nodes into HTML. One of `default`, `template`, `ejected`. |
| **flow** | The UI-orchestration state machine — decides *which step renders when*. Does **not** hold auth primitives (those live in auth_attempts). Detail in [`flowengine/flow-engine.md`](flowengine/flow-engine.md). |
| **flow definition** | The declarative spec in `.zitadel/` that configures a flow; it ships inside a release. |
| **audience** | The resolution hierarchy for flow definitions: `app > team > schema > project default`. |
| **environment** | A client-side label binding a working directory to one `(server, project)` pair through `.env.<name>.local`. It selects which `.env` files the CLI reads and never reaches the server: there is no environment resource, id or endpoint. CLI noun `env`. **RECOMMENDED** (supersedes ADR 035's runtime slots; [#1427](https://github.com/zitadel/nextgen/pull/1427)). |
| **drift** | Divergence between the repo's `zitadel.json` and server-side state. Resolves silently in favor of repo. |
| **branding** | The per-project login-appearance resource: layout, asset URLs, and the Liquid template, published as immutable revisions via the Branding API / `zitadel deploy`. Flow responses resolve the revision the request's release pins. Decisions in [ADR 040](../adrs/040-tenant-login-templates-editable-config.md). Carries widget appearance, widget structure, and project translations — not page chrome. Placement of each kind of change: [`branding/customization-strategy.md`](branding/customization-strategy.md), [ADR 057](../adrs/057-login-customization-categories.md). |
| **translations** | Project-scoped locale × key copy overlays for login strings ([ADR 045](../adrs/045-copy-overlays-as-branding-revisions.md)). A different setting from branding appearance ([#1038](https://github.com/zitadel/nextgen/issues/1038)). Page-local override is `lang` / `locales` on the element ([ADR 018](../adrs/018-widget-owned-locale-resolution.md)). Placement: [`branding/customization-strategy.md`](branding/customization-strategy.md), [ADR 057](../adrs/057-login-customization-categories.md). |
| **widget template** | Advanced widget structure: the LiquidJS artifact the login component renders per step (`branding.liquid_template` / `login.liquid`). Strict scope — `<zl-*>` against the step payload, no page chrome. Not setup, not the first visual iteration. Security rules in [`flowengine/template-security.md`](flowengine/template-security.md). Distinct from the `renderer` enum value and from a proposed **page template**. |
| **template** (branding) | Prefer **widget template** when both Liquid artifacts are in play. Bare "template" still means `login.liquid` in older docs (ADR 040, [`branding/templates.md`](branding/templates.md)). |
| **design** | A named Liquid starting point for the widget template that `zitadel branding eject --design` scaffolds: `centered` (the default card) or `minimal` (no card chrome). The former `split`, `split-right` and `hero` were page chrome and were retired in [#1039](https://github.com/zitadel/nextgen/issues/1039) ([ADR 057](../adrs/057-login-customization-categories.md)); revisions already published from them keep rendering. |
| **layout** | The `branding.layout` wire enum (`centered \| split`). It is validated and handed to the template; the bundled default template does not read it. Deliberately small — richer looks ship as designs (templates), not new enum values. |
| **page chrome** | Everything outside `<zitadel-login>`: split page, modal host, left-pane marketing. Application code the customer writes. [ADR 057](../adrs/057-login-customization-categories.md). |
| **embedded login** | `<zitadel-login>` rendered by the customer's application. The customer owns the document. Orthogonal to whether the Zitadel *server* is cloud or customer-operated. |
| **Zitadel-served login** | Dropped: Zitadel presents no login page, and the customer's application presents every login ([ADR 057](../adrs/057-login-customization-categories.md), amended 2026-10-24). Alias: **hosted login**. |
| **custom domain** | The customer-chosen hostname (CNAME + ACME certificate) on which Zitadel serves the hosted login and OIDC endpoints: integration level 3 in [`platform/overview.md`](platform/overview.md), deferred past the MVP. Not an **origin** (§4): an origin is where the customer's app runs and is allowlisted; a custom domain is where Zitadel itself answers. |
| **fully custom frontend** | Customer-owned authentication UI on Zitadel's supported APIs. A presentation model, not an embed escape hatch. |

---

## 7. URL shape

**LOCKED: the resource API lives under `/api/v1/`** (`POST /api/v1/users`, `GET /api/v1/teams/{id}`); the console, IdP callbacks, health probes and protocol endpoints stay at the root ([ADR 077](../adrs/077-api-path-prefix.md)). It replaces the lock on no version segment, which assumed an API host of its own. Until 1.0.0 the root answers the API's paths too, deprecated. Header-selected versioning (`Zitadel-Version`, pinned per API key and per webhook endpoint) stays target design for opt-in changes within a major; until GA, breaking changes ride the release train. See [`api/conventions.md`](api/conventions.md#direction-not-shipped).

---

## 8. Orthogonal axes

Four independent axes the system moves on.

| Axis | Values |
|---|---|
| **Lifecycle** | pre-claim → claimed |
| **Tier** | Free, Pro, Enterprise (team-scoped billing inside the platform project) |
| **Mode** | sandbox, production (on the project; "environment" is a client-side label, §6) |
| **Integration level** | 1 (SSR + in-app), 2 (SPA), 3 (Hosted), 4 (White-label) |

---

## 9. Renames (LOCKED)

| Was | Now | Notes |
|---|---|---|
| instance | **project** | The tenant. |
| project *(today's authz container)* | **app_group** | Renamed to avoid colliding with the new `project` = tenant. |
| developer *(as API role)* | **user** | API resource term. A developer is a user inside the platform project. "Developer" still allowed in audience prose. |
| platform_user *(earlier proposal)* | **user** | Dropped as a distinct resource. The project context does the work. |
| organization / `org_…` | **team** / `team_…` | Consolidated into a single tenant-grouping concept. Applies to resources, IDs, fields, and credentials. |
| org_membership | **team_membership** | Dedicated team roster/status shape if team participation is stored outside FGA tuples. |
| operator, platform operator (`platform.operator`) | **platform admin** (`platform.admin`) | [ADR 099](../adrs/099-roles-at-every-level.md). Refusal reason `operators_only` → `platform_admins_only`; event `authorization.path` `platform_operator` → `platform_admin`. The config key `platform.operators` keeps its name until ADR 098 step 3 removes it. |
| grant *(a role)*, `/grants`, `relation` | **role assignment**, `/role_assignments`, `role` | ADR 099 §6 step 4. Events `authz.granted` / `authz.revoked` → `role_assignment.created` / `.deleted`; scopes `grant.*` → `role_assignment.*`. *Grant* stays OAuth's word. |
| owner, owning team, team owner, project owner | **the project's team**, **team admin** | ADR 099 §4. *Owner* returns as its own relation once ownership needs rights an admin lacks. The lifecycle owner (§2) keeps its name. |
| contributor | **member** | A member holds no access by itself. |
| operator credential | **project secret** | A credential that acts as its project's admin. |
| `sk_org_…` | **`sk_team_…`** | One team-scoped service token prefix. |
| `zp_…` | **`sk_proj_…`** | Pre-claim anonymous secret is `sk_proj_` with `pre_claim: true`. |
| `zpp_…` | **`sk_proj_…`** (origin-scoped) | Origin-scoped variant for preview deploys. Status now **OPEN**: see `preview_secret` in §3. |
| app *(v4: a website, an API)* | **client** or **API** | What signs people in is a client, what only checks tokens is an API. Both belong to an **application**. |
| machine user, service user *(v4)* | **client** | A client that acts as itself holds the rights, so no user stands in for software ([identity model](api/identity-model.md#applications)). |
| no path version segment *(header only)* | **`/api/v1/` prefix** | Shipped by [ADR 077](../adrs/077-api-path-prefix.md); the root paths answer, deprecated, until 1.0.0 (§7). |

### Types and destinations (LOCKED, 2026-12)

From [D93 and D94](decisions.md). So far only the reserved permissions have changed.

| Was | Now | Notes |
|---|---|---|
| webhook *(as a resource)*, `/projects/{id}/webhooks`, a project's own event sink | **destination** | `webhook` is its first `type`. The reserved `webhook.*` permissions are `destination.*`. |
| `object_type`, `schema_object_type`, `user_schema`, and `schema` in `createSignUp`, for a user's kind | **`type`** | The name of the user type. `schema` is left for one exact revision, as in `createUser`. The `object_type` of a role assignment is another thing and stays. |
| tenant *(for a team, in the console: D49, D50, D52)* | **team** | Never carried out: the console and the API say "team". |

### "Instance" disambiguation

Five distinct uses of "instance" existed in the branch. Each resolves to a different new term:

| Old usage | Example | New term |
|---|---|---|
| The tenant / deployment | "a Zitadel instance hosting two projects" | **project** |
| Flow audience hierarchy default | `app > org > schema > instance default` | **project default** (and `org` becomes `team`) |
| User-schema uniqueness scope | `x-unique: "instance"` | `x-unique: "project"` |
| The Zitadel server / cluster (runtime sense) | "this Zitadel instance has not yet rolled out v2.1" | **Zitadel server** |
| OpenAPI subdomain template | `{instance}.zitadel.cloud` | `{region}.zitadel.cloud` |

*Zitadel deployment* was the runtime term until `deployment` became a resource (§4); the runtime sense is now *Zitadel server*.

### Releases without environments (RECOMMENDED, 2026-10)

From the spike in [#1427](https://github.com/zitadel/nextgen/pull/1427) and its review. RECOMMENDED until the amendments to ADR 035, 036 and 062 land.

| Was | Now | Notes |
|---|---|---|
| `environments` (server resource, `env_…`) | **dropped** | "environment" is a client-side label (§6); CLI noun `env`. |
| `preview_origins`, "allowlist" | **`origins`** / `origin` | `{pattern, kind}` entries on the project (§4). |
| live preview origin rows | **`previews`** / `preview` | `GET /previews`; frees "origin" to mean only the URL. |
| `class` | **`mode`** | `sandbox` or `production`. |
| `projects promote` / `demote` | **`claim`** switches mode | "promote" is Vercel's word for preview → production. |
| `dpl_…` deploy id beside `dep_…` rows | **`deployment`** (`dep_…`) is the operation | One row per origin under it; no second prefix. |
| `preview_secret` as the publishable key | **`publishable_key`** | §3. `preview_secret` stays a server-side secret or is dropped (OPEN). |
| `POST /configuration-releases` | **`POST /releases/build`** | Both release mechanisms stay; the path joins `/releases`, snake_case like `/deployments/rollback`. |
| `variables`, `vars` | **`variable`** | Singular, per the CLI grammar (§11). |

---

## 10. Prose exceptions

- **developer** — allowed in audience/marketing prose ("developer-first audience"). Not the API resource term.
- **organization** (plain English) — avoid. Use "team" even in prose. The docs and the tool descriptions say once that a team is what other products call an organization or a tenant, because people search for those words.
- **service account** — allowed in the docs and the console, for an application whose client acts as itself, such as a nightly job or a bot. Not a resource, a field or an ID.
- **integration** — avoid for one thing, because a Google login, a website and a webhook are all integrations: say connection, client, destination or hook. Allowed for a page that lists several of them, and for software that a customer connects to a product's API, which is an application the customer's team owns.
- **platform_user** — never in prose. Say "a user in the platform project" or "a developer".

---

## 11. CLI grammar

**RECOMMENDED** — amends [ADR 064 §2](../adrs/064-cli-resource-commands.md) (plural) and settles its §3 (`env`).

- `zitadel <noun> <verb> [id] [flags]`, noun **singular**, like `gh pr create`: `user`, `team`, `session`, `role-assignment`, `connection`, `project`, `schema`, `policy`, `flow-definition`, `event`, `release`, `deployment`, `origin`, `preview`, `variable`, `env`; `branding`, a mass noun, has no other form. Four of the five standard verbs take one object; only `list` reads better plural, and `gh pr list` shows nobody minds. Singular also lets a loop verb and its resource share a word (`preview` / `preview rm`, `deploy` / `deployment list`), and `env` needs no exception.
- **Two top-level verbs**, because a pipeline runs them: `deploy` and `preview`, the release loop. A rollback is deliberate, not a pipeline step, so it sits under its resource: `deployment rollback`. The shipped top-level commands (`setup`, `claim`, `pull`, `doctor`, `login`, `logout`, `start`, `stop`, `status`, `logs`, `eject`, `reset`, `console`, `upgrade`) stay.
- **Verbs:** `list`, `get`, `create`, `update`, `delete` on every resource; `add` / `rm` for membership in a list (`origin add`, `env add`, `preview rm`); `set` for key/value (`variable set`); a state verb where `delete` would lie (`session revoke`, `team deactivate`, `release revoke`).
- The singular is the one documented form. The plural of every noun stays accepted and is never shown: `zitadel users list` runs `zitadel user list`, and help, completion, the reference and every output name the singular. Only a `<noun> <verb>` command answers to its plural; a plural alone runs nothing, so `previews` never deploys a preview.

---

## 12. Naming rules

From [D93](decisions.md). Read them before adding a resource, a field or a screen.

1. **One thing has one word** in the API, the CLI, the console, the docs and the events. A rename reaches all of them, as *idp* to *connection* did (§4).
2. **A thing that comes in kinds says which in `type`:** a team's `customer`, a destination's `webhook`. A more exact word stays where there is one, such as a connection's `protocol`.
3. **A product's own word becomes a type,** never a resource, a path or a menu item of ours. "Workspace" is a team type.
4. **In a permission check `type` says what an object is,** as in AuthZEN. A team stays a `team` there, and its team type is a property beside it.
5. **Buttons and page titles name what somebody has:** website, CLI, MCP server. *Client* is a word for the API and the settings page.
6. **Verbs come in pairs:** create and delete a resource, add and remove an entry of a list (`add` / `rm` in the CLI, §11), enable and disable a switch.

---

## 13. See also

- [`api/README.md`](api/README.md) — API design guide index
- [`platform/README.md`](platform/README.md) — platform lifecycle, claim, configuration
- [`flowengine/README.md`](flowengine/README.md) — flow engine + session API
