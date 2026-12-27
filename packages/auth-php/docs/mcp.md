# MCP

The MCP classes need `mcp/sdk` 0.10. This page first shows how to secure an MCP server. The MCP client and reference content follow.

## Secure an MCP server

An MCP server is a tool server for AI agents. `ZitadelMcpGate` is PSR-15 middleware in front of the transport of `mcp/sdk`. It checks the `Host` and the `Origin`, checks every token, and applies the access rule that each tool, prompt or resource has in its `_meta`.

## What you need

- PHP 8.5, `zitadel/auth` and `mcp/sdk` 0.10.
- A ZITADEL application with a client ID and a client secret or key, in the configuration of `ZitadelAuth`.
- The public address of the server, for example `https://mcp.example.com/mcp`.
- A cache and a locker that all processes and servers share.
- A policy decision point, only for fine-grained authorization.

## Add authentication

Give the gate the same registry as the server.

```php
use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Mcp\Server\Server;
use Mcp\Server\Transport\StreamableHttpTransport;
use Nyholm\Psr7\Factory\Psr17Factory;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Mcp\ZitadelAccess;
use Zitadel\Auth\Mcp\ZitadelMcpGate;
use Zitadel\Auth\ZitadelAuth;

function mcp(ZitadelAuth $auth, ServerRequestInterface $request, Psr17Factory $factory): ResponseInterface
{
    $registry = new Registry();
    $registry->registerTool(
        new Tool(
            'delete_todo',
            title: null,
            inputSchema: ['type' => 'object', 'properties' => ['id' => ['type' => 'string']], 'required' => ['id']],
            description: 'Deletes a todo.',
            annotations: null,
            meta: ZitadelAccess::meta(scopes: ['todos:delete']),
        ),
        static fn(string $id): string => 'Deleted ' . $id,
    );
    $gate = new ZitadelMcpGate(
        $auth,
        $registry,
        new ZitadelResourceUrl('https://mcp.example.com/mcp'),
        // ZITADEL v4 puts the project ID into `aud`.
        audiences: [new ZitadelAudience('98765')],
        callers: [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service],
    );
    if ($request->getUri()->getPath() === '/.well-known/oauth-protected-resource/mcp') {
        return $gate->metadata()->handle($request);
    }
    $server = Server::builder()->setServerInfo('todos', '1.0.0')->setRegistry($registry)->build();

    return $server->run(new StreamableHttpTransport(
        $request,
        $factory,
        $factory,
        middleware: [...StreamableHttpTransport::defaultMiddleware(), $gate],
    ));
}
```

The default of `callers` is `User`. A token that does not show a login of a person counts as a service and gets 403, so list `Service` when your tokens do not carry these claims.

`defaultMiddleware()` of the SDK only accepts loopback hosts. For a public host, give `CorsMiddleware` and `DnsRebindingProtectionMiddleware` with your host, as `examples/mcp` does. A server without `setSession` answers without sessions; give a session store when you need them.

`nyholm/psr7-server` adds a second `Host` header, and the gate accepts exactly one. Keep one before the transport: `$request->withHeader('Host', $request->getHeader('Host')[0] ?? '')`.

Serve `$gate->metadata()` at `/.well-known/oauth-protected-resource/<path>`, the RFC 9728 document. A 401 names its address, so a client finds the login server.

## Require scopes per tool

`ZitadelAccess::meta` covers scopes, roles and public entries. A full rule is an object.

```php
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Mcp\ZitadelAccess;
use Zitadel\Auth\Mcp\ZitadelLoginRule;
use Zitadel\Auth\Mcp\ZitadelTeamRule;

/** @return array<string, ZitadelAccess> */
function strictMeta(): array
{
    return [ZitadelAccess::KEY => new ZitadelAccess(
        scopes: ['todos:delete'],
        roles: ['admin'],
        // The argument `teamId` of the call must name the active team.
        team: new ZitadelTeamRule('teamId'),
        login: new ZitadelLoginRule(mfa: true, maxAgeSeconds: 300),
        callers: [ZitadelPrincipalKind::User],
    )];
}

/** @return array<string, ZitadelAccess> */
function openMeta(): array
{
    // Needs no token.
    return ZitadelAccess::meta(public: true);
}
```

