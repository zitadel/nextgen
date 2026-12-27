# ADR 104: SDKs for Securing MCP Servers: Authentication

> **Status:** Proposed  
> **Date:** 2026-12-28  
> **Context:** Customers securing their own MCP servers with Zitadel  
> **Related:** [ADR 082](082-oauth-and-oidc-server.md),
> [ADR 092](092-mcp-server.md)

This ADR proposes SDKs that add authentication to the MCP (Model Context
Protocol) servers our customers build.

## Context

Our customers are building MCP servers so that AI agents can work with their
products. Through these servers an agent can read, change and delete real data,
so only a logged-in caller must get in.

The agents usually come from other companies, and the customer often does not
know them in advance. The customer therefore cannot agree a login method with
each one.

Today each customer has to build this security alone. It takes expert
knowledge, and a small mistake can expose their users' data. We are an identity
platform, so this is a problem we can solve for them.

## Terminology

| Term | Definition |
| --- | --- |
| **MCP server** | The customer's service that offers tools to agents. |
| **Agent** | The program that calls those tools. The MCP specification calls it the client. |
| **Tool** | One action an MCP server offers, such as deleting a list. |
| **Token** | A short-lived proof of login that the agent sends with each call. |

## Proposal

### 1. SDKs that follow the standard

We build SDKs that add authentication to MCP servers. A customer keeps the
server they already have, adds our SDK, and Zitadel handles the login.

- **We follow the standard.** The SDKs follow the
  [MCP authorization specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
  and add no login method of our own.
- **We extend, we do not replace.** The SDKs plug into the official MCP SDKs.
- **Safe by default.** If the SDK cannot check a caller, the call is refused.

This applies to MCP servers reached over HTTP. A server that runs on the user's
own machine and talks over standard input and output is outside the
specification, and outside this proposal.

### 2. Which MCP SDKs we support

The Model Context Protocol currently has
[official SDKs](https://modelcontextprotocol.io/docs/sdk) for TypeScript,
Python, C#, Go, Rust, Ruby, Swift, Java, PHP and Kotlin. We will try to match
these. We start with TypeScript (our Node SDK), Go, Rust and PHP. The same
settings and behavior apply in each language.

### 3. What a customer writes

The following is pseudocode. Names differ slightly in each language.

```python
# Their MCP server, unchanged
server = new McpServer("todos")
server.add_tool("read_list", read_list)
server.add_tool("delete_list", delete_list)

# What they add to secure it
auth = new ZitadelAuth(issuer = "https://auth.example.com")
secured = secure(server, auth, resource = "https://api.example.com/mcp")

# They expose the secured server, not the original one
secured.listen(3000)
```

A tool can ask who is calling:

```python
function read_list(request):
    user = caller(request)
    return lists_of(user)
```

### 4. How a login works

1. **The agent calls the MCP server without a token.** The SDK refuses and
   returns a header with an address.
   *Covered by the MCP specification and Protected Resource Metadata.*

   ```http
   401 Unauthorized
   WWW-Authenticate: Bearer resource_metadata="https://api.example.com/.well-known/oauth-protected-resource/mcp"
   ```

2. **The agent calls that address** and learns that Zitadel handles login. The
   SDK serves this answer.
   *Covered by Protected Resource Metadata.*

   ```json
   {
     "resource": "https://api.example.com/mcp",
     "authorization_servers": ["https://auth.example.com"]
   }
   ```

3. **The agent asks Zitadel for its addresses.**
   *Covered by Authorization Server Metadata.*

   ```json
   {
     "authorization_endpoint": "https://auth.example.com/authorize",
     "token_endpoint": "https://auth.example.com/token"
   }
   ```

4. **The agent says who it is.** It was registered in advance, or it gives a
   web address that describes it.
   *Covered by Client ID Metadata Documents.*

   ```text
   client_id=https://agent.example.org/client.json
   ```

5. **A person logs in** through the browser and approves the agent. The agent
   names the server it wants a token for.
   *Covered by OAuth 2.1 and Resource Indicators.*

   ```text
   https://auth.example.com/authorize?client_id=...&resource=https://api.example.com/mcp
   ```

6. **The agent collects its token.**
   *Covered by OAuth 2.1.*

   ```json
   { "access_token": "eyJhbGciOi...", "token_type": "Bearer", "expires_in": 300 }
   ```

7. **The agent calls the MCP server again**, with the token.
   *Covered by OAuth 2.1 and the MCP specification.*

   ```http
   POST /mcp
   Authorization: Bearer eyJhbGciOi...
   ```

| Specification | Status |
| --- | --- |
| [OAuth 2.1](https://datatracker.ietf.org/doc/draft-ietf-oauth-v2-1/) | IETF draft |
| [Protected Resource Metadata](https://datatracker.ietf.org/doc/html/rfc9728) | RFC 9728 |
| [Authorization Server Metadata](https://datatracker.ietf.org/doc/html/rfc8414) | RFC 8414 |
| [Resource Indicators](https://www.rfc-editor.org/rfc/rfc8707.html) | RFC 8707 |
| [Client ID Metadata Documents](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/) | IETF draft |

### 5. What the SDK checks on every call

- The token is from the customer's Zitadel and has not been altered.
- The token has not expired.
- The token was issued for this MCP server, so a token for another server does
  not work here.
- The call does not come from a web page on an unknown address.
- A running session stays with the person who started it.

If a check fails, the customer's tool does not run.

### 6. What a caller without a token can see

By default such a caller can see the list of tools that have no restriction,
but cannot run any of them. This helps an agent see what a server offers before
it asks a person to log in. A customer can turn it off.

### 7. Not in the first version

- **Unattended programs**, such as a nightly job. The backend does not support
  their login (client credentials) yet.
- **Approval through a customer's own company login system.** Zitadel supports
  this only for its own MCP server.
- **Protection against the use of stolen tokens** (DPoP).

What a logged-in caller is allowed to do is a separate decision, in
[ADR 105](105-mcp-server-sdk-authorization.md).

Which way an agent registers itself is decided by the Zitadel server
([ADR 082](082-oauth-and-oidc-server.md)). The SDKs work with each way.

## Why this approach

It is the standard one. The MCP specification describes it, and it is built on
OAuth, which agents already use. A customer's server therefore works with
agents that neither they nor we have seen before.

API keys do not say which person is calling. A login method of our own would
work only with agents that were written for it.

## Consequences

### Positive

- A customer secures an MCP server with a few lines of code.
- Any agent that follows the specification can connect without custom work.
- The customer's server never sees a password.

### Negative / Risks

- The SDKs can do no more than the backend does.
- In the first version, every caller needs a person to log in.
- Until stolen token protection ships, a stolen token works until it expires.
- We must keep several SDKs in step with each other, and with a specification
  that still changes. Parts of what it builds on are drafts.
- The full login has not yet been run from the SDKs against the Zitadel server.
