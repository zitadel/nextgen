# ADR 094: The Platform as a Resource, and What a Person May Do

> **Status:** Proposed
> **Date:** 2026-12-02
> **Amends:** [ADR 075](075-platform-operators.md) §6 and its rejected
> alternative "A separate listing and a capability read for operators" (an
> operator listing), [ADR 036](036-api-credential-planes.md) (which operations
> take a person's credential), [ADR 054](054-customer-collaboration-grants.md)
> §9 (effective access names the operator path)
> **Related:** [ADR 033](033-internal-permission-management.md),
> [ADR 053](053-cross-project-principals.md),
> [ADR 092](092-mcp-server.md) §8,
> [Console ADR 0004](../../apps/console/docs/adrs/0004-console-deployment-modes.md) §5

## Context

ADR 075 §1 puts one `platform` object above every project of a deployment,
with an `operator` relation that administers them all. The API shows no such
object. The platform is a project like any other, the platform project, which
holds:

- the hosted cloud's customer accounts, as its users;
- the customer accounts and access teams, as its teams (ADR 054);
- the Console's sign-in and the platform issuer at `/oauth`;
- a release with the OAuth settings and the `auth.client.admit` policy.

On 2026-12-01 a person connected an MCP client to the hosted cloud as its
bootstrap admin, an operator, and had it investigate. What went wrong:

- **"Who is admin here?" got an empty answer.** `listProjectMembers` lists
  owning teams and grants. An operator holds neither, so the platform
  project's list was empty, with nothing to say why.
- **The agent could not tell the platform project from a customer's.** Its
  users are every customer's account, not one customer's users.
- **An operator was refused what the check would allow.** The check allows an
  operator every role on every project (ADR 075 §3). But about thirty
  operations accept only a project secret, so every person is refused before
  the check runs, an operator included. Among them are `querySessions` and
  `getSession`, whose sessions record the IP and user agent each began with:
  the one-call answer to "where did this person sign in from". The agent
  pieced it together from events instead, in 19 calls.
- **A person's agent cannot find its own projects.** The `/users/me` reads,
  `listMyProjects` among them, accept only a session cookie. A person signed
  in through an OAuth client cannot list the projects they can act on or ask
  who they are, and the MCP endpoint offers none of them.

What the records already decide about telling a person they are an operator:

- **ADR 075 §6:** operators get "no listing, label or Console view of their
  own", and "nothing in [the Console] depends on knowing who is an operator,
  so there is no capability read either". Its rejected alternatives turn
  down "an endpoint telling the Console who is an operator".
- **ADR 054 §10:** the Console derives each capability on its own, and never
  from being a platform-project user, a platform team's owner or a project
  administrator.
- **ADR 054 §9:** a project listing may return the caller's effective role
  and its sources (`owning_team`, `user:<id>`, `team:<id>`). It is not built:
  a project answers its fields and nothing about the caller.
- **Console ADR 0004 §5:** the server answers the person's effective
  permissions on a target, and the Console renders from them. Until that
  exists, the Console reads `GET /projects/{platform_project_id}` and treats
  a `403` or `404` as "not yours".
- **Already public:** the Console's runtime document names the platform
  project (`platform_project_id`), and `listMyProjects` takes
  `exclude_platform`.

So the records answer "which projects can I act on, and how", not "am I an
operator". No operation answers either yet.

## Decision

### 1. The platform is a resource of the API

- **`getPlatform`** (`GET /platform`) answers the deployment's platform: the
  platform project's `project_id`, and the platform issuer when OAuth is on,
  as the Console's runtime document already does. Any authenticated caller
  may read it. A deployment without a platform project answers `404`.
- **`listPlatformOperators`** (`GET /platform/operators`) lists the users who
  hold `operator`, each with the user, when the assignment was made and its
  grantor (`config`, ADR 075 §4).
  - Only operators may call it: its gate is `operator` on the platform.
    Nobody else, an administrator of the platform project included, reads
    who runs the deployment.
  - It takes the new scope `platform.read`, which no project secret holds,
    since no secret reaches the operator path.
  - Issuing operators stays configuration; there is no write.
- **A project says whether it is the platform's.** The project resource gains
  `kind`: `platform` for the platform project, `standard` for every other
  project. It shows wherever a project does, to whoever may read that
  project, which for the platform project is its operators and the people
  granted a role on it. Customers never see it.
- **`listProjectMembers` keeps its meaning:** roles on one project. On the
  platform project, its description and its agent note point to
  `listPlatformOperators`.

### 2. A person learns how they hold a project, not whether they are an operator

- **No capability read.** `getPlatform` does not say whether the caller is
  an operator, as ADR 075 decided.
- **Effective access, as ADR 054 §9 and Console ADR 0004 §5 planned.** Each
  project that `getProject` and `listMyProjects` answer carries the caller's
  `effective_role` (`viewer`, `editor` or `admin`) and its `sources`:
  `owning_team`, `user`, `team`, and the new `platform_operator`. The check
  already reports the path that allowed (ADR 075 §3), so this reads what it
  decided.
- **What that answers:** an agent learns it runs the deployment from
  `platform_operator` on the platform project. The Console replaces its
  `getProject` probe with `effective_role`, and still derives each surface
  from its own target (ADR 054 §10).

### 3. A session has relations of its own

Sessions are no object type today: their gate asks a role on the session's
project, `viewer` to read and `admin` to revoke. That is wrong both ways:

- a viewer reads every session of the project, with its `metadata` and the
  IP each began with;
- a person cannot read or end their own sessions on a project where they
  hold no role, which is every customer of the hosted cloud on the project
  their account lives in.

The sessions are the person's own, and the people who run the project and
the deployment. The catalog gains:

```text
type session
  relations
    define project: [project]
    define user: [user]
    define reader: user or admin from project
    define revoker: user or admin from project
```

- **No rows per session.** `session.project` and `session.user` hold no
  rows: the resolver reads them from the session itself, as it reads
  `project.platform` (ADR 075 §1). Nothing is written when a session is made,
  and nothing can disagree with the session (ADR 033 §2).
- **`admin from project` covers both kinds of owner.** It includes the owners
  of the team that owns the project (ADR 054 §3) and the deployment's
  operators (`operator from platform`, ADR 075 §1). A project secret holds
  `project.admin`, so nothing changes for it.
- **The gates move:**
  - `getSession` asks `reader`;
  - `revokeSession` asks `revoker`;
  - `querySessions` lists for `admin` on the project;
  - a person who is no administrator lists their own with `listMySessions`
    (§5).
- **Viewers and editors no longer read sessions.** The permission catalog's
  `project_viewer` bundle drops `session.read` to match.

### 4. A person reads what their role lets them read

A read accepts a person's credential, a Console session or a person's token,
and its gate decides, unless:

- it serves an application's sign-in (`x-zitadel-plane: app`), as
  `getAuthAttempt` does;
- its answer is a credential (`x-zitadel-returns-secret`);
- it proves possession of a secret, as `getProjectClaimStatus` does
  (ADR 046 §3);
- a person has an operation of their own for it: a person lists projects with
  `listMyProjects`, not `queryProjects`.

That opens five reads that only a project secret may call today:

| Operation | Gate | What a person newly reads |
|---|---|---|
| `querySessions`, `getSession` | §3 | Sessions: user, state, factors, assurance levels, `metadata`, and the IP, user agent and fingerprint each began with |
| `listIdpRevisions` | `viewer` | The revisions of an identity provider connection |
| `listProjectPreviews` | `viewer` | The project's previews |
| `listDeploymentVariables` | `viewer` | The variables a deployment froze; a secret reads back as `{"secret": true}` |

- **No operator special case.** An operator reads all of this on every
  project, because the check allows them (ADR 075 §3). Anyone else reads it
  where their role allows.
- **The scopes already exist for people.** A person's token already uses
  `idp.read`, `deployment.read` and `variable.read`; `session.read` joins
  them.
- **A test holds the rule** against every read of the spec, as
  zitadel/nextgen#3538 holds the operations that take both a session cookie
  and a bearer to the ones a person's token reaches.

### 5. A person's own reads take their token

- **The `/users/me` reads take a person's token** as well as their session:
  `getMyUser`, `listMyProjects`, `listMyTeams`, `getMyUserSchema`,
  `listMyPasskeys`, `listMyIdentityLinks` and `getMyPasswordState`.
  - Each names the scope of what it reads, since every operation a person's
    token reaches names one: `user.read`, `project.read` for
    `listMyProjects`, `team.read` for `listMyTeams`, `schema.read` for
    `getMyUserSchema`.
  - A project secret has no self, so these refuse it. The MCP endpoint
    shows them to a person's credential only.
- **A new read, `listMySessions`** (`GET /users/me/sessions`), lists the
  person's own sessions with the IP and user agent each began with, under
  `session.read`. It is §3's `user` path as a list.
- **The MCP endpoint's instructions** tell an agent signed in as a person to
  start with `getMyUser` and `listMyProjects`.

### 6. The writes a person's credential takes

Fifteen writes accept only a project secret today, besides an application's
sign-in. ADR 036's amendment of 2026-11-25 names the platform token from
`zitadel login`, not built yet, as the CLI's credential, and admits it where a
Console session is admitted. So the CLI could publish nothing with it until
these move. Each write keeps its gate.

**Taken from a person, now:**

| Operations | Gate | Why |
|---|---|---|
| `publishBranding`, `publishFlowDefinition`, `publishIdp`, `publishPolicy`, `publishSchema`, `createRelease`, `buildRelease` | `editor` | What the CLI does with a project's `.zitadel/` files. A person publishing under their own name records who changed the configuration, where a project secret records the project. `createDeployment` and `rollbackDeployment` already take a person. |
| `removeProjectPreview` | `editor` | Ends what `zitadel preview` started (`zitadel preview rm`). It is marked destructive, so the MCP endpoint asks first. |
| `revokeSession` | §3's `revoker` | A person ends their own sessions; administrators and operators end anyone's. |

**Taken from a person, kept out of an agent's context:**

| Operations | Gate | Why |
|---|---|---|
| `setVariables`, `deleteVariable` | `editor` | The CLI sets variables, so a person's token must. A variable's value can be a secret, and a call's arguments are the model's context. A new `x-zitadel-takes-secret` keeps an operation out of the MCP tools, as `x-zitadel-returns-secret` keeps one out for its answer (ADR 092 §4). A project secret's MCP client loses `setVariables` too. |

**Kept from a person's token, with reasons:**

| Operations | Why |
|---|---|
| `setUserPassword` | Its gate asks `editor`; the catalog keeps `user.set_password` to the admin bundle. The gate contract's open note says the project-secret-only plane is what keeps an editor of the platform project from setting an operator's password. It opens to a person once the gate asks `admin` and refuses a user who holds more than the caller. |
| `deactivateTeam` | On the platform project a team is a customer account, and an administrator of the platform project is not deployment-wide (ADR 053 §9). It waits for zitadel/nextgen#3470, which decides who manages an owning team. |
| `publishApplication`, `createProjectClaim`, `createInvitation` | Each answers with a credential: a client secret, a link that gives the project, a link that gives a role. No person's token reaches one (zitadel/nextgen#3538); a Console session keeps `createInvitation`. The CLI needs the first two under `zitadel login`; see the open questions. |

### 7. Sequence

1. §5: a person's own reads, which change nobody's access to anyone else.
2. §3 and §4: the session type, then the five reads, each with its row in
   the gate contract test.
3. §6's first table, so `zitadel login` can publish and release; then the
   variable writes with `x-zitadel-takes-secret`.
4. §1 and §2: the platform resource, `kind`, and effective access.

## Consequences

### Positive

- An agent signed in as a person finds its projects, who runs the
  deployment, and where a person signed in, each in one call.
- An operator reads every project's state through the check, as ADR 075
  meant, with no operator-only path through the credential plane.
- A person reads and ends their own sessions on any project, and nobody else
  below administrator reads them.
- The CLI can publish and release under a person's name, so the events name
  who changed a project's configuration.
- Which operations take a person's credential is a rule held by tests, not a
  list kept by hand.

### Negative / Risks

- The session type is the catalog's first type below a project, and the
  resolver's second implied tupleset. Viewers who read sessions today lose
  them.
- The tool list grows by about twenty-five tools for a person's credential,
  and `platform.read` adds a scope a client may ask for.
- About twenty operations change their security in the contract, and the
  SDKs, the API mock and the CLI follow.
- A person's token, held by an agent, may now publish configuration and
  build releases. What runs stays a deployment, which asks the person first.

## Open questions

1. **Owners or administrators?** §3 reads "a project owner" as `admin` on
   the project, which includes the owning team's owners and everyone granted
   `admin`. Only the owning team's owners would need a project relation of
   their own (`define owner: owner from owning_team`) and `owner from
   project` on the session, which leaves out operators unless it names them
   too.
2. **Credentials for the CLI.** May a first-party client's token, the CLI's,
   take `publishApplication` and `createProjectClaim`, whose answers go to
   the person at the terminal, while a third-party client's never does? Or
   do those stay with a project secret?
3. **The password write.** Is §6's condition for `setUserPassword` the right
   one, or does a person never set another person's password and send a
   reset instead?

## Rejected alternatives

### Taking the platform out of the project machinery

A platform stored apart from projects would need its own users, teams,
sign-in, issuer and release. The project machinery already provides each one.
The API can present the platform as its own resource without moving it.

### Listing operators as members of every project

Every customer would see the deployment's staff in their member list. ADR
075 §5 shows customers what operators change, not who could. Operators stay
off every project's member list, the platform project's included, and have a
list of their own.

### An "am I an operator" read

It would be the capability read ADR 075 rejected, and the Console would
branch on it, which ADR 054 §10 forbids. Effective access with its sources
(§2) answers the same question per project, from the check.

### Letting operators alone past the credential plane

Accepting an operator's credential on the project-secret-only operations,
and no one else's, makes operators a special case of the question every
person asks (ADR 075 §6). Opening them to people and letting the check
decide gives operators the same result through the same path.

### Keeping session reads at `viewer`

The permission catalog's viewer bundle holds `session.read`, so this was the
first draft. It shows every viewer the IP, user agent and `metadata` of
everyone's sessions, and still leaves a person unable to read their own.

### Answering "where did they sign in" from events

The IP of a sign-in is on its `request.api` events, which an agent joins by
`correlation_id`, one call per sign-in. A customer holds no role on the
project their account lives in, so cannot read those events at all.

## Documentation impact

- ADR 075 §6: a note that the operator listing is §1 of this ADR.
- ADR 054 §9: `platform_operator` among the sources.
- ADR 036: which operations take a person's credential, and the CLI's.
- `docs/design/api/system-permission-catalog.md`: `platform.read`, the
  session type, and `session.read` out of the viewer bundle.
- `apps/api/api/openapi/AGENTS.md`: `x-zitadel-takes-secret`.
- The API reference for the new and changed operations, and their agent
  notes (ADR 092 §3).
- The CLI's commands for the new operations, `zitadel login` publishing, and
  `SKILL.md`.
- `apps/docs/content/docs/guides/investigate-with-events.mdx`: where a person
  signed in, from `listMySessions` and `querySessions`.