Entries without a rule need a token. A caller without a token may initialize and list, and call public entries. Its lists show the public entries and the entries that have no rule and no mapping. Set `anonymousListing: false` to ask for a token from the start. Scopes in `scopes` on the gate are needed for each call with a token, and a request for a login names them. `ZitadelAccess` also sets roles, the active team, the age and strength of the login and the kinds of caller.

- A role rule needs an active team in the token. ZITADEL v4 sends it when the `urn:zitadel:iam:user:resourceowner` scope is requested.

A call without a token that needs one gets 401. A call without a needed scope gets 403 and `insufficient_scope`. A weak or old login gets 401 and `insufficient_user_authentication`.

## Control who sees each tool

A list shows each caller only what that caller may use; To show an entry to every caller who can list, set `visibleToEveryone: true` in its `ZitadelAccess`, or set it on the gate for all entries and `false` on a rule to keep one out. It only changes the list: a call still needs what the rule asks for.

Unless an entry is visible to everyone, a list holds only what the caller can call. The gate removes an entry when the kind of caller, the role, the team or the policy refuses it. An entry stays when the user only needs more scope or a stronger login, because the refusal of the call tells the client how to get it. Entries of resource templates, and COAZ mappings that read the arguments of a call, are decided at the call. The policy is asked once for each listed entry.

## Fine-grained authorization

Pass a `ZitadelAuthZenDecider` as the `coaz` option of the gate. Every call, list and read then asks the policy decision point, and every doubt refuses. A refusal is HTTP 200 with the JSON-RPC error `-32001` and the message `permission_missing`, not 403. If the policy decision point gives no answer, the error is `-32603`. An entry can name its own question in `_meta`; without one, the default mapping of the COAZ binding applies.

```php
use Mcp\Server\Capability\Registry;
use Zitadel\Auth\AuthZen\ZitadelAuthZenDecider;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Mcp\ZitadelCoaz;
use Zitadel\Auth\Mcp\ZitadelCoazEvaluation;
use Zitadel\Auth\Mcp\ZitadelCoazResource;
use Zitadel\Auth\Mcp\ZitadelMcpGate;
use Zitadel\Auth\ZitadelAuth;

function policyGate(ZitadelAuth $auth, Registry $registry): ZitadelMcpGate
{
    return new ZitadelMcpGate(
        $auth,
        $registry,
        new ZitadelResourceUrl('https://mcp.example.com/mcp'),
        coaz: new ZitadelAuthZenDecider($auth, 'https://pdp.example.com'),
    );
}

/** @return array<string, ZitadelCoaz> */
function coazMeta(): array
{
    return [ZitadelCoaz::KEY => new ZitadelCoaz(new ZitadelCoazEvaluation(
        'todos.delete',
        new ZitadelCoazResource('todo', '$params.arguments.id'),
    ))];
}
```

Expressions start with `$` and select from `token` and `params`. Give another `ZitadelExpressionEvaluatorInterface` as the `expressions` option for more.

The decider speaks AuthZEN 1.0. There is no separate OpenFGA client: for an OpenFGA server, give its AuthZEN address and `idEncoding: ZitadelIdEncoding::OpenFga`, as `examples/mcp` does.

- An entry with a COAZ mapping needs `coaz`. Without a decision point the gate answers 500.
- A public entry with a COAZ mapping still needs a token.

A policy decides about the arguments of the call, so the tool must use the same arguments. In `examples/mcp`, `delete_todo` looks for the to-do only in the list that the gate asked about.

## Sender-bound tokens (DPoP)

A gate can ask for a DPoP proof on each request with a token. See [stolen token protection](stolen-token-protection.md).

```php
use Mcp\Server\Capability\Registry;
use Psr\Clock\ClockInterface;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Mcp\ZitadelAccess;
use Zitadel\Auth\Mcp\ZitadelMcpGate;
use Zitadel\Auth\Mcp\ZitadelProof;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\ZitadelAuth;

function boundGate(ZitadelAuth $auth, Registry $registry, ClockInterface $clock): ZitadelMcpGate
{
    $checker = new ZitadelDPoPChecker(new ZitadelReplayGuard($auth->cache()), $clock, allowBearer: true);

    return new ZitadelMcpGate($auth, $registry, new ZitadelResourceUrl('https://api.example.com/mcp'), proofs: [$checker]);
}

/** @return array<string, mixed> */
function paymentRule(): array
{
    return [ZitadelAccess::KEY => new ZitadelAccess(proof: ZitadelProof::DPoP)];
}
```

