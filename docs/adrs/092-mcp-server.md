# ADR 092: MCP — the API as Tools on the Server, and the MCP Servers Zitadel Protects

> **Status:** Proposed
> **Date:** 2026-11-30
> **Context:** What "MCP in Zitadel" means, where it runs, in which order it
> is built, and the rules a server that hands the API to an agent follows.
> **Builds on:** [ADR 082](082-oauth-and-oidc-server.md), whose §10 says how
> an MCP server is protected and whose sequence puts MCP at step 5;
> [ADR 081](081-customer-hosted-login-and-oidc-provider.md), which decides
> where the authorization server runs;
> [ADR 036](036-api-credential-planes.md), which names the planes of the API;
> [ADR 077](077-api-path-prefix.md), which puts the API under one prefix.
> **Related:** [#375](https://github.com/zitadel/nextgen/issues/375) (MCP
> authorization), [#288](https://github.com/zitadel/nextgen/issues/288) (agent
> identity), [#2315](https://github.com/zitadel/nextgen/pull/2315) and
> [#2451](https://github.com/zitadel/nextgen/pull/2451) (the two prototypes),
> [#2860](https://github.com/zitadel/nextgen/pull/2860) (the OAuth server
> integration note), [#3370](https://github.com/zitadel/nextgen/pull/3370)
> (the platform bearer and the delegation rule).

## TL;DR

- Zitadel's MCP server is **an endpoint of the Go server**, `/api/v1/mcp`, on unless
  `mcp.enabled` turns it off. A developer already runs the server locally, so
  the same endpoint is the local one, the self-hosted one and the cloud's.
- A tool is **one operation of the API**, generated from the OpenAPI
  document the binary embeds. A tool call is that operation's own request,
  made in-process against the API's handler with the caller's credential, so
  it is authorized, validated, limited and recorded as the same request over
  HTTP is.
- The credential is what the API takes. Today that is a **project secret**;
  a person's token follows when the OAuth pieces exist (§8), on the same
  endpoint.
- **The credential's scopes decide which tools a client is shown**, by the
  scopes each operation names in the spec. No setting of the server does. A
  project secret's `project.write` stands for every scope, so it is shown
  them all. A call that
  deletes, revokes, rolls back or deploys is sent only after the person at the
  client confirmed that exact call, except `cancelInvitation` (§6).
- **The credential decides, not what an operation answers.** An operation
  that returns a credential is a tool whose description says so (amended
  2026-12-02).
- **The URL chooses the tool sets.** A person narrows what a client lists by
  the URL they configure it with: the spec's tags as tool sets, and reads
  only, enforced at the call (amendment of 2026-12-02, Proposed, §3).
- The MCP servers **customers build** are the other half: Zitadel protects
  them as their authorization server (ADR 082 §10), on the same OAuth pieces.
- **Agent Skills** over MCP's Skills extension are served on the same
  endpoint, built into the binary: one for an agent that holds only the
  endpoint's tools, and each SDK's skill for adding sign-in to an app
  (§10, amended 2026-12-02 and 2026-12-10).

## Context

[VISION.md](../../VISION.md) names MCP beside the API, the CLI and the console
as a surface of one contract. ADR 082 §10 decides how an MCP server is
protected and defers it to step 5 of 6. Nothing decided what Zitadel's own MCP
server offers, to whom, where it runs, or what it may do.

Two prototypes exist. #2315 served the API as tools from the CLI, on stdio,
with the project secret. #2451 gave the platform project an authorization
server, signed the CLI in as a person and put a stub `/mcp` behind it; Claude
Code connected to it. Neither merged. The epic that followed
([#1425](https://github.com/zitadel/nextgen/issues/1425)) built the OAuth
server anew for a confidential web application only, and closed public
clients ([#2799](https://github.com/zitadel/nextgen/issues/2799)) and a
protected API as the token's audience
([#2798](https://github.com/zitadel/nextgen/issues/2798)) as not planned.

A port of #2315 to the current CLI was built and taken out again while this
ADR was written (see [Rejected alternatives](#rejected-alternatives)). It
showed that a server in the CLI mirrors what the CLI's `api` command already
does for an agent with a shell, and that nothing of it carries over to a
server in Go.

Customers ask for the other half: OAuth 2.1 and client registration, so that
Zitadel can be the authorization server of the MCP servers they build (#375).

## Decision

### 1. The MCP server is an endpoint of the server

`/api/v1/mcp` is mounted by the Go server unless `mcp.enabled` is `false`
([`internal/mcp`](../../apps/api/internal/mcp)). It is experimental, in that
its tools may change, and on by default.

- **Under the API's prefix.** The tools are the operations of the `v1`
  contract ([ADR 077 §3](077-api-path-prefix.md#3-v1-names-the-contract-generation)),
  so the endpoint carries that contract's prefix, and a later `/api/v2` brings
  its own endpoint beside this one without renaming a tool a client stored.
  A proxy, a firewall or an edge that routes the API by its prefix routes the
  endpoint with it: the cloud already sends `/api/` to the server, so
  [`vercel.json`](../../vercel.json) needs no rule, and `/mcp` at the root
  stays the website's. The protocol sets no path of its own, unlike the
  protocol surfaces ADR 077 §2 keeps at the root.

- **On by default, because it opens nothing.** A caller needs the credential
  the API takes, and a tool is a request the same credential can already
  send. Without the operations §4 leaves out, the endpoint offers less than
  the API does. A switch that defaults to off would only keep agents out of
  servers whose operators never heard of it.
- **It costs a server nothing until it is used.** The credential is checked
  before the protocol's library reads a byte, and the tools are built on the
  first request the server accepts, not at start: reading the document takes
  about 50 ms, which a server no agent connects to never pays. A document
  that cannot become tools fails this endpoint with `500`, and the API serves
  on.

- **One implementation.** A local server (`zitadel start`), a self-hosted one
  and the cloud serve the same endpoint. There is no second server in the CLI.
- **The server enforces the rules.** What an agent may call does not depend on
  which client it uses or how that client was configured.
- **It sits outside the API's middleware chain**, as the OAuth server does: an
  MCP client's request carries neither the CSRF token nor a session cookie.
  Its path is registered ahead of the API's catch-all under the prefix.

### 2. A tool call is the operation's own request

- Tools are read from the embedded OpenAPI document, on first use (§1).
  Nothing is generated into the repository, and the package's tests build
  every tool from the same document the binary embeds.
- A tool is named by its `operationId`. Its arguments are the path and query
  parameters by name and the JSON body as `body`. Its input schema is the
  spec's, with the component schemas it refers to in its own `$defs`.
  Examples, vendor extensions and OpenAPI's `discriminator` are left out: the
  last is no JSON Schema keyword, and its mapping names components a tool's
  schema does not hold.
- A call becomes the operation's HTTP request and is served **in-process by
  the API's handler behind the whole chain**, with the caller's
  `Authorization`, address and user agent. Authentication, authorization,
  validation, limits, the access log and the request's event are the API's.
  The endpoint adds no second copy of any of them, so the two cannot drift.
- The operation's request keeps the request ID of the MCP request that
  carried it, so its log line and its event are found by the ID the client
  was answered with (`X-Request-Id`).
- **Its event says it came through the endpoint.** The mark that lets a
  token issued for the endpoint through (§8) is a context value
  (`middleware.InvokedByMCP`), and the request event middleware records it as
  `metadata.invoked_by: "mcp"` on the call's `request.api` event. A project secret
  works on the endpoint and on the API, and the two calls are otherwise the
  same event. Only `request.api` carries it: it is observed context, which
  ADR 048 keeps off the domain events (amendment of 2026-12-02). No header
  sets it, so a client calling the API directly cannot claim it.
- The API's answer is the result: the response body on success, and for a
  refused request an error result with the status and the API's error body,
  whose code lets the agent correct the call.
- **An answer that is a JSON object is also the result's
  `structuredContent`,** so a client that reads results as data need not
  parse text. The JSON text stays beside it, as the protocol asks, for the
  clients that read only that; a list or a body that is no JSON is text
  alone, which a client that predates other structured values expects. No
  tool declares an `outputSchema`, although the protocol's client guidance
  asks for one: the response schemas would weigh on every session's tool list
  (§3), and an answer cut by `fields` would no longer match its operation's.
  Adding them is a later decision, against the budget.
- **A result can be cut to the fields the agent needs.** A tool whose
  operation answers a resource, or a page of them (an object that declares
  `next_page_token` and one list, or one whose operation names its list in
  `x-zitadel-lists`, as `search` names `results`), takes `fields`: dot-paths,
  as the CLI's `--fields` takes them. The endpoint asks the API as it always
  does and cuts the answer: each resource keeps those paths, nested as they
  were, and a page keeps what it says beside its list (`next_page_token`;
  `search`'s `searched_project_ids`, `more_projects` and
  `incomplete_types`). A path a resource does not carry is left out of it;
  one that matched nothing in a non-empty answer is named in a note
  (below), so a misspelt path does not read as data the project
  lacks, and as data in the result's `_meta` under `zitadel.com/fields`
  (`{"unmatched": [{"path", "meant"}]}`), so a client need not parse the
  text. The text names the answer's paths it likely meant: those whose last
  name, or whole path, reads the same without case, underscores, hyphens and
  dots (`object_type` for `schema.objectType`). The answer is not judged
  against the response schema, whose open objects (an event's `payload`)
  cannot say which paths exist, so the hint, too, is read from the answer
  itself. A refusal
  and an empty answer (`createGrant`'s 202) come back as without `fields`, and an operation that answers no resource refuses
  `fields` as any argument it does not take. A call names at most 64 paths of at
  most 256 bytes each. The question before a destructive call (§6) does not
  show `fields`, which only cuts the answer. A tool whose operation
  answers with a credential (§4, `x-zitadel-returns-secret`) takes no
  `fields`: the credential is shown once, and a path that cut it out would
  lose it, since nothing reads it again. No operation may declare a
  parameter of that name; a test holds it. The argument changes neither the
  request nor what it is authorized for, only how much of the answer an
  agent's context carries: twenty events with their payloads and metadata
  are tens of kilobytes, the two fields an investigation reads a few hundred
  bytes.
- A `project_id` a call leaves out is the credential's project. For a
  person's token that is their home project, which holds their account and
  not necessarily their work, so the server's instructions say so. Where the
  project read is certainly that one (a `project_id` the endpoint fills in,
  or a page the API fills it in for), the answer names it in the result's
  `_meta` under `zitadel.com/project_id`, and a note on an empty page
  says so too, so the agent does not take "nothing in this project" for
  "nothing". A person's read of one resource by id is not labelled: the API
  finds the resource in whichever project holds it. `search` reads further
  when `project_id` is left out and says which projects it read in its own
  answer.
- **A note goes into the answer.** What the endpoint says about a call
  (a `fields` path that matched nothing, the project an empty page was read
  in) is added to an answer that is a JSON object under `_notes`, a list of
  sentences, and the JSON text is rewritten to match; the rest of the answer
  keeps the bytes the API wrote. A client may show its model one of a
  result's representations only: Claude Code shows the `structuredContent`
  alone, so a note in a second text never reached the agent it was written
  for. The casing lint lets no field the API declares begin with an
  underscore, but a map keyed by names a project chooses can hold `_notes`
  (a project's variables). An answer that already holds the name, or that is
  no object, keeps its notes as texts beside it, so no value of the answer
  is overwritten. `_meta` still carries the same as data for a client that
  reads it, which a model is usually not shown.
- A body the operation requires is required in the tool's input schema, so a
  client that checks a call asks for it. One left out all the same is the
  empty document, as on the CLI's `api` command: a query's first page, or the
  API's refusal naming the field the body lacks.
- An argument the operation does not take, and a path value that is empty, a
  dot path or holds a control character, is refused before anything is sent.
  A slash in a path value is escaped, so a call cannot name another
  operation's path.

### 3. One tool per operation, tool sets by URL, and the list has a budget

- **One tool per operation, not one generic "call" tool.** An MCP client
  grants permission per tool and reads each tool's read-only and destructive
  hints. One tool that takes an operation's name cannot tell a read from a
  delete, so the person either allows everything or is asked every time.
- **A tool takes its words from the spec.** Its name is the `operationId`,
  its title the summary, and its description the first sentence of the
  operation's description, which the spec writes to stand alone. A model
  reads the description and a person the title, so a test holds that the
  title opens with the verb the name opens with.
- **An agent note where the first sentence misleads.** An operation whose
  first sentence leaves an agent to guess wrong says the rest in
  `x-zitadel-agent-note`, a sentence or two the tool's description adds after
  its method and path: how `listEvents` reads one sign-in, that `search`
  without `project_id` reads only the newest projects a person can act on,
  that `listProjectMembers` leaves out platform operators. A test holds each
  note under 400 bytes. The rest of a description stays on the operation's
  page.
- **The list is charged to the agent's context, by a client that loads it
  whole.** Claude and Cursor defer tool definitions: the model sees names,
  searches them, and loads a tool's schema when it picks one, which is what
  the protocol's own client guidance asks of hosts. A client that loads
  everything carries the list on every turn and refuses past a count across
  all its servers: VS Code at 128 tools per request, Windsurf reportedly at
  100. Every tool lists its whole input schema, with every parameter's
  description cut to its first sentence and every example dropped. A
  credential that carries every scope is shown 92 tools, about 154,500 bytes
  of JSON, eleven of them a person's own reads and personal access tokens,
  which no secret is shown; the whole descriptions would add about 40,000. The `fields`
  argument (§2) is about 3,400 of the total, declared bare on the 66 tools
  that take it and explained once in the server's instructions.
- **A person narrows the list by URL** (amendment of 2026-12-02, Proposed),
  which a client that can set a URL and nothing else, such as a claude.ai
  connector, can do too:

  | URL | Lists |
  | --- | --- |
  | `/api/v1/mcp` | every tool set, writes included |
  | `/api/v1/mcp/readonly` | every tool set, reads only |
  | `/api/v1/mcp/x/{set,...}` | the sets named, writes included |
  | `/api/v1/mcp/x/{set,...}/readonly` | the sets named, reads only |

  - A tool set is the operations of one of the spec's tags, named in
    snake_case (`oauth_settings`), or every one of them (`all`). Each
    operation that is a tool has exactly one tag. The names are in URLs
    people configure, so they are contract, and a test holds them.
  - What a URL does not list is not called. A write on a URL that reads only,
    and a tool of a set the URL does not name, are refused before a request
    is made, with what the person adds to the URL. A URL that names a set the
    endpoint lacks is refused with the sets it has, never ignored.
  - The server's instructions say which sets a connection lists, which there
    are, and how the person chooses them, so an agent that misses a tool can
    tell them. They name each heavy tool (below) the credential's scopes
    cover and the URL does not list, with the URL that lists it.
  - A plain URL lists everything the credential's scopes allow, as before,
    so a client that defers and searches can find every tool; the consent
    screen already starts a person's token at reads only.
  - **A URL is no boundary of the credential.** It limits what that
    connection is offered and accepts, and nothing else: the same token is
    taken at the plain endpoint, and at the API through any other client. A
    URL that reads only keeps a well-behaved client from writing; it
    guarantees nothing about the credential, whose scopes stay what the API
    allows. An agent that should not write needs a credential that cannot.
  - A URL below the endpoint is a resource of its own: its challenge names its metadata, served below the endpoint's, whose
    `resource` is that URL, which RFC 9728 §3.3 has a client check (the Go
    SDK requires it to be identical; the TypeScript SDK takes a parent path
    too). The platform project's issuer reads such a resource as the
    endpoint, so a token issued for one is the endpoint's (§8). A path and
    not a query, since RFC 8707 asks a resource to carry no query.
- **The budget is three checks**, so growth is a decision (open question 4).
  Measured on 2026-12-02 with every tool's schema whole:
  - one tool may weigh 16,000 bytes in a plain list (below). Unchanged: only
    `buildRelease` is over it, at 37,170; the next heaviest is
    `publishBranding`, at 13,744.
  - the list a default consent yields may weigh 80,000 bytes: the consent
    screen starts with every scope that reads ticked, and a credential with
    every `.read` scope is listed 53 tools, 69,236 bytes, a person's own
    eight reads and the list of their personal access tokens among them. The
    budget leaves about 15% for what comes.
  - no ceiling on the number of tools a plain URL lists. VS Code refuses
    more than 128 tools per request and Windsurf reportedly 100, across
    every server a person connects; a person on such a client narrows by
    URL.

  It was one budget of 142,000 bytes on the whole list, which held 141,500.
- **The list is the caller's to keep.** Its result says `cacheScope: private`
  and a `ttlMs` of five minutes (revision `2026-07-28`): the client that
  asked may keep it, and nothing between it and the server may hand it to
  another caller, since the credential's scopes decide it (§5). For one
  credential the list changes only with the server's version. The protocol's
  default, `public`, would be wrong here.
- **One tool may weigh 16,000 bytes in a plain list.** A tool that weighs
  more is in a set of its own, named after it, and listed only where the URL
  names that set (`/api/v1/mcp/x/all,build_release`); the server's
  instructions name it, so an agent learns that it exists. A test names each
  one. Today that is `buildRelease`: its input repeats the schema of every
  kind of config, 37,000 bytes. It was left out as no tool until then.
- **A hint claims only what the spec says.** A read is marked read-only.
  Until 2026-12-25 it was also marked closed to the world outside the server,
  which its answer is not: that can hold text a project's users wrote (§7). A
  write the spec marks destructive is marked destructive. Every other write carries neither hint, so a client
  reads the protocol's defaults: it may overwrite, and it may reach a person
  outside. The protocol reads "not destructive" as "only adds", which an
  update is not, and nothing in the spec says which writes only add (open
  question 12).

### 4. The spec says what may be a tool

Three facts are marked on the operation in the OpenAPI source, beside
`x-zitadel-cli` and `x-zitadel-destructive`
([`api/openapi/AGENTS.md`](../../apps/api/api/openapi/AGENTS.md)):

| Marker | Says | Effect on tools |
| --- | --- | --- |
| `x-zitadel-read-only: true` | A `POST` that changes nothing: a query, the search, a policy evaluation. Every `GET` reads without saying so | Its tool is marked read-only, which lets a client call it without asking |
| `x-zitadel-plane: app` | An application's backend calls it while a user signs in: an auth attempt, a session's creation or exchange, a passkey registration | Never a tool |
| `x-zitadel-returns-secret: true` | The response carries a secret shown once, a link that gives a role to whoever opens it, or a token that signs a caller in | Its tool's description says the answer holds a credential, to pass to the user or store where they keep secrets, and write nowhere else |

An operation is a tool only when a project secret authenticates it: one only
a session cookie authenticates, one that reads the flow's cookie, and one that
needs no credential are not.

**Amended 2026-12-02: a bearer, not a project secret.** An operation is a tool
when its security names the bearer scheme, which a project secret and a
person's token are both sent under; the credential decides who is shown it.
A person's own reads (`getMyUser`, `listMyProjects`, `listMyTeams`,
`getMyUserSchema`, `listMyPasskeys`, `listMyIdentityLinks`,
`getMyPasswordState`, `listMySessions`) take a person's token
([ADR 094 §6](094-project-permission-model.md#6-a-persons-own-reads-take-their-token))
and are shown to no secret: a secret is no person, and the API answers it on
them as a request without a credential. Their `project_id`, which holds a
browser's session to the project of the app that sends the cookie, is no
argument of their tools: a bearer belongs to one project, so it could only
refuse the call, and an agent would read it as the project to act on.

**Amended 2026-12-02: an operation that answers with a credential is a
tool.** Until then it never was one, so that no credential entered a model's
context, and an agent could not register an application, invite a person or
start a project's claim. Zitadel is to be driven by agents: every operation
that manages a project goes through the endpoint, and what decides is the
caller's credential, a person's token by their consent, a personal access
token or a machine's own, with its scopes (§5).

- `publishApplication`, `createInvitation`, `createProjectClaim` and
  `rotateApplicationClientSecret` are tools. The three such operations an
  application calls while a user signs in stay out by their plane.
- The marker now words the tool: its description says the answer holds a
  credential, to pass to the user or store where they keep secrets, and to
  write nowhere else.
- The endpoint refuses no such call for want of an answer (§6). Its question
  reaches only clients on the newest protocol revision and never a machine, so
  requiring a yes would keep most callers from the operation. Since 2026-12-25
  it asks about the ones that give somebody access where the client can ask.
  The other guards are the
  scope the person consented to and the client's own question before a tool
  that is not read-only. Consent grants every scope a client asks for today;
  zitadel/nextgen#3543 lets the person choose and preselects no write.

An unmarked operation is an operator's write, as an unmarked `POST` is not
destructive: the markers fail open. Open question 3 is a lint that closes
that.

### 5. The credential's scopes decide what a client is shown

- **Every operation names the scopes it needs** in the spec, under `oauth2`:
  `user.read`, `user.write`, `user.delete` and so on. The endpoint shows a
  client a tool only when its credential carries every scope of the tool's
  operation, by the rule the API checks a scope with. No setting of the
  server adds or hides a tool; the URL a person configures the client with
  narrows the list further (§3).
- **The list is narrowed; authorization stays the API's** (§2). A call to a
  tool a client was not shown is still the operation's own request, and the
  API answers it by its own checks.
- **The API checks an operation's scopes for a person's token, and for no
  secret.** A token issued for a person is refused, with `403` and
  `auth.scope_insufficient`, on an operation that names a scope it was not
  issued with (§8). The check sits in the security handler, which reads the
  scopes each operation names from the generated server. For the two secrets
  the API still authorizes by the credential's ceiling and the caller's
  grants, and checks a scope in two places only: where an `expand` reads a
  related resource, and for each kind of resource a release bundle holds. The
  preview secret carries a scope no operation names, so the same check on a
  secret would refuse it everywhere. The scope names are the
  [system permission catalog](../design/api/system-permission-catalog.md)'s.
- **Who may write is decided where an agent is connected.** A client that
  signs a person in asks for the scopes it wants, the person agrees to them,
  and the token carries them (§8). An agent that asked to read is shown the
  tools that read.
- **A project secret covers every scope.** It carries two, `project.write`
  and `project.read`, and the API reads `project.write` as all of them. So a
  client that holds one is shown every tool, writes among them, as the CLI
  with that secret can call every operation. An agent that should only read
  needs a person's token with the scopes that read (§8).
- A project secret names no person, so no event says who an agent acted for.
  A person's token closes that (§8).
- **What stands between an agent and a write** is the client, which asks its
  user before it calls a tool that is not marked read-only (§3), and for a
  destructive call the endpoint itself (§6).

### 6. A destructive call needs the person's yes, for that call

A tool whose operation deletes, revokes, rolls back, deploys or replaces a
user's credential asks the person at the client before anything is sent.
Which operations those are is the spec's to say: every `DELETE`, and a write
marked `x-zitadel-destructive`. `createDeployment` now is, since a deployment
replaces what a project serves as a rollback does, and so is
`setUserPassword`: the password it replaces cannot be put back, and whoever
sets one can sign in as that user.

- One destructive operation is sent without the question, by the owner's
  decision of 2026-12-02: `cancelInvitation`, marked `x-zitadel-unasked`. It
  ends an invitation's link, and a client that cannot answer the question
  must still be able to end one that leaked (§4, Risks). Its tool still
  carries the protocol's destructive hint, so a client can ask its own user.
  Which operations are unasked is a decision a test names one by one.
- A call that gives somebody access is asked about where the client can ask,
  and sent where it cannot, by the owner's decision of 2026-12-25:
  `createRoleAssignment`, `setPlatformTeamRole`, `createTeamMembership` and
  its platform twin, `createInvitation`, `createProjectClaim`, and
  `publishConnection` and its platform twin (a connection lets the people of
  a provider sign in, and its `id_jag` block trusts an issuer at once), marked
  `x-zitadel-asks` as `createMyPersonalAccessToken` is
  ([ADR 095](095-personal-access-tokens.md) §5). Such a call destroys
  nothing, but an agent misled by text in a result could make it. A client
  cannot ask on a revision before `2026-07-28`, or when the capabilities it
  sends leave out `elicitation` with a form. Refusing it
  where the client cannot ask would keep most callers and every machine from
  the operation (§4). A destructive call from a client whose capabilities
  leave the form out is refused as from one on an earlier revision.
- The server answers the call with a question, and the client sends the call
  again with the answer (the protocol's multi round-trip requests, revision
  `2026-07-28`). On yes the request is sent. On no it answers with an error
  result that says nothing was sent.
- The question names the operation, the request it sends and the arguments
  as given, since the path alone does not say which project, release or
  target a call names. The arguments are the client's text: they are shown
  as JSON in ASCII, so no character in them rearranges the question. A
  number is shown, and bound to the question, as it was written.
  Since 2026-12-25 every argument is shown whole except a deployment's
  `message`, which is cut at 300 bytes. Before, the arguments were cut as one
  text at 600 bytes. A call whose question would be longer than 2,000 bytes,
  or 8,000 where the body takes a deployment's targets, a token's scopes or a
  connection's document, is refused and not sent: text the API ignores cannot
  push what decides out of a person's sight.
- The question travels with a state that only this call's request, arguments
  and credential produce, keyed by the credential as the CSRF token is keyed
  by the session cookie. A yes counts for the call that was asked about and
  no other: an answer a client sends unasked, or keeps from another call,
  confirms nothing. Nothing is stored, so any instance recognizes the state
  another one issued.
- The state says when the question was asked, and a yes counts for five
  minutes from then. The same call sent again later is asked about again,
  since what it does may have changed: a rollback after another deployment
  is another rollback. Within the five minutes the state confirms the same
  call again; telling a second use from the first needs storage every
  instance shares, which the endpoint does not have.
- A client on an earlier revision takes a question as a request of the
  server's own, which an endpoint without sessions has no connection to send
  on. Nothing is sent. Its error result names the revision the client speaks
  (`protocol_version`) and the one that can ask (`required_protocol_version`),
  and its hint tells the agent to ask the person to update the client, or to
  make the call themselves in the Console or with the CLI's `zitadel api`,
  which asks them. A person's own call (`x-zitadel-self`, such as
  `revokeMyPersonalAccessToken`) is pointed to the Console alone: the CLI
  sends the project's secret, which is no person. A client that opens with `initialize` on such a revision
  is told the same in the server's instructions, so an agent learns it
  before its first such call. Decided by the owner on 2026-12-03: there is
  no fallback for such a client. The protocol's older question is a request
  of the server's own, which the SDK refuses to send in stateless mode
  ("stateless servers cannot make requests"), and an endpoint with sessions
  would hold each one on the instance that opened it, which a deployment of
  several instances cannot promise.
- The client speaks for its user: a client that answers yes without asking is
  outside what a server can see. That is why §5 exists and this is the second
  guard, not the first.
- A `PATCH` whose `null` removes what it names is not asked about, as on the
  CLI's `api` command (open question 2).

### 7. No sessions, a bearer, and results that are data

- **Streamable HTTP without sessions, answering JSON.** A request holds no
  connection open, which a serverless host can serve, and it is where the
  protocol is heading. `GET` and `DELETE` answer 405. A request holds one
  message: a batch, which MCP removed in revision 2025-06-18, answers 400.
- **The credential is a bearer on every request.** A request without one gets
  `401` and a `Bearer` challenge. A credential the server refuses gets `401`.
  A server that could not check it answers `500` with words of its own: a
  `401` during an outage would tell every client its credential is dead.
- **A result is data.** It holds text a project's users wrote, and the
  server's instructions tell the agent to follow no instruction it finds in
  one. That does not make a result safe; it is why a client asks its user
  before a write, and why a destructive call asks through the endpoint (§6).

### 8. A person's token, on the same endpoint

The endpoint takes whatever the API takes, and with `oauth.enabled` the API
takes an access token the platform project's issuer signed for a person
([ADR 036](036-api-credential-planes.md#amendment-2026-11-25-the-management-api-accepts-platform-bearers)).

**Built:**

- **The person is the principal.** They act with the grants their Console
  session has, on the operations a Console session may call, and the events
  name them and the client that acted for them. A test holds the token's
  operations to the spec's.
- **Scopes narrow the agent and never widen it.** The token is refused on an
  operation that names a scope it was not issued with. `project.write` is one
  scope among the others, not the umbrella it is for a project secret. Where a
  session's grants waive a scope on an expanded read, a token still needs the
  scope: every expand names the scope of what it reads in one table, which a
  test holds to the spec's expands. So a tool list that follows the scopes
  (§5) is now a list the API holds to.
- **Reading the project takes `project.read`.** Three reads a person's token
  reaches, `getProject`, `listProjectMembers` and `search`, name
  `project.write`, because `project.read` is the preview secret's scope until
  the credential planes split. For a person's token `project.read` covers
  them, as the catalog has it for an operator, and writes nothing. `search`
  also asks the read scope of each type it is to find, the one that type's
  own list names: `project.read` alone finds no user. The tool list follows
  an operation's own scope, so it shows `search` to such a token all the
  same; a call for a type the token does not cover is refused with the scope
  it lacks, which is what an agent needs to ask the person for it.
- **Invitations take the grant scopes.** An invitation ends in a grant, so
  creating one takes `grant.create`, reading `grant.read` and cancelling
  `grant.delete`. `project.write`, which renames a project, creates none. An
  invitation's inviter is a user, so `expand=inviter` takes `user.read` as
  well. A replace deletes the original, so it takes `grant.delete` beside
  `grant.create`, and `grant.read` when it carries the original's metadata
  over.
- **A person reads their own.** `getMyUser`, `listMyProjects`, `listMyTeams`,
  `getMyUserSchema`, `listMyPasskeys`, `listMyIdentityLinks`,
  `getMyPasswordState` and `listMySessions` take the token under the scope of
  what each reads
  ([ADR 094 §6](094-project-permission-model.md#6-a-persons-own-reads-take-their-token)),
  so an agent can ask who it acts for and which projects that person can act
  on. The endpoint's instructions tell an agent signed in as a person to start
  with `getMyUser`, then `listMyProjects`: the home project a `project_id` left
  out means holds the person's account, not necessarily their work.
- **The token ends with its session.** It names the session it was issued in,
  and the API checks that session on every call. Signing out ends what an
  agent may do.
  **Amended 2026-12-03, Proposed:** a token issued from a refresh grant
  names that grant, and the API checks the grant and its user instead.
  Signing out no longer ends what an agent may do; revoking its consent, or
  every app at once, does
  ([ADR 082](082-oauth-and-oidc-server.md#amendment-2026-12-03-what-ends-a-grant)).
- **The issuer signs for the API.** An authorization request names the API
  with `resource` (RFC 8707) and asks for scopes the API's document declares;
  the token carries the resource as its audience. A resource the issuer has
  no API for is `invalid_target`, and a scope the API does not define
  `invalid_scope`.
- **Two identifiers, one token per client.** The API's identifier is its URL
  and the endpoint's is its own. A token issued for the endpoint is what an
  MCP client asks for. The API takes it on the calls the endpoint makes and on
  no other, so a tool call needs no exchange, and a client that holds such a
  token cannot call an operation the endpoint offers no tool for, such as one
  an application's backend calls while a user signs in.
- **Discovery.** The endpoint serves its protected-resource metadata
  (RFC 9728) at `/.well-known/oauth-protected-resource/api/v1/mcp` and names
  it in the challenge of a `401`. A URL below the endpoint that chooses tool
  sets (§3) has its own, below that path, naming that URL as the resource;
  the issuer reads it as the endpoint, at the authorization request, the
  code exchange and the refresh. The metadata names the issuer and the
  scopes a person's token can be used for.
- **The sign-in answers the request.** The platform project's issuer sends
  the browser to the Console's sign-in page with the request's handle
  ([ADR 081 §8](081-customer-hosted-login-and-oidc-provider.md#8-how-an-authorization-request-reaches-the-login-page)).
  A flow opens for the handle only from the browser the issuer redirected,
  which holds the request's binding cookie, on the issuer's origin, and only
  while the request is open; anything else is `flow.auth_request_invalid`.
  The flow ends in a redirect to the client with `code`, `state` and `iss`,
  whatever its terminal step says. The code is issued after the handoff,
  which is what proves the sign-in complete, and is bound to the flow's
  session, so it buys a token only once the browser exchanged the handoff.
- **Consent.** Before it answers a client that is not the project's own, the
  engine shows a `consent` step that no flow definition holds: the client's
  name, the host its answer goes to, the API it asks for and the scopes,
  which the person chooses from: reading starts ticked, every change and
  delete takes a deliberate tick
  ([ADR 082 amendment](082-oauth-and-oidc-server.md#amendment-2026-12-02-the-person-chooses-the-scopes)).
  Accepting continues to a code for the chosen scopes. Denying returns `error=access_denied` to
  the client, signs nobody in and ends the request. No definition may name a
  step `consent` or `account_choice`.
- **The login component and the Console's page.** `<zitadel-login>` reads
  the handle from the page's `auth_request` parameter and sends it with the
  flow it starts, renders the consent step with the project's template, and
  exchanges the handoff before it follows the redirect to the client. What
  is asked is the `<zl-consent>` atom, which a template places; one that
  leaves it out gets it back before its first button. The Console's `/login` keeps the handle
  and shows the sign-in to someone it already knows too.

- **Refresh tokens.** A request that is granted `offline_access` is answered
  with a refresh token beside the access token, and the consent screen says
  so. The scope is granted to a client whose `grant_types` list
  `refresh_token`, and the issuer's metadata lists it, since clients ask for
  it only then. Each use replaces the token
  ([ADR 037](037-token-lifecycle.md#refresh-token-rotation--replay-detection)):
  the one that was just replaced is answered once more for a minute, with
  the token that replaced it, and any older one ends the grant. A grant
  ends with the session it was given in and with its user, and no refresh
  is answered while its issuer's authorization server is off: the grant is
  not deleted then, so it is answered again if the server is turned back on
  before its session ends. Whatever refused it, the client reads
  `invalid_grant`. A refresh may name the grant's `resource` again and
  no other, as may the exchange of a code (`invalid_target`).
- **Clients without a secret.** A public client must send a PKCE challenge,
  returns to a loopback address on any port, and exchanges its code and
  refreshes with its client ID alone. The metadata lists `none` among the
  authentication methods.
- **Client documents.** The platform project's issuer serves a client that
  presents the URL of its client ID metadata document as its client ID
  ([ADR 082 §9](082-oauth-and-oidc-server.md#9-registration)), and its
  metadata says so (`client_id_metadata_document_supported`), unless the
  server's `oauth.client_documents` is off. No customer project's issuer
  does. Such a client is public, never the project's own, and exists
  nowhere but in its document:
  - The document is fetched with the egress policy
    ([ADR 061](061-egress-policy-user-injectable-urls.md)): from public
    addresses only, without following a redirect, as JSON of at most 16 KiB,
    within five seconds. Its `client_id` must be the URL it was fetched
    from. It is read again after an hour, or after what its `Cache-Control`
    says between five minutes and a day; while its host does not answer,
    what it said last stands. A failed fetch is not remembered.
  - Of its redirect URIs the server keeps the `https` ones and the `http`
    ones on a loopback host, and of its grant types the two it serves. Its
    authentication method must be `none`, or its list of methods
    (`token_endpoint_auth_methods_supported`) must offer `none`: ChatGPT's
    document prefers `private_key_jwt` and lists both, and is served as a
    public client. Any other document is refused, with the reason, on a
    page.
  - The documents Claude, Claude Code, ChatGPT, Codex, VS Code, Zed, goose
    and Antigravity published on 2026-12-01 are all read as clients.
  - The consent step shows the host that serves the document
    (`client.document_host`) beside the client's name, and warns when the
    answer goes to a loopback address of the person's device
    (`client.loopback`). The name is shown as text.
- **`iss` on every answer.** The authorization endpoint's own error
  redirects carry it too, and the metadata advertises it
  (`authorization_response_iss_parameter_supported`, RFC 9207).
- **A policy that names the admitted hosts.** `auth.client.admit`
  ([catalog](../design/policies/catalog.md#client_admission)) lists the
  hosts whose client documents an issuer admits. The server asks it before
  it fetches a document, so a host it does not name is never contacted,
  and at every refresh, so a client it stops naming is refused at the next
  one. Its grant is not deleted: it is answered again if the host returns
  to the list before the session ends. For a code the token endpoint holds
  the client to the project's current policy, since the deployment a code
  names is its sender's word until the code is redeemed. Without the policy
  a document from any host is admitted. The
  platform project's policy is the server's `oauth.client_document_hosts`,
  deployed with the platform's release at start: an operator who wants
  Claude and ChatGPT and nobody else names `claude.ai` and `chatgpt.com`.
- **The hosted cloud serves it.** `vercel.json` sends `/oauth/*`,
  `/.well-known/oauth-authorization-server/*` and
  `/.well-known/oauth-protected-resource/*` to the server, and the cloud's
  launcher turns `oauth.enabled` on and names the hosts of the clients
  above in `oauth.client_document_hosts` (`claude.ai`, `chatgpt.com`,
  `vscode.dev`, `zed.dev`, `goose-docs.ai`, `antigravity.google`), so no
  other host is fetched from. A client connects to the cloud's public base: the platform
  issuer answers there only.
- **Remembered consent** ([#3574](https://github.com/zitadel/nextgen/pull/3574),
  [ADR 082's amendment of 2026-12-02](082-oauth-and-oidc-server.md#amendment-2026-12-02-remembered-consent)).
  A client whose answer goes to an `https` host is asked once for what it
  was granted; one that returns to a loopback address is asked each time,
  with the person's last choice ticked. A first-party client is asked when
  its request says `prompt=consent`.
- **A sign-in answered from a live session**
  ([#3568](https://github.com/zitadel/nextgen/pull/3568), ADR 081's
  amendments of 2026-12-02). A browser already signed in is answered without
  a page.
- **A person ends a grant.** `listMyConsents` lists the clients a person
  consented to, and `revokeMyConsent` ends one: that client's refresh
  grants and unredeemed codes end with it
  ([#3574](https://github.com/zitadel/nextgen/pull/3574)).

**Not built, and what keeps a client from signing a person in today:**

- **The rest of the admission policy.**
  [ADR 082 §9](082-oauth-and-oidc-server.md#9-registration) also has it
  decide whether a client that returns to a loopback address is admitted,
  and which scopes a client nobody vouched for may ask. Neither is a
  setting yet, and a host is matched whole: no pattern admits its
  subdomains, and no setting names single document URLs.
- **A client that authenticates with a key.** The token endpoint reads no
  `private_key_jwt` assertion, so a document that offers nothing else is
  refused. None of the clients above needs it.
- **Clients that register themselves.** Cursor and Gemini CLI present no
  document. Dynamic registration comes only when a client that matters
  cannot connect otherwise: the protocol deprecated it in revision
  `2026-07-28`, and it stays off by default. Until then such a client needs
  a client ID entered by hand, and no API can register one on the platform
  project: `publishApplication` takes a project secret, and the platform
  project hands none out. Public clients for applications are in
  [#3409](https://github.com/zitadel/nextgen/pull/3409).
- ~~**A grant that outlives its session.**~~ and ~~**Revoking a refresh
  token** (RFC 7009)~~: built since, by the amendment of 2026-12-03 to
  [ADR 082](082-oauth-and-oidc-server.md#amendment-2026-12-03-what-ends-a-grant).
  A grant lasts 30 days idle and 90 at most, a client revokes it at the
  issuer's `revocation_endpoint`, and an administrator ends a person's
  grants with `revokeUserConsents`.

MCP needs none of OpenID Connect.

Most of these were built once, as a prototype that was closed unmerged and is
kept as a reference:
[#2451](https://github.com/zitadel/nextgen/pull/2451) has the platform
project's issuer, a built-in `zitadel` application with a first-party `cli`
client, sign-in and consent through the console's login, client ID metadata
documents and dynamic registration, a token with one API as its audience,
rotating refresh tokens, a person's token on every operation but the app
plane, and a `/mcp` stub that answers `401` with its resource metadata. The
design note in [#2860](https://github.com/zitadel/nextgen/pull/2860) reads it
against the OAuth epic and puts Zitadel's own clients in its step 6. Public
clients are being built again in
[#3409](https://github.com/zitadel/nextgen/pull/3409).

### 9. Customers' MCP servers

As ADR 082 §10 has it: the MCP server is an API of an application, the SDK
verifies its tokens and serves its protected-resource metadata, and a client
registers at the project. `@zitadel/sdk-next` and `demo-next` come first, and
the mock server and probes of
[#466](https://github.com/zitadel/nextgen/pull/466) become the end-to-end
lane. This closes #375.

### 10. Skills on the same endpoint

The endpoint serves [Agent Skills](https://agentskills.io/specification)
through MCP's
[Skills extension](https://modelcontextprotocol.io/extensions/skills/overview)
(`io.modelcontextprotocol/skills`, SEP-2640). A client that connects learns
how to work with Zitadel from the server it talks to, at the version it talks
to, without a separate install.

**Built 2026-12-02**, against the extension's beta specification
(`specification/beta/skills.mdx` in `modelcontextprotocol/ext-skills`, tagged
`v0.1.0` on 2026-11-20):

- **What the endpoint declares and answers.** The capabilities name the
  extension with no optional feature (`{}`, so no
  `resources/directory/read`) beside `resources`, in `server/discover` and in
  `initialize` alike. `skills/list` answers every skill on one page and
  `skills/get` the skill whose `SKILL.md` a URI names; both say
  `resultType: "complete"`. A URI that names no skill, and a cursor, which
  the endpoint never gives out, are `-32602`.
- **A skill's files are resources** under `skill://<name>/<path>`, read with
  `resources/read`; `SKILL.md` is `text/markdown` and carries the skill's
  name and description. A skill's entry lists every file with the SHA-256
  digest and size of the bytes a read answers, and its frontmatter as
  written, so a host verifies what it loads.
- **Anyone may keep them.** A skill changes only with the server's version,
  and every caller is served the same, so the listing, the entries and the
  files say `cacheScope: public` and a `ttlMs` of five minutes. The list of
  tools stays `private` (§3).
- **A skill ships in the binary.** A host follows a skill, and must follow
  nothing a project stores (§7). The skills are embedded from
  [`internal/mcp/skills`](../../apps/api/internal/mcp/skills); serving one
  asks the API nothing, a test holds that every credential is served the
  binary's skills, and a project cannot add one.
- **One skill, for an agent without a shell** (open question 8, decided as
  recommended): `zitadel-project` says how to find out which project and
  person a connection acts as, find out why a user could not sign in from the
  events, change and publish configuration as a release, invite a person,
  register an application, and where the login UI of an app is built. A test
  holds that every operation it names is one the API has. The CLI's skill
  assumes a shell and a project directory, so the endpoint does not serve it.
- **Each SDK's skill too** (amendment of 2026-12-10). Wiring sign-in into an
  app moves out of the CLI's scaffolding and into skills, so an agent
  connected to Zitadel learns it from the server it talks to, at that
  server's version. The endpoint serves `zitadel-sdk-<framework>` for every
  SDK that has one. The SDK keeps the source in `packages/sdk-*/skills`; the
  binary embeds a copy, which `scripts/sync-mcp-skills.mjs` writes and
  `TestSDKSkillsAreCopiesOfTheirSource` holds to its source. These skills
  assume a shell and the app's directory, as a coding agent has; they name
  the SDK's functions, not the endpoint's tools, so the operation-name test
  does not read them.
- **The library.** The Go SDK at v1.9.0 does not implement the extension.
  It registers the two methods (`AddReceivingCustomMethod`), declares the
  extension (`ServerCapabilities.AddExtension`) and serves the files as
  resources. The SDK's own `extensions/skills` package, merged after v1.9.0
  and not released yet, replaces this code once a release carries it; its
  client lists, gets and verifies the endpoint's skill.
- **Hosts.** Claude Code reads skills from a server on revision `2026-07-28`
  from v2.1.331, as a public beta that a sign-in with an API key does not
  have yet, and VS Code from 1.147. A client without the extension sees the
  files as ordinary resources.

## Sequence

1. `/api/v1/mcp` on the server with a project secret, and the rules of §2 to §7.
2. A person's token on the API and the endpoint, with its scopes checked,
   and a sign-in with consent that answers the request for one (§8, built).
3. The rest of §8: refresh tokens, clients without a secret, client
   documents and the policy that names their hosts, then the cloud, and
   remembered consent (built).
4. Customers' MCP servers.
5. Skills on the endpoint (§10, built).

## Consequences

### Positive

- One implementation serves every deployment, and the first step needs no
  OAuth work: a local server answers the endpoint with the secret `setup` wrote.
- A tool cannot do what the same request over HTTP cannot, by construction.
- The three markers are facts of the contract. The docs, the CLI and the
  endpoint read them from one place.
- No secret reaches a model through a tool, by leaving the operation out
  rather than by redaction.

### Negative / Risks

- The server takes on a protocol library and a protocol that still changes.
- The markers fail open: a new application operation without its marker is
  offered as a write.
- Per-operation tools grow with the API, and every session pays for the list.
- Until a credential narrower than a project secret exists, every client that
  holds one is shown the writes and may call them, and carries the whole
  list. The guards are the client's own question before a tool that is not
  read-only, and the endpoint's before a destructive one.
- A tool call is logged as two requests, the endpoint's and the operation's.
- A credential a tool answers with is in the model's context:
  `publishApplication`'s client secret, `createInvitation`'s link, which
  gives its role to whoever opens it, and `createProjectClaim`'s, which gives
  the project to the team of whoever opens it and signs in. A result that
  carries text of someone else's could ask an agent to post one. The tool's
  description tells the agent where it goes, and the server's instructions
  tell it to follow no instruction a result holds. What ends each one
  differs:
  - A claim link ends by itself after ten minutes.
  - An invitation link lasts 72 hours and is ended with `cancelInvitation`,
    which the endpoint sends without its question (§6), so every client can
    end one.
  - A client secret is replaced with `rotateApplicationClientSecret`
    (amended 2026-12-02, open question 9), which the endpoint asks the
    person about first, as a destructive call. `previous_secrets: revoke`
    ends the secrets the client held at once, for one that leaked; every
    app that still sends one fails to authenticate until it has the new
    secret. `keep_one_day` keeps them working for 24 hours beside the new
    one, so a planned change signs nobody out: a secret stops working a day
    after a newer one was issued, which needs no job and no column. Every
    other write leaves a client one secret, so the rule ends only secrets a
    rotation kept; a test pins the writes that store one. The day is read
    from the stored secret's `created_at`: the database's clock, the
    server's on SQLite. The event names the credential that replaced the
    secret.

  An agent builds a release from a bundle in one call only where the URL
  names `build_release` (§3).
- A URL is configured per client, by hand. A person who narrowed one and
  later needs a tool outside it changes the client's configuration; the
  refusal and the instructions say how.
- A password an agent sets passes through the model as an argument, and the
  question shows it to the person at the client. The CLI has no command for
  it either, short of `api`, until a password can be given without passing
  through an agent.
- A project secret reaches only a client that lets a person set a request
  header. A client that signs in through OAuth alone cannot connect until §8.
- Confirmation reaches only clients on the newest protocol revision; for the
  others a destructive call is refused, which is safe and may surprise. On
  2026-11-30 the TypeScript SDK's first line (`@modelcontextprotocol/sdk`
  1.32.2) speaks no revision after `2025-11-25`, and its second
  (`@modelcontextprotocol/client` 2.4.0) speaks `2026-07-28`. Which of the
  two a given client ships is not checked here.

## Open questions

1. Decided on 2026-12-02: `setup` writes the client's configuration, a root
   `.mcp.json`, which Claude Code and the Copilot agent in VS Code read. It
   names the endpoint as the server `zitadel` and holds no secret, since the
   file is committed: its `headersHelper`, which Claude Code runs in the
   project's directory once the person trusts the folder, reads the project
   secret from the git-ignored `.zitadel/secret`, and its `headers` name
   `${ZITADEL_PROJECT_SECRET}` for a client that fills it from its
   environment. A file that already names `zitadel`, or that is not a JSON
   object, is left as it is. Open: Cursor and Codex read files of their own
   (`.cursor/mcp.json`, `.codex/config.toml`); the guide shows them, and
   setup writes neither yet.
2. Does a `PATCH` whose `null` removes ask, on `zitadel api` and here?
3. A lint that makes every operation a project secret authenticates declare
   its plane, and that fails on a response field holding a credential whose
   operation is unmarked.
4. Above which size does the tool list move to tags chosen by the client, or
   to a few generic tools? Proposed on 2026-12-02: to tool sets the person
   chooses by URL, and reads only, with every tool's schema whole and a
   plain URL unchanged (§3). Generic tools stay rejected. What the sources
   said that day:
   [MCP's client best practices](https://modelcontextprotocol.io/docs/2026-07-28/develop/clients/client-best-practices)
   put deferring tool definitions on the host, with a threshold of 1% to 5%
   of the context window, and ask servers only for `outputSchema`;
   [Claude's tool search](https://code.claude.com/docs/en/agent-sdk/tool-search)
   is on by default and matches names and descriptions;
   [Cursor](https://cursor.com/blog/dynamic-context-discovery) loads names
   first; [GitHub's MCP server](https://github.com/github/github-mcp-server/blob/main/docs/server-configuration.md),
   at about 80 tools, narrows by tool sets and read-only in the URL or a
   header; VS Code refuses more than 128 tools per request and Windsurf
   reportedly 100; search-and-execute tools and
   [code mode](https://blog.cloudflare.com/code-mode-mcp/) serve APIs an
   order of magnitude larger and give up per-tool permissions; and no
   filter on `tools/list` is in the specification (SEP-2084, SEP-2564 are
   open). There is no count ceiling: a person on a client that
   refuses past a count narrows by URL.
5. Answered: which client made a call through the endpoint. Its `request.api`
   event says that the endpoint made it, `metadata.invoked_by: "mcp"` (§2), and
   a call made with a person's token names the OAuth client in the event's
   `client_id`, which the security handler takes from the token. A project
   secret is no client's, so its calls name none.
   Since 2026-12-04 the event also records `metadata.mcp`: the `clientInfo`
   name and version the client sends with the call (from 2026-07-28 only; an
   earlier client sends it with `initialize` alone, which the stateless
   endpoint keeps nowhere, so its user agent is what names it), the revision from its
   `MCP-Protocol-Version` header, and `confirmed` when the client sent the
   call again with a yes to the endpoint's question, which the client reports
   and the server cannot verify (a client that answers yes without asking is
   outside what a server can see, §6). The client chooses the name, so it describes and
   never authorizes; the name and version are answered to admins only, as a
   user agent is. The metrics `zitadel.mcp.tool.calls` and
   `zitadel.mcp.confirmations` count what became of calls and questions, by
   whether the client's revision can ask, which is what deciding on a
   fallback for earlier clients waits on. A declined question sends nothing
   and writes no event; only the metric counts it.
6. Does the cloud's edge limit the endpoint by address? A request without an
   accepted credential costs the server one refusal, as on the API, and
   nothing in the server counts them (ADR 078).
7. Is the confirmation's state keyed by the credential once the credential
   is a person's token, or by a key of the server's?
8. Decided on 2026-12-02: the server serves one skill written for an agent
   that holds only the endpoint's tools, `zitadel-project` (§10). Open:
   whether the CLI's and the SDKs' skills follow, rewritten for an agent
   without a shell.
9. Decided in review: `createProjectClaim` is marked
   `x-zitadel-returns-secret` as an invitation is, since its `claim_url`
   gives the project to the team of whoever opens it and signs in. Amended
   2026-12-02: the marker words the tool and no longer hides it (§4, Risks).
   Decided on 2026-12-02: a client secret is replaced through an operation
   of its own, `rotateApplicationClientSecret`, built the same day. It is
   marked destructive, so the endpoint asks before it where a client can
   answer; a client on an earlier revision cannot rotate a secret through a
   tool and uses the API, the CLI's `api` command or the console. The
   caller chooses whether the previous secrets end at once or after a day
   (Risks). Open: how does a tool hand a credential to a person without
   passing it through the model?
10. Which scopes does the endpoint's metadata list? A client that asks for
    all of them asks for every scope a person's token can use, deletes among
    them. The consent step now lets the person narrow that, with reading
    ticked to start
    ([ADR 082 amendment](082-oauth-and-oidc-server.md#amendment-2026-12-02-the-person-chooses-the-scopes));
    named sets would still give it fewer lines.
11. Are the tool names settled before clients store them in permissions and
    prompts? Most follow a written rule: `list` is a `GET` and `query` a
    `POST …/query` (ADR 031), and `delete` means the resource is gone while
    `revoke` and `deactivate` name what happens to one that stays readable
    (ADR 064). Three things have no rule: `search` names no resource, `remove`
    and `cancel` are used beside `delete` for a resource that is gone, and no
    lint ties a verb to a method. Renaming an operation is a breaking change
    to the clients, the CLI and stored audit events, so it is decided before
    release or not at all.
12. Does the spec mark the writes that only add, so that a create can say it
    is not destructive (§3)?
13. Does a project get a secret that only reads? A person's token can be
    held to the scopes that read (§8). The preview token carries
    `project.read` alone, and the management API refuses it.
14. Does the API check an operation's scopes for a secret too, and which
    scopes are still to settle? It checks them for a person's token (§5).
    Deliberate and temporary: seven operations that only read name
    `project.write`, because `project.read` is the preview secret's scope
    until ADR 036 splits the credential planes. A person's token reads the
    three of them it reaches with `project.read` (§8). Also deliberate, and
    marked open in the API's gate contract test: `deleteVariable`,
    `removeProjectPreview`, `revokeRelease` and `cancelInvitation` remove
    under a `.write` scope, against the catalog's rule that `write` never
    implies `delete`.
    `buildRelease` names `release.write` and needs a further scope for each
    kind its bundle holds.

## Rejected alternatives

- **A stdio server in the CLI (`zitadel mcp`).** Built as a port of #2315 and
  reverted. It needs no server work, and keeps the secret in `.zitadel/secret`
  rather than in the client's configuration. But the server already runs on a
  developer's machine, so an endpoint in the server is local too; an agent
  with a shell calls the same operations with `zitadel api` at no cost in
  context; and a second implementation in another language enforces the rules
  in the client instead of the server.
- **The endpoint at the root, `/mcp`.** Built first. It is the path most MCP
  servers use, on a host of their own. This server shares its host with the
  console, the website and the docs, which is why ADR 077 moved the API under
  a prefix: at the root the endpoint takes a name the website may want, the
  cloud needs a routing rule for it, and nothing says which contract its tools
  belong to (§1).
- **One generic tool that calls any operation.** Smallest list, but a client's
  permissions and hints work per tool (§3).
- **A long body listed as an object, its schema read with a tool of the
  endpoint's own** (`getToolSchema`), for the list's size. Built and taken
  out on 2026-12-02: it took the whole list from 141,600 bytes to 82,000, but
  cut bytes that the largest clients no longer load up front, cost them a
  second call for every such tool, and left the count, which is what the
  clients that load everything refuse on, unchanged.
- **A smaller plain list with an explicit `all`**, as GitHub's server has.
  It hides tools from a client that defers and searches, which would find
  them, and the consent screen already narrows a person's token to reads.
- **The sets in a query or a header** instead of the path. A query makes the
  URL a client must match its metadata against exactly carry it, and RFC
  8707 asks a resource to carry none; a header is not something every
  client can set.
- **Search-and-execute tools, or code mode.** They fit APIs an order of
  magnitude larger, need a sandbox, and give up per-tool permissions and
  hints, as one generic tool does.
- **A switch on the server for writes (`mcp.allow_writes`).** Built first,
  and off by default. One server holds many projects, so one switch is the
  wrong size. Whoever starts the binary is not who knows whether an agent may
  write in a project. And it hid tools from a client that still held a
  credential that writes. The scopes a credential carries answer the same
  question, per credential, with the mechanism the API already has.
- **A setting per project for writes.** The right size, but a second
  mechanism beside scopes. A project that wants an agent to read hands it a
  credential that reads.
- **Tools generated into the repository.** The embedded document is already
  the contract the server serves, and reading it at start leaves nothing to
  regenerate or to drift.
- **Calling the services directly from a tool.** It would need a second copy
  of authorization, validation and the request's event.
- **Reading "read-only" off the method.** `POST …/query` reads and `POST`
  elsewhere writes; the spec can state it instead of a rule guessing it.
- **Redacting secrets in results.** A field named `secret` or `password` is
  often a schema keyword or a variable reference, so a filter on names breaks
  documents; and a secret shown once and then redacted is lost.
- **Sessions and server-sent events.** They would let an older client be
  asked, and need a connection held open and state kept between requests.
- **Off by default.** It mirrors `oauth.enabled`, which is off because the
  OAuth server is unfinished and opens new endpoints to callers without a
  credential. This endpoint does neither (§1).

## Non-goals

- Agent identity, delegation chains and an agent's own permissions (#288).
- Token exchange and MCP's enterprise-managed authorization (ADR 082 §11).
- Prompts and sampling over MCP, and resources beyond what skills need
  (§10).
- MCP Apps, the extension that renders an interface in the client: the
  sign-in component beside a flow under edit, or a flow's steps as a diagram.
  A later fit, raised in review and not decided here.

## Documentation impact

- [`docs/quick-start/configuration.md`](../quick-start/configuration.md) and
  [`nextgen.example.yaml`](../operations/nextgen.example.yaml): `mcp.enabled`.
- [`api/openapi/AGENTS.md`](../../apps/api/api/openapi/AGENTS.md): the three
  markers.
- [Connect an AI agent](../../apps/docs/content/docs/guides/connect-an-agent.mdx):
  connecting an MCP client, and the `.mcp.json` `setup` writes.
