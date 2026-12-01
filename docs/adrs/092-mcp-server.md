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
  client confirmed that exact call.
- **No credential enters a model's context**: an operation that returns one
  is never a tool.
- The MCP servers **customers build** are the other half: Zitadel protects
  them as their authorization server (ADR 082 §10), on the same OAuth pieces.
- **Agent Skills** over MCP's Skills extension are wanted on the same
  endpoint, and not built yet (§10).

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
- The API's answer is the result: the response body on success, and for a
  refused request an error result with the status and the API's error body,
  whose code lets the agent correct the call.
- A `project_id` a call leaves out is the credential's project. A required
  body left out is the empty document, as on the CLI's `api` command.
- An argument the operation does not take, and a path value that is empty, a
  dot path or holds a control character, is refused before anything is sent.
  A slash in a path value is escaped, so a call cannot name another
  operation's path.

### 3. One tool per operation, and the list has a budget

- **One tool per operation, not one generic "call" tool.** An MCP client
  grants permission per tool and reads each tool's read-only and destructive
  hints. One tool that takes an operation's name cannot tell a read from a
  delete, so the person either allows everything or is asked every time.
- **A tool takes its words from the spec.** Its name is the `operationId`,
  its title the summary, and its description the first sentence of the
  operation's description, which the spec writes to stand alone. A model
  reads the description and a person the title, so a test holds that the
  title opens with the verb the name opens with.
- The list is charged to the agent's context. A credential that carries
  every scope is shown 75 tools, about 124,000 bytes of JSON, with every
  parameter's description cut to its first sentence and every example
  dropped. A test holds the list under 130,000, so growth is a decision (open
  question 4). A credential with fewer scopes is shown fewer.
- **The list is the caller's to keep.** Its result says `cacheScope: private`
  and a `ttlMs` of five minutes (revision `2026-07-28`): the client that
  asked may keep it, and nothing between it and the server may hand it to
  another caller, since the credential's scopes decide it (§5). For one
  credential the list changes only with the server's version. The protocol's
  default, `public`, would be wrong here.
- **One tool may weigh 16,000 bytes at most.** An operation whose tool would
  weigh more is not a tool, and a test names each one. Today that is
  `buildRelease`: its input repeats the schema of every kind of config, which
  made it 35,000 bytes, more than a fifth of the list, and it takes the files
  of `.zitadel/` as written on disk, which an agent with a shell sends with
  the CLI. An agent without one publishes each kind with its own tool and
  calls `createRelease`.
- **A hint claims only what the spec says.** A read is marked read-only and
  closed to the world outside the server. A write the spec marks destructive
  is marked destructive. Every other write carries neither hint, so a client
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
| `x-zitadel-returns-secret: true` | The response carries a secret shown once, a link that gives a role to whoever opens it, or a token that signs a caller in | Never a tool |

An operation is a tool only when a project secret authenticates it: one only
a session cookie authenticates, one that reads the flow's cookie, and one that
needs no credential are not.

An unmarked operation is an operator's write, as an unmarked `POST` is not
destructive: the markers fail open. Open question 3 is a lint that closes
that.

### 5. The credential's scopes decide what a client is shown

- **Every operation names the scopes it needs** in the spec, under `oauth2`:
  `user.read`, `user.write`, `user.delete` and so on. The endpoint shows a
  client a tool only when its credential carries every scope of the tool's
  operation, by the rule the API checks a scope with. No setting of the
  server adds or hides a tool.
- **The list is narrowed; authorization stays the API's** (§2). A call to a
  tool a client was not shown is still the operation's own request, and the
  API answers it by its own checks.
- **The API does not check an operation's scopes yet.** It authorizes a call
  by the credential's ceiling and the caller's grants, and checks a scope in
  two places only: where an `expand` reads a related resource, and for each
  kind of resource a release bundle holds. The scope names are the
  [system permission catalog](../design/api/system-permission-catalog.md)'s,
  which says of itself that a declared scope is not an enforced one and
  leaves open where the check belongs. Nothing is exposed today, since the
  only credential the API takes covers every scope. Before a narrower one
  reaches it, the API must check each operation's scopes itself, or a client
  could call what it was not shown (open question 14).
