# ADR 034: Customers' Permissions on OpenFGA, Inside Zitadel

> **Status:** Proposed
> **Date:** 2026-12-30
> **Replaces:** the first version of this record (2026-07-09, the app-group
> catalog). Nothing of it was offered to customers, and it is in git's history.
> **Context:** Who may do what in an app that a customer builds on Zitadel:
> where that is stored, how the app asks, and what an access token says.
> **Amends:** [ADR 032](032-permission-catalogs.md) (customers' permissions
> leave its engine), [ADR 082](082-oauth-and-oidc-server.md) §6, §7, §11 and
> Non-goals (an access token carries a team and roles),
> [ADR 099](099-roles-at-every-level.md) §5 (a customer project's teams have
> roles)
> **Related:** [ADR 024](024-user-team-lifecycle-ownership.md),
> [ADR 033](033-internal-permission-management.md),
> [ADR 036](036-api-credential-planes.md),
> [ADR 037](037-token-lifecycle.md),
> [ADR 060](060-session-team-lifecycle-join.md),
> [ADR 102](102-team-connections.md)

## Context

Acme builds a to-do app and signs people in with Zitadel. The company Globex
uses that app, so Globex is a team in Acme's project. At Globex, Maya may
delete lists and Ben may only read them.

- **Zitadel knows the team and nothing about Maya and Ben.** ADR 099 §5 gives
  no roles on a customer project's team, so every app with teams builds a
  table of roles of its own. Zitadel v4 has
  [project roles](https://zitadel.com/docs/guides/integrate/retrieve-user-roles)
  for this, and its tokens list them.
- **Roles are not enough for single things.** Maya shares one list with Ben,
  or puts it into a folder that the whole team may edit.
- **ADR 032's engine is too small for customers.** The first version of this
  record had customers write their rules for that engine. It refuses "and",
  "but not", "everyone", conditions such as an end date, and a list that takes
  its permissions from a folder.
- **AuthZEN only asks.** The
  [AuthZEN Authorization API 1.0](https://openid.net/specs/authorization-api-1_0-final.html)
  is a final standard since January 2026, for gateways and other programs that
  ask before they let a request through. A question names a person, an action,
  a thing and the circumstances. The standard has no way to store who may do
  what, or to say what a role allows.
- **[OpenFGA](https://openfga.dev)'s API does both,** with SDKs for five
  languages. Its engine is a
  [Go library](https://pkg.go.dev/github.com/openfga/openfga/pkg/server) under
  Apache 2.0, so it can run inside our server. Then there is no second server,
  and no copy of the teams that can lag. That copy is why ADR 032 rejected
  OpenFGA as a sidecar.

The owner decided on 2026-12-30:

- **OpenFGA's engine and its API go inside Zitadel,** for customers'
  permissions. Zitadel's own permissions stay on ADR 032's engine.
- **Teams of a customer project have roles:** `admin`, `editor` and `viewer`
  to start with, and names the app adds.
- **The access token carries them:** one team per token, and the person's
  roles there. A role that is taken away counts for up to five more minutes.

None of this is in the server yet. The numbers below come from a test program
with OpenFGA 1.23.1 inside, on PostgreSQL 16 and on SQLite, on one machine.
They are not a load test.

## Decision

### 1. One store per project, three ways in

| Way in | Who uses it | For what |
|---|---|---|
| **OpenFGA's API**, at `/projects/{project_id}/openfga/…` with OpenFGA's own paths behind it | the app's backend, with the project secret as its bearer token | giving and taking roles, sharing one thing, listing what a person may see, asking |
| **AuthZEN**, at `POST /projects/{project_id}/access/v1/evaluation` and `/evaluations` | an MCP server or a gateway, with the ID and secret of a first-party client | asking one question or several |
| **The access token** (§6) | an API that receives one | reading the team and the roles without asking |

- The store holds single facts, such as "Maya is admin of Globex"
  (`team:team_…#admin@user:user_…`) or "Ben may edit list 7"
  (`list:7#can_edit@user:user_…`). Lists and other data of the app stay in the
  app.
- OpenFGA's API keeps OpenFGA's contract, so its SDKs run unchanged. Our
  OpenAPI file does not describe it.
- `GET /.well-known/authzen-configuration` followed by the issuer's path says
  where to ask over AuthZEN. `policy_decision_point` is the issuer, and an app
  that passes on the issuer's other well-known documents passes this one on
  too.
- Over AuthZEN, a no is `200` with `"decision": false`. A thing or an action
  that the project does not know is a no too, with the reason in `context`.
- An AuthZEN question is about a `user`, a `client` or an `identity`. The last
  one can be either, and an ID that starts with `user_` is a person's.
- The browser calls neither API ([ADR 036](036-api-credential-planes.md)). A
  client that may ask can find out every role and share of the project, one
  question at a time, so a third-party client may not ask.
- The platform project has no store, and its tokens carry no roles. ADR 099's
  roles are checked on every call.

### 2. The engine is a library, and it only reads

- OpenFGA's server package runs inside our process and uses our database, with
  tables of its own.
- **It has database connections of its own, and they are read-only.** A long
  list then takes no connection away from a sign-in. While 32 people asked for
  a list of 1,000 at once, the reads of a sign-in took 105 ms on shared
  connections and 6 ms when the engine had its own.
- **Each of its reads is taken completely before the first row is handed
  out,** up to a limit of rows, and an error above it. For "and" the engine
  opens the reads of both sides at once and holds a connection for each. Our
  hosted server has four connections per instance, and four such questions at
  once never got an answer.
- **A list that ran into the engine's limit of three seconds is an error.**
  OpenFGA answers with what it has found by then and does not say so.
- **Its caches stay off.** Two of the wrong answers in §8 happen only with a
  cache.

### 3. Zitadel writes every fact

- OpenFGA's own write is replaced. Ours stores the fact, OpenFGA's record of
  the change, and our event with who did it, in one transaction.
- **Who is in a team is a fact too.** Every statement that changes a
  membership changes the engine's row in the same transaction, and only when
  it changed our own row. Only an `active` membership counts
  ([ADR 024](024-user-team-lifecycle-ownership.md)). Before the rule about our
  own row, 19 of 2,000 people who joined and left at the same moment kept the
  team's shares. With it, none of 7,500 did.
- **A person gets a role on a team only while they are in it.** The write
  locks the membership and refuses the role when there is none. Leaving the
  team removes everything the person was given on it, in the same transaction.
- These transactions ask for the isolation level "read committed" by name. On
  "repeatable read" a role can outlive a leave at the same moment.
- Deleting a person or a team deletes their facts and the record of the
  changes. A deleted project's go with its other rows in the `projects.purge`
  job. OpenFGA itself only marks a store as deleted.

### 4. What OpenFGA's API does not do here

| Left out or refused | Because |
|---|---|
| Creating, listing and deleting stores | A project has exactly one. Its store ID is kept beside the project's ID, since OpenFGA's SDKs accept only a ULID. |
| Writing the model, and storing test questions ("assertions") | The model comes from the permissions file (§5). |
| `streamed-list-objects` | OpenFGA's HTTP layer cannot stream from an engine in the same process. |
| `member` of a `team` in a write or a delete | Who is in a team changes only through Zitadel's team operations. |
| A fact about a team, sent along with a question | It would make anyone a member or an admin for that question. |

### 5. The permissions file

`.zitadel/permissions.fga` says what each role may do and what can be shared,
in OpenFGA's own language, all of it. A project without the file runs on this
one:

```text
model
  schema 1.1

type user

type team
  relations
    define member: [user]
    define admin: [user]
    define editor: [user] or admin
    define viewer: [user] or editor
```

Acme adds one line to `team` and one type of its own:

```text
    define can_delete_lists: admin

type list
  relations
    define can_edit: [user, team#member]
```

- `user`, `client` and `team` carry Zitadel's IDs. Every other type is the
  app's, with the app's IDs.
- OpenFGA's own parser reads the file. A deploy refuses what OpenFGA refuses,
  and also:

| Refused | Because |
|---|---|
| `member` on `team` as anything but `[user]` | Only Zitadel says who is in a team. |
| A role on `team` for a type `identity` of the app's own | An AuthZEN question may use that word for a person (§1), so the role would get past the check for membership in §3. |
| A role on a team after "but not", also through another name | Leaving the team removes the role, and would lift the block. A block list belongs on a type of the app's own. |

### 6. Roles in the access token

```json
{ "sub": "user_maya", "team_id": "team_globex", "roles": ["admin", "editor", "viewer"] }
```

- **A role** is every name on `team` that a person can be given directly,
  except `member`. The app may change the first three and add its own, such as
  `billing`. `can_delete_lists` above is none.
- **These roles give nothing in Zitadel.** They share their names with
  ADR 099's roles, which belong to the platform's teams and live in another
  store. A mistake in a permissions file makes nobody an admin of the project.
- **`roles` also lists the roles that a role includes,** so an app compares
  one name. The claim's name is
  [RFC 9068's](https://www.rfc-editor.org/rfc/rfc9068#section-2.2.3.1), and the
  server-side libraries of
  [#4298](https://github.com/zitadel/nextgen/pull/4298) read both claims.
  Single shares are never in the token.
- **One team per token.** The app names it with the scope `team:<id>`, which
  is also the Team context that ADR 102 leaves open for the authorization
  endpoint. Without that scope it is the person's only team, or the one they
  pick at sign-in. For a team the person is not in, the request ends with
  `access_denied`. A person without a team gets a token without both claims.
- **The team belongs to the grant, not to the session.** A session still
  carries no team (ADR 060). Another team is another authorization request,
  which shows no page while the session lives. A refresh reads the roles again
  and never changes the team. Once the person has left the team, a refresh is
  refused, so a token never changes from one team to none.
- **A role that is taken away counts until the token expires,** at most five
  minutes. An app that cannot wait asks instead (§1).
- **An app on our own SDKs has no such token.** Its session token is opaque
  and checked at our server (ADR 037). It reads the roles where it reads the
  person's teams: `listMyTeams` and `listUserTeams` name the role on each of
  the platform's teams today, and will name the `roles` on each team of a
  customer project. They are current at every read.
- **Only the server sets both claims.** Claim rules and the claims hook cannot
  (ADR 082 §6).

An app without teams gets neither claim. It defines a type of its own, for
example `type app` with a `moderator`, and asks.

### 7. What stays on ADR 032's engine

Zitadel's own permissions: who may change a project, a team or a user. They
filter our lists inside one SQL query, which OpenFGA cannot do. OpenFGA's
engine is not asked for them, and its tables hold none of them.

### 8. We follow OpenFGA's releases

- Six of its releases in 2026 fixed a wrong answer. With the caches off and
  without `streamed-list-objects`, three of them would have been ours too:
  1.11.3, 1.14.0 and 1.20.0. Such a fix ships like a security fix of our own.
- The interface that §2 and §3 build on changed in 1.23.0, so an update can
  need work. OpenFGA's own tests for a storage run against ours on every
  update.

### 9. Order of work

1. The engine, OpenFGA's API and the permissions file.
2. Roles in the token, the choice of a team at sign-in, and `roles` in the
   team lists. Until then the libraries of #4298 refuse every call that needs
   a role.
3. The AuthZEN endpoint, together with tokens and scopes for a customer's own
   MCP server and with service logins.
4. Roles and shares in the Console, and a role that comes with an invitation
   to a team.

## Consequences

### Positive

- Customers get OpenFGA's whole language and its SDKs from the first day.
  They run no second server and copy no teams.
- "Is she an admin of Globex?" needs no call.
- A gateway or an MCP server that speaks AuthZEN can ask Zitadel directly.
- When a person leaves a team, their roles there and the team's shares end in
  the same transaction, without the app doing anything.

### Negative / Risks

- **We run two engines,** each with its own limits, tests and faults.
- **We carry an engine that others write.** Its fixes have to ship quickly,
  and an update can break the place where it joins our teams. That place is
  easy to get wrong: the first two versions of the test program each gave a
  wrong yes.
- **Facts about the app's own things are as fresh as the app writes them.**
  What ADR 032 says about copies holds for a list that the app deletes without
  telling us.
- Each instance opens more database connections, and the server's binary grows
  from 85 to 93 MB.

## Rejected alternatives

### ADR 032's engine for customers too

The first version of this record. We would build "and", "but not", "everyone",
conditions and folders ourselves. Putting OpenFGA's API in front of it saves
the SDKs, but then the API promises a language that the engine does not have.

### Calls of our own, and no OpenFGA API

The least work now. But apps would store permissions through SDKs that only we
write, in a shape that nobody knows.

### OpenFGA as a second server

ADR 032's reason stands: its copy of the teams lags, most of all when somebody
leaves.

### Letting the engine read our team table

The first version of the test program did. It hid every fact on a team about a
person who is not in it. A block on such a person was hidden too, so they got
in.

### The rule for members in the permissions file

`define admin: [user] and member` needs no check when a role is written. But a
list of 500 things then took 3,513 statements instead of 15.

### Zitadel's own permissions on OpenFGA too

One engine again. But they work today, and lists would lose the filter in SQL.

## Open questions

1. **Which claims a token carries when a client acts for a person.** Until
   this is decided, a token for a third-party client carries neither `team_id`
   nor `roles`. A role says what the person may do, and only the scope says
   what the client may do. So with the roles in the token, one forgotten scope
   lets an agent do everything the person can. Without them, a tool of a
   customer's MCP server that asks for a role refuses every agent. On Zitadel's
   own API an acting principal never gets a copy of the person's permissions
   ([ADR 033 §3](033-internal-permission-management.md#3-delegation)).
2. **How much is free,** and the limit for facts and questions per project.
3. **The limit of rows for one read** (§2). At 20,000, "who may see this" is an
   error for a bigger team. Reading in pages would need no limit and is not
   tried.
4. **Whether ID tokens and userinfo carry the two claims too.** An app that
   reads its access token needs neither.
5. **The [draft for MCP tools](https://openid.github.io/authzen/authzen-coaz-mcp-binding-1_0.html)**
   lets a server ask about every call, such as `tools/call` on a `tool`. A
   permissions file that says nothing about tools would refuse them all (§1).
   Step 3 decides what the answer is.

Answered since 2026-11-25: a client can be given a role or a share, when the
permissions file allows `client` there. The first file gives roles to people
only.

## Documentation impact

- With this record: ADR 032, 082 and 099 get their amendments, and the
  [glossary](../design/glossary.md), [`authz.md`](../design/api/authz.md) and
  [`permission-storage.md`](../design/api/permission-storage.md) follow.
- Later: the noun `app_group` has no use left. It is still in the glossary, the
  resource map, the credentials page and the system permission catalog, and
  `catalog_kind` in the database allows it. Issues
  [#419](https://github.com/zitadel/nextgen/issues/419),
  [#424](https://github.com/zitadel/nextgen/issues/424),
  [#425](https://github.com/zitadel/nextgen/issues/425),
  [#427](https://github.com/zitadel/nextgen/issues/427) and
  [#428](https://github.com/zitadel/nextgen/issues/428) describe the app-group
  catalog.