To require a proof for some entries only, allow bearer tokens and give those entries the rule `proof`. To require it for every request, leave out `allowBearer` and set `anonymousListing: false`. The gate refuses to start without it. An entry with a DPoP rule needs a checker, else a call gets 500.

## Sessions, origins and browser clients

A server without `setSession` answers without sessions. Give a session store when you need them.

- A session that a token opened stays with that caller. Another caller gets 404.
- At most 1000 sessions that were opened without a token exist at one time. The next one closes the one that was used longest ago, which then gets 404. When all of them are still opening, the next one gets 429. A session stops to count when a caller with a token claims it, when it ends, and after 30 minutes without use. The count is in the `cache` and changes under the `locker` of the library. The default locker covers one host, so give a shared one for several hosts.
- A session that was opened without a token goes on after a login: the first caller with a token claims it. It then never changes its owner, and another caller, also one without a token, gets 404. The gate keeps this in the `cache` of the library for a day of no use, so processes and servers must share the cache. With `ZitadelMemoryCache` under PHP-FPM every request after an anonymous `initialize` gets 404, also in a new session: use a shared cache, or set `anonymousListing: false`.
- A request with an `Origin` header gets 403, unless it is the origin of the server or is in `origins`. Set `origins` for a web client on another origin. The gate answers the CORS preflight of these origins and adds the CORS headers to its answers. If you also use `CorsMiddleware` or `DnsRebindingProtectionMiddleware` of the SDK, give them the same list.

## Try it

