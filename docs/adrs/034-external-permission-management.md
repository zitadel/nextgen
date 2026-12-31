# ADR 034: Customers' Permissions on OpenFGA, Inside Zitadel

> **Status:** Proposed
> **Date:** 2026-12-30
> **Replaces:** the first version of this record (2026-07-09, the app-group
> catalog). Nothing of it was offered to customers, and it is in git's history.
> **Context:** Who may do what in an app that a customer builds on Zitadel:
> where that is stored, how the app asks, and what an access token says.
> **Amends:** [ADR 032](032-permission-catalogs.md) (customers' permissions
> leave its engine), [ADR 082](082-oauth-and-oidc-server.md) §5, §6, §7, §10,
> §11 and Non-goals (an access token for one of the project's own clients
> carries a team and roles),
> [ADR 099](099-roles-at-every-level.md) §5 (a customer project's teams have
> roles)
> **Related:** [ADR 024](024-user-team-lifecycle-ownership.md),
> [ADR 033](033-internal-permission-management.md),
> [ADR 036](036-api-credential-planes.md),
> [ADR 037](037-token-lifecycle.md),
> [ADR 060](060-session-team-lifecycle-join.md),
> [ADR 068](068-project-is-the-data-boundary.md),
> [ADR 081](081-customer-hosted-login-and-oidc-provider.md),
> [ADR 102](102-team-connections.md),
> [ADR 103](103-sign-in-calls-for-an-app-drawn-login.md)

## Context

Acme builds a to-do app and signs people in with Zitadel. The company Globex
uses that app, so Globex is a team in Acme's project. At Globex, Maya may
delete lists and Ben may only read them.

- **Zitadel knows that Maya and Ben are in Globex, and not what each may do
  there.** ADR 099 §5 gives no roles on a customer project's team, so every
  app with teams builds a table of roles of its own. Zitadel v4 has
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

And on 2026-12-31:

- **Only for the project's own clients.** The token of somebody else's client,
  such as Claude or ChatGPT, carries scopes, and neither a team nor a role.

None of this is in the server yet. The numbers below come from a test program
with OpenFGA 1.23.1 inside, on PostgreSQL 16 and on SQLite, on one machine.
They are not a load test.

## Decision

### 1. One store per project, three ways in

| Way in | Who uses it | For what |
|---|---|---|
| **OpenFGA's API**, at `/api/v1/projects/{project_id}/openfga/…` with OpenFGA's own paths behind it | the app's backend, with the project secret as its bearer token | giving and taking roles, sharing one thing, listing what a person may see, asking |
| **AuthZEN**, at `POST /api/v1/projects/{project_id}/access/v1/evaluation` and `/evaluations` | an MCP server or a gateway; step 2 (§9) decides with which credential | asking one question or several |
| **The access token** (§6) | an API that one of the project's own clients calls | reading the team and the roles without asking |

- The store holds single facts, such as "Maya is admin of Globex"
  (`team:team_…#admin@user:user_…`) or "Ben may edit list 7"
  (`list:7#can_edit@user:user_…`). Lists and other data of the app stay in the
  app.
- OpenFGA's API keeps OpenFGA's contract, so its SDKs run unchanged. Our
  OpenAPI file does not describe it.
- `GET /.well-known/authzen-configuration` followed by the issuer's path says
  where to ask over AuthZEN. `policy_decision_point` is the issuer. An app
  that serves the issuer from its own domain forwards this address too, like
  the issuer's other well-known addresses.
- Over AuthZEN, a no is `200` with `"decision": false`. A thing or an action
  that the project does not know is a no too, with the reason in `context`.
- An AuthZEN question is about a `user`, a `client` or an `identity`. The last
  one can be either: an ID that starts with `user_` is a person's, so no
  client ID may start with it.
- What only the app knows goes along with the question as a property of the
  thing, such as `"properties": { "owner": "user_maya" }` on a list. When the
  permissions file has a relation of that name on the type, and a person can be
  given it directly, the property counts as that fact for this one question.
  Nothing is stored, and a fact about a team is refused (§4). OpenFGA's own
  AuthZEN endpoint, which is experimental, reads properties only as values for
  conditions.
- The browser calls neither API ([ADR 036](036-api-credential-planes.md)).
  Whoever may ask can find out every role and share of the project, one
  question at a time, so a third-party client may not ask.
- The platform project has no store, and its tokens carry no roles. ADR 099's
  roles are checked on every call.

### 2. The engine is a library, and it only reads

- OpenFGA's server package runs inside our process and uses our database, with
  tables of its own.
