# MCP

## Secure an MCP server

An MCP server (Model Context Protocol, a tool server for AI agents) must know who calls before it runs a tool. `ZitadelMcpEndpoint` stands in front of the server. It checks the token and the rule of each tool, and only then passes the call on. The endpoint also serves the metadata document (RFC 9728) that tells a client where to log in.

With the official Swift SDK, `ZitadelMcpSDKHandler` of `mcp-adapter/` connects the two.

```swift
import MCP
import ZitadelAuth
import ZitadelAuthMCP

let handler = ZitadelMcpSDKHandler { _ in
    let server = Server(name: "todos", version: "1", capabilities: .init(tools: .init()))
    await server.setHandler(for: ListTools.self) { _, _ in
        .init(tools: [Tool(name: "whoami", description: "Says who you are.", inputSchema: ["type": "object"])])
    }
    return server
}
let endpoint = try ZitadelMcpEndpoint(
    auth, handler,
    ZitadelMcpEndpointOptions(resourceURL: ZitadelResourceUrl("http://localhost:3000/mcp")))
let response = await endpoint.fetch(request)
```

Send `/mcp` and `/.well-known/` to `endpoint.fetch`. The endpoint does not stream: it answers each request with one body. A token must name the server in its `aud` claim. By default the endpoint accepts the `resourceURL` there. On ZITADEL v4, set `audiences` to the project ID. The list replaces the resource address. The [example](../examples/mcp) is a complete server.

## Require scopes per tool

Put a rule in the `_meta` of a tool, prompt or resource (`ZitadelPolicyMeta`). A rule has `public`, `roles`, `scopes`, `callers`, `team`, `login`, `proof` or `visibleToEveryone`.

```swift
let rule = try ZitadelPolicyMeta.roles("admin")
```

- A tool without a rule needs a valid token.
- `scopes` need all of the listed scopes. A missing scope gives 403 with `error="insufficient_scope"`.
- `roles` need all of them in one team, the active team of the caller. A role in another team does not count.
- `callers` defaults to users only. Set it to let services call.
- `public` needs no token, and it stands alone.

A list shows only what the caller can call, unless the entry is visible to everyone. A caller without a token lists only entries that need no rule or are public. Set `anonymousListing` to `false` to refuse each list without a token.

## Fine-grained authorization

A role or a scope cannot say who owns one list. For that, ask a policy decision point (a service that answers allow or deny). The library speaks the OpenID AuthZEN Authorization API, and `ZitadelPolicyMeta.coaz` maps a tool call to an AuthZEN question.

```swift
let onList = try ZitadelPolicyMeta.coaz("can_delete_todo", "list", ZitadelPolicyMeta.arg("listId"))
let options = ZitadelMcpEndpointOptions(
    resourceURL: try ZitadelResourceUrl("https://mcp.example.com/mcp"), authzen: "https://policy.example.com")
```

The subject is always the caller. A decision point that does not answer refuses the call. The endpoint only checks what the mapping names, so the tool must still make sure that the object belongs to it.

An ID that is a number must be a whole number up to 2^53-1. A fraction or a larger number is refused, and so is a message with a number that a 64-bit floating point reader would change, so the ID that is checked is the one your tool reads. Send such an ID as a string.

## Consent

A token exchange can fail with `consent_required`. The error then holds `consentURL` and `consentCause`. Pass the error to `askConsent` of `ZitadelUrlQuestions` in the tool. The client opens the link as a URL mode elicitation. A client without URL mode gets a text answer with no link.

The link must be https, and its origin must be the login server's or one listed in `consentOrigins` of `ZitadelAuthOptions`. Any other link is refused, and the library never fetches it. Calling the tool again after consent works, since the library keeps no state of the question.

The consent page must check that the signed-in user is the one who asked for the tool, because the link does not carry a session of the application.

## Sender-bound tokens and browsers

An endpoint can ask for a DPoP proof with `proofs`. See [stolen token protection](stolen-token-protection.md). A browser request must come from an allowed `Origin`, else it gets 403. The origin of `resourceURL` is always allowed. Set `origins` for web clients on other origins.

## Production checklist

- Serve the endpoint over HTTPS, and set `resourceURL` to the address that clients use.
- Accept only tokens made for this server.
- Give each tool that changes data a rule.
- With more than one server, give `ZitadelAuth` a shared cache and a shared locker.
- Keep the client secret out of the code.
- Add a rate limit in front of the server. The endpoint does not have one.

## Connect to a protected server

```swift
import ZitadelAuth
import ZitadelAuthMCP

let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv())
let client = try ZitadelMcpClient(auth, ZitadelMcpClientOptions(appClientServers: ["https://mcp.example.com"]))
let server = try ZitadelResourceUrl("https://mcp.example.com/mcp")
let http = try await client.connect(server, owner: "ada")
let transport = ZitadelMcpTransport(server, client: http)
```

`connect` needs a login of the user first. It fails with `login_required` and the address to open in `loginURL`. Call `client.finish(request, owner:)` with the request of the address that the browser returns to.

The client dials public addresses only, at the address that it checked. The default client does this with the system libcurl; an own `services.http` must connect to the `pinnedAddress` of each request and must not follow redirects. `allowedPrivateHosts` of the auth options lists exceptions.

The client uses the client ID and credential of your application only for the MCP server origins in `appClientServers`, and by default for none. Another server needs one of your `registrations`, such as `ZitadelClientDocument` or `ZitadelFixedRegistration`, or the call fails with `server_refused`.

The client keeps tokens in memory, so give `store` to keep them across restarts. A store of your own needs the `secrets` of the configuration, which seal its values: without them the client throws `config_invalid`.