- **Who may write is decided where an agent is connected.** A client that
  signs a person in asks for the scopes it wants, the person agrees to them,
  and the token carries them (§8). An agent that asked to read is shown the
  tools that read.
- **Today the only credential is a project secret, and it covers every
  scope.** It carries two, `project.write` and `project.read`, and the API
  reads `project.write` as all of them until credentials with single scopes
  exist. So a client that holds one is shown every tool,
  writes among them, as the CLI with that secret can call every operation.
  An agent that should only read needs a credential that only reads, and the
  management API takes none yet (open question 13).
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

- The server answers the call with a question, and the client sends the call
  again with the answer (the protocol's multi round-trip requests, revision
  `2026-07-28`). On yes the request is sent. On no it answers with an error
  result that says nothing was sent.
- The question names the operation, the request it sends and the arguments
  as given, since the path alone does not say which project, release or
  target a call names. The arguments are the client's text: they are shown
  as JSON in ASCII, so no character in them rearranges the question, and cut
  at 600 bytes. A number is shown, and bound to the question, as it was
  written.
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
  on. It gets an error result that says so, and nothing is sent.
- The client speaks for its user: a client that answers yes without asking is
  outside what a server can see. That is why §5 exists and this is the second
  guard, not the first.
- A `PATCH` whose `null` removes what it names is not asked about, as on the
  CLI's `api` command (open question 2).

### 7. No sessions, a bearer, and results that are data

- **Streamable HTTP without sessions, answering JSON.** A request holds no
  connection open, which a serverless host can serve, and it is where the
  protocol is heading. `GET` and `DELETE` answer 405.
- **The credential is a bearer on every request.** A request without one gets
  `401` and a `Bearer` challenge. A credential the server refuses gets `401`.
  A server that could not check it answers `500` with words of its own: a
  `401` during an outage would tell every client its credential is dead.
- **A result is data.** It holds text a project's users wrote, and the
  server's instructions tell the agent to follow no instruction it finds in
  one. That does not make a result safe; it is why a client asks its user
  before a write, and why a destructive call asks through the endpoint (§6).

### 8. A person's token, on the same endpoint

