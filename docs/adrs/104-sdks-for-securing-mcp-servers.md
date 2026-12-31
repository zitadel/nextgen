# ADR 104: SDKs for Securing MCP Servers: Authentication

> **Status:** Proposed
> **Date:** 2026-12-28
> **Context:** Customers build MCP (Model Context Protocol) servers that act on real data, and each has to secure them alone.
> **Related:** ADR 082 (the OAuth and OpenID Connect server), section 10 on MCP; ADR 092 (the MCP server), section 9 on customers’ MCP servers

## Context

This ADR proposes SDKs that add authentication to the MCP servers that Zitadel customers build.

Customers are building MCP servers so that AI agents can work with their products. Through these servers an agent can read, change and delete real data, so only a logged-in caller must get in.

The agents usually come from other companies, and the customer often does not know them in advance. The customer therefore cannot agree a login method with each one.

Today each customer has to build this security alone. It takes expert knowledge, and a small mistake can expose their users’ data. Zitadel is an identity platform, so this is a problem that Zitadel can solve for them.

### Terminology

| Term | Definition |
|---|---|
| MCP server | The customer’s service that offers tools to agents. |
| Agent | The program that calls those tools. The MCP specification calls it the client. |
| Tool | One action an MCP server offers, such as deleting a list. |
| Token | A short-lived proof of login that the agent sends with each call. |

## Decision

### 1. SDKs that follow the standard

Zitadel will build SDKs that add authentication to MCP servers. A customer keeps the server they already have, adds the Zitadel SDK, and Zitadel handles the login.

- Zitadel follows the standard. The SDKs follow the [MCP authorization specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) and add no login method of their own. Section 6 describes the one exception.
- Zitadel extends and does not replace. The SDKs plug into the official MCP SDKs.
- Safe by default. If the SDK cannot check a caller, the call is refused.

This applies to MCP servers reached over HTTP. A server that runs on the user’s own machine and talks over standard input and output is outside the specification, and outside this proposal.

### 2. Which MCP SDKs Zitadel supports

The Model Context Protocol currently has [official SDKs](https://modelcontextprotocol.io/docs/sdk) for TypeScript, Python, C#, Go, Rust, Ruby, Swift, Java, PHP and Kotlin. Zitadel covers TypeScript (the Zitadel Node SDK), Python, C#, Go, Rust, Swift, Java, PHP and Kotlin. The same settings and behavior apply in each language.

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

1. The agent calls the MCP server without a token. The SDK refuses and returns a header with an address. If the list in section 6 is on, this happens at the first call that needs a token. Covered by the MCP specification and Protected Resource Metadata.
2. The agent calls that address and learns that Zitadel handles login. The SDK serves this answer. Covered by Protected Resource Metadata.
3. The agent asks Zitadel for its addresses. Covered by Authorization Server Metadata.
4. The agent says who it is. It was registered in advance, or it gives a web address that describes it. Covered by Client ID Metadata Documents.
5. A person logs in through the browser and approves the agent. The agent names the server it wants a token for. Covered by OAuth 2.1 and Resource Indicators.
6. The agent collects its token. Covered by OAuth 2.1.
7. The agent calls the MCP server again, with the token. Covered by OAuth 2.1 and the MCP specification.

```http
401 Unauthorized
WWW-Authenticate: Bearer resource_metadata="https://api.example.com/.well-known/oauth-protected-resource/mcp"
```

```json
{
  "resource": "https://api.example.com/mcp",
  "authorization_servers": ["https://auth.example.com"]
}
```

| Specification | Status |
|---|---|
| [OAuth 2.1](https://datatracker.ietf.org/doc/draft-ietf-oauth-v2-1/) | IETF draft |
| [Protected Resource Metadata](https://datatracker.ietf.org/doc/html/rfc9728) | RFC 9728 |
| [Authorization Server Metadata](https://datatracker.ietf.org/doc/html/rfc8414) | RFC 8414 |
| [Resource Indicators](https://www.rfc-editor.org/rfc/rfc8707.html) | RFC 8707 |
| [Client ID Metadata Documents](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/) | IETF draft |

### 5. What the SDK checks on every call

- The token is from the customer’s Zitadel and has not been altered.
- The token has not expired.
- The token was issued for this MCP server, so a token for another server does not work here.
- The call does not come from a web page on an unknown address.
- A running session stays with the person who started it.

If a check fails, the customer’s tool does not run.

### 6. What a caller without a token can see

By default such a caller can see the list of tools that have no restriction, but cannot run any of them. This helps an agent see what a server offers before it asks a person to log in. A customer can turn it off.

This is a deliberate exception to the MCP specification, which says that a client sends authorization with [every request](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization#access-token-usage). A customer who needs strict conformance turns it off.

### 7. Not in the first version

- **Unattended programs**, such as a nightly job, where no person logs in. The program logs in as itself with the [client credentials grant](https://www.rfc-editor.org/rfc/rfc6749#section-4.4). MCP describes it in the [OAuth Client Credentials extension](https://modelcontextprotocol.io/extensions/auth/oauth-client-credentials). The Zitadel server does not support it yet.
- **Login through a company’s own login system**, where an administrator approves access once for all employees. MCP calls this [Enterprise-Managed Authorization](https://modelcontextprotocol.io/extensions/auth/enterprise-managed-authorization). The agent gets an [ID-JAG](https://datatracker.ietf.org/doc/draft-ietf-oauth-identity-assertion-authz-grant/) (a signed statement from the company’s login system) through [token exchange](https://www.rfc-editor.org/rfc/rfc8693), and trades it at Zitadel for an access token. The Zitadel server accepts an ID-JAG only for its own API, not for a customer’s.

What a logged-in caller is allowed to do is a separate decision, in ADR 105 (token-based authorization) and ADR 106 (policy-based authorization).

Which way an agent registers itself is decided by the Zitadel server (ADR 082, the OAuth and OpenID Connect server). The SDKs work with each way.

Zitadel chose the standard because the MCP specification describes it and it is built on OAuth, which agents already use. A customer’s server therefore works with agents that neither they nor Zitadel have seen before.

## Consequences

### Positive

A customer secures an MCP server with a few lines of code and does not need to be an expert in OAuth. Any agent that follows the specification can connect without custom work. The customer’s server never sees a password.

### Negative

Zitadel must keep several SDKs in step with a specification that still changes. In the first version, every caller needs a person to log in, so unattended programs cannot connect. The login does not work for a customer’s project yet, because the server accepts only its own API as the target of a token.

## Alternatives considered

### API keys

An API key does not say which person is calling.

### A login method specific to Zitadel

It would work only with agents that were written for it.
