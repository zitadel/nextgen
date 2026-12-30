# ADR 099: The Same Three Roles at Every Level, Membership Gives Nothing by Itself

> **Status:** Proposed
> **Date:** 2026-12-11
> **Amended 2026-12-30, Proposed** (§5): teams of a customer project have roles
> too, the customer's own ([ADR 034](034-external-permission-management.md)).
> **Amends:** [ADR 054](054-customer-collaboration-grants.md) §1-§3 and §8
> (team owner and contributors become team roles and team member),
> [ADR 075](075-platform-operators.md) §1 (the relation's name),
> [ADR 094](094-project-permission-model.md) §2, §7 and §10 (the catalog,
> stand-ins, effective-access sources),
> [ADR 098](098-root-account-and-platform-admins.md) §4 (stand-ins where no
> root account is configured)
> **Related:** [ADR 032](032-permission-catalogs.md),
> [ADR 053](053-cross-project-principals.md) §9,
> [ADR 024](024-user-team-lifecycle-ownership.md)

## Context

The words for who may do what drifted apart:

- **admin** meant the platform admin (every project), the `admin` role on
  the platform project (no other project, but a stand-in for a platform admin
  where none is named), and `admin` on a project.
- **operator** is still the code's name for the platform admin
  (`platform.operator`, `PlatformOperatorEligible`, path `platform_operator`),
  and also "the operator credential" (the project secret) and "operator plane".
- **owner** meant the team owner of ADR 054 (never seeded; a team-scoped
  `editor` row on the platform project stands in for it), the owning team, "a
  project owner means admin" (ADR 094 §3), and the lifecycle owner (ADR 024).
- **grant** is the API's word for a role on a project (`/grants`) and also
  OAuth's (authorization code grant, ID-JAG grant).

And code and docs disagree on teams. On main every active member of the team
that owns a project is that project's admin (`admin from team.member`). ADR
054 says only a team owner is, and plain members ("contributors") get
nothing.

The owner decided on 2026-12-11:

- Admin and owner are two things: an owner holds ownership and access, an
  admin access only. **Owner is skipped for now.**
- **Platform admin does everything.** The platform has no owner.
- A team admin is the same one level lower, a project admin one level lower
  again.
- **The same roles at every level:** `admin`, `editor` and `viewer` on the
  platform, on a team and on a project.
- **Membership gives nothing by itself.** People are added explicitly; in
  their own team they are admin.

## Decision

### 1. The same three roles at every level

```text
type user

type platform
  relations
    define admin: [user]
    define editor: [user] or admin
    define viewer: [user] or editor

type team
  relations
    define member: [user]
    define admin: [user] or admin from platform
    define editor: [user] or admin or editor from platform
    define viewer: [user] or editor or viewer from platform

type project
  relations
    define platform: [platform]             # implied
    define team: [team]                     # the team the project belongs to
    define admin: [user, team#member] or admin from team or admin from platform
    define editor: [user, team#member] or admin or editor from team or editor from platform
    define viewer: [user, team#member] or editor or viewer from team or viewer from platform
```

- **A role on an object holds on what belongs to it.** A platform viewer views
  every team and project, a team editor edits every project the team holds, a
  project admin administers that project. Within an object, `admin` includes
  `editor` includes `viewer`.
- **Admin** is everything on the object, including who holds its roles.
  **Editor** changes the object's configuration and contents but gives no
  roles. **Viewer** reads. The gates keep asking these three on a project
  (ADR 094); a team's gates ask them on the team.
- **What stays admin-only on the platform.** Managing platform roles, the
  platform project's sign-in configuration, and credential and identifier
  writes to platform users stay with platform admins from their own session
  (ADR 098 §3, ADR 094 §5). A platform editor or viewer reaches customer
  projects as an editor or viewer and nothing of the platform's own trust.
- **Default:** a deployment gives only `admin` on the platform. Editor and
  viewer on the platform exist in the model for staff who need less; giving
  them follows ADR 098 §3 (through the API, as events, by a platform admin or
  the root account), whose operations gain a `role`.
- `platform.operator` is renamed `platform.admin`, as ADR 098 §1 already
  decided; the code renames land with ADR 098's platform admin API.
- `team.admin`, `team.editor` and `team.viewer` are new. ADR 054's
  `team.owner` is not built; its rights are `team.admin`'s.
- `project.team` keeps its name: the team the project belongs to. Its edges
  change from `member from team` to the three role edges.
- "Below" means the model's `from` edges and nothing else. Where a team lives
  (the platform project) is not an edge, so nothing on the platform project
  reaches the projects its teams hold.

### 2. Membership gives nothing by itself

- A team member belongs to the team. On the team's projects that alone gives
  nothing. Access is given explicitly: a role on the project, to the person
  or to the team's members (`project#editor@team:ops#member`), or a role on
  the team.
- **Sign-up:** the user is admin of their personal team. That replaces the
  team-scoped `editor` row on the platform project
  (`NewPersonalTeamOwnerAssignment`), and a solo developer keeps the access
  they have today.
- A team admin manages the team: renames it, adds and removes members and
  gives its roles. A team that holds a project keeps at least one active admin: the
  last-owner refusal (`proj.last_owner`) becomes the last admin of such a
  team. Giving a team role confers that role on the team's projects, which
  a team admin already holds as admin, so ADR 094 §7's rule passes for a team
  admin and a platform admin, and for nobody else.
- ADR 098 §6 already lets a connection's mapping grant plain membership only,
  never a team's managing role; under this ADR plain membership confers no
  project access, and a mapping gives no team role.

### 3. The platform project has no roles of its own

- Nobody is given a role on the platform project. Its admins are exactly the
  platform admins, through `admin from platform`. `ValidateAssignment`
  refuses any assignment whose object is the platform project, beside its
  refusal of session assignments, so it holds for every writer: role
  assignments, invitations, team grants, a team holding the platform project,
  secrets, agents and the seed.
- That removes the second meaning of admin, ADR 094 §7's stand-ins and the
  ownerless-team recovery exception, and the `operatorNamed()` branches.
- **No root account is required.** A deployment without one (the local
  server `zitadel start`, whose admin is the developer's working account) has
  no platform admins, and nobody stands in; refusals say to configure
  `platform.root_user_id`. ADR 098 §4's last bullet shrinks to that.
- **Open:** who may create a second team in the platform project. Today
  `createTeam` there asks `editor` on the platform project, which after this
  only platform admins hold. Customers have their personal team; a rule for
  more teams is decided when someone needs one.

### 4. Words

| Word | Means |
|---|---|
| **role** | `admin`, `editor` or `viewer`, on the platform, a team or a project; given to a user (on a project also to a team's members) |
| **admin** | everything on the object, including who holds its roles, and on what belongs to it |
| **editor** | changes the object and what belongs to it; gives no roles |
| **viewer** | reads the object and what belongs to it |
| **platform admin / editor / viewer** | that role on every team and project |
| **team admin / editor / viewer** | that role on every project the team holds |
| **member** | belongs to a team; access only through roles. Not a role. |
| **role assignment** | one given role: who, which role, on what, by whom, until when |
| **members** (of a project) | the read-only list of who holds a role there, and how |
| **the project's team** | the team a project belongs to |
| **root account** | not a role (ADR 098) |
| **grant** | OAuth only: authorization code grant, ID-JAG grant, consent |

Retired in authorization: operator, owner (team owner, project owner, owning
team), contributor, grant for a role, "operator credential" (a project secret
is a credential that acts as its project's admin). Owner comes back as its
own relation once ownership needs rights an admin lacks (delete, transfer,
billing). The lifecycle owner of ADR 024 is not authorization and keeps its
name.

### 5. Customers' own models

A project's own authorization model (the customer authorization models of the
MVP branch) uses Zitadel's `user`, `team` and `client` types. The same shape
is the recommended one there: `admin`, `editor`, `viewer` on each object,
each reaching what belongs to it through `from`, and `team#member` given
roles, never access by itself.
Nothing enforces it in a customer's model. A customer project's teams are its
tenants: `team.admin`, `team.editor` and `team.viewer` are the platform's
teams' roles, and Zitadel gives none of these on a customer project's team.

**Amended 2026-12-30, Proposed.** Each customer project starts with the same
three names as roles on its teams, and its developer may change them
([ADR 034](034-external-permission-management.md)). They are not the roles of
this record. The three here decide what a person may do in Zitadel. Those on a
customer project's team decide what a person may do in the customer's app, live
in another store, and give nothing in Zitadel. An app may also share a single
thing with everyone in a team (`team#member`). Being in a team still gives
nothing in Zitadel, and in the app only what the app shares with that team.

### 6. Order of work

1. This ADR and the glossary.
2. The catalog in all three dialects: `platform.editor/viewer`,
   `team.admin/editor/viewer`, the role edges from team and platform,
   `platform.admin`; the oracle and resolver tests; personal teams get
   `team.admin` and the scoped `editor` row goes; `ValidateAssignment`
   refuses platform-project assignments; stand-ins and recovery removed.
   Built in two parts. **2a:** the catalog (Postgres and SQLite), the
   resolver, discovery and oracle, personal teams and a platform team's
   creator get `team.admin`, the team gates ask the team's own roles beside
   the project's, deactivating a team ends the roles held on it, the last
   active admin of a team that holds a project cannot leave, and the
   ownerless-team recovery is gone: a team of the platform project that
   holds a project is changed by its admins and platform admins only
   (`team_admins_only`). Because previews and local databases are not reset,
   2a migrates once: active members of a team that holds a project become its
   admins, and personal-team `editor` rows become `team.admin`. **2b:**
   `ValidateAssignment` refusing platform-project assignments and the
   `operatorNamed()` stand-ins, whose removal rewrites the bootstrap and the
   tests that seed platform-project admins; and an operation that gives
   team roles, which today only creating a team and sign-up do: `GET`, `PUT`
   and `DELETE /platform/teams/{team_id}/memberships/{user_id}/role`, one
   role per member, under the rule that adds a member. They are the
   platform's alone: a team of a customer project is one of that project's
   tenants, whose roles are the customer's model's (§5), so the same path
   under `/projects/{project_id}/teams/...` does not exist. The platform project's secret
   holds no admin row, and refusals that only a platform admin passes say
   where a deployment names one (`platform.root_user_id`,
   `platform.operators`); a server that names none warns at start. The
   refusal keys on the reserved id `proj_platform`, the only id a platform
   project has. 2b migrates once: role assignments on the platform project
   object are revoked. A user that a bootstrap user file puts on a team is
   made its admin when the file creates the user; an import that finds the
   user already there leaves their roles alone.
3. With ADR 098's platform admin API: the operator names in code, paths
   (`platform_admin`), sources and refusal codes. Built in two parts.
   **3a:** the names: identifiers, the refusal reason `platform_admins_only`,
   the event authorization path `platform_admin` (stored events migrated
   once) and the API's wording; `platform.operators` keeps its key until
   ADR 098's step 3 removes it. **3b:** ADR 098 §3's platform admin
   operations.
4. Role assignments on main: `/grants` → `/role_assignments`, `relation` →
   `role`, `grant.*` scopes, events `role_assignment.*`, CLI and MCP tool
   names, effective-access source `owning_team` → `team_admin`. Steps 3 and 4
   ship in one release, so SDKs, the CLI and tools break once.

Pre-1.x: no rows are migrated; the cloud is reset. One exception: the rename of
step 4 migrates the stored `authz.granted` and `authz.revoked` events, the
`relation` key in their payloads and in invitation events, and the `grant.*`
scopes that tokens, consents, delegations and sign-ins in flight hold, so it
can merge before the reset without breaking the events list. The source
`owning_team` → `team_admin` waits for step 2, which makes a team's admins.

## Consequences

### Positive

- Three roles, the same at every level, and a tree a person can predict:
  a role on something holds on what belongs to it.
- Joining a team never silently makes someone an admin of its projects; a
  connection's mapping cannot either.
- The platform project's special cases (stand-ins, recovery, a second admin)
  go, and ADR 053 §9's guarantee rests on one storage check.

### Negative / Risks

- Every current member of a team that holds projects loses project admin
  unless given a team role. Pre-1.x, the cloud is reset.
- A platform viewer reads every customer project, a platform editor changes
  every one. They are given rarely, and every grant is an event naming who
  gave it (ADR 098 §3).
- Team admins can remove each other down to the last one, and can delete or
  hand over the team's projects; that is what owner will later separate.

## Rejected alternatives

### Every member of a project's team is its admin

What main does. Simple, but joining a team is then a grant of admin, which a
connection's mapping or a careless add can make by accident.

### ADR 054's team owner and contributors

The right split, under the wrong word: owner is reserved for ownership,
which is skipped for now. Its owner's rights are team admin's.

### An admin role on the platform project

For staff who look after customer accounts but not customer projects. It
keeps a second meaning of admin and the stand-in rules; a narrower platform
role is `platform#editor` or `platform#viewer`.

### Only admin at the platform level

Simpler to start, but staff who only need to read would be full platform
admins. The model carries all three; a deployment gives only admin until it
needs less.

## Documentation impact

- `docs/design/glossary.md`: the `grant`, `role` and `team_membership` rows
  and the authorization terms follow §4.
- `docs/design/api/system-permission-catalog.md`: bundles `team_admin`,
  `team_editor`, `team_viewer` replace `team_admin` and `team_member`.
- ADR 054, 075, 094 and 098 get amendment notes pointing here.