- **It has database connections of its own, and they are read-only.** A long
  list then takes no connection away from other requests. While 32 people
  asked for a list of 1,000 at once, the three reads of a sign-in took 105 ms
  on shared connections and 6 ms when the engine had its own.
- **Our storage fetches all rows of a read before the engine sees the first,**
  and gives the connection back. Otherwise the engine holds a connection for
  as long as it walks through the rows, and for "and" it holds two at once. On
  four connections, as each instance of our hosted server has, four such
  questions at once never got an answer. A read of more than 20,000 rows is an
  error (open question 2).
- **A list that takes longer than three seconds is an error.** OpenFGA answers
  with what it has by then, and does not say so. It also ends every list at
  1,000 things without saying so. An app must not read a missing one as a no.
- **Its caches stay off.** Three of the wrong answers in §8 happen only with a
  cache.

### 3. Zitadel writes every fact

- OpenFGA's own write is replaced. Ours stores the fact, OpenFGA's record of
  the change, and our event with who did it, in one transaction.
- **Who is in a team is stored twice:** in our team table, and as a fact for
  the engine. Every statement that changes the first changes the second in the
  same transaction, and only for the rows that it really changed. Without that
  last rule, 19 of 2,000 people who joined and left at the same moment kept
  the team's shares. With it, none of 7,500 did. Only an `active` membership
  counts ([ADR 024](024-user-team-lifecycle-ownership.md)).
- **A person is given a role on a team only while they are in it.** The write
  locks the membership and refuses the role when there is none. Leaving the
  team removes everything the person was given on it, in the same transaction.
  This covers roles given to a person by name. Whether a client, or a group of
  the app's own, can have a role on a team is up to the permissions file.
- These transactions ask for the isolation level "read committed" by name. On
  "repeatable read" a role can outlive a leave at the same moment.
- Deleting a person or a team, which deactivates them first (ADR 024), deletes
  their facts and the record of the changes. A deleted project's facts are
  removed with its other rows by the `projects.purge` job. OpenFGA itself only
  marks a store as deleted. Step 2 (§9) decides about a deleted client's facts.

### 4. What OpenFGA's API does not do here

| Left out or refused | Because |
|---|---|
| Creating, listing and deleting stores | A project has exactly one. Its store ID is kept beside the project's ID, since OpenFGA's SDKs accept only a ULID. |
| Writing the rules, and storing test questions ("assertions") | The rules come from the permissions file (§5). |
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
- **Each deployment has its own version of the file, over the same facts**
  ([ADR 068](068-project-is-the-data-boundary.md)). OpenFGA keeps every
  version under an ID, and takes the newest when a call names none. With that,
  a preview would change production's answers. So our server always names one:
  the version of the deployment that serves the call (ADR 036). For a token
  that is the deployment that issues it, and for a call from a browser the one
  of the request's origin. A call without an origin, from a backend or over
  AuthZEN, gets the newest primary deployment.
- **A backend can name another version** by its ID, as
  `authorization_model_id`. A preview's backend tests its own file that way.
  A project with a second primary origin, for example for staging (ADR 081
  §10), needs it in production too. Otherwise a deploy to staging changes what
  production's backend is answered.
- OpenFGA's own parser reads the file. A deploy refuses what OpenFGA refuses,
  and also:

| Refused | Because |
|---|---|
| `member` on `team` as anything but `[user]` | Only Zitadel says who is in a team. |
| Everyone (`user:*`) on `team` | People who are not in the team would have the role. |
| A role on `team` for a type `identity` of the app's own | An AuthZEN question may use that word for a person (§1). The check in §3 looks for `user`, so such a role would count for a person who is not in the team. |
| A rule that says "but not" and then a role on a team, directly or through another name that stands for it | Leaving the team removes the role, and would lift the block. A block list belongs on a type of the app's own. |

### 6. Roles in the access token

```json
{ "sub": "user_maya", "team_id": "team_globex", "roles": ["admin", "editor", "viewer"] }
```

**What the claims say**

- **A role** is every name on `team` that a person can be given directly,
  except `member`. The app may change the first three and add its own, such as
  `billing`. `can_delete_lists` above is not a role, because nobody can be
  given it directly.
- **`roles` also lists the roles that a role includes,** so an app compares
  one name. The server asks the engine about each role, so the token says what
  AuthZEN answers for the same version of the file. A role under a condition
  that needs a value from the app is left out. If the engine fails, the token
  request fails.
