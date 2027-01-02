# mcp

The to-do example as an MCP server at http://localhost:3002/mcp. The token decides who can call what: each tool names the scope that the token needs.

To start this server, run `composer install` in this folder. Then run `make serve`, with the variables of `.env.example` in the terminal or in `.env`.

## How it is secured

- `ZitadelMcpEndpoint` in `public/index.php` checks the token before the MCP server sees a call. The token must name `http://localhost:3002/mcp` as its audience.
- Each tool has a rule in its `_meta` with one scope. The endpoint refuses a call whose token lacks that scope.
- `delete_todo` looks for the to-do only in the list that the call names. A to-do of another list is not found.

The [guide to secure an MCP server](../../docs/mcp.md) explains each step.

## Try it without a token

With the server running:

```sh
curl -i http://localhost:3002/.well-known/oauth-protected-resource/mcp
```

The answer is 200 and names the login server.

```sh
curl -i http://localhost:3002/mcp -H "content-type: application/json" -H "accept: application/json, text/event-stream" -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami","arguments":{}}}'
```

The answer is 401.

## Tools

| Tool | Who can call it |
|---|---|
| `whoami` | Every logged-in user |
| `list_todos` | A token with the scope `todos:read` |
| `add_todo` | A token with the scope `todos:write` |
| `delete_todo` | A token with the scope `todos:delete` |

A client sees all four tools before the login, because the endpoint has `visibleToEveryone`. Each call is still checked.

## Use ZITADEL v4

This example uses the default dialect of the library. To use ZITADEL v4.2.0, which is the version this was tested with, pass the V4 dialect as the fourth argument of the `ZitadelAuth` constructor in `public/index.php`:

```php
$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv($env),
    ZitadelHttpClient::from($client, $factory),
    new ZitadelPdoCache($database),
    new ZitadelAuthOptions(dialect: new ZitadelV4Dialect()),
);
```

Add `use Zitadel\Auth\Dialect\ZitadelV4Dialect;` and `use Zitadel\Auth\ZitadelAuthOptions;` to the file. ZITADEL v4 puts the ID of the project into `aud`, so also pass `audiences: [new ZitadelAudience('<project ID>')]` to the `new ZitadelMcpEndpoint(...)` call, with the ID of your project.
