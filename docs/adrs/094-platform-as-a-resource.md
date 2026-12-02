# ADR 094: The Platform as a Resource, and What a Person May Read

> **Status:** Proposed
> **Date:** 2026-12-02
> **Amends:** [ADR 075](075-platform-operators.md) §6 and its rejected
> alternative "A separate listing and a capability read for operators" (an
> operator listing), [ADR 036](036-api-credential-planes.md) (which reads take
> a person's credential)
> **Related:** [ADR 053](053-cross-project-principals.md),
> [ADR 054](054-customer-collaboration-grants.md),
> [ADR 092](092-mcp-server.md) §8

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
- **An operator was refused reads the check would allow.** The check allows
  an operator every role on every project (ADR 075 §3). But about thirty
  operations accept only a project secret, so every person is refused before
  the check runs, an operator included. Among them are `querySessions` and
  `getSession`, whose sessions record the IP and user agent each began with:
  the one-call answer to "where did this person sign in from". The agent
  pieced it together from events instead, in 19 calls.
- **A person's agent cannot find its own projects.** The `/users/me` reads,
  `listMyProjects` among them, accept only a session cookie. A person signed
  in through an OAuth client cannot list the projects they can act on or ask
  who they are, and the MCP endpoint offers none of them.

ADR 075 §6 decided that operators get "no listing, label or Console view of
their own", so that the Console treats them as anyone. That holds for what a
person can reach. It leaves an agent, and a person, no way to ask who runs
the deployment.

## Decision

### 1. The platform is a resource of the API

- **`getPlatform`** (`GET /platform`) answers the deployment's platform: the
  platform project's `project_id`, and the platform issuer when OAuth is on.
  Any authenticated caller may read it. A deployment without a platform
  project answers `404`.
- **`listPlatformOperators`** (`GET /platform/operators`) lists the users who
  hold `operator`, each with the user, when the assignment was made and its
  grantor (`config`, ADR 075 §4). Its gate is `operator` on the platform:
  operators see who else runs the deployment. It takes the new scope
  `platform.read`, which no project secret holds, since no secret reaches the
  operator path. Issuing operators stays configuration; there is no write.
- **A project says whether it is the platform's.** The project resource gains
  `kind`: `platform` for the platform project, `standard` for every other
  project. It shows wherever a project does, to whoever may read that
  project, which for the platform project is its operators and the people
  granted a role on it. Customers never see it.
- **`listProjectMembers` keeps its meaning:** roles on one project. On the
  platform project, its description and its agent note point to
  `listPlatformOperators`.

This labels the platform, not a person. The Console still derives what a
person may do from the check, never from `kind` or from the operator list
(ADR 054 §10).

### 2. A person reads what their role lets them read

A read accepts a person's credential, a Console session or a person's token,
and its gate decides, unless:

- it serves an application's sign-in (`x-zitadel-plane: app`), as
  `getAuthAttempt` does;
- its answer is a credential (`x-zitadel-returns-secret`);
- it proves possession of a secret, as `getProjectClaimStatus` does
  (ADR 046 §3);
- a person has an operation of their own for it: a person lists projects with
  `listMyProjects`, not `queryProjects`.

That opens five reads that only a project secret may call today. Each keeps
the gate it has:

| Operation | Gate | What a person newly reads |
|---|---|---|
| `querySessions`, `getSession` | `viewer` | A project's sessions: user, state, factors, assurance levels, `metadata`, and the IP, user agent and fingerprint each began with |
| `listIdpRevisions` | `viewer` | The revisions of an identity provider connection |
| `listProjectPreviews` | `viewer` | The project's previews |
| `listDeploymentVariables` | `viewer` | The variables a deployment froze; a secret reads back as `{"secret": true}` |

- **No operator special case.** An operator reads all of this on every
  project, because the check allows them (ADR 075 §3). Anyone else reads it
  on the projects where they hold `viewer`.
- **The scopes already exist for people.** The permission catalog's
  `project_viewer` bundle holds `session.read` and `idp.read`. A person's
  token already uses `deployment.read` and `variable.read`, on
  `listDeployments` and `listVariables`.
- **What viewers see that they could not before:** a session's factors and
  `metadata`. They already read the IP and user agent of every request on
  `request.api` events. `metadata` is whatever an application wrote on the
  session, so an application that keeps something sensitive there shows it
  to its viewers. The operation's description says so.
- **The writes that only a project secret calls stay so:** the `publish*`
  writes, `createRelease`, `buildRelease`, `setVariables`, `deleteVariable`,
  `setUserPassword`, `revokeSession`, `deactivateTeam`,
  `removeProjectPreview` and `createProjectClaim`. Opening any of them is a
  decision of its own.
- **A test holds the rule** against every read of the spec, as
  zitadel/nextgen#3538 holds the operations that take both a session cookie
  and a bearer to the ones a person's token reaches.

### 3. A person's own reads take their token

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
  `session.read`. It answers "where did I sign in" for a person with no role
  on the project their account lives in, which is every customer of the
  hosted cloud.
- **The MCP endpoint's instructions** tell an agent signed in as a person to
  start with `getMyUser` and `listMyProjects`.

### 4. Sequence

1. §3: a person's own reads, which change nobody's access to anyone else.
2. §2: the five reads, each with its row in the gate contract test.
3. §1: the platform resource and `kind`.

## Consequences

### Positive

- An agent signed in as a person finds its projects, who runs the
  deployment, and where a person signed in, each in one call.
- An operator reads every project's state through the check, as ADR 075
  meant, with no operator-only path through the credential plane.
- Which reads take a person's credential is one rule, held by a test, and
  not a list kept by hand.

### Negative / Risks

- A project's viewers read its sessions' `metadata` and factors.
- The tool list grows by about fifteen tools for a person's credential, and
  `platform.read` adds a scope a client may ask for.
- Seven `/users/me` operations and five reads change their security in the
  contract, and the SDKs and the API mock follow.

## Open questions

1. Does `getPlatform` tell the caller whether they are an operator? An agent
   asks it first. ADR 075 rejected a capability read so that the Console
   would not branch on one.
2. Should a person's `querySessions` and `getSession` ask `admin` instead of
   `viewer`, keeping session `metadata` to administrators, against the
   catalog's viewer bundle?
3. Who besides operators may list operators: staff granted a role on the
   platform project?
4. Which project-secret writes a person's credential should take, starting
   with `revokeSession` for an administrator.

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

### Letting operators alone past the credential plane

Accepting an operator's credential on the project-secret-only reads, and no
one else's, makes operators a special case of the question every person asks
(ADR 075 §6). Opening the reads to people and letting the check decide gives
operators the same result through the same path.

### Answering "where did they sign in" from events

The IP of a sign-in is on its `request.api` events, which an agent joins by
`correlation_id`, one call per sign-in. A customer holds no role on the
project their account lives in, so cannot read those events at all.

## Documentation impact

- ADR 075 §6: a note that the operator listing is §1 of this ADR.
- ADR 036: which reads take a person's credential.
- `docs/design/api/system-permission-catalog.md`: `platform.read`, and
  `session.read` for a person.
- The API reference for the new and changed operations, and their agent
  notes (ADR 092 §3).
- The CLI's commands for the new operations, and `SKILL.md`.
- `apps/docs/content/docs/guides/investigate-with-events.mdx`: where a person
  signed in, from `listMySessions` and `querySessions`.
