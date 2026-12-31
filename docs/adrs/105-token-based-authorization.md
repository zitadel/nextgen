# ADR 105: Authorization for APIs and MCP Servers 1: Token-based

> **Status:** Proposed
> **Blocked by:** the Zitadel server does not yet issue tokens for a customer’s own API, and tokens do not carry roles
> **Date:** 2026-12-30
> **Context:** A valid login token shows who the caller is, not what the caller can do.
> **Related:** [ADR 082 (the OAuth and OpenID Connect server)](082-oauth-and-oidc-server.md), section 5 on protected APIs and scopes; [ADR 034 (external permission management)](034-external-permission-management.md); [ADR 104 (securing MCP servers)](104-sdks-for-securing-mcp-servers.md); [ADR 106 (policy-based authorization)](106-policy-based-authorization.md)

## Context

This is the first of two ADRs on authorization (deciding what a caller may do). The second is ADR 106 (policy-based authorization).

Zitadel SDKs let developers add login to an application and protect its APIs and MCP servers. An API takes calls from apps. An MCP (Model Context Protocol) server offers tools that an AI agent calls on behalf of a user. A route is one address of an API. Some routes and tools only read data. Others change or delete it.

A login token alone does not tell the application which routes or tools this caller may use. Without a further check, every signed-in user, and every app or agent that they connect, can use all of them.

Two limits apply to a call. For example, a user’s role allows deleting lists. The user can still connect an agent whose scope allows only reading them.

A token never says who owns one particular thing, such as list 7.

### Terminology

| Term | Meaning |
|---|---|
| Token | A short-lived proof of login that is sent with each call. |
| Role | What the user can do. |
| Scope | What the app or agent was granted. |

## Decision

### What this needs before it works

| Needed | For what | Exists today |
|---|---|---|
| The Zitadel server issues tokens for a customer’s own API | Scope rules | No |
| Tokens carry roles ([issue 425](https://github.com/zitadel/nextgen/issues/425)) | Role rules | No |

### 1. What the SDKs do

The SDKs will authorize each call with the scopes and roles in the login token. Until the two needs above are met, a tool or route with such a rule refuses every call.

### 2. Which SDKs

The same SDKs as in ADR 104 (securing MCP servers): TypeScript, Python, C#, Go, Rust, Swift, Java, PHP and Kotlin.

### 3. What a customer writes

This tool names the role `editor` and the scope `lists:write`:

```ts
server.registerTool("delete_list", {
  _meta: create({ roles: ["editor"], scopes: ["lists:write"] }),
}, deleteList);
```

For an API, the developer names the scopes and wraps the route in a check:

```ts
const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
  scopes: [ZitadelScope.from("orders:read")],
});

export default wrap(orders.guard(), handler);
```

### 4. How it works

The developer names the roles and scopes on each tool or route. The SDK checks them before the code of the tool or route runs.

```mermaid
flowchart LR
  c[Client app]
  subgraph api[Customer's API]
    s[Zitadel SDK: checks roles and scopes]
    h[Route]
  end
  c -->|request + token| s
  s -->|allowed| h
```

```mermaid
flowchart LR
  a[AI agent]
  subgraph mcp[Customer's MCP server]
    s[Zitadel SDK: checks roles and scopes]
    t[Tool]
  end
  a -->|tool call + token| s
  s -->|allowed| t
```

### 5. Rules that always apply

- The caller needs all of the named roles and all of the named scopes. Otherwise the SDK refuses the call.
- A tool without a rule still needs a valid token. Any logged-in caller can use it.

### 6. Not in the first version

- Rules about one particular thing, such as who owns a list. They stay in application code.
- Rules that change without a new release. ADR 106 (policy-based authorization) covers both.

## Consequences

### Positive

A check needs no extra service and no network call. A customer adds it to a tool or route with one line.

### Negative

A removed role stays in effect until the token expires. A change to a rule needs a new release of the application. Role and scope rules do not work until the needs above are met.

### Neutral

Customers who need rules about one particular thing can later add policies (ADR 106, policy-based authorization).

## Alternatives considered

### Rules written in each tool

Developers write the checks as code inside each tool or route. The checks are then spread across the application, they are hard to review, and one is easy to forget.

### Policies only

Every check goes to a policy engine (ADR 106, policy-based authorization). The customer would then have to run a policy engine even for a simple role check.