- **`roles` means nothing without `team_id`.** The person can choose the team.
  Somebody who is viewer at Globex and admin of a team of their own can get a
  token that says admin, for their own team. So an API first compares `team_id`
  with the team that the list belongs to, and only then reads `roles`.
- **These roles give nothing in Zitadel.** They share their names with
  ADR 099's roles, which belong to the platform's teams and live in another
  store. A mistake in a permissions file makes nobody an admin of the project.
- `roles` is [RFC 9068's](https://www.rfc-editor.org/rfc/rfc9068#section-2.2.3.1)
  name, and the server-side libraries of
  [#4298](https://github.com/zitadel/nextgen/pull/4298) read both claims.
  Single shares are never in the token.

**Which team**

- **One team per token.** The app names it with the scope `team:<id>`. Without
  that scope it is the person's only team, or the one they pick on a step after
  sign-in. Somebody in the team without a role gets `team_id` and an empty
  `roles`. Somebody without a team gets neither claim.
- A third-party client's request has no team, and shows no such step.
- The scope is not a choice on the consent step and never a reason to show it,
  and a refresh cannot drop it. The token's `scope` names the team also when
  the person picked it.
- **The team belongs to the authorization request, not to the session,** which
  still carries no team (ADR 060). The code and a refresh grant keep it.
  Another team is another request, which needs no new sign-in. An app without
  refresh tokens gets every token from a new request, so after the first one
  it names the team itself.

| A request that | ends with |
|---|---|
| names two teams | `invalid_scope` |
| names a team the person is not an active member of, or one that does not exist | `access_denied` |
| needs the choice of a team but may show no page (`prompt=none`) | `interaction_required`, beside ADR 081's `login_required` and `consent_required` |
| names a team, and comes from a third-party client or goes to the platform's issuer | `invalid_scope` |

**How long it counts**

- **A token is not taken back.** A role that was taken away, and a team that
  the person has left, still count until the token expires. So a token that
  names a team lives for five minutes at most, also when its API or its
  application sets a longer lifetime (ADR 082 §3, §5). An app that cannot wait
  asks instead (§1).
- **The roles are read whenever a token is issued,** at the code and at every
  refresh. A refresh never changes the team, and a grant without a team stays
  without one. While the person is not an active member of the team, a refresh
  is refused with `invalid_grant`. The grant stays, and works again if they
  come back.

**Who gets the claims**

- **The project's own clients only,** which ADR 082 §3 calls first-party, with
  the authorization code grant and its refreshes. An application created
  through the API is third-party, unless the role that registers it says
  otherwise. A token that a client gets for itself carries neither claim.
- An agent that the project itself declares is one of its own clients, so its
  token carries both. There, too, a check of a role needs a scope beside it, or
  the agent may do all that the person may.
- A token that a client gets by token exchange, once that exists (ADR 082 §11),
  carries neither.
- **Only the server sets them.** Claim rules, the claims hook and a user
  property's `x-claim` cannot, also in a project without teams (ADR 082 §6).
- **An app that signs people in with our SDKs holds no access token.** It has a
  session token, which is opaque and checked at our server (ADR 037). It reads
  the roles where it reads the person's teams: `listMyTeams` and
  `listUserTeams` name the role on each of the platform's teams today and, from
  step 3 (§9), the `roles` on each team of a customer project. They are current
  at every read. A third-party client does not see them there either.
- An app without teams defines a type of its own, for example `type app` with a
  `moderator`, and asks.

**When somebody else's client calls**

Maya connects Claude to the MCP server of Acme's app. Claude's token says who
Maya is and what Maya lets Claude do. It does not say what Maya may do. So a
tool needs two answers, and both have to be yes:

| Question | Who answers |
|---|---|
| Does Maya let Claude delete lists? | the scope in the token |
| May Maya delete this list? | Zitadel (§1), asked about the list, or about the team it belongs to |

- **A tool that checks only the scope** lets Claude delete for Ben, who may
  only read.
- **A tool that only asks** lets a Claude that Maya allowed to read delete
  everything that Maya may delete.
- **A tool that wants a role from the token** refuses. So a check written for
  the project's own clients never lets somebody else's in.

All three came out this way with the Node library of #4298 (2026-12-31) in
front of the test program, and a tool that does both answered right. A library
that guards tools therefore has to insist on a scope wherever a tool asks about
the person.

The token names no team either, and the question is only yes or no:

- A tool that works on a whole team, such as "create a list", takes the team as
  an argument and puts it into its question. The app's server can read the
  person's teams (`listUserTeams`) and offer them.
- A tool that lists things gets them over OpenFGA's API.
- A token that a client got for itself names no person, so the tool asks about
  the client. The file that a project starts with gives a client nothing.

### 7. What stays on ADR 032's engine

Zitadel's own permissions: who may change a project, a team or a user. They
filter our lists inside one SQL query, which OpenFGA cannot do. OpenFGA's
engine is not asked for them, and its tables hold none of them.

### 8. We follow OpenFGA's releases

- At least eight of its releases in 2026 fixed a wrong answer, not counting its
  experimental parts. Three of the faults were in its caches, one was in
  `streamed-list-objects` and one in its storage for MySQL. The other three
  would have been ours too: 1.11.3, 1.14.0 and 1.20.0. Such a fix ships like a
  security fix of our own.
- The interface that §2 and §3 build on changed in 1.23.0, so an update can
  need work. OpenFGA's own tests for a storage run against ours on every
  update.

### 9. Order of work

1. The engine, OpenFGA's API and the permissions file.
2. The AuthZEN endpoint, together with tokens and scopes for a customer's own
   API or MCP server and with service logins. This is what a customer's MCP
   server needs before Claude can use it safely (§6).
3. Roles in the token, the choice of a team at sign-in, and `roles` in the
   team lists. Until then the libraries of #4298 refuse every call that needs
   a role.
4. Roles and shares in the Console, and a role that comes with an invitation
   to a team.

## Consequences

### Positive

- Customers get OpenFGA's whole language and its SDKs from the first day.
  They run no second server and copy no teams.
- "Is she an admin of the team in this token?" needs no call when the caller is
  one of the project's own clients.
- Somebody else's client never holds a copy of the person's roles, as an acting
  principal never does on Zitadel's own API
  ([ADR 033 §3](033-internal-permission-management.md#3-delegation)).
- A gateway or an MCP server that speaks AuthZEN can ask Zitadel directly.
- When a person leaves a team, their roles there and the team's shares end in
  the same transaction, without the app doing anything. Two things stay: a
  token that is already out, until it expires (§6), and a share given to that
  person by name (see the risks).

### Negative / Risks

- **We run two engines,** each with its own limits, tests and faults.
- **We carry an engine that others write.** Its fixes have to ship quickly,
  and an update can break the place where it joins our teams. That place is
  easy to get wrong: the first two versions of the test program each gave a
  wrong yes.
- **Facts about the app's own things are as fresh as the app writes them.**
  What ADR 032 says about copies holds for a list that the app deletes without
  telling us. And a share given to one person stays when that person leaves
  the team, because Zitadel does not know which team a list belongs to. The
  app takes such a share back itself.
- **A tool that somebody else's client calls asks Zitadel every time.** That
  costs a request, and while Zitadel does not answer, the tool refuses.
- Every token for a person in a team asks the engine about each role, so a
  slow engine slows down sign-ins too.
- An app whose users are in several teams has to name the team, or those users
  pick one at every new request. An app that never looks at roles gains nothing
  from that step. Step 3 (§9) decides whether an application can turn it off.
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

### The team and the roles in every client's token

A tool would need no request. But an API that looks at `roles` and never at the
scope would then let Claude do all that the person may. With the claims in the
token, the library of #4298 did so on 2026-12-30. Without them the same API
refuses Claude.

## Open questions

1. **How much is free,** and the limit for facts and questions per project.
2. **The limit of rows for one read** (§2). At 20,000, "who may see this" is an
   error for a bigger team. Reading in pages would need no limit and is not
   tried.
3. **Whether ID tokens and userinfo carry the two claims too,** for the
   project's own clients. An app that reads its access token needs neither.
4. **The [draft for MCP tools](https://openid.github.io/authzen/authzen-coaz-mcp-binding-1_0.html)**
   lets a server ask about every call, such as `tools/call` on a `tool`. A
   permissions file that says nothing about tools would refuse them all (§1).
   Step 2 decides what the answer is.
5. **Whether the scope `team:<id>` also offers the Team's own sign-in** at the
   authorization endpoint. ADR 102 leaves open how an app names the Team there.
   A person who registers with a password joins no team, so the same request
   would create the account and then refuse it.

The first version of this record also asked whether a client can hold a role.
With OpenFGA's language it can, when the permissions file allows `client`. The
file that a project starts with gives roles to people only.

## Documentation impact

The noun `app_group` has no use left. It is still in the glossary, the resource
map, the credentials page and the system permission catalog, and `catalog_kind`
in the database allows it. Issue
[#419](https://github.com/zitadel/nextgen/issues/419) and those below it
(#424, #425, #427 and #428) describe the app-group catalog. All of this is for
later.