The endpoint takes whatever the API takes. Once the management API accepts an
access token of the platform project's issuer and a call made for a user names
who acts (#3370), the endpoint does too, and gains:

- **Scopes that narrow the agent.** The per-resource scopes the spec lists
  become the consent's lines, and a token carries the person's grants narrowed
  by the scopes they agreed to. Until checks do that, no third-party client
  gets a tool: a consented agent would hold everything its user holds.
- **Discovery and registration.** Protected-resource metadata named in the
  `401` challenge, client ID metadata documents first with an allowlist of
  client hosts, and dynamic registration only when a client that matters
  cannot register otherwise: the protocol deprecated it in revision
  `2026-07-28`. Both stay off by default (ADR 082 §9).
- **One protected resource.** The protocol has an MCP server accept only
  tokens issued for it and pass no token on. A tool call hands the caller's
  token to the API in-process, so either the endpoint and the management API are one
  resource with one audience, or every call exchanges its token (open
  question 10).
- **A login-only issuer host**, which on the cloud is not the origin of the
  website, the docs or the console.
- **Consents with their own lifetime.** Signing out of the console does not
  end an agent's sign-in; the person ends it from the list of connected
  applications.

The OAuth pieces this needs come after
[#2795](https://github.com/zitadel/nextgen/issues/2795) and **before OpenID
Connect**, which MCP does not need: public clients with PKCE, `resource` with
one API as the token's audience, rotating refresh tokens, the consent step and
its stored consents, protected-resource metadata, and registration.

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

The endpoint will also serve [Agent Skills](https://agentskills.io/specification)
through MCP's
[Skills extension](https://modelcontextprotocol.io/extensions/skills/overview)
(`io.modelcontextprotocol/skills`, SEP-2640). A client that connects then
learns how to work with Zitadel from the server it talks to, at the version it
talks to, without a separate install. It is wanted and not built.

- **What it takes.** The server declares the `resources` capability and the
  extension in `server/discover`, answers `skills/list` and `skills/get`, and
  serves each skill's `SKILL.md` and supporting files through
  `resources/read`, under the `skill://` scheme.
- **A skill ships in the binary.** A host follows a skill, and must follow
  nothing a project stores (§7). So no skill is read from a project's data,
  and a project cannot add one.
- **The repository already has the skills**: the CLI's (`zitadel-cli`) and one
  per SDK. Which of them a server serves is open question 8.
- **The library has the parts, not the extension.** The Go SDK at v1.9.0 does
  not implement it, and the extension's own page says SDK and host support is
  still being implemented. The SDK does register custom methods
  (`AddReceivingCustomMethod`), declare an extension among the capabilities
  (`ServerCapabilities.AddExtension`) and serve resources, which is what the
  extension is made of. So it can be built now, without waiting.

## Sequence

1. `/api/v1/mcp` on the server with a project secret, and the rules of §2 to §7.
2. The OAuth pieces of §8.
3. A person's token on the endpoint, on the platform project's issuer.
4. Customers' MCP servers.
5. Skills on the endpoint (§10). It depends on none of 2 to 4, and can move
   ahead of them.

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
- An agent cannot register an application, create an invitation or start a
  project's claim through a tool, since `publishApplication` returns a secret,
  `createInvitation` a link that gives its role to whoever opens it, and
  `createProjectClaim` a link that gives the project to the team of whoever
  opens it and signs in. A result that carries text of someone else's could
  ask an agent to make such a link and post it. The agent uses the CLI
  command instead, which hands the link to the person at the terminal. Nor
  can it build a release from files in one call (§3).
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

1. Does `setup` write the client's configuration?
2. Does a `PATCH` whose `null` removes ask, on `zitadel api` and here?
3. A lint that makes every operation a project secret authenticates declare
   its plane, and that fails on a response field holding a credential whose
   operation is unmarked.
4. Above which size does the tool list move to tags chosen by the client, or
   to a few generic tools?
5. Does an event say that its request came through the endpoint, and from
   which client? Today it does not. A tool call is recorded as the
   operation's own `request.api` event, with the caller, the client's address
   and user agent, and the request ID of the MCP request that carried it
   (§2), which is the one thing that ties it to the endpoint.
6. Does the cloud's edge limit the endpoint by address? A request without an
   accepted credential costs the server one refusal, as on the API, and
   nothing in the server counts them (ADR 078).
7. Is the confirmation's state keyed by the credential once the credential
   is a person's token, or by a key of the server's?
8. Which skills does the server serve (§10): the CLI's and the SDKs' as they
   are, which assume a shell and a project directory, or ones written for an
   agent that holds only the endpoint's tools?
9. Decided in review: `createProjectClaim` is no tool. Its `claim_url` gives
   the project to the team of whoever opens it and signs in, so it is marked
   `x-zitadel-returns-secret` as an invitation is (§4, Risks).
10. Are the endpoint and the management API one protected resource with one
    audience (§8), or two, with a token exchange on every call?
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
13. Which credential only reads, before a person's token exists? The preview
    token carries `project.read` alone, and the management API refuses it.
14. Where does the API check an operation's scopes, and which scopes are
    still to settle? The permission catalog leaves the place open. Deliberate
    and temporary: seven operations that only read name `project.write`
    (`getProject` and `search` among them), because `project.read` is the
    preview secret's scope until ADR 036 splits the credential planes, so a
    credential that only reads is shown none of them. Also deliberate, and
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
- Not yet written: a guide in the docs site on connecting an MCP client.
