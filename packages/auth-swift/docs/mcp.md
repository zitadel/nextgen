# MCP

## Server

`ZitadelMcpEndpoint(auth, handler, options)` stands in front of an MCP server. It checks every token and applies the rule in the `_meta` of each tool, prompt and resource (`ZitadelPolicyMeta`). With the official SDK the handler is `ZitadelMcpSDKHandler`; see [the example](../examples/mcp). `endpoint.metadata()` serves the RFC 9728 document.

- A caller without a token lists only entries that need no rule or are public.
- A list shows what the caller can call, unless `visibleToEveryone`.
- An `Origin` that is not in `origins` is refused.
- A COAZ mapping without a decider is refused; a role rule needs an active team.

The endpoint does not stream: it answers each request with one body.

## Client

`ZitadelMcpClient.connect(server, owner:)` gives an HTTP client that logs in and adds tokens. Use `ZitadelMcpTransport` with the official SDK. It dials public addresses only, so `services.http` of `ZitadelAuth` must be `ZitadelPinnedHttpClient`, which is in `mcp-adapter/` (macOS 15 or later on a Mac): the default client cannot connect to a checked address. Your application's client ID and credential go only to the origins in `appClientServers`. Otherwise give `registrations`, such as `ZitadelClientDocument` or `ZitadelFixedRegistration`.

The client keeps tokens in memory, so give `store` to keep them across restarts. Values are sealed with the `secrets` of the configuration, so a store of your own needs them: without them the client throws `config_invalid`.
