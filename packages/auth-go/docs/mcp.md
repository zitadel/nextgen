# MCP

The package `go.zitadel.com/auth/policy` protects an MCP server. The package `go.zitadel.com/auth/client` lets a program connect to other MCP servers.

## Secure an MCP server

The library puts an endpoint in front of the MCP endpoint of the official Go SDK. The endpoint publishes where to log in, checks the token of each request and applies the policy of each tool, resource and prompt before the SDK sees the call.

## What you need

In Zitadel, you need these settings:

- An application for the MCP server, with a client ID. Add a client secret if the server asks Zitadel about tokens (`policy.WithIntrospection()`).
- JWT as the access token type.
- "User roles in the access token" turned on, if a policy asks for a role. A role counts only in an active team.
- The resource address of the server as an audience of the token. If your server cannot put it there, accept the client or project ID with `policy.WithAudiences`, which replaces the resource address. The server then logs a warning, because other programs use that audience too.
- With Zitadel v4, a signed token has no `scope`, `amr` or `auth_time` claim. For scope and login policies, use `policy.WithIntrospection()`.

The library reads these environment variables with `config.FromEnv`:

| Name | Value |
|---|---|
| `ZITADEL_ISSUER` | The address of Zitadel |
| `ZITADEL_CLIENT_ID` | The client ID of the application |
| `ZITADEL_CLIENT_SECRET` | The client secret, if the application has one |

## Add authentication

```go
server := mcp.NewServer(&mcp.Implementation{Name: "todos", Version: "1"}, nil)
endpoint, err := policy.MCP(a, func(*http.Request) *mcp.Server { return server },
	policy.WithResourceURL("https://api.example.com/mcp"))
if err != nil {
	return err
}
mux.Handle("/mcp", endpoint)
mux.Handle("/.well-known/", endpoint)
```

`policy.WithResourceURL` is required. It is the public address of the endpoint and the default audience of its tokens. `policy.MCP` is the short form of the constructor `policy.Serve`. Both take the same options, and `policy.MCP` calls `policy.Serve`.

The endpoint serves the protected resource metadata (RFC 9728) at `/.well-known/oauth-protected-resource/mcp`. It names the login server and the scopes of your policies. A request that needs a token and has none gets 401. The `WWW-Authenticate` header holds the address of the metadata, and an MCP client starts the login from there.

Each entry without a policy needs a token. A tool handler reads the caller with `policy.CallerFrom`. By default only users can call. To accept services too, use `policy.WithCallers(dialect.UserKind(), dialect.ServiceKind())`.

## Require scopes per tool

```go
mcp.AddTool(server, &mcp.Tool{Name: "delete", Meta: policy.Create(policy.ZitadelPolicy{Scopes: []string{"todos:write"}})}, deleteTool)
```

The caller needs all scopes of the policy. Without one of them, the answer is 403 with `error="insufficient_scope"` and the needed scopes. `policy.WithScopes` asks for scopes on every call.

A policy can also ask for more:

- `Roles` needs all of the roles in the active team.
- `Team` needs an active team. With `Argument`, that argument of the call must name the team.
- `Login` needs two factors, a recent login or an `acr` value. A login that is too weak gets 401 with `error="insufficient_user_authentication"`.
- `Callers` limits the entry to users or to services.
- `Public` needs no token. No other field can be set with it.

A wrong role, team or kind of caller gets 403.

## Ask the user for consent

When a call fails with `consent_required`, the error carries `ConsentURL` and `ConsentCause`. Return the result of `endpoint.AskConsent(ctx, req, err)` from the tool, with the error of the call. A client with URL mode gets the link as an elicitation; a client without it gets a text without a link. The link must be `https` on the origin of the login server or on an origin listed in `policy.WithConsentOrigins` of the endpoint. The library never fetches it. Retrying the call after consent works. The consent page of the login server must check that the signed-in user is the one who made the call.

## Control who sees each tool

A list shows only the entries that the policies of kind, role and team allow. A caller without a token sees public entries and entries without a policy. A list still shows an entry that needs a scope or a stronger login, so that a client can ask for it.

- `policy.WithAnonymousListing(false)` asks for a token for every list.
- `policy.WithVisibleToEveryone(true)` shows every entry to every caller who can list.
- `ZitadelPolicy.VisibleToEveryone` sets this for one entry, and overrides the setting of the endpoint. In `_meta` it is `visibleToEveryone`.

Visibility never allows a call. The call of a shown entry is checked as before.

A list comes as one page without `nextCursor`, because a cursor of the MCP SDK names an entry. The server reads at most 100 pages. With more pages, list requests and calls fail.