Start the demo servers in `examples/mcp` with `make serve`. The [example README](../examples/mcp/README.md#try-it) has `curl` commands and the status code that each one returns.

## Production checklist

- Use HTTPS, and give the public address as the resource address.
- Give your host to the gate and to the middleware of the SDK. Never turn these checks off.
- List only the origins of your own web clients in `origins`.
- Give every tool, prompt and resource a rule. An entry without a rule needs a token and nothing more.
- Mark an entry public only if every person on the network can call it.
- Set `anonymousListing: false` if the names of your tools are not public.
- Do not set `audiences` wider than your tokens need. The gate logs a warning when you accept a shared audience.
- Share the `cache` and the `locker` between all processes and servers.
- Check in each tool that the object belongs to the list or team that the rule checked.
- Keep client secrets in the environment, not in the code.

## Connect to MCP servers

`ZitadelMcpClient` finds the login server of an MCP server (RFC 9728, RFC 8414), logs the user in, and gives a PSR-18 client that adds the token only for that server. When a server asks for more scope or a stronger login, it asks the user again. Every address that a server names must be public, unless it is listed in the `allowedPrivateHosts` option.

```php
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Mcp\ZitadelMcpClient;

function connect(ZitadelMcpClient $client, string $userId): ClientInterface|string
{
    try {
        return $client->connect(new ZitadelResourceUrl('https://mcp.example.com/mcp'), $userId);
    } catch (ZitadelLoginRequiredException $e) {
        // Redirect the user to this address.
        return $e->loginUrl?->toString() ?? '';
    }
}

// At the redirect address. The owner must be the one who started the login.
function finish(ZitadelMcpClient $client, ServerRequestInterface $request, string $userId): ZitadelResourceUrl
{
    return $client->finish($request, $userId);
}
```

`connectService()` gives a client with a token without a user, for a job.

### Scopes that a server asks for

The MCP server names the scopes that the client asks the login server for, in its discovery document and in a challenge. By default the client takes no reserved scope from a server: `urn:zitadel:` scopes give access to Zitadel or to another project, and `team:` and `idp:` scopes choose the team and the login. The argument `serverScopes: [new ZitadelScope('orders:read')]` limits a server to the listed scopes, and a listed reserved scope is then taken too. The argument `scopes` adds scopes of your own.

The client does not check the audience of the token that it receives. A Zitadel token can name the project and other clients of it as audiences, so such a check would refuse normal tokens. Use `allowedIssuers` to limit the login servers.

### The client ID

By default the client uses the application itself at the configured issuer. For another login server, give a fixed registration, or serve a Client ID Metadata Document: its address is the client ID. Login servers that support it use it.

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Mcp\ZitadelClientDocument;
use Zitadel\Auth\Mcp\ZitadelClientDocumentHandler;
use Zitadel\Auth\Mcp\ZitadelClientInfo;
use Zitadel\Auth\Mcp\ZitadelFixedRegistration;
use Zitadel\Auth\Mcp\ZitadelMcpClient;
use Zitadel\Auth\Mcp\ZitadelTokenStoreInterface;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\ZitadelAuth;

function document(): ZitadelClientDocument
{
    return new ZitadelClientDocument(
        'https://app.example.com/oauth/client.json',
        new ZitadelClientInfo('Example', ['https://app.example.com/auth/callback']),
    );
}

function serveDocument(ZitadelHttp $http, ServerRequestInterface $request): ResponseInterface
{
    return new ZitadelClientDocumentHandler(document(), $http)->handle($request);
}

function client(ZitadelAuth $auth, ZitadelTokenStoreInterface $store): ZitadelMcpClient
{
    $fixed = new ZitadelFixedRegistration(new ZitadelIssuer('https://login.partner.example'), new ZitadelClientId('abc'));

    return new ZitadelMcpClient($auth, [$fixed, document()], $store);
}
```

Without a store, tokens stay in memory. Under PHP-FPM they are gone after each request, so `finish()` followed by `connect()` asks for the login again: give a store there. A store is a `ZitadelTokenStoreInterface` with `get`, `put` and an atomic `take`; values are sealed when the configuration has secrets. `allowedIssuers` limits which login servers are accepted.

## Reference

### What the gate refuses

The gate refuses: an unknown tool with 403, a missing scope with 403 and `insufficient_scope`, a weak login with 401 and `insufficient_user_authentication`, a missing role or team with 403, a broken rule with 500, a batch or unreadable body with 400, a body over `bodyLimit` with 413 and an unknown host with 421.

- `subscriptions/listen` can name 19 resources at most.
- The gate reads a list to its end and answers one page without a cursor. A list of more than 100 pages of your server is refused.
- A resource address is looked up as the server does it. An address with control characters gets 403. A resource template gets 403 for an address that a handler can read as another one, such as with dot segments or needless encoding, and for another spelling of a single resource.
- A method that the gate does not know, and that names an entry, gets 403.
- A tool or prompt argument that differs from a declared name only in letter case gets 400.

### Read the caller inside a tool

```php
use Mcp\Server\RequestContext;
use Zitadel\Auth\Mcp\ZitadelMcpGate;

function whoami(ZitadelMcpGate $gate): \Closure
{
    return static fn(RequestContext $context): string => $gate->caller($context)->id->value ?? 'nobody';
}
```

### Ask the user during a tool call

`askUrl` sends the user to a page of your server. The answer counts once, for the same user, tool and arguments. It needs web login configured, so that the page can check the session.

```php
use Mcp\Schema\Result\InputRequiredResult;
use Mcp\Server\RequestContext;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Mcp\ZitadelMcpGate;
use Zitadel\Auth\Mcp\ZitadelUrlQuestion;

function deleteWithQuestion(ZitadelMcpGate $gate): \Closure
{
    return static function (RequestContext $context, string $id) use ($gate): InputRequiredResult|string {
        $answer = $gate->askUrl($context, new ZitadelUrlQuestion('/confirm', 'Confirm the deletion.'));
        if (!$answer->answered) {
            return $answer->result() ?? 'No answer.';
        }

        return 'Deleted ' . $id;
    };
}

// The page `/confirm`, behind the session middleware and a form with a CSRF check.
function confirmed(ZitadelMcpGate $gate, ServerRequestInterface $request): void
{
    $gate->urlAnswer($request)->complete();
}
```

### Server card, AI catalog and server metadata

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Mcp\ZitadelMcpGate;
use Zitadel\Auth\Mcp\ZitadelServerCard;

function documents(ZitadelMcpGate $gate, ServerRequestInterface $request): ResponseInterface
{
    $card = new ZitadelServerCard('com.example/todos', '1.0.0', 'A todo list.');

    return match ($request->getUri()->getPath()) {
        '/mcp/server-card' => $gate->serverCard($card)->handle($request),
        '/.well-known/ai-catalog.json' => $gate->aiCatalog()->handle($request),
        // For older clients that look for the login server here.
        '/.well-known/oauth-authorization-server' => $gate->serverMetadata()->handle($request),
        default => $gate->metadata()->handle($request),
    };
}
```
