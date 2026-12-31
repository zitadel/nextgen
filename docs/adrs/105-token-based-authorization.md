# ADR 105: Authorization for APIs and MCP Servers 1: Token-based

> **Status:** Proposed
> **Date:** 2026-12-30
> **Context:** A valid login token shows who the caller is, not what the caller can do.
> **Related:** ADR 082 (the OAuth and OpenID Connect server), section 5 on protected APIs and scopes; ADR 034 (external permission management); ADR 104 (securing MCP servers)

## Context

Zitadel SDKs let developers add login to an application and protect its APIs and MCP servers. An API takes calls from apps. An MCP server offers tools that an AI agent calls on behalf of a user. Some routes and tools only read data. Others change or delete it.

A valid login token shows who the caller is. It does not show that this caller can use this route or tool. Without a further check, every signed-in user, and every app or agent that they connect, can use all of them.

Two limits apply to a call. Roles say what the user can do. Scopes say what the app or agent was granted. A user who can delete lists can still connect an agent that only reads them.

The new Zitadel server does not yet accept a customer’s own API, so a token cannot carry the customer’s own scopes. Tokens do not carry roles yet either, which is tracked in [issue 425](https://github.com/zitadel/nextgen/issues/425). Rules about one particular thing, such as who owns list 7, are not in a token at all.

## Decision

The SDKs will authorize each call with the scopes and roles in the login token. Scope rules work once the server accepts a customer’s API, and role rules once tokens carry roles. Until then such a rule refuses every call.

- The developer names the roles and scopes on each tool or route.
- The SDK checks them before the handler runs.
- A tool without a rule needs a valid token.
- A rule about one particular thing stays in application code.

```mermaid
flowchart LR
  c[Client app] -->|request + token| s[Zitadel SDK: checks roles and scopes]
  subgraph api[Your API]
    s -->|allowed| h[Your route handler]
  end
```

```mermaid
flowchart LR
  a[AI agent] -->|tool call + token| s[Zitadel SDK: checks roles and scopes]
  subgraph mcp[Your MCP server]
    s -->|allowed| t[Your tool]
  end
```

Otherwise the SDK refuses the call.

```ts
server.registerTool("delete_list", {
  _meta: create({ roles: ["editor"], scopes: ["lists:write"] }),
}, deleteList);
```

An API names what its routes need in the same way:

```ts
const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
  scopes: [ZitadelScope.from("orders:read")],
});

export default wrap(orders.guard(), handler);
```

ADR 106 (policy-based authorization) covers rules that change without a release of the application.

## Consequences

### Positive

A check needs no extra service and no network call. A customer adds it to a tool or route with one line.

### Negative

A removed role stays in effect until the token expires. A change to a rule needs a new release of the application. Role rules do not work until tokens carry roles ([issue 425](https://github.com/zitadel/nextgen/issues/425)), which nobody is assigned to.

### Neutral

Rules about one particular thing, such as who owns a list, stay in application code until a customer adds policies (ADR 106, policy-based authorization).

## Alternatives considered

### Rules written in each tool

Developers write the checks as code inside each tool or route. The checks are then spread across the application, they are hard to review, and one is easy to forget.

### Policies only

Every check goes to a policy engine (ADR 106, policy-based authorization). The customer must then run one more program, also for a rule as simple as a role.
