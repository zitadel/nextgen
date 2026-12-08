# Console ADR 0004: Deployment modes and control-project bootstrap

> **Status:** Proposed
> **Date:** 2026-07-23; revised 2026-08-13 after the cross-project
> authorization and first-operator bootstrap design
> **Implementation state:** `GET /console/runtime.json`, runtime discovery,
> the no-project hint, `platform.project_id`, first-created-project fallback,
> and the flag-gated row-only `platform.bootstrap_project` path exist. The
> pin, the first-created fallback, and row-only bootstrap are transitional
> behavior, not the target described here, and the pin retires with the
> fallback (§2). §3's three discovery states are implemented in the Console:
> an unreachable, erroring, or unreadable document renders a retryable
> connectivity error. Console builds that deliberately run without a document
> (`vite preview`, the api-mock dev loop) opt back into the standalone fallback
> with `VITE_CONSOLE_RUNTIME_FALLBACK`. The full platform-project
> provisioner, first-party Console session authorization, effective-permission
> exposure, and seed-input contract remain future work.
> **Amendment (2026-10-04):** two items above have moved, as the amendments in
> the body record. The api-mock serves its own runtime document (2026-09-30),
> so `vite preview` is the only run that opts into the fallback. First-party
> Console session authorization has landed (2026-09-25, #1300).
> **Scope:** `apps/console`, plus the server-owned bootstrap and authorization
> contracts on which it depends. See
> [`apps/console/AGENTS.md`](../../AGENTS.md).
> **Context:** Issues [#555](https://github.com/zitadel/nextgen/issues/555)
> (Console / Customer Portal epic) and
> [#527](https://github.com/zitadel/nextgen/issues/527) (platform-project
> bootstrap).
>
> **Amendment (2026-09-24):** the body below still describes
> `platform.bootstrap_project` as a row-only insert and a manual opt-in. Both
> have moved. The flag now provisions the reserved platform project properly:
> encryption and signing keys, the default user schema, and the default login
> flow. And the CLI turns it on by itself: `zitadel start` sets the flag and
> hands the server an initial operator, `admin@zitadel.localhost`, through
> `--user-file`, so a CLI-started server with the default bootstrap signs the
> Console into `proj_platform` without an operator touching configuration;
> `NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=false` or a non-platform project pin
> keeps the transitional fallback. What is still
> missing from §2 is the server-discovered seed contract for membership and
> owner assignment, not the initial user. This note records the drift; the
> body is unchanged.
>
> **Proposed amendment (2026-10-29) — [Console ADR 0006](0006-cloud-addon.md):**
> what only the hosted cloud needs is no longer in the artifact the server
> embeds. The cloud's console build compiles in an add-on, so §5's Billing
> example and the first consequence (one Console artifact for cloud and
> self-host) hold only for the surfaces both builds share. Those still render
> from effective permissions.
>
> **Amendment (2026-11-11) — [D42](../../../../docs/design/decisions.md):**
> the reserved platform project is the Console's root level, not a project to
> select. The runtime document names it (§3), and its surfaces render at the
> root from effective permissions on it (§5). It holds who may use the
> platform, and writing its configuration asks for its admin role (§1).
>
> **Proposed amendment (2026-12-08) — [ADR 097](../../../../docs/adrs/097-built-in-console-sign-in.md):**
> the platform project's sign-in is built into the server. Nobody writes its
> configuration through the API, operators included (§1); what a deployment
> may change is server configuration, and `nextgen recover` is the way back
> in. The project holds only platform accounts: an application's users go in
> a project of their own.

## Context

One Console build must serve two product postures:

- **Standalone** is the default self-hosted posture. It should be useful with
  one customer project and one operator team, without forbidding an operator
  from creating more projects later.
- **Platform** hosts many customer projects. Platform-project users can receive
  direct or team-derived access to selected customer projects. A platform
  role alone never means access to every project.

Both postures need a stable place to authenticate Console operators before a
customer project exists. Reusing an arbitrary customer application project as
the Console login project mixes two identities that have different lifecycles:
platform operators and the end-users managed by the customer project.

The current first-created-project fallback avoided an empty bootstrap project,
but it also made whichever project happened to be created first the Console's
identity boundary. The current `platform.bootstrap_project` path only inserts
the reserved row; it does not provision keys, login flows, user schemas, an
initial operator, teams, or authorization assignments. Neither behavior is a
complete bootstrap contract.

The following repository-wide decisions constrain this ADR:

- root [ADR 053](../../../../docs/adrs/053-cross-project-principals.md) keeps
  the authenticated user's home project distinct from the protected customer
  project and authorizes every target explicitly;
- root [ADR 054](../../../../docs/adrs/054-customer-collaboration-grants.md)
  keeps team membership, team ownership, and project access as separate
  facts, and supports both direct-user and team-derived project grants;
- root [ADR 046](../../../../docs/adrs/046-claim-lifecycle-v2.md) uses the
  platform project for registration and claim in hosted deployments;
- root [ADR 036](../../../../docs/adrs/036-api-credential-planes.md), as
  amended by ADR 053, permits operator-plane calls authenticated by a
  confidential automation credential or a first-party human session; and
- root [ADR 048](../../../../docs/adrs/048-wide-events-internal-audit-primitive.md)
  records the human actor and the assignment path that authorized a mutation.

## Decision

### 1. Every bootstrapped deployment has one reserved platform project

The reserved platform project is the Console operator identity boundary in
both standalone and platform modes. The Console always signs into that
project. Customer projects remain ordinary protected resources selected after
sign-in.

The reserved project is a **control project**, not a super-project:

- a role in it does not imply access to any customer project;
- access to a customer project comes only from that project's owning-team,
  direct-user, team, or confidential-project assignment under ADRs 053 and
  054; and
- it is never the project a customer's application signs its users into.

> **Amendment (2026-11-11, D42):** the last point is for the people who own
> the platform to keep, and the server holds them to it. The reserved project
> manages who may use the platform. It is a project like any other in what
> it has (users, teams, grants, and the configuration that signs them in),
> and the server deploys its defaults at every start
> (`internal/bootstrap/platform`).
>
> Writing its configuration asks for its admin role. On the reserved project
> the API asks `admin` of every configuration write that asks `editor` on
> another project: origins, releases, deployments and their rollback,
> previews, variables, schemas, flow definitions, policies, branding,
> identity provider connections and applications. A platform operator holds
> it (root ADR 075).
> Someone granted less is answered the resource's `permission_denied`. Reads,
> and every write that says who may use the platform, ask what they ask on
> any project.
>
> The reason is the principal home: every user of the reserved project can be
> granted any project (root ADR 053 §2), gets a team at sign-up (root ADR 046
> §4) and can claim. One admitted origin lets an application sign its end
> users in there and makes each of them such an account.
>
> "Reserved" is the row bootstrap provisions (§2). A project the deployment
> merely pins, and the first-created fallback, are ordinary projects and keep
> the relations every project asks.

Standalone remains the default product posture, not a different authorization
model. Its bootstrap may create one initial customer project and one owner
team, and the initial Console can optimize for that common path. The data model
and APIs do not enforce a one-project ceiling.

### 2. Bootstrap is explicit desired state

The server may start with no projects. In that state the embedded Console is
available but cannot offer sign-in; it shows a bootstrap instruction instead.
The first arbitrary `POST /projects` must not silently become the control
project.

Bootstrap consumes an explicit seed input and reconciles it idempotently. The
input transport is deliberately not fixed here:

- test and development infrastructure may provide the desired state through
  the testkit now;
- a later server-owned seed file may provide the same desired state for
  self-hosted deployments; and
- a future CLI command or Console wizard may collect the values and invoke the
  same server contract rather than inventing another provisioning path.

All transports must converge on the same persisted resources and invariants.
The minimum useful seed provisions, in one operation:

1. the reserved platform project through the normal full project provisioner,
   including its publishable key, default user schema, and login flow — but
   **no project secret**: nothing in the Console's path needs one, and
   platform-homed automation waits on the deferred credential in root
   [ADR 053 §9](../../../../docs/adrs/053-cross-project-principals.md). Test
   infrastructure gets predictable credentials from the testkit's boot
   contract, never from a seed default;
2. at least one initial platform user who can sign into the Console;
3. a default team plus that user's `team_memberships` row;
4. a separate `team.owner` authorization assignment for the initial owner;
   and
5. optionally, one initial customer project, its `project.owning_team`
   relation, and any explicit direct-user or team access assignments.

Membership in step 3 is roster state only. It neither creates project access
nor substitutes for the separate owner assignment in step 4. The bootstrap
transaction maintains the invariant that every team owner is an active team
participant.

The existing `platform.bootstrap_project` row-only behavior is insufficient
and must be replaced or routed through this provisioner. The same is true for
`--user-file` behavior that inserts a bare project row only to satisfy foreign
keys. Because the product is alpha, the checked-in seed behavior and test
fixtures may be corrected directly; no compatibility migration or backfill is
required for pre-release development databases.

Once provisioned, the reserved project is identified by a **persisted reserved
marker the server can query**, not by configuration. Bootstrap is the only
writer of that marker. This is what makes discovery predictable, and it is the
property the transitional fallback lacks.

**Cutover rule:** the implemented transitional fallback remains available until
a human-usable replacement—such as the server-owned seed file—ships with the
full provisioner and an end-to-end first-operator test. The testkit can prove
the target shape before that point, but test infrastructure alone must not
strand a self-hoster.

That fallback is two behaviors, and both retire together:

- `platform.project_id` / `NEXTGEN_PLATFORM_PROJECT_ID` pins an existing
  project as the Console sign-in target. The pinned project must already
  exist — a missing one is a startup configuration error, never a create.
- With no pin, the deployment's first-created project wins, ordered by
  `created_at` ascending so every replica resolves the same project, with
  one exclusion: the built-in platform row (`domain.PlatformProjectID`) is
  skipped by this guess. It is infrastructure that
  `platform.bootstrap_project` may have seeded before any customer project
  existed (and that survives disabling the flag), not the customer's product
  project; only the pin, or the bootstrap flag itself, selects it.

The pin exists only to override that guess. Once bootstrap always provisions a
marked platform project, there is no guess left to override, so the pin is
removed rather than carried forward — a second, configurable answer to
"which project is the platform project" would just reintroduce the ambiguity
the marker removes. `VITE_CONSOLE_PROJECT_ID` is unaffected; it is a
development-only client override (§3), not a deployment fact. *(It has since
been removed as well; see the amendment at the end of §3.)*

Deployments that already hold customer projects but no reserved platform
project get **no adoption path**. They are recreated, consistent with the alpha
reset that [ADR 054 §3](../../../../docs/adrs/054-customer-collaboration-grants.md)
already requires. Promoting an existing customer project to the reserved role
would make the Console identity boundary depend on operator guesswork again,
which is the failure this ADR exists to end.

Bootstrap inputs are server-side configuration. Secrets from them never enter
`runtime.json`, the Console bundle, or browser-readable storage.

### 3. Runtime discovery carries only the Console sign-in target

The embedded Console discovers public, pre-session facts from the existing
same-origin endpoint:

```http
GET /console/runtime.json

{
  "mode": "standalone" | "platform",
  "console_project_id": "proj_platform",
  "publishable_key": "pk_proj_..."
}
```

`console_project_id` and `publishable_key` identify the reserved platform
project. They are omitted while bootstrap has not completed. The response is
resolved per request and served with `no-store`, so completing bootstrap does
not require a server restart.

**Transitional caveat.** That paragraph describes the target. Until §2's
cutover completes, the id is the pinned or first-created project — an ordinary
customer project — and it is omitted because no project exists yet rather than
because bootstrap has not run. Code and contributor docs describing today's
behavior must say so; the field's meaning changes at cutover even though its
name and shape do not.

**Placement.** The endpoint is served by the mux next to the Console's static
mount, whether or not the binary embeds the Console: a Console served
elsewhere (the hosted cloud's console service, the dev server's proxy) reads
it from the server. It stays **deliberately outside the OpenAPI product
surface**. It is a first-party contract between the server and the Console, in
the same way the SPA mount itself is. Publishing it would make an internal deployment detail a
documented surface with compatibility obligations, and it is already understood
as an interim carrier: [`hierarchy.md`](../../../../docs/design/api/hierarchy.md)
makes server-side discovery of the platform `project_id` target design through a
planned `/capabilities` endpoint exposing `defaults.project_id`, and
[`conventions.md`](../../../../docs/design/api/conventions.md) names this
document as the closest shipped surface to it. The public contract, when it
exists, is `/capabilities` — not this file. Its absence from the spec is a
decision, not an oversight.

**An unreachable endpoint is an error, not a mode.** The Console must not treat
a failed or non-`2xx` fetch as a successful answer. Without this document there
is no sign-in project, so the Console has nothing useful to render regardless;
guessing a mode only turns a server outage into a false product state. In
particular, reporting "no project yet" for what is actually an unreachable API
sends an operator to run `zitadel setup` against a problem setup cannot fix.

Three states are therefore distinct: reachable and provisioned, reachable and
not yet provisioned (the setup hint), and unreachable or erroring (an explicit
connectivity error, retryable). This supersedes the earlier fall-back-to-
`standalone` rule, whose stated purpose — never degrading into an accidental
portal — is satisfied at least as well by rendering an error, since an error
state cannot render portal surfaces either. Development and preview builds that
run without a backend must opt in explicitly rather than rely on a silent
production fallback.

The publishable key is browser-safe public-plane material under ADR 036. The
document never contains a project secret, seed credential, license key,
customer-project list, or permission inventory. Customer projects are
authorized API data loaded after sign-in.

`mode` affects product copy and which deployment features the server offers;
it does not choose a different Console login project and does not grant access.
`VITE_CONSOLE_PROJECT_ID` remains a development-only override.

> **Amendment (2026-09-30, asked in #1300, removed in #1345):**
> `VITE_CONSOLE_PROJECT_ID` is removed. Development takes the sign-in project
> from `runtime.json` like production: the console's `dev:real` and the real e2e lane
> serve the document from their instance (the seeded project, or
> `proj_platform` with bootstrap in claim mode), and the api-mock serves one
> naming its platform project. The pin had also
> preferred a default selection among the operator's projects; the default is
> now their only project, or none.

> **Amendment (2026-11-11, D42):** the document carries one more
> sign-in fact, whether the sign-in target is the reserved platform project:
>
> ```json
> { "mode": "standalone", "console_project_id": "proj_platform",
>   "publishable_key": "pk_proj_...", "platform_project_id": "proj_platform" }
> ```
>
> `platform_project_id` is present only when `console_project_id` names the
> project bootstrap provisioned (§2), and then equals it. Until the cutover
> the server derives it from the built-in id, which only the bootstrap
> provisioner writes and `POST /projects` never mints. The pin to an ordinary
> project and the first-created fallback leave it out, so the transitional
> caveat above changes nothing for a self-hoster: with no
> `platform_project_id` the Console hides no project and shows no root
> surface. At cutover it is always present once bootstrap has run. The
> Console reads the reserved project's id from this field only, never from a
> written id, and never infers it from `console_project_id` alone.
>
> The Console never selects the reserved project: its lists ask
> `listMyProjects` with `exclude_platform`, and a `?project=` naming it is
> dropped. Without the parameter, `listMyProjects` is unchanged (root ADR 075
> §6).

> **Amendment (2026-11-30, [#3395](https://github.com/zitadel/nextgen/issues/3395)):**
> the document carries one server fact besides the sign-in target, whether
> the server runs its OAuth authorization server (`oauth.enabled`, root
> [ADR 081](../../../../docs/adrs/081-customer-hosted-login-and-oidc-provider.md)):
>
> ```json
> { "mode": "standalone", "console_project_id": "proj_platform",
>   "publishable_key": "pk_proj_...", "oauth_enabled": false }
> ```
>
> With it off the server mounts no OAuth route, so no issuer answers whatever
> a release's OAuth settings say, and the Console shows the server as off
> instead of issuer URLs that answer 404. No authorized API reports it, and the
> fact is public anyway: anyone can probe an issuer's metadata. The field is
> always sent; a Console reads a document without it as off. It is an interim
> carrier like the rest of this document: the planned `/capabilities`
> endpoint, once it exists, is its public home, and the one the CLI can read
> too. This is not a precedent for a feature inventory: a server switch
> belongs here only when the Console would otherwise show something false.

> **Amendment (2026-12-02) — [Console ADR 0008](0008-console-product-analytics.md):**
> while the server's `console.analytics.enabled` is on, the document also
> carries `analytics`, the deployment's kind and version for the header of
> the console's page-view events. Absent, the console sends none. Unlike the
> fields above, an `analytics` the console cannot read does not fail
> discovery: it reads as off.

### 4. The embedded Console uses a first-party session credential

The Console performs same-origin API calls with its HttpOnly
`__nextgen_session` cookie. It does not receive a project secret and does not
store a script-readable session bearer. The server resolves the platform user
from that first-party session, then evaluates the target customer project with
the same ADR 053 authorization resolver used for confidential automation.

Cookie-authenticated unsafe methods require the exact-Origin and
session-bound-CSRF protections in
[ADR 053 §5](../../../../docs/adrs/053-cross-project-principals.md), which
amends ADR 046's SameSite-only conclusion. A successful Console login therefore
establishes identity, not blanket management authority.

The development proxy may temporarily inject a project secret while the
session-derived path is incomplete, but that is development compatibility,
not the embedded deployment contract. Until the session resolver and the
required assignments exist, management calls fail closed. The Console must
not compensate by exposing a secret or treating every authenticated platform
user as an administrator.

> **Amendment (2026-09-25, #1300):** the bridge is gone. The management
> operations the Console uses accept the session cookie and authorize it through
> the signed-in person's grants on the target project, and the Vite dev proxy no
> longer injects a project secret — it forwards requests as-is. Dev and the
> embedded build take the same credential path.

### 5. Portal surfaces render from effective permissions

Two questions govern a portal surface:

- does this deployment offer the feature; and
- may this signed-in user use it on the selected project?

The server answers both. It intersects the deployment's offered features with
the user's effective permissions for the selected target. The Console renders
from that result through route `staticData.permission`; it does not keep a
parallel capability vocabulary or infer authority from `mode`, membership, or
navigation state.

```ts
export const Route = createFileRoute("/_authed/billing/")({
  staticData: {
    nav: { label: "Billing", order: 8, icon: CreditCard },
    permission: "billing.read",
  },
  // ...
});
```

The sidebar and a route guard hide unavailable routes, but UI gating is never
authorization. Each API operation performs its own target-scoped check.

> **Amendment (2026-11-11, D42):** the reserved platform project's screens
> are root surfaces: a project's own screens, rows of the root's sidebar
> beside Projects, and the same rule governs them, with the reserved project
> as the target. They are listed, and the project may be the Console's
> selection, when the signed-in person can act on that project, which the
> Console learns by reading it (`GET /projects/{platform_project_id}`) until
> effective permissions are exposed. Each screen's own reads then decide what
> it shows, and the server what it may write (§1). Being signed in to the
> reserved project, or homed in it, lists none of them: §1's control project
> grants nothing by itself, and root ADR 075's operators reach these surfaces
> through `operator from platform`, as they reach every project.

### 6. Standalone and platform differ in defaults, not primitives

After bootstrap, both modes use the same resources:

| Concern                | Standalone default                                           | Platform default                  |
| ---------------------- | ------------------------------------------------------------ | --------------------------------- |
| Console identity       | User in reserved platform project                            | User in reserved platform project |
| Initial customer scope | Usually one seeded project                                   | Zero or many projects             |
| Access                 | Owning-team, direct-user, team, or project-secret assignment | Same                              |
| Project count          | UI optimized for one; additional projects allowed            | Multi-project navigation          |
| Portal features        | Disabled unless configured/licensed                          | Configured by the platform        |

This avoids a future conversion from a special single-project security model
to a platform model. A standalone installation can add projects and grants
without changing its Console build or moving operator identities.

## Consequences

- One Console artifact and one authorization model serve cloud and self-host.
- A newly started server remains valid without data, but Console sign-in waits
  for an explicit, complete bootstrap.
- The reserved platform project is no longer cloud-only and no arbitrary
  customer project becomes the Console identity boundary.
- Membership and access remain independent. Bootstrap writes membership,
  ownership, and project grants explicitly, even when one transaction creates
  all three.
- Direct-user grants and team-derived grants are both usable from the Console;
  neither changes team membership.
- Standalone is simple by default but not artificially limited to one project.
- Existing alpha databases and fixtures may be recreated after the seed
  contract changes; no migration is promised. A deployment holding customer
  projects but no reserved platform project is recreated, not adopted.
- `platform.project_id` / `NEXTGEN_PLATFORM_PROJECT_ID` is scheduled for
  removal at cutover, together with the first-created fallback it overrides.
  It is transitional configuration, not a supported way to choose the
  platform project.

> **Amendment (2026-12-04):** `platform.project_id` no longer pins an
> ordinary project: the server refuses to start with any value but
> `proj_platform`. An ordinary project as the platform project let its
> editors write the sign-in configuration (identity providers, flows,
> releases) of the platform's users, who can be granted any project and can
> be platform operators: an editor could sign in as an operator (ADR 094,
> escalation path 10). The value `proj_platform` stays, without
> `bootstrap_project`, for a platform project that predates seeding (#527).
> The first-created fallback is unchanged, and a deployment that used the
> pin now has no platform project.
- A deployment whose runtime document is unreachable renders a connectivity
  error, so a server outage no longer reads as "no project yet". Backend-less
  development and preview builds are the cases the old silent fallback
  actually served; they now say so with `VITE_CONSOLE_RUNTIME_FALLBACK`, and
  the embedded build never carries it.
- Effective-permission exposure, CSRF enforcement, and session-derived
  target authorization are server dependencies. The Console remains
  fail-closed until they land.

## Related work

- Issues [#555](https://github.com/zitadel/nextgen/issues/555),
  [#527](https://github.com/zitadel/nextgen/issues/527),
  [#96](https://github.com/zitadel/nextgen/issues/96),
  [#419](https://github.com/zitadel/nextgen/issues/419), and
  [#333](https://github.com/zitadel/nextgen/issues/333).
- [Console ADR 0001](0001-console-routing.md),
  [0002](0002-console-api-access.md), and
  [0003](0003-console-authentication.md).
- Root ADRs [024](../../../../docs/adrs/024-user-team-lifecycle-ownership.md),
  [032](../../../../docs/adrs/032-permission-catalogs.md),
  [033](../../../../docs/adrs/033-internal-permission-management.md),
  [035](../../../../docs/adrs/035-configuration-environments.md),
  [036](../../../../docs/adrs/036-api-credential-planes.md),
  [046](../../../../docs/adrs/046-claim-lifecycle-v2.md),
  [048](../../../../docs/adrs/048-wide-events-internal-audit-primitive.md),
  [053](../../../../docs/adrs/053-cross-project-principals.md), and
  [054](../../../../docs/adrs/054-customer-collaboration-grants.md).
