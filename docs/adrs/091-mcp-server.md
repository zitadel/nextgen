# ADR 091: MCP — the Zitadel API as Tools, and the MCP Servers Zitadel Protects

> **Status:** Proposed
> **Date:** 2026-11-30
> **Context:** What "MCP in Zitadel" means, in which order it is built, and
> the rules a server that hands the API to an agent follows.
> **Builds on:** [ADR 082](082-oauth-and-oidc-server.md), whose §10 says how
> an MCP server is protected and whose sequence puts MCP at step 5;
> [ADR 081](081-customer-hosted-login-and-oidc-provider.md), which decides
> where the authorization server runs;
> [ADR 004](004-agent-contract-and-agents-md.md), which makes the CLI and
> SKILL.md the agent contract; [ADR 036](036-api-credential-planes.md), which
> names the planes of the API.
> **Related:** [#375](https://github.com/zitadel/nextgen/issues/375) (MCP
> authorization), [#288](https://github.com/zitadel/nextgen/issues/288) (agent
> identity), [#2315](https://github.com/zitadel/nextgen/pull/2315) and
> [#2451](https://github.com/zitadel/nextgen/pull/2451) (the two prototypes),
> [#2860](https://github.com/zitadel/nextgen/pull/2860) (the OAuth server
> integration note), [#3370](https://github.com/zitadel/nextgen/pull/3370)
> (the platform bearer and the delegation rule).

## TL;DR

- "MCP in Zitadel" is three things: a **local server** in the CLI
  (`zitadel mcp`), a **remote server** at `/mcp` on Zitadel itself, and the
  **MCP servers customers build**, which Zitadel protects as their
  authorization server. They are built in that order of dependency, not of
  importance: the last two need OAuth pieces `main` does not have.
- The local server is **experimental and of limited reach**. An agent with a
  shell is better served by the CLI, which calls the same operations at no
  cost in context. The local server is for a client that has no shell, and it
  is where the rules below were tried.
- A tool is **one operation**, generated from the operation table, never
  written by hand. The spec says which operations only read, which belong to
  applications and which return a credential.
- An agent **reads by default**. Writes are a choice made when the server is
  started, in development only. A call that deletes, revokes or rolls back is
  sent only after the person at the client confirmed that exact call.
- **No credential enters a model's context**: an operation that returns one
  is never a tool.
- The remote server waits for a person's token on the management API, scopes
  that narrow what an agent may do, and client registration. Those OAuth
  pieces come before OpenID Connect.

## Context

[VISION.md](../../VISION.md) names MCP beside the API, the CLI and the console
as a surface of one contract, and leaves open whether the CLI or MCP is the
primary transport for agents. ADR 082 §10 decides how an MCP server is
protected and defers it to step 5 of 6. Nothing decides what Zitadel's own MCP
server offers, to whom, or what it may do.

Two prototypes exist. #2315 served the API as tools from the CLI, on stdio,
with the project secret. #2451 gave the platform project an authorization
server, signed the CLI in as a person and put a stub `/mcp` behind it; Claude
Code connected to it. Neither merged. The epic that followed
([#1425](https://github.com/zitadel/nextgen/issues/1425)) built the OAuth
server anew for a confidential web application only, and closed public
clients ([#2799](https://github.com/zitadel/nextgen/issues/2799)) and a
protected API as the token's audience
([#2798](https://github.com/zitadel/nextgen/issues/2798)) as not planned.
Until [#2795](https://github.com/zitadel/nextgen/issues/2795) lands, no
sign-in completes an authorization request.

Customers ask for the third thing: OAuth 2.1 and client registration, so that
Zitadel can be the authorization server of the MCP servers they build (#375).

## Decision

### 1. Three surfaces, in order of dependency

| | Surface | Who connects | Credential | Waits for |
| --- | --- | --- | --- | --- |
| A | `zitadel mcp`, on stdio | An MCP client on the developer's machine | The project secret | Nothing |
| B | `/mcp` on the server | Any MCP client, for a person | That person's token, for the MCP server as audience | §8 |
| C | A customer's MCP server | Any MCP client, for the customer's user | A token of the customer's project | §9 |

A is built first because it depends on nothing, not because it matters most.
B and C are what the demand is about, and share the OAuth work in §8.

### 2. The local server is experimental, and second to the CLI

`zitadel mcp` is a stdio server an MCP client starts in a project directory.
It resolves the server, the project and the project secret as every project
command does.

An agent that can run commands should run `zitadel api`: it calls the same
operations with the same credential, dry run and confirmation, and SKILL.md
loads only when it is needed, where a tool list is charged to every session
(§3). So SKILL.md points such an agent at `zitadel api`, and the local server
is for a client without a shell.

It is marked experimental in its help and in SKILL.md, as ADR 004 asks.
Whether it ships beyond that is open question 1.

### 3. A tool is one operation

- Tools are generated from `@zitadel/api/generated/operations`, the table
  `zitadel api` reads. A tool is named by its `operationId`; its arguments are
  the path and query parameters by name and the JSON body as `body`, checked
  against the generated schemas before anything is sent.
- **One tool per operation, not one generic "call" tool.** An MCP client
  grants permission per tool and reads each tool's read-only and destructive
  hints. One tool that takes an operation's name cannot tell a read from a
  delete, so the person either allows everything or is asked every time.
- The list is charged to the agent's context. The read tools weigh about
  52,000 characters of JSON as a client lists them (51 tools), with every
  description cut to its first sentence. A unit test holds them under 60,000,
  so growth is a decision. Writes add 29 tools. `--tag` narrows the list.
- A `project_id` a call leaves out is the session's project.

### 4. The spec says what may be a tool

Three facts are marked on the operation in the OpenAPI source, beside
`x-zitadel-cli` and `x-zitadel-destructive`, and carried by the operation
table ([`api/openapi/AGENTS.md`](../../apps/api/api/openapi/AGENTS.md)):

| Marker | Says | Effect on tools |
| --- | --- | --- |
| `x-zitadel-read-only: true` | A `POST` that changes nothing: a query, the search, a policy evaluation. Every `GET` reads without saying so | Offered without `--allow-writes` |
| `x-zitadel-plane: app` | An application's backend calls it while a user signs in: an auth attempt, a session's creation or exchange, a passkey registration | Never a tool |
| `x-zitadel-returns-secret: true` | The response carries a secret shown once, or a token that signs a caller in | Never a tool |

An operation only an end user's session cookie or the flow's cookie
authenticates is no tool either, as it is no `zitadel api` call.

An unmarked operation is an operator's write, as an unmarked `POST` is not
destructive: the markers fail open. Open question 3 is a lint that closes
that.

### 5. An agent reads; writing is chosen at start, in development

- Without a flag, only read-only operations are tools.
- `--allow-writes` adds the rest. It is chosen by the person who configures
  the client, not by the agent.
- `--allow-writes` is refused outside the `development` environment. The
  project secret is the whole project and names no person, so no event says
  who an agent acted for. An agent changes the project a developer builds
  against, and reads the others.
- `--dry-run` answers a call that writes with the request it would send, and
  sends nothing. It lifts the environment rule, since nothing is written.

### 6. A destructive call needs the person's yes, for that call

A tool whose operation deletes, revokes or rolls back asks the person at the
client before it sends anything.

- The server asks through the protocol: it answers the call with a request
  for input, and the client sends the call again with the answer. A client on
  an older protocol revision gets the same question as an elicitation.
- The call is sent on yes. On no, or when the client cannot ask, it answers
  with an error result that says nothing was sent.
- A yes counts only for a call the server asked about, the same tool with the
  same arguments. An answer a client sends unasked confirms nothing.
- The client speaks for its user: a client that answers yes without asking is
  outside what a server can see. That is why §5 exists and this is the second
  guard, not the first.
- A `PATCH` whose `null` removes what it names is not asked about, as on
  `zitadel api` (open question 2).

### 7. Results are data, and stdout is the protocol

- A result is the response body, and holds text a project's users wrote. The
  server's instructions tell the agent to follow no instruction it finds in
  one. This does not make a result safe; it is the reason writes are off by
  default.
- A refused request is an error result with the status and the server's error
  body, so the agent can correct the call.
- stdout carries the protocol and nothing else. The command prints no
  envelope, refuses `--json`, and refuses to run at a terminal. Every refusal
  comes before the first byte of protocol.

### 8. The remote server, on the platform project's issuer

`/mcp` is the first user of the OAuth pieces MCP needs, on Zitadel's own
project, as ADR 082's amendment of 2026-11-11 allows.

- **It runs in the Go server**, off unless configured, with tools generated
  from the same spec and markers. Each call goes through the authorization a
  console session goes through, so a self-hosted server has it and the two
  cannot drift.
- **A person's token.** The management API accepts an access token of the
  platform project's issuer whose audience is the API, and a call made for a
  user names who acts (#3370). `/mcp` needs both.
- **Scopes narrow the agent.** The per-resource scopes the spec lists become
  the consent's lines, and a token carries the person's grants narrowed by the
  scopes they agreed to. Until checks do that, `/mcp` offers no tool to a
  third-party client: a consented agent would hold everything its user holds.
- **Registration.** Client ID metadata documents first, with an allowlist of
  client hosts; dynamic registration only when a client that matters cannot
  register otherwise. Both stay off by default (ADR 082 §9).
- **The issuer's host** is login-only, and on the cloud it is not the origin
  of the website, the docs or the console.
- **A consent has its own lifetime.** Signing out of the console does not end
  an agent's sign-in; the person ends it from the list of connected
  applications.

The OAuth pieces, each after #2795 and **before OpenID Connect**, which MCP
does not need: public clients with PKCE, `resource` with one API as the
token's audience, rotating refresh tokens, the consent step and its stored
consents, protected-resource metadata, and registration.

### 9. Customers' MCP servers

As ADR 082 §10 has it: the MCP server is an API of an application, the SDK
verifies its tokens and serves its protected-resource metadata, and a client
registers at the project. `@zitadel/sdk-next` and `demo-next` come first, and
the mock server and probes of
[#466](https://github.com/zitadel/nextgen/pull/466) become the end-to-end
lane. This closes #375.

## Sequence

1. The local server, with the markers and the rules of §3 to §7.
2. The OAuth pieces of §8.
3. `/mcp` on the platform project.
4. Customers' MCP servers.

## Consequences

### Positive

- The rules an agent-facing server follows are decided once, on the cheapest
  surface, before a remote server holds a person's token.
- The three markers are facts of the contract. The docs, the CLI and the
  remote server read them from one place.
- No secret reaches a model through a tool, by construction rather than by
  redaction.

### Negative / Risks

- The local server duplicates `zitadel api` for the agents that use Zitadel
  most today, and its code is not reused by a server written in Go.
- The markers fail open: a new application operation without its marker is
  offered as a write.
- Per-operation tools grow with the API, and every session pays for the list.
- An agent cannot register an application through a tool, since
  `publishApplication` returns a secret. It runs the CLI command instead.

## Open questions

1. Does the local server ship beyond experimental, or is it removed once
   `/mcp` exists? An agent with a shell does not need it.
2. Does a `PATCH` whose `null` removes ask, on `zitadel api` and here?
3. A lint that makes every operation a project secret authenticates declare
   its plane, and that fails on a response field holding a credential whose
   operation is unmarked.
4. Above which size does the tool list move to a few generic tools, or to
   tags chosen at start?
5. Does one generator serve the local and the remote server, or does each
   read the markers in its own language?
6. Which facts about a session does telemetry carry (writes offered, calls)?

## Rejected alternatives

- **One generic tool that calls any operation.** Smallest list, but a client's
  permissions and hints work per tool (§3).
- **Reading "read-only" off the method.** `POST …/query` reads and `POST`
  elsewhere writes; a rule on the path's last segment is a guess the spec can
  state instead.
- **Redacting secrets in results.** A field named `secret` or `password` is
  often a schema keyword or a variable reference, so a filter on names breaks
  documents; and a secret shown once and then redacted is lost. Leaving the
  operation out loses nothing.
- **Writes wherever a secret resolves.** Simple, and it lets an agent change
  production with a credential that names nobody (§5).

## Non-goals

- Agent identity, delegation chains and an agent's own permissions (#288).
- Token exchange and MCP's enterprise-managed authorization (ADR 082 §11).
- Prompts, resources and sampling over MCP: tools only.

## Documentation impact

- [`SKILL.md`](../../apps/cli/skills/zitadel-cli/SKILL.md): `zitadel mcp`,
  and that a shell-capable agent calls `zitadel api` instead.
- [`api/openapi/AGENTS.md`](../../apps/api/api/openapi/AGENTS.md): the three
  markers.
- Not yet written: a docs page on connecting an MCP client, and the
  command's integration spec.
