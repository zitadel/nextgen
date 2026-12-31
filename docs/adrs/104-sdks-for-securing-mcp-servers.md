# ADR 104: SDKs for Securing MCP Servers: Authentication

> **Status:** Proposed
>
> **Needs:**
>
> - Zitadel issues tokens for a customer’s own API
> - Zitadel accepts agents that nobody registered, in a customer’s project
> - The customer runs a small login app, built with Zitadel’s components
>
> **Date:** 2026-12-28
> **Context:** Customers build MCP servers and each has to secure them alone. MCP (Model Context Protocol) is a standard way for AI agents to use a product.

## Context

This ADR proposes SDKs that add authentication (checking who is calling) to the MCP servers that Zitadel customers build.

Through these servers an AI agent can read, change and delete real data. Unless the customer makes a tool public, only a logged-in caller may run it.

The agents usually come from other companies, and the customer often does not know them in advance. The customer therefore cannot arrange a login method with each agent.

Today each customer has to build this security alone. It takes expert knowledge, and a small mistake can expose their users’ data. Zitadel is an identity platform, so it can solve this problem for them.

### Terminology

| Term | Meaning |
|---|---|
| SDK | A library that a developer adds to an application. |
| MCP server | The customer’s service that offers tools to agents. |
| Agent | The program that calls those tools. The MCP specification calls it the client. |
| Tool | One action an MCP server offers, such as deleting a list. |
| Token | A short-lived proof of login that the agent sends with each call. Also called an access token. |
| OAuth | The common standard for giving an app access without sharing a password. |

## Decision

### 1. What the SDKs do

Zitadel will build SDKs that add authentication to MCP servers. A customer keeps the server they already have, adds the Zitadel SDK, and Zitadel handles the login.

- The SDKs follow the [MCP authorization specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization). They add no login method of their own.
- The SDKs plug into the official MCP SDKs and do not replace them.
- If the SDK cannot check a caller, it does not run the tool.

Zitadel follows this standard because it is built on OAuth, which agents already use. A customer’s server therefore works with agents that neither the customer nor Zitadel has seen before.

This applies to MCP servers reached over HTTP. A server that runs on the user’s own machine and talks over standard input and output is outside the specification, and outside this ADR.

This ADR does not decide what a logged-in caller may do. See [ADR 105 (token-based authorization)](105-token-based-authorization.md) and [ADR 106 (policy-based authorization)](106-policy-based-authorization.md).

### 2. Which SDKs

The SDKs are for TypeScript (the Zitadel Node SDK), Python, C#, Go, Rust, Swift, Java, PHP and Kotlin. MCP has [official SDKs](https://modelcontextprotocol.io/docs/sdk) for each of these. The same settings and behavior apply in each language.

### 3. What a customer writes

The following is pseudocode. Names differ slightly in each language.

```text
# The customer's MCP server, unchanged
server = new McpServer("todos")
server.add_tool("read_list", read_list)
server.add_tool("delete_list", delete_list)

# What the customer adds to secure it
auth = new ZitadelAuth(issuer = "https://login.example.com/oauth/PROJECT_ID")
secured = secure(server, auth, resource = "https://api.example.com/mcp")

# The customer exposes the secured server, not the original one
secured.listen(3000)
```

`issuer` is the address of the customer’s login app, plus the project. It is not the address of the Zitadel server. `resource` is the public address of the customer’s MCP server. The customer also registers that address in Zitadel.

A customer who has only an MCP server still needs a login page. For now, the customer builds a small login app with Zitadel’s components ([ADR 081](081-customer-hosted-login-and-oidc-provider.md)). When Zitadel builds a hosted login, the customer can use that instead.

A tool can ask who is calling:

```text
function read_list(request):
    user = caller(request)
    return lists_of(user)
```

### 4. How it works

