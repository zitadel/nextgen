# MCP

## Secure an MCP server

An MCP server (Model Context Protocol, a tool server for AI agents) must know who calls before it runs a tool. The `mcp` artifact puts a guard in front of a server of the [Kotlin MCP SDK](https://github.com/modelcontextprotocol/kotlin-sdk), version 0.17, over streamable HTTP. Its `zitadelMcp` function installs `ZitadelGuardPlugin` on the path of the server and keeps each server session with the caller that opened it. `zitadelMcpMetadata` serves the protected resource metadata (RFC 9728), which tells a client where to log in.

The rules of each tool, the filtering of lists and the proof checks are part of `ZitadelMcpEndpoint` in the `core` artifact, but the adapter does not call that endpoint for tool calls yet. The limits are listed below.

## What you need

- A ZITADEL issuer and an application for your MCP server.
- The variables `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID` and `ZITADEL_CLIENT_SECRET`.
- The public address of the MCP endpoint. It must use HTTPS, except on `localhost`.

## Add authentication

The guard of the server is a reject guard, which answers with a status and never redirects, because a client of an MCP server is not a browser. The server is built per signed-in caller, so a tool can check the caller:

```kotlin
fun Application.module() {
    val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
    val api =
        ZitadelRejectOptions.of(
            ZitadelExpectation(ZitadelIssuer.of(issuer), ZitadelAudience.of(audience)),
        )
    zitadelMcp(auth, "/mcp", auth.guards().reject(api), listOf("localhost")) { caller ->
        Server(
            Implementation(name = "app", version = "1"),
            ServerOptions(capabilities = ServerCapabilities(tools = ServerCapabilities.Tools())),
        ).apply {
            addTool("whoami", "Says who called", ToolSchema()) { _ ->
                CallToolResult(content = listOf(TextContent(text = caller.id.value)))
            }
            addTool("admin_only", "Needs the admin role", ToolSchema()) { _ ->
                val admin = caller.hasRole(ZitadelRole.of("admin"))
                CallToolResult(
                    content = listOf(TextContent(text = if (admin) "granted" else "denied")),
                    isError = !admin,
                )
            }
        }
    }
}
```

The third argument of `zitadelMcp` is the guard, and the fourth is the list of `Host` names that the SDK accepts, because the SDK checks them against DNS rebinding. Null keeps the SDK's localhost list. The last argument builds the server of one session from the principal of its creator, so a tool handler can close over the caller and check a role with `caller.hasRole(...)`.

The metadata of the server is served from an endpoint that the application builds with its options:

```kotlin
val endpoint =
    ZitadelMcpEndpoint(
        auth,
        ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(404) },
        ZitadelMcpEndpoint.options(ZitadelResourceUrl.of("https://todo.example.com/mcp")),
    )
routing {
    zitadelMcpMetadata(endpoint, "/.well-known/oauth-protected-resource/mcp")
}
```

A token must name the server in its `aud` claim. By default the endpoint accepts the resource address there. On ZITADEL v4 (with `ZitadelV4Dialect`), set the audiences to the project ID in the options of the endpoint.

## Try it

```sh
curl -i https://todo.example.com/.well-known/oauth-protected-resource/mcp
```

The answer is 200 with the issuer. A call of a protected tool without a token gets 401, and the `WWW-Authenticate` header names the metadata document. A token without the role or the scope gets 403. A wrong or expired token gets 401 with `invalid_token`.

## Require scopes per tool

The core endpoint reads a rule from the `_meta` of a tool, prompt or resource, and `ZitadelPolicy.builder()` writes it:

```kotlin
val meta = ZitadelPolicy.builder().roles("admin").scopes("todos:write").build().toMeta()
```

The `zitadelMcp` adapter does not read these rules. Its one guard covers every call under the path, so a rule of a single tool is not enforced by the adapter. Enforce a per-tool rule in the tool handler with `caller.hasRole(...)` or `caller.hasScope(...)` until the adapter calls the endpoint.

## Control who sees each tool

The core endpoint has the `anonymousListing`, `visibleToEveryone` and `origins` options, which decide which entries a caller without a token sees. The adapter does not filter lists yet, so every tool that the server lists is listed to every caller that passes the guard.

## Ask for consent

When a token exchange is refused with `consent_required`, the error carries `consentUrl()` and `consentCause()`, as described in [errors](errors.md). The adapter has no helper that turns the link into an MCP URL elicitation, so a tool that needs consent must answer with the link itself.

## Sender-bound tokens (DPoP)

The adapter does not check DPoP or HTTP signature proofs on MCP requests yet. The core endpoint takes the proof checkers of its options, and [stolen token protection](stolen-token-protection.md) shows how to build them. Until the adapter uses them, a tool that needs a bound token must check the proof itself or stay off the adapter.

## Sessions, origins and browser clients

Each MCP session belongs to the caller that opened it: its kind, issuer, client, user ID, team, roles and scopes. A call that names the session with a token of another owner gets 404 with no body, and so does a session that has no owner. A token with other roles or scopes than the opener is another owner. The binding lasts 24 hours and is extended by each use. An owner keeps at most 100 sessions; its oldest one is closed when it opens one more. The adapter passes the `allowedHosts` list to the SDK and adds no origin check of its own.

## Production checklist

- Serve the endpoint over HTTPS, and set the resource address that clients use.
- Accept only tokens made for this server.
- Give each tool that changes data a check in its handler.
- With more than one server, give `ZitadelAuth` a shared `cache` and a shared `locker`.
- Keep the client secret out of the code.
- Add a rate limit in front of the server. The adapter does not have one.

## Connect to a protected server

`ZitadelMcpClient` in `com.zitadel.auth.client` of the `core` artifact is the client side of the MCP authorization. Its `Options` take `appClientServers`, `registrations`, `store`, `redirectUrl`, `scopes`, `serverScopes`, `allowedIssuers` and `maxStepUps` (default 2). This page does not yet show a full example of the client.

The client uses the credential of your application only for the server origins in `appClientServers`, and by default for none. A call to another server needs one of your registrations. The `allowedPrivateHosts` option of `ZitadelAuth` lists the private hosts that the client may call, for development.

## Scopes that a server asks for

The client drops the reserved `urn:zitadel:`, `team:` and `idp:` scopes that a server names. When `serverScopes` is set, the client takes only the listed scopes from a server.

## Limits of the MCP adapter

- Tool, prompt and resource lists are not filtered by the rules of the caller.
- Per-tool, per-prompt and per-resource rules (callers, scopes, roles on each item, MFA) are not applied.
- Proofs of possession (DPoP and HTTP signatures) are not checked on MCP requests.
- Server cards, the AI catalog, consent addresses and the origin checks of the endpoint are not served.
- The event stream of a `GET` is not filtered event by event, and it is not closed when the token of its caller expires.
- Only streamable HTTP is adapted. The SSE transport is not.
