# ADR 105: SDKs for Securing MCP Servers: Authorization

> **Status:** Proposed  
> **Date:** 2026-12-28  
> **Context:** Customers securing their own MCP servers with Zitadel  
> **Related:** [ADR 104](104-mcp-server-sdk-authentication.md),
> [ADR 032](032-permission-catalogs.md),
> [ADR 034](034-external-permission-management.md)

This ADR proposes how our SDKs decide what a logged-in caller can do on a
customer's MCP server.

## Context

[ADR 104](104-mcp-server-sdk-authentication.md) covers who is calling. It does
not say what that caller can do. Ada can be logged in and still have no right to
delete the groceries list.

An agent acts quickly and can call any tool the server offers. Without a check
on each tool, every logged-in caller can do everything.

The MCP authorization specification handles only broad permissions, through
OAuth scopes. We found no official MCP extension that decides on one tool and
its arguments. Proposals for
[COAZ](https://github.com/modelcontextprotocol/ext-auth/issues/15) and
[AuthZEN](https://github.com/modelcontextprotocol/ext-auth/issues/14) are open,
and neither is accepted.

## Terminology

| Term | Definition |
| --- | --- |
| **Policy** | What a tool requires of its caller. |
| **Scope** | A permission written in the token, such as `todos:write`. |
| **Role** | A named job of the caller, such as `admin`, written in the token. |
| **Policy engine** | A service that answers whether a caller can do one action on one thing. |
| **AuthZEN** | A standard way to ask a policy engine that question. |
| **COAZ** | A description, on a tool, of which question to ask. |

## Proposal

### 1. The policy sits on the tool

A customer writes the policy where they declare the tool. The SDK checks it
before the tool runs. The tool code holds no permission checks.

```python
# Any logged-in caller
server.add_tool("read_list", read_list)

# Only administrators
server.add_tool("clear_all", clear_all, policy = roles("admin"))

# Only callers that the policy engine allows for this list
server.add_tool("delete_list", delete_list,
                policy = coaz("can_delete", "list", arg("listId")))

secured = secure(server, auth,
                 resource = "https://api.example.com/mcp",
                 authzen = "https://policy.example.com")
```

This is pseudocode. Names differ slightly in each language.

### 2. Two levels of decision

**Roles and scopes.** The answer is in the token, so the SDK decides alone. No
other service is called.

**A policy engine.** Some rules depend on the thing being acted on, such as one
list. A token cannot hold that, so the SDK asks a policy engine.

### 3. How a decision works

1. **The agent calls a tool.** The token has already been checked (ADR 104).

   ```json
   { "method": "tools/call",
     "params": { "name": "delete_list", "arguments": { "listId": "groceries" } } }
   ```

2. **The SDK reads the policy on that tool.**
   *Covered by the COAZ-MCP binding.*

   ```json
   { "net.openid.authzen/coaz-mcp": { "evaluation": {
       "subject":  { "type": "identity", "id": "$token.sub" },
       "action":   { "name": "can_delete" },
       "resource": { "type": "list", "id": "$params.arguments.listId" } } } }
   ```

3. **The SDK fills in the question** from the token and the arguments, and
   sends it to the policy engine.
   *Covered by the AuthZEN Authorization API.*

   ```http
   POST /access/v1/evaluation

   { "subject":  { "type": "identity", "id": "ada" },
     "action":   { "name": "can_delete" },
     "resource": { "type": "list", "id": "groceries" } }
   ```

4. **The policy engine answers.**

   ```json
   { "decision": false }
   ```

5. **The tool runs only if the answer is yes.** Otherwise the agent gets a
   refusal, and the customer's tool is never called.

### 4. Rules that always apply

- A tool with no policy needs a login and nothing more.
- No answer means no. If the policy engine cannot be reached, the call is
  refused.
- A tool that needs a policy engine cannot be called when none is set.
- A list of tools leaves out those the caller's roles do not allow. The owner
  of the server can show them all.
- Showing a tool in a list never allows a call.

### 5. The policy engine

The SDKs speak only AuthZEN. [OpenFGA](https://openfga.dev) is the first policy
engine we build for, and a customer can replace it with any engine that speaks
AuthZEN. The rules live in the policy engine, not in the SDK.

### 6. Standards

| Specification | Status |
| --- | --- |
| [AuthZEN Authorization API 1.0](https://openid.net/specs/authorization-api-1_0.html) | Final |
| [COAZ framework](https://openid.github.io/authzen/authzen-coaz-framework-1_0.html) | Working group draft |
| [COAZ-MCP binding](https://openid.github.io/authzen/authzen-coaz-mcp-binding-1_0.html) | Working group draft |

### 7. Not in the first version

- **All of COAZ.** The SDKs support a part of it, enough to describe the
  question a tool asks.
- **A policy engine inside Zitadel.** Zitadel's server does not answer AuthZEN
  requests today, so a customer runs their own.

## Why this approach

It builds on standards as far as they exist. OAuth scopes cover broad
permissions, and AuthZEN, a final standard, covers the question to a policy
engine. COAZ is the one description we found of how a tool call becomes that
question.

Scopes alone cannot express a rule about one thing, such as one list. Calling
one policy engine directly would tie every customer to it.

## Consequences

### Positive

- A reviewer can see what each tool requires, next to the tool.
- Simple rules need no extra service.
- A customer can change the policy engine without changing the server.

### Negative / Risks

- The COAZ drafts can change, and we will have to follow them. Tools that use
  only roles and scopes are not affected.
- The official MCP SDKs do not include COAZ as far as we know, so we carry it
  in our SDKs. This has not been checked for each SDK.
- Our SDKs have not been checked against the current COAZ-MCP draft.
- A policy engine decision adds a network call, and the customer must run the
  engine.
