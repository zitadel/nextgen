# ADR 094: Projects Carry the Permission Model, the Platform Is Its Root

> **Status:** Proposed
> **Date:** 2026-12-02
> **Amends:** [ADR 075](075-platform-operators.md) §6 and its rejected
> alternative "A separate listing and a capability read for operators" (an
> operator listing), [ADR 036](036-api-credential-planes.md) (which operations
> take a person's credential), [ADR 054](054-customer-collaboration-grants.md)
> §9 (the shape of effective access, with the operator path among its sources)
> **Related:** [ADR 033](033-internal-permission-management.md),
> [ADR 053](053-cross-project-principals.md) §9,
> [ADR 082](082-oauth-and-oidc-server.md) §3,
> [ADR 086](086-invitations.md),
> [ADR 092](092-mcp-server.md) §4 and §8,
> [Console ADR 0004](../../apps/console/docs/adrs/0004-console-deployment-modes.md) §5,
> [#3470](https://github.com/zitadel/nextgen/issues/3470)

## Context

Zitadel's workload lives in projects: each one holds its own users, teams,
sessions, applications, sign-in configuration, releases and deployments. The
deployment's platform is the root above them and its back office. Its project
holds the hosted cloud's customer accounts, the teams that own customer
projects (ADR 054), the Console's sign-in and the platform issuer. Its
operators (ADR 075) administer every project.

The catalog already reads this way. `platform.operator` closes to
`project.admin` on every project through the implied `project.platform`
tupleset (ADR 075 §1). The API does not. It shows no platform. It presents
the platform project as one more project. And it answers some questions about
a project only to a project secret, so the people who run a project, and the
operators above them, cannot ask them.

On 2026-12-01 a person connected an MCP client to the hosted cloud as its
bootstrap admin, an operator, and had it investigate:

- **"Who is admin here?" was empty.** `listProjectMembers` lists owning teams
  and grants. An operator holds neither, so the platform project's list was
  empty, with nothing to say why.
- **The agent could not tell the platform project from a customer's.** Its
  users are every customer's account, not one customer's users.
- **An operator was refused what the check allows.** About thirty operations
  accept only a project secret, so every person is refused before the check
  runs, an operator included. Among them are `querySessions` and `getSession`,
  whose sessions record the IP and user agent each began with: the one-call
  answer to "where did this person sign in from". The agent pieced it together
  from events instead, in 19 calls.
- **A person's agent cannot find its own projects.** The `/users/me` reads,
  `listMyProjects` among them, accept only a session cookie.

Three gaps sit under those symptoms. Each is a gap in the project model, not
in the platform:

1. **Nothing below a project has relations of its own.** Every gate asks
   `viewer`, `editor` or `admin` on a project, so a session is read by
   everyone who can view its project and by nobody else, its own user
   included.
2. **Which credential an operation takes was decided operation by operation**
   (ADR 036), and recorded in `userBoundSessionOperations`, a list kept for
   another purpose (zitadel/nextgen#3538).
3. **A write to a user does not look at what the user holds.** Today the
   project-secret-only plane keeps a platform-project editor from setting an
   operator's password (the gate contract's `openCredentialTier`). That
   protects the platform project only by accident, and it fails as soon as a
   person's credential is admitted.

## Decision

### 1. The shape: a root, projects, and objects below a project

- **One permission model, per project.** Every project, the platform
  project included, has the same types, relations and gates. Nothing in the
  model names the platform project.
- **The platform enters the model at one point:** `operator from platform`
  on `project.admin`. An operator holds `admin` on every project through that
  edge, and every role closes from `admin`. Nothing else reaches across
  projects, except the cross-project grants of ADR 053.
- **The platform project is a project with back-office contents.** Its users
  are customer accounts, its teams own customer projects, and its sign-in is
  the Console's. Two rules hold for it because of those contents, and both are
  stated in project terms so they apply anywhere the same contents appear:
  - the configuration that signs people in to it is written by its admins
    only (`requirePlatformConfigurationAdmin`, Console ADR 0004 §1);
  - a write to a user is checked against what that user holds on other
    projects (§4). On the platform project that protects the customers'
    projects and the operators.
- **Objects below a project get relations of their own** when their access
  differs from their project's roles. Sessions are the first (§3). Their
  parent and their owner are implied from their own row, never stored as
  tuples.

### 2. The catalog

The seeded catalog after this ADR, in the OpenFGA form the earlier ADRs use.
The first five types are unchanged. `session` is new.

```text
type user

type team
  relations
    define member: [user]

type platform
  relations
    define operator: [user]                 # issued by configuration only (ADR 075 §4)

type project
  relations
    define platform: [platform]             # implied: the deployment's one platform
    define team: [team]                     # the owning team (ADR 054 §2)
    define admin: [user, team#member] or member from team or operator from platform
    define editor: [user, team#member] or admin
    define viewer: [user, team#member] or editor

type session
  relations
    define project: [project]               # implied: sessions.project_id
    define user: [user]                     # implied: sessions.user_id
    define reader: user or admin from project
    define revoker: user or admin from project
```

**Implied tuplesets.** A relation whose comment says "implied" holds no rows.
Its tuple is a fact about the object, read from where the object is stored:

| Tupleset | Read from | Resolved by |
|---|---|---|
| `project.platform` | the deployment: every project | SQL, the operator path (`writePlatformOperatorExists`), as today |
| `session.project` | `resource_scope_index` (`resource_kind = 'session'`), which already holds every session's project | the resolver: it asks `admin` on that project with a full Check |
| `session.user` | `sessions.user_id`, with the session's project | the resolver: it compares the caller, a user homed in the session's project, with the session's user, and asks nothing |

- **The resolver, not SQL, follows `session.project`.** A Check of
  `session#reader` becomes two questions: is the caller the session's user,
  and does the caller hold `admin` on the session's project. The second is
  the Check the gates already ask, so it already includes owning teams,
  grants, team grants and the operator path. Nothing in
  `writePlatformOperatorExists` changes: its edge filter takes only tupleset
  `platform`, so the session's edges never match it.
- **Nothing writes a session tuple.** `ValidateAssignment` refuses any
  assignment whose `object_type` is `session`, as it refuses a malformed
  platform one (`ErrPlatformAssignmentShape`). A relation that only the row
  decides cannot be granted around the row.
- **Lists need no new predicate.** `querySessions` gates project-wide on
  `admin`: an admin's list is every session of the project, and anyone else
  is refused. A person lists their own sessions with `listMySessions` (§6),
  whose filter is `user_id`, not a resolver predicate. `resource_scope_index`
  gains no column.
- **Migrations, one per dialect** (Postgres, SQLite, Spanner, each at its
  next number), additive like `platform_operator`:
  - `authz_relations`: `(session, project)`, `(session, user)`,
    `(session, reader)`, `(session, revoker)`;
  - `authz_relation_references`: `session.project → project`,
    `session.user → user`;
  - `authz_expression_edges`, for each of `reader` and `revoker`: a
    `computed_userset` on `session.user` at position 0, and a
    `tuple_to_userset` with source `project.admin` and tupleset
    `session.project` at position 1;
  - `authz_relation_closure`: the reflexive rows. No existing closure
    changes.
  - The `Down` deletes exactly these rows, as `platform_operator`'s does.
- **The compiler and the oracle learn the implied set.** `domain` gains
  `AuthzImpliedTuplesets`, `{project.platform, session.project, session.user}`.
  The compiler refuses an implied tupleset that is not in that set, so a new
  one is a decision. The oracle (`resolver/oracle.go`) mirrors the resolver
  for `session`, and its property tests cover the session's user, a
  project admin, an operator, a viewer and a stranger.

### 3. Sessions

Decided on 2026-12-02. A session is read and revoked by its own user, by an
administrator of its project ("a project owner" means `admin`), and by
operators. Viewers and editors no longer read sessions.

| Operation | Today | After |
|---|---|---|
| `getSession` | `viewer` on the project, project secret only | `session#reader` |
| `revokeSession` | `admin` on the project, project secret only | `session#revoker` |
| `querySessions` | `viewer` on the project, project secret only | `admin` on the project |
| `listMySessions` (new, §6) | none | the caller's own sessions |

- `admin from project` includes the owning team's members (ADR 054 §3),
  everyone granted `admin`, and the operators. A project secret holds
  `project.admin`, so nothing changes for it.
- On the platform project, a customer reads and ends their own Console
  sessions. An admin of the platform project reads every customer's, and an
  admin of a workload project reads that project's sessions. That is the
  "owners and operators" rule, stated per project.
- A session read never answers the session's token. `getSession` and
  `querySessions` keep no `x-zitadel-returns-secret`, and a test holds it
  (§5).
- The permission catalog's `project_viewer` bundle drops `session.read`.

### 4. Writes to a user are checked against what the user holds

Decided on 2026-12-02: an administrator of the user's project, or an
operator, may set another person's password. The draft added that only an
operator sets an operator's password. This section states that rule as a
property of every project.

**The rule.** A write that can take over or lock out a user needs `admin` on
the user's project, and the caller must cover the target. The caller covers
the target when, for every role the target holds on any project, the caller
holds at least that role there, and, when the target holds
`platform.operator`, the caller holds it too.

- **Where it applies:**
  - the credential tier: `setUserPassword`, `createUserPasskeyRegistration`,
    `completeUserPasskeyRegistration`, and any later factor reset
    (`credentialTierPath`);
  - `deleteUser` (lockout);
  - `updateUser` when it changes an attribute a sign-in identifies by (the
    email or the username). The catalog's `user.write` row already warns that
    an editor changing identifiers is safe only while no sign-in trusts the
    email alone. This closes that before `magic_link` or `otp` arrive, rather
    than after.
- **How it is computed.** The target's roles are what `listMyProjects` would
  answer for the target: their direct grants, their team grants and their
  owning-team memberships, with the role each gives. The caller must hold at
  least that role on each of those projects. Each is one `CheckProjects`
  call, which is already one statement for the grants and at most one for
  the operator path.
- **It is a later check, not a relation.** "Holds everything the target
  holds" compares two principals' whole grant sets, which no OpenFGA relation
  expresses. It runs after the gate, like `requirePlatformConfigurationAdmin`,
  and its rows go in `authz_later_checks_internal_test.go`. A refusal answers
  the operation's `permission_denied`.
- **What it does on each kind of project:**
  - On a workload project, whose users hold no role elsewhere, it is just
    `admin`.
  - On the platform project, a customer account holds `admin` on the
    customer's projects, so only someone who also holds that, an operator in
    practice, may take the account over. An admin of the platform project
    cannot. This is ADR 053 §9 enforced at the write.
  - It answers the draft's second open question ("how is 'the user holds
    operator' checked"): the operator is one of the roles covered.
- **`openCredentialTier` closes.** The three credential-tier rows move to
  `admin`. `TestCredentialTierOperationsRefuseTheSessionCookie` becomes a test
  that every credential-tier operation asks `admin` and runs the cover check,
  whichever of a project secret, a Console cookie or a person's token calls
  it. After that, the cookie may call them too.

### 5. Which credential an operation takes: one rule

ADR 036 split the planes. This replaces the per-operation list with a rule
the spec carries and a test holds.

| Class | Marked by | Project secret | Console session | Person's token | Through the MCP endpoint |
|---|---|---|---|---|---|
| Application sign-in | `x-zitadel-plane: app` | yes | no | no | no |
| Read | `GET`, or `x-zitadel-read-only` | yes | yes | yes, with the scope it names | yes |
| Write | everything else | yes | yes | yes, with the scope it names | yes, destructive ones ask first |
| Takes a secret | `x-zitadel-takes-secret` (new) | yes | yes | yes | no |
| Returns a credential | `x-zitadel-returns-secret` | yes | `createInvitation` only, as today | a pinned first-party client only (§8) | no |
| Proves possession | `getProjectClaimStatus` (ADR 046 §3) | yes | no | no | no |
| Self | `/users/me/*` | no: a secret has no self | yes | yes | yes |
| Twin of a self read | `queryProjects` (a person uses `listMyProjects`) | yes | no | no | no |

- **The gate decides, not the plane.** Within a class that admits a person,
  their role decides through the operation's gate. An operator passes because
  the check allows them, not because the plane names them.
- **Scopes.** Every operation that admits a person's token names a scope
  (`TestEveryOperationAPersonsTokenReachesNamesAScope`). This ADR adds:
  - `session.read` and `session.delete`, which the catalog already declares;
  - `user.set_password` for the credential tier. It is the catalog's own
    split: the spec names `user.write` there today, which the catalog lists
    as drift. An agent's token then takes over no account unless it was
    issued for exactly that;
  - `platform.read` for `listPlatformOperators` (§9).
- **The tests:**
  - `TestEveryOperationTakesTheCredentialsItsClassAdmits` replaces
    `userBoundSessionOperations` as the authority. The map stays only for
    what it was made for, which operations skip an anonymous building cookie.
  - zitadel/nextgen#3538's `TestAPersonsTokenReachesWhatASessionReaches`
    holds the same equality from the other side.
  - `TestNoReadAnswersASecretUnmarked` checks every read's response schema
    against `x-zitadel-returns-secret`.

What this opens, beyond §3 and §6, read by role:

| Operation | Gate | Class |
|---|---|---|
| `listIdpRevisions`, `listProjectPreviews`, `listDeploymentVariables` | `viewer` | Read |
| `publishBranding`, `publishFlowDefinition`, `publishIdp`, `publishPolicy`, `publishSchema`, `createRelease`, `buildRelease` | `editor`; `admin` on the platform project (`requirePlatformConfigurationAdmin`) | Write |
| `removeProjectPreview` | `editor` (`whyPreviewRemoval`) | Write, destructive |
| `setVariables`, `deleteVariable` | `editor` | Takes a secret |
| `setUserPassword` | `admin` and the cover check (§4) | Write, credential tier; takes a secret (the new password is in the request) |
| the passkey registrations | `admin` and the cover check (§4) | Write, credential tier |

Kept where they are, with their reasons:

- `deactivateTeam`, until #3470 decides who manages an owning team (§7).
- `publishApplication`, `createProjectClaim` and `createInvitation`, whose
  answers are credentials (§8).

### 6. A person's own reads take their token

- `getMyUser`, `listMyProjects`, `listMyTeams`, `getMyUserSchema`,
  `listMyPasskeys`, `listMyIdentityLinks` and `getMyPasswordState` take a
  person's token as well as their session. Each names the scope of what it
  reads: `user.read`, `project.read`, `team.read` or `schema.read`.
- **New: `listMySessions`** (`GET /users/me/sessions`, `session.read`)
  lists the caller's sessions in their home project with the IP and user
  agent each began with. It is §2's `session.user` arm as a list.
- **The MCP endpoint's instructions** tell an agent signed in as a person to
  start with `getMyUser`, then `listMyProjects`, which answers each project
  with its access (§10).

### 7. Team membership that confers a project role

#3470: `createTeamMembership` asks `admin` on the team's project, and
`createUser` with `team_id` asks `editor`. On an owning team, that lets an
admin of the platform project, or an editor through `createUser`, make
anyone an admin of a customer's project.

- **The rule is §4's, applied to the role the membership confers.** Adding a
  member to a team needs, on every project the team holds a role on (as
  owner or through a team grant), at least that role. Both operations ask
  it.
- ADR 054 §8's recovery path stays: an admin of the platform project may add
  an owner to an owning team that has no active member. That is the one
  exception, it is logged with `authorization.path`, and an operator may
  always add one.
- `deactivateTeam` takes a person's credential once this rule lands, under
  the same check, since deactivating an owning team ends its owners' access.

### 8. Credentials in an answer go only to pinned first-party clients

Today no person's token reaches an operation whose answer is a credential:
`publishApplication` (a client secret), `createProjectClaim` (a link that
hands over a project) or `createInvitation` (a link that gives a role). An
outside app such as Claude may hold the token, and a secret in a model's
context can leak. The CLI signs in as a person (ADR 036, amendment of
2026-11-25), and its claim flow calls `createProjectClaim`
(`apps/cli/src/lib/claim/`).

**Recommendation:** these take a person's token only when the token was
issued to a client the deployment's configuration names as first-party, and
never through the MCP endpoint.

- **First-party is declared by configuration, not by the client's
  document.**
  - A client metadata document can never claim it: `ParseClientDocument`
    builds the client without `first_party`.
  - A stored application can. `first_party` is a field of its client
    document, written by `publishApplication`, which on the platform project
    an admin of the platform project may call. An admin of the platform
    project is not deployment-wide (ADR 053 §9), so the document's flag
    cannot be what admits a credential.
  - So the server reads a new `oauth.first_party_clients` list from its
    configuration: client ids of the platform issuer, the CLI's among them.
    The document's `first_party` keeps its one meaning, consent is skipped
    (ADR 082 §3).
- **The check reads the token's `client_id`.** The token records it
  (`actor.ClientID` already names it on events). A token issued to the
  endpoint's audience never qualifies (`issuedFor`), so an MCP client is
  refused even when its client id is listed.
- **Why not keep these on a project secret:** the CLI would need a project
  secret to claim a project, which is the credential the claim flow exists
  to avoid handing a person.

### 9. The platform as a resource

Decided on 2026-12-02.

- **`getPlatform`** (`GET /platform`) answers the platform project's
  `project_id` and, when OAuth is on, the platform issuer, as the Console's
  runtime document already does. Any authenticated caller may read it. A
  deployment without a platform project answers `404`.
- **`listPlatformOperators`** (`GET /platform/operators`) lists the users who
  hold `operator`, each with when the assignment was made and its grantor
  (`config`, ADR 075 §4).
  - Its gate is `operator` on the platform. Only operators read it. An admin
    of the platform project does not.
  - Its scope is `platform.read`, which no project secret holds, since no
    secret reaches the operator path.
  - There is no write. Issuing operators stays configuration.
- **A project says what it is.** The project resource gains `kind`:
  `platform` for the platform project, `standard` for any other. It shows to
  whoever may read that project.
- **`listProjectMembers` keeps its meaning:** roles held on one project. On
  the platform project, its description and its agent note point to
  `listPlatformOperators`.

### 10. Effective access: how a person holds a project

ADR 054 §9 and Console ADR 0004 §5 planned this. ADR 075 §6 rejected a
capability read ("am I an operator"). This is per project, read from the
check, and is not that read.

```json
{
  "project_id": "proj_…",
  "kind": "standard",
  "access": {
    "role": "admin",
    "sources": [
      { "kind": "owning_team", "team_id": "team_…", "role": "admin" },
      { "kind": "grant", "grant_id": "grant_…", "role": "editor" },
      { "kind": "team_grant", "team_id": "team_…", "grant_id": "grant_…", "role": "viewer" },
      { "kind": "platform_operator", "role": "admin" }
    ]
  }
}
```

- **Where it appears:** `getProject` and every item of `listMyProjects`.
  `access` is the caller's, never anyone else's.
- **`role`** is `StrongestProjectRole`.
- **`sources`** lists every path that grants a role, not only the first one
  that allowed. The resolver today stops at the first allow (`CheckPath`), so
  this needs one more statement: the caller's active assignments that close
  to a project role, plus the operator path.
- **What it answers:**
  - An agent learns it runs the deployment from a `platform_operator` source
    on any project.
  - "Who is admin here", for an operator on the platform project, becomes
    `listProjectMembers` (empty, with its note) plus `listPlatformOperators`.
- **The Console replaces its probe.** `readPlatformAccess`
  (`apps/console/src/features/platform/access.ts`) reads
  `GET /projects/{platform_project_id}` and treats `403` or `404` as "not
  yours". It reads `access.role` from the same response instead, and a person
  without access still gets the `404`. Each surface still derives itself from
  its own target (ADR 054 §10). No screen branches on `platform_operator`.

### 11. Where the records disagree, and which wins

| Topic | Permission catalog | Gate contract (`authz_contract_internal_test.go`) | This ADR |
|---|---|---|---|
| Session reads | `project_viewer` bundle holds `session.read` | `QuerySessions`, `GetSession` ask `viewer` | **Decision wins.** `admin` or the session's user; the catalog and the contract both change. |
| Setting a password | `user.set_password` is admin-only and credential-tier (lines 85, 178) | asks `editor`, marked `openCredentialTier` | **The catalog wins**, plus the cover check (§4); `open` is removed. |
| Passkey registration for another user | under `user.set_password` | asks `editor`, marked `openCredentialTier` | Same as setting a password. |
| A password's scope | `user.set_password` | the spec names `user.write` (catalog drift note) | **The catalog wins**: the scope becomes `user.set_password`. |
| Changing a user's identifiers | `user.write` at `editor`, safe only until email-trusting sign-in | `UpdateUser` asks `editor` | `editor` stays; the cover check (§4) applies to identifier changes. |
| Removing a preview | write never implies delete (line 53) | asks `editor`, `whyPreviewRemoval`, marked `openWriteIsNotDelete` | **The contract wins** for previews: removing one ends a preview early and keeps its history. The `open` note stays for `deleteVariable` and `revokeRelease`, which this ADR does not decide. |
| Invitation reads | folded into `team_membership.read`, which viewers hold | ADR 086 asks `admin`, marked `openInvitationRead` | Not decided here. A person's token keeps ADR 086's `admin`. |
| Operators as a role on the platform project | `platform.operator` is not a role on the platform project (line 246) | — | Unchanged: `listPlatformOperators` gates on `platform#operator`, not on `project#admin`. |
| A capability read for operators | — | — | ADR 075 §6 stands for "am I an operator". Effective access per project (§10) amends its "no listing" with `listPlatformOperators`. |

### 12. Sequence

1. **§6:** a person's own reads take their token, and `listMySessions`. This
   changes nobody's access to anyone else.
2. **§2 and §3:** the session type in all three dialects, the resolver and
   oracle, then the session gates, each with its contract row.
3. **§4 and §7:** the cover check, the credential tier at `admin`, and #3470.
   This must land before any credential-tier operation admits a person.
4. **§5:** the class rule and its tests, then the reads and the CLI's writes
   it opens, with `x-zitadel-takes-secret`.
5. **§9 and §10:** the platform resource, `kind`, and effective access; the
   Console drops its probe.
6. **§8,** once the user answers its question.

## Escalation paths, and how this closes each

| # | Path | Today | Closed by |
|---|---|---|---|
| 1 | An admin of the platform project acts deployment-wide | Kept apart by the catalog (ADR 075 §1); nothing lists who is an operator | `platform#operator` stays the only cross-project relation; `listPlatformOperators` gates on it (§9) |
| 2 | An admin or editor of the platform project sets a customer's or an operator's password, or registers a passkey for them | Only the project-secret plane prevents it (`openCredentialTier`) | `admin` plus the cover check (§4); the test holds every credential-tier operation, whichever credential calls it |
| 3 | An editor changes an operator's or a customer's email, then signs in by email | Safe only while no sign-in trusts the email alone (catalog `user.write`) | The cover check on identifier changes (§4) |
| 4 | An admin of the platform project deletes or deactivates an operator's user (lockout) | `deleteUser` asks `admin` | The cover check on `deleteUser` (§4) |
| 5 | An admin of the platform project adds a member to a customer's owning team | Open (#3470): `createTeamMembership` asks `admin`, `createUser` with `team_id` asks `editor` | The membership must not confer more than the caller holds (§7); ADR 054 §8 recovery is the one exception |
| 6 | A viewer reads every session's IP, user agent and `metadata` | The catalog's viewer bundle | `session#reader` (§3) |
| 7 | Someone grants themselves `session#reader` on another user's session | Not possible yet: no session type | `ValidateAssignment` refuses every `session` assignment (§2) |
| 8 | A credential lands in an outside app's context | No person's token reaches one (#3538) | Pinned first-party clients only, never through the MCP endpoint (§8) |
| 9 | An admin of the platform project marks an application `first_party` to get §8's credentials | — | First-party for credentials is configuration (`oauth.first_party_clients`), not the document's flag (§8) |
| 10 | An agent's token publishes sign-in configuration for the whole cloud | Not possible: only a project secret publishes | `requirePlatformConfigurationAdmin` on the platform project; a release still needs a separate deployment, which asks the person first (§5) |
| 11 | A variable's secret value, or a password being set, passes through a model's context | Both writes are project-secret-only | `x-zitadel-takes-secret` keeps `setVariables`, `deleteVariable` and `setUserPassword` out of MCP tools (§5) |
| 12 | A team secret (`sk_team_`) reaches sessions | — | `session.*` stays off the `sk_team_` allowlist; its Checks answer `NotFound` |

## Consequences

### Positive

- One model per project. The platform adds one edge and one listing, so what
  holds for a customer's project holds for the platform project and the other
  way round.
- An agent signed in as a person finds its projects, how it holds each one,
  who runs the deployment, and where a person signed in, each in one call.
- Account takeover is closed by a rule about what the target holds, not by
  which credential plane the caller used.
- Which credential an operation takes is a class in the spec, held by tests.

### Negative / Risks

- `session` is the catalog's first type below a project, and the resolver
  learns two implied tuplesets. The oracle and its property tests must grow
  with it.
- The cover check adds one `CheckProjects` per write to a user. It is cheap
  on a workload project and proportional to a customer's projects on the
  platform project.
- Viewers lose session reads, and editors lose `setUserPassword`.
- About twenty-five operations change their security in the spec. The SDKs,
  the API mock and the CLI follow.
- A person's token, held by an agent, may publish configuration and build
  releases. Serving one stays a deployment, which the MCP endpoint asks
  before.

## Open questions for the user

1. **Credentials for the CLI (§8).** Accept "pinned first-party clients,
   never through MCP" for `publishApplication` and `createProjectClaim`? The
   alternative is to leave both with a project secret, which keeps the CLI's
   claim flow on a secret.
2. **`createInvitation` under §8.** A Console session takes it today. Should a
   pinned first-party client's token take it too, so that `zitadel` can
   invite, or should it stay with the Console?
3. **The cover check's reach (§4).** Apply it to every project, as proposed,
   or only where the target holds roles elsewhere, which is the platform
   project today? Proposed: everywhere, because it costs nothing on a
   workload project and protects any later cross-project grant (ADR 053).
4. **Effective access shows every source (§10).** Show all of them, including
   a viewer grant under an admin owning-team membership, or only the ones
   that give the strongest role? Proposed: all, so an agent can explain why
   access stays after one source is removed.

## Rejected alternatives

### Taking the platform out of the project machinery

A platform stored apart from projects would need its own users, teams,
sign-in, issuer and release. The project machinery provides each one, and
the API can present the platform as its own resource without moving it.

### Rules that name the platform project

"Only an operator sets an operator's password", or "an admin of the platform
project may not touch customer accounts", would each be an exception keyed on
the platform project. The cover check (§4) gives the same answer there and
the right one on every other project.

### Listing operators as members of every project

Every customer would see the deployment's staff in their member list. ADR
075 §5 shows customers what operators change, not who could.

### An "am I an operator" read

It would be the capability read ADR 075 rejected, and the Console would
branch on it, which ADR 054 §10 forbids. Effective access with its sources
answers the same question per project, from the check.

### Letting operators alone past the credential plane

Admitting an operator's credential on the project-secret-only operations,
and no one else's, makes operators a special case of a question every person
asks. Opening them by class and letting the gate decide gives operators the
same result through the same path.

### Session tuples written at sign-in

They would double every sign-in's writes, and could disagree with the
session they describe (ADR 033 §2). The session's row already says whose it
is and where it lives.

### Keeping session reads at `viewer`

It shows every viewer the IP, user agent and `metadata` of everyone's
sessions, and still leaves a person unable to read their own.

### Trusting the application document's `first_party` for credentials

An admin of the platform project writes that document (§8, path 9). The flag
keeps its one meaning, consent.

## Documentation impact

- ADR 075 §6: the operator listing is §9 of this ADR; operators appear as an
  effective-access source (§10).
- ADR 054 §9: the effective-access shape; §8: the cover rule for
  owning-team membership (§7).
- ADR 036: the credential classes (§5) replace the per-operation list.
- `docs/design/api/system-permission-catalog.md`: the `session` type,
  `session.read` out of `project_viewer`, `user.set_password` as the spec's
  scope, `platform.read`, and the cover check under the credential tier.
- `apps/api/api/openapi/AGENTS.md`: `x-zitadel-takes-secret` and the class
  rule.
- `apps/api/internal/storage/AGENTS.md`: implied tuplesets are never
  assignments.
- The API reference and the agent notes (ADR 092 §3) for the new and changed
  operations; the MCP endpoint's instructions (§6).
- The CLI's commands, `zitadel login` publishing, and `SKILL.md`.
- `apps/docs/content/docs/guides/investigate-with-events.mdx`: where a person
  signed in, from `listMySessions` and `querySessions`.
