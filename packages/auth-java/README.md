# Zitadel auth for Java

Pre-release, not published. Java 21. The `auth` artifact in `core/` covers login, sessions, logout,
API protection, webhooks, MCP server authorization and the MCP client. Start with
`com.zitadel.auth.auth.ZitadelAuth`, `com.zitadel.auth.policy.ZitadelMcpEndpoint` and
`com.zitadel.auth.client.ZitadelMcpClient`.

There are no servlet, Spring or MCP Java SDK adapters yet: pass requests in as `ZitadelHttpRequest`.