1. The agent calls the MCP server without a token. The SDK refuses and returns a header with an address. If the customer lets callers without a token see the tool list (part 5), the refusal comes at the first call that needs a token.
2. The agent calls that address and learns that Zitadel handles login. The SDK serves this answer ([Protected Resource Metadata](https://datatracker.ietf.org/doc/html/rfc9728)).
3. The agent asks Zitadel which addresses to use for login and for tokens ([Authorization Server Metadata](https://datatracker.ietf.org/doc/html/rfc8414)).
4. The agent tells Zitadel who it is. Either it was registered in advance, or it gives a web address that describes it ([Client ID Metadata Documents](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/)).
5. A person logs in through the browser and approves the agent. The agent names the server it wants a token for ([Resource Indicators](https://www.rfc-editor.org/rfc/rfc8707.html)).
6. The agent collects its token ([OAuth 2.1](https://datatracker.ietf.org/doc/draft-ietf-oauth-v2-1/)).
7. The agent calls the MCP server again, with the token.

The refusal in step 1 looks like this:

```http
401 Unauthorized
WWW-Authenticate: Bearer resource_metadata="https://api.example.com/.well-known/oauth-protected-resource/mcp"
```

ADR 082 plans a similar check for apps that use a Zitadel web SDK, and serves this answer under `/__nextgen`. The SDKs here are for servers without a web SDK, so they use the standard address. Both follow the same token rules.

The answer in step 2 looks like this:

```json
{
  "resource": "https://api.example.com/mcp",
  "authorization_servers": ["https://login.example.com/oauth/PROJECT_ID"]
}
```

### 5. Rules that always apply

The SDK checks every call. If a check fails, the tool does not run.

- The token is from the customer’s Zitadel and has not been altered.
- The token has not expired.
- The token was issued for this MCP server, so a token for another server does not work here.
- If the call comes from a web page, the customer has allowed the address of that page.
- Older MCP versions have sessions, which are series of calls from one agent. A session belongs to the first caller who uses it with a token. Before that, anyone who knows the session ID can read or end it.
- An agent can bind its token to a secret key ([DPoP](https://www.rfc-editor.org/rfc/rfc9449)). The SDK refuses a bound token without proof of that key.
- The same rules protect the data (resources) and prompt templates (prompts) that an MCP server offers.

By default, a caller needs a token to see the list of tools. A customer can let callers without a token see the tools that have no role or scope rule. They cannot run them. This is an exception to the MCP specification, which says that an agent sends its token with [every request](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization#access-token-usage).

A customer can mark a tool as public. A public tool runs without a token. No tool is public unless the customer says so.

### 6. Not in the first version

- **A Ruby SDK.** MCP also has an official Ruby SDK.
- **Unattended programs**, such as a nightly job, where no person logs in. Such a program logs in with its own credentials. OAuth calls this the [client credentials grant](https://www.rfc-editor.org/rfc/rfc6749#section-4.4), and MCP describes it in the [OAuth Client Credentials extension](https://modelcontextprotocol.io/extensions/auth/oauth-client-credentials). The Zitadel server does not support it yet.
- **Login through a company’s own login system**, where an administrator approves access once for all employees. MCP calls this [Enterprise-Managed Authorization](https://modelcontextprotocol.io/extensions/auth/enterprise-managed-authorization). The company’s login system gives the agent a signed statement, called an [ID-JAG](https://datatracker.ietf.org/doc/draft-ietf-oauth-identity-assertion-authz-grant/), through [token exchange](https://www.rfc-editor.org/rfc/rfc8693). The agent trades it at Zitadel for an access token. Today the Zitadel server accepts an ID-JAG only for its own MCP server.

## Consequences

### Positive

A customer secures the MCP server itself with a few lines of code and does not need to be an expert in OAuth. Once the customer allows unknown agents, any agent that follows the specification can connect without custom work. The customer’s server never sees a password.

### Negative

Zitadel maintains security code in nine languages. A customer with only an MCP server must also run a small login app.

## Alternatives considered

### API keys

An API key is a fixed secret that a program sends with each call. It does not say which person is calling.

### A login method specific to Zitadel

It would work only with agents that were written for it.

## References

- [ADR 081 (customer-hosted login and OIDC provider)](081-customer-hosted-login-and-oidc-provider.md)
- [ADR 082 (the OAuth and OpenID Connect server)](082-oauth-and-oidc-server.md)
- [ADR 105 (token-based authorization)](105-token-based-authorization.md)
- [ADR 106 (policy-based authorization)](106-policy-based-authorization.md)
- [MCP authorization specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
- [MCP official SDKs](https://modelcontextprotocol.io/docs/sdk)
- [OAuth Protected Resource Metadata (RFC 9728)](https://datatracker.ietf.org/doc/html/rfc9728)
- [OAuth Authorization Server Metadata (RFC 8414)](https://datatracker.ietf.org/doc/html/rfc8414)
- [OAuth Client ID Metadata Documents](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/)
- [Resource Indicators for OAuth (RFC 8707)](https://www.rfc-editor.org/rfc/rfc8707.html)
- [OAuth 2.1](https://datatracker.ietf.org/doc/draft-ietf-oauth-v2-1/)
- [DPoP (RFC 9449)](https://www.rfc-editor.org/rfc/rfc9449)
- [MCP authorization specification: sending the token](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization#access-token-usage)
- [OAuth client credentials grant (RFC 6749)](https://www.rfc-editor.org/rfc/rfc6749#section-4.4)
- [MCP OAuth Client Credentials extension](https://modelcontextprotocol.io/extensions/auth/oauth-client-credentials)
- [MCP Enterprise-Managed Authorization](https://modelcontextprotocol.io/extensions/auth/enterprise-managed-authorization)
- [Identity Assertion Authorization Grant (ID-JAG)](https://datatracker.ietf.org/doc/draft-ietf-oauth-identity-assertion-authz-grant/)
- [OAuth Token Exchange (RFC 8693)](https://www.rfc-editor.org/rfc/rfc8693)