## Sender-bound tokens (DPoP)

A bound token is useless without the private key of its owner. The endpoint can ask for a DPoP proof (RFC 9449) on each request with a token. See `stolen-token-protection.md`.

```go
dpop, err := proof.NewDPoPChecker(proof.NewReplayGuard(a.Cache()), time.Now, proof.WithAllowBearer())
if err != nil {
	return err
}
endpoint, err := policy.MCP(a, func(*http.Request) *mcp.Server { return server },
	policy.WithResourceURL("https://api.example.com/mcp"), policy.WithProofs(dpop))
if err != nil {
	return err
}
mux.Handle("/mcp", endpoint)
```

To require a proof for some entries only, allow bearer tokens and give those entries the policy `policy.ZitadelPolicy{Proof: policy.ProofDPoP()}`. To require it for every request, leave out `proof.WithAllowBearer()` and add `policy.WithAnonymousListing(false)`. The endpoint refuses to start without it. An entry with a DPoP policy needs a checker, else a call gets 500.

The MCP client of this library does not send proofs.

## Sessions, origins and browser clients

The first caller with a token claims a session that was opened without one, so that a client can log in without a new session. After that the owner never changes. Another caller gets 404. A request without a token gets 401 when it needs a token, such as a tool call, and else 404. While a session has no owner, a caller without a token can also read its stream with `GET` and end it with `DELETE`, unless anonymous listing is off. The claim closes a stream that was opened without a token. A `GET` stream of a caller with a token ends when that token expires.

The server factory chose the server of the session before the login, so do not choose it by caller. An owner keeps at most 100 sessions; the next one drops the oldest of that owner, so that one owner cannot evict the sessions of others. At most 1000 sessions that were opened without a token can be open. The next one closes the one that was used longest ago, which then gets 404. A session with no request for 30 minutes closes. To change the time, set `SessionTimeout` with `policy.WithStreamableHTTPOptions`.

A request with an `Origin` header must come from the origin of the resource address. To accept a web page of another origin, use `policy.WithAllowedOrigins("https://app.example.com")`. The server answers the preflight request for an accepted origin, with the headers that an MCP client sends. All other origins get 403. A `Host` header that does not match the resource address gets 421. `policy.WithHosts` changes the accepted hosts. A host is named with its port, which can be left out only when it is the default port. A resource is also under the rules of every template that matches it, and all of them must pass.

## Production checklist

- Serve the endpoint with HTTPS, and set `policy.WithResourceURL` to the public address.
- Give each tool that changes data a policy.
- Keep `policy.WithAudiences` empty if you can.
- Decide what callers without a token can list.
- With several servers, share the cache of the DPoP replay guard. MCP sessions stay in the memory of one server, so send each client to the same server.
- Allow only the origins of your own web pages.

## What the server refuses

- An address that differs from a resource only by a query, its encoding, slashes, dot parts, a user, a default port or a final dot of the host gets 403, also when a template matches it.
- A resource address for a template must be in normal form. Dot segments, empty segments, a fragment and an encoded slash get 403.
- An argument key that differs from a declared name only in letter case gets 400. An integer beyond 2^53 gets 400.
- One `subscriptions/listen` can name 19 resources at most.

## Client

```go
client, err := client.NewClient(a,
	client.WithRedirectURL("https://app.example.com/mcp/callback"),
	client.WithAppClientServers("https://tools.example.com"))
if err != nil {
	return err
}
web, err := client.Connect(ctx, "https://tools.example.com/mcp", "user-1")
```

The client uses the client ID and credential of your application only for the MCP servers whose origins `client.WithAppClientServers` lists. Without it, and without `client.WithRegistrations`, it uses them for no server.

The error holds the address of the login page when the user must log in. Finish the login in the callback with `client.Finish`. A program without a user calls `client.ConnectService`.

The client keeps tokens in memory. Your own store, given with `client.WithStore`, needs `ZITADEL_SECRET`, and without it `client.NewClient` fails with `config_invalid`.

## Scopes that a server asks for

The MCP server names the scopes that the client asks the login server for, in its discovery document and in a challenge. By default the client takes no reserved scope from a server: `urn:zitadel:` scopes give access to Zitadel or to another project, and `team:` and `idp:` scopes choose the team and the login. `client.WithServerScopes("orders:read")` limits a server to the listed scopes, and a listed reserved scope is then taken too. `client.WithLoginScopes` adds scopes of your own.

The client does not check the audience of the token that it receives. A Zitadel token can name the project and other clients of it as audiences, so such a check would refuse normal tokens. Use `client.WithAllowedIssuers` to limit the login servers.
